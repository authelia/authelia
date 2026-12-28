// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/valyala/fasthttp"
	"golang.org/x/net/idna"
	"golang.org/x/text/language"

	"authelia.com/provider/jose"
	oauthelia2 "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/handler/openid"
	fjwt "authelia.com/provider/oauth2/token/jwt"

	"github.com/authelia/authelia/v4/internal/utils"
)

// IsPushedAuthorizedRequest returns true if the requester has a PushedAuthorizationRequest redirect_uri value.
func IsPushedAuthorizedRequest(r oauthelia2.Requester, prefix string) (is bool) {
	if r == nil {
		return false
	}

	return IsPushedAuthorizedRequestForm(r.GetRequestForm(), prefix)
}

// IsPushedAuthorizedRequestForm returns true if the provided form is a Pushed Authorization Request Form.
func IsPushedAuthorizedRequestForm(form url.Values, prefix string) (is bool) {
	return strings.HasPrefix(form.Get(FormParameterRequestURI), prefix)
}

// SigningAlgEdwardsPair returns the paired Edwards-curve JWS algorithm identifier for the given algorithm and true
// when one exists. RFC 8037 Section 3.1 registers the polymorphic SigningAlgEdDSA and RFC 9864 Section 2.2 registers
// the fully-specified SigningAlgEd25519 for the same parameter set, so a key configured with either identifier is
// able to satisfy a request for the other.
func SigningAlgEdwardsPair(alg string) (paired string, ok bool) {
	switch alg {
	case SigningAlgEd25519:
		return SigningAlgEdDSA, true
	case SigningAlgEdDSA:
		return SigningAlgEd25519, true
	default:
		return "", false
	}
}

// SortedSigningAlgs is a sorting type which allows the use of [sort.Sort] to order a list of OAuth 2.0 Signing Algs.
// Algorithms are ordered by family with HMAC first, then RSA, ECDSA, Edwards-curve, ML-DSA, and RSA-PSS, with the
// none algorithm last and algorithms within a family ordered lexically.
type SortedSigningAlgs []string

// Len implements the [sort.Interface].
func (s SortedSigningAlgs) Len() int {
	return len(s)
}

// Less implements the [sort.Interface].
func (s SortedSigningAlgs) Less(i, j int) bool {
	return isSigningAlgLess(s[i], s[j])
}

// Swap implements the [sort.Interface].
func (s SortedSigningAlgs) Swap(i, j int) {
	s[i], s[j] = s[j], s[i]
}

// SortedJSONWebKey is a sortable group of jose.JSONWebKey.
type SortedJSONWebKey []jose.JSONWebKey

// Len implements the [sort.Interface].
func (s SortedJSONWebKey) Len() int {
	return len(s)
}

// Less implements the [sort.Interface].
func (s SortedJSONWebKey) Less(i, j int) bool {
	if s[i].Algorithm == s[j].Algorithm {
		return s[i].KeyID < s[j].KeyID
	}

	return isSigningAlgLess(s[i].Algorithm, s[j].Algorithm)
}

// Swap implements the [sort.Interface].
func (s SortedJSONWebKey) Swap(i, j int) {
	s[i], s[j] = s[j], s[i]
}

//nolint:gocyclo // Low importance func.
func isSigningAlgLess(i, j string) bool {
	switch {
	case i == j:
		return false
	case i == SigningAlgNone:
		return false
	case j == SigningAlgNone:
		return true
	default:
		var (
			ip, jp string
			it, jt bool
		)

		if len(i) > 2 {
			it = true
			ip = i[:2]
		}

		if len(j) > 2 {
			jt = true
			jp = j[:2]
		}

		switch {
		case it && jt && ip == jp:
			return i < j
		case ip == SigningAlgPrefixHMAC:
			return true
		case jp == SigningAlgPrefixHMAC:
			return false
		case ip == SigningAlgPrefixRSAPSS:
			return false
		case jp == SigningAlgPrefixRSAPSS:
			return true
		case ip == SigningAlgPrefixRSA:
			return true
		case jp == SigningAlgPrefixRSA:
			return false
		case ip == SigningAlgPrefixECDSA:
			return true
		case jp == SigningAlgPrefixECDSA:
			return false
		case ip == SigningAlgPrefixEdDSA:
			return true
		case jp == SigningAlgPrefixEdDSA:
			return false
		case ip == SigningAlgPrefixMLDSA:
			return true
		case jp == SigningAlgPrefixMLDSA:
			return false
		default:
			return false
		}
	}
}

