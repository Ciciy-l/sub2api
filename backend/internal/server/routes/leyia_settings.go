package routes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia"
	"github.com/Wei-Shaw/sub2api/internal/leyia/officialstatus"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func fullLeyiaAdmin(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if c.GetString("auth_method") != "jwt" || c.GetString(string(middleware.ContextKeyUserRole)) != service.RoleAdmin || adminaccess.FromContext(c.Request.Context()) != nil {
		response.Error(c, 403, "Full administrator session required")
		return false
	}
	return true
}
func leyiaSettings(c *gin.Context) {
	if !fullLeyiaAdmin(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	var v leyia.Settings
	var err error
	if c.Request.Method == http.MethodGet {
		v, err = leyia.ReadSettings(ctx)
	} else {
		var in struct {
			Body     *bool
			Attempts *bool
			Upstream *bool
			Days     *int
			Revision *int64
		}
		dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Body == nil || in.Attempts == nil || in.Upstream == nil || in.Days == nil || in.Revision == nil {
			response.Error(c, 400, "Invalid extension settings")
			return
		}
		v, err = leyia.SaveSettings(ctx, *in.Revision, leyia.Config{Body: *in.Body, Attempts: *in.Attempts, Upstream: *in.Upstream, Days: *in.Days})
	}
	switch {
	case err == nil:
		response.Success(c, v)
	case errors.Is(err, leyia.ErrInvalid):
		response.Error(c, 400, "Invalid retention or revision")
	case errors.Is(err, leyia.ErrReadOnly):
		response.Error(c, 403, "Cleanup only")
	case errors.Is(err, leyia.ErrConflict):
		response.Error(c, 409, "Settings changed; reload")
	default:
		response.Error(c, 503, "Extension settings unavailable")
	}
}
func officialSettings(c *gin.Context) {
	if !fullLeyiaAdmin(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	var v officialstatus.Settings
	var err error
	if c.Request.Method == http.MethodGet {
		v, err = officialstatus.Read(ctx)
	} else {
		raw, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
		in, bad := officialstatus.Decode(raw, true)
		if e != nil || bad != nil {
			response.Error(c, 400, "Invalid official status settings")
			return
		}
		v, err = officialstatus.Save(ctx, in)
	}
	if errors.Is(err, officialstatus.ErrConflict) {
		response.Error(c, 409, "Settings changed; reload")
		return
	}
	if err != nil {
		response.Error(c, 503, "Extension settings unavailable")
		return
	}
	response.Success(c, v)
}
