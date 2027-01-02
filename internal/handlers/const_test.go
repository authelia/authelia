// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/valyala/fasthttp"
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

const testOIDCMTLSClientID = "mtls-client"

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
	testExternalIdentityIssuer = "https://op.example.com"
)

const (
	testLogExternalIdentitySent            = "User is being sent to the external provider to be signed out of it"
	testLogExternalIdentityReturned        = "The external provider returned the user from a logout"
	testLogExternalIdentityReturnedExpired = "The external provider returned the user from a logout which has expired: the user goes to the portal"
	testLogExternalIdentityReturnedUnknown = "The external provider returned the user from a logout with a state which is not known"
	testLogExternalIdentityReturnedNoState = "The external provider returned the user from a logout without exactly one state"
)
