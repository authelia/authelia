// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"authelia.com/client/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestFirstFactorExternalIdentityCallbackGET(t *testing.T) {
	key, server, requests := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	var observed int64

	testCases := []struct {
		Name          string
		Provider      string
		Trust         bool
		TokenPath     string
		Authenticated bool
		Pending       *session.ExternalIdentityPending
		Flow          *session.ExternalIdentityFlow
		Query         map[string]string
		Setup         func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Assert        func(t *testing.T, mock *mocks.MockAutheliaCtx)
		Location      string
	}{
		{
			Name:     "ShouldAuthenticateLinkedUser",
			Provider: "example",
			Pending: &session.ExternalIdentityPending{
				Provider:       "example",
				Issuer:         "https://op.example.com",
				Subject:        "planted",
				RemoteUsername: "attacker",
				DisplayName:    "Attacker",
				Email:          "attacker@example.org",
				Expires:        time.Unix(9999999999, 0),
			},
			Flow:  &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query: map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
				assert.Equal(t, authorization.AuthenticationMethodsReferences{FederatedIdentity: true}, userSession.AuthenticationMethodRefs)
				assert.Equal(t, authentication.OneFactor, userSession.AuthenticationLevel(false))
				assert.Nil(t, userSession.Elevations.User)
				assert.Zero(t, userSession.SecondFactorAuthnTimestamp)
				assert.Nil(t, userSession.ExternalIdentity)
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://app.example.com/",
		},
		{
			Name:     "ShouldNotCarryAdminElevationIntoNewSession",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				userSession.Elevations.User = &session.Elevation{ID: 1, RemoteIP: net.ParseIP("127.0.0.1"), Expires: mock.Ctx.GetClock().Now().Add(time.Minute * 10)}
				userSession.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: net.ParseIP("127.0.0.1"), Expires: mock.Ctx.GetClock().Now().Add(time.Minute * 30)}

				require.NoError(t, mock.Ctx.SaveSession(&userSession))

				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
				assert.Equal(t, authentication.OneFactor, userSession.AuthenticationLevel(false))
				assert.Nil(t, userSession.Elevations.Admin)
				assert.Nil(t, userSession.Elevations.User)
			},
			Location: "https://app.example.com/",
		},
		{
			Name:     "ShouldNotAdoptUntrustedAuthenticationMethodsReference",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, authorization.AuthenticationMethodsReferences{FederatedIdentity: true}, userSession.AuthenticationMethodRefs)
				assert.Empty(t, userSession.AuthenticationMethodRefs.MarshalRFC8176())
				assert.False(t, userSession.AuthenticationMethodRefs.FactorKnowledge())
				assert.False(t, userSession.AuthenticationMethodRefs.FactorPossession())
				assert.False(t, userSession.IsAnonymous())
				assert.Equal(t, authentication.OneFactor, userSession.AuthenticationLevel(false))
			},
			Location: "https://app.example.com/",
		},
		{
			Name:     "ShouldAdoptTrustedAuthenticationMethodsReference",
			Provider: "example",
			Trust:    true,
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, authorization.AuthenticationMethodsReferences{FederatedIdentity: true, UsernameAndPassword: true, TOTP: true}, userSession.AuthenticationMethodRefs)
				assert.Equal(t, []string{"pwd", "otp", "mfa"}, userSession.AuthenticationMethodRefs.MarshalRFC8176())
				assert.False(t, userSession.IsAnonymous())
				assert.Equal(t, authentication.TwoFactor, userSession.AuthenticationLevel(false))
			},
			Location: "https://app.example.com/",
		},
		{ //nolint:gosec // Test Values.
			Name:      "ShouldAdoptTrustedPossessionOnlyAuthenticationMethodsReference",
			Provider:  "example",
			Trust:     true,
			TokenPath: "/token-amr-otp",
			Flow:      &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:     map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, authorization.AuthenticationMethodsReferences{FederatedIdentity: true, TOTP: true}, userSession.AuthenticationMethodRefs)
				assert.Equal(t, []string{"otp"}, userSession.AuthenticationMethodRefs.MarshalRFC8176())
				assert.True(t, userSession.AuthenticationMethodRefs.FactorPossession())
				assert.False(t, userSession.AuthenticationMethodRefs.FactorKnowledge())
				assert.Equal(t, authentication.TwoFactor, userSession.AuthenticationLevel(false))
			},
			Location: "https://app.example.com/",
		},
		{
			Name:     "ShouldNotRedirectToAnUnsafeTargetURL",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://evil.example.org/steal", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
			},
			Location: "https://login.example.com:8080/",
		},
		{
			Name:     "ShouldCarryATargetURLRequiringTwoFactorToThePortal",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://two-factor.example.com/", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username)
				assert.Equal(t, authentication.OneFactor, userSession.AuthenticationLevel(false))
			},
			Location: "https://login.example.com:8080/?rd=https%3A%2F%2Ftwo-factor.example.com%2F&rm=GET",
		},
		{
			Name:     "ShouldNotCarryATargetURLWithoutARequestMethodAsAnEmptyValue",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://two-factor.example.com/"},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Location: "https://login.example.com:8080/?rd=https%3A%2F%2Ftwo-factor.example.com%2F",
		},
		{
			Name:     "ShouldResumeTheFlowTheSignInWasStartedFrom",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet, Flow: "not-a-flow", FlowID: "abc"},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "john", userSession.Username, "the user is signed in before the flow is resumed")

				entries := mock.Hook.AllEntries()

				found := false

				for _, entry := range entries {
					if entry.Message == "Failed to find flow handler for the given flow parameters" {
						found = true
					}
				}

				assert.True(t, found, "the flow must be resumed rather than the target url being redirected to")
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:          "ShouldRejectIdentityLinkedToAnotherUserWhenAuthenticated",
			Provider:      "example",
			Authenticated: true,
			Flow:          &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(&model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "john"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "harry", userSession.Username, "the session must never be switched to the user the identity is linked to")
				assert.NotNil(t, userSession.Elevations.User, "the session must not be reset")
				assert.NotNil(t, userSession.Elevations.Admin, "the session must not be reset")
				assert.Nil(t, userSession.ExternalIdentityPending)
				assert.Nil(t, userSession.ExternalIdentity)
			},
			Location: "https://login.example.com:8080/settings/external-identity?external_identity_error=true&link_provider=example",
		},
		{
			Name:          "ShouldReturnAnAuthenticatedUserToTheLinkedAccountsPageWhenTheCallbackIsRejected",
			Provider:      "example",
			Authenticated: true,
			Flow:          &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "not-the-state", "iss": "https://op.example.com"},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "harry", userSession.Username)
				assert.NotNil(t, userSession.Elevations.User, "the session must not be reset")
				assert.NotNil(t, userSession.Elevations.Admin, "the session must not be reset")
				assert.Nil(t, userSession.ExternalIdentityPending)
				assert.NotNil(t, userSession.ExternalIdentity, "only the response to the flow must end it")
			},
			Location: "https://login.example.com:8080/settings/external-identity?external_identity_error=true&link_provider=example",
		},
		{
			Name:          "ShouldNotResetTheSessionForIdentityLinkedToTheAuthenticatedUser",
			Provider:      "example",
			Authenticated: true,
			Flow:          &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(&model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "harry"}, nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "harry", userSession.Username)
				assert.NotNil(t, userSession.Elevations.User, "the session must not be reset")
				assert.NotNil(t, userSession.Elevations.Admin, "the session must not be reset")
				assert.Equal(t, authorization.AuthenticationMethodsReferences{KnowledgeBasedAuthentication: true, UsernameAndPassword: true}, userSession.AuthenticationMethodRefs, "the session must not be re-authenticated")
				assert.Nil(t, userSession.ExternalIdentityPending)
				assert.Nil(t, userSession.ExternalIdentity)
			},
			Location: "https://login.example.com:8080/settings/external-identity",
		},
		{
			Name:          "ShouldStashPendingLinkForUnlinkedIdentityWhenAuthenticated",
			Provider:      "example",
			Authenticated: true,
			Flow:          &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				require.NotNil(t, userSession.ExternalIdentityPending)

				assert.Equal(t, "example", userSession.ExternalIdentityPending.Provider)
				assert.Equal(t, "https://op.example.com", userSession.ExternalIdentityPending.Issuer)
				assert.Equal(t, "abc123", userSession.ExternalIdentityPending.Subject)
				assert.Equal(t, "john", userSession.ExternalIdentityPending.RemoteUsername)
				assert.Equal(t, "John Smith", userSession.ExternalIdentityPending.DisplayName)
				assert.Equal(t, "john@example.com", userSession.ExternalIdentityPending.Email)
				assert.False(t, userSession.ExternalIdentityPending.Expires.IsZero())
				assert.False(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentity)
			},
			Location: "https://login.example.com:8080/settings/external-identity",
		},
		{
			Name:     "ShouldNotStashPendingLinkForUnlinkedIdentityWhenAnonymous",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentity)
				assert.Nil(t, userSession.ExternalIdentityPending)

				raw, err := json.Marshal(userSession)
				require.NoError(t, err)

				for _, value := range []string{"https://op.example.com", "abc123", "john", "John Smith", "john@example.com"} {
					assert.NotContains(t, string(raw), value)
				}
			},
			Location: "https://login.example.com:8080/external-identity/link?link_provider=example",
		},
		{
			Name:     "ShouldDiscardAPreExistingPendingLinkWhenAnonymous",
			Provider: "example",
			Pending: &session.ExternalIdentityPending{
				Provider:       "example",
				Issuer:         "https://op.example.com",
				Subject:        "planted",
				RemoteUsername: "attacker",
				DisplayName:    "Attacker",
				Email:          "attacker@example.org",
				Expires:        time.Unix(9999999999, 0),
			},
			Flow:  &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query: map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/external-identity/link?link_provider=example",
		},
		{
			Name:     "ShouldRejectMismatchedState",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "wrong-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.NotNil(t, userSession.ExternalIdentity, "only the response to the flow must end it")
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectAbsentState",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectFlowStateWithoutAStateValue",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code"},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.NotNil(t, userSession.ExternalIdentity, "only the response to the flow must end it")
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectAbsentFlowState",
			Provider: "example",
			Flow:     nil,
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectExpiredFlowState",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), Expires: time.Unix(1, 0)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentity)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectUnknownProvider",
			Provider: "missing",
			Flow:     &session.ExternalIdentityFlow{Provider: "missing", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectFlowStateForAnotherProvider",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "other", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectMismatchedIssuerParameter",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://evil.example.org"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldAcceptMatchingIssuerParameter",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert:   nil,
			Location: "https://login.example.com:8080/external-identity/link?link_provider=example",
		},
		{
			Name:     "ShouldRejectProviderError",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com", "error": "access_denied", "error_description": "<script>alert(1)</script>\nforged", "error_hint": "The user denied consent."},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `<a href="https://login.example.com:8080/?external_identity_error=true">302 Found</a>`, string(mock.Ctx.Response.Body()))

				entry := mock.Hook.LastEntry()

				require.NotNil(t, entry)
				assert.Equal(t, "Error occurred handling an external identity callback", entry.Message)

				err, ok := entry.Data[logrus.ErrorKey].(error)

				require.True(t, ok)
				assert.ErrorContains(t, err, "access_denied")
				assert.ErrorContains(t, err, "<script>alert(1)</script>forged")
				assert.ErrorContains(t, err, "The user denied consent.")
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectFlowWithoutAHandle",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example"},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectAbsentCodeWithoutContactingTheProvider",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				observed = requests.Load()
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, observed, requests.Load())
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectMismatchedCodeVerifier",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "wrong-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:      "ShouldRejectTokenEndpointError",
			Provider:  "example",
			TokenPath: "/token-error",
			Flow:      &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:     map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:     nil,
			Assert:    nil,
			Location:  "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectMismatchedNonce",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "wrong-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectBannedUser",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(&model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "john"}, nil)

				mock.StorageMock.EXPECT().
					LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).
					Return(nil, nil)

				mock.StorageMock.EXPECT().
					LoadBannedUser(mock.Ctx, "john").
					Return([]model.BannedUser{{Username: "john", Expires: sql.NullTime{Valid: true, Time: time.Unix(20000, 0)}}}, nil)

				mock.StorageMock.EXPECT().
					AppendAuthenticationLog(mock.Ctx, model.AuthenticationAttempt{
						Time:          mock.Clock.Now(),
						Successful:    false,
						Banned:        true,
						Username:      "john",
						Type:          regulation.AuthType1FA,
						RemoteIP:      model.NewNullIP(mock.Ctx.RemoteIP()),
						RequestURI:    "https://app.example.com",
						RequestMethod: fasthttp.MethodGet,
					}).
					Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Empty(t, userSession.Username)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectUnknownUser",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false), TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(&model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "john"}, nil)

				mock.StorageMock.EXPECT().
					LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).
					Return(nil, nil)

				mock.StorageMock.EXPECT().
					LoadBannedUser(mock.Ctx, "john").
					Return(nil, nil)

				mock.UserProviderMock.EXPECT().
					GetDetails("john").
					Return(nil, authentication.ErrUserNotFound)

				mock.StorageMock.EXPECT().
					AppendAuthenticationLog(mock.Ctx, gomock.Any()).
					Return(nil)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectStorageFailure",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Handle: newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false)},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
					Return(nil, sql.ErrConnDone)
			},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			tokenPath := tc.TokenPath

			if tokenPath == "" {
				tokenPath = "/token"
			}

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, tokenPath, key, tc.Trust)
			mock.Ctx.SetUserValue("provider", tc.Provider)

			query := url.Values{}

			for k, v := range tc.Query {
				query.Set(k, v)
			}

			mock.Ctx.Request.SetRequestURI("/api/identity/" + tc.Provider + "/callback?" + query.Encode())
			mock.Ctx.Request.SetHost("login.example.com:8080")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			if tc.Flow != nil {
				if tc.Flow.Expires.IsZero() {
					tc.Flow.Expires = mock.Ctx.GetClock().Now().Add(time.Minute * 3)
				}

				userSession.ExternalIdentity = tc.Flow
			}

			if tc.Pending != nil {
				userSession.ExternalIdentityPending = tc.Pending
			}

			if tc.Authenticated {
				userSession.Username = "harry"
				userSession.SetOneFactorPassword(mock.Ctx.GetClock().Now(), false)
				userSession.Elevations.User = &session.Elevation{ID: 1, RemoteIP: net.ParseIP("127.0.0.1"), Expires: mock.Ctx.GetClock().Now().Add(time.Minute * 10)}
				userSession.Elevations.Admin = &session.Elevation{ID: 2, RemoteIP: net.ParseIP("127.0.0.1"), Expires: mock.Ctx.GetClock().Now().Add(time.Minute * 30)}
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			if tc.Setup != nil {
				tc.Setup(t, mock)
			}

			testExternalIdentityCallbackGET(mock, false)

			assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
			assert.Equal(t, tc.Location, string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			if tc.Assert != nil {
				tc.Assert(t, mock)
			}
		})
	}
}

