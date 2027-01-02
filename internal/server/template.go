// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
	"github.com/authelia/authelia/v4/internal/webauthn"
)

// ServeTemplatedFile serves a templated version of a specified file,
// this is utilized to pass information between the backend and frontend
// and generate a nonce to support a restrictive CSP for the styles the
// frontend injects at runtime.
//
//nolint:gocyclo
func ServeTemplatedFile(t templates.Template, opts *TemplatedFileOptions) middlewares.RequestHandler {
	ext := path.Ext(t.Name())

	return func(ctx *middlewares.AutheliaCtx) {
		if !isTemplateRootURLValid(ctx) {
			return
		}

		var err error

		lang := "en"

		if c := ctx.Request.Header.Cookie("language"); c != nil {
			if reValidLanguageCodes.MatchString(string(c)) {
				lang = string(c)
			}
		}

		logoOverride := strFalse

		if opts.AssetPath != "" {
			if _, err = os.Stat(filepath.Join(opts.AssetPath, fileLogo)); err == nil {
				logoOverride = strTrue
			}
		}

		middlewares.SetBaseSecurityHeaders(ctx.RequestCtx)

		// The document is rendered per request with a unique CSP nonce so a stored copy must never be reused.
		ctx.Response.Header.Set(fasthttp.HeaderCacheControl, middlewares.HeaderCacheControlNotStore)

		switch ext {
		case utils.ExtHTML:
			ctx.SetContentTypeTextHTML()
		case utils.ExtJSON:
			ctx.SetContentTypeApplicationJSON()
		default:
			ctx.SetContentTypeTextPlain()
		}

		nonce := ctx.Providers.Random.StringCustom(32, random.CharSetAlphaNumeric)
		oidcClientLogoURIs := resolveOIDCConsentLogoURI(ctx)
		oidcFrontChannelLogoutURIs := resolveOIDCFrontChannelLogoutFrameSources(ctx)

		switch {
		case ctx.Configuration.Server.Headers.CSPTemplate != "":
			ctx.Response.Header.Add(fasthttp.HeaderContentSecurityPolicy, expandCSPTemplate(string(ctx.Configuration.Server.Headers.CSPTemplate), nonce, oidcClientLogoURIs, oidcFrontChannelLogoutURIs))
		case utils.Dev:
			ctx.Response.Header.Add(fasthttp.HeaderContentSecurityPolicy, expandCSPTemplate(tmplCSPDevelopment, nonce, oidcClientLogoURIs, oidcFrontChannelLogoutURIs))
		default:
			ctx.Response.Header.Add(fasthttp.HeaderContentSecurityPolicy, expandCSPTemplate(tmplCSPDefault, nonce, oidcClientLogoURIs, oidcFrontChannelLogoutURIs))
		}

		var (
			rememberMe             string
			csrfCookieName         string
			federationLogin        string
			federationUpstreamHost string
			baseURL                string
			domain                 string
			provider               session.Strategy
			origin                 *url.URL
		)

		baseURL = ctx.TemplateRootURL().String()

		if provider, err = ctx.GetSessionProvider(); err == nil {
			cfg := provider.GetConfig()
			domain = cfg.Domain
			rememberMe = strconv.FormatBool(!cfg.DisableRememberMe)
			csrfCookieName = session.CSRFCookieName(cfg.Name)

			if cfg.Federation != nil && cfg.Federation.Enabled && cfg.Federation.UpstreamAutheliaURL != nil {
				federationLogin = strTrue
				federationUpstreamHost = cfg.Federation.UpstreamAutheliaURL.Host
			} else {
				federationLogin = strFalse
			}
		}

		origin, err = ctx.GetOrigin()

		passkeyLogin := strconv.FormatBool(err == nil && ctx.Configuration.WebAuthn.EnablePasskeyLogin && webauthn.IsOriginAvailable(ctx.Configuration.WebAuthn, origin))

		data := &bytes.Buffer{}

		common := opts.CommonData(
			ctx.BasePath(), baseURL, domain, nonce, lang, logoOverride, rememberMe, passkeyLogin, csrfCookieName,
			federationLogin, federationUpstreamHost,
		)

		common.LogoutConfirm = strconv.FormatBool(isLogoutConfirmRequired(ctx))

		if err = t.Execute(data, common); err != nil {
			ctx.Error(errMessageServerGeneric, fasthttp.StatusServiceUnavailable)
			ctx.Logger.WithError(err).Errorf("Error occurred rendering template")

			return
		}

		switch {
		case ctx.IsHead():
			ctx.Response.ResetBody()
			ctx.Response.SkipBody = true
			ctx.Response.Header.Set(fasthttp.HeaderContentLength, strconv.Itoa(data.Len()))
		default:
			if _, err = data.WriteTo(ctx.Response.BodyWriter()); err != nil {
				ctx.GetLogger().WithError(err).Error("Error occurred writing response body")
				ctx.Error(errMessageServerGeneric, fasthttp.StatusServiceUnavailable)

				return
			}
		}
	}
}

