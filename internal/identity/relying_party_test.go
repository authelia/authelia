// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package identity

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"authelia.com/client/oauth2"
	"authelia.com/provider/jose"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestRelyingPartyCompleteShouldValidateTheResponse(t *testing.T) {
	testCases := []struct {
		name     string
		have     func(request *CompletionRequest)
		expected error
	}{
		{"ShouldAcceptTheIssuer", func(request *CompletionRequest) { request.Parameters.Set("iss", githubIssuer) }, nil},
		{"ShouldRejectAnotherState", func(request *CompletionRequest) { request.Parameters.Set("state", "other") }, oauth2.ErrStateMismatch},
		{"ShouldRejectAnAbsentState", func(request *CompletionRequest) { request.Parameters.Del("state") }, oauth2.ErrStateMismatch},
		{"ShouldRejectARepeatedState", func(request *CompletionRequest) { request.Parameters.Add("state", "other") }, oauth2.ErrParameterRepeated},
		{"ShouldRejectARepeatedCode", func(request *CompletionRequest) { request.Parameters.Add("code", "other") }, oauth2.ErrParameterRepeated},
		{"ShouldRejectAnAbsentCode", func(request *CompletionRequest) { request.Parameters.Del("code") }, oauth2.ErrCodeMissing},
		{"ShouldRejectAnotherIssuer", func(request *CompletionRequest) { request.Parameters.Set("iss", "https://op.example.com") }, oauth2.ErrIssuerMismatch},
		{"ShouldRejectAnotherResponseMode", func(request *CompletionRequest) { request.ResponseMode = ResponseModeFormPost }, oauth2.ErrResponseModeMismatch},
		{"ShouldRejectAnotherRedirectURI", func(request *CompletionRequest) { request.RedirectURI = "https://other.example.com/cb" }, ErrRedirectURIMismatch},
		{"ShouldRejectAnAbsentHandle", func(request *CompletionRequest) { request.Handle = nil }, ErrHandleInvalid},
		{"ShouldRejectAMalformedHandle", func(request *CompletionRequest) { request.Handle = []byte("{}") }, ErrHandleInvalid},
		{"ShouldRejectATruncatedHandle", func(request *CompletionRequest) { request.Handle = request.Handle[:len(request.Handle)-1] }, ErrHandleInvalid},
		{"ShouldRejectAHandleWithTrailingData", func(request *CompletionRequest) { request.Handle = append(request.Handle, 0xc0) }, ErrHandleInvalid},
		{"ShouldRejectAnEmptyHandle", func(request *CompletionRequest) {
			request.Handle, request.RedirectURI = newTestStateHandle(oauth2.State{}), ""
		}, oauth2.ErrStateInvalid},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var requests int

			server := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				requests++

				rw.Header().Set(headerContentType, mimeApplicationJSON)

				_, _ = rw.Write([]byte(`{"access_token":"at","token_type":"bearer","scope":"read:user,user:email"}`))
			}))

			defer server.Close()

			rp, err := newOAuth2RelyingParty("github", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{
				ClientID: "abc", ClientSecret: "secret", TokenEndpointAuthMethod: "client_secret_basic",
			}, githubIssuer, githubAuthorizationEndpoint, server.URL, providerOptions{caCertPool: newTestCertPool(server)})
			require.NoError(t, err)

			request := newTestCompletionRequest(t, githubIssuer, "abc")

			tc.have(&request)

			result, _, err := rp.complete(t.Context(), request)

			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)
				assert.NotContains(t, err.Error(), "the-verifier")
				assert.Zero(t, requests, "the provider must not be contacted for a response which is rejected")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "at", result.Token.AccessToken)
			assert.Equal(t, 1, requests)
		})
	}
}

