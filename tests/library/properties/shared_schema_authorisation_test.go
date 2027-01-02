package properties_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Southclaws/storyden/app/resources/account/account_writer"
	"github.com/Southclaws/storyden/app/resources/seed"
	"github.com/Southclaws/storyden/app/transports/http/openapi"
	"github.com/Southclaws/storyden/internal/integration"
	"github.com/Southclaws/storyden/internal/integration/e2e"
	"github.com/Southclaws/storyden/tests"
)

func TestSharedPropertySchemaAuthorisation(t *testing.T) {
	t.Parallel()

	integration.Test(t, nil, e2e.Setup(), fx.Invoke(func(
		lc fx.Lifecycle,
		ctx context.Context,
		cl *openapi.ClientWithResponses,
		sh *e2e.SessionHelper,
		aw *account_writer.Writer,
	) {
		lc.Append(fx.StartHook(func() {
			adminCtx, _ := e2e.WithAccount(ctx, aw, seed.Account_001_Odin)
			memberCtx, member := e2e.WithAccount(ctx, aw, seed.Account_003_Baldur)
			require.False(t, member.Admin)
			admin := sh.WithSession(adminCtx)
			attacker := sh.WithSession(memberCtx)
			published := openapi.VisibilityPublished

			for _, mode := range []string{"node_properties", "node_update", "schema_rename", "create_with_properties", "moved_to_own_page"} {
				t.Run(mode, func(t *testing.T) {
					parent, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{Name: "db-" + uuid.NewString(), Visibility: &published}, admin)
					tests.Ok(t, err, parent)
					victim, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{Name: "row-" + uuid.NewString(), Parent: &parent.JSON200.Slug, Visibility: &published}, admin)
					tests.Ok(t, err, victim)
					schema, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
						{Name: "price", Type: openapi.PropertyTypeNumber, Sort: "1"},
					}, admin)
					tests.Ok(t, err, schema)
					fid := schema.JSON200.Properties[0].Fid
					set, err := cl.NodeUpdatePropertiesWithResponse(ctx, victim.JSON200.Slug, openapi.NodeUpdatePropertiesJSONRequestBody{
						Properties: openapi.PropertyMutationList{{Fid: &fid, Name: "price", Value: "42"}},
					}, admin)
					tests.Ok(t, err, set)

					before, err := cl.NodeGetWithResponse(ctx, victim.JSON200.Slug, &openapi.NodeGetParams{})
					tests.Ok(t, err, before)
					require.Equal(t, "42", before.JSON200.Properties[0].Value)

					denied, err := cl.NodeUpdatePropertiesWithResponse(ctx, victim.JSON200.Slug, openapi.NodeUpdatePropertiesJSONRequestBody{Properties: openapi.PropertyMutationList{}}, attacker)
					require.NoError(t, err)
					require.Equal(t, 403, denied.StatusCode())
					deniedSchema, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{}, attacker)
					require.NoError(t, err)
					require.Equal(t, 403, deniedSchema.StatusCode())

					initial := openapi.NodeInitialProps{Name: "mine-" + uuid.NewString(), Parent: &parent.JSON200.Slug}
					if mode == "create_with_properties" {
						initial.Properties = &openapi.PropertyMutationList{}
					}
					mine, err := cl.NodeCreateWithResponse(ctx, initial, attacker)
					if mode == "create_with_properties" {
						require.NoError(t, err)
						require.Equal(t, 403, mine.StatusCode())
					} else {
						tests.Ok(t, err, mine)
					}

					switch mode {
					case "node_properties":
						r, err := cl.NodeUpdatePropertiesWithResponse(ctx, mine.JSON200.Slug, openapi.NodeUpdatePropertiesJSONRequestBody{Properties: openapi.PropertyMutationList{}}, attacker)
						require.NoError(t, err)
						require.Equal(t, 403, r.StatusCode())
					case "node_update":
						r, err := cl.NodeUpdateWithResponse(ctx, mine.JSON200.Slug, openapi.NodeMutableProps{Properties: &openapi.PropertyMutationList{}}, attacker)
						require.NoError(t, err)
						require.Equal(t, 403, r.StatusCode())
					case "moved_to_own_page":
						values, err := cl.NodeUpdatePropertiesWithResponse(ctx, mine.JSON200.Slug, openapi.NodeUpdatePropertiesJSONRequestBody{
							Properties: openapi.PropertyMutationList{{Fid: &fid, Name: "price", Value: "7"}},
						}, attacker)
						tests.Ok(t, err, values)
						adopt, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
							{Fid: &fid, Name: "price", Type: openapi.PropertyTypeNumber, Sort: "1"},
						}, admin)
						tests.Ok(t, err, adopt)
						own, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{Name: "own-" + uuid.NewString()}, attacker)
						tests.Ok(t, err, own)
						moved, err := cl.NodeUpdateWithResponse(ctx, mine.JSON200.Slug, openapi.NodeMutableProps{Parent: &own.JSON200.Slug}, attacker)
						tests.Ok(t, err, moved)
						r, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, own.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{}, attacker)
						require.NoError(t, err)
						require.Equal(t, 403, r.StatusCode())
						r2, err := cl.NodeUpdatePropertiesWithResponse(ctx, mine.JSON200.Slug, openapi.NodeUpdatePropertiesJSONRequestBody{Properties: openapi.PropertyMutationList{}}, attacker)
						require.NoError(t, err)
						require.Equal(t, 403, r2.StatusCode())
					case "schema_rename":
						r, err := cl.NodeUpdatePropertySchemaWithResponse(ctx, mine.JSON200.Slug, openapi.NodeUpdatePropertySchemaJSONRequestBody{
							{Fid: &fid, Name: "defaced", Type: openapi.PropertyTypeText, Sort: "1"},
						}, attacker)
						require.NoError(t, err)
						require.Equal(t, 403, r.StatusCode())
					}

					after, err := cl.NodeGetWithResponse(ctx, victim.JSON200.Slug, &openapi.NodeGetParams{})
					tests.Ok(t, err, after)
					require.Equal(t, before.JSON200.Properties, after.JSON200.Properties)
				})
			}
		}))
	}))
}
