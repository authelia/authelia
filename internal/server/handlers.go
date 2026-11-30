// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"expvar"
	"fmt"
	"net/http"
	"net/http/pprof"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/handlers"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/metrics"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/utils"
)

func handleNotFound(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uri := strings.ToLower(normalizePath(r.URL.Path))

		for i := 0; i < len(dirsHTTPServer); i++ {
			if uri == dirsHTTPServer[i].name || strings.HasPrefix(uri, dirsHTTPServer[i].prefix) {
				handlers.SetStatusCodeResponse(w, http.StatusNotFound)

				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func handleMethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	middlewares.SetContentTypeTextPlain(w)

	w.WriteHeader(http.StatusMethodNotAllowed)

	_, _ = fmt.Fprintf(w, "%d %s", http.StatusMethodNotAllowed, http.StatusText(http.StatusMethodNotAllowed))
}

// RegisterRoutesBridgedFunc is a function which registers routes that require the middleware bridge.
type RegisterRoutesBridgedFunc = func(r chi.Router, config *schema.Configuration, providers middlewares.Providers, bridge middlewares.Bridge)

func handlerMain(config *schema.Configuration, providers middlewares.Providers) (handler http.Handler, err error) {
	var r *router

	if r, err = handlerRouter(config, providers); err != nil {
		return nil, err
	}

	handler = middlewares.LimitRequestBody(int64(config.Server.Limits.RequestBody))(redirectTrailingSlash(r)(r))

	handler = middlewares.LogRequest(handler)

	handler = middlewares.StripPath(config.Server.Address.RouterPath())(handler)

	handler = middlewares.MultiWrap(handler, middlewares.RecoverPanic, middlewares.NewMetricsRequest(providers.Metrics))

	handler = middlewares.NewTrustedProxies(config.Server.Headers.TrustedProxies)(handler)

	return middlewares.Buffer(handler), nil
}

//nolint:gocyclo
func handlerRouter(config *schema.Configuration, providers middlewares.Providers) (r *router, err error) {
	optsTemplatedFile := NewTemplatedFileOptions(config)

	serveIndexHandler := ServeTemplatedFile(providers.Templates.GetAssetIndexTemplate(), optsTemplatedFile)
	serveOpenAPIHandler := ServeTemplatedOpenAPI(providers.Templates.GetAssetOpenAPIIndexTemplate(), optsTemplatedFile)
	serveOpenAPISpecHandler := ETagRootURL(ServeTemplatedOpenAPI(providers.Templates.GetAssetOpenAPISpecTemplate(), optsTemplatedFile))

	handlerPublicHTML := newPublicHTMLEmbeddedHandler()

	var (
		handlerLocales, handlerLocalesList middlewares.RequestHandler
	)

	if handlerLocales, err = newLocalesEmbeddedHandler(); err != nil {
		return nil, err
	}

	if handlerLocalesList, err = newLocalesListHandler(); err != nil {
		return nil, err
	}

	bridge := middlewares.NewBridgeBuilder(*config, providers).
		WithPreMiddlewares(middlewares.SecurityHeadersBase).Build()

	bridgeSwagger := middlewares.NewBridgeBuilder(*config, providers).
		WithPreMiddlewares(middlewares.SecurityHeadersRelaxed, middlewares.SecurityHeadersCSPSelf).Build()

	policyCORSPublicGET := middlewares.NewCORSPolicyBuilder().
		WithAllowedMethods(http.MethodOptions, http.MethodGet).
		WithAllowedOrigins("*").
		Build()

	r = newRouter()

	r.Method(http.MethodHead, "/", bridge(serveIndexHandler))
	r.Method(http.MethodGet, "/", bridge(serveIndexHandler))

	for _, f := range filesRoot {
		r.Method(http.MethodHead, "/"+f, handlerPublicHTML)
		r.Method(http.MethodGet, "/"+f, handlerPublicHTML)
	}

	r.Method(http.MethodHead, "/favicon.ico", middlewares.AssetOverride(config.Server.AssetPath, 0, handlerPublicHTML))
	r.Method(http.MethodGet, "/favicon.ico", middlewares.AssetOverride(config.Server.AssetPath, 0, handlerPublicHTML))

	r.Method(http.MethodHead, "/static/media/logo.png", middlewares.AssetOverride(config.Server.AssetPath, 2, handlerPublicHTML))
	r.Method(http.MethodGet, "/static/media/logo.png", middlewares.AssetOverride(config.Server.AssetPath, 2, handlerPublicHTML))

	r.Method(http.MethodHead, "/static/*", handlerPublicHTML)
	r.Method(http.MethodGet, "/static/*", handlerPublicHTML)

	r.Method(http.MethodGet, "/locales", bridge(handlerLocalesList))

	r.Method(http.MethodHead, "/locales/{language:[a-z]{1,3}}-{variant:[a-zA-Z0-9-]+}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))
	r.Method(http.MethodGet, "/locales/{language:[a-z]{1,3}}-{variant:[a-zA-Z0-9-]+}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))

	r.Method(http.MethodHead, "/locales/{language:[a-z]{1,3}}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))
	r.Method(http.MethodGet, "/locales/{language:[a-z]{1,3}}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))

	r.Method(http.MethodHead, prefixAPI, bridgeSwagger(serveOpenAPIHandler))
	r.Method(http.MethodGet, prefixAPI, bridgeSwagger(serveOpenAPIHandler))
	r.Method(http.MethodOptions, prefixAPI, http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))

	r.Method(http.MethodHead, "/api/index.html", bridgeSwagger(serveOpenAPIHandler))
	r.Method(http.MethodGet, "/api/index.html", bridgeSwagger(serveOpenAPIHandler))
	r.Method(http.MethodOptions, "/api/index.html", http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))

	r.Method(http.MethodHead, "/api/openapi.yml", policyCORSPublicGET.Middleware(bridgeSwagger(serveOpenAPISpecHandler)))
	r.Method(http.MethodGet, "/api/openapi.yml", policyCORSPublicGET.Middleware(bridgeSwagger(serveOpenAPISpecHandler)))
	r.Method(http.MethodOptions, "/api/openapi.yml", http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))

	for _, file := range filesSwagger {
		r.Method(http.MethodHead, prefixAPI+file, handlerPublicHTML)
		r.Method(http.MethodGet, prefixAPI+file, handlerPublicHTML)
	}

	middlewareAPI := newPortalAPIBridgeBuilder(config, providers).
		Build()

	middleware1FA := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.Require1FA).
		Build()

	middlewareElevated1FA := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireElevated).
		Build()

	middlewarePasswordChange := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireElevatedOrPasswordChangeRequired).
		Build()

	r.Method(http.MethodHead, "/api/health", middlewareAPI(handlers.HealthGET))
	r.Method(http.MethodGet, "/api/health", middlewareAPI(handlers.HealthGET))

	if config.Server.Endpoints.Health.Verbose {
		rateLimitHealth := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.Health), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

		handlerHealthVerbose := handlers.HealthVerboseGET(config.Server.Endpoints.Health)

		r.Method(http.MethodHead, "/api/health/verbose", middlewareAPI(rateLimitHealth(handlerHealthVerbose)))
		r.Method(http.MethodGet, "/api/health/verbose", middlewareAPI(rateLimitHealth(handlerHealthVerbose)))
	}

	r.Method(http.MethodGet, "/api/state", middlewareAPI(handlers.StateGET))

	r.Method(http.MethodGet, "/api/configuration", middleware1FA(handlers.ConfigurationGET))

	r.Method(http.MethodGet, "/api/configuration/password-policy", middlewareAPI(handlers.PasswordPolicyConfigurationGET))

	metricsVRMW := middlewares.NewMetricsAuthzRequest(providers.Metrics)

	for name, endpoint := range config.Server.Endpoints.Authz {
		uri := path.Join(pathAuthz, name)

		authz := handlers.NewAuthzBuilder().WithConfig(config).WithEndpointConfig(endpoint).Build()

		handlerAuthz := middlewares.MultiWrap(bridge(func(ctx *middlewares.AutheliaCtx) {
			authz.Handler(ctx)
		}), middlewares.AuthzEndpoint, middlewares.NewTrustedProxiesAuthz(config.Server.Headers.TrustedProxies, endpoint.Implementation), metricsVRMW, middlewares.SecurityHeadersNoStoreAfter)

		switch name {
		case "legacy":
			handlerLegacy := middlewares.Wrap(middlewares.NewMethodMaxLength(authzExtAuthzMethodMaxLength), handlerAuthz)

			r.Any(pathAuthzLegacy, handlerLegacy)
			r.Any(path.Join(pathAuthzLegacy, pathParamAuthzEnvoy), handlerLegacy)
		default:
			switch endpoint.Implementation {
			case handlers.AuthzImplLegacy.String(), handlers.AuthzImplExtAuthz.String():
				handlerExtAuthz := middlewares.Wrap(middlewares.NewMethodMaxLength(authzExtAuthzMethodMaxLength), handlerAuthz)

				r.Any(uri, handlerExtAuthz)
				r.Any(path.Join(uri, pathParamAuthzEnvoy), handlerExtAuthz)
			default:
				r.Method(http.MethodGet, uri, handlerAuthz)
				r.Method(http.MethodHead, uri, handlerAuthz)
			}
		}
	}

	r.Method(http.MethodPost, "/api/checks/safe-redirection", middlewareAPI(handlers.CheckSafeRedirectionPOST))

	delayerPassword := middlewares.NewTimingAttackDelay(10, time.Second).SetRecord(true)

	r.Method(http.MethodPost, "/api/firstfactor", middlewareAPI(middlewares.RequireCSRFToken(handlers.FirstFactorPasswordPOST(delayerPassword))))
	r.Method(http.MethodPost, "/api/firstfactor/reauthenticate", middleware1FA(handlers.FirstFactorReauthenticatePOST(delayerPassword)))
	r.Method(http.MethodPost, "/api/logout", middlewareAPI(middlewares.RequireCSRFToken(handlers.LogoutPOST)))

	if !config.AuthenticationBackend.PasswordReset.Disable && config.AuthenticationBackend.PasswordReset.CustomURL.String() == "" {
		rateLimitResetPasswordStart := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ResetPasswordStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()
		rateLimitResetPasswordFinish := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ResetPasswordFinish), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

		r.Method(http.MethodPost, "/api/reset-password/identity/start", middlewareAPI(middlewares.RequireCSRFToken(rateLimitResetPasswordStart(handlers.ResetPasswordIdentityStart))))
		r.Method(http.MethodPost, "/api/reset-password/identity/finish", middlewareAPI(middlewares.RequireCSRFToken(rateLimitResetPasswordFinish(handlers.ResetPasswordIdentityFinish))))

		r.Method(http.MethodPost, "/api/reset-password", middlewareAPI(middlewares.RequireCSRFToken(handlers.ResetPasswordPOST)))
		r.Method(http.MethodDelete, "/api/reset-password", middlewareAPI(middlewares.RequireCSRFToken(rateLimitResetPasswordFinish(handlers.ResetPasswordDELETE))))
	}

	if !config.AuthenticationBackend.PasswordChange.Disable {
		r.Method(http.MethodPost, "/api/change-password", middlewarePasswordChange(handlers.ChangePasswordPOST))
	}

	r.Method(http.MethodGet, "/api/user/info", middleware1FA(handlers.UserInfoGET))
	r.Method(http.MethodPost, "/api/user/info", middleware1FA(handlers.UserInfoPOST))
	r.Method(http.MethodPost, "/api/user/info/2fa_method", middleware1FA(handlers.MethodPreferencePOST))

	middlewareElevatePOST := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SessionElevationStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
		Build()

	middlewareElevatePUT := newPortalAPIBridgeBuilder(config, providers).
		WithPreMiddlewares(middlewares.ArbitraryDelay(time.Second)).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SessionElevationFinish), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
		Build()

	r.Method(http.MethodGet, "/api/user/session/elevation", middleware1FA(handlers.UserSessionElevationGET))
	r.Method(http.MethodPost, "/api/user/session/elevation", middlewareElevatePOST(handlers.UserSessionElevationPOST))
	r.Method(http.MethodPut, "/api/user/session/elevation", middlewareElevatePUT(handlers.UserSessionElevationPUT))

	r.Method(http.MethodDelete, "/api/user/session/elevation/{id}", middlewareAPI(middlewares.RequireCSRFToken(handlers.UserSessionElevateDELETE)))

	if !config.TOTP.Disable {
		middlewareRateLimitTOTP := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorTOTP), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
			Build()

		r.Method(http.MethodGet, "/api/secondfactor/totp", middleware1FA(handlers.TimeBasedOneTimePasswordGET))
		r.Method(http.MethodPost, "/api/secondfactor/totp", middlewareRateLimitTOTP(handlers.TimeBasedOneTimePasswordPOST))
		r.Method(http.MethodDelete, "/api/secondfactor/totp", middlewareElevated1FA(handlers.TOTPConfigurationDELETE))

		r.Method(http.MethodGet, "/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterGET))
		r.Method(http.MethodPut, "/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterPUT))
		r.Method(http.MethodPost, "/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterPOST))
		r.Method(http.MethodDelete, "/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterDELETE))
	}

	if !config.RecoveryCodes.Disable {
		middlewareRateLimitRecoveryCode := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorRecoveryCode), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
			Build()

		r.Method(http.MethodGet, "/api/secondfactor/recovery-codes", middleware1FA(handlers.RecoveryCodesStatusGET))
		r.Method(http.MethodPost, "/api/secondfactor/recovery-codes/generate", middlewareElevated1FA(handlers.RecoveryCodesGenerationPOST))
		r.Method(http.MethodPost, "/api/secondfactor/recovery-code", middlewareRateLimitRecoveryCode(handlers.RecoveryCodePOST))
	}

	if !config.WebAuthn.Disable {
		if len(config.WebAuthn.RelyingParties) != 0 {
			r.Method(http.MethodOptions, protocol.WellKnownPathWebAuthn, http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))
			r.Method(http.MethodHead, protocol.WellKnownPathWebAuthn, policyCORSPublicGET.Middleware(bridge(handlers.WebAuthnWellKnownGET)))
			r.Method(http.MethodGet, protocol.WellKnownPathWebAuthn, policyCORSPublicGET.Middleware(bridge(handlers.WebAuthnWellKnownGET)))
		}

		r.Method(http.MethodGet, "/api/secondfactor/webauthn", middleware1FA(handlers.WebAuthnAssertionGET))
		r.Method(http.MethodPost, "/api/secondfactor/webauthn", middleware1FA(handlers.WebAuthnAssertionPOST))

		if config.WebAuthn.EnablePasskeyLogin {
			r.Method(http.MethodGet, "/api/firstfactor/passkey", middlewareAPI(handlers.FirstFactorPasskeyGET(false)))
			r.Method(http.MethodGet, "/api/firstfactor/passkey/conditional", middlewareAPI(handlers.FirstFactorPasskeyGET(true)))
			r.Method(http.MethodPost, "/api/firstfactor/passkey", middlewareAPI(middlewares.RequireCSRFToken(handlers.FirstFactorPasskeyPOST)))

			middlewareRateLimitPassword := newPortalAPIBridgeBuilder(config, providers).
				WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorPassword), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
				Build()

			r.Method(http.MethodPost, "/api/secondfactor/password", middlewareRateLimitPassword(handlers.SecondFactorPasswordPOST(delayerPassword)))
		}

		r.Method(http.MethodGet, "/api/secondfactor/webauthn/credentials", middleware1FA(handlers.WebAuthnCredentialsGET))

		r.Method(http.MethodPut, "/api/secondfactor/webauthn/credential/register", middlewareElevated1FA(handlers.WebAuthnRegistrationPUT))
		r.Method(http.MethodPost, "/api/secondfactor/webauthn/credential/register", middlewareElevated1FA(handlers.WebAuthnRegistrationPOST))
		r.Method(http.MethodDelete, "/api/secondfactor/webauthn/credential/register", middlewareElevated1FA(handlers.WebAuthnRegistrationDELETE))

		r.Method(http.MethodPut, "/api/secondfactor/webauthn/credential/{credentialID}", middlewareElevated1FA(handlers.WebAuthnCredentialPUT))
		r.Method(http.MethodDelete, "/api/secondfactor/webauthn/credential/{credentialID}", middlewareElevated1FA(handlers.WebAuthnCredentialDELETE))
	}

	if config.AuthenticationBackend.ExternalIdentity != nil && len(config.AuthenticationBackend.ExternalIdentity.Providers) != 0 {
		middlewareRateLimitOpenIDConnectStart := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ExternalIdentityStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()).
			Build()

		middlewareRateLimitOpenIDConnectCallback := middlewares.NewBridgeBuilder(*config, providers).
			WithPreMiddlewares(middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNoneOpenIDConnect).
			WithPostMiddlewares(middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ExternalIdentityCallback), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()).
			Build()

		r.Method(http.MethodGet, "/api/firstfactor/external-identity", middlewareAPI(handlers.FirstFactorExternalIdentityProvidersGET))
		r.Method(http.MethodPost, "/api/firstfactor/external-identity/{provider}", middlewareRateLimitOpenIDConnectStart(handlers.FirstFactorExternalIdentityPOST))
		r.Method(http.MethodGet, "/api/identity/{provider}/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentityCallbackGET))
		r.Method(http.MethodPost, "/api/identity/{provider}/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentityCallbackPOST))
		r.Method(http.MethodGet, "/api/identity/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentitySharedCallbackGET))
		r.Method(http.MethodPost, "/api/identity/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentitySharedCallbackPOST))

		r.Method(http.MethodGet, "/api/user/identity/links", middleware1FA(handlers.UserExternalIdentityLinksGET))
		r.Method(http.MethodPut, "/api/user/identity/link", middlewareElevated1FA(handlers.UserExternalIdentityLinkPUT))
		r.Method(http.MethodDelete, "/api/user/identity/link/pending", middleware1FA(handlers.UserExternalIdentityLinkPendingDELETE))
		r.Method(http.MethodDelete, "/api/user/identity/link/{linkID}", middlewareElevated1FA(handlers.UserExternalIdentityLinkDELETE))
	}

	if !config.DuoAPI.Disable {
		middlewareRateLimitDuo := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorDuo), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
			Build()

		r.Method(http.MethodGet, "/api/secondfactor/duo", middleware1FA(handlers.DuoGET))
		r.Method(http.MethodGet, "/api/secondfactor/duo_devices", middleware1FA(handlers.DuoDevicesGET))
		r.Method(http.MethodPost, "/api/secondfactor/duo", middlewareRateLimitDuo(handlers.DuoPOST))
		r.Method(http.MethodPost, "/api/secondfactor/duo_device", middleware1FA(handlers.DuoDevicePOST))
	}

	if config.Server.Endpoints.EnablePprof {
		r.Method(http.MethodGet, "/debug/pprof/", http.HandlerFunc(pprof.Index))
		r.Method(http.MethodGet, "/debug/pprof/*", http.HandlerFunc(pprof.Index))
		r.Method(http.MethodGet, "/debug/pprof/cmdline", http.HandlerFunc(pprof.Cmdline))
		r.Method(http.MethodGet, "/debug/pprof/profile", http.HandlerFunc(pprof.Profile))
		r.Method(http.MethodGet, "/debug/pprof/symbol", http.HandlerFunc(pprof.Symbol))
		r.Method(http.MethodGet, "/debug/pprof/trace", http.HandlerFunc(pprof.Trace))
	}

	if config.Server.Endpoints.EnableExpvars {
		r.Method(http.MethodGet, "/debug/vars", expvar.Handler())
	}

	if providers.OpenIDConnect != nil {
		RegisterOpenIDConnectRoutes(r, config, providers)
	}

	notFound := handleNotFound(bridge(serveIndexHandler))

	r.NotFound(notFound.ServeHTTP)
	r.MethodNotAllowed(r.handleMethodNotAllowed(notFound, http.HandlerFunc(handleMethodNotAllowed)))

	return r, nil
}

// RegisterOpenIDConnectRoutes handles registration of OpenID Connect 1.0 routes.
func RegisterOpenIDConnectRoutes(r chi.Router, config *schema.Configuration, providers middlewares.Providers) {
	middlewareAPI := newOpenIDConnectAPIBridgeBuilder(config, providers).
		Build()

	policyCORSPublicGET := middlewares.NewCORSPolicyBuilder().
		WithAllowedMethods(http.MethodOptions, http.MethodGet).
		WithAllowedOrigins("*").
		Build()

	bridge := middlewares.NewBridgeBuilder(*config, providers).WithPreMiddlewares(
		middlewares.SecurityHeadersBase, middlewares.SecurityHeadersCSPNoneOpenIDConnect, middlewares.SecurityHeadersNoStore,
	).Build()

	limitAPI := middlewares.LimitRequestBody(middlewares.RequestBodyLimitAPI)

	r.Method(http.MethodGet, oidc.EndpointPathConsent, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointConsent), bridge(handlers.OAuth2ConsentGET)))
	r.Method(http.MethodPost, oidc.EndpointPathConsent, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointConsent), limitAPI(middlewares.CrossSiteRequestForgery(bridge(middlewares.RequireCSRFToken(handlers.OAuth2ConsentPOST))))))

	rateLimitUserCode := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectUserCode), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

	r.Method(http.MethodPost, oidc.EndpointPathConsentUserCode, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointConsent), limitAPI(middlewares.CrossSiteRequestForgery(bridge(middlewares.RequireCSRFToken(rateLimitUserCode(handlers.OAuth2ConsentUserCodePOST)))))))

	allowedOrigins := utils.StringSliceFromURLs(config.IdentityProviders.OIDC.CORS.AllowedOrigins)

	r.Method(http.MethodOptions, oidc.EndpointPathWellKnownOAuthAuthorizationServer, http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))
	r.Method(http.MethodGet, oidc.EndpointPathWellKnownOAuthAuthorizationServer, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, "oauth_configuration"), policyCORSPublicGET.Middleware(bridge(handlers.WellKnownOAuthAuthorizationServerGET))))

	r.Method(http.MethodOptions, oidc.EndpointPathWellKnownOpenIDConfiguration, http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))
	r.Method(http.MethodGet, oidc.EndpointPathWellKnownOpenIDConfiguration, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, "openid_configuration"), policyCORSPublicGET.Middleware(bridge(handlers.WellKnownOpenIDConfigurationGET))))

	r.Method(http.MethodOptions, oidc.EndpointPathJWKs, http.HandlerFunc(policyCORSPublicGET.HandleOPTIONS))
	r.Method(http.MethodGet, oidc.EndpointPathJWKs, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, "jwks"), policyCORSPublicGET.Middleware(middlewareAPI(handlers.OAuth2JSONWebKeySetGET))))

	authorizationGET := middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointAuthorization), bridge(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2AuthorizationGET)))
	authorizationPOST := bridge(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2AuthorizationPOST))

	r.Method(http.MethodGet, oidc.EndpointPathAuthorization, authorizationGET)
	r.Method(http.MethodPost, oidc.EndpointPathAuthorization, authorizationPOST)

	policyCORSDeviceAuthorization := middlewares.NewCORSPolicyBuilder().
		WithAllowedMethods(http.MethodOptions, http.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointDeviceAuthorization, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	r.Method(http.MethodOptions, oidc.EndpointPathDeviceAuthorization, http.HandlerFunc(policyCORSDeviceAuthorization.HandleOnlyOPTIONS))
	r.Method(http.MethodPost, oidc.EndpointPathDeviceAuthorization, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointDeviceAuthorization), policyCORSDeviceAuthorization.Middleware(bridge(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2DeviceAuthorizationPOST)))))
	r.Method(http.MethodPut, oidc.EndpointPathDeviceAuthorization, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointDeviceAuthorization), middlewares.CrossSiteRequestForgery(bridge(middlewares.RequireCSRFToken(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2DeviceAuthorizationPUT))))))

	policyCORSPAR := middlewares.NewCORSPolicyBuilder().
		WithAllowedMethods(http.MethodOptions, http.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSliceFold(oidc.EndpointPushedAuthorizationRequest, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitPAR := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectPushedAuthorizationRequest),
		middlewares.WithRateLimitExemptStatusCodes(http.StatusCreated),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.Method(http.MethodOptions, oidc.EndpointPathPushedAuthorizationRequest, http.HandlerFunc(policyCORSPAR.HandleOnlyOPTIONS))
	r.Method(http.MethodPost, oidc.EndpointPathPushedAuthorizationRequest, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointPushedAuthorizationRequest), policyCORSPAR.Middleware(bridge(rateLimitPAR(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2PushedAuthorizationRequest))))))

	policyCORSToken := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(http.MethodOptions, http.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointToken, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitToken := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectToken),
		middlewares.WithRateLimitExemptStatusCodes(http.StatusOK),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.Method(http.MethodOptions, oidc.EndpointPathToken, http.HandlerFunc(policyCORSToken.HandleOPTIONS))
	r.Method(http.MethodPost, oidc.EndpointPathToken, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointToken), policyCORSToken.Middleware(bridge(rateLimitToken(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2TokenPOST))))))

	policyCORSUserinfo := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(http.MethodOptions, http.MethodGet, http.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointUserinfo, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitUserInfo := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectUserInfo),
		middlewares.WithRateLimitExemptStatusCodes(http.StatusOK),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.Method(http.MethodOptions, oidc.EndpointPathUserinfo, http.HandlerFunc(policyCORSUserinfo.HandleOPTIONS))
	r.Method(http.MethodGet, oidc.EndpointPathUserinfo, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointUserinfo), policyCORSUserinfo.Middleware(bridge(rateLimitUserInfo(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectUserinfo))))))
	r.Method(http.MethodPost, oidc.EndpointPathUserinfo, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointUserinfo), policyCORSUserinfo.Middleware(bridge(rateLimitUserInfo(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectUserinfo))))))

	policyCORSIntrospection := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(http.MethodOptions, http.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointIntrospection, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitIntrospection := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectIntrospection),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.Method(http.MethodOptions, oidc.EndpointPathIntrospection, http.HandlerFunc(policyCORSIntrospection.HandleOPTIONS))
	r.Method(http.MethodPost, oidc.EndpointPathIntrospection, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointIntrospection), policyCORSIntrospection.Middleware(bridge(rateLimitIntrospection(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2IntrospectionPOST))))))

	policyCORSRevocation := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(http.MethodOptions, http.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointRevocation, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitRevocation := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectRevocation),
		middlewares.WithRateLimitExemptStatusCodes(http.StatusOK),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.Method(http.MethodOptions, oidc.EndpointPathRevocation, http.HandlerFunc(policyCORSRevocation.HandleOPTIONS))
	r.Method(http.MethodPost, oidc.EndpointPathRevocation, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointRevocation), policyCORSRevocation.Middleware(bridge(rateLimitRevocation(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2RevocationPOST))))))
}

