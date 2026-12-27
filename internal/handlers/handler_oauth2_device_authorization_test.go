// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestOAuth2DeviceAuthorizationPOST(t *testing.T) {
	t.Run("ShouldHandleBadIssuer", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		clearForwardedHeaders(mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterClientID: []string{testOIDCDeviceCodeID},
		})

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusBadRequest, rw.Code)
		assert.Equal(t, "no-store", rw.Header().Get(fasthttp.HeaderCacheControl))
		assert.Equal(t, "no-cache", rw.Header().Get(fasthttp.HeaderPragma))

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_request", response["error"])

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), regexpDeviceAuthorizationIssuerError, "missing required X-Forwarded-Host header")
	})

	t.Run("ShouldHandleInvalidClientBasicAuthWithChallenge", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterScope: []string{oidc.ScopeOpenID},
		})

		r.SetBasicAuth(testOIDCDeviceCodeID, "not-the-secret")

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusUnauthorized, rw.Code)
		assert.NotEmpty(t, rw.Header().Get(fasthttp.HeaderWWWAuthenticate))
		assert.Equal(t, "no-store", rw.Header().Get(fasthttp.HeaderCacheControl))

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.Equal(t, "invalid_client", response["error"])
	})

	t.Run("ShouldHandleUnknownClient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterClientID:        []string{"not-a-client"},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
			oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
		})

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusBadRequest, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error during the Device Authorization Flow", regexpErrorClientAuthenticationFailed)
	})

	t.Run("ShouldHandleClientWithoutDeviceCodeGrant", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterClientID:        []string{testOIDCAuthorizationCodeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
			oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
		})

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error during the Device Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldIssueDeviceCode", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByUserCode(gomock.Any(), gomock.Any()).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterClientID:        []string{testOIDCDeviceCodeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
			oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
		})

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

		require.Equal(t, http.StatusOK, rw.Code)

		response := getTestOAuth2ErrorResponse(t, rw)

		assert.NotEmpty(t, response["device_code"])
		assert.NotEmpty(t, response["user_code"])
		assert.NotEmpty(t, response["verification_uri"])
	})
}

func TestOAuth2DeviceAuthorizationPOSTVerificationURIComplete(t *testing.T) {
	testCases := []struct {
		name     string
		enable   bool
		client   bool
		expected bool
	}{
		{
			"ShouldOmitVerificationURICompleteByDefault",
			false,
			false,
			false,
		},
		{
			"ShouldIncludeVerificationURICompleteWhenEnabled",
			true,
			false,
			true,
		},
		{
			"ShouldIncludeVerificationURICompleteWhenEnabledForClient",
			false,
			true,
			true,
		},
		{
			"ShouldIncludeVerificationURICompleteWhenEnabledForBoth",
			true,
			true,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCConfig(t)
			config.EnableDeviceCodeVerificationURIComplete = tc.enable

			client := newTestOIDCDeviceCodeClient(t)
			client.DeviceCodeVerificationURIComplete = tc.client

			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

			setupTestOIDCProvider(t, mock, config)

			mock.StorageMock.EXPECT().
				LoadOAuth2DeviceCodeSessionByUserCode(gomock.Any(), gomock.Any()).
				Return(nil, sql.ErrNoRows)

			mock.StorageMock.EXPECT().
				SaveOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
				AnyTimes().
				Return(nil)

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
				oidc.FormParameterClientID:        []string{testOIDCDeviceCodeID},
				testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
				oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
			})

			OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

			require.Equal(t, http.StatusOK, rw.Code)

			response := getTestOAuth2ErrorResponse(t, rw)

			assert.NotEmpty(t, response["verification_uri"])

			if tc.expected {
				assert.NotEmpty(t, response["verification_uri_complete"])
			} else {
				assert.NotContains(t, response, "verification_uri_complete")
			}
		})
	}
}