func TestFirstFactorExternalIdentityCallbackGETShouldConsumeTheFlowStateExactlyOnce(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	mock := newTestOpenIDConnectCallbackMock(t)

	defer mock.Close()

	mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
	mock.Ctx.SetUserValue("provider", "example")
	mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")
	mock.Ctx.Request.SetHost("login.example.com:8080")

	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.ExternalIdentity = &session.ExternalIdentityFlow{
		Provider:  "example",
		Handle:    newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false),
		TargetURL: "https://app.example.com",
		Expires:   mock.Ctx.GetClock().Now().Add(time.Minute * 3),
	}

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	mock.StorageMock.EXPECT().
		LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
		Return(nil, storage.ErrNoExternalIdentityLink).
		Times(1)

	testExternalIdentityCallbackGET(mock, false)

	assert.Equal(t, "https://login.example.com:8080/external-identity/link?link_provider=example", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

	userSession, err = mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Nil(t, userSession.ExternalIdentity)

	mock.Ctx.Response.Reset()

	testExternalIdentityCallbackGET(mock, false)

	assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
	assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

	userSession, err = mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Nil(t, userSession.ExternalIdentityPending)
}

func TestFirstFactorExternalIdentityCallbackGETShouldRetainTheFlowOfAnotherResponse(t *testing.T) {
	key, server, requests := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	testCases := []struct {
		name     string
		provider string
		have     url.Values
	}{
		{"ShouldRetainWithoutAState", "example", url.Values{"code": {"another-code"}}},
		{"ShouldRetainWithAnotherState", "example", url.Values{"code": {"another-code"}, "state": {"another-state"}, "iss": {"https://op.example.com"}}},
		{"ShouldRetainWithAnErrorOfAnotherState", "example", url.Values{"error": {"access_denied"}, "state": {"another-state"}}},
		{"ShouldRetainWithoutParameters", "example", url.Values{}},
		{"ShouldRetainForAnotherProvider", "unknown", url.Values{"code": {"another-code"}, "state": {"the-state"}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
			mock.Ctx.Request.SetHost("login.example.com:8080")

			setTestExternalIdentityFlow(t, mock, identity.ResponseModeQuery, false)

			before := requests.Load()

			mock.Ctx.SetUserValue("provider", tc.provider)
			mock.Ctx.Request.SetRequestURI("/api/identity/" + tc.provider + "/callback?" + tc.have.Encode())

			testExternalIdentityCallbackGET(mock, false)

			assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
			assert.Equal(t, before, requests.Load())

			mock.Ctx.Response.Reset()

			setupTestOpenIDConnectCallbackLinked(mock)

			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")

			testExternalIdentityCallbackGET(mock, false)

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, "john", userSession.Username)
			assert.Nil(t, userSession.ExternalIdentity)
		})
	}
}