func newPortalAPIBridgeBuilder(config *schema.Configuration, providers middlewares.Providers) *middlewares.BridgeBuilder {
	return middlewares.NewBridgeBuilder(*config, providers).
		WithPreMiddlewares(middlewares.LimitRequestBody(middlewares.RequestBodyLimitAPI), middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNone, middlewares.CrossSiteRequestForgery)
}

func newOpenIDConnectAPIBridgeBuilder(config *schema.Configuration, providers middlewares.Providers) *middlewares.BridgeBuilder {
	return middlewares.NewBridgeBuilder(*config, providers).
		WithPreMiddlewares(middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNone, middlewares.CrossSiteRequestForgery)
}

func handlerMetrics(provider metrics.Provider, path string) http.Handler {
	r := newRouter()

	registerer := provider.GetRegisterer()

	gatherer := provider.GetGatherer()

	handler := promhttp.HandlerFor(gatherer, promhttp.HandlerOpts{})

	r.Method(http.MethodGet, path, promhttp.InstrumentMetricHandler(registerer, handler))

	notFound := handlers.Status(http.StatusNotFound)

	r.NotFound(notFound)
	r.MethodNotAllowed(r.handleMethodNotAllowed(notFound, handlers.Status(http.StatusMethodNotAllowed)))

	return middlewares.Buffer(middlewares.LimitRequestBody(requestBodyLimitMetrics)(redirectTrailingSlash(r)(redirectFixedPath(r)(r))))
}

