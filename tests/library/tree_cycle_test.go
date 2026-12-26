package library_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/oapi-codegen/nullable"
	"github.com/rs/xid"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Southclaws/storyden/app/resources/account/account_writer"
	"github.com/Southclaws/storyden/app/resources/seed"
	"github.com/Southclaws/storyden/app/transports/http/openapi"
	"github.com/Southclaws/storyden/internal/ent"
	"github.com/Southclaws/storyden/internal/integration"
	"github.com/Southclaws/storyden/internal/integration/e2e"
	"github.com/Southclaws/storyden/internal/utils"
	"github.com/Southclaws/storyden/tests"
)

func TestNodeTreeRejectsCycles(t *testing.T) {
	t.Parallel()

	integration.Test(t, nil, e2e.Setup(), fx.Invoke(func(
		lc fx.Lifecycle,
		root context.Context,
		cl *openapi.ClientWithResponses,
		sh *e2e.SessionHelper,
		aw *account_writer.Writer,
		db *ent.Client,
	) {
		lc.Append(fx.StartHook(func() {
			memberCtx, _ := e2e.WithAccount(root, aw, seed.Account_003_Baldur)
			member := sh.WithSession(memberCtx)

			create := func(t *testing.T, parent *string) string {
				t.Helper()
				name := "cycle-" + xid.New().String()
				visibility := openapi.VisibilityDraft
				node := tests.AssertRequest(cl.NodeCreateWithResponse(root, openapi.NodeInitialProps{
					Name: name, Slug: &name, Parent: parent, Visibility: &visibility,
				}, member))(t, http.StatusOK)
				return node.JSON200.Id
			}
			chain := func(t *testing.T) (string, string, string) {
				t.Helper()
				a := create(t, nil)
				b := create(t, &a)
				return a, b, create(t, &b)
			}
			parentOf := func(t *testing.T, id string) xid.ID {
				t.Helper()
				row, err := db.Node.Get(root, utils.Must(xid.FromString(id)))
				require.NoError(t, err)
				return row.ParentNodeID
			}

			t.Run("update_parent", func(t *testing.T) {
				a, b, c := chain(t)
				for _, parent := range []string{a, b, c} {
					tests.AssertRequest(cl.NodeUpdateWithResponse(root, a, openapi.NodeMutableProps{Parent: &parent}, member))(t, http.StatusBadRequest)
				}
				require.True(t, parentOf(t, a).IsNil())
				tests.AssertRequest(cl.NodeUpdateWithResponse(root, c, openapi.NodeMutableProps{Parent: &a}, member))(t, http.StatusOK)
			})

			t.Run("add_child", func(t *testing.T) {
				a, _, c := chain(t)
				tests.AssertRequest(cl.NodeAddNodeWithResponse(root, c, a, member))(t, http.StatusBadRequest)
				require.True(t, parentOf(t, a).IsNil())
			})

			t.Run("update_position", func(t *testing.T) {
				a, _, c := chain(t)
				tests.AssertRequest(cl.NodeUpdatePositionWithResponse(root, a, openapi.NodePositionMutableProps{
					Parent: nullable.NewNullableWithValue(c),
				}, member))(t, http.StatusBadRequest)
				require.True(t, parentOf(t, a).IsNil())
			})

			t.Run("add_child_reverses_direct_relationship", func(t *testing.T) {
				a := create(t, nil)
				b := create(t, &a)
				tests.AssertRequest(cl.NodeAddNodeWithResponse(root, b, a, member))(t, http.StatusOK)
				require.Equal(t, b, parentOf(t, a).String())
				require.True(t, parentOf(t, b).IsNil())
			})

			t.Run("delete_into_descendant", func(t *testing.T) {
				a, b, c := chain(t)
				for _, target := range []string{a, b, c} {
					tests.AssertRequest(cl.NodeDeleteWithResponse(root, a, &openapi.NodeDeleteParams{TargetNode: &target}, member))(t, http.StatusBadRequest)
				}
				require.Equal(t, a, parentOf(t, b).String())
			})

			t.Run("listing_terminates_on_existing_cycle", func(t *testing.T) {
				a, b, c := chain(t)
				require.NoError(t, db.Node.UpdateOneID(utils.Must(xid.FromString(a))).SetParentID(utils.Must(xid.FromString(c))).Exec(root))

				self := create(t, nil)
				selfID := utils.Must(xid.FromString(self))
				require.NoError(t, db.Node.UpdateOneID(selfID).SetParentID(selfID).Exec(root))

				visibilities := []openapi.Visibility{openapi.VisibilityDraft}
				flat := openapi.NodeListParamsFormatFlat
				ctx, cancel := context.WithTimeout(root, 20*time.Second)
				defer cancel()

				_, err := cl.NodeListWithResponse(ctx, &openapi.NodeListParams{NodeId: &self, Visibility: &visibilities}, member)
				require.NoError(t, err)

				for id, want := range map[string]int{a: 3, b: 3} {
					list := tests.AssertRequest(cl.NodeListWithResponse(ctx, &openapi.NodeListParams{NodeId: &id, Format: &flat, Visibility: &visibilities}, member))(t, http.StatusOK)
					require.Len(t, list.JSON200.Nodes, want)
					tree := tests.AssertRequest(cl.NodeListWithResponse(ctx, &openapi.NodeListParams{NodeId: &id, Visibility: &visibilities}, member))(t, http.StatusOK)
					require.Len(t, tree.JSON200.Nodes, 1)
				}
			})
		}))
	}))
}
