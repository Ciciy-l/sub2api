package view

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

type fake struct{ calls int }

func (*fake) TryRecord(hooks.Key, hooks.Snapshot) {}
func (f *fake) Lookup(_ context.Context, keys []hooks.Key) map[hooks.Key]hooks.Fields {
	f.calls++
	n := int64(0)
	return map[hooks.Key]hooks.Fields{keys[0]: {RequestBodyBytes: &n, Admin: hooks.AdminFields{UpstreamAttempts: ptr64(3), UpstreamRequestBodyBytes: ptr64(901)}}}
}
func ptr64(n int64) *int64 { return &n }
func TestLeyiaPageIsolation(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/v1/usage", nil)
	f := &fake{}
	stop, ok := hooks.RegisterWith(f, hooks.Options{Body: true, Attempts: true, UpstreamBytes: true})
	require.True(t, ok)
	defer stop()
	user := []dto.UsageLog{{ID: 5, UserID: 2, Model: "A"}, {ID: 6, UserID: 2, Model: "B"}}
	require.Equal(t, user, UserPage(c, user))
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 3})
	require.Equal(t, user, UserPage(c, user))
	require.Equal(t, &user[0], UserItem(c, &user[0]))
	require.Zero(t, f.calls)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
	b, err := json.Marshal(UserPage(c, user))
	require.NoError(t, err)
	require.NotContains(t, string(b), "upstream_")
	require.Equal(t, 1, f.calls)
	var out []map[string]any
	require.NoError(t, json.Unmarshal(b, &out))
	require.Equal(t, float64(0), out[0]["request_body_bytes"])
	require.NotContains(t, out[1], "request_body_bytes")
	require.Equal(t, "B", out[1]["model"])
	b, err = json.Marshal(UserItem(c, &user[0]))
	require.NoError(t, err)
	require.Contains(t, string(b), "\"request_body_bytes\":0")
	require.NotContains(t, string(b), "upstream_")
	a := []dto.AdminUsageLog{{UsageLog: user[0]}}
	b, err = json.Marshal(AdminPage(c, a))
	require.NoError(t, err)
	require.Contains(t, string(b), "\"request_body_bytes\":0")
	require.Contains(t, string(b), "\"upstream_attempts\":3")
	require.Contains(t, string(b), "\"upstream_request_body_bytes\":901")
	require.Equal(t, 3, f.calls)
	c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{Policy: adminaccess.Policy{GlobalPermissions: []string{"usage.read"}}}))
	require.Equal(t, a, AdminPage(c, a))
	require.Equal(t, 3, f.calls)
}

// Simulate a restart with every prior metric populated and a narrower policy.
// A disabled field must stay hidden even on historical records.
func TestLeyiaHistoricalVisibility(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/v1/usage", nil)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 2})
	row := dto.UsageLog{ID: 3, UserID: 2}
	for mask := range 8 {
		opt := hooks.Options{Body: mask&1 != 0, Attempts: mask&2 != 0, UpstreamBytes: mask&4 != 0}
		f := &fake{}
		stop, ok := hooks.RegisterWith(f, opt)
		require.Equal(t, mask != 0, ok)
		page, err := json.Marshal(UserPage(c, []dto.UsageLog{row}))
		require.NoError(t, err)
		detail, err := json.Marshal(UserItem(c, &row))
		require.NoError(t, err)
		if !opt.Body {
			require.Zero(t, f.calls)
		}
		admin, err := json.Marshal(AdminPage(c, []dto.AdminUsageLog{{UsageLog: row}}))
		require.NoError(t, err)
		for i, b := range [][]byte{page, detail, admin} {
			var fields map[string]any
			if i == 1 {
				require.NoError(t, json.Unmarshal(b, &fields))
			} else {
				var rows []map[string]any
				require.NoError(t, json.Unmarshal(b, &rows))
				fields = rows[0]
			}
			_, body := fields["request_body_bytes"]
			_, tries := fields["upstream_attempts"]
			_, size := fields["upstream_request_body_bytes"]
			require.Equal(t, opt.Body, body)
			require.Equal(t, i == 2 && opt.Attempts, tries)
			require.Equal(t, i == 2 && opt.UpstreamBytes, size)
		}
		if ok {
			stop()
		}
	}
}