type router struct {
	*chi.Mux

	wild map[string]struct{}
}

func newRouter() *router {
	return &router{Mux: chi.NewRouter(), wild: map[string]struct{}{}}
}

// Any registers a handler for the pattern which handles every request method, including methods which are not known
// to the router.
func (r *router) Any(pattern string, handler http.Handler) {
	r.Handle(pattern, handler)

	r.wild[pattern] = struct{}{}
}

// ServeHTTP routes requests on the escaped path so route parameters are never decoded, and routes requests with a
// method which is not known to the router to the handlers registered with Any.
func (r *router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	p := routePath(req)

	rctx := chi.NewRouteContext()
	rctx.Routes = r.Mux
	rctx.RoutePath = p

	if !isRouterMethod(req.Method) {
		if pattern, _ := r.find(req.Method, p); pattern != "" {
			rctx.RouteMethod = http.MethodGet
		}
	}

	r.Mux.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx)))
}

func (r *router) find(method, p string) (pattern string, rctx *chi.Context) {
	rctx = chi.NewRouteContext()

	if isRouterMethod(method) {
		return r.Find(rctx, method, p), rctx
	}

	if pattern = r.Find(rctx, http.MethodGet, p); pattern != "" {
		if _, ok := r.wild[pattern]; ok {
			return pattern, rctx
		}
	}

	return "", rctx
}

