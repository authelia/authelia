// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
)

var testOIDCKeyRSA2048 *rsa.PrivateKey

var regexpJSONWebKeySetIssuerError = regexp.MustCompile(`^JSON Web Key Set Request could not be processed: `)

var (
	regexpOAuth2DiscoveryIssuerError        = regexp.MustCompile(`^OAuth 2\.0 Discovery Request could not be processed: `)
	regexpOpenIDConnectDiscoveryIssuerError = regexp.MustCompile(`^OpenID Connect 1\.0 Discovery Request could not be processed: `)
)

var regexpUnableToFindJSONWebKey = regexp.MustCompile(`Unable to find JSON web key with kid '', use 'sig', and alg 'RS256' in JSON Web Key Set$`)

var (
	regexpAccessRequestIssuerError = regexp.MustCompile(`^Access Request could not be processed: `)
	regexpAccessRequestFailed      = regexp.MustCompile(`^Access Request failed with error: `)
)

var (
	regexpIntrospectionRequestIssuerError = regexp.MustCompile(`^Introspection Request with id '[^']+' could not be processed: `)
	regexpIntrospectionRequestFailed      = regexp.MustCompile(`^Introspection Request with id '[^']+' failed with error$`)
)

var regexpErrorInvalidClient = regexp.MustCompile(`^Client authentication failed \(e\.g\., unknown client, no client authentication included, or unsupported authentication method\)\.`)

var (
	regexpRevocationRequestIssuerError = regexp.MustCompile(`^Revocation Request with id '[^']+' could not be processed: `)
	regexpRevocationRequestFailed      = regexp.MustCompile(`^Revocation Request with id '[^']+' failed with error: `)
)

var (
	regexpPARIssuerError = regexp.MustCompile(`^Pushed Authorization Request could not be processed: `)
	regexpPARFailed      = regexp.MustCompile(`^Pushed Authorization Request failed with error: `)
)

var (
	regexpUserInfoIssuerError    = regexp.MustCompile(`^User Info Request with id '[^']+' could not be processed: `)
	regexpUserInfoFailed         = regexp.MustCompile(`^User Info Request with id '[^']+' failed with error: `)
	regexpUserInfoIssuerMismatch = regexp.MustCompile(`^User Info Request with id '[^']+' could not be processed: .*issuer did not match`)
)

var (
	regexpDeviceAuthorizationIssuerError         = regexp.MustCompile(`^Device Authorization Request could not be processed: `)
	regexpDeviceAuthorizationUserFlowIssuerError = regexp.MustCompile(`^Device Authorization Request during the User Authorization Flow could not be processed: `)
)

var (
	regexpAnyError                        = regexp.MustCompile(`.`)
	regexpErrorClientAuthenticationFailed = regexp.MustCompile(`^Client authentication failed`)
)

var (
	regexpAuthorizationIssuerError           = regexp.MustCompile(`^Authorization Request could not be processed: `)
	regexpAuthorizationFailed                = regexp.MustCompile(`^Authorization Request .*(failed|could not be processed)`)
	regexpAuthorizationPromptNoneAnonymous   = regexp.MustCompile(`the 'prompt' type of 'none' was requested but the user is not logged in$`)
	regexpAuthorizationPromptNoneLogin       = regexp.MustCompile(`the 'prompt' type of 'none' was requested but the user is required to authenticate again$`)
	regexpAuthorizationPromptNoneConsent     = regexp.MustCompile(`the 'prompt' type of 'none' was requested but the user is required to provide consent$`)
	regexpAuthorizationPromptNoneInteraction = regexp.MustCompile(`the 'prompt' type of 'none' was requested but the user is required to perform additional authentication$`)
)

var regexpConsentMalformedChallengeID = regexp.MustCompile(`error occurred parsing the consent id [(]challenge[)] 'not-a-uuid'`)

var regexpAccessRequestIssuerMismatch = regexp.MustCompile(`^Access Request with id '[^']+' could not be processed: `)

var regexpUserInfoNotAccessToken = regexp.MustCompile(`The credential was of type 'refresh_token' rather than 'access_token'\.$`)

var regexpUnsafeTargetURI = regexp.MustCompile(`^Error occurred determining if the URI '.*' is safe to redirect to as it could not be parsed$`)

