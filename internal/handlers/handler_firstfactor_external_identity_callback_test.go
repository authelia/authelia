// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/identity"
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
			Flow:  &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query: map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:      &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:     map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://evil.example.org/steal", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://two-factor.example.com/", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://two-factor.example.com/"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				setupTestOpenIDConnectCallbackLinked(mock)
			},
			Location: "https://login.example.com:8080/?rd=https%3A%2F%2Ftwo-factor.example.com%2F",
		},
		{
			Name:     "ShouldResumeTheFlowTheSignInWasStartedFrom",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet, Flow: "not-a-flow", FlowID: "abc"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:          &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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
			Flow:          &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "not-the-state"},
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.Equal(t, "harry", userSession.Username)
				assert.NotNil(t, userSession.Elevations.User, "the session must not be reset")
				assert.NotNil(t, userSession.Elevations.Admin, "the session must not be reset")
				assert.Nil(t, userSession.ExternalIdentityPending)
				assert.Nil(t, userSession.ExternalIdentity)
			},
			Location: "https://login.example.com:8080/settings/external-identity?external_identity_error=true&link_provider=example",
		},
		{
			Name:          "ShouldNotResetTheSessionForIdentityLinkedToTheAuthenticatedUser",
			Provider:      "example",
			Authenticated: true,
			Flow:          &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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
			Flow:          &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:         map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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
			Flow:  &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query: map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "wrong-state"},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				userSession, err := mock.Ctx.GetSession()
				require.NoError(t, err)

				assert.True(t, userSession.IsAnonymous())
				assert.Nil(t, userSession.ExternalIdentity)
				assert.Nil(t, userSession.ExternalIdentityPending)
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectAbsentState",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectFlowStateWithoutAStateValue",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code"},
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
			Name:     "ShouldRejectAbsentFlowState",
			Provider: "example",
			Flow:     nil,
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", Expires: time.Unix(1, 0)},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "missing", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectFlowStateForAnotherProvider",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "other", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectMismatchedIssuerParameter",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://evil.example.org"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldAcceptMatchingIssuerParameter",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "iss": "https://op.example.com"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
					Return(nil, storage.ErrNoExternalIdentityLink)
			},
			Assert:   nil,
			Location: "https://login.example.com:8080/external-identity/link?link_provider=example",
		},
		{
			Name:     "ShouldRejectProviderError",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state", "error": "access_denied", "error_description": "<script>alert(1)</script>\nforged", "error_hint": "The user denied consent."},
			Setup:    nil,
			Assert: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				assert.Equal(t, `<a href="https://login.example.com:8080/?external_identity_error=true">302 Found</a>`, string(mock.Ctx.Response.Body()))

				entry := mock.Hook.LastEntry()

				require.NotNil(t, entry)
				assert.Equal(t, "Error occurred handling an external identity callback: the provider returned an error", entry.Message)
				assert.Equal(t, "access_denied", entry.Data["error"])
				assert.Equal(t, "<script>alert(1)</script>forged", entry.Data["error_description"])
				assert.Equal(t, "The user denied consent.", entry.Data["error_hint"])
			},
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectAbsentCodeWithoutContactingTheProvider",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "wrong-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup:    nil,
			Assert:   nil,
			Location: "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:      "ShouldRejectTokenEndpointError",
			Provider:  "example",
			TokenPath: "/token-error",
			Flow:      &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:     map[string]string{"code": "the-code", "state": "the-state"},
			Setup:     nil,
			Assert:    nil,
			Location:  "https://login.example.com:8080/?external_identity_error=true",
		},
		{
			Name:     "ShouldRejectMismatchedNonce",
			Provider: "example",
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "wrong-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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

				expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonBanned)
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier", TargetURL: "https://app.example.com", RequestMethod: fasthttp.MethodGet},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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

				expectAuthnFailure(mock, "john", events.StageFirstFactor, events.MethodPassword, events.ReasonUserNotFound)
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
			Flow:     &session.ExternalIdentityFlow{Provider: "example", State: "the-state", Nonce: "the-nonce", CodeVerifier: "the-verifier"},
			Query:    map[string]string{"code": "the-code", "state": "the-state"},
			Setup: func(t *testing.T, mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().
					LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(server.URL+tokenPath, key, tc.Trust)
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

			FirstFactorExternalIdentityCallbackGET(mock.Ctx)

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

	mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(server.URL+"/token", key, false)
	mock.Ctx.SetUserValue("provider", "example")
	mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state")
	mock.Ctx.Request.SetHost("login.example.com:8080")

	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.ExternalIdentity = &session.ExternalIdentityFlow{
		Provider:     "example",
		State:        "the-state",
		Nonce:        "the-nonce",
		CodeVerifier: "the-verifier",
		TargetURL:    "https://app.example.com",
		Expires:      mock.Ctx.GetClock().Now().Add(time.Minute * 3),
	}

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	mock.StorageMock.EXPECT().
		LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
		Return(nil, storage.ErrNoExternalIdentityLink).
		Times(1)

	FirstFactorExternalIdentityCallbackGET(mock.Ctx)

	assert.Equal(t, "https://login.example.com:8080/external-identity/link?link_provider=example", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

	userSession, err = mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Nil(t, userSession.ExternalIdentity)

	mock.Ctx.Response.Reset()

	FirstFactorExternalIdentityCallbackGET(mock.Ctx)

	assert.Equal(t, fasthttp.StatusFound, mock.Ctx.Response.StatusCode())
	assert.Equal(t, "https://login.example.com:8080/?external_identity_error=true", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

	userSession, err = mock.Ctx.GetSession()
	require.NoError(t, err)

	assert.Nil(t, userSession.ExternalIdentityPending)
}

func TestFirstFactorExternalIdentityCallbackGETShouldRegenerateTheSession(t *testing.T) {
	key, server, _ := newTestOpenIDConnectUpstream(t)

	defer server.Close()

	mock := newTestOpenIDConnectCallbackMock(t)

	defer mock.Close()

	mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(server.URL+"/token", key, false)
	mock.Ctx.SetUserValue("provider", "example")
	mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state")
	mock.Ctx.Request.SetHost("login.example.com:8080")

	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.ExternalIdentity = &session.ExternalIdentityFlow{
		Provider:      "example",
		State:         "the-state",
		Nonce:         "the-nonce",
		CodeVerifier:  "the-verifier",
		TargetURL:     "https://app.example.com",
		RequestMethod: fasthttp.MethodGet,
		Expires:       mock.Ctx.GetClock().Now().Add(time.Minute * 3),
	}

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	before := string(mock.Ctx.Response.Header.PeekCookie(session.SessionCookieName("authelia_session")))

	require.NotEmpty(t, before)

	setupTestOpenIDConnectCallbackLinked(mock)

	FirstFactorExternalIdentityCallbackGET(mock.Ctx)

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

			mock.Ctx.Providers.ExternalIdentity = newTestRelyingPartyProvidersWithUpstream(server.URL+"/token", key, false)
			mock.Ctx.SetUserValue("provider", "example")
			mock.Ctx.Request.SetRequestURI("/api/identity/example/callback?code=the-code&state=the-state")
			mock.Ctx.Request.SetHost("login.example.com:8080")

			userSession, err := mock.Ctx.GetSession()
			require.NoError(t, err)

			userSession.ExternalIdentity = &session.ExternalIdentityFlow{
				Provider:       "example",
				State:          "the-state",
				Nonce:          "the-nonce",
				CodeVerifier:   "the-verifier",
				TargetURL:      "https://app.example.com",
				RequestMethod:  fasthttp.MethodGet,
				KeepMeLoggedIn: tc.KeepMeLoggedIn,
				Expires:        mock.Ctx.GetClock().Now().Add(time.Minute * 3),
			}

			require.NoError(t, mock.Ctx.SaveSession(&userSession))

			setupTestOpenIDConnectCallbackLinked(mock)

			FirstFactorExternalIdentityCallbackGET(mock.Ctx)

			assert.Equal(t, "https://app.example.com/", string(mock.Ctx.Response.Header.Peek(fasthttp.HeaderLocation)))

			userSession, err = mock.Ctx.GetSession()
			require.NoError(t, err)

			assert.Equal(t, "john", userSession.Username)
			assert.Equal(t, tc.ExpectedSession, userSession.KeepMeLoggedIn)
		})
	}
}

