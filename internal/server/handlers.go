// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"path"
	"strings"
	"time"

	"github.com/fasthttp/router"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/expvarhandler"
	"github.com/valyala/fasthttp/fasthttpadaptor"
	"github.com/valyala/fasthttp/pprofhandler"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/handlers"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/metrics"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/utils"
)

func handleError(cpath string, trustedProxies schema.ServerHeadersTrustedProxies) func(ctx *fasthttp.RequestCtx, err error) {
	return func(ctx *fasthttp.RequestCtx, err error) {
		var (
			statusCode int
			message    string
		)

		var (
			fsbErr *fasthttp.ErrSmallBuffer
			noErr  *net.OpError
		)

		switch {
		case errors.As(err, &fsbErr):
			statusCode = fasthttp.StatusRequestHeaderFieldsTooLarge
			message = fmt.Sprintf(errFmtMessageServerReadBuffer, cpath)
		case errors.As(err, &noErr):
			if noErr.Timeout() {
				statusCode = fasthttp.StatusRequestTimeout
				message = errMessageServerRequestTimeout
			} else {
				statusCode = fasthttp.StatusBadRequest
				message = errMessageServerNetwork
			}
		default:
			statusCode = fasthttp.StatusBadRequest
			message = errMessageServerGeneric

			if ctx.IsTLS() {
				// We don't need to bother doing the TLS handshake check if we're sure it's already a TLS connection.
				break
			}

			if matches := reTLSRequestOnPlainTextSocketErr.FindStringSubmatch(err.Error()); len(matches) == 3 {
				if version, verr := utils.TLSVersionFromBytesString(matches[1] + matches[2]); verr == nil && version != -1 {
					statusCode = fasthttp.StatusBadRequest
					message = fmt.Sprintf(errFmtMessageServerTLSVersion, tls.VersionName(uint16(version))) //nolint:gosec // This conversion is safe as the only versions potentially returned are from the crypto/tls pkg.
				}
			}
		}

		logging.Logger().WithFields(logrus.Fields{
			logging.FieldMethod:     string(ctx.Method()),
			logging.FieldPath:       middlewares.RedactMobileCredentialPath(string(ctx.Path())),
			logging.FieldRemoteIP:   middlewares.TrustedProxiesRemoteIP(ctx, trustedProxies).String(),
			logging.FieldStatusCode: statusCode,
		}).WithError(err).Error(message)

		handlers.SetStatusCodeResponse(ctx, statusCode)
	}
}

func handleNotFound(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		uri := strings.ToLower(string(ctx.Path()))

		for i := 0; i < len(dirsHTTPServer); i++ {
			if uri == dirsHTTPServer[i].name || strings.HasPrefix(uri, dirsHTTPServer[i].prefix) {
				handlers.SetStatusCodeResponse(ctx, fasthttp.StatusNotFound)

				return
			}
		}

		next(ctx)
	}
}

func handleMethodNotAllowed(ctx *fasthttp.RequestCtx) {
	middlewares.SetContentTypeTextPlain(ctx)

	ctx.SetStatusCode(fasthttp.StatusMethodNotAllowed)
	ctx.SetBodyString(fmt.Sprintf("%d %s", fasthttp.StatusMethodNotAllowed, fasthttp.StatusMessage(fasthttp.StatusMethodNotAllowed)))
}

// RegisterRoutesBridgedFunc is a function which registers routes that require the middleware bridge.
type RegisterRoutesBridgedFunc = func(r *router.Router, config *schema.Configuration, providers middlewares.Providers, bridge middlewares.Bridge)

func handlerMain(config *schema.Configuration, providers middlewares.Providers) (handler fasthttp.RequestHandler, err error) {
	var r *router.Router

	if r, err = newRouterMain(config, providers); err != nil {
		return nil, err
	}

	handler = middlewares.LogRequest(r.Handler)

	handler = middlewares.StripPath(config.Server.Address.RouterPath())(handler)

	handler = middlewares.MultiWrap(handler, middlewares.RecoverPanic, middlewares.NewMetricsRequest(providers.Metrics))

	var keep []string

	if oidc := config.IdentityProviders.OIDC; oidc != nil && oidc.MTLS.Enabled {
		if impl, ok := schema.MTLSImplementations[oidc.MTLS.Implementation]; ok {
			keep = append(keep, impl.Leaf)

			if impl.Chain != "" {
				keep = append(keep, impl.Chain)
			}
		}
	}

	middleware := middlewares.NewTrustedProxies(config.Server.Headers.TrustedProxies, keep...)

	return middleware(handler), nil
}

