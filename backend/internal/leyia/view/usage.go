// Package view augments authorized responses only. Never register a global
// JSON filter: the scoped administrator response is a separate allowlist.
package view

import (
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

type userRow struct {
	*dto.UsageLog
	hooks.Fields
}
type adminRow struct {
	*dto.AdminUsageLog
	hooks.Fields
	hooks.AdminFields
}

func UserPage(c *gin.Context, rows []dto.UsageLog) any {
	if !hooks.BodyEnabled() || len(rows) == 0 {
		return rows
	}
	sub, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || sub.UserID <= 0 {
		return rows
	}
	keys := make([]hooks.Key, 0, len(rows))
	for i := range rows {
		if rows[i].UserID != sub.UserID || rows[i].ID <= 0 {
			return rows
		}
		keys = append(keys, hooks.Key{ID: rows[i].ID, User: sub.UserID})
	}
	fields := hooks.Lookup(c.Request.Context(), keys)
	if len(fields) == 0 {
		return rows
	}
	out := make([]userRow, len(rows))
	for i := range rows {
		out[i] = userRow{&rows[i], fields[keys[i]]}
	}
	return out
}
func UserItem(c *gin.Context, row *dto.UsageLog) any {
	if !hooks.BodyEnabled() || row == nil || row.ID <= 0 {
		return row
	}
	sub, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || sub.UserID <= 0 || sub.UserID != row.UserID {
		return row
	}
	key := hooks.Key{ID: row.ID, User: sub.UserID}
	return userRow{row, hooks.Lookup(c.Request.Context(), []hooks.Key{key})[key]}
}

// Only the full admin handler calls AdminPage, after its permission checks.
func AdminPage(c *gin.Context, rows []dto.AdminUsageLog) any {
	if !hooks.Enabled() || len(rows) == 0 || adminaccess.RestrictedFromContext(c.Request.Context()) != nil {
		return rows
	}
	keys := make([]hooks.Key, len(rows))
	for i := range rows {
		keys[i] = hooks.Key{ID: rows[i].ID, User: rows[i].UserID}
	}
	fields := hooks.Lookup(c.Request.Context(), keys)
	if len(fields) == 0 {
		return rows
	}
	out := make([]adminRow, len(rows))
	for i := range rows {
		f := fields[keys[i]]
		out[i] = adminRow{&rows[i], f, f.Admin}
	}
	return out
}