func newTestOpenIDConnectCallbackMock(t *testing.T) *mocks.MockAutheliaCtx {
	mock := mocks.NewMockAutheliaCtx(t)

	mock.Ctx.Init2(nil, nil, true)

	return mock
}

func setupTestOpenIDConnectCallbackLinked(mock *mocks.MockAutheliaCtx) {
	mock.StorageMock.EXPECT().
		LoadExternalIdentityLinkBySubject(mock.Ctx, "openid_connect", "https://op.example.com", "abc123").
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

	expectAuthnSuccess(mock, "john", events.StageFirstFactor, events.MethodPassword)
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

	return key, httptest.NewServer(mux), requests
}

func newTestRelyingPartyProvidersWithUpstream(tokenEndpoint string, key *rsa.PrivateKey, trust bool) *identity.Providers {
	return newTestRelyingPartyProvidersWithUpstreamUserInfo(tokenEndpoint, "", key, trust)
}

func newTestRelyingPartyProvidersWithUpstreamUserInfo(tokenEndpoint, userinfoEndpoint string, key *rsa.PrivateKey, trust bool) *identity.Providers {
	return identity.NewProviders(&schema.AuthenticationBackendExternalIdentity{
		Providers: []schema.AuthenticationBackendExternalIdentityProvider{newTestRelyingPartyProviderConfig(tokenEndpoint, userinfoEndpoint, key, trust)},
	}, nil)
}