var regexpDeviceAuthorizationClaimsParseError = regexp.MustCompile(`error occurred parsing the claims parameter$`)

var regexpAccessResponseCreationFailed = regexp.MustCompile(`^Access Response for Request with id '[^']+' failed to be created with error: `)

type testOIDCSessionStore struct {
	FailSaves bool
	Sessions  map[storage.OAuth2SessionType]map[string]model.OAuth2Session
	Ended     map[string]bool
}

func mustGetTestOIDCKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	if testOIDCKeyRSA2048 == nil {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)

		testOIDCKeyRSA2048 = key
	}

	return testOIDCKeyRSA2048
}

func newTestOIDCConfig(t *testing.T) *schema.IdentityProvidersOpenIDConnect {
	t.Helper()

	return &schema.IdentityProvidersOpenIDConnect{
		HMACSecret: "abcdefghijklmnopqrstuvwxyz1234567890",
		JSONWebKeys: []schema.JWK{
			{
				KeyID:            testOIDCKeyID,
				Use:              oidc.KeyUseSignature,
				Algorithm:        oidc.SigningAlgRSAUsingSHA256,
				Key:              mustGetTestOIDCKey(t),
				CertificateChain: schema.X509CertificateChain{},
			},
		},
		ClaimsPolicies: map[string]schema.IdentityProvidersOpenIDConnectClaimsPolicy{
			testOIDCClaimsPolicyMerged: {IDTokenAudienceMode: oidc.IDTokenAudienceModeExperimentalMerged},
		},
	}
}

func setupTestOIDCProvider(t *testing.T, mock *mocks.MockAutheliaCtx, config *schema.IdentityProvidersOpenIDConnect) {
	t.Helper()

	if config == nil {
		config = newTestOIDCConfig(t)
	}

	mock.Ctx.Configuration.IdentityProviders.OIDC = config

	var err error

	mock.Ctx.Providers.OpenIDConnect, err = oidc.NewOpenIDConnectProvider(&mock.Ctx.Configuration, mock.StorageMock, mock.Ctx.Providers.Templates)

	require.NoError(t, err)

	mock.Ctx.Providers.UserAttributeResolver = expression.NewUserAttributes(&mock.Ctx.Configuration)

	require.NotNil(t, mock.Ctx.Providers.OpenIDConnect)
}

func clearForwardedHeaders(mock *mocks.MockAutheliaCtx) {
	mock.Ctx.Request.Header.Del(fasthttp.HeaderXForwardedHost)
	mock.Ctx.Request.Header.Del("X-Forwarded-Host")
}

func newTestOIDCConfigNoRSAKey(t *testing.T) *schema.IdentityProvidersOpenIDConnect {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	return &schema.IdentityProvidersOpenIDConnect{
		HMACSecret: "abcdefghijklmnopqrstuvwxyz1234567890",
		JSONWebKeys: []schema.JWK{
			{
				KeyID:            "ecdsa-default",
				Use:              oidc.KeyUseSignature,
				Algorithm:        oidc.SigningAlgECDSAUsingP256AndSHA256,
				Key:              key,
				CertificateChain: schema.X509CertificateChain{},
			},
		},
	}
}

func newTestOAuth2Request(t *testing.T, method, uri string, values url.Values) (rw *httptest.ResponseRecorder, r *http.Request) {
	t.Helper()

	var body io.Reader

	if values != nil && method == fasthttp.MethodPost {
		body = strings.NewReader(values.Encode())
	}

	r = httptest.NewRequest(method, uri, body)

	if values != nil {
		if method == fasthttp.MethodPost {
			r.Header.Set(fasthttp.HeaderContentType, "application/x-www-form-urlencoded")
		} else {
			r.URL.RawQuery = values.Encode()
		}
	}

	r.Header.Set(headerSecFetchSite, "same-origin")

	return httptest.NewRecorder(), r
}

func getTestOAuth2ErrorResponse(t *testing.T, rw *httptest.ResponseRecorder) (response map[string]any) {
	t.Helper()

	response = map[string]any{}

	require.NoError(t, json.Unmarshal(rw.Body.Bytes(), &response))

	return response
}

