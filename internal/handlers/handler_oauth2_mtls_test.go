// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"authelia.com/provider/jose"
	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
)

func TestOAuth2MTLSCertificateBoundAccessToken(t *testing.T) {
	ca, caKey := newTestMTLSCertificate(t, "Test Root CA", "", nil, nil)
	leaf, _ := newTestMTLSCertificate(t, "client", "client.example.com", ca, caKey)
	other, _ := newTestMTLSCertificate(t, "other", "other.example.com", ca, caKey)
	untrustedCA, untrustedCAKey := newTestMTLSCertificate(t, "Untrusted Root CA", "", nil, nil)
	untrusted, _ := newTestMTLSCertificate(t, "client", "client.example.com", untrustedCA, untrustedCAKey)

	testCases := []struct {
		name           string
		implementation string
		cert           *x509.Certificate
		expectedStatus int
		expected       map[string]any
	}{
		{"ShouldAuthenticateAndBindWithConnectionCertificate", "", leaf, http.StatusOK, nil},
		{"ShouldAuthenticateAndBindWithRFC9440Header", schema.MTLSImplementationRFC9440, leaf, http.StatusOK, nil},
		{"ShouldRejectConnectionCertificateWithOtherSubject", "", other, http.StatusBadRequest, testOIDCMTLSInvalidClientResponse},
		{"ShouldRejectRFC9440HeaderWithOtherSubject", schema.MTLSImplementationRFC9440, other, http.StatusBadRequest, testOIDCMTLSInvalidClientResponse},
		{"ShouldRejectRFC9440HeaderWithUntrustedIssuer", schema.MTLSImplementationRFC9440, untrusted, http.StatusBadRequest, testOIDCMTLSInvalidClientResponse},
		{"ShouldRejectMissingConnectionCertificate", "", nil, http.StatusBadRequest, testOIDCMTLSInvalidClientResponse},
		{"ShouldRejectMissingRFC9440Header", schema.MTLSImplementationRFC9440, nil, http.StatusBadRequest, testOIDCMTLSInvalidClientResponse},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCConfig(t)
			config.MTLS = schema.IdentityProvidersOpenIDConnectMTLS{
				Enabled:        true,
				Implementation: tc.implementation,
				TrustAnchors:   schema.NewX509CertificateChainFromCerts([]*x509.Certificate{ca}),
			}
			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{
				{
					ID:                                    testOIDCMTLSClientID,
					AuthorizationPolicy:                   "one_factor",
					GrantTypes:                            []string{oidc.GrantTypeClientCredentials},
					Scopes:                                []string{oidc.ScopeOpenID},
					TokenEndpointAuthMethod:               oidc.ClientAuthMethodTLSClientAuth,
					TLSClientAuthSANDNS:                   "client.example.com",
					TLSClientCertificateBoundAccessTokens: true,
				},
			}

			setupTestOIDCProvider(t, mock, config)
			setupTestOIDCSessionStore(t, mock)

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
				testOIDCFormParameterGrantType: []string{oidc.GrantTypeClientCredentials},
				oidc.FormParameterClientID:     []string{testOIDCMTLSClientID},
				oidc.FormParameterScope:        []string{oidc.ScopeOpenID},
			})

			setTestMTLSCertificate(r, tc.implementation, tc.cert, ca)

			OAuth2TokenPOST(mock.Ctx, rw, r)

			require.Equal(t, tc.expectedStatus, rw.Code)

			response := getTestOAuth2ErrorResponse(t, rw)

			if tc.expectedStatus != http.StatusOK {
				assert.Equal(t, tc.expected, response)

				return
			}

			token, ok := response["access_token"].(string)
			require.True(t, ok)
			assert.Equal(t, "bearer", response["token_type"])

			_, requester, err := mock.Ctx.Providers.OpenIDConnect.IntrospectToken(mock.Ctx, token, oauthelia2.AccessToken, oidc.NewSession())
			require.NoError(t, err)

			session, ok := requester.GetSession().(*oidc.Session)
			require.True(t, ok)
			assert.Equal(t, oauthelia2.X509CertificateSHA256Thumbprint(leaf), session.GetClientCertificateSHA256Thumbprint())

			userinfoCases := []struct {
				name   string
				cert   *x509.Certificate
				status int
			}{
				{"ShouldRejectUserinfoWithoutCertificate", nil, http.StatusUnauthorized},
				{"ShouldRejectUserinfoWithOtherCertificate", other, http.StatusUnauthorized},
				{"ShouldAllowUserinfoWithBoundCertificate", leaf, http.StatusOK},
			}

			for _, uc := range userinfoCases {
				t.Run(uc.name, func(t *testing.T) {
					rwu, ru := newTestOAuth2Request(t, fasthttp.MethodGet, testOIDCUserinfoEndpoint, nil)

					ru.Header.Set(fasthttp.HeaderAuthorization, "Bearer "+token)

					setTestMTLSCertificate(ru, tc.implementation, uc.cert, ca)

					OpenIDConnectUserinfo(mock.Ctx, rwu, ru)

					assert.Equal(t, uc.status, rwu.Code)

					if uc.status == http.StatusOK {
						assert.Equal(t, testOIDCMTLSClientID, getTestOAuth2ErrorResponse(t, rwu)[oidc.ClaimSubject])
					} else {
						assert.Contains(t, rwu.Header().Get(fasthttp.HeaderWWWAuthenticate), `error="invalid_token"`)
					}
				})
			}
		})
	}
}