// ServeTemplatedOpenAPI serves templated OpenAPI related files.
func ServeTemplatedOpenAPI(t templates.Template, opts *TemplatedFileOptions) middlewares.RequestHandler {
	ext := path.Ext(t.Name())

	return func(ctx *middlewares.AutheliaCtx) {
		if !isTemplateRootURLValid(ctx) {
			return
		}

		var nonce string

		switch ext {
		case utils.ExtHTML:
			ctx.Response.Header.Set(fasthttp.HeaderCacheControl, middlewares.HeaderCacheControlNotStore)

			nonce = ctx.Providers.Random.StringCustom(32, random.CharSetAlphaNumeric)
			ctx.Response.Header.Del(fasthttp.HeaderContentSecurityPolicy)
			ctx.Response.Header.Add(fasthttp.HeaderContentSecurityPolicy, fmt.Sprintf(tmplCSPSwagger, nonce))
			ctx.SetContentTypeTextHTML()
		case utils.ExtYAML, utils.ExtYML:
			ctx.SetContentTypeApplicationYAML()
		default:
			ctx.SetContentTypeTextPlain()
		}

		var (
			baseURL  string
			domain   string
			cookie   string
			provider session.Strategy
			err      error
		)

		baseURL = ctx.TemplateRootURL().String()

		if provider, err = ctx.GetSessionProvider(); err == nil {
			config := provider.GetConfig()

			domain, cookie = config.Domain, config.Name
		}

		data := &bytes.Buffer{}
		if err = t.Execute(data, opts.OpenAPIData(ctx.BasePath(), baseURL, domain, cookie, nonce)); err != nil {
			ctx.Error(errMessageServerGeneric, fasthttp.StatusServiceUnavailable)
			ctx.Logger.WithError(err).Errorf("Error occurred rendering template")

			return
		}

		switch {
		case ctx.IsHead():
			ctx.Response.ResetBody()
			ctx.Response.SkipBody = true
			ctx.Response.Header.Set(fasthttp.HeaderContentLength, strconv.Itoa(data.Len()))
		default:
			if _, err = data.WriteTo(ctx.Response.BodyWriter()); err != nil {
				ctx.Error(errMessageServerGeneric, fasthttp.StatusServiceUnavailable)
				ctx.Logger.WithError(err).Errorf("Error occurred writing body")

				return
			}
		}
	}
}