//nolint:gocyclo
func newRouterMain(config *schema.Configuration, providers middlewares.Providers) (r *router.Router, err error) {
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
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodGet).
		WithAllowedOrigins("*").
		Build()

	r = router.New()

	r.HEAD("/", bridge(serveIndexHandler))
	r.GET("/", bridge(serveIndexHandler))

	for _, f := range filesRoot {
		r.HEAD("/"+f, handlerPublicHTML)
		r.GET("/"+f, handlerPublicHTML)
	}

	r.HEAD("/favicon.ico", middlewares.AssetOverride(config.Server.AssetPath, 0, handlerPublicHTML))
	r.GET("/favicon.ico", middlewares.AssetOverride(config.Server.AssetPath, 0, handlerPublicHTML))

	r.HEAD("/static/media/logo.png", middlewares.AssetOverride(config.Server.AssetPath, 2, handlerPublicHTML))
	r.GET("/static/media/logo.png", middlewares.AssetOverride(config.Server.AssetPath, 2, handlerPublicHTML))

	r.HEAD("/static/{filepath:*}", handlerPublicHTML)
	r.GET("/static/{filepath:*}", handlerPublicHTML)

	r.GET("/locales", bridge(handlerLocalesList))

	r.HEAD("/locales/{language:[a-z]{1,3}}-{variant:[a-zA-Z0-9-]+}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))
	r.GET("/locales/{language:[a-z]{1,3}}-{variant:[a-zA-Z0-9-]+}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))

	r.HEAD("/locales/{language:[a-z]{1,3}}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))
	r.GET("/locales/{language:[a-z]{1,3}}/{namespace:[a-z]+}.json", middlewares.AssetOverride(config.Server.AssetPath, 0, bridge(handlerLocales)))

	r.HEAD(prefixAPI, bridgeSwagger(serveOpenAPIHandler))
	r.GET(prefixAPI, bridgeSwagger(serveOpenAPIHandler))
	r.OPTIONS(prefixAPI, policyCORSPublicGET.HandleOPTIONS)

	r.HEAD("/api/index.html", bridgeSwagger(serveOpenAPIHandler))
	r.GET("/api/index.html", bridgeSwagger(serveOpenAPIHandler))
	r.OPTIONS("/api/index.html", policyCORSPublicGET.HandleOPTIONS)

	r.HEAD("/api/openapi.yml", policyCORSPublicGET.Middleware(bridgeSwagger(serveOpenAPISpecHandler)))
	r.GET("/api/openapi.yml", policyCORSPublicGET.Middleware(bridgeSwagger(serveOpenAPISpecHandler)))
	r.OPTIONS("/api/openapi.yml", policyCORSPublicGET.HandleOPTIONS)

	for _, file := range filesSwagger {
		r.HEAD(prefixAPI+file, handlerPublicHTML)
		r.GET(prefixAPI+file, handlerPublicHTML)
	}

	middlewareAPI := newPortalAPIBridgeBuilder(config, providers).
		Build()

	middleware1FA := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.Require1FA).
		Build()

	middlewareElevated1FA := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireElevated).
		Build()

	middlewareElevatedSecondFactor := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireElevatedSecondFactor).
		Build()

	middlewarePasswordChange := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireElevatedOrPasswordChangeRequired).
		Build()

	r.HEAD("/api/health", middlewareAPI(handlers.HealthGET))
	r.GET("/api/health", middlewareAPI(handlers.HealthGET))

	if config.Server.Endpoints.Health.Verbose {
		rateLimitHealth := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.Health), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

		handlerHealthVerbose := handlers.HealthVerboseGET(config.Server.Endpoints.Health)

		r.HEAD("/api/health/verbose", middlewareAPI(rateLimitHealth(handlerHealthVerbose)))
		r.GET("/api/health/verbose", middlewareAPI(rateLimitHealth(handlerHealthVerbose)))
	}

	r.GET("/api/state", middlewareAPI(handlers.StateGET))

	r.GET("/api/configuration", middleware1FA(handlers.ConfigurationGET))

	r.GET("/api/configuration/password-policy", middlewareAPI(handlers.PasswordPolicyConfigurationGET))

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

			r.ANY(pathAuthzLegacy, handlerLegacy)
			r.ANY(path.Join(pathAuthzLegacy, pathParamAuthzEnvoy), handlerLegacy)
		default:
			switch endpoint.Implementation {
			case handlers.AuthzImplLegacy.String(), handlers.AuthzImplExtAuthz.String():
				handlerExtAuthz := middlewares.Wrap(middlewares.NewMethodMaxLength(authzExtAuthzMethodMaxLength), handlerAuthz)

				r.ANY(uri, handlerExtAuthz)
				r.ANY(path.Join(uri, pathParamAuthzEnvoy), handlerExtAuthz)
			default:
				r.GET(uri, handlerAuthz)
				r.HEAD(uri, handlerAuthz)
			}
		}
	}

	r.POST("/api/checks/safe-redirection", middlewareAPI(handlers.CheckSafeRedirectionPOST))

	delayerPassword := middlewares.NewTimingAttackDelay(10, time.Second).SetRecord(true)

	r.POST("/api/firstfactor", middlewareAPI(middlewares.RequireCSRFToken(handlers.FirstFactorPasswordPOST(delayerPassword))))
	r.POST("/api/firstfactor/reauthenticate", middleware1FA(handlers.FirstFactorReauthenticatePOST(delayerPassword)))
	r.GET("/api/logout", middlewareAPI(handlers.LogoutGET))
	r.POST("/api/logout", middlewareAPI(middlewares.RequireCSRFToken(handlers.LogoutPOST)))
	r.DELETE("/api/logout", middlewareAPI(middlewares.RequireCSRFToken(handlers.LogoutDELETE)))

	resetSelfService, resetAdmin := middlewares.IsPasswordResetSelfServiceEnabled(config), middlewares.IsPasswordResetAdminEnabled(config)

	if resetSelfService {
		rateLimitResetPasswordStart := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ResetPasswordStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

		r.POST("/api/reset-password/identity/start", middlewareAPI(middlewares.RequireCSRFToken(rateLimitResetPasswordStart(handlers.ResetPasswordIdentityStart))))
	}

	if resetSelfService || resetAdmin {
		rateLimitResetPasswordFinish := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ResetPasswordFinish), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

		r.POST("/api/reset-password/identity/finish", middlewareAPI(middlewares.RequireCSRFToken(rateLimitResetPasswordFinish(handlers.ResetPasswordIdentityFinish))))

		r.POST("/api/reset-password", middlewareAPI(middlewares.RequireCSRFToken(handlers.ResetPasswordPOST)))
		r.DELETE("/api/reset-password", middlewareAPI(middlewares.RequireCSRFToken(rateLimitResetPasswordFinish(handlers.ResetPasswordDELETE))))
	}

	if !config.AuthenticationBackend.PasswordChange.Disable {
		delayerPasswordChange := middlewares.NewTimingAttackDelay(10, time.Second).SetRecord(true)

		r.POST("/api/change-password", middlewarePasswordChange(handlers.ChangePasswordPOST(delayerPasswordChange)))
	}

	r.GET("/api/user/info", middleware1FA(handlers.UserInfoGET))
	r.POST("/api/user/info", middleware1FA(handlers.UserInfoPOST))
	r.POST("/api/user/info/2fa_method", middleware1FA(handlers.MethodPreferencePOST))

	if config.Administration.Enabled {
		registerAdminRoutes(r, config, providers)
	}

	// User Session Elevation.
	middlewareElevatePOST := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SessionElevationStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
		Build()

	middlewareElevatePUT := newPortalAPIBridgeBuilder(config, providers).
		WithPreMiddlewares(middlewares.ArbitraryDelay(time.Second)).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SessionElevationFinish), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
		Build()

	r.GET("/api/user/session/elevation", middleware1FA(handlers.UserSessionElevationGET))
	r.POST("/api/user/session/elevation", middlewareElevatePOST(handlers.UserSessionElevationPOST))
	r.PUT("/api/user/session/elevation", middlewareElevatePUT(handlers.UserSessionElevationPUT))

	r.DELETE("/api/user/session/elevation/{id}", middlewareAPI(middlewares.RequireCSRFToken(handlers.UserSessionElevateDELETE)))

	r.POST("/api/user/sessions/logout", middlewareElevatedSecondFactor(handlers.UserSessionsLogoutPOST))

	if !config.TOTP.Disable {
		middlewareRateLimitTOTP := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorTOTP), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
			Build()

		r.GET("/api/secondfactor/totp", middleware1FA(handlers.TimeBasedOneTimePasswordGET))
		r.POST("/api/secondfactor/totp", middlewareRateLimitTOTP(handlers.TimeBasedOneTimePasswordPOST))
		r.DELETE("/api/secondfactor/totp", middlewareElevated1FA(handlers.TOTPConfigurationDELETE))

		r.GET("/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterGET))
		r.PUT("/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterPUT))
		r.POST("/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterPOST))
		r.DELETE("/api/secondfactor/totp/register", middlewareElevated1FA(handlers.TOTPRegisterDELETE))
	}

	if !config.RecoveryCodes.Disable {
		middlewareRateLimitRecoveryCode := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorRecoveryCode), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
			Build()

		r.GET("/api/secondfactor/recovery-codes", middleware1FA(handlers.RecoveryCodesStatusGET))
		r.POST("/api/secondfactor/recovery-codes/generate", middlewareElevated1FA(handlers.RecoveryCodesGenerationPOST))
		r.POST("/api/secondfactor/recovery-code", middlewareRateLimitRecoveryCode(handlers.RecoveryCodePOST))
	}

	if !config.WebAuthn.Disable {
		if len(config.WebAuthn.RelyingParties) != 0 {
			r.OPTIONS(protocol.WellKnownPathWebAuthn, policyCORSPublicGET.HandleOPTIONS)
			r.HEAD(protocol.WellKnownPathWebAuthn, policyCORSPublicGET.Middleware(bridge(handlers.WebAuthnWellKnownGET)))
			r.GET(protocol.WellKnownPathWebAuthn, policyCORSPublicGET.Middleware(bridge(handlers.WebAuthnWellKnownGET)))
		}

		r.GET("/api/secondfactor/webauthn", middleware1FA(handlers.WebAuthnAssertionGET))
		r.POST("/api/secondfactor/webauthn", middleware1FA(handlers.WebAuthnAssertionPOST))

		if config.WebAuthn.EnablePasskeyLogin {
			r.GET("/api/firstfactor/passkey", middlewareAPI(handlers.FirstFactorPasskeyGET(false)))
			r.GET("/api/firstfactor/passkey/conditional", middlewareAPI(handlers.FirstFactorPasskeyGET(true)))
			r.POST("/api/firstfactor/passkey", middlewareAPI(middlewares.RequireCSRFToken(handlers.FirstFactorPasskeyPOST)))

			middlewareRateLimitPassword := newPortalAPIBridgeBuilder(config, providers).
				WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorPassword), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
				Build()

			r.POST("/api/secondfactor/password", middlewareRateLimitPassword(handlers.SecondFactorPasswordPOST(delayerPassword)))
		}

		r.GET("/api/secondfactor/webauthn/credentials", middleware1FA(handlers.WebAuthnCredentialsGET))

		r.PUT("/api/secondfactor/webauthn/credential/register", middlewareElevated1FA(handlers.WebAuthnRegistrationPUT))
		r.POST("/api/secondfactor/webauthn/credential/register", middlewareElevated1FA(handlers.WebAuthnRegistrationPOST))
		r.DELETE("/api/secondfactor/webauthn/credential/register", middlewareElevated1FA(handlers.WebAuthnRegistrationDELETE))

		r.PUT("/api/secondfactor/webauthn/credential/{credentialID}", middlewareElevated1FA(handlers.WebAuthnCredentialPUT))
		r.DELETE("/api/secondfactor/webauthn/credential/{credentialID}", middlewareElevated1FA(handlers.WebAuthnCredentialDELETE))
	}

	if config.AuthenticationBackend.IdentityProviders != nil && len(config.AuthenticationBackend.IdentityProviders.Clients) != 0 {
		middlewareRateLimitOpenIDConnectStart := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ExternalIdentityStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()).
			Build()

		middlewareRateLimitOpenIDConnectCallback := middlewares.NewBridgeBuilder(*config, providers).
			WithPreMiddlewares(middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNoneOpenIDConnect).
			WithPostMiddlewares(middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ExternalIdentityCallback), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()).
			Build()

		r.GET("/api/firstfactor/external-identity", middlewareAPI(handlers.FirstFactorExternalIdentityProvidersGET))
		r.POST("/api/firstfactor/external-identity/{provider}", middlewareRateLimitOpenIDConnectStart(handlers.FirstFactorExternalIdentityPOST))
		r.GET("/api/identity/{provider}/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentityCallbackGET))
		r.POST("/api/identity/{provider}/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentityCallbackPOST))
		r.GET("/api/identity/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentitySharedCallbackGET))
		r.POST("/api/identity/callback", middlewareRateLimitOpenIDConnectCallback(handlers.FirstFactorExternalIdentitySharedCallbackPOST))

		r.GET("/api/user/identity/links", middleware1FA(handlers.UserExternalIdentityLinksGET))
		r.PUT("/api/user/identity/link", middlewareElevated1FA(handlers.UserExternalIdentityLinkPUT))
		r.DELETE("/api/user/identity/link/pending", middleware1FA(handlers.UserExternalIdentityLinkPendingDELETE))
		r.DELETE("/api/user/identity/link/{linkID}", middlewareElevated1FA(handlers.UserExternalIdentityLinkDELETE))
	}

	if !config.DuoAPI.Disable {
		middlewareRateLimitDuo := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorDuo), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.Require1FA).
			Build()

		r.GET("/api/secondfactor/duo", middleware1FA(handlers.DuoGET))
		r.GET("/api/secondfactor/duo_devices", middleware1FA(handlers.DuoDevicesGET))
		r.POST("/api/secondfactor/duo", middlewareRateLimitDuo(handlers.DuoPOST))
		r.POST("/api/secondfactor/duo_device", middleware1FA(handlers.DuoDevicePOST))
	}

	handlerNotFound, handlerMethodNotAllowed := handleNotFound(bridge(serveIndexHandler)), fasthttp.RequestHandler(handleMethodNotAllowed)

	if !config.MobileCredential.Disable {
		middlewareRateLimitApp := newPortalAPIBridgeBuilder(config, providers).
			WithPostMiddlewares(
				middlewares.RequireCSRFToken,
				middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SecondFactorApp), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(),
				middlewares.Require1FA,
				middlewares.NewRateLimiter(appUserRateLimitOptions(config, providers)...).Middleware(),
				middlewares.NewRateLimiter(appApproveOnlyRateLimitOptions(config, providers)...).Middleware(),
			).
			Build()

		r.PUT("/api/secondfactor/app/registration", middlewareElevated1FA(handlers.MobileCredentialRegistrationPUT))
		r.GET("/api/secondfactor/app/registration", middlewareElevated1FA(handlers.MobileCredentialRegistrationGET))
		r.DELETE("/api/secondfactor/app/registration", middlewareElevated1FA(handlers.MobileCredentialRegistrationDELETE))

		r.POST("/api/secondfactor/app", middlewareRateLimitApp(handlers.MobileCredentialPOST))
		r.POST("/api/secondfactor/app/status", middleware1FA(handlers.MobileCredentialStatusPOST))

		r.GET("/api/secondfactor/app/devices", middleware1FA(handlers.MobileCredentialsGET))
		r.PUT("/api/secondfactor/app/devices/{id}", middlewareElevated1FA(handlers.MobileCredentialPUT))
		r.DELETE("/api/secondfactor/app/devices/{id}", middlewareElevated1FA(handlers.MobileCredentialRemoveDELETE))

		handlerNotFound, handlerMethodNotAllowed = registerMobileCredentialRoutes(r, config, providers, handlerNotFound, handlerMethodNotAllowed)
	}

	if config.Server.Endpoints.EnablePprof {
		r.GET("/debug/pprof/{name?}", pprofhandler.PprofHandler)
	}

	if config.Server.Endpoints.EnableExpvars {
		r.GET("/debug/vars", expvarhandler.ExpvarHandler)
	}

	if providers.OpenIDConnect != nil {
		RegisterOpenIDConnectRoutes(r, config, providers)
	}

	r.RedirectFixedPath = false
	r.HandleMethodNotAllowed = true
	r.MethodNotAllowed = handlerMethodNotAllowed
	r.NotFound = handlerNotFound

	return r, nil
}