func TestOAuth2MTLSEndpointAliasClientAssertion(t *testing.T) {
	testCases := []struct {
		name           string
		host           string
		audience       string
		expectedStatus int
		expected       map[string]any
	}{
		{"ShouldAcceptCanonicalAudienceOnAliasHost", testOIDCMTLSAliasHost, "https://login.example.com:8080", http.StatusOK, nil},
		{"ShouldAcceptCanonicalAudienceOnCanonicalHost", "login.example.com:8080", "https://login.example.com:8080", http.StatusOK, nil},
		{"ShouldRejectAliasAudienceOnAliasHost", testOIDCMTLSAliasHost, "https://" + testOIDCMTLSAliasHost, http.StatusBadRequest, testOIDCMTLSAliasAudienceResponse},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			require.NoError(t, err)

			config := newTestOIDCConfig(t)
			config.EnableClientDebugMessages = true
			config.MTLS = schema.IdentityProvidersOpenIDConnectMTLS{
				Enabled: true,
				EndpointAliases: []schema.IdentityProvidersOpenIDConnectMTLSEndpointAlias{
					{
						Issuer: &url.URL{Scheme: "https", Host: "login.example.com:8080"},
						URL:    &url.URL{Scheme: "https", Host: testOIDCMTLSAliasHost},
					},
				},
			}
			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{
				{
					ID:                          testOIDCMTLSClientID,
					AuthorizationPolicy:         "one_factor",
					GrantTypes:                  []string{oidc.GrantTypeClientCredentials},
					Scopes:                      []string{oidc.ScopeOpenID},
					TokenEndpointAuthMethod:     oidc.ClientAuthMethodPrivateKeyJWT,
					TokenEndpointAuthSigningAlg: oidc.SigningAlgECDSAUsingP256AndSHA256,
					JSONWebKeys: []schema.JWK{
						{
							KeyID:     "client-key",
							Use:       oidc.KeyUseSignature,
							Algorithm: oidc.SigningAlgECDSAUsingP256AndSHA256,
							Key:       key.Public(),
						},
					},
				},
			}

			setupTestOIDCProvider(t, mock, config)
			setupTestOIDCSessionStore(t, mock)

			mock.StorageMock.EXPECT().
				LoadOAuth2BlacklistedJTI(gomock.Any(), gomock.Any(), gomock.Any()).
				AnyTimes().
				Return(nil, sql.ErrNoRows)

			mock.StorageMock.EXPECT().
				SaveOAuth2BlacklistedJTI(gomock.Any(), gomock.Any()).
				AnyTimes().
				Return(nil)

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, "https://"+tc.host+"/api/oidc/token", url.Values{
				testOIDCFormParameterGrantType: []string{oidc.GrantTypeClientCredentials},
				oidc.FormParameterClientID:     []string{testOIDCMTLSClientID},
				oidc.FormParameterScope:        []string{oidc.ScopeOpenID},
				"client_assertion_type":        []string{"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
				"client_assertion":             []string{newTestMTLSClientAssertion(t, key, tc.audience)},
			})

			OAuth2TokenPOST(mock.Ctx, rw, r)

			require.Equal(t, tc.expectedStatus, rw.Code, rw.Body.String())

			response := getTestOAuth2ErrorResponse(t, rw)

			if tc.expectedStatus != http.StatusOK {
				assert.Equal(t, tc.expected, response)

				return
			}

			assert.Equal(t, "bearer", response["token_type"])

			issuer, err := mock.Ctx.IssuerURL()
			require.NoError(t, err)
			assert.Equal(t, "https://login.example.com:8080", issuer.String())
		})
	}
}

