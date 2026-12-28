package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func ProvideSmartKeyAuth(s *service.APIKeyService, subs *service.SubscriptionService, cfg *config.Config, pricing *service.ModelPricingResolver, scheduler *service.SchedulerSnapshotService) APIKeyAuthMiddleware {
	s.SetSmartRouting(&service.SmartRouting{Pricing: pricing, Scheduler: scheduler})
	return NewAPIKeyAuthMiddleware(s, subs, cfg)
}

// A smart key cannot silently fall back to the primary for unsupported billable
// endpoints. Read-only catalog, usage, and billing calls retain primary semantics.
func smartRequest(c *gin.Context) bool {
	path := c.Request.URL.Path
	if c.Request.Method == http.MethodPost {
		switch path {
		case "/v1/chat/completions", "/chat/completions", "/v1/responses", "/responses", "/backend-api/codex/responses", "/v1/messages", "/messages", "/v1/responses/compact", "/responses/compact", "/backend-api/codex/responses/compact":
			return true
		}
		return strings.HasPrefix(path, "/v1beta/models/") && (strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent"))
	}
	return false
}

// Keep the historical precedence for clients supplying multiple headers.
// A repeated field containing contradictory IDs is ambiguous, not evidence
// of a conversation. Both affinity and reporting use this exact decision.
func explicitSession(c *gin.Context) (string, bool) {
	for _, name := range []string{"session_id", "x-session-id", "conversation_id"} {
		var id string
		for _, raw := range c.Request.Header.Values(name) {
			v := strings.TrimSpace(raw)
			if v == "" || len(v) > 512 {
				continue
			}
			if strings.Contains(v, ",") || (id != "" && id != v) {
				return "", true
			}
			id = v
		}
		if id != "" {
			return id, true
		}
	}
	return "", false
}

func smartSession(c *gin.Context, body []byte, key int64, model string) string {
	value, found := explicitSession(c)
	if !found {
		for _, candidate := range []string{gjson.GetBytes(body, "prompt_cache_key").String(), gjson.GetBytes(body, "metadata.user_id").String()} {
			if candidate != "" && len(candidate) <= 512 {
				value = candidate
				break
			}
		}
	}
	if value == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s", key, model, value))))
}

// A process-local pseudonym, not a credential or a user identifier. We cannot
// infer a conversation from a shared prompt cache or a metadata.user_id.
var conversationSalt = func() (s [32]byte) {
	// crypto/rand.Read always fills the buffer or terminates the process.
	_, _ = rand.Read(s[:])
	return s
}()

func smartConversation(c *gin.Context, key int64, model string) string {
	value, _ := explicitSession(c)
	if value == "" {
		return ""
	}
	mac := hmac.New(sha256.New, conversationSalt[:])
	fmt.Fprintf(mac, "%d:%d:%s:%s", key, len(model), model, value)
	return fmt.Sprintf("%x", mac.Sum(nil))
}

func routeSmart(c *gin.Context, s *service.APIKeyService, subs *service.SubscriptionService, k *service.APIKey) (*service.APIKey, func()) {
	e := smartkey.Current()
	p, ok, known := e.Lookup(k.UserID, k.ID)
	if !ok && known {
		return k, nil
	}
	reject := func(code int, msg string) (*service.APIKey, func()) {
		groupModelAllowlistErrorWriter(c)(c, code, msg)
		c.Abort()
		return nil, nil
	}
	if !ok || p.Validate() != nil {
		return reject(503, "Smart key preferences unavailable")
	}
	if !smartRequest(c) {
		if c.Request.Method == http.MethodGet && !isResponsesWebSocketRoute(c) && !strings.Contains(c.Request.URL.Path, "realtime") {
			return k, nil
		}
		if c.Request.URL.Path == "/v1/messages/count_tokens" {
			return k, nil
		}
		return reject(400, "Smart key requires a supported HTTP text inference endpoint")
	}
	control, err := e.Control()
	if err != nil || !control.Enabled {
		return reject(503, "Smart routing is paused")
	}
	body, err := httputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		if !RejectRequestBodyReadError(c, "smart_key", err) {
			AbortWithRequestBodyReadFailure(c, "smart_key", err)
		}
		return nil, nil
	}
	requestmodel.ResetRequestBody(c.Request, body)
	model := groupModelAllowlistModelFromParams(c)
	if model == "" {
		for _, v := range requestmodel.FromBodyCandidates(c.FullPath(), c.GetHeader("Content-Type"), body) {
			if model != "" && model != v {
				return reject(400, "Conflicting model names")
			}
			model = v
		}
	}
	if model == "" || len(model) > 160 {
		return reject(400, "Smart key requires a model")
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	rid, _ := ctx.Value(ctxkey.ClientRequestID).(string)
	event := smartkey.Event{Ref: fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s", k.ID, rid)))), Key: k.ID, User: k.UserID, Model: model, Session: smartSession(c, body, k.ID, model), Conversation: smartConversation(c, k.ID, model)}
	effort := gjson.GetBytes(body, "reasoning.effort").String()
	if effort == "" {
		effort = gjson.GetBytes(body, "reasoning_effort").String()
	}
	routed, event, err := s.RouteSmart(ctx, e, k, p, event, gjson.GetBytes(body, "service_tier").String(), effort, subs)
	if err != nil {
		return reject(503, "No eligible group for this model within smart key limits")
	}
	SetOpsFallbackAPIKey(c, routed)
	return routed, func() {
		if c.Request.Context().Err() == nil {
			e.Finish(event, c.Writer.Status())
		}
	}
}
