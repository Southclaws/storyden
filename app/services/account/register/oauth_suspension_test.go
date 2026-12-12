package register_test

import (
	"context"
	"net/mail"
	"testing"

	"github.com/Southclaws/fault/ftag"
	"github.com/rs/xid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Southclaws/storyden/app/resources/account"
	"github.com/Southclaws/storyden/app/resources/account/account_writer"
	"github.com/Southclaws/storyden/app/resources/account/authentication"
	"github.com/Southclaws/storyden/app/resources/account/email"
	"github.com/Southclaws/storyden/app/resources/seed"
	"github.com/Southclaws/storyden/app/services/account/account_suspension"
	"github.com/Southclaws/storyden/app/services/account/register"
	"github.com/Southclaws/storyden/app/services/authentication/session"
	"github.com/Southclaws/storyden/internal/integration"
	"github.com/Southclaws/storyden/internal/integration/e2e"
)

func TestOAuthRejectsSuspendedAccount(t *testing.T) {
	t.Parallel()

	integration.Test(t, nil, e2e.Setup(), fx.Invoke(func(
		lc fx.Lifecycle,
		root context.Context,
		registrar *register.Registrar,
		aw *account_writer.Writer,
		authRepo authentication.Repository,
		emails *email.Repository,
		suspensions account_suspension.Service,
	) {
		lc.Append(fx.StartHook(func() {
			_, admin := e2e.WithAccount(root, aw, seed.Account_001_Odin)
			identifier := xid.New().String()
			handle := "oauth-" + identifier
			service := authentication.ServiceOAuthGitHub
			address := mail.Address{Address: identifier + "@example.com"}

			member, err := registrar.GetOrCreateViaHandle(root, service, "GitHub", identifier, "token", handle, "Member")
			require.NoError(t, err)

			_, err = emails.Add(root, member.ID, address, "123456")
			require.NoError(t, err)
			require.NoError(t, emails.Verify(root, member.ID, address, "123456"))

			suspended, err := suspensions.Suspend(root, member.ID)
			require.NoError(t, err)

			newEmail := identifier + "-new@example.com"
			cases := []struct {
				name       string
				identifier string
				handle     string
				email      string
				link       bool
			}{
				{name: "existing_handle", identifier: identifier, handle: handle},
				{name: "changed_handle", identifier: identifier, handle: "changed-" + identifier},
				{name: "handle_owned_by_another_account", identifier: identifier, handle: admin.Handle},
				{name: "existing_email", identifier: identifier, handle: handle, email: address.Address},
				{name: "new_email", identifier: identifier, handle: handle, email: newEmail},
				{name: "new_provider_with_verified_email", identifier: xid.New().String(), handle: handle, email: address.Address},
				{name: "link_existing_handle", identifier: xid.New().String(), handle: handle, link: true},
				{name: "link_new_handle", identifier: xid.New().String(), handle: "new-" + identifier, link: true},
				{name: "link_new_email", identifier: xid.New().String(), handle: handle, email: newEmail, link: true},
			}

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					ctx := root
					if tc.link {
						ctx = session.WithAccount(root, suspended.Account, nil)
					}

					var result *account.Account
					var err error
					if tc.email == "" {
						result, err = registrar.GetOrCreateViaHandle(ctx, service, "GitHub", tc.identifier, "token", tc.handle, "Member")
					} else {
						result, err = registrar.GetOrCreateViaEmail(ctx, service, "GitHub", tc.identifier, "token", tc.handle, "Member", mail.Address{Address: tc.email})
					}

					require.Error(t, err)
					assert.Equal(t, ftag.PermissionDenied, ftag.Get(err))
					assert.Nil(t, result)

					if tc.identifier != identifier {
						_, exists, err := authRepo.LookupByIdentifier(root, service, tc.identifier)
						require.NoError(t, err)
						assert.False(t, exists, "rejected sign-in must not link a provider identity")
					}
				})
			}

			_, exists, err := emails.LookupAccount(root, mail.Address{Address: newEmail})
			require.NoError(t, err)
			assert.False(t, exists, "rejected sign-in must not attach an email")

			_, err = suspensions.Reinstate(root, member.ID)
			require.NoError(t, err)

			viaHandle, err := registrar.GetOrCreateViaHandle(root, service, "GitHub", identifier, "token", handle, "Member")
			require.NoError(t, err)
			assert.Equal(t, member.ID, viaHandle.ID)

			viaEmail, err := registrar.GetOrCreateViaEmail(root, service, "GitHub", identifier, "token", handle, "Member", address)
			require.NoError(t, err)
			assert.Equal(t, member.ID, viaEmail.ID)
		}))
	}))
}
