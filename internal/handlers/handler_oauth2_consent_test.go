// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestOAuth2ConsentGET(t *testing.T) {
	t.Run("ShouldHandleMissingIdentifiers", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error determining the type of consent request to handle", nil)
	})

	t.Run("ShouldHandleMalformedFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		mock.Ctx.Request.SetRequestURI("/api/oidc/consent?flow_id=not-a-uuid")

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing flow ID", regexpAnyError)
	})

	t.Run("ShouldHandleUnknownFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCConsentStore(t, mock)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", uuid.Must(uuid.NewRandom())))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred fetching consent session during the Consent Flow stage of the Authorization Flow", "sql: no rows in result set")
	})

	t.Run("ShouldHandleUnknownClient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		setupTestOIDCProvider(t, mock, nil)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred fetching client configuration during the Consent Flow stage of the Authorization Flow", regexpAnyError)
	})

	t.Run("ShouldHandleAlreadyRespondedSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))
		consent.RespondedAt = sql.NullTime{Time: mock.Ctx.GetClock().Now(), Valid: true}

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as the consent session has already been responded to", nil)
	})

	t.Run("ShouldHandleInsufficientAuthenticationLevel", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		client := newTestOIDCAuthorizationCodeClient(t)
		client.AuthorizationPolicy = "two_factor"

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

		setupTestOIDCProvider(t, mock, config)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as the user is not sufficiently authenticated", nil)
	})

	t.Run("ShouldHandleExpiredSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))
		consent.ExpiresAt = mock.Ctx.GetClock().Now().Add(-time.Minute)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as the consent session has already been granted or is expired", nil)
	})

	t.Run("ShouldHandleMalformedForm", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))
		consent.Form = "1238y12978y189gb128g1287g12807g128702g38172%1"

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred getting form from consent session", `invalid URL escape "%1"`)
	})

	t.Run("ShouldReturnConsentInformation", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		body := map[string]any{}

		mock.GetResponseData(t, &body)

		assert.Equal(t, testOIDCAuthorizationCodeID, body["client_id"])
		assert.Contains(t, body, "scopes")
		assert.Equal(t, oidc.ConsentAccessModeToken, body["access_mode"])
		assert.EqualValues(t, 3600, body["access_lifespan"])
		assert.NotContains(t, body, "pre_configuration_lifespan")
	})

	t.Run("ShouldRejectConsentSessionWithSubjectOfAnotherUser", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		registered, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, testOIDCAuthorizationCodeID)

		require.NoError(t, err)

		subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, registered.GetSectorIdentifierURI(), "another-user")

		require.NoError(t, err)

		consent := newTestOIDCConsentSession(t, mock, subject)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as the subject of the consent session does not match the subject of the user", nil)
	})

	t.Run("ShouldHandleSubjectLookupError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Any(), gomock.Any(), testUsername).
			Return(nil, fmt.Errorf("error in db"))

		mock.Ctx.Request.SetRequestURI(fmt.Sprintf("/api/oidc/consent?flow_id=%s", consent.ChallengeID))

		OAuth2ConsentGET(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as an error occurred determining the subject of the user", regexpAnyError)
	})
}

