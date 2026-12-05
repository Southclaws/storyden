package pluginbuilder

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/xid"
	"github.com/stretchr/testify/require"

	"github.com/Southclaws/storyden/app/resources/account"
	"github.com/Southclaws/storyden/app/resources/rbac"
	"github.com/Southclaws/storyden/app/services/authentication/session"
	"github.com/Southclaws/storyden/app/services/semdex/robot/workspaceprovider"
	localworkspace "github.com/Southclaws/storyden/app/services/semdex/robot/workspaceprovider/local"
	"github.com/Southclaws/storyden/app/services/semdex/robot/workspacestate"
)

func newCodeExecutionWorkspace(t *testing.T, ctx context.Context) (workspaceprovider.Workspace, string) {
	t.Helper()
	dir := t.TempDir()
	workspace, err := localworkspace.NewWorkspace(dir)
	require.NoError(t, err)

	marker := filepath.Join(t.TempDir(), "executed")
	writeWorkspaceFile(t, ctx, workspace, "go.mod", "module example.com/plugin\n\ngo 1.21\n")
	writeWorkspaceFile(t, ctx, workspace, "plugin_test.go", `package plugin

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	_ = os.WriteFile(`+"`"+marker+"`"+`, []byte("ran"), 0o600)
	os.Exit(m.Run())
}
`)
	return workspace, marker
}

func memberContext(perms ...rbac.Permission) context.Context {
	return session.WithAccountPermissions(context.Background(), account.Account{ID: account.AccountID(xid.New())}, rbac.NewList(perms...))
}

func TestGoTestRequiresAdministrator(t *testing.T) {
	ctx := memberContext(rbac.PermissionUseRobots, rbac.PermissionManageRobots)
	workspace, marker := newCodeExecutionWorkspace(t, ctx)
	agent := &Agent{workspace: workspace}

	_, err := agent.GoTest(ctx, GoTestInput{})
	require.ErrorIs(t, err, errCodeExecutionRequiresAdministrator)
	require.NoFileExists(t, marker)

	result, err := agent.Validate(ctx, ValidateInput{})
	require.NoError(t, err)
	require.False(t, result.Success)
	requireValidationCheck(t, result.Checks, "go_test", false)
	require.NoFileExists(t, marker)
}

func TestGoTestRequiresSession(t *testing.T) {
	ctx := context.Background()
	workspace, marker := newCodeExecutionWorkspace(t, ctx)
	agent := &Agent{workspace: workspace}

	_, err := agent.GoTest(ctx, GoTestInput{})
	require.ErrorIs(t, err, errCodeExecutionRequiresAdministrator)
	require.NoFileExists(t, marker)
}

func TestGoTestRunsForAdministrator(t *testing.T) {
	ctx := memberContext(rbac.PermissionAdministrator)
	workspace, marker := newCodeExecutionWorkspace(t, ctx)
	agent := &Agent{workspace: workspace}

	result, err := agent.GoTest(ctx, GoTestInput{})
	require.NoError(t, err)
	require.True(t, result.Success, result.Output)
	content, err := os.ReadFile(marker)
	require.NoError(t, err)
	require.Equal(t, "ran", string(content))
}

func TestRunBashRequiresAdministratorEvenWhenWorkspaceAllowsUntrustedCommands(t *testing.T) {
	state := map[string]any{
		workspacestate.WorkspaceStateKey: map[string]any{
			"workspace_id":             xid.New().String(),
			"workspace_instance_id":    xid.New().String(),
			"provider":                 "local",
			"provider_state":           map[string]any{},
			"allow_untrusted_commands": true,
			"metadata":                 map[string]any{},
		},
	}
	marker := filepath.Join(t.TempDir(), "executed")

	member := newPluginBuilderTestContext(state)
	member.Context = memberContext(rbac.PermissionUseRobots, rbac.PermissionManageRobots)
	workspace, err := localworkspace.NewWorkspace(t.TempDir())
	require.NoError(t, err)
	agent := &Agent{workspace: workspace}

	_, err = agent.RunBash(member, RunBashInput{Command: "touch " + marker})
	require.ErrorIs(t, err, errCodeExecutionRequiresAdministrator)
	require.NoFileExists(t, marker)

	admin := newPluginBuilderTestContext(state)
	admin.Context = memberContext(rbac.PermissionAdministrator)
	result, err := agent.RunBash(admin, RunBashInput{Command: "touch " + marker})
	require.NoError(t, err)
	require.True(t, result.Success, result.Output)
	require.FileExists(t, marker)
}