func registerAdminRoutes(r *router.Router, config *schema.Configuration, providers middlewares.Providers) {
	middlewareAdminUser := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireAdminUser).
		Build()

	middlewareAdminElevationStart := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SessionElevationStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.RequireAdminUser).
		Build()

	middlewareAdminElevationFinish := newPortalAPIBridgeBuilder(config, providers).
		WithPreMiddlewares(middlewares.ArbitraryDelay(time.Second)).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.SessionElevationFinish), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.RequireAdminUser).
		Build()

	middlewareAdminElevated := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.RequireAdminElevated).
		Build()

	middlewareAdminReset := newPortalAPIBridgeBuilder(config, providers).
		WithPostMiddlewares(middlewares.RequireCSRFToken, middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.ResetPasswordStart), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware(), middlewares.RequireAdminElevated).
		Build()

	r.GET("/api/admin/session/elevation", middlewareAdminUser(handlers.AdminSessionElevationGET))
	r.POST("/api/admin/session/elevation", middlewareAdminElevationStart(handlers.AdminSessionElevationPOST))
	r.PUT("/api/admin/session/elevation", middlewareAdminElevationFinish(handlers.AdminSessionElevationPUT))
	r.DELETE("/api/admin/session/elevation", middlewareAdminUser(handlers.AdminSessionElevationDELETE))

	if !config.Administration.IsUserManagementEnabled() {
		return
	}

	r.GET("/api/admin/user-fields", middlewareAdminElevated(handlers.UserManagementAttributesGET))

	r.GET("/api/admin/users", middlewareAdminElevated(handlers.AllUsersInfoGET))
	r.POST("/api/admin/users", middlewareAdminElevated(handlers.NewUserPOST))

	r.GET("/api/admin/users/{username}", middlewareAdminElevated(handlers.GetUserGET))
	r.PATCH("/api/admin/users/{username}", middlewareAdminElevated(handlers.ChangeUserPATCH))
	r.DELETE("/api/admin/users/{username}", middlewareAdminElevated(handlers.DeleteUserDELETE))

	if config.AuthenticationBackend.File == nil {
		r.GET("/api/admin/groups", middlewareAdminElevated(handlers.GetGroupsGET))
		r.POST("/api/admin/groups", middlewareAdminElevated(handlers.NewGroupPOST))
		r.DELETE("/api/admin/groups/{group}", middlewareAdminElevated(handlers.DeleteGroupDELETE))
	}

	r.POST("/api/admin/users/{username}/password/change", middlewareAdminElevated(handlers.AdminChangePasswordPOST))

	r.POST("/api/admin/users/{username}/sessions/logout", middlewareAdminElevated(handlers.AdminLogoutUserPOST))

	r.POST("/api/admin/users/{username}/password/reset", middlewareAdminReset(handlers.AdminResetPasswordPOST))
}