// GetLangFromRequester gets the expected language for a requester.
func GetLangFromRequester(requester oauthelia2.Requester) language.Tag {
	var (
		ctx oauthelia2.G11NContext
		ok  bool
	)

	if ctx, ok = requester.(oauthelia2.G11NContext); ok {
		return ctx.GetLang()
	}

	return language.English
}

func toStringSlice(v any) (result []string) {
	switch s := v.(type) {
	case string:
		return []string{s}
	case []string:
		return s
	case []any:
		for _, sv := range s {
			if ss, ok := sv.(string); ok {
				result = append(result, ss)
			}
		}

		return result
	default:
		return nil
	}
}

func toTime(v any, def time.Time) (t time.Time) {
	switch a := v.(type) {
	case time.Time:
		return a
	case float64:
		return time.Unix(int64(a), 0).UTC()
	case int:
		return time.Unix(int64(a), 0).UTC()
	case int64:
		return time.Unix(a, 0).UTC()

	default:
		return def
	}
}

// IsJWTProfileAccessToken validates a *jwt.Token is actually a RFC9068 JWT Profile Access Token by checking the
// relevant header as per https://datatracker.ietf.org/doc/html/rfc9068#section-2.1 which explicitly states that
// the header MUST include a typ of 'at+jwt' or 'application/at+jwt' with a preference of 'at+jwt'.
func IsJWTProfileAccessToken(header map[string]any) bool {
	if header == nil {
		return false
	}

	var (
		raw any
		typ string
		ok  bool
	)

	if raw, ok = header[JWTHeaderKeyType]; !ok {
		return false
	}

	typ, ok = raw.(string)

	return ok && (typ == JWTHeaderTypeValueAccessTokenJWT)
}

// RFC6750Header turns a *oauthelia2.RFC6749Error into the values for a RFC6750 format WWW-Authenticate Bearer response
// header, excluding the Bearer prefix.
func RFC6750Header(realm, scope string, err *oauthelia2.RFC6749Error) string {
	values := err.ToValues()

	if realm != "" {
		values.Set("realm", realm)
	}

	if scope != "" {
		values.Set("scope", scope)
	}

	//nolint:prealloc
	var (
		keys []string
		key  string
	)

	for key = range values {
		keys = append(keys, key)
	}

	sort.Slice(keys, func(i, j int) bool {
		switch keys[i] {
		case fieldRFC6750Realm:
			return true
		case fieldRFC6750Error:
			switch keys[j] {
			case fieldRFC6750ErrorDescription, fieldRFC6750Scope:
				return true
			default:
				return false
			}
		case fieldRFC6750ErrorDescription:
			switch keys[j] {
			case fieldRFC6750Scope:
				return true
			default:
				return false
			}
		case fieldRFC6750Scope:
			switch keys[j] {
			case fieldRFC6750Realm, fieldRFC6750Error, fieldRFC6750ErrorDescription:
				return false
			default:
				return keys[i] < keys[j]
			}
		default:
			return keys[i] < keys[j]
		}
	})

	parts := make([]string, len(keys))

	var i int

	for i, key = range keys {
		parts[i] = fmt.Sprintf(`%s="%s"`, key, values.Get(key))
	}

	return strings.Join(parts, ",")
}

// AccessResponderToClearMap returns a clear friendly map copy of the responder map values.
func AccessResponderToClearMap(r oauthelia2.AccessResponder) map[string]any {
	if r == nil {
		return nil
	}

	m := r.ToMap()

	data := make(map[string]any, len(m))

	for key, value := range r.ToMap() {
		switch key {
		case "access_token":
			data[key] = "authelia_at_**************"
		case "refresh_token":
			data[key] = "authelia_rt_**************"
		case "id_token":
			data[key] = "*********.***********.*************"
		default:
			data[key] = value
		}
	}

	return data
}