func TestRelyingPartyCompleteShouldDescribeErrorResponses(t *testing.T) {
	testCases := []struct {
		name       string
		parameters url.Values
		status     int
		body       string
		expected   []string
	}{
		{"ShouldDescribeAnAuthorizationError", url.Values{"error": {"access_denied"}, "error_description": {"line\nbreak"}, "error_hint": {"a hint"}}, 0, "", []string{"access_denied", "linebreak", "a hint"}},
		{"ShouldDescribeATokenError", nil, http.StatusBadRequest, `{"error":"invalid_grant","error_description":"line\nbreak","error_hint":"a hint"}`, []string{"400", "invalid_grant", "linebreak", "a hint"}},
		{"ShouldDescribeATokenErrorWithASuccessfulStatus", nil, http.StatusOK, `{"error":"bad_verification_code"}`, []string{"bad_verification_code"}},
		{"ShouldNotIncludeAnotherBody", nil, http.StatusForbidden, `<html>firewall</html>`, []string{"403"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var requests int

			server := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				requests++

				rw.Header().Set(headerContentType, mimeApplicationJSON)
				rw.WriteHeader(tc.status)

				_, _ = rw.Write([]byte(tc.body))
			}))

			defer server.Close()

			rp, err := newOAuth2RelyingParty("github", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{ClientID: "abc"}, githubIssuer, githubAuthorizationEndpoint, server.URL, providerOptions{caCertPool: newTestCertPool(server)})
			require.NoError(t, err)

			request := newTestCompletionRequest(t, githubIssuer, "abc")

			maps.Copy(request.Parameters, tc.parameters)

			_, _, err = rp.complete(t.Context(), request)
			require.Error(t, err)

			for _, expected := range tc.expected {
				assert.ErrorContains(t, err, expected)
			}

			assert.NotContains(t, err.Error(), "firewall")
			assert.False(t, strings.ContainsAny(err.Error(), "\r\n"))
			assert.LessOrEqual(t, requests, 1, "the authorization code must only be sent once")
		})
	}
}

func TestRelyingPartyShouldNotRetryTheAuthorizationCode(t *testing.T) {
	var requests int

	server := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests++

		rw.WriteHeader(http.StatusServiceUnavailable)
	}))

	defer server.Close()

	rp, err := newOAuth2RelyingParty("github", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{ClientID: "abc"}, githubIssuer, githubAuthorizationEndpoint, server.URL, providerOptions{caCertPool: newTestCertPool(server)})
	require.NoError(t, err)

	_, _, err = rp.complete(t.Context(), newTestCompletionRequest(t, githubIssuer, "abc"))

	require.Error(t, err)
	assert.Equal(t, 1, requests)
}

func TestOAuth2RelyingPartyShouldNotRequestTheOpenIDScope(t *testing.T) {
	rp, err := newOAuth2RelyingParty("discord", &schema.AuthenticationBackendIdentityProvidersClientOAuth2{ClientID: "abc", Scopes: []string{"identify", "openid", "email"}}, discordIssuer, discordAuthorizationEndpoint, discordTokenEndpoint, providerOptions{})
	require.NoError(t, err)

	request, err := rp.authorize(t.Context(), testRedirectURI)
	require.NoError(t, err)

	uri, err := url.Parse(request.URL)
	require.NoError(t, err)

	assert.Equal(t, "identify email", uri.Query().Get("scope"))
	assert.Empty(t, testRequestState(t, request).Nonce)
}

func TestProviderIsResponseTo(t *testing.T) {
	handle, empty := newTestStateHandle(oauth2.State{State: "the-state"}), newTestStateHandle(oauth2.State{})

	providers := map[string]struct {
		provider Provider
		handle   []byte
		empty    []byte
	}{
		"OpenIDConnect": {&OpenIDConnectProvider{rp: &relyingParty{}}, handle, empty},
		"Discord":       {&DiscordProvider{rp: &relyingParty{}}, handle, empty},
		"GitHub":        {&GitHubProvider{rp: &relyingParty{}}, handle, empty},
		"Plex":          {&PlexProvider{}, []byte("the-state:1234:the-pin"), []byte(":1234:the-pin")},
		"ClaimsMapping": {&claimsMappedProvider{Provider: &PlexProvider{}}, []byte("the-state:1234:the-pin"), []byte(":1234:the-pin")},
	}

	testCases := []struct {
		name     string
		have     url.Values
		expected bool
	}{
		{"ShouldMatchTheState", url.Values{"state": {"the-state"}}, true},
		{"ShouldMatchTheStateOfAnError", url.Values{"state": {"the-state"}, "error": {"access_denied"}}, true},
		{"ShouldNotMatchAnotherState", url.Values{"state": {"another-state"}}, false},
		{"ShouldNotMatchAnEmptyState", url.Values{"state": {""}}, false},
		{"ShouldNotMatchWithoutAState", url.Values{"code": {"the-code"}}, false},
	}

	for name, have := range providers {
		for _, tc := range testCases {
			t.Run(name+tc.name, func(t *testing.T) {
				assert.Equal(t, tc.expected, have.provider.IsResponseTo(have.handle, tc.have))
				assert.False(t, have.provider.IsResponseTo(have.empty, tc.have))
				assert.False(t, have.provider.IsResponseTo(nil, tc.have))
			})
		}
	}
}