func mustDecodeTestSecret(t *testing.T, value string) *schema.PasswordDigest {
	t.Helper()

	digest, err := schema.DecodePasswordDigest(value)

	require.NoError(t, err)

	return digest
}

func newTestOIDCClientCredentialsClient(t *testing.T) schema.IdentityProvidersOpenIDConnectClient {
	t.Helper()

	return schema.IdentityProvidersOpenIDConnectClient{
		ID:                      testOIDCClientCredentialsID,
		Secret:                  mustDecodeTestSecret(t, testOIDCClientSecretDigest),
		AuthorizationPolicy:     "one_factor",
		GrantTypes:              []string{oidc.GrantTypeClientCredentials},
		Scopes:                  []string{testOIDCScopeBearerAuthz},
		Audience:                []string{"https://app.example.com"},
		TokenEndpointAuthMethod: oidc.ClientAuthMethodClientSecretPost,
	}
}

func setupTestOIDCSessionStore(t *testing.T, mock *mocks.MockAutheliaCtx) (store *testOIDCSessionStore) {
	t.Helper()

	sessions := map[storage.OAuth2SessionType]map[string]model.OAuth2Session{}

	store = &testOIDCSessionStore{Sessions: sessions, Ended: map[string]bool{}}

	mock.StorageMock.EXPECT().
		IsOAuth2SessionEnded(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sid string) (bool, error) {
			return store.Ended[sid], nil
		})

	mock.StorageMock.EXPECT().
		BeginTX(gomock.Any()).
		AnyTimes().
		DoAndReturn(func(ctx context.Context) (context.Context, error) {
			return ctx, nil
		})

	mock.StorageMock.EXPECT().
		Commit(gomock.Any()).
		AnyTimes().
		Return(nil)

	mock.StorageMock.EXPECT().
		Rollback(gomock.Any()).
		AnyTimes().
		Return(nil)

	mock.StorageMock.EXPECT().
		SaveOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sessionType storage.OAuth2SessionType, session model.OAuth2Session) (err error) {
			if store.FailSaves {
				return fmt.Errorf("error in db")
			}

			if _, ok := sessions[sessionType]; !ok {
				sessions[sessionType] = map[string]model.OAuth2Session{}
			}

			sessions[sessionType][session.Signature] = session

			return nil
		})

	mock.StorageMock.EXPECT().
		LoadOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sessionType storage.OAuth2SessionType, signature string) (session *model.OAuth2Session, err error) {
			if s, ok := sessions[sessionType][signature]; ok {
				return &s, nil
			}

			return nil, sql.ErrNoRows
		})

	mock.StorageMock.EXPECT().
		LoadOAuth2RefreshTokenSessionState(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, signature string) (state *model.OAuth2RefreshTokenSessionState, err error) {
			if s, ok := sessions[storage.OAuth2SessionTypeRefreshToken][signature]; ok {
				return &model.OAuth2RefreshTokenSessionState{AccessSignature: s.AccessSignature, Active: s.Active, Revoked: s.Revoked, GraceDeadline: s.GraceDeadline}, nil
			}

			return nil, sql.ErrNoRows
		})

	mock.StorageMock.EXPECT().
		RevokeOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sessionType storage.OAuth2SessionType, signature string) (err error) {
			if s, ok := sessions[sessionType][signature]; ok {
				s.Active = false
				sessions[sessionType][signature] = s
			}

			return nil
		})

	mock.StorageMock.EXPECT().
		DeactivateOAuth2Session(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sessionType storage.OAuth2SessionType, signature string) (err error) {
			if s, ok := sessions[sessionType][signature]; ok {
				s.Active = false
				sessions[sessionType][signature] = s
			}

			return nil
		})

	mock.StorageMock.EXPECT().
		RevokeOAuth2SessionByRequestID(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sessionType storage.OAuth2SessionType, requestID string) (err error) {
			for signature, s := range sessions[sessionType] {
				if s.RequestID == requestID {
					s.Active, s.Revoked = false, true
					sessions[sessionType][signature] = s
				}
			}

			return nil
		})

	mock.StorageMock.EXPECT().
		DeactivateOAuth2SessionByRequestID(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, sessionType storage.OAuth2SessionType, requestID string) (err error) {
			for signature, s := range sessions[sessionType] {
				if s.RequestID == requestID {
					s.Active = false
					sessions[sessionType][signature] = s
				}
			}

			return nil
		})

	return store
}