// HydrateClientCredentialsFlowSessionWithAccessRequest is used to configure a session when performing a client credentials grant.
func HydrateClientCredentialsFlowSessionWithAccessRequest(ctx Context, client oauthelia2.Client, session *Session) (err error) {
	var (
		issuer *url.URL
	)

	if issuer, err = ctx.IssuerURL(); err != nil {
		return oauthelia2.ErrServerError.WithWrap(err).WithDebugf("Failed to determine the issuer with error: %s.", err.Error())
	}

	if client == nil {
		return oauthelia2.ErrServerError.WithDebug("Failed to get the client for the request.")
	}

	InitializeSessionDefaults(session)

	session.Subject = ""
	session.ClientID = client.GetID()
	session.Claims.Subject = client.GetID()
	session.Claims.Issuer = issuer.String()
	session.Claims.IssuedAt = fjwt.NewNumericDate(ctx.GetClock().Now().UTC())
	session.SetRequestedAt(ctx.GetClock().Now().UTC())
	session.ClientCredentials = true

	return nil
}

// InitializeSessionDefaults ensures a *Session has safe initialized defaults for most purposes.
func InitializeSessionDefaults(session *Session) {
	if session == nil {
		return
	}

	switch {
	case session.DefaultSession == nil:
		session.DefaultSession = &openid.DefaultSession{
			Headers: &fjwt.Headers{
				Extra: make(map[string]any),
			},
			Claims: &fjwt.IDTokenClaims{
				Extra: make(map[string]any),
			},
		}
	case session.Claims == nil:
		session.Claims = &fjwt.IDTokenClaims{
			Extra: make(map[string]any),
		}
	case session.Claims.Extra == nil:
		session.Claims.Extra = make(map[string]any)
	}

	if session.Headers == nil {
		session.Headers = &fjwt.Headers{
			Extra: make(map[string]any),
		}
	} else if session.Headers.Extra == nil {
		session.Headers.Extra = make(map[string]any)
	}
}

// PopulateClientCredentialsFlowRequester is used to grant the authorized scopes and audiences when performing a client
// credentials grant.
func PopulateClientCredentialsFlowRequester(ctx Context, config oauthelia2.Configurator, client oauthelia2.Client, requester oauthelia2.Requester) (err error) {
	if client == nil || config == nil || requester == nil {
		return oauthelia2.ErrServerError.WithDebug("Failed to get the client, configuration, or requester for the request.")
	}

	scopes := requester.GetRequestedScopes()

	var authz, nauthz bool

	for _, scope := range scopes {
		switch scope {
		case ScopeOffline, ScopeOfflineAccess:
			break
		case ScopeAutheliaBearerAuthz:
			authz = true
		default:
			nauthz = true
		}
	}

	if authz && nauthz {
		return oauthelia2.ErrInvalidScope.WithDebugf("The scope '%s' must only be requested by itself or with the '%s' scope, no other scopes are permitted.", ScopeAutheliaBearerAuthz, ScopeOfflineAccess)
	}

	return nil
}

// IsAccessToken returns true if the provided token is possibly an Authelia OAuth 2.0 Access Token.
func IsAccessToken(ctx Context, value string) (is bool, err error) {
	if ctx == nil {
		return false, fmt.Errorf("error occurred getting configuration: context wasn't provided")
	}

	config := ctx.GetConfiguration()

	if config.IdentityProviders.OIDC == nil || !config.IdentityProviders.OIDC.Discovery.BearerAuthorization {
		return false, nil
	}

	// Opaque Authelia Access Tokens have the 'authelia_at_' prefix and contain a HMAC signature.
	if strings.HasPrefix(value, fmt.Sprintf(fmtAutheliaOpaqueOAuth2Token, fmtValueOAuth2AccessToken)) && strings.Count(value, ".") == 1 {
		return true, nil
	}

	if !IsMaybeSignedJWT(value) {
		return false, nil
	}

	var (
		issuer *url.URL
		token  *jwt.Token
	)

	if issuer, err = ctx.IssuerURL(); err != nil {
		return false, fmt.Errorf("error occurred determining the issuer: %w", err)
	}

	if token, _, err = jwt.NewParser(jwt.WithoutClaimsValidation()).ParseUnverified(value, &jwt.RegisteredClaims{}); err != nil {
		return false, fmt.Errorf("error occurred parsing bearer token: %w", err)
	}

	if !IsJWTProfileAccessToken(token.Header) {
		return false, fmt.Errorf("error occurred checking the token: the token is not a JWT profile access token")
	}

	var iss string

	if iss, err = token.Claims.GetIssuer(); err != nil {
		return false, fmt.Errorf("error occurred checking the token: error getting the token issuer claim: %w", err)
	}

	if strings.EqualFold(iss, issuer.String()) {
		return true, nil
	}

	return false, fmt.Errorf("error occurred checking the token: the token issuer '%s' does not match the expected '%s'", iss, issuer)
}

