package middleware

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func TestSmartExplicitSessions(t *testing.T) {
	smartkey.ConfigureReportingKey("")
	pair := func(session, alt, conv string, key int64, model string) [2]string {
		c := &gin.Context{Request: httptest.NewRequest("POST", "/v1/chat/completions", nil)}
		c.Request.Header.Set("session_id", session)
		c.Request.Header.Set("x-session-id", alt)
		c.Request.Header.Set("conversation_id", conv)
		pin, tag := smartIdentity(c, nil, &service.APIKey{ID: key}, model)
		return [2]string{pin, tag}
	}
	base := pair("a", "", "", 1, "m")
	if base[0] == "" || base[1] == "" {
		t.Fatal("expected both identifiers")
	}
	for _, same := range [][2]string{pair(" a ", "b", "x", 1, "m"), pair("a", "b", "y", 1, "m"), pair("", "b", "a", 1, "m"), pair("", "", "a", 1, "m"), pair(strings.Repeat("q", 513), "a", "", 1, "m")} {
		if same != base {
			t.Fatal("inconsistent header precedence")
		}
	}
	for _, other := range [][2]string{pair("b", "a", "a", 1, "m"), pair("a", "", "", 2, "m"), pair("a", "", "", 1, "n")} {
		if other[0] == base[0] || other[1] == base[1] {
			t.Fatal("scope collision")
		}
	}
	c := &gin.Context{Request: httptest.NewRequest("POST", "/v1/chat/completions", nil)}
	body := []byte(`{"metadata":{"user_id":"fixture"},"prompt_cache_key":"shared"}`)
	if pin, tag := smartIdentity(c, body, &service.APIKey{ID: 1}, "m"); pin == "" || tag != "" {
		t.Fatal("cache must only affect affinity")
	}
	c.Request.Header.Add("session_id", "A")
	c.Request.Header.Add("session_id", "B")
	if pin, tag := smartIdentity(c, body, &service.APIKey{ID: 1}, "m"); pin != "" || tag != "" {
		t.Fatal("ambiguous duplicate headers")
	}
}

func TestSmartCreationAuditOmitsPayload(t *testing.T) {
	for _, path := range []string{"/api/v1/keys", "/api/v1/keys/smart/create", "/api/v1/keys/smart/receipt"} {
		if _, ok := auditBodyOmittedRoutes["POST "+path]; !ok {
			t.Errorf("creation snapshots must not be stored in audit logs: %s", path)
		}
	}
}

func TestSmartUsageHeaders(t *testing.T) {
	smartkey.ConfigureReportingKey("")
	key := &service.APIKey{ID: 1, Group: &service.Group{Platform: service.PlatformOpenAI}}
	check := func(name, value string) (string, string) {
		c := &gin.Context{Request: httptest.NewRequest("POST", "/v1/responses", nil)}
		c.Request.Header.Set(name, value)
		return smartIdentity(c, nil, key, "m")
	}
	pin, tag := check("session-id", "A")
	if tag == "" || pin == "" {
		t.Fatal("session-id missing")
	}
	for _, name := range []string{"session_id", "x-session-id", "x-opencode-session", "x-session-affinity", "x-conversation-id", "conversation_id", "x-claude-code-session-id"} {
		if p, got := check(name, " A "); p != pin || got != tag {
			t.Errorf("header %s not aligned", name)
		}
	}
	for _, name := range []string{"x-request-id", "x-grok-conv-id", "x-client-request-id"} {
		if p, got := check(name, "A"); p != "" || got != "" {
			t.Errorf("untrusted %s", name)
		}
	}
	for _, value := range []string{"x,y", "x\ny", strings.Repeat("q", 256)} {
		if _, got := check("session-id", value); got != "" {
			t.Fatal("invalid id")
		}
	}
	key.Group.Platform = service.PlatformGrok
	if p, got := check("x-grok-conv-id", "A"); p != pin || got != tag {
		t.Fatal("missing Grok native session")
	}
}

func TestSmartFinalSignals(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	service.SetOpsUpstreamError(c, 502, "failed first attempt", "")
	if smartStatus(c) != 200 {
		t.Fatal("attempt is not final")
	}
	service.MarkOpsStreamFailure(c, "upstream_error", "read_failed", "test", 502)
	if smartStatus(c) != 502 {
		t.Fatal("visible error not counted")
	}
	service.MarkOpsRequestScopedError(c, "invalid_request_error")
	if smartStatus(c) != 400 {
		t.Fatal("scoped failure penalized provider")
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	cancel()
	if smartStatus(c) != 499 {
		t.Fatal("cancelled request reported as a success")
	}
}