func TestFirstFactorExternalIdentityCallbackGETShouldRegenerateTheSession(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	mock := newTestOpenIDConnectCallbackMock(t)

	defer mock.Close()

	mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
	mock.Ctx.SetUserValue("provider", "example")
	mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")
	mock.Ctx.Request.SetHost("login.example.com:8080")

	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.ExternalIdentity = &session.ExternalIdentityFlow{
		Provider:      "example",
		Handle:        newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false),
		TargetURL:     "https://app.example.com",
		RequestMethod: fasthttp.MethodGet,
		Expires:       mock.Ctx.GetClock().Now().Add(time.Minute * 3),
	}

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	before := string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

	require.NotEmpty(t, before)

	setupTestOpenIDConnectCallbackLinked(mock)

	testExternalIdentityCallbackGET(mock, false)

	after := string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

	require.NotEmpty(t, after)

	assert.NotEqual(t, before, after)

	userSession, err = mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Equal(t, "john", userSession.Username)
}

func TestFirstFactorExternalIdentityCallbackGETRememberMe(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	testCases := []struct {
		Name              string
		DisableRememberMe bool
		KeepMeLoggedIn    bool
		ExpectedSession   bool
	}{
		{
			Name:              "ShouldExtendTheSessionExpirationWhenRequested",
			DisableRememberMe: false,
			KeepMeLoggedIn:    true,
			ExpectedSession:   true,
		},
		{
			Name:              "ShouldNotExtendTheSessionExpirationWhenRememberMeIsDisabled",
			DisableRememberMe: true,
			KeepMeLoggedIn:    true,
			ExpectedSession:   false,
		},
		{
			Name:              "ShouldNotExtendTheSessionExpirationWhenNotRequested",
			DisableRememberMe: false,
			KeepMeLoggedIn:    false,
			ExpectedSession:   false,
		},
		{
			Name:              "ShouldNotExtendTheSessionExpirationWhenNotRequestedAndRememberMeIsDisabled",
			DisableRememberMe: true,
			KeepMeLoggedIn:    false,
			ExpectedSession:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := newTestOpenIDConnectCallbackMock(t)

			defer mock.Close()

			if tc.DisableRememberMe {
				mock.Ctx.Configuration.Session.Cookies[0].DisableRememberMe = true

				mock.ResetSessionProvider()
			}

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state&iss=https%3A%2F%2Fop.example.com")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.ExternalIdentity = &session.ExternalIdentityFlow{
				Provider:       "example",
				Handle:         newTestExternalIdentityHandle("the-state", "the-nonce", "the-verifier", identity.ResponseModeQuery, false),
				TargetURL:      "https://app.example.com",
				RequestMethod:  fasthttp.MethodGet,
				KeepMeLoggedIn: tc.KeepMeLoggedIn,
				Expires:        mock.Ctx.GetClock().Now().Add(time.Minute * 3),
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			setupTestOpenIDConnectCallbackLinked(mock)

			testExternalIdentityCallbackGET(mock, false)

			assert.Equal(t, "https://app.example.com/", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			userSession, err = mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, "john", userSession.Username)
			assert.Equal(t, tc.ExpectedSession, userSession.KeepMeLoggedIn)
		})
	}
}