func registerMobileCredentialRoutes(r *router.Router, config *schema.Configuration, providers middlewares.Providers, notFound, methodNotAllowed fasthttp.RequestHandler) (fasthttp.RequestHandler, fasthttp.RequestHandler) {
	newBridge := func(limit schema.ServerEndpointRateLimit) middlewares.Bridge {
		return middlewares.NewBridgeBuilder(*config, providers).
			WithPreMiddlewares(middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNone).
			WithPostMiddlewares(middlewares.NewRateLimiter(
				middlewares.WithRateLimitConfig(limit),
				middlewares.WithRateLimitErrorHandler(handlers.MobileCredentialRateLimited),
				middlewares.WithRateLimitCollector(providers.GarbageCollector),
			).Middleware()).
			Build()
	}

	bridgeRegistration := newBridge(config.Server.Endpoints.RateLimits.MobileCredentialRegistration)
	bridgeCheck := newBridge(config.Server.Endpoints.RateLimits.MobileCredentialCheck)
	bridgeConfirmation := newBridge(config.Server.Endpoints.RateLimits.MobileCredentialConfirmation)

	r.POST("/api/register/app/{random}", bridgeRegistration(handlers.MobileCredentialRegistrationBeginPOST))
	r.POST("/api/register/app/confirm/{id}", bridgeRegistration(handlers.MobileCredentialRegistrationConfirmPOST))
	r.POST("/api/secondfactor/app/challenge/{pull_id}", bridgeCheck(handlers.MobileCredentialChallengeCheckPOST))
	r.POST("/api/secondfactor/app/confirmation/{id}", bridgeConfirmation(handlers.MobileCredentialChallengeConfirmPOST))
	r.DELETE("/api/secondfactor/app/device", bridgeConfirmation(handlers.MobileCredentialDELETE))
	r.POST("/api/secondfactor/app/device/nonce-mode", bridgeConfirmation(handlers.MobileCredentialNonceModePOST))

	unknown := middlewares.NewBridgeBuilder(*config, providers).
		WithPreMiddlewares(middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNone).
		Build()(handlers.MobileCredentialUnknown)

	for _, path := range []string{"/api/register/app/{random}", "/api/register/app/confirm/{id}", "/api/secondfactor/app/challenge/{pull_id}", "/api/secondfactor/app/confirmation/{id}", "/api/secondfactor/app/device", "/api/secondfactor/app/device/nonce-mode"} {
		r.OPTIONS(path, unknown)
	}

	return handleMobileCredentialUnknown(unknown, notFound), handleMobileCredentialUnknown(unknown, methodNotAllowed)
}