// ETagRootURL dynamically matches the If-None-Match header and adds the ETag header.
func ETagRootURL(next middlewares.RequestHandler) middlewares.RequestHandler {
	return func(ctx *middlewares.AutheliaCtx) {
		head := ctx.IsHead()

		if head {
			ctx.Request.Header.SetMethod(fasthttp.MethodGet)
		}

		next(ctx)

		if head {
			ctx.Request.Header.SetMethod(fasthttp.MethodHead)
		}

		if ctx.Response.StatusCode() != fasthttp.StatusOK {
			return
		}

		etag := generateEtag(ctx.Response.Body())

		ctx.Response.Header.SetBytesKV(headerETag, etag)
		ctx.Response.Header.SetBytesKV(headerCacheControl, headerValueCacheControlETaggedAssets)

		switch {
		case bytes.Equal(etag, ctx.Request.Header.PeekBytes(headerIfNoneMatch)):
			ctx.Response.ResetBody()
			ctx.SetStatusCode(fasthttp.StatusNotModified)
		case head:
			length := len(ctx.Response.Body())

			ctx.Response.ResetBody()
			ctx.Response.SkipBody = true
			ctx.Response.Header.Set(fasthttp.HeaderContentLength, strconv.Itoa(length))
		}
	}
}

func isTemplateRootURLValid(ctx *middlewares.AutheliaCtx) bool {
	if ctx.IsTemplateRootURLValid() {
		return true
	}

	ctx.Logger.Errorf("Error occurred rendering template: the request has an invalid scheme %q or host %q, which usually means the proxy forwards a client supplied X-Forwarded-Proto or X-Forwarded-Host header", ctx.XForwardedProto(), ctx.GetXForwardedHost())
	ctx.ReplyBadRequest()

	return false
}

// NewTemplatedFileOptions returns a new *TemplatedFileOptions.
func NewTemplatedFileOptions(config *schema.Configuration) (opts *TemplatedFileOptions) {
	opts = &TemplatedFileOptions{
		AssetPath:                    config.Server.AssetPath,
		CSRFCookieName:               session.CSRFCookieName(config.Session.Name),
		SessionName:                  config.Session.Name,
		DuoSelfEnrollment:            strFalse,
		PasskeyLogin:                 strconv.FormatBool(config.WebAuthn.EnablePasskeyLogin),
		ExternalIdentityLogin:        strconv.FormatBool(config.AuthenticationBackend.IdentityProviders != nil && len(config.AuthenticationBackend.IdentityProviders.Clients) != 0),
		FederationLogin:              strFalse,
		FederationUpstreamHost:       "",
		RememberMe:                   strconv.FormatBool(!config.Session.DisableRememberMe),
		ResetPassword:                strconv.FormatBool(!config.AuthenticationBackend.PasswordReset.Disable),
		ResetPasswordCustomURL:       config.AuthenticationBackend.PasswordReset.CustomURL.String(),
		TOTPAppAppleStore:            totpAppStoreLink(config.TOTP.Apps.AppleStore),
		TOTPAppGooglePlay:            totpAppStoreLink(config.TOTP.Apps.GooglePlay),
		RegistrationURL:              config.AuthenticationBackend.Registration.CustomURL.String(),
		PasswordChange:               strconv.FormatBool(!config.AuthenticationBackend.PasswordChange.Disable),
		PrivacyPolicyURL:             "",
		PrivacyPolicyAccept:          strFalse,
		Session:                      "",
		Theme:                        config.Theme,
		EndpointsPasswordResetStart:  middlewares.IsPasswordResetSelfServiceEnabled(config),
		EndpointsPasswordResetFinish: middlewares.IsPasswordResetSelfServiceEnabled(config) || middlewares.IsPasswordResetAdminEnabled(config),
		EndpointsPasswordChange:      !config.AuthenticationBackend.PasswordChange.Disable,
		EndpointsWebAuthn:            !config.WebAuthn.Disable,
		EndpointsPasskeys:            !config.WebAuthn.Disable && config.WebAuthn.EnablePasskeyLogin,
		EndpointsTOTP:                !config.TOTP.Disable,
		EndpointsDuo:                 !config.DuoAPI.Disable,
		EndpointsRecoveryCodes:       !config.RecoveryCodes.Disable,
		EndpointsOpenIDConnect:       config.IdentityProviders.OIDC != nil,
		EndpointsOpenIDConnectDPoP:   config.IdentityProviders.OIDC != nil && config.IdentityProviders.OIDC.DPoP.Enabled,
		EndpointsHealthVerbose:       config.Server.Endpoints.Health.Verbose,
		EndpointsAuthz:               config.Server.Endpoints.Authz,
	}

	if config.PrivacyPolicy.Enabled {
		opts.PrivacyPolicyURL = config.PrivacyPolicy.PolicyURL.String()
		opts.PrivacyPolicyAccept = strconv.FormatBool(config.PrivacyPolicy.RequireUserAcceptance)
	}

	if !config.DuoAPI.Disable {
		opts.DuoSelfEnrollment = strconv.FormatBool(config.DuoAPI.EnableSelfEnrollment)
	}

	return opts
}

