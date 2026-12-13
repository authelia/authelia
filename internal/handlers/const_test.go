// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"crypto/rsa"
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/oidc"
)

var (
	testRequestMethods = []string{
		fasthttp.MethodOptions, fasthttp.MethodHead, fasthttp.MethodGet,
		fasthttp.MethodDelete, fasthttp.MethodPatch, fasthttp.MethodPost,
		fasthttp.MethodPut, fasthttp.MethodConnect, fasthttp.MethodTrace,
	}

	testXHR = map[string]bool{
		testWithoutAccept: false,
		testWithXHRHeader: true,
	}
)

const (
	testXOriginalMethod = "X-Original-Method"
	testXOriginalUrl    = "X-Original-URL"
	testBypass          = "bypass"
	testWithoutAccept   = "WithoutAccept"
	testWithXHRHeader   = "WithXHRHeader"
)

//nolint:gosec // Test Credentials.
const (
	testBASE32TOTPSecret = "JVHFEUBXJ5CUWN2GGZGDMTKSJNMEQN2YGRJUQM2OKRHECR2QKJGFGRSQJVEVUT2HII2FQSJTKNIVQSCPIJIQ===="
	testJWTSecret        = "abc"
)

const (
	testInactivity           = time.Second * 10
	testRedirectionURLString = "https://www.example.com"
	testUsername             = "john"
	testDisplayName          = "john"
	testEmail                = "john@example.com"
	exampleDotCom            = "example.com"
)

const (
	testValue = "test"
)

var (
	testRedirectionURL = func() *url.URL {
		u, err := url.ParseRequestURI(testRedirectionURLString)
		if err != nil {
			panic(err)
		}

		return u
	}()
)

//nolint:gosec // Test Credentials.
const (
	testOIDCClientSecretDigest = "$plaintext$client-secret"
	testOIDCClientSecretValue  = "client-secret"
)

const (
	testOIDCFormParameterGrantType    = "grant_type"
	testOIDCFormParameterClientSecret = "client_secret"
	testOIDCFormParameterCode         = "code"
	testOIDCFormParameterToken        = "token"
)

const (
	testOIDCScopeBearerAuthz      = "authelia.bearer.authz"
	testOIDCFormParameterAudience = "audience"
)

const testOIDCClientCredentialsID = "client-credentials"

const (
	testOIDCAuthorizationCodeID = "authorization-code"
	testOIDCRedirectURI         = "https://app.example.com/oidc/callback" //nolint:gosec // This is a redirection URI, not a credential.
)

const testOIDCDeviceCodeID = "device-code"

const testOIDCKeyID = "rsa-default"

const testOIDCClaimsPolicyMerged = "merged-audience"

var testOIDCPreConfiguredDuration = time.Hour * 24

var errTestSessionBackend = errors.New("backend unavailable")

const (
	testOAuth2AuthorizationBounceBasePath = "/authelia"
	testOAuth2AuthorizationBounceState    = `<script>"'`
)

var (
	regexpOAuth2AuthorizationBounceRefresh = regexp.MustCompile(`<meta http-equiv="refresh" content="([^"]*)">`)
	regexpOAuth2AuthorizationBounceLink    = regexp.MustCompile(`<a href="([^"]*)">`)
)

const (
	testOIDCAuthorizationEndpoint              = "https://login.example.com:8080/api/oidc/authorization"
	testOIDCDeviceAuthorizationEndpoint        = "https://login.example.com:8080/api/oidc/device-authorization"
	testOIDCIntrospectionEndpoint              = "https://login.example.com:8080/api/oidc/introspection"
	testOIDCUserinfoEndpoint                   = "https://login.example.com:8080/api/oidc/userinfo"
	testOIDCPAREndpoint                        = "https://login.example.com:8080/api/oidc/pushed-authorization-request"
	testOIDCRevocationEndpoint                 = "https://login.example.com:8080/api/oidc/revocation"
	testOAuth2UserAgentBindingAnotherUserAgent = "YXV0aGVsaWEtb2F1dGgyLWJpbmRpbmctYW5vdGhlciE"
)

