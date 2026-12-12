package properties_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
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

func TestNodesPropertySchemas_Create(t *testing.T) {
	t.Parallel()

	integration.Test(t, nil, e2e.Setup(), fx.Invoke(func(
		lc fx.Lifecycle,
		ctx context.Context,
		cl *openapi.ClientWithResponses,
		sh *e2e.SessionHelper,
		aw *account_writer.Writer,
	) {
		lc.Append(fx.StartHook(func() {
			ctx, _ := e2e.WithAccount(ctx, aw, seed.Account_001_Odin)
			session := sh.WithSession(ctx)

			parentname := "parent"
			parentslug := parentname + uuid.NewString()
			parent, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name: parentname,
				Slug: &parentslug,
			}, session)
			tests.Ok(t, err, parent)

			// Add a child node

			name1 := "child-1"
			slug1 := name1 + uuid.NewString()
			node1, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name:   name1,
				Slug:   &slug1,
				Parent: &parent.JSON200.Slug,
			}, session)
			tests.Ok(t, err, node1)

			name2 := "child-2"
			slug2 := name2 + uuid.NewString()
			node2, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name:   name2,
				Slug:   &slug2,
				Parent: &parent.JSON200.Slug,
			}, session)
			tests.Ok(t, err, node2)

			name3 := "child-3"
			slug3 := name3 + uuid.NewString()
			node3, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name:   name3,
				Slug:   &slug3,
				Parent: &parent.JSON200.Slug,
			}, session)
			tests.Ok(t, err, node3)

			t.Run("schema", func(t *testing.T) {
				r := require.New(t)
				a := assert.New(t)

				res, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
					{Name: "weight", Type: openapi.PropertyTypeNumber, Sort: "1"},
				}, session)
				tests.Ok(t, err, res)

				parent, err := cl.NodeGetWithResponse(ctx, parent.JSON200.Slug, &openapi.NodeGetParams{}, session)
				tests.Ok(t, err, parent)
				r.Equal(1, len(parent.JSON200.ChildPropertySchema))
				matchSchema(t, openapi.PropertySchemaList{
					{Name: "weight", Type: openapi.PropertyTypeNumber, Sort: "1"},
				}, parent.JSON200.ChildPropertySchema)

				// Update the schema

				weightField := parent.JSON200.ChildPropertySchema[0]

				res, err = cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
					{Fid: &weightField.Fid, Name: "weight", Type: openapi.PropertyTypeNumber, Sort: "1"},
					{Name: "kind", Type: openapi.PropertyTypeText, Sort: "2"},
					{Name: "added", Type: openapi.PropertyTypeTimestamp, Sort: "3"},
				}, session)
				tests.Ok(t, err, res)

				parent, err = cl.NodeGetWithResponse(ctx, parent.JSON200.Slug, &openapi.NodeGetParams{}, session)
				tests.Ok(t, err, parent)
				r.Equal(3, len(parent.JSON200.ChildPropertySchema))
				matchSchema(t, openapi.PropertySchemaList{
					{Name: "weight", Type: openapi.PropertyTypeNumber, Sort: "1"},
					{Name: "kind", Type: openapi.PropertyTypeText, Sort: "2"},
					{Name: "added", Type: openapi.PropertyTypeTimestamp, Sort: "3"},
				}, parent.JSON200.ChildPropertySchema)

				// Delete the schema

				res, err = cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{}, session)
				tests.Ok(t, err, res)

				parent, err = cl.NodeGetWithResponse(ctx, parent.JSON200.Slug, &openapi.NodeGetParams{}, session)
				tests.Ok(t, err, parent)
				r.Equal(0, len(parent.JSON200.ChildPropertySchema))
				a.Empty(parent.JSON200.ChildPropertySchema)
			})
		}))
	}))
}

func TestNodesPropertySchemas_EmptyNode(t *testing.T) {
	t.Parallel()

	integration.Test(t, nil, e2e.Setup(), fx.Invoke(func(
		lc fx.Lifecycle,
		ctx context.Context,
		cl *openapi.ClientWithResponses,
		sh *e2e.SessionHelper,
		aw *account_writer.Writer,
	) {
		lc.Append(fx.StartHook(func() {
			ctx, _ := e2e.WithAccount(ctx, aw, seed.Account_001_Odin)
			session := sh.WithSession(ctx)

			parentname := "parent"
			parentslug := parentname + uuid.NewString()
			parent, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name: parentname,
				Slug: &parentslug,
			}, session)
			tests.Ok(t, err, parent)

			t.Run("empty_node_schema_update", func(t *testing.T) {
				r := require.New(t)

				res, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
					{Name: "weight", Type: openapi.PropertyTypeNumber, Sort: "1"},
				}, session)
				tests.Ok(t, err, res)

				r.Empty(res.JSON200.Properties, "updating property schema on a node with no children should return empty properties")

				parentRefreshed, err := cl.NodeGetWithResponse(ctx, parent.JSON200.Slug, &openapi.NodeGetParams{}, session)
				tests.Ok(t, err, parentRefreshed)
				r.Empty(parentRefreshed.JSON200.ChildPropertySchema, "child property schema should remain empty when node has no children")
			})
		}))
	}))
}