// totpAppStoreLink returns the store listing link, or an empty value when the store is disabled.
func totpAppStoreLink(store schema.TOTPAppsStore) string {
	if store.Disable {
		return ""
	}

	return store.URL.String()
}

// TemplatedFileOptions is a struct which is used for many templated files.
type TemplatedFileOptions struct {
	AssetPath              string
	CSRFCookieName         string
	DuoSelfEnrollment      string
	PasskeyLogin           string
	ExternalIdentityLogin  string
	FederationLogin        string
	FederationUpstreamHost string
	RememberMe             string
	ResetPassword          string
	ResetPasswordCustomURL string
	TOTPAppAppleStore      string
	TOTPAppGooglePlay      string
	RegistrationURL        string
	PasswordChange         string
	PrivacyPolicyURL       string
	PrivacyPolicyAccept    string
	Session                string
	SessionName            string
	Theme                  string

	EndpointsPasswordResetStart  bool
	EndpointsPasswordResetFinish bool
	EndpointsPasswordChange      bool
	EndpointsWebAuthn            bool
	EndpointsPasskeys            bool
	EndpointsTOTP                bool
	EndpointsDuo                 bool
	EndpointsRecoveryCodes       bool
	EndpointsOpenIDConnect       bool
	EndpointsOpenIDConnectDPoP   bool
	EndpointsHealthVerbose       bool

	EndpointsAuthz map[string]schema.ServerEndpointsAuthz
}

// isLogoutConfirmRequired returns true if the request is for the logout page and another site caused it, in which case
// the user must confirm the logout as otherwise any site could sign them out. An application on the same site as the
// portal, such as one protected by it, isn't another site. A browser which doesn't send the header isn't asked to
// confirm as there is no way to determine what caused the request.
func isLogoutConfirmRequired(ctx *middlewares.AutheliaCtx) bool {
	return isOIDCLogoutPath(string(ctx.Path())) && bytes.EqualFold(ctx.Request.Header.PeekBytes(headerSecFetchSite), headerValueSecFetchSiteCrossSite)
}

// CommonData returns a TemplatedFileCommonData with the dynamic options. The rememberMe, passkeyLogin,
// csrfCookieName, federationLogin, and federationUpstreamHost values override the static options when they're not
// empty, i.e. when the request resolved to a session cookie domain.
func (options *TemplatedFileOptions) CommonData(
	base, baseURL, domain, nonce, language, logoOverride, rememberMe, passkeyLogin, csrfCookieName, federationLogin,
	federationUpstreamHost string,
) TemplatedFileCommonData {
	data := TemplatedFileCommonData{
		Base:                   base,
		BaseURL:                baseURL,
		Domain:                 domain,
		CSPNonce:               nonce,
		Language:               language,
		LogoOverride:           logoOverride,
		CSRFCookieName:         options.CSRFCookieName,
		DuoSelfEnrollment:      options.DuoSelfEnrollment,
		PasskeyLogin:           options.PasskeyLogin,
		ExternalIdentityLogin:  options.ExternalIdentityLogin,
		FederationLogin:        options.FederationLogin,
		FederationUpstreamHost: options.FederationUpstreamHost,
		RememberMe:             options.RememberMe,
		ResetPassword:          options.ResetPassword,
		ResetPasswordCustomURL: options.ResetPasswordCustomURL,
		TOTPAppAppleStore:      options.TOTPAppAppleStore,
		TOTPAppGooglePlay:      options.TOTPAppGooglePlay,
		RegistrationURL:        options.RegistrationURL,
		PrivacyPolicyURL:       options.PrivacyPolicyURL,
		PrivacyPolicyAccept:    options.PrivacyPolicyAccept,
		Session:                options.Session,
		Theme:                  options.Theme,
	}

	if rememberMe != "" {
		data.RememberMe = rememberMe
	}

	if passkeyLogin != "" {
		data.PasskeyLogin = passkeyLogin
	}

	if csrfCookieName != "" {
		data.CSRFCookieName = csrfCookieName
	}

	if federationLogin != "" {
		data.FederationLogin = federationLogin
	}

	if federationUpstreamHost != "" {
		data.FederationUpstreamHost = federationUpstreamHost
	}

	return data
}