// IsMaybeSignedJWT returns true if the provided string has the necessary characteristics to be a Compact Signed JWT.
func IsMaybeSignedJWT(value string) (is bool) {
	return strings.Count(value, ".") == 2
}

// RequesterRequiresLogin returns true if the oauthelia2.Requester requires the user to authenticate again. See
// RequestFormRequiresLogin for the meaning of the times.
func RequesterRequiresLogin(requester oauthelia2.Requester, requested, authenticated, now time.Time) (required bool) {
	if requester == nil {
		return false
	}

	return RequestFormRequiresLogin(requester.GetRequestForm(), requested, authenticated, now)
}

// RequestFormRequiresLogin returns true if the form requires the user to authenticate again. That's when
// RequestFormRequiresRecentLogin does, or when the time the user authenticated is unknown and the form requests the
// 'auth_time' claim of the ID Token as an Essential Claim. See RequestFormRequiresRecentLogin for the meaning of the times.
//
// OpenID Connect Core 1.0 Section 2: the 'auth_time' claim is REQUIRED when it's requested as an Essential Claim.
func RequestFormRequiresLogin(form url.Values, requested, authenticated, now time.Time) (required bool) {
	if authenticated.IsZero() && isAuthTimeEssential(form) {
		return true
	}

	return RequestFormRequiresRecentLogin(form, requested, authenticated, now)
}

func isAuthTimeEssential(form url.Values) (essential bool) {
	requests, err := NewClaimRequests(form)
	if err != nil {
		return true
	}

	request := requests.GetIDTokenRequests()[ClaimAuthenticationTime]

	return request != nil && request.Essential
}

// RequestFormRequiresRecentLogin returns true if the 'prompt' or 'max_age' of the form requires the user to authenticate
// again, where requested is when the authorization request was made, authenticated is when the user last authenticated, and now is the current time.
// All times are compared with a precision of one second.
//
// A 'prompt' of 'login' requires the user authenticated at or after requested.
//
// A 'max_age' is always satisfied by the user authenticating at or after requested, as the user was actively
// authenticated for this authorization request, regardless of how much time has elapsed since. Otherwise it requires no
// more than that many seconds have elapsed between authenticated and the later of now and requested, so an
// authentication that preceded the authorization request can't outlive the 'max_age' while the request is pending. This
// is never more permissive than the same check measured at requested. A 'max_age' also requires none of the times are
// the zero time.
func RequestFormRequiresRecentLogin(form url.Values, requested, authenticated, now time.Time) (required bool) {
	requested, authenticated, now = requested.Truncate(time.Second), authenticated.Truncate(time.Second), now.Truncate(time.Second)

	if form.Has(FormParameterPrompt) {
		if oauthelia2.Arguments(oauthelia2.RemoveEmpty(strings.Split(form.Get(FormParameterPrompt), " "))).Has(PromptLogin) && authenticated.Before(requested) {
			return true
		}
	}

	if form.Has(FormParameterMaximumAge) {
		value := form.Get(FormParameterMaximumAge)

		var (
			age int64
			err error
		)
		if age, err = strconv.ParseInt(value, 10, 64); err != nil {
			age = 0
		}

		if authenticated.IsZero() || requested.IsZero() || now.IsZero() {
			return true
		}

		if !authenticated.Before(requested) {
			return false
		}

		if now.Before(requested) {
			now = requested
		}

		return authenticated.Add(time.Duration(age) * time.Second).Before(now)
	}

	return false
}