func TestFirstFactorExternalIdentityCallbackQueryRelay(t *testing.T) {
	key, server, requests := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	setup := func(t *testing.T) *mocks.MockAutheliaCtx {
		mock := newTestOpenIDConnectCallbackMock(t)

		mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(t, server, "/token", key, false)
		mock.Ctx.SetUserValue("provider", "example")
		mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?" + url.Values{"code": {`"><script>alert(1)</script>`}, "state": {"the-state"}, "iss": {"https://op.example.com"}, "planted": {"value"}}.Encode())
		mock.Ctx.Request.SetHost("login.example.com:8080")

		setTestExternalIdentityFlow(t, mock, identity.ResponseModeQuery, false)

		return mock
	}

	flow := func(t *testing.T, mock *mocks.MockAutheliaCtx) *session.ExternalIdentityFlow {
		userSession, err := mock.Ctx.GetSession()
		require.NoError(t, err)

		return userSession.ExternalIdentity
	}

	t.Run("ShouldRelayTheResponse", func(t *testing.T) {
		mock := setup(t)

		defer mock.Close()

		observed := requests.Load()

		FirstFactorExternalIdentityCallbackGET(mock.Ctx)

		body := string(mock.Ctx.Response.Body())

		assert.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())
		assert.Equal(t, true, mock.Ctx.UserValue(middlewares.UserValueKeyOpenIDConnectResponseModeFormPost))
		assert.Contains(t, body, `action="https://login.example.com:8080/api/identity/example/callback"`)
		assert.Contains(t, body, `name="state" value="the-state"`)
		assert.Contains(t, body, `name="external_identity_relay" value="query"`)
		assert.NotContains(t, body, "planted")
		assert.NotContains(t, body, `"><script>alert(1)</script>`)
		assert.Equal(t, observed, requests.Load())
		assert.NotNil(t, flow(t, mock), "the flow must not be consumed until the response is relayed")
	})

	t.Run("ShouldRejectARelayedResponseFromAnotherOrigin", func(t *testing.T) {
		mock := setup(t)

		defer mock.Close()

		mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
		mock.Ctx.Request.Header.SetContentType("application/x-www-form-urlencoded")
		mock.Ctx.Request.Header.Set("Sec-Fetch-Site", "cross-site")
		mock.Ctx.Request.SetBodyString("code=the-code&state=the-state&external_identity_relay=query")

		FirstFactorExternalIdentityCallbackPOST(mock.Ctx)

		assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))
		assert.NotNil(t, flow(t, mock), "another origin must not be able to end the flow in progress")
	})
}

