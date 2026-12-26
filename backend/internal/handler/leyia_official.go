package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/leyia/officialstatus"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *ChannelMonitorV2Handler) OfficialStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.scopeFilter(c, &service.ChannelMonitorV2Filter{}, channelMonitorV2IsAdmin(c)) {
		return
	}
	rows, err := officialstatus.Snapshot()
	if err != nil {
		response.Error(c, 503, "Official status unavailable")
		return
	}
	response.Success(c, rows)
}