// ValidateSectorIdentifierURI validates that every redirect URI of a client is included in the document at the sector identifier URI.
func ValidateSectorIdentifierURI(ctx ClientContext, cache map[string][]string, sectorURI *url.URL, redirectURIs []string) (err error) {
	var (
		sectorRedirectURIs []string
	)

	if sectorRedirectURIs, err = getSectorIdentifierURICache(ctx, cache, sectorURI); err != nil {
		return err
	}

	var invalidRedirectURIs []string

	for _, rawRedirectURI := range redirectURIs {
		if _, match := oauthelia2.IsMatchingRedirectURI(rawRedirectURI, sectorRedirectURIs, &oauthelia2.BestPracticeURIComparisonStrategy{}); match {
			continue
		}

		invalidRedirectURIs = append(invalidRedirectURIs, rawRedirectURI)
	}

	switch len(invalidRedirectURIs) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("error checking redirect_uri '%s' against '%s'", invalidRedirectURIs[0], utils.StringJoinAnd(sectorRedirectURIs))
	default:
		return fmt.Errorf("error checking redirect_uris '%s' against '%s'", utils.StringJoinAnd(invalidRedirectURIs), utils.StringJoinAnd(sectorRedirectURIs))
	}
}

const probeLogoURIRequestTimeout = 10 * time.Second

// ValidateLogoURIIsImage probes the configured logo_uri value to verify it points at an image resource as required by
// OpenID Connect Dynamic Client Registration 1.0 section 2. The cache, when supplied, is keyed on the URL string and
// stores the probe verdict for re-use across multiple clients sharing the same URL.
func ValidateLogoURIIsImage(ctx ClientContext, cache map[string]error, logoURI *url.URL) (err error) {
	key := logoURI.String()

	if cache != nil {
		if cached, ok := cache[key]; ok {
			return cached
		}
	}

	err = probeLogoURIIsImage(ctx, key)

	if cache != nil {
		cache[key] = err
	}

	return err
}

func probeLogoURIIsImage(ctx ClientContext, key string) error {
	probeCtx, cancel := context.WithTimeout(ctx, probeLogoURIRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, key, nil)
	if err != nil {
		return fmt.Errorf("error occurred building request to '%s': %w", key, err)
	}

	resp, err := ctx.GetHTTPClient().Do(req)
	if err != nil {
		return fmt.Errorf("error occurred making request to '%s': %w", key, err)
	}

	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("response status code was '%d'", resp.StatusCode)
	}

	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get(fasthttp.HeaderContentType))
	if strings.HasPrefix(mediaType, "image/") {
		return nil
	}

	head, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if strings.HasPrefix(http.DetectContentType(head), "image/") {
		return nil
	}

	if mediaType == "" {
		return fmt.Errorf("response did not include a Content-Type header and the response body was not recognized as an image")
	}

	return fmt.Errorf("response Content-Type was '%s' which is not an image", mediaType)
}

func getSectorIdentifierURICache(ctx ClientContext, cache map[string][]string, sectorURI *url.URL) (redirectURIs []string, err error) {
	if cache != nil {
		var ok bool

		if redirectURIs, ok = cache[sectorURI.String()]; ok {
			return redirectURIs, nil
		}
	}

	redirectURIs = make([]string, 0)

	client := ctx.GetHTTPClient()

	var resp *http.Response

	if resp, err = client.Get(sectorURI.String()); err != nil {
		return nil, fmt.Errorf("error occurred making request to '%s' for the sector identifier document: %w", sectorURI, err)
	}

	defer resp.Body.Close()

	if err = json.UnmarshalRead(resp.Body, &redirectURIs); err != nil {
		return nil, fmt.Errorf("error occurred decoding request from '%s' with the sector identifier document: %w", sectorURI, err)
	}

	if cache != nil {
		cache[sectorURI.String()] = redirectURIs
	}

	return redirectURIs, nil
}

func float64Match(expected float64, value any, values []any) (ok bool) {
	var f float64

	if value != nil {
		if f, ok = float64As(value); ok {
			return expected == f
		}
	}

	for _, v := range values {
		if f, ok = float64As(v); ok && expected == f {
			return true
		}
	}

	return false
}

