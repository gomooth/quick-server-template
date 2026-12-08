package account_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	pkgmw "github.com/gomooth/pkg/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"server-api/internal/config"
	"server-api/internal/httpserver"
	"server-api/internal/registry"
	"server-api/modules"
	accountmw "server-api/modules/account/internal/middleware"
)

func TestPublicCacheFaceMiddlewareRegistered(t *testing.T) {
	registry.ResetForTest()
	accountmw.ResetHTTPCacheForTest()
	t.Cleanup(registry.ResetForTest)

	orig := config.Current().Server.User.Cache
	t.Cleanup(func() { config.Current().Server.User.Cache = orig })

	mr := miniredis.RunT(t)
	t.Cleanup(accountmw.ResetHTTPCacheForTest)

	config.Current().Server.User.Cache = config.HTTPCacheConfig{Enabled: false}
	modules.RegisterAll()

	factories := registry.PortMiddlewares(registry.PortUser)
	require.NotEmpty(t, factories, "user 端口面级件工厂应在册")
	for _, f := range factories {
		assert.Nil(t, f(), "用户端缓存未启用时各面级件工厂应返回 nil")
	}

	config.Current().Server.User.Cache = config.HTTPCacheConfig{
		Enabled:    true,
		Addr:       mr.Addr(),
		DefaultTTL: 60,
		Rules: []config.HTTPCacheRule{
			{Path: "/user/public/x", Scope: config.HTTPCacheScopePublic},
		},
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(pkgmw.HttpContext())
	httpserver.MountPortMiddlewares(r, registry.PortUser)

	runs := 0
	r.GET("/user/public/x", func(c *gin.Context) {
		runs++
		c.String(http.StatusOK, fmt.Sprintf("public:%d", runs))
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	doGet := func() (int, string) {
		resp, err := http.Get(srv.URL + "/user/public/x")
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(body)
	}

	code1, body1 := doGet()
	code2, body2 := doGet()
	assert.Equal(t, http.StatusOK, code1)
	assert.Equal(t, http.StatusOK, code2)
	assert.Equal(t, body1, body2)
	assert.Equal(t, 1, runs)

	keys := mr.Keys()
	sort.Strings(keys)
	assert.Equal(t, []string{"httpCache:user:GET:/user/public/x:"}, keys)
}