func TestOAuth2MTLSEndpointAliasDiscovery(t *testing.T) {
	testCases := []struct {
		name     string
		host     string
		expected map[string]any
	}{
		{
			"ShouldAdvertiseAliasesOnAliasHost",
			testOIDCMTLSAliasHost,
			testOIDCMTLSAliasMetadata,
		},
		{"ShouldAdvertiseAliasesOnCanonicalHost", "login.example.com:8080", testOIDCMTLSAliasMetadata},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCConfig(t)
			config.MTLS = schema.IdentityProvidersOpenIDConnectMTLS{
				Enabled: true,
				EndpointAliases: []schema.IdentityProvidersOpenIDConnectMTLSEndpointAlias{
					{
						Issuer: &url.URL{Scheme: "https", Host: "login.example.com:8080"},
						URL:    &url.URL{Scheme: "https", Host: testOIDCMTLSAliasHost},
					},
				},
			}

			setupTestOIDCProvider(t, mock, config)

			mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, tc.host)

			WellKnownOpenIDConfigurationGET(mock.Ctx)

			require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

			metadata := map[string]any{}

			require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &metadata))

			assert.Equal(t, "https://login.example.com:8080", metadata["issuer"])
			assert.Equal(t, "https://login.example.com:8080/api/oidc/token", metadata["token_endpoint"])
			assert.Equal(t, tc.expected, metadata["mtls_endpoint_aliases"])
		})
	}
}

func TestHandleVerifyGETAuthorizationBearerShouldReadCertificateHeaders(t *testing.T) {
	ca, caKey := newTestMTLSCertificate(t, "Test Root CA", "", nil, nil)
	leaf, _ := newTestMTLSCertificate(t, "client", "client.example.com", ca, caKey)
	other, _ := newTestMTLSCertificate(t, "other", "other.example.com", ca, caKey)

	testCases := []struct {
		name           string
		implementation string
		cert           *x509.Certificate
		expected       string
	}{
		{"ShouldAllowBoundTokenWithMatchingHeader", schema.MTLSImplementationHAProxy, leaf, ""},
		{"ShouldRejectBoundTokenWithOtherCertificateHeader", schema.MTLSImplementationHAProxy, other, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The client certificate does not match the certificate the access token is bound to."},
		{"ShouldRejectBoundTokenWithoutHeader", schema.MTLSImplementationHAProxy, nil, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The access token is bound to a client certificate but the request was not made over a mutually authenticated TLS connection."},
		{"ShouldRejectBoundTokenInConnectionMode", "", leaf, "error validating the client certificate binding: The access token provided is expired, revoked, malformed, or invalid for other reasons. The access token is bound to a client certificate which cannot be verified at this endpoint. The access token is bound to a client certificate but no trusted proxy client certificate header is configured, and the connection to this endpoint is not the client's."},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			config := newTestOIDCConfig(t)
			config.MTLS = schema.IdentityProvidersOpenIDConnectMTLS{
				Enabled:        true,
				Implementation: tc.implementation,
				TrustAnchors:   schema.NewX509CertificateChainFromCerts([]*x509.Certificate{ca}),
			}
			config.Discovery.BearerAuthorization = true
			config.Clients = []schema.IdentityProvidersOpenIDConnectClient{
				{
					ID:                                    testOIDCMTLSClientID,
					AuthorizationPolicy:                   "one_factor",
					GrantTypes:                            []string{oidc.GrantTypeClientCredentials},
					Scopes:                                []string{testOIDCScopeBearerAuthz},
					Audience:                              []string{"https://app.example.com/"},
					TokenEndpointAuthMethod:               oidc.ClientAuthMethodTLSClientAuth,
					TLSClientAuthSANDNS:                   "client.example.com",
					TLSClientCertificateBoundAccessTokens: true,
				},
			}

			setupTestOIDCProvider(t, mock, config)
			setupTestOIDCSessionStore(t, mock)

			rw, r := newTestOAuth2Request(t, fasthttp.MethodPost, testOIDCTokenEndpoint, url.Values{
				testOIDCFormParameterGrantType: []string{oidc.GrantTypeClientCredentials},
				oidc.FormParameterClientID:     []string{testOIDCMTLSClientID},
				oidc.FormParameterScope:        []string{testOIDCScopeBearerAuthz},
				testOIDCFormParameterAudience:  []string{"https://app.example.com/"},
			})

			setTestMTLSCertificate(r, tc.implementation, leaf, ca)

			OAuth2TokenPOST(mock.Ctx, rw, r)

			require.Equal(t, http.StatusOK, rw.Code, rw.Body.String())

			token, ok := getTestOAuth2ErrorResponse(t, rw)["access_token"].(string)
			require.True(t, ok)

			if tc.cert != nil {
				mock.Ctx.Request.Header.Set(schema.MTLSImplementations[schema.MTLSImplementationHAProxy].Leaf, ":"+base64.StdEncoding.EncodeToString(tc.cert.Raw)+":")
			}

			target, err := url.ParseRequestURI("https://app.example.com")
			require.NoError(t, err)

			object := authorization.NewObject(target, fasthttp.MethodGet)

			authn := &Authn{Header: HeaderAuthorization{Authorization: &model.Authorization{}}}

			require.NoError(t, authn.Header.Authorization.ParseBearer(token))

			details, clientID, ccs, level, err := handleVerifyGETAuthorizationBearer(mock.Ctx, authn, &object, false)

			assert.Nil(t, details)

			if tc.expected != "" {
				assert.EqualError(t, err, tc.expected)
				assert.Equal(t, "", clientID)
				assert.False(t, ccs)
				assert.Equal(t, authentication.NotAuthenticated, level)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, testOIDCMTLSClientID, clientID)
			assert.True(t, ccs)
			assert.Equal(t, authentication.OneFactor, level)
		})
	}
}