func mustGetTestOIDCClientCredentialsToken(t *testing.T, mock *mocks.MockAutheliaCtx) (token string) {
	t.Helper()

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
		testOIDCFormParameterGrantType:    []string{oidc.GrantTypeClientCredentials},
		oidc.FormParameterClientID:        []string{testOIDCClientCredentialsID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		oidc.FormParameterScope:           []string{testOIDCScopeBearerAuthz},
		testOIDCFormParameterAudience:     []string{"https://app.example.com"},
	})

	OAuth2TokenPOST(mock.Ctx, rw, r)

	require.Equal(t, http.StatusOK, rw.Code)

	response := getTestOAuth2ErrorResponse(t, rw)

	token, ok := response["access_token"].(string)

	require.True(t, ok)
	require.NotEmpty(t, token)

	return token
}

func setupTestOIDCConsentStore(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	consents := map[uuid.UUID]*model.OAuth2ConsentSession{}

	id := 0

	mock.StorageMock.EXPECT().
		SaveOAuth2ConsentSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, consent *model.OAuth2ConsentSession) (err error) {
			id++

			stored := *consent
			stored.ID = id

			consents[consent.ChallengeID] = &stored

			return nil
		})

	mock.StorageMock.EXPECT().
		LoadOAuth2ConsentSessionByChallengeID(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, challengeID uuid.UUID) (consent *model.OAuth2ConsentSession, err error) {
			if stored, ok := consents[challengeID]; ok {
				value := *stored

				return &value, nil
			}

			return nil, sql.ErrNoRows
		})

	mock.StorageMock.EXPECT().
		SaveOAuth2ConsentSessionResponse(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, consent *model.OAuth2ConsentSession, authorized bool) (err error) {
			stored := *consent
			stored.Authorized = authorized

			consents[consent.ChallengeID] = &stored

			return nil
		})

	mock.StorageMock.EXPECT().
		SaveOAuth2ConsentSessionBinding(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, consent *model.OAuth2ConsentSession) (err error) {
			stored, ok := consents[consent.ChallengeID]

			if !ok || stored.ID != consent.ID || stored.Binding != "" || stored.Responded() {
				return storage.ErrNoRowsAffected
			}

			stored.Binding = consent.Binding

			return nil
		})

	mock.StorageMock.EXPECT().
		LoadOAuth2ConsentSessionLatestGranted(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, clientID string, subject uuid.UUID) (consent *model.OAuth2ConsentSession, err error) {
			for _, stored := range consents {
				switch {
				case stored.ClientID != clientID, !stored.Subject.Valid, stored.Subject.UUID != subject, !stored.Granted, !stored.RespondedAt.Valid:
					continue
				case consent == nil, stored.RespondedAt.Time.After(consent.RespondedAt.Time), stored.RespondedAt.Time.Equal(consent.RespondedAt.Time) && stored.ID > consent.ID:
					value := *stored

					consent = &value
				}
			}

			if consent == nil {
				return nil, sql.ErrNoRows
			}

			return consent, nil
		})

	mock.StorageMock.EXPECT().
		SaveOAuth2ConsentSessionGranted(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, id int) (err error) {
			for _, consent := range consents {
				if consent.ID == id {
					consent.Granted = true
				}
			}

			return nil
		})
}

func setupTestOIDCSubjectStore(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	identifiers := map[string]model.UserOpaqueIdentifier{}

	mock.StorageMock.EXPECT().
		LoadUserOpaqueIdentifierBySignature(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, service, sectorID, username string) (identifier *model.UserOpaqueIdentifier, err error) {
			key := service + ":" + sectorID + ":" + username

			if value, ok := identifiers[key]; ok {
				return &value, nil
			}

			value := model.UserOpaqueIdentifier{
				Service:    service,
				SectorID:   sectorID,
				Username:   username,
				Identifier: uuid.Must(uuid.NewRandom()),
			}

			identifiers[key] = value

			return &value, nil
		})

	mock.StorageMock.EXPECT().
		SaveUserOpaqueIdentifier(gomock.Any(), gomock.Any()).
		AnyTimes().
		Return(nil)

	mock.StorageMock.EXPECT().
		LoadUserOpaqueIdentifier(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, identifier uuid.UUID) (subject *model.UserOpaqueIdentifier, err error) {
			for _, value := range identifiers {
				if value.Identifier == identifier {
					v := value

					return &v, nil
				}
			}

			return nil, sql.ErrNoRows
		})
}