func newTestOpenIDConnectCallbackMock(t *testing.T) *mocks.MockAutheliaCtx {
	mock := mocks.NewMockAutheliaCtx(t)

	mock.Ctx.Init2(nil, nil, true)

	return mock
}

func setupTestOpenIDConnectCallbackLinked(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().
		LoadExternalIdentityLinkBySubject(mock.Ctx, "oauth2", "openid_connect", "https://op.example.com", "abc123").
		Return(&model.ExternalIdentityLink{ID: 1, Provider: "example", Issuer: "https://op.example.com", Subject: "abc123", Username: "john"}, nil)

	mock.StorageMock.EXPECT().
		LoadBannedIP(mock.Ctx, model.NewIP(mock.Ctx.RemoteIP())).
		Return(nil, nil)

	mock.StorageMock.EXPECT().
		LoadBannedUser(mock.Ctx, "john").
		Return(nil, nil)

	mock.UserProviderMock.EXPECT().
		GetDetails("john").
		Return(&authentication.UserDetails{Username: "john", DisplayName: "John Smith", Emails: []string{"john@example.com"}, Groups: []string{"admins"}}, nil)

	mock.StorageMock.EXPECT().
		UpdateExternalIdentityLinkSignIn(mock.Ctx, 1, gomock.Any()).
		Return(nil)

	mock.StorageMock.EXPECT().
		AppendAuthenticationLog(mock.Ctx, gomock.Any()).
		Return(nil)

	mock.StorageMock.EXPECT().
		SaveExternalIdentitySession(mock.Ctx, gomock.Any()).
		Return(nil)

	mock.StorageMock.EXPECT().
		LoadExternalIdentityLogoutsBySession(mock.Ctx, gomock.Any()).
		Return(nil, nil)
}

