// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestFirstFactorExternalIdentityCallbackProviderTypes(t *testing.T) {
	testCases := []struct {
		Name     string
		AMR      []string
		Complete func(request identity.CompletionRequest) (*identity.IdentityClaims, error)
		Setup    func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert   func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Location string
	}{
		{
			Name: "ShouldAuthenticateLinkedIdentity",
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return &identity.IdentityClaims{Issuer: "https://discord.com", Subject: "80351110224678912", PreferredUsername: "nelly", AuthenticationMethodsReference: []string{"pwd", "otp"}}, nil
			},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "stub", "stub", "https://discord.com", "80351110224678912").
					Return(&model.ExternalIdentityLink{ID: 7, Provider: "discord", Issuer: "https://discord.com", Subject: "80351110224678912", Username: "john"}, nil)

				mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).Return(nil, nil)
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, "john").Return(nil, nil)

				mock.UserProviderMock.EXPECT().
					GetDetails("john").
					Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

				expectTestExternalIdentitySessionRecord(t, mock)
				mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 7, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
				assert.Equal(t, authentication.OneFactor, userSession.AuthenticationLevel(false))
				assert.Equal(t, authorization.AuthenticationMethodsReferences{FederatedIdentity: true}, userSession.AuthenticationMethodRefs,
					"a provider which does not trust the asserted amr values must not have them adopted")
			},
			Location: "https://app.example.com/",
		},
		{
			Name: "ShouldNotWriteSignInDateWhenAdministrationDisabled",
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return &identity.IdentityClaims{Issuer: "https://discord.com", Subject: "80351110224678912"}, nil
			},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = false

				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "stub", "stub", "https://discord.com", "80351110224678912").
					Return(&model.ExternalIdentityLink{ID: 7, Provider: "discord", Issuer: "https://discord.com", Subject: "80351110224678912", Username: "john"}, nil)

				mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).Return(nil, nil)
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, "john").Return(nil, nil)

				mock.UserProviderMock.EXPECT().
					GetDetails("john").
					Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

				mock.StorageMock.EXPECT().UpdateUserSignInDateByUsername(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
				expectTestExternalIdentitySessionRecord(t, mock)
				mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 7, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
			},
			Location: "https://app.example.com/",
		},
		{
			Name: "ShouldWriteSignInDateWhenAdministrationEnabled",
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return &identity.IdentityClaims{Issuer: "https://discord.com", Subject: "80351110224678912"}, nil
			},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "stub", "stub", "https://discord.com", "80351110224678912").
					Return(&model.ExternalIdentityLink{ID: 7, Provider: "discord", Issuer: "https://discord.com", Subject: "80351110224678912", Username: "john"}, nil)

				mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).Return(nil, nil)
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, "john").Return(nil, nil)

				mock.UserProviderMock.EXPECT().
					GetDetails("john").
					Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

				mock.StorageMock.EXPECT().UpdateUserSignInDateByUsername(mock.Ctx, "john", gomock.Any()).Return(nil)
				expectTestExternalIdentitySessionRecord(t, mock)
				mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 7, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
			},
			Location: "https://app.example.com/",
		},
		{
			Name: "ShouldLogWhenMetadataWriteFails",
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return &identity.IdentityClaims{Issuer: "https://discord.com", Subject: "80351110224678912"}, nil
			},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.Administration.Enabled = true

				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "stub", "stub", "https://discord.com", "80351110224678912").
					Return(&model.ExternalIdentityLink{ID: 7, Provider: "discord", Issuer: "https://discord.com", Subject: "80351110224678912", Username: "john"}, nil)

				mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).Return(nil, nil)
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, "john").Return(nil, nil)

				mock.UserProviderMock.EXPECT().
					GetDetails("john").
					Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

				mock.StorageMock.EXPECT().UpdateUserSignInDateByUsername(mock.Ctx, "john", gomock.Any()).Return(errors.New("metadata failed"))
				expectTestExternalIdentitySessionRecord(t, mock)
				mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 7, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)

				var found bool

				for _, entry := range mock.Hook.AllEntries() {
					if entry.Message == "failed to update user sign in date for user 'john'" {
						found = true

						assert.Equal(t, logrus.ErrorLevel, entry.Level)
						assert.EqualError(t, entry.Data[logrus.ErrorKey].(error), "metadata failed")
					}
				}

				assert.True(t, found)
			},
			Location: "https://app.example.com/",
		},
		{
			Name: "ShouldAdoptTheAuthenticationMethodsReferenceTheProviderResolves",
			AMR:  []string{"pwd", "otp"},
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return &identity.IdentityClaims{Issuer: "https://discord.com", Subject: "80351110224678912", AuthenticatedAt: time.Unix(1000, 0)}, nil
			},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "stub", "stub", "https://discord.com", "80351110224678912").
					Return(&model.ExternalIdentityLink{ID: 7, Provider: "discord", Issuer: "https://discord.com", Subject: "80351110224678912", Username: "john"}, nil)

				mock.StorageMock.EXPECT().LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).Return(nil, nil)
				mock.StorageMock.EXPECT().LoadBannedUser(mock.Ctx, "john").Return(nil, nil)

				mock.UserProviderMock.EXPECT().
					GetDetails("john").
					Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}}, nil)

				expectTestExternalIdentitySessionRecord(t, mock)
				mock.StorageMock.EXPECT().UpdateExternalIdentityLinkSignIn(mock.Ctx, 7, gomock.Any()).Return(nil)
				mock.StorageMock.EXPECT().AppendAuthenticationLog(mock.Ctx, gomock.Any()).Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, authorization.AuthenticationMethodsReferences{FederatedIdentity: true, UsernameAndPassword: true, TOTP: true}, userSession.AuthenticationMethodRefs)
				assert.Equal(t, authentication.TwoFactor, userSession.AuthenticationLevel(false))
				assert.Equal(t, int64(1000), userSession.FirstFactorAuthnTimestamp, "the time must be the one the provider reported")
			},
			Location: "https://app.example.com/",
		},
		{
			Name: "ShouldHandBackUnlinkedIdentity",
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return &identity.IdentityClaims{Issuer: "https://discord.com", Subject: "80351110224678912"}, nil
			},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "stub", "stub", "https://discord.com", "80351110224678912").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
			},
			Location: "https://login.example.com:8080/external-identity/link?link_provider=discord",
		},
		{
			Name: "ShouldRejectFailedCompletion",
			Complete: func(request identity.CompletionRequest) (*identity.IdentityClaims, error) {
				return nil, errors.New("error requesting the discord user: the discord user response is invalid")
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			provider := &stubExternalIdentityProvider{id: "discord", issuer: "https://discord.com", amr: tc.AMR, complete: tc.Complete}

			mock.Ctx.Providers.ExternalIdentity = identity.NewProvidersWith(provider)
			mock.Ctx.SetUserValue("provider", "discord")
			mock.Ctx.Request.SetRequestURI("/api/identity/discord/callback?code=the-code&state=the-state")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.ExternalIdentity = &session.ExternalIdentityFlow{
				Provider:      "discord",
				Handle:        []byte("the-handle"),
				TargetURL:     "https://app.example.com",
				RequestMethod: fasthttp.MethodGet,
				Expires:       mock.Ctx.GetClock().Now().Add(time.Minute * 3),
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			testExternalIdentityCallbackGET(mock, false)

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Location, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			require.Len(t, provider.requests, 1)

			request := provider.requests[0]

			assert.Equal(t, identity.CompletionRequest{
				Parameters:   url.Values{"code": {"the-code"}, "state": {"the-state"}},
				ResponseMode: identity.ResponseModeQuery,
				Handle:       []byte("the-handle"),
				RedirectURI:  "https://login.example.com:8080/api/identity/discord/callback",
			}, request)

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

type stubExternalIdentityProvider struct {
	id       string
	issuer   string
	logoURI  string
	amr      []string
	shared   bool
	complete func(request identity.CompletionRequest) (*identity.IdentityClaims, error)
	requests []identity.CompletionRequest
}

func (p *stubExternalIdentityProvider) SharedRedirectURI() bool {
	return p.shared
}

func (p *stubExternalIdentityProvider) ID() string {
	return p.id
}

func (p *stubExternalIdentityProvider) Name() string {
	return "Stub"
}

func (p *stubExternalIdentityProvider) LogoURI() string {
	return p.logoURI
}

func (p *stubExternalIdentityProvider) Protocol() string {
	return "stub"
}

func (p *stubExternalIdentityProvider) Type() string {
	return "stub"
}

func (p *stubExternalIdentityProvider) Issuer() string {
	return p.issuer
}

func (p *stubExternalIdentityProvider) ResponseMode() string {
	return identity.ResponseModeQuery
}

func (p *stubExternalIdentityProvider) AuthenticationMethodsReference(_ []string) []string {
	return p.amr
}

func (p *stubExternalIdentityProvider) AuthorizationRequest(_ context.Context, _ identity.AuthorizationRequestOptions) (*identity.AuthorizationRequest, error) {
	return &identity.AuthorizationRequest{URL: "https://discord.com/oauth2/authorize", Handle: []byte("the-handle")}, nil
}

func (p *stubExternalIdentityProvider) IsResponseTo(_ []byte, parameters url.Values) bool {
	return parameters.Get("state") == "the-state"
}

func (p *stubExternalIdentityProvider) Complete(_ context.Context, request identity.CompletionRequest) (*identity.IdentityClaims, error) {
	p.requests = append(p.requests, request)

	return p.complete(request)
}

func expectTestExternalIdentitySessionRecord(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	mock.StorageMock.EXPECT().SaveExternalIdentitySession(mock.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, record model.ExternalIdentitySession) error {
		assert.Equal(t, "discord", record.Provider)
		assert.Equal(t, "https://discord.com", record.Issuer)
		assert.Equal(t, "80351110224678912", record.Subject)
		assert.NotEmpty(t, record.PublicID)
		assert.NotEmpty(t, record.SubjectSignature)
		assert.Empty(t, record.IDToken)

		return nil
	})
	mock.StorageMock.EXPECT().LoadExternalIdentityLogoutsBySession(mock.Ctx, gomock.Any()).Return(nil, nil)
}