func setupTestOIDCSessionIDStore(t *testing.T, mock *mocks.MockAutheliaCtx) (records map[string]model.OAuth2SessionID) {
	t.Helper()

	records = map[string]model.OAuth2SessionID{}

	mock.StorageMock.EXPECT().
		GetOrCreateOAuth2SessionID(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, issuer, sectorID, publicID string) (record *model.OAuth2SessionID, err error) {
			key := issuer + ":" + sectorID + ":" + publicID

			if value, ok := records[key]; ok {
				return &value, nil
			}

			value := model.OAuth2SessionID{
				Issuer:    issuer,
				SectorID:  sectorID,
				PublicID:  publicID,
				SessionID: uuid.Must(uuid.NewRandom()),
			}

			records[key] = value

			return &value, nil
		})

	mock.StorageMock.EXPECT().
		SaveOAuth2SessionIDClient(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		Return(nil)

	return records
}

func newTestOIDCUserSession(level int) session.UserSession {
	now := time.Now().Unix()

	us := session.UserSession{
		CookieDomain:             exampleDotCom,
		Username:                 testUsername,
		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{UsernameAndPassword: true},
		LastActivity:             now,
	}

	if level >= 1 {
		us.FirstFactorAuthnTimestamp = now
	}

	if level >= 2 {
		us.SecondFactorAuthnTimestamp = now
		us.AuthenticationMethodRefs.TOTP = true
	}

	return us
}

func newTestOIDCUserDetails() *authentication.UserDetails {
	return &authentication.UserDetails{
		Username:    testUsername,
		DisplayName: testDisplayName,
		Emails:      []string{testEmail},
		Groups:      []string{"dev"},
	}
}

const testOAuth2UserAgentBindingAnotherUserAgent = "YXV0aGVsaWEtb2F1dGgyLWJpbmRpbmctYW5vdGhlciE"

func setupTestOIDCUserDetails(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	details := newTestOIDCUserDetails()

	mock.UserProviderMock.EXPECT().
		GetDetails(testUsername).
		AnyTimes().
		Return(details, nil)

	mock.UserProviderMock.EXPECT().
		GetDetailsExtended(testUsername).
		AnyTimes().
		Return(&authentication.UserDetailsExtended{UserDetails: details}, nil)

	setupTestOIDCUserDetailsDigest(mock)
}

func setupTestOIDCUserDetailsDigest(mock *mocks.MockAutheliaCtx) {
	var stored *model.UserDetailsDigest

	mock.StorageMock.EXPECT().
		LoadUserDetailsDigest(gomock.Any(), testUsername).
		AnyTimes().
		DoAndReturn(func(_ context.Context, _ string) (*model.UserDetailsDigest, error) {
			return stored, nil
		})

	mock.StorageMock.EXPECT().
		SaveUserDetailsDigest(gomock.Any(), testUsername, gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, _ string, digest model.UserDetailsDigest) error {
			stored = &digest

			return nil
		})
}

func mustGetTestOIDCSubject(t *testing.T, mock *mocks.MockAutheliaCtx, clientID string) (subject uuid.UUID) {
	t.Helper()

	client, err := mock.Ctx.Providers.OpenIDConnect.GetRegisteredClient(mock.Ctx, clientID)

	require.NoError(t, err)

	subject, err = mock.Ctx.Providers.OpenIDConnect.GetSubject(mock.Ctx, client.GetSectorIdentifierURI(), testUsername)

	require.NoError(t, err)

	return subject
}