func (r *router) allowed(p string) string {
	var allowed []string

	for _, method := range routerMethods {
		if method == http.MethodOptions {
			continue
		}

		if pattern, _ := r.find(method, p); pattern != "" {
			allowed = append(allowed, method)
		}
	}

	if len(allowed) == 0 {
		return ""
	}

	allowed = append(allowed, http.MethodOptions)

	sort.Strings(allowed)

	return strings.Join(allowed, ", ")
}

func (r *router) handleMethodNotAllowed(notFound, methodNotAllowed http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		allow := r.allowed(routePath(req))

		if allow == "" {
			notFound.ServeHTTP(w, req)

			return
		}

		w.Header().Set(headers.Allow, allow)

		if req.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)

			return
		}

		methodNotAllowed.ServeHTTP(w, req)
	}
}

func redirectTrailingSlash(r *router) middlewares.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			p := routePath(req)

			if req.Method == http.MethodConnect || p == "/" {
				next.ServeHTTP(w, req)

				return
			}

			trailing := p[len(p)-1] == '/'

			if pattern, rctx := r.find(req.Method, p); pattern != "" && (!trailing || !strings.HasSuffix(pattern, "/*") || rctx.URLParam("*") != "") {
				next.ServeHTTP(w, req)

				return
			}

			alt := p + "/"

			if trailing {
				alt = p[:len(p)-1]
			}

			if alt[len(alt)-1] == '/' && trailing {
				next.ServeHTTP(w, req)

				return
			}

			if pattern, _ := r.find(req.Method, alt); pattern == "" {
				next.ServeHTTP(w, req)

				return
			}

			code := http.StatusPermanentRedirect

			if req.Method == http.MethodGet {
				code = http.StatusMovedPermanently
			}

			w.Header().Set(headers.Location, redirectTrailingSlashLocation(req, alt))
			w.WriteHeader(code)
		})
	}
}