func handleMobileCredentialUnknown(unknown, next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		if middlewares.IsMobileCredentialPath(string(ctx.Path())) {
			unknown(ctx)

			return
		}

		next(ctx)
	}
}

// RegisterOpenIDConnectRoutes handles registration of OpenID Connect 1.0 routes.
func RegisterOpenIDConnectRoutes(r *router.Router, config *schema.Configuration, providers middlewares.Providers) {
	middlewareAPI := newPortalAPIBridgeBuilder(config, providers).
		Build()

	policyCORSPublicGET := middlewares.NewCORSPolicyBuilder().
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodGet).
		WithAllowedOrigins("*").
		Build()

	bridge := middlewares.NewBridgeBuilder(*config, providers).WithPreMiddlewares(
		middlewares.SecurityHeadersBase, middlewares.SecurityHeadersCSPNoneOpenIDConnect, middlewares.SecurityHeadersNoStore,
	).Build()

	r.GET(oidc.EndpointPathConsent, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointConsent), bridge(handlers.OAuth2ConsentGET)))
	r.POST(oidc.EndpointPathConsent, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointConsent), middlewares.CrossSiteRequestForgery(bridge(middlewares.RequireCSRFToken(handlers.OAuth2ConsentPOST)))))

	rateLimitUserCode := middlewares.NewRateLimiter(middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectUserCode), middlewares.WithRateLimitCollector(providers.GarbageCollector)).Middleware()

	r.POST(oidc.EndpointPathConsentUserCode, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointConsent), middlewares.CrossSiteRequestForgery(bridge(middlewares.RequireCSRFToken(rateLimitUserCode(handlers.OAuth2ConsentUserCodePOST))))))

	allowedOrigins := utils.StringSliceFromURLs(config.IdentityProviders.OIDC.CORS.AllowedOrigins)

	r.OPTIONS(oidc.EndpointPathWellKnownOAuthAuthorizationServer, policyCORSPublicGET.HandleOPTIONS)
	r.GET(oidc.EndpointPathWellKnownOAuthAuthorizationServer, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, "oauth_configuration"), policyCORSPublicGET.Middleware(bridge(handlers.WellKnownOAuthAuthorizationServerGET))))

	r.OPTIONS(oidc.EndpointPathWellKnownOpenIDConfiguration, policyCORSPublicGET.HandleOPTIONS)
	r.GET(oidc.EndpointPathWellKnownOpenIDConfiguration, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, "openid_configuration"), policyCORSPublicGET.Middleware(bridge(handlers.WellKnownOpenIDConfigurationGET))))

	r.OPTIONS(oidc.EndpointPathJWKs, policyCORSPublicGET.HandleOPTIONS)
	r.GET(oidc.EndpointPathJWKs, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, "jwks"), policyCORSPublicGET.Middleware(middlewareAPI(handlers.OAuth2JSONWebKeySetGET))))

	var exposedHeaders, exposedHeadersResource []string

	if config.IdentityProviders.OIDC != nil && config.IdentityProviders.OIDC.DPoP.Enabled {
		exposedHeaders = []string{oidc.HeaderDPoPNonce}
		exposedHeadersResource = []string{oidc.HeaderDPoPNonce, fasthttp.HeaderWWWAuthenticate}
	}

	rateLimitAuthorization := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectAuthorization),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).MiddlewareDeferred()

	authorizationGET := middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointAuthorization), bridge(rateLimitAuthorization(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2AuthorizationGET))))
	authorizationPOST := bridge(rateLimitAuthorization(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2AuthorizationPOST)))

	r.GET(oidc.EndpointPathAuthorization, authorizationGET)
	r.POST(oidc.EndpointPathAuthorization, authorizationPOST)

	policyCORSDeviceAuthorization := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointDeviceAuthorization, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	r.OPTIONS(oidc.EndpointPathDeviceAuthorization, policyCORSDeviceAuthorization.HandleOPTIONS)
	r.POST(oidc.EndpointPathDeviceAuthorization, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointDeviceAuthorization), policyCORSDeviceAuthorization.Middleware(bridge(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2DeviceAuthorizationPOST)))))
	r.PUT(oidc.EndpointPathDeviceAuthorization, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointDeviceAuthorization), middlewares.CrossSiteRequestForgery(bridge(middlewares.RequireCSRFToken(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2DeviceAuthorizationPUT))))))

	policyCORSPAR := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithExposedHeaders(exposedHeaders...).
		WithEnabled(utils.IsStringInSliceFold(oidc.EndpointPushedAuthorizationRequest, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitPAR := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectPushedAuthorizationRequest),
		middlewares.WithRateLimitExemptStatusCodes(fasthttp.StatusCreated),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.OPTIONS(oidc.EndpointPathPushedAuthorizationRequest, policyCORSPAR.HandleOPTIONS)
	r.POST(oidc.EndpointPathPushedAuthorizationRequest, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointPushedAuthorizationRequest), policyCORSPAR.Middleware(bridge(rateLimitPAR(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2PushedAuthorizationRequest))))))

	policyCORSToken := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithExposedHeaders(exposedHeaders...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointToken, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitToken := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectToken),
		middlewares.WithRateLimitExemptStatusCodes(fasthttp.StatusOK),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.OPTIONS(oidc.EndpointPathToken, policyCORSToken.HandleOPTIONS)
	r.POST(oidc.EndpointPathToken, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointToken), policyCORSToken.Middleware(bridge(rateLimitToken(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2TokenPOST))))))

	policyCORSUserinfo := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodGet, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithExposedHeaders(exposedHeadersResource...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointUserinfo, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitUserInfo := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectUserInfo),
		middlewares.WithRateLimitExemptStatusCodes(fasthttp.StatusOK),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.OPTIONS(oidc.EndpointPathUserinfo, policyCORSUserinfo.HandleOPTIONS)
	r.GET(oidc.EndpointPathUserinfo, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointUserinfo), policyCORSUserinfo.Middleware(bridge(rateLimitUserInfo(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectUserinfo))))))
	r.POST(oidc.EndpointPathUserinfo, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointUserinfo), policyCORSUserinfo.Middleware(bridge(rateLimitUserInfo(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectUserinfo))))))

	policyCORSIntrospection := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointIntrospection, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitIntrospection := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectIntrospection),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.OPTIONS(oidc.EndpointPathIntrospection, policyCORSIntrospection.HandleOPTIONS)
	r.POST(oidc.EndpointPathIntrospection, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointIntrospection), policyCORSIntrospection.Middleware(bridge(rateLimitIntrospection(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2IntrospectionPOST))))))

	policyCORSRevocation := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointRevocation, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitRevocation := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectRevocation),
		middlewares.WithRateLimitExemptStatusCodes(fasthttp.StatusOK),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.OPTIONS(oidc.EndpointPathRevocation, policyCORSRevocation.HandleOPTIONS)
	r.POST(oidc.EndpointPathRevocation, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointRevocation), policyCORSRevocation.Middleware(bridge(rateLimitRevocation(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OAuth2RevocationPOST))))))

	policyCORSEndSession := middlewares.NewCORSPolicyBuilder().
		WithAllowCredentials(true).
		WithAllowedMethods(fasthttp.MethodOptions, fasthttp.MethodGet, fasthttp.MethodPost).
		WithAllowedOrigins(allowedOrigins...).
		WithEnabled(utils.IsStringInSlice(oidc.EndpointEndSession, config.IdentityProviders.OIDC.CORS.Endpoints)).
		Build()

	rateLimitEndSession := middlewares.NewRateLimiter(
		middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectEndSession),
		middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	).Middleware()

	r.OPTIONS(oidc.EndpointPathEndSession, policyCORSEndSession.HandleOPTIONS)
	r.GET(oidc.EndpointPathEndSession, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointEndSession), policyCORSEndSession.Middleware(bridge(rateLimitEndSession(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectEndSession))))))
	r.POST(oidc.EndpointPathEndSession, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointEndSession), policyCORSEndSession.Middleware(bridge(rateLimitEndSession(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectEndSession))))))

	if config.IdentityProviders.OIDC.SessionManagement.Enabled {
		bridgeCheckSession := middlewares.NewBridgeBuilder(*config, providers).WithPreMiddlewares(
			middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore,
		).Build()

		r.GET(oidc.EndpointPathCheckSession, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointCheckSession), bridgeCheckSession(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectCheckSessionGET))))
		rateLimitCheckSession := middlewares.NewRateLimiter(
			middlewares.WithRateLimitConfig(config.Server.Endpoints.RateLimits.OpenIDConnectCheckSession),
			middlewares.WithRateLimitExemptStatusCodes(fasthttp.StatusNoContent),
			middlewares.WithRateLimitErrorHandler(middlewares.HandlerRateLimitOpenIDConnect),
			middlewares.WithRateLimitCollector(providers.GarbageCollector),
		).Middleware()

		r.GET(oidc.EndpointPathCheckSessionOrigin, middlewares.Wrap(middlewares.NewMetricsRequestOpenIDConnect(providers.Metrics, oidc.EndpointCheckSession), bridge(rateLimitCheckSession(middlewares.NewHTTPToAutheliaHandlerAdaptor(handlers.OpenIDConnectCheckSessionOriginGET)))))
	}
}

