package handler

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

var smartOperation = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func serveSmartReceipt(c *gin.Context, user int64, r smartkey.Receipt) bool {
	id, err := smartkey.Current().Created(c.Request.Context(), user, r)
	switch {
	case errors.Is(err, smartkey.ErrConflict):
		response.Error(c, 409, "Creation request changed or key removed")
	case err != nil:
		response.Error(c, 503, "Receipt unavailable")
	case id == 0:
		return false
	default:
		response.Success(c, gin.H{"id": id, "contract": 2})
	}
	return true
}

func (h *APIKeyHandler) SmartReceipt(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "Authentication required")
		return
	}
	id := c.Query("operation")
	if !smartOperation.MatchString(id) {
		response.BadRequest(c, "Invalid operation")
		return
	}
	if !serveSmartReceipt(c, subject.UserID, smartkey.Receipt{ID: id}) {
		response.Error(c, 404, "No receipt yet")
	}
}

func (h *APIKeyHandler) createSmartOnce(c *gin.Context, user int64, req CreateAPIKeyRequest, input service.CreateAPIKeyRequest) {
	c.Header("Cache-Control", "no-store")
	if req.Smart == nil || !smartOperation.MatchString(req.SmartRequestID) {
		response.BadRequest(c, "Invalid smart creation")
		return
	}
	raw, err := json.Marshal(req)
	if err != nil {
		response.BadRequest(c, "Invalid smart creation")
		return
	}
	sum := sha256.Sum256(raw)
	receipt := smartkey.Receipt{ID: req.SmartRequestID, Hash: sum[:]}
	if serveSmartReceipt(c, user, receipt) {
		return
	}
	k, err := h.apiKeyService.Create(smartkey.WithReceipt(c.Request.Context(), receipt), user, input)
	if err != nil {
		// A concurrent winner may also have used the last quota or custom key.
		if !serveSmartReceipt(c, user, receipt) {
			response.ErrorFrom(c, err)
		}
		return
	}
	response.Success(c, gin.H{"id": k.ID, "contract": 2})
}