func redirectFixedPath(r *router) middlewares.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			p := routePath(req)

			if req.Method == http.MethodConnect || p == "/" {
				next.ServeHTTP(w, req)

				return
			}

			if pattern, _ := r.find(req.Method, p); pattern != "" {
				next.ServeHTTP(w, req)

				return
			}

			if fixed := r.findCaseInsensitive(req.Method, normalizePath(p)); fixed != "" {
				code := http.StatusPermanentRedirect

				if req.Method == http.MethodGet {
					code = http.StatusMovedPermanently
				}

				w.Header().Set(headers.Location, redirectTrailingSlashLocation(req, fixed))
				w.WriteHeader(code)

				return
			}

			next.ServeHTTP(w, req)
		})
	}
}

func (r *router) findCaseInsensitive(method, p string) (fixed string) {
	alt := p + "/"

	if len(p) > 1 && p[len(p)-1] == '/' {
		alt = p[:len(p)-1]
	}

	_ = chi.Walk(r, func(m, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if m != method || strings.ContainsAny(route, "{*") {
			return nil
		}

		if strings.EqualFold(route, p) || strings.EqualFold(route, alt) {
			fixed = route
		}

		return nil
	})

	return fixed
}

func redirectTrailingSlashLocation(req *http.Request, p string) string {
	scheme := "http"

	if req.TLS != nil {
		scheme = "https"
	}

	base, _ := middlewares.UserValue(req, middlewares.UserValueKeyBaseURL).(string)

	location := scheme + "://" + req.Host + base + p

	if req.URL.RawQuery != "" {
		location += "?" + req.URL.RawQuery
	}

	return location
}

func routePath(req *http.Request) (p string) {
	if p = req.URL.EscapedPath(); p == "" {
		return "/"
	}

	return p
}

func isRouterMethod(method string) bool {
	return slices.Contains(routerMethods, method)
}

func normalizePath(p string) string {
	if p == "" {
		return "/"
	}

	cleaned := path.Clean(p)

	if cleaned != "/" && p[len(p)-1] == '/' {
		cleaned += "/"
	}

	return cleaned
}