func newPortalAPIBridgeBuilder(config *schema.Configuration, providers middlewares.Providers) *middlewares.BridgeBuilder {
	return middlewares.NewBridgeBuilder(*config, providers).
		WithPreMiddlewares(middlewares.SecurityHeadersBase, middlewares.SecurityHeadersNoStore, middlewares.SecurityHeadersCSPNone, middlewares.CrossSiteRequestForgery)
}

func handlerMetrics(provider metrics.Provider, path string) fasthttp.RequestHandler {
	r := router.New()

	registerer := provider.GetRegisterer()

	gatherer := provider.GetGatherer()

	handler := promhttp.HandlerFor(gatherer, promhttp.HandlerOpts{})

	r.GET(path, fasthttpadaptor.NewFastHTTPHandler(promhttp.InstrumentMetricHandler(registerer, handler)))

	r.HandleMethodNotAllowed = true
	r.MethodNotAllowed = handlers.Status(fasthttp.StatusMethodNotAllowed)
	r.NotFound = handlers.Status(fasthttp.StatusNotFound)

	return r.Handler
}

// appUserRateLimitOptions returns the options of the per user rate limiter for mobile credential challenge creation.
// When sign in requests are approved without a number the number of requests in each bucket is halved, rounding up.
func appUserRateLimitOptions(config *schema.Configuration, providers middlewares.Providers) []middlewares.RateLimiterOption {
	limit := config.Server.Endpoints.RateLimits.SecondFactorAppUser

	opts := appUserRateLimitBaseOptions(limit, providers)

	if !limit.Enable || config.MobileCredential.SignInNonceLength != 0 {
		return opts
	}

	return append(opts, middlewares.WithRateLimitBuckets(appHalvedRateLimitBuckets(limit)...))
}