func setupTestOIDCDeviceCodeStore(t *testing.T, mock *mocks.MockAutheliaCtx) (stored func() []*model.OAuth2DeviceCodeSession) {
	t.Helper()

	sessions := map[string]*model.OAuth2DeviceCodeSession{}

	store := func(session *model.OAuth2DeviceCodeSession) {
		stored := *session

		if stored.ID == 0 {
			stored.ID = len(sessions) + 1
		}

		sessions[stored.UserCodeSignature] = &stored
	}

	mock.StorageMock.EXPECT().
		SaveOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, session *model.OAuth2DeviceCodeSession) error {
			store(session)

			return nil
		})

	mock.StorageMock.EXPECT().
		UpdateOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, session *model.OAuth2DeviceCodeSession) error {
			store(session)

			return nil
		})

	mock.StorageMock.EXPECT().
		UpdateOAuth2DeviceCodeSessionData(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, session *model.OAuth2DeviceCodeSession) error {
			store(session)

			return nil
		})

	mock.StorageMock.EXPECT().
		LoadOAuth2DeviceCodeSessionByUserCode(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, signature string) (session *model.OAuth2DeviceCodeSession, err error) {
			if stored, ok := sessions[signature]; ok {
				value := *stored

				return &value, nil
			}

			return nil, sql.ErrNoRows
		})

	bySignature := func(signature string) *model.OAuth2DeviceCodeSession {
		for _, stored := range sessions {
			if stored.Signature == signature {
				return stored
			}
		}

		return nil
	}

	mock.StorageMock.EXPECT().
		DecideOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
			stored := bySignature(session.Signature)

			if stored == nil || stored.Status != model.OAuth2DeviceCodeStatusClaimed || stored.ChallengeID != session.ChallengeID {
				return storage.ErrNoRowsAffected
			}

			store(session)

			return nil
		})

	mock.StorageMock.EXPECT().
		ClaimOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
			stored := bySignature(session.Signature)

			if stored == nil || stored.Status != model.OAuth2DeviceCodeStatusNew || stored.ChallengeID.Valid || !stored.Active || stored.Revoked {
				return storage.ErrNoRowsAffected
			}

			stored.ChallengeID, stored.Status, stored.Active = session.ChallengeID, session.Status, session.Active

			return nil
		})

	mock.StorageMock.EXPECT().
		LoadOAuth2DeviceCodeSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, signature string) (session *model.OAuth2DeviceCodeSession, err error) {
			if stored := bySignature(signature); stored != nil {
				value := *stored

				return &value, nil
			}

			return nil, sql.ErrNoRows
		})

	setupTestOIDCDeviceCodeStoreDecision(mock, sessions, bySignature)

	return func() []*model.OAuth2DeviceCodeSession {
		values := make([]*model.OAuth2DeviceCodeSession, 0, len(sessions))

		for _, value := range sessions {
			values = append(values, value)
		}

		return values
	}
}

func setupTestOIDCDeviceCodeStoreDecision(mock *mocks.MockAutheliaCtx, sessions map[string]*model.OAuth2DeviceCodeSession, bySignature func(signature string) *model.OAuth2DeviceCodeSession) {
	mock.StorageMock.EXPECT().
		LoadOAuth2DeviceCodeSessionByChallengeID(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, challengeID uuid.UUID) (session *model.OAuth2DeviceCodeSession, err error) {
			for _, stored := range sessions {
				if stored.ChallengeID.Valid && stored.ChallengeID.UUID == challengeID && !stored.Revoked {
					value := *stored

					return &value, nil
				}
			}

			return nil, sql.ErrNoRows
		})

	mock.StorageMock.EXPECT().
		DenyOAuth2DeviceCodeSession(gomock.Any(), gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, signature string, challengeID uuid.UUID) (err error) {
			stored := bySignature(signature)

			if stored == nil || stored.Status != model.OAuth2DeviceCodeStatusClaimed || !stored.ChallengeID.Valid || stored.ChallengeID.UUID != challengeID || !stored.Active || stored.Revoked {
				return storage.ErrNoRowsAffected
			}

			stored.Status, stored.Active = model.OAuth2DeviceCodeStatusDenied, false

			return nil
		})
}