var (
	okMessageBytes                            = []byte("{\"status\":\"OK\"}")
	regexpConsentPendingRestart               = regexp.MustCompile(`^Authorization Request with id '[^']*' on client with id 'test' is being restarted as the referenced consent session with id '[^']+' can't be used by this user agent$`)
	tRelyingPartyAAGUID                       = uuid.Must(uuid.Parse("01020304-0506-0708-0102-030405060708"))
	testOIDCKeyRSA2048                        *rsa.PrivateKey
	regexpJSONWebKeySetIssuerError            = regexp.MustCompile(`^JSON Web Key Set Request could not be processed: `)
	regexpUnableToFindJSONWebKey              = regexp.MustCompile(`Unable to find JSON web key with kid '', use 'sig', and alg 'RS256' in JSON Web Key Set$`)
	regexpErrorInvalidClient                  = regexp.MustCompile(`^Client authentication failed \(e\.g\., unknown client, no client authentication included, or unsupported authentication method\)\.`)
	regexpConsentMalformedChallengeID         = regexp.MustCompile(`error occurred parsing the consent id [(]challenge[)] 'not-a-uuid'`)
	regexpAccessRequestIssuerMismatch         = regexp.MustCompile(`^Access Request with id '[^']+' could not be processed: `)
	regexpUserInfoNotAccessToken              = regexp.MustCompile(`The credential was of type 'refresh_token' rather than 'access_token'\.$`)
	regexpUnsafeTargetURI                     = regexp.MustCompile(`^Error occurred determining if the URI '.*' is safe to redirect to as it could not be parsed$`)
	regexpDeviceAuthorizationClaimsParseError = regexp.MustCompile(`error occurred parsing the claims parameter$`)
	regexpAccessResponseCreationFailed        = regexp.MustCompile(`^Access Response for Request with id '[^']+' failed to be created with error: `)
)

const (
	testBodyAdminElevationReauthentication = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":false,"reauthentication":true}}`
	testBodyAdminElevationSecondFactor     = `{"status":"KO","data":{"admin_elevation":false,"first_factor":false,"second_factor":true,"reauthentication":false}}`
)

const (
	testPasswordOld = "old_password123"
	testPasswordNew = "new_password456"
)

var (
	preConfClient = &oidc.RegisteredClient{
		ID:            testValue,
		ConsentPolicy: oidc.ClientConsentPolicy{Mode: oidc.ClientConsentModePreConfigured},
	}

	preConfChallenge = uuid.MustParse("11303e1f-f8af-436a-9a72-c7361bfc9f37")
	preConfSubject   = uuid.MustParse("e79b6494-8852-4439-860c-159f2cba83dc")

	preConfIssuer = &url.URL{Scheme: "https", Host: "auth.example.com"}
)

//nolint:gosec // This is an endpoint URL, not a credential.
const testOIDCTokenEndpoint = "https://login.example.com:8080/api/oidc/token"

const (
	tRelyingPartyID        = "login.example.com"
	tRelyingPartyHost      = "login.example.com:8080"
	tRelyingPartyOrigin    = "https://login.example.com:8080"
	tRelatedOriginHost     = "auth.example2.com"
	tRelatedOrigin         = "https://auth.example2.com"
	tRelyingPartyChallenge = "in1cL-oWfSjSd7uuwUvv2ndOAmRXb0cOAbUoTtAqvGE"
	tRelyingPartyUserID    = "example"
	tWebAuthnKIDLength     = 32
)

var (
	regexpOAuth2DiscoveryIssuerError        = regexp.MustCompile(`^OAuth 2\.0 Discovery Request could not be processed: `)
	regexpOpenIDConnectDiscoveryIssuerError = regexp.MustCompile(`^OpenID Connect 1\.0 Discovery Request could not be processed: `)
)

var (
	regexpAccessRequestIssuerError = regexp.MustCompile(`^Access Request could not be processed: `)
	regexpAccessRequestFailed      = regexp.MustCompile(`^Access Request failed with error: `)
)

var (
	regexpIntrospectionRequestIssuerError = regexp.MustCompile(`^Introspection Request with id '[^']+' could not be processed: `)
	regexpIntrospectionRequestFailed      = regexp.MustCompile(`^Introspection Request with id '[^']+' failed with error$`)
)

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