func float64As(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case int16:
		return float64(v), true
	case int8:
		return float64(v), true
	case int:
		return float64(v), true
	case uint64:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint:
		return float64(v), true
	default:
		return 0, false
	}
}

// ParseSpaceDelimitedFromParameter obtains the value of a specific key in a [url.Values] form returning it as an
// oauth2.Arguments slice using spaces as a delimiter (without empty values).
func ParseSpaceDelimitedFromParameter(form url.Values, key string) oauthelia2.Arguments {
	var value string

	if form.Has(key) {
		value = strings.Join(form[key], " ")
	} else {
		return oauthelia2.Arguments{}
	}

	return oauthelia2.RemoveEmpty(strings.Split(value, " "))
}

// FormRequiresExplicitConsent evaluates form values in the [url.Values] format for evidence that the form requires
// explicit consent, for example if the client requested explicit consent, or the flow would result in a Refresh Token.
func FormRequiresExplicitConsent(form url.Values) (required bool) {
	prompt := ParseSpaceDelimitedFromParameter(form, FormParameterPrompt)

	if prompt.Has(PromptConsent) {
		return true
	}

	// This is required currently as the user will be presented the consent prompt to enter their password.
	if prompt.Has(PromptLogin) {
		return true
	}

	if FormIsAuthorizeCodeFlow(form) {
		if ParseSpaceDelimitedFromParameter(form, FormParameterScope).HasOneOf(ScopeOffline, ScopeOfflineAccess, ScopeAutheliaBearerAuthz) {
			return true
		}
	}

	return false
}

// RequesterIsClientIdentityAssured returns true if the client is not a public client or if the redirect URI of the
// authorization request assures the identity of the public client as described by RFC 8252 Section 8.6 and RFC 10017
// Section 6.3.3.2. Any requester which is not an authorization request such as a device authorization request is
// never considered to assure the identity of a public client.
func RequesterIsClientIdentityAssured(ctx context.Context, client oauthelia2.Client, requester oauthelia2.Requester) (assured bool) {
	if client == nil || !client.IsPublic() {
		return true
	}

	r, ok := requester.(oauthelia2.AuthorizeRequester)
	if !ok {
		return false
	}

	return oauthelia2.IsPublicClientIdentityAssured(ctx, r)
}

// FormIsClientIdentityAssured is the [url.Values] form equivalent of RequesterIsClientIdentityAssured. When the form
// omits the redirect_uri parameter the only registered redirect URI of the client is used.
func FormIsClientIdentityAssured(client oauthelia2.Client, form url.Values) (assured bool) {
	if client == nil || !client.IsPublic() {
		return true
	}

	raw := form.Get(FormParameterRedirectURI)

	if raw == "" {
		if uris := client.GetRedirectURIs(); len(uris) == 1 {
			raw = uris[0]
		}
	}

	if raw == "" {
		return false
	}

	uri, err := url.Parse(raw)
	if err != nil {
		return false
	}

	return uri.Scheme == schemeHTTPS && !oauthelia2.IsLocalhost(uri)
}

// RequesterRequiresExplicitConsent evaluates a oauth2.Requester for evidence that the request requires explicit
// consent, for example if the client requested explicit consent, or the flow would result in a Refresh Token.
func RequesterRequiresExplicitConsent(requester oauthelia2.Requester) (required bool) {
	if requester == nil {
		return false
	}

	prompt := ParseSpaceDelimitedFromParameter(requester.GetRequestForm(), FormParameterPrompt)

	if prompt.Has(PromptConsent) {
		return true
	}

	// This is required currently as the user will be presented the consent prompt to enter their password.
	if prompt.Has(PromptLogin) {
		return true
	}

	if RequesterIsAuthorizeCodeFlow(requester) {
		if requester.GetRequestedScopes().HasOneOf(ScopeOffline, ScopeOfflineAccess, ScopeAutheliaBearerAuthz) {
			return true
		}

		if requester.GetGrantedScopes().HasOneOf(ScopeOffline, ScopeOfflineAccess, ScopeAutheliaBearerAuthz) {
			return true
		}
	}

	return false
}