func TestOAuth2ConsentPOST(t *testing.T) {
	t.Run("ShouldHandleMalformedBody", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		mock.Ctx.Request.SetBodyString("not json")

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred unmarshaling consent request body", regexpAnyError)
	})

	t.Run("ShouldRejectAmbiguousConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		mock.Ctx.Request.SetBodyString(`{"client_id":"example","consent":false,"consent":true}`)

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred unmarshaling consent request body", `jsontext: duplicate object member name "consent"`)
	})

	t.Run("ShouldHandleMissingFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		mock.Ctx.Request.SetBodyString(`{"client_id":"authorization-code","consent":true}`)

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Request is missing the required field 'flow_id' from the JSON body", nil)
	})

	t.Run("ShouldHandleMalformedFlowID", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtx(t)
		defer mock.Close()

		setupTestOIDCProvider(t, mock, nil)

		mock.Ctx.Request.SetBodyString(`{"flow_id":"not-a-uuid","client_id":"authorization-code","consent":true}`)

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred parsing flow ID as a UUID", regexpAnyError)
	})

	t.Run("ShouldHandleClientIDMismatch", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"a-different-client","consent":true}`, consent.ChallengeID))

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "The client id of the form and the client id of the consent session do not match", nil)
	})

	t.Run("ShouldGrantConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionResponse(gomock.Any(), gomock.Any(), true).
			Return(nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		body := oidc.ConsentPostResponseBody{}

		mock.GetResponseData(t, &body)

		redirect, err := url.Parse(body.RedirectURI)

		require.NoError(t, err)

		assert.Equal(t, "login.example.com:8080", redirect.Host)
		assert.Equal(t, oidc.EndpointPathAuthorization, redirect.Path)
		assert.Equal(t, consent.ChallengeID.String(), redirect.Query().Get(queryArgConsentID))
	})

	t.Run("ShouldRejectConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionResponse(gomock.Any(), gomock.Any(), false).
			Return(nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":false}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		body := oidc.ConsentPostResponseBody{}

		mock.GetResponseData(t, &body)

		assert.NotEmpty(t, body.RedirectURI)
	})

	t.Run("ShouldIgnorePreConfigureForNonPreConfiguredClient", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionResponse(gomock.Any(), gomock.Any(), true).
			Return(nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true,"pre_configure":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		body := oidc.ConsentPostResponseBody{}

		mock.GetResponseData(t, &body)

		assert.NotEmpty(t, body.RedirectURI)

		AssertLogEntryMessageAndError(t, MustGetLogLastSeq(t, mock.Hook, 0), "Ignored saving pre-configuration as it is not permitted by the client configuration", nil)
	})

	t.Run("ShouldSavePreConfiguredConsent", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		client := newTestOIDCAuthorizationCodeClient(t)
		client.ConsentMode = "pre-configured"
		client.ConsentPreConfiguredDuration = &testOIDCPreConfiguredDuration

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentPreConfiguration(gomock.Any(), gomock.Any()).
			Return(int64(10), nil)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionResponse(gomock.Any(), gomock.Any(), true).
			Return(nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true,"pre_configure":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		body := oidc.ConsentPostResponseBody{}

		mock.GetResponseData(t, &body)

		assert.NotEmpty(t, body.RedirectURI)
		assert.Equal(t, sql.NullInt64{Int64: 10, Valid: true}, consent.PreConfiguration)
	})

	t.Run("ShouldHandlePreConfiguredConsentSaveError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		client := newTestOIDCAuthorizationCodeClient(t)
		client.ConsentMode = "pre-configured"
		client.ConsentPreConfiguredDuration = &testOIDCPreConfiguredDuration

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{client}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentPreConfiguration(gomock.Any(), gomock.Any()).
			Return(int64(0), fmt.Errorf("failed to save"))

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true,"pre_configure":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, MustGetLogLastSeq(t, mock.Hook, 0), "Error occurred saving consent pre-configuration to the database", "failed to save")
	})

	t.Run("ShouldAssignSubjectWhenConsentSessionHasNone", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)

		subject := uuid.Must(uuid.NewRandom())

		consent := newTestOIDCConsentSession(t, mock, uuid.Nil)

		expectTestOIDCConsentSubject(t, mock, subject)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, sql.ErrNoRows)

		mock.StorageMock.EXPECT().
			SaveOAuth2ConsentSessionResponse(gomock.Any(), gomock.Any(), true).
			DoAndReturn(func(_ context.Context, saved *model.OAuth2ConsentSession, _ bool) error {
				assert.Equal(t, uuid.NullUUID{UUID: subject, Valid: true}, saved.Subject)

				return nil
			})

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		assert.Equal(t, 200, mock.Ctx.Response.StatusCode())
		assert.Contains(t, string(mock.Ctx.Response.Body()), `"status":"OK"`)
	})

	t.Run("ShouldRejectConsentSessionWithSubjectOfAnotherUser", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		registered, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, testOIDCAuthorizationCodeID)

		require.NoError(t, err)

		subject, err := mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, registered.GetSectorIdentifierURI(), "another-user")

		require.NoError(t, err)

		consent := newTestOIDCConsentSession(t, mock, subject)

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as the subject of the consent session does not match the subject of the user", nil)
	})

	t.Run("ShouldHandleSubjectLookupError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		consent := newTestOIDCConsentSession(t, mock, uuid.Must(uuid.NewRandom()))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Any(), gomock.Any(), testUsername).
			Return(nil, fmt.Errorf("error in db"))

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as an error occurred determining the subject of the user", regexpAnyError)
	})

	t.Run("ShouldRejectConsentSessionReferencedByDeviceCodeSession", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(&model.OAuth2DeviceCodeSession{ChallengeID: uuid.NullUUID{UUID: consent.ChallengeID, Valid: true}}, nil)

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as the consent session belongs to the Device Authorization Flow", nil)
	})

	t.Run("ShouldHandleDeviceCodeSessionLookupError", func(t *testing.T) {
		mock := mocks.NewMockAutheliaCtxWithUserSession(t, newTestOIDCUserSession(1))
		defer mock.Close()

		setupTestOIDCUserDetails(t, mock)

		config := newTestOIDCConfig(t)
		config.Clients = []schema.IdentityProvidersOpenIDConnectClient{newTestOIDCAuthorizationCodeClient(t)}

		setupTestOIDCProvider(t, mock, config)
		setupTestOIDCSubjectStore(t, mock)

		consent := newTestOIDCConsentSession(t, mock, mustGetTestOIDCSubject(t, mock, testOIDCAuthorizationCodeID))

		mock.StorageMock.EXPECT().
			LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(consent, nil)

		mock.StorageMock.EXPECT().
			LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), consent.ChallengeID).
			Return(nil, fmt.Errorf("error in db"))

		mock.Ctx.Request.SetBodyString(fmt.Sprintf(`{"flow_id":"%s","client_id":"%s","consent":true}`, consent.ChallengeID, testOIDCAuthorizationCodeID))

		OAuth2ConsentPOST(mock.Ctx)

		mock.Assert200KO(t, messageOperationFailed)

		AssertLogEntryMessageAndError(t, mock.Hook.LastEntry(), "Error occurred performing consent during the Consent Flow stage of the Authorization Flow as an error occurred determining if the consent session belongs to the Device Authorization Flow", "error in db")
	})
}

func TestHandleOAuth2ConsentAccess(t *testing.T) {
	const day = 24 * time.Hour

	refresh := []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken}

	testCases := []struct {
		name         string
		grants       []string
		scopes       []string
		responseType string
		device       bool
		maximum      time.Duration
		expected     string
		lifespan     time.Duration
	}{
		{"ShouldReturnOfflineMaximum", refresh, []string{oidc.ScopeOpenID, oidc.ScopeOfflineAccess}, "code", false, 90 * day, oidc.ConsentAccessModeOffline, 90 * day},
		{"ShouldReturnOfflineWithoutLimit", refresh, []string{oidc.ScopeOfflineAccess}, "code", false, -1, oidc.ConsentAccessModeOffline, 0},
		{"ShouldReturnOnline", refresh, []string{oidc.ScopeOnlineAccess}, "code", false, 90 * day, oidc.ConsentAccessModeOnline, 2 * time.Hour},
		{"ShouldReturnTokenWithoutARefreshScope", refresh, []string{oidc.ScopeOpenID}, "code", false, 90 * day, oidc.ConsentAccessModeToken, time.Hour},
		{"ShouldReturnTokenWithoutTheRefreshGrant", []string{oidc.GrantTypeAuthorizationCode}, []string{oidc.ScopeOfflineAccess}, "code", false, 90 * day, oidc.ConsentAccessModeToken, time.Hour},
		{"ShouldReturnTokenForImplicit", refresh, []string{oidc.ScopeOfflineAccess}, "id_token token", false, 90 * day, oidc.ConsentAccessModeToken, 10 * time.Minute},
		{"ShouldReturnLongestForHybrid", refresh, []string{oidc.ScopeOpenID}, "code token", false, 90 * day, oidc.ConsentAccessModeToken, time.Hour},
		{"ShouldReturnNothingWithoutAnAccessToken", refresh, []string{oidc.ScopeOpenID}, "id_token", false, 90 * day, "", 0},
		{"ShouldReturnTokenForDevice", []string{oidc.GrantTypeDeviceCode}, []string{oidc.ScopeOpenID}, "", true, 90 * day, oidc.ConsentAccessModeToken, 30 * time.Minute},
		{"ShouldReturnOfflineForDevice", []string{oidc.GrantTypeDeviceCode, oidc.GrantTypeRefreshToken}, []string{oidc.ScopeOfflineAccess}, "", true, 30 * day, oidc.ConsentAccessModeOffline, 30 * day},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCConfig(t)
			config.Lifespans.AccessToken = time.Hour
			config.Lifespans.RefreshTokenMaximum = tc.maximum

			setupTestOIDCProvider(t, mock, config)

			client := &oidc.RegisteredClient{ID: "client", GrantTypes: tc.grants}
			client.Lifespans.Grants.RefreshToken.AccessToken = 2 * time.Hour
			client.Lifespans.Grants.Implicit.AccessToken = 10 * time.Minute
			client.Lifespans.Grants.DeviceCode.AccessToken = 30 * time.Minute

			mode, lifespan := handleOAuth2ConsentAccess(mock.Ctx, client, tc.scopes, url.Values{oidc.FormParameterResponseType: []string{tc.responseType}}, tc.device)

			assert.Equal(t, tc.expected, mode)
			assert.Equal(t, int64(tc.lifespan.Seconds()), lifespan)
		})
	}
}

func newTestOIDCConsentSession(t *testing.T, mock *mocks.MockAutheliaCtx, subject uuid.UUID) *model.OAuth2ConsentSession {
	t.Helper()

	form := url.Values{
		oidc.FormParameterClientID:     []string{testOIDCAuthorizationCodeID},
		oidc.FormParameterResponseType: []string{oidc.ResponseTypeAuthorizationCodeFlow},
		oidc.FormParameterRedirectURI:  []string{testOIDCRedirectURI},
		oidc.FormParameterScope:        []string{oidc.ScopeOpenID},
		oidc.FormParameterState:        []string{"abcdefghijklmnopqrstuvwxyz"},
	}

	return &model.OAuth2ConsentSession{
		Binding:         mocks.UserAgentBindingDigest,
		ID:              1,
		ChallengeID:     uuid.Must(uuid.NewRandom()),
		ClientID:        testOIDCAuthorizationCodeID,
		Subject:         uuid.NullUUID{UUID: subject, Valid: subject != uuid.Nil},
		RequestedAt:     mock.Ctx.GetClock().Now().Add(-time.Minute),
		ExpiresAt:       mock.Ctx.GetClock().Now().Add(time.Hour),
		Form:            form.Encode(),
		RequestedScopes: model.StringSlicePipeDelimited{oidc.ScopeOpenID},
	}
}

func expectTestOIDCConsentSubject(t *testing.T, mock *mocks.MockAutheliaCtx, subject uuid.UUID) {
	t.Helper()

	mock.StorageMock.EXPECT().
		LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Eq("openid"), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, service, sectorID, username string) (*model.UserOpaqueIdentifier, error) {
			return &model.UserOpaqueIdentifier{Service: service, SectorID: sectorID, Username: username, Identifier: subject}, nil
		})
}
