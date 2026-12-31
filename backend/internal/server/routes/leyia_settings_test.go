package routes

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLeyiaSettingsGuard(t *testing.T) {
	for _, handle := range []gin.HandlerFunc{leyiaSettings, officialSettings, smartKeySettings} {
		for _, method := range []string{"GET", "PUT"} {
			for _, identity := range []string{"user", "scoped", "key", "admin"} {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(method, "/api/v1/admin/settings/leyia", strings.NewReader("{}"))
				c.Set("auth_method", "jwt")
				c.Set(string(middleware.ContextKeyUserRole), "admin")
				switch identity {
				case "user":
					c.Set(string(middleware.ContextKeyUserRole), "user")
				case "scoped":
					c.Request = c.Request.WithContext(adminaccess.WithPrincipal(context.Background(), &adminaccess.Principal{Policy: adminaccess.Policy{GlobalPermissions: []string{"settings.read", "settings.write"}}}))
				case "key":
					c.Set("auth_method", "admin_api_key")
				}
				handle(c)
				if identity != "admin" {
					require.Equal(t, 403, w.Code)
				} else if method == "PUT" {
					require.Equal(t, 400, w.Code)
				} else {
					require.Equal(t, 503, w.Code)
				}
			}
		}
	}
}