// OpenAPIData returns a TemplatedFileOpenAPIData with the dynamic options. The cookie is the name of the session cookie
// for the domain of the request, and the configured session cookie name is used when it's empty, falling back to the
// default session cookie name.
func (options *TemplatedFileOptions) OpenAPIData(base, baseURL, domain, cookie, nonce string) TemplatedFileOpenAPIData {
	if cookie == "" {
		cookie = options.SessionName
	}

	if cookie == "" {
		cookie = schema.DefaultSessionConfiguration.Name
	}

	return TemplatedFileOpenAPIData{
		Base:                base,
		BaseURL:             baseURL,
		Domain:              domain,
		CSPNonce:            nonce,
		Session:             session.SessionCookieName(cookie),
		SessionAuthz:        session.AuthzCookieName(cookie),
		SessionBinding:      session.UserAgentBindingCookieName(cookie),
		CSRFCookieName:      session.CSRFCookieName(cookie),
		PasswordResetStart:  options.EndpointsPasswordResetStart,
		PasswordResetFinish: options.EndpointsPasswordResetFinish,
		PasswordChange:      options.EndpointsPasswordChange,
		WebAuthn:            options.EndpointsWebAuthn,
		Passkeys:            options.EndpointsPasskeys,
		TOTP:                options.EndpointsTOTP,
		Duo:                 options.EndpointsDuo,
		RecoveryCodes:       options.EndpointsRecoveryCodes,
		OpenIDConnect:       options.EndpointsOpenIDConnect,
		DPoP:                options.EndpointsOpenIDConnectDPoP,
		HealthVerbose:       options.EndpointsHealthVerbose,
		EndpointsAuthz:      options.EndpointsAuthz,
	}
}

// TemplatedFileCommonData is a struct which is used for many templated files.
type TemplatedFileCommonData struct {
	Base                   string
	BaseURL                string
	Domain                 string
	CSPNonce               string
	Language               string
	LogoOverride           string
	LogoutConfirm          string
	CSRFCookieName         string
	DuoSelfEnrollment      string
	PasskeyLogin           string
	ExternalIdentityLogin  string
	FederationLogin        string
	FederationUpstreamHost string
	RememberMe             string
	ResetPassword          string
	ResetPasswordCustomURL string
	TOTPAppAppleStore      string
	TOTPAppGooglePlay      string
	RegistrationURL        string
	PrivacyPolicyURL       string
	PrivacyPolicyAccept    string
	Session                string
	Theme                  string
}

// TemplatedFileOpenAPIData is a struct which is used for the OpenAPI spec file.
type TemplatedFileOpenAPIData struct {
	Base                string
	BaseURL             string
	Domain              string
	CSPNonce            string
	Session             string
	SessionAuthz        string
	SessionBinding      string
	CSRFCookieName      string
	PasswordResetStart  bool
	PasswordResetFinish bool
	PasswordChange      bool
	WebAuthn            bool
	Passkeys            bool
	TOTP                bool
	Duo                 bool
	RecoveryCodes       bool
	OpenIDConnect       bool
	DPoP                bool
	HealthVerbose       bool

	EndpointsAuthz map[string]schema.ServerEndpointsAuthz
}
