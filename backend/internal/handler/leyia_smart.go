package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func (h *APIKeyHandler) SmartKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Authentication required")
		return
	}
	user := subject.UserID
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.Error(c, 400, "Invalid key ID")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	key, err := h.apiKeyService.GetByID(ctx, id)
	if err != nil || key == nil || key.UserID != user {
		response.Error(c, 404, "Key not found")
		return
	}
	e := smartkey.Current()
	control, err := e.Control()
	if err != nil {
		response.Error(c, 503, "Smart keys unavailable")
		return
	}
	var current int64
	if key.GroupID != nil {
		current = *key.GroupID
	}
	if c.Request.Method == http.MethodPut {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
		var input struct {
			Expected *int64           `json:"expected_group"`
			Policy   *smartkey.Policy `json:"policy"`
		}
		if c.ShouldBindJSON(&input) != nil || input.Policy == nil {
			response.Error(c, 400, "Invalid policy")
			return
		}
		p := *input.Policy
		if strings.HasSuffix(c.FullPath(), "/v2") != (input.Expected != nil) {
			response.Error(c, 400, "Expected group required")
			return
		}
		if input.Expected != nil && *input.Expected != current {
			response.Error(c, 409, "Group changed. Reload first.")
			return
		}
		err = h.apiKeyService.SaveSmartPolicy(ctx, e, key, p, input.Expected)
		if err == nil && p.Enabled {
			current = p.Primary
		}
		switch {
		case errors.Is(err, smartkey.ErrUnsafeDisable):
			response.Error(c, 400, "The current base is inactive or unauthorized. Rebind to an accessible group before disabling.")
			return
		case errors.Is(err, smartkey.ErrInvalid):
			response.Error(c, 400, "Choose compatible authorized groups and valid strategy")
			return
		case errors.Is(err, smartkey.ErrConflict):
			response.Error(c, 409, "Primary group or policy changed. Reload and retry.")
			return
		case err != nil:
			response.Error(c, 503, "Unable to save. Reload before retrying.")
			return
		}
	}
	p, err := e.Read(ctx, user, id)
	if err != nil {
		response.Error(c, 503, "Smart keys unavailable")
		return
	}
	report, err := e.Report(ctx, user, id)
	if err != nil {
		response.Error(c, 503, "Report unavailable")
		return
	}
	result := gin.H{"available": control.Enabled, "contract": 2, "base_group_id": current, "policy": p, "report": report}
	// Only disclose the type of the key's own retired binding. No catalogue or
	// unauthorized target is returned. Replacement candidates come from the user's list.
	if key.Group != nil && key.Group.ID == current && !key.Group.IsActive() {
		result["inactive_base"] = gin.H{"platform": key.Group.Platform, "subscription_type": key.Group.SubscriptionType}
	}
	response.Success(c, result)
}

func (h *APIKeyHandler) SmartKeyIndex(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Authentication required")
		return
	}
	e := smartkey.Current()
	control, err := e.Control()
	if err != nil {
		response.Error(c, 503, "Smart keys unavailable")
		return
	}
	active := map[int64]string{}
	for _, id := range c.QueryArray("id") {
		k, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			continue
		}
		if p, on := e.Active(subject.UserID, k); on {
			active[k] = p.Strategy
		}
	}
	response.Success(c, gin.H{"available": control.Enabled, "contract": 2, "active": active})
}

// LeyiaTerminalStatus reads the gateway's existing bounded SSE probe before
// outer Ops middleware finalizes it. No second writer or response capture.
func (w *opsCaptureWriter) LeyiaTerminalStatus() int {
	state, _ := w.lockActive()
	if state == nil {
		return 0
	}
	defer state.mu.RUnlock()
	if !state.terminalFound && (state.frameTruncated || !isOpsTerminalSSEFrame(state.probe)) {
		return 0
	}
	parsed := state.terminalError
	if terminal, ok := parseOpsSSEFailure(state.probe); ok {
		parsed = terminal
	}
	return inferStreamFailureStatus(state.ctx, parsed)
}