func newTestRelyingPartySharedProviders(tokenEndpoint string, key *rsa.PrivateKey, mode string) *identity.Providers {
	config := newTestRelyingPartyProviderConfig(tokenEndpoint, "", key, false)

	config.SharedRedirectURI = true
	config.ResponseMode = mode

	return identity.NewProviders(&schema.AuthenticationBackendExternalIdentity{
		Providers: []schema.AuthenticationBackendExternalIdentityProvider{config},
	}, nil)
}

func newTestRelyingPartyProviderConfig(tokenEndpoint, userinfoEndpoint string, key *rsa.PrivateKey, trust bool) schema.AuthenticationBackendExternalIdentityProvider {
	return schema.AuthenticationBackendExternalIdentityProvider{
		ID: "example", Name: "Example", Issuer: "https://op.example.com",
		ClientID: "client", ClientSecret: "secret",
		Scopes:                   []string{"openid", "email"},
		TokenEndpointAuthMethod:  "client_secret_basic",
		IDTokenSignedResponseAlg: "RS256",
		PKCE:                     schema.AuthenticationBackendExternalIdentityProviderPKCE{ChallengeMethod: "S256"},
		Discovery:                schema.AuthenticationBackendExternalIdentityProviderDiscovery{Disable: true},
		AuthenticationMethodsReference: schema.AuthenticationBackendExternalIdentityProviderAMR{
			Trust: trust,
		},
		Endpoints: schema.AuthenticationBackendExternalIdentityProviderEndpoints{
			Authorization: "https://op.example.com/authorize",
			Token:         tokenEndpoint,
			UserInfo:      userinfoEndpoint,
		},
		JSONWebKeys: []schema.JWK{
			{KeyID: "kid1", Use: "sig", Algorithm: "RS256", Key: key.Public()},
		},
	}
}
