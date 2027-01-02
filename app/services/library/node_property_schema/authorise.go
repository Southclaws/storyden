package node_property_schema

import (
	"context"

	"github.com/Southclaws/fault"
	"github.com/Southclaws/fault/fctx"
	"github.com/Southclaws/fault/fmsg"

	"github.com/Southclaws/storyden/app/resources/library/node_properties"
	"github.com/Southclaws/storyden/app/resources/rbac"
	"github.com/Southclaws/storyden/app/services/authentication/session"
	"github.com/Southclaws/storyden/internal/ent/predicate"
)

func Authorise(ctx context.Context, schemas *node_properties.SchemaWriter, scope predicate.Node) error {
	accountID, err := session.GetAccountID(ctx)
	if err != nil {
		return fault.Wrap(err, fctx.With(ctx))
	}

	return session.Authorise(ctx, func() error {
		foreign, err := schemas.HasForeignPages(ctx, accountID, scope)
		if err != nil {
			return fault.Wrap(err, fctx.With(ctx))
		}

		if foreign {
			return fault.Wrap(rbac.ErrPermissions,
				fctx.With(ctx),
				fmsg.WithDesc("shared schema", "These properties are shared with other members' pages. Only the owner of the parent page or members with the Manage Library permission may add, change or remove them."))
		}

		return nil
	}, rbac.PermissionManageLibrary)
}