func newTestOpenIDConnectUpstream(t *testing.T) (key *rsa.PrivateKey, server *httptest.Server, requests *atomic.Int64) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	requests = &atomic.Int64{}

	mux := http.NewServeMux()

	mux.HandleFunc("/token", func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		rw.Header().Set("Content-Type", "application/json")

		if err = r.ParseForm(); err != nil || r.PostFormValue("code") != "the-code" || r.PostFormValue("code_verifier") != "the-verifier" || r.PostFormValue("grant_type") != "authorization_code" {
			rw.WriteHeader(http.StatusBadRequest)

			_ = json.NewEncoder(rw).Encode(map[string]any{"error": "invalid_grant"})

			return
		}

		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": "https://op.example.com", "sub": "abc123", "aud": []string{"client"},
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": "the-nonce",
			"preferred_username": "john", "name": "John Smith", "email": "john@example.com",
			"email_verified": false, "amr": []string{"pwd", "otp"},
		})

		token.Header["kid"] = "kid1"

		var raw string

		if raw, err = token.SignedString(key); err != nil {
			rw.WriteHeader(http.StatusInternalServerError)

			return
		}

		_ = json.NewEncoder(rw).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": raw})
	})

	mux.HandleFunc("/token-amr-otp", func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		rw.Header().Set("Content-Type", "application/json")

		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": "https://op.example.com", "sub": "abc123", "aud": []string{"client"},
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": "the-nonce",
			"preferred_username": "john", "name": "John Smith", "email": "john@example.com",
			"email_verified": false, "amr": []string{"otp"},
		})

		token.Header["kid"] = "kid1"

		var raw string

		if raw, err = token.SignedString(key); err != nil {
			rw.WriteHeader(http.StatusInternalServerError)

			return
		}

		_ = json.NewEncoder(rw).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": raw})
	})

	mux.HandleFunc("/token-error", func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusBadRequest)

		_ = json.NewEncoder(rw).Encode(map[string]any{"error": "invalid_client"})
	})

	mux.HandleFunc("/userinfo", func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		if r.Header.Get("Authorization") != "Bearer at" {
			rw.WriteHeader(http.StatusUnauthorized)

			return
		}

		rw.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(rw).Encode(map[string]any{"sub": "abc123", "name": "John Smith"})
	})

	mux.HandleFunc("/userinfo-invalid-sub", func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		rw.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(rw).Encode(map[string]any{"sub": "abc123invalid", "name": "Mallory"})
	})

	return key, httptest.NewTLSServer(mux), requests
}