func TestNodesPropertySchemas_RejectForeignFields(t *testing.T) {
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
			adminSession := sh.WithSession(adminCtx)
			memberSession := sh.WithSession(memberCtx)
			published := openapi.VisibilityPublished

			victim, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name:       "victim-" + uuid.NewString(),
				Visibility: &published,
			}, adminSession)
			tests.Ok(t, err, victim)

			victimChild, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
				Name:       "victim-child-" + uuid.NewString(),
				Parent:     &victim.JSON200.Slug,
				Visibility: &published,
			}, adminSession)
			tests.Ok(t, err, victimChild)

			victimSchema := openapi.PropertySchemaList{
				{Name: "price", Type: openapi.PropertyTypeNumber, Sort: "1"},
			}
			created, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, victim.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
				{Name: "price", Type: openapi.PropertyTypeNumber, Sort: "1"},
			}, adminSession)
			tests.Ok(t, err, created)

			guestView, err := cl.NodeGetWithResponse(ctx, victim.JSON200.Slug, &openapi.NodeGetParams{})
			tests.Ok(t, err, guestView)
			require.Len(t, guestView.JSON200.ChildPropertySchema, 1)
			foreignID := guestView.JSON200.ChildPropertySchema[0].Fid

			for _, endpoint := range []string{"children", "siblings"} {
				for _, existingSchema := range []bool{false, true} {
					name := endpoint + "/new_schema"
					if existingSchema {
						name = endpoint + "/existing_schema"
					}

					t.Run(name, func(t *testing.T) {
						parent, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{Name: "member-parent-" + uuid.NewString()}, memberSession)
						tests.Ok(t, err, parent)

						child, err := cl.NodeCreateWithResponse(ctx, openapi.NodeInitialProps{
							Name:   "member-child-" + uuid.NewString(),
							Parent: &parent.JSON200.Slug,
						}, memberSession)
						tests.Ok(t, err, child)

						original := openapi.PropertySchemaList{}
						payload := openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
							{Name: "new field", Type: openapi.PropertyTypeText, Sort: "1"},
						}
						if existingSchema {
							original = openapi.PropertySchemaList{
								{Name: "keep", Type: openapi.PropertyTypeNumber, Sort: "1"},
								{Name: "do not delete", Type: openapi.PropertyTypeText, Sort: "2"},
							}
							created, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, openapi.NodeUpdateChildrenPropertySchemaJSONRequestBody{
								{Name: "keep", Type: openapi.PropertyTypeNumber, Sort: "1"},
								{Name: "do not delete", Type: openapi.PropertyTypeText, Sort: "2"},
							}, memberSession)
							tests.Ok(t, err, created)
							require.Len(t, created.JSON200.Properties, 2)
							ownID := created.JSON200.Properties[0].Fid
							payload[0] = openapi.PropertySchemaMutableProps{
								Fid:  &ownID,
								Name: "changed",
								Type: openapi.PropertyTypeText,
								Sort: "3",
							}
						}

						payload = append(payload, openapi.PropertySchemaMutableProps{
							Fid:  &foreignID,
							Name: "pwned",
							Type: openapi.PropertyTypeText,
							Sort: "2",
						})

						if endpoint == "children" {
							response, err := cl.NodeUpdateChildrenPropertySchemaWithResponse(ctx, parent.JSON200.Slug, payload, memberSession)
							tests.Status(t, err, response, http.StatusNotFound)
						} else {
							response, err := cl.NodeUpdatePropertySchemaWithResponse(ctx, child.JSON200.Slug, openapi.NodeUpdatePropertySchemaJSONRequestBody(payload), memberSession)
							tests.Status(t, err, response, http.StatusNotFound)
						}

						parentAfter, err := cl.NodeGetWithResponse(ctx, parent.JSON200.Slug, &openapi.NodeGetParams{}, memberSession)
						tests.Ok(t, err, parentAfter)
						matchSchema(t, original, parentAfter.JSON200.ChildPropertySchema)

						victimAfter, err := cl.NodeGetWithResponse(ctx, victim.JSON200.Slug, &openapi.NodeGetParams{})
						tests.Ok(t, err, victimAfter)
						matchSchema(t, victimSchema, victimAfter.JSON200.ChildPropertySchema)
					})
				}
			}
		}))
	}))
}

func matchSchema(t *testing.T, want openapi.PropertySchemaList, got openapi.PropertySchemaList) {
	t.Helper()
	a := assert.New(t)
	r := require.New(t)

	r.Equal(len(want), len(got))
	for i, s := range got {
		a.Equal(want[i].Name, s.Name)
		a.Equal(want[i].Type, s.Type)
		a.Equal(want[i].Sort, s.Sort)
	}
}
