package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/fx"

	"github.com/Southclaws/storyden/app/resources/settings"
	"github.com/Southclaws/storyden/app/services/authentication/session"
	robot_tools "github.com/Southclaws/storyden/app/services/semdex/robot/tools"
	"github.com/Southclaws/storyden/app/transports/http/middleware/headers"
	"github.com/Southclaws/storyden/app/transports/http/middleware/limiter"
	"github.com/Southclaws/storyden/app/transports/http/middleware/origin"
	"github.com/Southclaws/storyden/app/transports/http/middleware/reqlog"
	"github.com/Southclaws/storyden/app/transports/http/middleware/session_cookie"
	"github.com/Southclaws/storyden/internal/config"
	"github.com/Southclaws/storyden/internal/infrastructure/httpserver"
)

func MountMCP(
	lc fx.Lifecycle,
	ctx context.Context,
	logger *slog.Logger,
	cfg config.Config,

	settings *settings.SettingsRepository,
	registry *robot_tools.Registry,

	mux *http.ServeMux,

	// NOTE: This is duplicated from the OpenAPI router because there's an issue
	// in the OpenAPI codegen that makes mounting it on a sub-router difficult.
	// Eventually, when that's fixed, middleware can be declared once at root.
	ri *headers.Middleware,
	co *origin.Middleware,
	lo *reqlog.Middleware,
	cj *session_cookie.Jar,
	rl *limiter.Middleware,
) {
	if !cfg.MCPEnabled {
		return
	}

	lc.Append(fx.StartHook(func() error {
		set, err := settings.Get(ctx)
		if err != nil {
			return err
		}

		title := set.Title.Or("Storyden")

		mcpServer := sdkmcp.NewServer(&sdkmcp.Implementation{
			Name:       serverName(cfg.PublicWebAddress.Hostname()),
			Title:      title,
			Version:    config.Version,
			WebsiteURL: cfg.PublicWebAddress.String(),
		}, nil)

		allTools, err := registry.GetTools(ctx)
		if err != nil {
			return err
		}

		for _, t := range allTools {
			if !shouldExportTool(t) {
				continue
			}

			bindTool(logger, mcpServer, t)
		}

		// Each call must use the current HTTP request's session permissions.
		handler := sdkmcp.NewStreamableHTTPHandler(func(r *http.Request) *sdkmcp.Server {
			return mcpServer
		}, &sdkmcp.StreamableHTTPOptions{Stateless: true})

		resourceMetadataURL := ""
		if cfg.OAuthEnabled {
			resourceMetadataURL = strings.TrimSuffix(cfg.PublicAPIAddress.String(), "/") + "/.well-known/oauth-protected-resource/mcp"
		}

		applied := httpserver.Apply(handler,
			ri.WithHeaderContext(),
			co.WithCORS(),
			lo.WithLogger(),
			cj.WithAuth(),
			rl.WithRequestSizeLimiter(),
			rl.WithRateLimit(),
			withStrictAuthMCP(resourceMetadataURL),
		)

		mux.Handle("/mcp", applied)
		mux.Handle("/mcp/", applied)

		return nil
	}))
}

// bindTool registers a robot tool with the MCP server using the tool's schema
// definition and Handler function.
func bindTool(logger *slog.Logger, s *sdkmcp.Server, t *robot_tools.Tool) {
	def := t.Definition

	s.AddTool(&sdkmcp.Tool{
		Name:         def.Name,
		Title:        def.Title,
		Description:  def.Description,
		InputSchema:  normaliseToolSchema(def.InputSchema),
		OutputSchema: normaliseToolSchema(def.OutputSchema),
		Annotations: &sdkmcp.ToolAnnotations{
			Title:           def.Title,
			ReadOnlyHint:    def.Annotations.ReadOnlyHint,
			DestructiveHint: &def.Annotations.DestructiveHint,
			IdempotentHint:  def.Annotations.IdempotentHint,
			OpenWorldHint:   &def.Annotations.OpenWorldHint,
		},
	}, func(ctx context.Context, req *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		ctx = robot_tools.ContextWithToolAudience(ctx, robot_tools.ToolAudienceMCP)

		if err := robot_tools.Authorise(ctx, def); err != nil {
			res := &sdkmcp.CallToolResult{}
			res.SetError(err)
			return res, nil
		}

		args := req.Params.Arguments
		if args == nil {
			args = json.RawMessage(`{}`)
		}

		result, err := callToolHandler(ctx, logger, t, args)
		if err != nil {
			res := &sdkmcp.CallToolResult{}
			res.SetError(err)
			return res, nil
		}

		// Unmarshal the JSON result into structured content.
		var structured any
		if err := json.Unmarshal(result, &structured); err != nil {
			// If unmarshal fails, return as text (shouldn't happen if Handler is correct).
			return &sdkmcp.CallToolResult{
				Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: string(result)}},
			}, nil
		}

		return &sdkmcp.CallToolResult{
			StructuredContent: structured,
		}, nil
	})
}

// callToolHandler runs a tool's Handler and turns a panic into an error. The MCP
// SDK runs each call in its own goroutine, which the HTTP middleware's recovery
// does not cover, so without this a panic would stop the whole process.
func callToolHandler(ctx context.Context, logger *slog.Logger, t *robot_tools.Tool, args json.RawMessage) (result json.RawMessage, err error) {
	defer func() {
		if recovery := recover(); recovery != nil {
			logger.Error("mcp tool panic",
				slog.String("tool", t.Definition.Name),
				slog.Any("error", recovery),
				slog.String("trace", string(debug.Stack())),
			)

			result = nil
			err = fmt.Errorf("internal error in tool %s", t.Definition.Name)
		}
	}()

	return t.Handler(ctx, args)
}

func shouldExportTool(t *robot_tools.Tool) bool {
	if t == nil || t.Definition == nil {
		return false
	}

	if t.Definition.Internal || t.IsClientTool || t.Handler == nil {
		return false
	}

	// External MCP tools are available to Robots through the tool registry, but
	// Storyden's own MCP server should not re-export third-party MCP servers.
	return !strings.HasPrefix(t.Definition.Name, "mcp:")
}

func normaliseToolSchema(schema any) json.RawMessage {
	if schema == nil {
		return defaultObjectSchema()
	}

	b, err := json.Marshal(schema)
	if err != nil {
		return defaultObjectSchema()
	}

	var object map[string]any
	if err := json.Unmarshal(b, &object); err != nil {
		return defaultObjectSchema()
	}

	if schemaType, ok := object["type"].(string); ok && schemaType == "object" {
		return b
	}

	return defaultObjectSchema()
}

func defaultObjectSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","additionalProperties":true}`)
}

// withStrictAuthMCP is middleware for MCP-specific authentication checks. MCP
// is fully behind auth so any requests require either a session cookie or an
// access key.
func withStrictAuthMCP(resourceMetadataURL string) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			acc, err := session.GetAccount(r.Context())
			if err != nil {
				challenge := "Bearer"
				if resourceMetadataURL != "" {
					challenge += ` resource_metadata="` + resourceMetadataURL + `"`
				}
				w.Header().Set("WWW-Authenticate", challenge)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			if acc.IsSuspended() {
				w.WriteHeader(http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
