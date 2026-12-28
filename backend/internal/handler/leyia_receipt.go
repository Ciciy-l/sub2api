package handler

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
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
		response.Success(c, gin.H{"id": id, "contract": 2, "verified": r.Hash != nil})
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
	// An explicit GET identifies an operation, never verifies a draft. The
	// read-only POST verifies every field using the same canonical encoding
	// as creation. No credential, payload or digest is returned to the caller.
	if c.Request.Method == http.MethodPost {
		var req CreateAPIKeyRequest
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		if err := c.ShouldBindJSON(&req); err != nil || validateAPIKeyCreateRequest(req) != nil {
			response.BadRequest(c, "Invalid creation snapshot")
			return
		}
		r, err := creationReceipt(req)
		if err != nil {
			response.BadRequest(c, "Invalid creation snapshot")
			return
		}
		if !serveSmartReceipt(c, subject.UserID, r) {
			response.Error(c, 404, "No receipt yet")
		}
		return
	}
	// Older pages treated any successful lookup as confirmation of an
	// edited draft, even when verified=false. Never return an ID to them.
	if intent := c.QueryArray("intent"); len(intent) != 1 || intent[0] != "lookup" {
		response.Error(c, http.StatusConflict, "Refresh the page to check the original creation. The current draft has not been verified.")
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

func creationReceipt(req CreateAPIKeyRequest) (smartkey.Receipt, error) {
	if req.Smart == nil || !smartOperation.MatchString(req.SmartRequestID) {
		return smartkey.Receipt{}, smartkey.ErrInvalid
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return smartkey.Receipt{}, err
	}
	sum := sha256.Sum256(raw)
	return smartkey.Receipt{ID: req.SmartRequestID, Hash: sum[:]}, nil
}

func (h *APIKeyHandler) createSmartOnce(c *gin.Context, user int64, req CreateAPIKeyRequest, input service.CreateAPIKeyRequest) {
	c.Header("Cache-Control", "no-store")
	receipt, err := creationReceipt(req)
	if err != nil {
		response.BadRequest(c, "Invalid smart creation")
		return
	}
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