func TestProviderContextShouldOnlyHideValues(t *testing.T) {
	type key struct{}

	parent, cancel := context.WithCancel(context.WithValue(t.Context(), key{}, "value"))

	ctx := providerContext{parent}

	assert.Nil(t, ctx.Value(key{}))
	assert.NoError(t, ctx.Err())

	cancel()

	assert.ErrorIs(t, ctx.Err(), context.Canceled)
}

type testOpenIDConnectServer struct {
	*httptest.Server

	key *rsa.PrivateKey
	jwk jose.JSONWebKey

	metadata map[string]any

	claims map[string]any

	sign func(claims jwt.MapClaims) string

	token, par, userinfo http.HandlerFunc

	mu       sync.Mutex
	nonce    string
	requests map[string]int
	forms    map[string]url.Values
	headers  map[string]http.Header
	peers    map[string][]*x509.Certificate

	tokenType string
}

func newTestOpenIDConnectServer(t *testing.T) (server *testOpenIDConnectServer) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	server = &testOpenIDConnectServer{
		key:      key,
		jwk:      jose.JSONWebKey{KeyID: "kid1", Key: key.Public(), Algorithm: "RS256", Use: "sig"},
		requests: map[string]int{},
		forms:    map[string]url.Values{},
		headers:  map[string]http.Header{},
		peers:    map[string][]*x509.Certificate{},
	}

	server.sign = func(claims jwt.MapClaims) string {
		return signTestToken(t, jwt.SigningMethodRS256, key, "kid1", claims)
	}

	server.Server = httptest.NewUnstartedServer(http.HandlerFunc(server.handle))
	server.TLS = &tls.Config{ClientAuth: tls.RequestClientCert}
	server.StartTLS()

	t.Cleanup(server.Close)

	return server
}

func (s *testOpenIDConnectServer) handle(rw http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()

	s.mu.Lock()
	s.requests[r.URL.Path]++
	s.forms[r.URL.Path] = r.PostForm
	s.headers[r.URL.Path] = r.Header
	s.peers[r.URL.Path] = r.TLS.PeerCertificates
	nonce := s.nonce
	s.mu.Unlock()

	replacements := map[string]http.HandlerFunc{"/token": s.token, "/par": s.par, "/userinfo": s.userinfo}

	if replacement := replacements[r.URL.Path]; replacement != nil {
		replacement(rw, r)

		return
	}

	var body map[string]any

	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		body = merge(map[string]any{
			"issuer":                 s.URL,
			"authorization_endpoint": s.URL + "/authorize",
			"token_endpoint":         s.URL + "/token",
			"jwks_uri":               s.URL + "/jwks.json",

			"code_challenge_methods_supported": []string{"S256"},
		}, s.metadata)
	case "/jwks.json":
		body = map[string]any{"keys": []jose.JSONWebKey{s.jwk}}
	case "/token":
		now := time.Now()

		claims := merge(map[string]any{
			"iss": s.URL, "sub": "abc123", "aud": "client", "nonce": nonce,
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		}, s.claims)

		body = map[string]any{"access_token": "at", "token_type": cmp.Or(s.tokenType, "Bearer"), "id_token": s.sign(claims)}
	case "/par":
		rw.Header().Set(headerContentType, mimeApplicationJSON)
		rw.WriteHeader(http.StatusCreated)

		_, _ = rw.Write([]byte(`{"request_uri":"urn:ietf:params:oauth:request_uri:abc","expires_in":60}`))

		return
	default:
		rw.WriteHeader(http.StatusNotFound)

		return
	}

	rw.Header().Set(headerContentType, mimeApplicationJSON)

	_ = json.NewEncoder(rw).Encode(body)
}