func TestOAuth2DeviceAuthorizationPUT(t *testing.T) {
	t.Run("ShouldHandleBadIssuer", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		clearForwardedHeaders(mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, nil)

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusBadRequest, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), regexpDeviceAuthorizationUserFlowIssuerError, "missing required X-Forwarded-Host header")
	})

	t.Run("ShouldHandleUnknownUserCode", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByUserCode(gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(nil, sql.ErrNoRows)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{"ABCDEFGH"},
			oidc.FormParameterFlowID:   []string{uuid.Must(uuid.NewRandom()).String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error during the User Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldHandleMalformedFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{"not-a-uuid"},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error to parse the flow ID during the User Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldHandleUnknownConsentSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)
		setupTestOIDCConsentStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{uuid.Must(uuid.NewRandom()).String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error to load the consent session during the User Authorization Flow", regexpAnyError)
		assertTestOAuth2DeviceAuthorizationError(t, rw, "invalid_grant")
	})

	t.Run("ShouldHandleConsentSessionBoundToAnotherUserAgent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))
		consent.Binding = testOAuth2UserAgentBindingAnotherUserAgent

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error to load the consent session during the User Authorization Flow", "the consent session is not bound to the user agent")
		assertTestOAuth2DeviceAuthorizationError(t, rw, "invalid_grant")
	})

	t.Run("ShouldHandleSubjectMismatch", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)
		setupTestOIDCSubjectStore(t, mock)
		setupTestOIDCSessionIDStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed to match the session to the subject during the User Authorization Flow", nil)
		assertTestOAuth2DeviceAuthorizationError(t, rw, "access_denied")
	})

	t.Run("ShouldHandleInsufficientAuthenticationLevel", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		client := newTestOIDCDeviceCodeClient(t)
		client.AuthorizationPolicy = "two_factor"

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)
		setupTestOIDCSubjectStore(t, mock)
		setupTestOIDCSessionIDStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed as the user did not satisfy the client authorization policy during the User Authorization Flow", nil)
	})

	t.Run("ShouldApproveUserAuthorization", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)
		store := setupTestOIDCSessionStore(t, mock)
		setupTestOIDCSubjectStore(t, mock)
		setupTestOIDCSessionIDStore(t, mock)
		setupTestOIDCUserDetails(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		subject := mustGetTestOIDCSubject(t, mock, testOIDCDeviceCodeID)

		consent := newTestOIDCConsentSession(t, mock, subject)
		consent.ClientID = testOIDCDeviceCodeID

		mustClaimTestOIDCDeviceCodeSession(t, mock, userCode, consent)
		consent.Authorized = true
		consent.GrantedScopes = model.StringSlicePipeDelimited{oidc.ScopeOpenID}

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionGranted(gomock.Any(), consent.ID).
			Times(1).
			Return(nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		require.Equal(t, http.StatusOK, rw.Code)

		oidcSessions := store.Sessions[storage.OAuth2SessionTypeOpenIDConnect]

		require.Len(t, oidcSessions, 1)

		for _, saved := range oidcSessions {
			issued := &oidc.Session{}

			require.NoError(t, json.Unmarshal(saved.Session, issued))

			require.NotEmpty(t, issued.GetSessionID())

			_, err := uuid.Parse(issued.GetSessionID())

			assert.NoError(t, err)
		}
	})
}

