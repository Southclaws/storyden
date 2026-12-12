package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Southclaws/storyden/app/resources/account/account_writer"
	"github.com/Southclaws/storyden/app/resources/seed"
	"github.com/Southclaws/storyden/app/transports/http/openapi"
	"github.com/Southclaws/storyden/internal/integration"
	"github.com/Southclaws/storyden/internal/integration/e2e"
	"github.com/Southclaws/storyden/tests"
)

func TestAuthenticationProviders(t *testing.T) {
	t.Parallel()

	integration.Test(t, nil, e2e.Setup(), fx.Invoke(func(
		lc fx.Lifecycle,
		root context.Context,
		server *httptest.Server,
		cl *openapi.ClientWithResponses,
		sh *e2e.SessionHelper,
		aw *account_writer.Writer,
	) {
		lc.Append(fx.StartHook(func() {
			t.Run("password_authentication_remains_available", func(t *testing.T) {
				providers, err := cl.AuthProviderListWithResponse(root)
				tests.Ok(t, err, providers)
				require.NotNil(t, providers.JSON200)

				foundPassword := false
				for _, provider := range providers.JSON200.Providers {
					assert.NotEqual(t, "phone_verify", provider.Provider)
					if provider.Provider == "password" {
						foundPassword = true
					}
				}

				assert.True(t, foundPassword)
			})

			t.Run("removed_phone_endpoints_are_unavailable", func(t *testing.T) {
				for _, endpoint := range []struct {
					method string
					path   string
					body   string
				}{
					{http.MethodPost, "/auth/phone", `{"identifier":"someone","phone_number":"+447700900000"}`},
					{http.MethodPut, "/auth/phone/someone", `{"code":"123456"}`},
				} {
					t.Run(endpoint.method, func(t *testing.T) {
						request, err := http.NewRequestWithContext(root, endpoint.method, server.URL+"/api"+endpoint.path, strings.NewReader(endpoint.body))
						require.NoError(t, err)
						request.Header.Set("Content-Type", "application/json")

						response, err := server.Client().Do(request)
						require.NoError(t, err)
						defer response.Body.Close()

						assert.Equal(t, http.StatusNotFound, response.StatusCode)
						assert.Empty(t, response.Cookies())
					})
				}
			})

			t.Run("phone_mode_cannot_be_enabled", func(t *testing.T) {
				adminCtx, _ := e2e.WithAccount(root, aw, seed.Account_001_Odin)
				adminSession := sh.WithSession(adminCtx)

				response, err := cl.AdminSettingsUpdateWithBodyWithResponse(root, "application/json", strings.NewReader(`{"authentication_mode":"phone"}`), adminSession)
				tests.Status(t, err, response, http.StatusBadRequest)
			})
		}))
	}))
}