func (s *testOpenIDConnectServer) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.requests[path]
}

func (s *testOpenIDConnectServer) form(path string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.forms[path]
}

func (s *testOpenIDConnectServer) header(path string) http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.headers[path]
}

func (s *testOpenIDConnectServer) peer(path string) []*x509.Certificate {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.peers[path]
}

func (s *testOpenIDConnectServer) config() schema.AuthenticationBackendIdentityProvidersClientOAuth2 {
	return schema.AuthenticationBackendIdentityProvidersClientOAuth2{
		Name: "Example", Issuer: s.URL,
		ClientID: "client", ClientSecret: "secret",
		Scopes:                  []string{"openid", "email"},
		TokenEndpointAuthMethod: "client_secret_basic",
	}
}

func (s *testOpenIDConnectServer) authorize(t *testing.T, provider Provider, changes ...func(options *AuthorizationRequestOptions)) (request *AuthorizationRequest, completion CompletionRequest) {
	t.Helper()

	options := AuthorizationRequestOptions{RedirectURI: testRedirectURI}

	for _, change := range changes {
		change(&options)
	}

	request, err := provider.AuthorizationRequest(t.Context(), options)
	require.NoError(t, err)

	state := testRequestState(t, request)

	s.mu.Lock()
	s.nonce = state.Nonce
	s.mu.Unlock()

	return request, CompletionRequest{
		Parameters:   url.Values{"code": {"the-code"}, "state": {state.State}, "iss": {s.URL}},
		ResponseMode: provider.ResponseMode(),
		Handle:       request.Handle,
		RedirectURI:  testRedirectURI,
	}
}

func merge(base, changes map[string]any) map[string]any {
	maps.Copy(base, changes)
	maps.DeleteFunc(base, func(_ string, value any) bool { return value == nil })

	return base
}

func signTestToken(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()

	token := jwt.NewWithClaims(method, claims)

	if kid != "" {
		token.Header["kid"] = kid
	}

	raw, err := token.SignedString(key)

	assert.NoError(t, err)

	return raw
}

func newTestOpenIDConnectProvider(t *testing.T, server *httptest.Server, config schema.AuthenticationBackendIdentityProvidersClientOAuth2) *OpenIDConnectProvider {
	t.Helper()

	provider, err := newOpenIDConnectProvider("example", &config, providerOptions{caCertPool: newTestCertPool(server)})
	require.NoError(t, err)

	return provider
}

func newTestCertPool(server *httptest.Server) *x509.CertPool {
	pool := x509.NewCertPool()

	pool.AddCert(server.Certificate())

	return pool
}

func testRequestState(t *testing.T, request *AuthorizationRequest) (state oauth2.State) {
	t.Helper()

	remaining, err := state.UnmarshalMsg(request.Handle)
	require.NoError(t, err)
	require.Empty(t, remaining)

	return state
}

func newTestStateHandle(state oauth2.State) (handle []byte) {
	handle, err := state.MarshalMsg(nil)
	if err != nil {
		panic(err)
	}

	return handle
}

func newTestCompletionRequest(t *testing.T, issuer, clientID string) CompletionRequest {
	t.Helper()

	handle := newTestStateHandle(oauth2.State{
		Version: 1, Issuer: issuer, ClientID: clientID, RedirectURI: testRedirectURI,
		State: "the-state", CodeVerifier: "the-verifier", ResponseMode: oauth2.ResponseModeQuery,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute),
	})

	return CompletionRequest{
		Parameters:   url.Values{"code": {"the-code"}, "state": {"the-state"}, "iss": {issuer}},
		ResponseMode: ResponseModeQuery,
		Handle:       handle,
		RedirectURI:  testRedirectURI,
	}
}
