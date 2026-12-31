package middleware

import (
	"context"
	"crypto/sha256"
	"errors"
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
	if cfg != nil {
		smartkey.ConfigureReportingKey(cfg.JWT.Secret)
	}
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

// The authenticated key has not yet been published to Gin at this point.
// Resolve the same protocol-specific header as usage without mutating auth.
func smartIdentity(c *gin.Context, body []byte, k *service.APIKey, model string) (string, string) {
	source := c
	if k.Group != nil && k.Group.Platform == service.PlatformGrok {
		ctx := service.WithResolvedTargetPlatform(c.Request.Context(), k.Group.Platform)
		source = &gin.Context{Request: c.Request.WithContext(ctx)}
	}
	return smartkey.Identity(c.Request.Header, service.ExtractClientSessionID(source), body, k.ID, model, time.Now())
}

func smartStatus(c *gin.Context) int {
	result := smartkey.Terminal{Wire: c.Writer.Status(), Canceled: c.Request.Context().Err() != nil}
	if result.Wire >= 200 && result.Wire < 300 && !result.Canceled {
		result.RequestScoped = service.IsOpsRequestScopedError(c) || service.HasOpsClientBusinessLimited(c)
		if failure, ok := service.GetOpsStreamError(c); ok && !failure.NonStream {
			result.HasMarker, result.Marked = true, failure.IntendedStatus
			result.RequestScoped = result.RequestScoped || failure.RequestScoped
		}
		if probe, ok := c.Writer.(interface{ LeyiaTerminalStatus() int }); ok {
			result.Captured = probe.LeyiaTerminalStatus()
		}
	}
	return result.Status()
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
	pin, tag := smartIdentity(c, body, k, model)
	event := smartkey.Event{Ref: fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s", k.ID, rid)))), Key: k.ID, User: k.UserID, Model: model, Session: pin, Conversation: tag}
	effort := gjson.GetBytes(body, "reasoning.effort").String()
	if effort == "" {
		effort = gjson.GetBytes(body, "reasoning_effort").String()
	}
	routed, event, err := s.RouteSmart(ctx, e, k, p, event, gjson.GetBytes(body, "service_tier").String(), effort, subs)
	if errors.Is(err, smartkey.ErrModelRestricted) {
		service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		const message = "Requested model is not enabled"
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/v1beta/") || strings.Contains(path, "/messages") {
			return reject(http.StatusNotFound, message)
		}
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": gin.H{"type": "model_not_found", "message": message}})
		return nil, nil
	}
	if err != nil {
		return reject(503, "No eligible group for this model within smart key limits")
	}
	SetOpsFallbackAPIKey(c, routed)
	return routed, func() {
		e.Finish(event, smartStatus(c))
	}
}