func TestOAuth2DeviceAuthorizationPUTExtra(t *testing.T) {
	setupPUT := func(t *testing.T, mutate func(client *schema.IdentityProvidersOpenIDConnectClient)) (mock *mocks.MockAutheliaCtx, userCode string, consent *model.OAuth2ConsentSession, stored func() []*model.OAuth2DeviceCodeSession) {
		t.Helper()

		mock = mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))

		client := newTestOIDCDeviceCodeClient(t)

		if mutate != nil {
			mutate(&client)
		}

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

		setupTestOIDCProvider(t, mock, config)
		stored = setupTestOIDCDeviceCodeStore(t, mock)
		setupTestOIDCSessionStore(t, mock)
		setupTestOIDCSubjectStore(t, mock)
		setupTestOIDCSessionIDStore(t, mock)

		userCode = mustGetTestOIDCUserCode(t, mock)

		subject := mustGetTestOIDCSubject(t, mock, testOIDCDeviceCodeID)

		consent = newTestOIDCConsentSession(t, mock, subject)
		consent.ClientID = testOIDCDeviceCodeID

		mustClaimTestOIDCDeviceCodeSession(t, mock, userCode, consent)
		consent.Authorized = true
		consent.GrantedScopes = model.StringSlicePipeDelimited{oidc.ScopeOpenID}

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		return mock, userCode, consent, stored
	}

	newRequest := func(t *testing.T, userCode string, consent *model.OAuth2ConsentSession) (*httptest.ResponseRecorder, *http.Request) {
		t.Helper()

		return newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})
	}

	storedExtra := func(t *testing.T, stored func() []*model.OAuth2DeviceCodeSession) map[string]any {
		t.Helper()

		var session *model.OAuth2DeviceCodeSession

		for _, value := range stored() {
			if len(value.Session) != 0 && value.Status == int(oauthelia2.DeviceAuthorizeStatusApproved) {
				session = value
			}
		}

		require.NotNil(t, session)

		data := &oidc.Session{}

		require.NoError(t, json.Unmarshal(session.Session, data))

		return data.Extra
	}

	t.Run("ShouldIssueMayActOnDeviceCodeSession", func(t *testing.T) {
		mock, userCode, consent, stored := setupPUT(t, func(client *schema.IdentityProvidersOpenIDConnectClient) {
			client.TokenExchangeMayAct = &schema.IdentityProvidersOpenIDConnectClientMayAct{ClientID: testOIDCActorID}
		})

		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionGranted(gomock.Any(), consent.ID).
			Return(nil)

		rw, r := newRequest(t, userCode, consent)

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		require.Equal(t, http.StatusOK, rw.Code)

		assert.Equal(t, map[string]any{oidc.ClaimClientIdentifier: testOIDCActorID}, storedExtra(t, stored)[oidc.ClaimAuthorizedActor])
	})

	t.Run("ShouldNotIssueMayActOnDeviceCodeSessionWhenUnset", func(t *testing.T) {
		mock, userCode, consent, stored := setupPUT(t, nil)

		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionGranted(gomock.Any(), consent.ID).
			Return(nil)

		rw, r := newRequest(t, userCode, consent)

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		require.Equal(t, http.StatusOK, rw.Code)

		assert.NotContains(t, storedExtra(t, stored), oidc.ClaimAuthorizedActor)
	})

	t.Run("ShouldHandleUserDetailsError", func(t *testing.T) {
		mock, userCode, consent, _ := setupPUT(t, nil)
		defer mock.Close()

		mock.UserProviderMock.EXPECT().
			GetDetailsExtended(gomock.Eq(testUsername)).
			Return(nil, fmt.Errorf("error in backend"))

		rw, r := newRequest(t, userCode, consent)

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed as an error occurred fetching the user details", regexpAnyError)
	})

	t.Run("ShouldHandleSaveConsentSessionGrantedError", func(t *testing.T) {
		mock, userCode, consent, _ := setupPUT(t, nil)
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionGranted(gomock.Any(), consent.ID).
			Return(fmt.Errorf("error in db"))

		rw, r := newRequest(t, userCode, consent)

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request had an error while saving the session during the User Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldMergeAudienceWhenClaimsStrategyRequires", func(t *testing.T) {
		mock, userCode, consent, _ := setupPUT(t, func(client *schema.IdentityProvidersOpenIDConnectClient) {
			client.ClaimsPolicy = testOIDCClaimsPolicyMerged
		})

		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionGranted(gomock.Any(), consent.ID).
			Return(nil)

		rw, r := newRequest(t, userCode, consent)

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusOK, rw.Code)
	})
}