func mustGetTestOIDCUserCode(t *testing.T, mock *mocks.MockAutheliaCtx) (userCode string) {
	t.Helper()

	rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCDeviceAuthorizationEndpoint, url.Values{
		oidc.FormParameterClientID:        []string{testOIDCDeviceCodeID},
		testOIDCFormParameterClientSecret: []string{testOIDCClientSecretValue},
		oidc.FormParameterScope:           []string{oidc.ScopeOpenID},
	})

	OAuth2DeviceAuthorizationPOST(mock.Ctx, rw, r)

	require.Equal(t, http.StatusOK, rw.Code)

	response := getTestOAuth2ErrorResponse(t, rw)

	userCode, ok := response[oidc.FormParameterUserCode].(string)

	require.True(t, ok)
	require.NotEmpty(t, userCode)

	return userCode
}

func mustClaimTestOIDCDeviceCodeSession(t *testing.T, mock *mocks.MockAutheliaCtx, userCode string, consent *model.OAuth2ConsentSession) {
	t.Helper()

	signature, err := mock.Ctx.Providers.OpenIDConnect.Strategy.Core.RFC8628UserCodeSignature(mock.Ctx, userCode)
	require.NoError(t, err)

	device, err := mock.Ctx.Providers.StorageProvider.LoadOAuth2DeviceCodeSessionByUserCode(mock.Ctx, signature)
	require.NoError(t, err)

	device.ChallengeID = uuid.NullUUID{UUID: consent.ChallengeID, Valid: true}
	device.Status = model.OAuth2DeviceCodeStatusClaimed

	require.NoError(t, mock.Ctx.Providers.StorageProvider.ClaimOAuth2DeviceCodeSession(mock.Ctx, device))

	consent.Authorized = true
	consent.SetRespondedAt(mock.Ctx.GetClock().Now(), 0)
}

func mustGetTestOIDCAuthorizationCode(t *testing.T, mock *mocks.MockAutheliaCtx, values url.Values) (code string) {
	t.Helper()

	rw, r := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCAuthorizationEndpoint, values)

	OAuth2AuthorizationGET(mock.Ctx, rw, r)

	require.Equal(t, http.StatusSeeOther, rw.Code)

	location, err := url.Parse(rw.Header().Get(fasthttp.HeaderLocation))

	require.NoError(t, err)
	require.Empty(t, location.Query().Get("error"), location.Query().Get("error_description"))

	code = location.Query().Get(testOIDCFormParameterCode)

	require.NotEmpty(t, code)

	return code
}

func setupTestOIDCPARStore(t *testing.T, mock *mocks.MockAutheliaCtx) {
	t.Helper()

	sessions := map[string]model.OAuth2PushedAuthorizationSession{}

	save := func(_ context.Context, par model.OAuth2PushedAuthorizationSession) (err error) {
		sessions[par.Signature] = par

		return nil
	}

	mock.StorageMock.EXPECT().
		SaveOAuth2PushedAuthorizationSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(save)

	mock.StorageMock.EXPECT().
		UpdateOAuth2PushedAuthorizationSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(save)

	mock.StorageMock.EXPECT().
		LoadOAuth2PushedAuthorizationSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, signature string) (par *model.OAuth2PushedAuthorizationSession, err error) {
			if value, ok := sessions[signature]; ok {
				return &value, nil
			}

			return nil, sql.ErrNoRows
		})

	mock.StorageMock.EXPECT().
		RevokeOAuth2PushedAuthorizationSession(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(_ context.Context, signature string) (err error) {
			if value, ok := sessions[signature]; ok {
				value.Revoked = true
				sessions[signature] = value
			}

			return nil
		})
}

func newTestOIDCPreConfiguredClient(t *testing.T) schema.IdentityProvidersOpenIDConnectClient {
	t.Helper()

	client := newTestOIDCAuthorizationCodeClient(t)

	client.ConsentMode = "pre-configured"
	client.ConsentPreConfiguredDuration = &testOIDCPreConfiguredDuration

	return client
}

func mustSaveTestUserSession(t *testing.T, mock *mocks.MockAutheliaCtx, username string) (userSession session.UserSession, issuer string) {
	t.Helper()

	userSession, err := mock.Ctx.GetSession()
	require.NoError(t, err)

	userSession.Username = username

	require.NoError(t, mock.Ctx.SaveSession(&userSession))

	provider, err := mock.Ctx.GetSessionProvider()
	require.NoError(t, err)

	return userSession, provider.GetIssuer()
}