func newTestRelyingPartyProvidersWithUpstream(t *testing.T, server *httptest.Server, tokenPath string, key *rsa.PrivateKey, trust bool) *identity.Providers {
	return newTestExternalIdentityProviders(t, server, "example", newTestRelyingPartyProviderConfig(server.URL+tokenPath, "", key, trust))
}

func newTestRelyingPartyProvidersWithUpstreamUserInfo(t *testing.T, server *httptest.Server, tokenPath, userinfoPath string, key *rsa.PrivateKey, trust bool) *identity.Providers {
	return newTestExternalIdentityProviders(t, server, "example", newTestRelyingPartyProviderConfig(server.URL+tokenPath, server.URL+userinfoPath, key, trust))
}

func newTestRelyingPartySharedProviders(t *testing.T, server *httptest.Server, tokenPath string, key *rsa.PrivateKey, mode string) *identity.Providers {
	config := newTestRelyingPartyProviderConfig(server.URL+tokenPath, "", key, false)

	config.SharedRedirectURI = true
	config.ResponseMode = mode

	return newTestExternalIdentityProviders(t, server, "example", config)
}

func newTestExternalIdentityProvidersWithResponseMode(t *testing.T, server *httptest.Server, key *rsa.PrivateKey, mode string) *identity.Providers {
	config := newTestRelyingPartyProviderConfig(server.URL+"/token", "", key, false)

	config.ResponseMode = mode

	return newTestExternalIdentityProviders(t, server, "example", config)
}