func appApproveOnlyRateLimitOptions(config *schema.Configuration, providers middlewares.Providers) []middlewares.RateLimiterOption {
	limit := config.Server.Endpoints.RateLimits.SecondFactorAppUser

	if !config.MobileCredential.EnableApproveOnly || config.MobileCredential.SignInNonceLength == 0 {
		limit.Enable = false
	}

	opts := appUserRateLimitBaseOptions(limit, providers)

	if !limit.Enable {
		return opts
	}

	return append(opts,
		middlewares.WithRateLimitBuckets(appHalvedRateLimitBuckets(limit)...),
		middlewares.WithRateLimitCondition(handlers.MobileCredentialApproveOnly),
	)
}

func appUserRateLimitBaseOptions(limit schema.ServerEndpointRateLimit, providers middlewares.Providers) []middlewares.RateLimiterOption {
	return []middlewares.RateLimiterOption{
		middlewares.WithRateLimitConfig(limit),
		middlewares.WithRateLimitBucketFunc(middlewares.NewUserRateLimitBucket),
		middlewares.WithRateLimitCollector(providers.GarbageCollector),
	}
}

func appHalvedRateLimitBuckets(limit schema.ServerEndpointRateLimit) []middlewares.RateLimitBucketConfig {
	buckets := middlewares.NewRateLimitBucketsConfig(limit)

	for i := range buckets {
		buckets[i].Requests = max(1, (buckets[i].Requests+1)/2)
	}

	return buckets
}
