package routes

import (
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func smartKeySettings(c *gin.Context) {
	if !fullLeyiaAdmin(c) {
		return
	}
	e := smartkey.Current()
	v, err := e.Control()
	if c.Request.Method == http.MethodPut {
		var in struct {
			Enabled  *bool  `json:"enabled"`
			Revision *int64 `json:"revision"`
		}
		if c.ShouldBindJSON(&in) != nil || in.Enabled == nil || in.Revision == nil || *in.Revision < 0 {
			response.Error(c, 400, "Invalid preferences")
			return
		}
		v, err = e.SaveControl(c.Request.Context(), smartkey.Control{Enabled: *in.Enabled, Revision: *in.Revision})
	}
	if errors.Is(err, smartkey.ErrConflict) {
		response.Error(c, 409, "Reload settings")
		return
	}
	if err != nil {
		response.Error(c, 503, "Smart keys unavailable")
		return
	}
	response.Success(c, v)
}