func newTestExternalIdentityProviders(t *testing.T, server *httptest.Server, id string, config schema.AuthenticationBackendIdentityProvidersClientOAuth2) *identity.Providers {
	t.Helper()

	var pool *x509.CertPool

	if server != nil {
		pool = x509.NewCertPool()

		pool.AddCert(server.Certificate())
	}

	providers, err := identity.NewProviders(&schema.AuthenticationBackendIdentityProviders{Clients: map[string]schema.AuthenticationBackendIdentityProvidersClient{id: {OAuth2: &config}}}, pool, nil, nil, nil)
	require.NoError(t, err)

	return providers
}

func newTestExternalIdentityHandle(state, nonce, verifier, mode string, shared bool) (handle []byte) {
	redirectURI := "https://login.example.com:8080/api/identity/example/callback"

	if shared {
		redirectURI = "https://login.example.com:8080/api/identity/callback"
	}

	version := 1

	if strings.HasSuffix(mode, "jwt") {
		version = 3
	}

	handle, err := oauth2.State{
		Version: version, Issuer: "https://op.example.com", ClientID: "client", RedirectURI: redirectURI,
		State: state, Nonce: nonce, CodeVerifier: verifier, Scopes: []string{"openid", "email"},
		ResponseMode: oauth2.ResponseMode(mode), IssuerRequired: shared,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute * 3),
	}.MarshalMsg(nil)
	if err != nil {
		panic(err)
	}

	return handle
}

func newTestRelyingPartyProviderConfig(tokenEndpoint, userinfoEndpoint string, key *rsa.PrivateKey, trust bool) schema.AuthenticationBackendIdentityProvidersClientOAuth2 {
	return schema.AuthenticationBackendIdentityProvidersClientOAuth2{
		Name: "Example", Issuer: "https://op.example.com",
		ClientID: "client", ClientSecret: "secret",
		Scopes:                   []string{"openid", "email"},
		TokenEndpointAuthMethod:  "client_secret_basic",
		IDTokenSignedResponseAlg: "RS256",
		PKCE:                     schema.AuthenticationBackendIdentityProvidersClientOAuth2PKCE{ChallengeMethod: "S256"},
		Discovery:                schema.AuthenticationBackendIdentityProvidersClientOAuth2Discovery{Disable: true},
		AllowUndeclaredPKCE:      true,
		AuthenticationMethodsReference: schema.AuthenticationBackendIdentityProvidersClientOAuth2AMR{
			Trust: trust,
		},
		Endpoints: schema.AuthenticationBackendIdentityProvidersClientOAuth2Endpoints{
			Authorization: "https://op.example.com/authorize",
			Token:         tokenEndpoint,
			UserInfo:      userinfoEndpoint,
		},
		JSONWebKeys: []schema.JWK{
			{KeyID: "kid1", Use: "sig", Algorithm: "RS256", Key: key.Public()},
		},
	}
}

func testExternalIdentityCallbackGET(mock *mocks.MockAutheliaCtx, shared bool) {
	get, post := FirstFactorExternalIdentityCallbackGET, FirstFactorExternalIdentityCallbackPOST

	if shared {
		get, post = FirstFactorExternalIdentitySharedCallbackGET, FirstFactorExternalIdentitySharedCallbackPOST
	}

	mock.Ctx.Request.Header.SetMethod(fasthttp.MethodGet)

	get(mock.Ctx)

	if mock.Ctx.Response.StatusCode() != fasthttp.StatusOK {
		return
	}

	mock.Ctx.Response.Reset()
	mock.Ctx.Request.Header.SetMethod(fasthttp.MethodPost)
	mock.Ctx.Request.Header.Set("Sec-Fetch-Site", "same-origin")

	args := mock.Ctx.Request.PostArgs()

	args.Reset()
	mock.Ctx.QueryArgs().CopyTo(args)
	args.Set("external_identity_relay", identity.ResponseModeQuery)

	post(mock.Ctx)
}
