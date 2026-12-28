package middleware

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSmartExplicitSessions(t *testing.T) {
	pair := func(session, alt, conv string, key int64, model string) [2]string {
		c := &gin.Context{Request: httptest.NewRequest("POST", "/v1/chat/completions", nil)}
		c.Request.Header.Set("session_id", session)
		c.Request.Header.Set("x-session-id", alt)
		c.Request.Header.Set("conversation_id", conv)
		return [2]string{smartSession(c, nil, key, model), smartConversation(c, key, model)}
	}
	base := pair("a", "", "", 1, "m")
	if base[0] == "" || base[1] == "" {
		t.Fatal("expected both identifiers")
	}
	for _, same := range [][2]string{pair(" a ", "b", "x", 1, "m"), pair("a", "b", "y", 1, "m"), pair("", "a", "b", 1, "m"), pair("", "", "a", 1, "m"), pair(strings.Repeat("q", 513), "a", "q", 1, "m")} {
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
	if smartSession(c, body, 1, "m") == "" || smartConversation(c, 1, "m") != "" {
		t.Fatal("cache must only affect affinity")
	}
	c.Request.Header.Add("session_id", "A")
	c.Request.Header.Add("session_id", "B")
	if smartSession(c, body, 1, "m") != "" || smartConversation(c, 1, "m") != "" {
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