func TestOAuth2DeviceAuthorizationErrorPaths(t *testing.T) {
	t.Run("ShouldHandleDeviceAuthorizeResponseError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByUserCode(gomock.Any(), gomock.Any()).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
			Return(fmt.Errorf("error in db"))

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterClientID:        []string{testOIDCDeviceCodeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
			oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
		})

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request had an error while trying to create a response during the Device Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldHandleSessionProviderError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		mock.Ctx.Request.Header.Set("X-Original-URL", "https://unknown.example.org/api/oidc/device-authorization")

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed with error to load the consent session during the User Authorization Flow", regexpAnyError)
		assertTestOAuth2DeviceAuthorizationError(t, rw, "server_error")
	})

	t.Run("ShouldHandleSubjectLookupError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
			Return(nil, fmt.Errorf("error in db"))

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request failed to obtain the user subject value for the user during the User Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldHandleMalformedClaimsParameter", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)
		setupTestOIDCSubjectStore(t, mock)
		setupTestOIDCSessionIDStore(t, mock)
		setupTestOIDCUserDetails(t, mock)

		rwd, rd := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterClientID:        []string{testOIDCDeviceCodeID},
			testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
			oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
			oidc.FormParameterClaims:          []string{"not json"},
		})

		OAuth2DeviceAuthorizationPOST(mock.Ctx, rwd, rd)

		require.Equal(t, http.StatusOK, rwd.Code)

		userCode, ok := getTestOAuth2ErrorResponse(t, rwd)[oidc.FormParameterUserCode].(string)

		require.True(t, ok)

		subject := mustGetTestOIDCSubject(t, mock, testOIDCDeviceCodeID)

		consent := newTestOIDCConsentSession(t, mock, subject)
		consent.ClientID = testOIDCDeviceCodeID

		mustClaimTestOIDCDeviceCodeSession(t, mock, userCode, consent)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		assert.Equal(t, http.StatusBadRequest, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), regexpDeviceAuthorizationClaimsParseError, regexpAnyError)
	})

	t.Run("ShouldHandleUserAuthorizeResponseError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCDeviceCodeStore(t, mock)
		setupTestOIDCSubjectStore(t, mock)
		setupTestOIDCSessionIDStore(t, mock)
		setupTestOIDCUserDetails(t, mock)

		userCode := mustGetTestOIDCUserCode(t, mock)

		subject := mustGetTestOIDCSubject(t, mock, testOIDCDeviceCodeID)

		consent := newTestOIDCConsentSession(t, mock, subject)
		consent.ClientID = testOIDCDeviceCodeID

		mustClaimTestOIDCDeviceCodeSession(t, mock, userCode, consent)
		consent.Authorized = true
		consent.GrantedScopes = model.StringSlicePipeDelimited{oidc.ScopeOpenID}

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			AnyTimes().
			Return(consent, nil)

		tx := expectTestOIDCDeviceCodeConsentTX(mock, false)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionGranted(gomock.Eq(tx), consent.ID).
			Return(nil)

		mock.StorageMock.EXPECT().
			SaveOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any()).
			AnyTimes().
			Return(fmt.Errorf("error in db"))

		rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
			oidc.FormParameterUserCode: []string{userCode},
			oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
		})

		OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

		assert.NotEqual(t, http.StatusOK, rw.Code)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Device Authorization Request had an error while attempting to generate the responder during the User Authorization Flow", regexpAnyError)
	})
}

const testOIDCDeviceAuthorizationEndpoint = "https://login.example.com:8080/api/oidc/device-authorization"

func newTestOIDCDeviceCodeClient(t *testing.T) schema.IdentityProvidersOpenIDConnectClient {
	t.Helper()

	return schema.IdentityProvidersOpenIDConnectClient{
		ID:                      testOIDCDeviceCodeID,
		Secret:                  mustDecodeTestSecret(t, testOIDCClientSecretDigest),
		AuthorizationPolicy:     "one_factor",
		GrantTypes:              []string{oidc.GrantTypeDeviceCode},
		ResponseTypes:           []string{oidc.ResponseTypeAuthorizationCodeFlow},
		Scopes:                  []string{oidc.ScopeOpenID, oidc.ScopeProfile},
		RedirectURIs:            []string{testOIDCRedirectURI},
		TokenEndpointAuthMethod: oidc.ClientAuthMethodClientSecretPost,
	}
}

func assertTestOAuth2DeviceAuthorizationError(t *testing.T, rw *httptest.ResponseRecorder, expected string) {
	t.Helper()

	body := map[string]any{}

	require.NoError(t, json.Unmarshal(rw.Body.Bytes(), &body), rw.Body.String())

	assert.Equal(t, expected, body["error"])
}