var testOIDCMTLSAliasMetadata = map[string]any{ //nolint:gosec
	"token_endpoint":                        "https://mtls.example.com:9443/api/oidc/token",
	"revocation_endpoint":                   "https://mtls.example.com:9443/api/oidc/revocation",
	"introspection_endpoint":                "https://mtls.example.com:9443/api/oidc/introspection",
	"device_authorization_endpoint":         "https://mtls.example.com:9443/api/oidc/device-authorization",
	"pushed_authorization_request_endpoint": "https://mtls.example.com:9443/api/oidc/pushed-authorization-request",
	"userinfo_endpoint":                     "https://mtls.example.com:9443/api/oidc/userinfo",
}

const testOIDCMTLSAliasHost = "mtls.example.com:9443"

func newTestMTLSClientAssertion(t *testing.T, key *ecdsa.PrivateKey, audience string) (assertion string) {
	t.Helper()

	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: key},
		(&jose.SignerOptions{}).WithHeader(jose.HeaderKey("kid"), "client-key").WithType("client-authentication+jwt"),
	)
	require.NoError(t, err)

	now := time.Now()

	payload, err := json.Marshal(map[string]any{
		"iss": testOIDCMTLSClientID,
		"sub": testOIDCMTLSClientID,
		"aud": audience,
		"jti": uuid.Must(uuid.NewRandom()).String(),
		"iat": now.Unix(),
		"exp": now.Add(time.Minute).Unix(),
	})
	require.NoError(t, err)

	object, err := signer.Sign(payload)
	require.NoError(t, err)

	assertion, err = object.CompactSerialize()
	require.NoError(t, err)

	return assertion
}

var testOIDCMTLSAliasAudienceResponse = map[string]any{
	"error":             "invalid_client",
	"error_description": "Client authentication failed (e.g., unknown client, no client authentication included, or unsupported authentication method). The required credentials were not found, used an unknown method, could not be parsed, were otherwise malformed, or were otherwise incorrect. OAuth 2.0 client with id 'mtls-client' provided a client assertion that has an invalid audience. The client assertion was expected to have an 'aud' claim which matches one of the values 'https://login.example.com:8080' but the 'aud' claim had the values 'https://mtls.example.com:9443'.",
}

var testOIDCMTLSInvalidClientResponse = map[string]any{
	"error":             "invalid_client",
	"error_description": "Client authentication failed (e.g., unknown client, no client authentication included, or unsupported authentication method). The required credentials were not found, used an unknown method, could not be parsed, were otherwise malformed, or were otherwise incorrect.",
}

func setTestMTLSCertificate(r *http.Request, implementation string, cert, ca *x509.Certificate) {
	if cert == nil {
		return
	}

	if implementation == "" {
		r.TLS = &tls.ConnectionState{
			PeerCertificates: []*x509.Certificate{cert},
			VerifiedChains:   [][]*x509.Certificate{{cert, ca}},
		}

		return
	}

	r.Header.Set(schema.MTLSImplementations[implementation].Leaf, ":"+base64.StdEncoding.EncodeToString(cert.Raw)+":")
}

func newTestMTLSCertificate(t *testing.T, cn, dns string, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (cert *x509.Certificate, key *ecdsa.PrivateKey) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}

	if parent == nil {
		template.IsCA = true
		template.BasicConstraintsValid = true
		template.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature
		parent, parentKey = template, key
	} else {
		template.KeyUsage = x509.KeyUsageDigitalSignature
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		template.DNSNames = []string{dns}
	}

	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, parentKey)
	require.NoError(t, err)

	cert, err = x509.ParseCertificate(der)
	require.NoError(t, err)

	return cert, key
}
