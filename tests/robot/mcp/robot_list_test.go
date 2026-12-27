package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rs/xid"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Southclaws/storyden/app/resources/account/account_writer"
	"github.com/Southclaws/storyden/app/resources/robot/model_ref"
	"github.com/Southclaws/storyden/app/resources/robot/robot_writer"
	"github.com/Southclaws/storyden/app/resources/seed"
	mcptransport "github.com/Southclaws/storyden/app/transports/mcp"
	"github.com/Southclaws/storyden/internal/config"
	"github.com/Southclaws/storyden/internal/integration"
	"github.com/Southclaws/storyden/internal/integration/e2e"
	storydenmcp "github.com/Southclaws/storyden/lib/mcp"
)

func TestRobotListLimitIsBounded(t *testing.T) {
	t.Parallel()

	integration.Test(t, &config.Config{MCPEnabled: true}, e2e.Setup(), mcptransport.Build(), fx.Invoke(func(
		lc fx.Lifecycle,
		root context.Context,
		server *httptest.Server,
		sessions *e2e.SessionHelper,
		aw *account_writer.Writer,
		robots *robot_writer.Writer,
	) {
		lc.Append(fx.StartHook(func() {
			adminCtx, admin := e2e.WithAccount(root, aw, seed.Account_001_Odin)

			request, err := http.NewRequestWithContext(root, http.MethodPost, server.URL+"/mcp", nil)
			require.NoError(t, err)
			require.NoError(t, sessions.WithSession(adminCtx)(root, request))

			jar, err := cookiejar.New(nil)
			require.NoError(t, err)
			jar.SetCookies(request.URL, request.Cookies())

			client := mcp.NewClient(&mcp.Implementation{Name: "robot-list-test", Version: "v1"}, nil)
			connection, err := client.Connect(root, &mcp.StreamableClientTransport{
				Endpoint:             request.URL.String(),
				HTTPClient:           &http.Client{Jar: jar},
				DisableStandaloneSSE: true,
			}, nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = connection.Close() })

			list := func(t *testing.T, limit int) int {
				t.Helper()

				result, err := connection.CallTool(root, &mcp.CallToolParams{
					Name:      "robot_list",
					Arguments: map[string]any{"limit": limit},
				})
				require.NoError(t, err)

				content, err := json.Marshal(result.StructuredContent)
				require.NoError(t, err)
				require.False(t, result.IsError, "%s", content)

				var output storydenmcp.ToolRobotListOutput
				require.NoError(t, json.Unmarshal(content, &output))

				return len(output.Robots)
			}

			// With no Robots, a negative limit used to panic in the pagination.
			require.Equal(t, 0, list(t, -1))

			model, err := model_ref.ParseID("mock/test")
			require.NoError(t, err)

			for range 3 {
				_, err := robots.Create(root, "robot-"+xid.New().String(), "", "playbook", model, admin.ID)
				require.NoError(t, err)
			}

			require.Equal(t, 1, list(t, -1))
			require.Equal(t, 1, list(t, 0))
			require.Equal(t, 2, list(t, 2))
			require.GreaterOrEqual(t, list(t, 1000), 3)
		}))
	}))
}