func TestOAuth2DeviceAuthorizationPUTShouldConfirmTheUserSession(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(repository *failingSessionRepository)
		saved    bool
		expected string
		log      string
		err      any
	}{
		{
			"ShouldRejectWhenTheSessionEndedBeforeApproval",
			func(repository *failingSessionRepository) {
				repository.endedByPublicID = true
			},
			false,
			"access_denied",
			"Device Authorization Request failed as the user session ended while the request was being processed during the User Authorization Flow",
			nil,
		},
		{
			"ShouldRejectWhenTheSessionCanNotBeConfirmedBeforeApproval",
			func(repository *failingSessionRepository) {
				repository.errGetByPublicID = errTestSessionBackend
			},
			false,
			"server_error",
			"Device Authorization Request failed to confirm the user session during the User Authorization Flow",
			"error occurred getting session from backend: backend unavailable",
		},
		{
			"ShouldRejectWhenTheSessionEndedDuringApproval",
			func(repository *failingSessionRepository) {
				repository.endedByPublicID = true
				repository.failGetByPublicIDAfter = 1
			},
			true,
			"access_denied",
			"Device Authorization Request failed as the user session ended while the request was being processed during the User Authorization Flow",
			nil,
		},
		{
			"ShouldRejectWhenTheSessionCanNotBeConfirmedDuringApproval",
			func(repository *failingSessionRepository) {
				repository.errGetByPublicID = errTestSessionBackend
				repository.failGetByPublicIDAfter = 1
			},
			true,
			"server_error",
			"Device Authorization Request failed to confirm the user session during the User Authorization Flow",
			"error occurred getting session from backend: backend unavailable",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCConfig(t)
			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCDeviceCodeClient(t)}

			setupTestOIDCProvider(t, mock, config)
			setupTestOIDCDeviceCodeStore(t, mock)
			setupTestOIDCSessionStore(t, mock)
			setupTestOIDCSubjectStore(t, mock)
			setupTestOIDCSessionIDStore(t, mock)
			setupTestOIDCUserDetails(t, mock)

			repository := setupTestFailingSessionRepository(t, mock)

			us := newTestOIDCUserSession(1)

			require.NoError(t, mock.Ctx.SaveSession(&us))

			userCode := mustGetTestOIDCUserCode(t, mock)

			subject := mustGetTestOIDCSubject(t, mock, testOIDCDeviceCodeID)

			consent := newTestOIDCConsentSession(t, mock, subject)
			consent.ClientID = testOIDCDeviceCodeID
			consent.Authorized = true
			consent.GrantedScopes = model.StringSlicePipeDelimited{oidc.ScopeOpenID}

			mustClaimTestOIDCDeviceCodeSession(t, mock, userCode, consent)

			mock.StorageMock.EXPECT().
				LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
				AnyTimes().
				Return(consent, nil)

			times := 0

			if tc.saved {
				times = 1
			}

			mock.StorageMock.EXPECT().
				SaveOAuth2ConsentSessionGranted(gomock.Any(), consent.ID).
				Times(times).
				Return(nil)

			var deactivated string

			mock.StorageMock.EXPECT().
				DeactivateOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
				Times(times).
				DoAndReturn(func(_ context.Context, signature string) error {
					deactivated = signature

					return nil
				})

			tc.setup(repository)

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPut, testOIDCDeviceAuthorizationEndpoint, url.Values{
				oidc.FormParameterUserCode: []string{userCode},
				oidc.FormParameterFlowID:   []string{consent.ChallengeID.String()},
			})

			OAuth2DeviceAuthorizationPUT(mock.Ctx, rw, r)

			assert.NotEqual(t, http.StatusOK, rw.Code)
			assert.Equal(t, tc.expected, getTestOAuth2ErrorResponse(t, rw)["error"])

			if tc.saved {
				require.NotEmpty(t, deactivated)

				decided, err := mock.Ctx.Providers.StorageProvider.LoadOAuth2DeviceCodeSession(mock.Ctx, deactivated)
				require.NoError(t, err)

				assert.Equal(t, int(oauthelia2.DeviceAuthorizeStatusApproved), decided.Status)
				assert.True(t, decided.SessionID.Valid)
			} else {
				assert.Empty(t, deactivated)
			}

			AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), tc.log, tc.err)
		})
	}
}