// FormIsAuthorizeCodeFlow evaluates form values in the [url.Values] format to see if the flow would result in an
// Authorization Code.
func FormIsAuthorizeCodeFlow(form url.Values) (is bool) {
	return ParseSpaceDelimitedFromParameter(form, FormParameterResponseType).Has(ResponseTypeAuthorizationCodeFlow)
}

// RequesterIsAuthorizeCodeFlow evaluates an oauth2.Requester to see if the flow would result in an Authorization Code.
func RequesterIsAuthorizeCodeFlow(requester oauthelia2.Requester) (is bool) {
	if ar, ok := requester.(oauthelia2.AuthorizeRequester); ok && ar.GetResponseTypes().Has(ResponseTypeAuthorizationCodeFlow) {
		return true
	}

	return false
}

// RequesterMitigatesCodeInjection returns true if the client is able to detect that the Authorization Code which would be
// issued for the requester was injected, either with PKCE or by validating the 'nonce' value of the ID Token. This is also
// true if the requester would not result in an Authorization Code.
//
// See: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1-18#section-7.5.1.1
func RequesterMitigatesCodeInjection(requester oauthelia2.Requester) (mitigates bool) {
	if !RequesterIsAuthorizeCodeFlow(requester) {
		return true
	}

	form := requester.GetRequestForm()

	return form.Get(FormParameterCodeChallenge) != "" || (form.Get(FormParameterNonce) != "" && requester.GetRequestedScopes().Has(ScopeOpenID))
}

// AudienceMatchesRequester is used to dynamically match a requested resource to a access requester.
func AudienceMatchesRequester(strategyAudience oauthelia2.AudienceStrategy, strategyResource oauthelia2.ResourceStrategy, requester oauthelia2.AccessRequester, audience []string) bool {
	return AudienceMatchesGrantedAudienceOrResource(strategyAudience, requester.GetGrantedAudience(), strategyResource, requester.GetGrantedResource(), audience)
}

// AudienceMatchesGrantedAudienceOrResource is used to dynamically match a requested resource to raw grants.
func AudienceMatchesGrantedAudienceOrResource(strategyAudience oauthelia2.AudienceStrategy, grantedAudience oauthelia2.Arguments, strategyResource oauthelia2.ResourceStrategy, grantedResource oauthelia2.Arguments, audience []string) bool {
	var err error

	if err = strategyAudience(grantedAudience, audience); err == nil {
		return true
	}

	if err = strategyResource(grantedResource, audience); err == nil {
		return true
	}

	return false
}

// CSPHostSource returns the Content-Security-Policy host-source which matches the origin of the URI, along with true,
// or false when the host of the URI can't be expressed as a host-source. The host must be a domain name which is valid
// for a lookup and is converted to its Punycode form, as CSP3 host-sources don't match IP addresses, including those
// in the shorthand IPv4 forms browsers accept which HostEndsInNumber identifies. The port is
// omitted when it's the default port of the 'https' scheme.
func CSPHostSource(uri *url.URL) (source string, ok bool) {
	host, err := idna.Lookup.ToASCII(uri.Hostname())
	if err != nil || host == "" || net.ParseIP(host) != nil || HostEndsInNumber(host) {
		return "", false
	}

	source = strings.ToLower(uri.Scheme) + "://" + strings.ToLower(host)

	if port := uri.Port(); port != "" && port != "443" {
		source += ":" + port
	}

	return source, true
}

// HostEndsInNumber returns true when the last label of the host is a number as per the WHATWG URL Standard 'ends in a
// number' checker, i.e. it's entirely decimal digits or it's a '0x' or '0X' prefixed hexadecimal number. Browsers parse
// such a host as an IPv4 address, so for example '127.1', '2130706433', and '0x7f.1' are all the address '127.0.0.1'.
func HostEndsInNumber(host string) bool {
	labels := strings.Split(host, ".")

	if len(labels) > 1 && labels[len(labels)-1] == "" {
		labels = labels[:len(labels)-1]
	}

	last := labels[len(labels)-1]

	if last == "" {
		return false
	}

	if strings.Trim(last, "0123456789") == "" {
		return true
	}

	if len(last) >= 2 && last[0] == '0' && (last[1] == 'x' || last[1] == 'X') {
		return strings.Trim(last[2:], "0123456789abcdefABCDEF") == ""
	}

	return false
}
