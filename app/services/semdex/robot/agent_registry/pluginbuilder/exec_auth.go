package pluginbuilder

import (
	"context"

	"github.com/Southclaws/fault"
	"github.com/Southclaws/fault/ftag"

	"github.com/Southclaws/storyden/app/resources/rbac"
	"github.com/Southclaws/storyden/app/services/authentication/session"
)

var errCodeExecutionRequiresAdministrator = fault.New("running plugin code requires the administrator permission", ftag.With(ftag.PermissionDenied))

func authoriseCodeExecution(ctx context.Context) error {
	if !session.HasContext(ctx) {
		return fault.Wrap(errCodeExecutionRequiresAdministrator, ftag.With(ftag.Unauthenticated))
	}
	if err := session.Authorise(ctx, nil, rbac.PermissionAdministrator); err != nil {
		return fault.Wrap(errCodeExecutionRequiresAdministrator, ftag.With(ftag.PermissionDenied))
	}
	return nil
}
