// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/asaskevich/govalidator/v12"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
	"github.com/authelia/authelia/v4/internal/webauthn"
)

// NewRequestLogger create a new request logger for the given request.
func NewRequestLogger(ctx *fasthttp.RequestCtx) (entry *logrus.Entry) {
	fields := logrus.Fields{
		logging.FieldMethod:   string(ctx.Method()),
		logging.FieldRemoteIP: RequestCtxRemoteIP(ctx).String(),
		logging.FieldPath:     string(ctx.Path()),
	}

	if uri, ok := ctx.UserValue(UserValueKeyRawURI).(string); ok {
		// The query is not included as it may have secrets or personal information, such as an authorization code.
		fields[logging.FieldPathRaw], _, _ = strings.Cut(uri, "?")
	}

	return logging.Logger().WithFields(fields)
}

// NewAutheliaCtx instantiate an AutheliaCtx out of a RequestCtx.
func NewAutheliaCtx(requestCTX *fasthttp.RequestCtx, configuration schema.Configuration, providers Providers) (ctx *AutheliaCtx) {
	ctx = new(AutheliaCtx)
	ctx.RequestCtx = requestCTX
	ctx.Providers = providers
	ctx.Configuration = configuration
	ctx.Logger = NewRequestLogger(ctx.RequestCtx)

	return ctx
}

// ConfiguredSecondFactorMethods returns the 2FA methods which are enabled by the configuration regardless of the origin
// of the request. A user's preferred method applies to every origin, so it's chosen and validated against these.
func (ctx *AutheliaCtx) ConfiguredSecondFactorMethods() (methods []string) {
	return ctx.secondFactorMethods(!ctx.Configuration.WebAuthn.Disable)
}

// AvailableSecondFactorMethods returns the 2FA methods which are usable from the origin of the request. These only
// differ from the ConfiguredSecondFactorMethods when WebAuthn relying parties are configured and the origin of the
// request doesn't belong to any of them.
func (ctx *AutheliaCtx) AvailableSecondFactorMethods() (methods []string) {
	origin, err := ctx.GetOrigin()

	return ctx.secondFactorMethods(err == nil && webauthn.IsOriginAvailable(ctx.Configuration.WebAuthn, origin))
}

func (ctx *AutheliaCtx) secondFactorMethods(webauthnAvailable bool) (methods []string) {
	methods = make([]string, 0, 3)

	if !ctx.Configuration.TOTP.Disable {
		methods = append(methods, model.SecondFactorMethodTOTP)
	}

	if webauthnAvailable {
		methods = append(methods, model.SecondFactorMethodWebAuthn)
	}

	if !ctx.Configuration.DuoAPI.Disable {
		methods = append(methods, model.SecondFactorMethodDuo)
	}

	return methods
}

// SetJSONError sets the body of the response to an JSON error KO message.
func (ctx *AutheliaCtx) SetJSONError(message ErrorMessage) {
	ctx.setJSONMessage("KO", message)
}

// SetJSONWarning sets the body of the response to a JSON OK message which carries a warning code for an operation that
// completed but left follow up work incomplete.
func (ctx *AutheliaCtx) SetJSONWarning(message ErrorMessage) {
	ctx.setJSONMessage("OK", message)
}

func (ctx *AutheliaCtx) setJSONMessage(status string, message ErrorMessage) {
	if err := ctx.ReplyJSON(ErrorResponse{Status: status, Code: message.Code, Message: message.Message}, 0); err != nil {
		ctx.Logger.Error(err)
	}
}

// ReplyStatusCode resets a response and replies with the given status code and relevant message.
func (ctx *AutheliaCtx) ReplyStatusCode(statusCode int) {
	ctx.Response.Reset()
	ctx.SetStatusCode(statusCode)
	ctx.SetContentTypeTextPlain()
	ctx.SetBodyString(fmt.Sprintf("%d %s", statusCode, fasthttp.StatusMessage(statusCode)))
}

// ReplyJSON writes a JSON response. A nil slice is written as an empty array, a nil map is written as null, and the names
// of a map are written in order. Invalid UTF-8 is replaced rather than being an error, as a single value from a user
// directory should not prevent a response. The options are applied after these and can be used to adjust them for a
// response.
func (ctx *AutheliaCtx) ReplyJSON(data any, statusCode int, opts ...jsonv2.Options) (err error) {
	var (
		body []byte
	)

	if body, err = jsonv2.Marshal(data,
		jsonv2.Deterministic(true),
		jsonv2.FormatNilMapAsNull(true),
		jsontext.AllowInvalidUTF8(true),
		jsonv2.JoinOptions(opts...),
	); err != nil {
		return fmt.Errorf("unable to marshal JSON body: %w", err)
	}

	if statusCode > 0 {
		ctx.SetStatusCode(statusCode)
	}

	ctx.SetContentTypeApplicationJSON()
	ctx.SetBody(body)

	return nil
}

// ReplyUnauthorized response sent when user is unauthorized.
func (ctx *AutheliaCtx) ReplyUnauthorized() {
	ctx.ReplyStatusCode(fasthttp.StatusUnauthorized)
}

// ReplyForbidden response sent when access is forbidden to user.
func (ctx *AutheliaCtx) ReplyForbidden() {
	ctx.ReplyStatusCode(fasthttp.StatusForbidden)
}

// ReplyBadRequest response sent when bad request has been sent.
func (ctx *AutheliaCtx) ReplyBadRequest() {
	ctx.ReplyStatusCode(fasthttp.StatusBadRequest)
}

// XForwardedMethod returns the content of the X-Forwarded-Method header.
func (ctx *AutheliaCtx) XForwardedMethod() (method []byte) {
	return ctx.Request.Header.PeekBytes(headerXForwardedMethod)
}

// XForwardedProto returns the content of the X-Forwarded-Proto header.
func (ctx *AutheliaCtx) XForwardedProto() (proto []byte) {
	return getXForwardedProto(ctx.RequestCtx)
}

func getXForwardedProto(ctx *fasthttp.RequestCtx) (proto []byte) {
	proto = ctx.Request.Header.PeekBytes(headerXForwardedProto)

	if len(proto) == 0 {
		if ctx.IsTLS() {
			return protoHTTPS
		}

		return protoHTTP
	}

	return proto
}

// XForwardedHost returns the content of the X-Forwarded-Host header.
func (ctx *AutheliaCtx) XForwardedHost() (host []byte) {
	return ctx.Request.Header.PeekBytes(headerXForwardedHost)
}

// GetXForwardedHost returns the content of the X-Forwarded-Host header falling back to the Host header.
func (ctx *AutheliaCtx) GetXForwardedHost() (host []byte) {
	return getXForwardedHost(ctx.RequestCtx)
}

func getXForwardedHost(ctx *fasthttp.RequestCtx) (host []byte) {
	host = ctx.Request.Header.PeekBytes(headerXForwardedHost)

	if len(host) == 0 {
		return ctx.Host()
	}

	return host
}

// XForwardedURI returns the content of the X-Forwarded-URI header.
func (ctx *AutheliaCtx) XForwardedURI() (uri []byte) {
	return ctx.Request.Header.PeekBytes(headerXForwardedURI)
}

// GetXForwardedURI returns the content of the X-Forwarded-URI header, falling back to the start-line request path.
func (ctx *AutheliaCtx) GetXForwardedURI() (uri []byte) {
	uri = ctx.XForwardedURI()

	if len(uri) == 0 {
		return ctx.RequestURI()
	}

	return uri
}

// XOriginalMethod returns the content of the X-Original-Method header.
func (ctx *AutheliaCtx) XOriginalMethod() (method []byte) {
	return ctx.Request.Header.PeekBytes(headerXOriginalMethod)
}

// XOriginalURL returns the content of the X-Original-URL header.
func (ctx *AutheliaCtx) XOriginalURL() (uri []byte) {
	return ctx.Request.Header.PeekBytes(headerXOriginalURL)
}

// XAutheliaURL returns the content of the X-Authelia-URL header which is used to communicate the location of the
// portal when using proxies like Envoy.
func (ctx *AutheliaCtx) XAutheliaURL() []byte {
	return ctx.Request.Header.PeekBytes(headerXAutheliaURL)
}

// QueryArgRedirect returns the content of the 'rd' query argument.
func (ctx *AutheliaCtx) QueryArgRedirect() []byte {
	return ctx.QueryArgs().PeekBytes(qryArgRedirect)
}

// QueryArgAutheliaURL returns the content of the 'authelia_url' query argument.
func (ctx *AutheliaCtx) QueryArgAutheliaURL() []byte {
	return ctx.QueryArgs().PeekBytes(qryArgAutheliaURL)
}

// AuthzPath returns the 'authz_path' value including the query string if one is present.
func (ctx *AutheliaCtx) AuthzPath() (uri []byte) {
	uv := ctx.UserValue(UserValueRouterKeyExtAuthzPath)
	if uv == nil {
		return nil
	}

	if query := ctx.URI().QueryString(); len(query) != 0 {
		return utils.BytesJoin([]byte(uv.(string)), []byte("?"), query)
	}

	return []byte(uv.(string))
}

// BasePath returns the base_url as per the path visited by the client.
func (ctx *AutheliaCtx) BasePath() string {
	if baseURL := ctx.UserValue(UserValueKeyBaseURL); baseURL != nil {
		return baseURL.(string)
	}

	return ""
}

// BasePathSlash is the same as BasePath but returns a final slash as well.
func (ctx *AutheliaCtx) BasePathSlash() string {
	if baseURL := ctx.UserValue(UserValueKeyBaseURL); baseURL != nil {
		if value := baseURL.(string); value[len(value)-1] == '/' {
			return value
		} else {
			return value + strSlash
		}
	}

	return strSlash
}

// TemplateRootURL is the same as RootURL but includes a final slash as well. When [AutheliaCtx.IsTemplateRootURLValid]
// is false it returns a relative URL with only the path, so neither the scheme nor the host reach the output.
func (ctx *AutheliaCtx) TemplateRootURL() (issuerURL *url.URL) {
	if !ctx.IsTemplateRootURLValid() {
		return &url.URL{Path: ctx.BasePathSlash()}
	}

	return &url.URL{
		Scheme: string(ctx.XForwardedProto()),
		Host:   string(ctx.GetXForwardedHost()),
		Path:   ctx.BasePathSlash(),
	}
}

// IsTemplateRootURLValid returns true if the scheme from [AutheliaCtx.XForwardedProto] is http or https and the host
// from [AutheliaCtx.GetXForwardedHost] is valid per [utils.IsHostHeaderValid].
func (ctx *AutheliaCtx) IsTemplateRootURLValid() bool {
	switch strings.ToLower(string(ctx.XForwardedProto())) {
	case strProtoHTTP, strProtoHTTPS:
		return utils.IsHostHeaderValid(string(ctx.GetXForwardedHost()))
	default:
		return false
	}
}

// GetCookieDomainFromTargetURI returns the session provider for the targetURI domain.
func (ctx *AutheliaCtx) GetCookieDomainFromTargetURI(targetURI *url.URL) string {
	if targetURI == nil {
		return ""
	}

	hostname := targetURI.Hostname()

	if !utils.IsHostnameValid(hostname) {
		ctx.Logger.Debugf("Target URL hostname '%s' is not a valid hostname", hostname)

		return ""
	}

	for _, domain := range ctx.Configuration.Session.Cookies {
		if utils.HasDomainSuffix(hostname, domain.Domain) {
			return domain.Domain
		}
	}

	return ""
}

// GetCookieConfigFromAutheliaURL returns the session cookie configuration which matches the given Authelia URL.
func (ctx *AutheliaCtx) GetCookieConfigFromAutheliaURL(autheliaURL *url.URL) (cookie schema.SessionCookie) {
	if len(ctx.Configuration.Session.Cookies) == 1 && ctx.Configuration.Session.Cookies[0].AutheliaURL == nil {
		return ctx.Configuration.Session.Cookies[0]
	}

	for _, cookie = range ctx.Configuration.Session.Cookies {
		if cookie.AutheliaURL == nil {
			continue
		}

		if autheliaURL.Host == cookie.AutheliaURL.Host {
			return cookie
		}
	}

	return schema.SessionCookie{}
}

// IsSafeRedirectionTargetURI returns true if the targetURI is secure, has a valid hostname, and is within the scope of
// a cookie domain.
func (ctx *AutheliaCtx) IsSafeRedirectionTargetURI(targetURI *url.URL) bool {
	if targetURI == nil {
		return false
	}

	if !utils.IsURISecure(targetURI) {
		return false
	}

	return ctx.GetCookieDomainFromTargetURI(targetURI) != ""
}

// GetCookieDomain returns the cookie domain for the current request.
func (ctx *AutheliaCtx) GetCookieDomain() (domain string, err error) {
	var targetURI *url.URL

	if targetURI, err = ctx.GetXOriginalURLOrXForwardedURL(); err != nil {
		return "", fmt.Errorf("unable to retrieve cookie domain: %s", err)
	}

	return ctx.GetCookieDomainFromTargetURI(targetURI), nil
}

// GetSessionProviderByTargetURI returns the session provider for the Request's domain.
func (ctx *AutheliaCtx) GetSessionProviderByTargetURI(targetURL *url.URL) (provider session.Strategy, err error) {
	domain := ctx.GetCookieDomainFromTargetURI(targetURL)

	if domain == "" {
		return nil, fmt.Errorf("unable to retrieve session cookie domain provider: no configured session cookie domain matches the url '%s'", targetURL.Redacted())
	}

	return ctx.GetCookieDomainSessionProvider(domain)
}

// GetSessionManagerByTargetURI returns the session manager for the request's domain.
func (ctx *AutheliaCtx) GetSessionManagerByTargetURI(targetURL *url.URL) (provider session.Manager, err error) {
	base, err := ctx.GetSessionProviderByTargetURI(targetURL)
	if err != nil {
		return nil, err
	}

	return session.NewEncapsulatedSession(base, ctx), nil
}

// GetAuthzSessionManagerByTargetURI returns the authz session manager for the target URL, which resolves the session
// from the authz cookie alone and can only update its activity or destroy it.
func (ctx *AutheliaCtx) GetAuthzSessionManagerByTargetURI(targetURL *url.URL) (manager session.AuthzManager, err error) {
	base, err := ctx.GetSessionProviderByTargetURI(targetURL)
	if err != nil {
		return nil, err
	}

	return session.NewEncapsulatedAuthzSession(base.Authz(), ctx), nil
}

// GetSessionProvider returns the session provider for the Request's domain.
func (ctx *AutheliaCtx) GetSessionProvider() (provider session.Strategy, err error) {
	if ctx.session == nil {
		var targetURI *url.URL

		if targetURI, err = ctx.GetXOriginalURLOrXForwardedURL(); err != nil {
			return nil, fmt.Errorf("unable to retrieve session cookie domain: %w", err)
		}

		if ctx.session, err = ctx.GetSessionProviderByTargetURI(targetURI); err != nil {
			return nil, err
		}
	}

	return ctx.session, nil
}

// NewSession returns a new user session.
func (ctx *AutheliaCtx) NewSession() (userSession session.UserSession) {
	if provider, err := ctx.GetSessionProvider(); err != nil {
		return session.NewDefaultUserSession()
	} else {
		return provider.NewDefault()
	}
}

// GetSessionConfig returns the session configuration.
func (ctx *AutheliaCtx) GetSessionConfig() (config schema.SessionCookie) {
	if provider, err := ctx.GetSessionProvider(); err != nil {
		return config
	} else {
		return provider.GetConfig()
	}
}

// GetCookieDomainSessionProvider returns the session provider for the provided domain.
func (ctx *AutheliaCtx) GetCookieDomainSessionProvider(domain string) (provider session.Strategy, err error) {
	if domain == "" {
		return nil, fmt.Errorf("unable to retrieve session cookie domain provider: no configured session cookie domain matches the domain '%s'", domain)
	}

	if ctx.Providers.Session == nil {
		return nil, fmt.Errorf("unable to retrieve session cookie domain provider: no session provider is configured")
	}

	return ctx.Providers.Session.GetStrategy(domain)
}

// GetSession returns the user session provided the cookie provider could be discovered. It is recommended to get the
// provider itself if you also need to update or destroy sessions.
func (ctx *AutheliaCtx) GetSession() (userSession session.UserSession, err error) {
	var (
		provider session.Strategy
		current  *session.UserSession
	)

	if provider, err = ctx.GetSessionProvider(); err != nil {
		return userSession, err
	}

	if current, err = provider.Get(ctx); err != nil {
		if errors.Is(err, session.ErrRepositoryGet) {
			return userSession, err
		}

		ctx.Logger.WithError(err).Error("Unable to retrieve user session")

		return provider.NewDefault(), nil
	}

	return *current, nil
}

// SaveSession saves the content of the session.
func (ctx *AutheliaCtx) SaveSession(userSession *session.UserSession) (err error) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		return fmt.Errorf("unable to save user session: %s", err)
	}

	return provider.Save(ctx, userSession)
}

// RegenerateSession regenerates a user session.
func (ctx *AutheliaCtx) RegenerateSession() (err error) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		return fmt.Errorf("unable to regenerate user session: %s", err)
	}

	return provider.Regenerate(ctx)
}

// DestroySession destroys a user session.
func (ctx *AutheliaCtx) DestroySession() (err error) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		return fmt.Errorf("unable to destroy user session: %s", err)
	}

	return provider.Destroy(ctx)
}

// GetUserAgentState returns the OP User Agent state of OpenID Connect Session Management 1.0 for the request, and false
// when there is none.
func (ctx *AutheliaCtx) GetUserAgentState() (state string, ok bool) {
	provider, err := ctx.GetSessionProvider()
	if err != nil {
		return "", false
	}

	return provider.UserAgentState(ctx)
}

// GetDefaultRedirectionURL retrieves the default redirection URL for the request.
func (ctx *AutheliaCtx) GetDefaultRedirectionURL() *url.URL {
	if provider, err := ctx.GetSessionProvider(); err == nil {
		return provider.GetConfig().DefaultRedirectionURL
	}

	return nil
}

// ReplyOK is a helper method to reply ok.
func (ctx *AutheliaCtx) ReplyOK() {
	ctx.SetContentTypeApplicationJSON()
	ctx.SetBody(okMessageBytes)
}

// ParseBody parse the request body into the type of value, which must be a pointer. A body is rejected if it has duplicate
// names or invalid UTF-8, and a name only matches a field if the case is the same.
func (ctx *AutheliaCtx) ParseBody(value any) (err error) {
	if err = jsonv2.Unmarshal(ctx.PostBody(), value); err != nil {
		return fmt.Errorf("unable to parse body: %w", err)
	}

	if _, err = govalidator.ValidateStruct(value); err != nil {
		return fmt.Errorf("unable to validate body: %w", err)
	}

	return nil
}

// SetContentTypeApplicationJSON sets the Content-Type header to 'application/json; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeApplicationJSON() {
	ctx.SetContentTypeBytes(contentTypeApplicationJSON)
}

// SetContentTypeTextPlain efficiently sets the Content-Type header to 'text/plain; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeTextPlain() {
	ctx.SetContentTypeBytes(contentTypeTextPlain)
}

// SetContentTypeTextHTML efficiently sets the Content-Type header to 'text/html; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeTextHTML() {
	ctx.SetContentTypeBytes(contentTypeTextHTML)
}

// SetContentTypeApplicationYAML efficiently sets the Content-Type header to 'application/yaml; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeApplicationYAML() {
	ctx.SetContentTypeBytes(contentTypeApplicationYAML)
}

// SetJSONBody Set json body.
func (ctx *AutheliaCtx) SetJSONBody(value any) error {
	return ctx.ReplyJSON(OKResponse{Status: "OK", Data: value}, 0)
}

// GetRequestQueryArgValue returns the value of the query argument with the given key.
func (ctx *AutheliaCtx) GetRequestQueryArgValue(key []byte) (value []byte) {
	return ctx.QueryArgs().PeekBytes(key)
}

// GetRequestQueryArgValues returns the values of the query argument with the given key.
func (ctx *AutheliaCtx) GetRequestQueryArgValues(key []byte) (values [][]byte) {
	return ctx.QueryArgs().PeekMultiBytes(key)
}

// GetRequestHeaderValue returns the value of the header with the given key.
func (ctx *AutheliaCtx) GetRequestHeaderValue(key []byte) (value []byte) {
	return ctx.Request.Header.PeekBytes(key)
}

// GetRequestHeaderValues returns every value of the header with the given key. This is distinct from
// GetRequestHeaderValue which only returns the first value, and is necessary for headers where the presence of more
// than one value is itself meaningful.
func (ctx *AutheliaCtx) GetRequestHeaderValues(key []byte) (values [][]byte) {
	return ctx.Request.Header.PeekAll(string(key))
}

// SetResponseHeaderValue sets a response header with the specified key and value.
func (ctx *AutheliaCtx) SetResponseHeaderValue(key []byte, value string) {
	ctx.Response.Header.SetBytesK(key, value)
}

// SetResponseHeaderValueBytes sets a response header with the specified key and value as byte slices.
func (ctx *AutheliaCtx) SetResponseHeaderValueBytes(key, value []byte) {
	ctx.Response.Header.SetBytesKV(key, value)
}

// RemoteIP return the remote IP taking X-Forwarded-For header into account if provided.
func (ctx *AutheliaCtx) RemoteIP() net.IP {
	return RequestCtxRemoteIP(ctx.RequestCtx)
}

// GetXForwardedURL returns the parsed X-Forwarded-Proto, X-Forwarded-Host, and X-Forwarded-URI request header as a
// *[url.URL]. The scheme must be http, https, ws, or wss, and the host must be valid per [utils.IsHostHeaderValid], so
// a host carrying userinfo, a path, a query, a fragment, or markup is rejected rather than parsed.
func (ctx *AutheliaCtx) GetXForwardedURL() (requestURI *url.URL, err error) {
	forwardedProto, forwardedHost, forwardedURI := ctx.XForwardedProto(), ctx.GetXForwardedHost(), ctx.GetXForwardedURI()

	if len(forwardedHost) == 0 {
		return nil, ErrMissingXForwardedHost
	}

	switch strings.ToLower(string(forwardedProto)) {
	case strProtoHTTP, strProtoHTTPS, strProtoWS, strProtoWSS:
		break
	default:
		return nil, fmt.Errorf("%w %q", ErrInvalidXForwardedProto, forwardedProto)
	}

	if !utils.IsHostHeaderValid(string(forwardedHost)) {
		return nil, fmt.Errorf("%w %q", ErrInvalidXForwardedHost, forwardedHost)
	}

	value := utils.BytesJoin(forwardedProto, protoHostSeparator, forwardedHost, forwardedURI)

	if requestURI, err = url.ParseRequestURI(string(value)); err != nil {
		return nil, fmt.Errorf("failed to parse X-Forwarded Headers: %w", err)
	}

	return requestURI, nil
}

// GetXOriginalURL returns the parsed X-OriginalURL request header as a *[url.URL]. The value must be an absolute http,
// https, ws, or wss URL without userinfo whose host is valid per [utils.IsHostHeaderValid].
func (ctx *AutheliaCtx) GetXOriginalURL() (requestURI *url.URL, err error) {
	value := ctx.XOriginalURL()

	if value == nil {
		return nil, ErrMissingXOriginalURL
	}

	if requestURI, err = url.ParseRequestURI(string(value)); err != nil {
		return nil, fmt.Errorf("failed to parse X-Original-URL header: %w", err)
	}

	switch requestURI.Scheme {
	case strProtoHTTP, strProtoHTTPS, strProtoWS, strProtoWSS:
		break
	default:
		return nil, fmt.Errorf("%w %q", ErrInvalidXOriginalURL, value)
	}

	if requestURI.User != nil || requestURI.Host == "" || !utils.IsHostHeaderValid(requestURI.Host) {
		return nil, fmt.Errorf("%w %q", ErrInvalidXOriginalURL, value)
	}

	return requestURI, nil
}

// GetXOriginalURLOrXForwardedURL returns the parsed X-Original-URL request header if it's available or the parsed
// X-Forwarded request headers if not.
func (ctx *AutheliaCtx) GetXOriginalURLOrXForwardedURL() (requestURI *url.URL, err error) {
	requestURI, err = ctx.GetXOriginalURL()

	switch {
	case err == nil:
		return requestURI, nil
	case errors.Is(err, ErrMissingXOriginalURL):
		return ctx.GetXForwardedURL()
	default:
		return requestURI, err
	}
}

// GetOrigin returns the expected origin for requests from this endpoint.
func (ctx *AutheliaCtx) GetOrigin() (origin *url.URL, err error) {
	if origin, err = ctx.GetXForwardedURL(); err != nil {
		return nil, err
	}

	return &url.URL{Scheme: origin.Scheme, Host: origin.Host}, nil
}

// IssuerURL returns the expected Issuer.
func (ctx *AutheliaCtx) IssuerURL() (issuerURL *url.URL, err error) {
	issuerURL = ctx.newIssuerURL(string(ctx.XForwardedProto()), string(ctx.GetXForwardedHost()))

	if len(issuerURL.Host) == 0 {
		return nil, ErrMissingXForwardedHost
	}

	if !utils.IsHostHeaderValid(issuerURL.Host) {
		return nil, fmt.Errorf("%w %q", ErrInvalidXForwardedHost, issuerURL.Host)
	}

	switch issuerURL.Scheme {
	case "":
		return nil, ErrMissingXForwardedProto
	case strProtoHTTPS:
		break
	default:
		return nil, fmt.Errorf("invalid X-Forwarded-Proto header value '%s'", issuerURL.Scheme)
	}

	if alias := ctx.getMTLSEndpointAliasIssuer(issuerURL); alias != nil {
		issuerURL = alias
	}

	cookie := ctx.GetCookieConfigFromAutheliaURL(issuerURL)

	if cookie.Domain == "" {
		return nil, fmt.Errorf("error occurred discovering the issuer: no session cookie configuration matches url '%s'", issuerURL)
	}

	if cookie.AutheliaURL != nil {
		return issuerURL, nil
	} else if !utils.HasURIDomainSuffix(issuerURL, cookie.Domain) {
		return nil, fmt.Errorf("error occurred discovering the issuer: the hostname '%s' does not match the configured domain '%s'", issuerURL.Hostname(), cookie.Domain)
	}

	return issuerURL, nil
}

func (ctx *AutheliaCtx) newIssuerURL(scheme, host string) (issuerURL *url.URL) {
	return &url.URL{
		Scheme: strings.ToLower(scheme),
		Host:   strings.ToLower(host),
		Path:   ctx.BasePath(),
	}
}

func (ctx *AutheliaCtx) getMTLSEndpointAliasIssuer(requestURL *url.URL) (issuerURL *url.URL) {
	if ctx.Configuration.IdentityProviders.OIDC == nil || !ctx.Configuration.IdentityProviders.OIDC.MTLS.Enabled {
		return nil
	}

	for _, alias := range ctx.Configuration.IdentityProviders.OIDC.MTLS.EndpointAliases {
		if alias.URL == nil || alias.Issuer == nil {
			continue
		}

		if strings.EqualFold(alias.URL.Host, requestURL.Host) {
			return ctx.newIssuerURL(alias.Issuer.Scheme, alias.Issuer.Host)
		}
	}

	return nil
}

// IsNavigation returns true if the request is a top-level browser navigation. The Fetch Metadata request headers are
// used when present, otherwise this falls back to the X-Requested-With and Accept headers. Navigations of nested
// browsing contexts such as iframes are not considered top-level navigations.
func (ctx *AutheliaCtx) IsNavigation() (navigation bool) {
	if mode := ctx.Request.Header.PeekBytes(headerSecFetchMode); len(mode) != 0 {
		if !strings.EqualFold(string(mode), headerValueSecFetchModeNavigate) {
			return false
		}

		dest := ctx.Request.Header.PeekBytes(headerSecFetchDest)

		return len(dest) == 0 || strings.EqualFold(string(dest), headerValueSecFetchDestDocument)
	}

	return !ctx.IsXHR() && ctx.AcceptsMIME("text/html")
}

// IsXHR returns true if the request is a XMLHttpRequest.
func (ctx *AutheliaCtx) IsXHR() (xhr bool) {
	if requestedWith := ctx.Request.Header.PeekBytes(headerXRequestedWith); requestedWith != nil && strings.EqualFold(string(requestedWith), headerValueXRequestedWithXHR) {
		return true
	}

	return false
}

// AcceptsMIME takes a mime type and returns true if the request accepts that type or the wildcard type.
func (ctx *AutheliaCtx) AcceptsMIME(mime string) (acceptsMime bool) {
	accepts := strings.Split(string(ctx.Request.Header.PeekBytes(headerAccept)), ",")

	for i, accept := range accepts {
		mimeType := strings.Trim(strings.SplitN(accept, ";", 2)[0], " ")
		if mimeType == mime || (i == 0 && mimeType == "*/*") {
			return true
		}
	}

	return false
}

// SpecialRedirect performs a redirect similar to fasthttp.RequestCtx except it allows statusCode 401 and 403 and
// includes body content in the form of a link to the location if the request method was not head.
func (ctx *AutheliaCtx) SpecialRedirect(uri string, statusCode int) {
	var u []byte

	u, statusCode = ctx.setSpecialRedirect(uri, statusCode)

	ctx.SetContentTypeTextHTML()
	ctx.SetBodyString(fmt.Sprintf(`<a href="%s">%d %s</a>`, utils.StringHTMLEscape(string(u)), statusCode, fasthttp.StatusMessage(statusCode)))
}

// SpecialRedirectNoBody performs a redirect similar to fasthttp.RequestCtx except it allows statusCode 401 and 403 and
// includes no body.
func (ctx *AutheliaCtx) SpecialRedirectNoBody(uri string, statusCode int) {
	_, _ = ctx.setSpecialRedirect(uri, statusCode)
}

func (ctx *AutheliaCtx) setSpecialRedirect(uri string, statusCode int) ([]byte, int) {
	if statusCode < fasthttp.StatusMovedPermanently || (statusCode > fasthttp.StatusSeeOther && statusCode != fasthttp.StatusTemporaryRedirect && statusCode != fasthttp.StatusPermanentRedirect && statusCode != fasthttp.StatusUnauthorized && statusCode != fasthttp.StatusForbidden) {
		statusCode = fasthttp.StatusFound
	}

	ctx.SetStatusCode(statusCode)

	u := fasthttp.AcquireURI()

	ctx.URI().CopyTo(u)
	u.Update(uri)

	raw := u.FullURI()

	ctx.Response.Header.SetBytesKV(headerLocation, raw)

	fasthttp.ReleaseURI(u)

	return raw, statusCode
}

// RecordAuthn records authentication metrics.
func (ctx *AutheliaCtx) RecordAuthn(success, regulated bool, authType string) {
	if ctx.Providers.Metrics == nil {
		return
	}

	ctx.Providers.Metrics.RecordAuthn(success, regulated, authType)
}

// EmitEvent emits an event using the request as the context. It is the one way handlers emit events, and it fulfills
// the interfaces of the packages which cannot reach the providers.
func (ctx *AutheliaCtx) EmitEvent(event *events.Event) {
	ctx.Providers.Events.Emit(ctx, event)
}

// NewNotification returns the notification object of an event for an occurrence which notified a user, recording it
// as suppressed when the notifier is disabled.
func (ctx *AutheliaCtx) NewNotification(err error, title string, recipients []events.Recipient, values *events.NotificationValues) *events.Notification {
	return events.NewNotification(err, ctx.Configuration.Notifier.Disable, title, recipients, values)
}

// GetClock returns the clock. For use with interface fulfillment.
func (ctx *AutheliaCtx) GetClock() (provider clock.Provider) {
	if ctx.Providers.Clock == nil {
		ctx.Providers.Clock = clock.New()
	}

	return ctx.Providers.Clock
}

// GetJWTWithTimeFuncOption returns a jwt.ParserOption that sets the time function to the current clock's Now function.
func (ctx *AutheliaCtx) GetJWTWithTimeFuncOption() (option jwt.ParserOption) {
	return jwt.WithTimeFunc(ctx.GetClock().Now)
}

// GetRandom returns the random provider. For use with interface fulfillment.
func (ctx *AutheliaCtx) GetRandom() (provider random.Provider) {
	if ctx.Providers.Random == nil {
		ctx.Providers.Random = random.New()
	}

	return ctx.Providers.Random
}

// GetLogger returns the logger for this request.
func (ctx *AutheliaCtx) GetLogger() (logger *logrus.Entry) {
	return ctx.Logger
}

// GetConfiguration returns the current configuration.
func (ctx *AutheliaCtx) GetConfiguration() (config *schema.Configuration) {
	copied := ctx.Configuration

	return &copied
}

// GetProviders returns the providers for this context.
func (ctx *AutheliaCtx) GetProviders() (providers Providers) {
	return ctx.Providers
}

// GetUserProvider returns the UserProvider instance used for authentication and user management within the context.
func (ctx *AutheliaCtx) GetUserProvider() authentication.UserProvider {
	return ctx.Providers.UserProvider
}

// GetProviderStorage returns the storage provider associated with the current Authelia context.
func (ctx *AutheliaCtx) GetProviderStorage() storage.Provider {
	return ctx.Providers.StorageProvider
}

// GetProviderUserAttributeResolver returns the UserAttributeResolver provider instance from the Authelia context.
func (ctx *AutheliaCtx) GetProviderUserAttributeResolver() expression.UserAttributeResolver {
	return ctx.Providers.UserAttributeResolver
}

// GetWebAuthnMetaDataProvider returns the WebAuthn Metadata Service provider.
func (ctx *AutheliaCtx) GetWebAuthnMetaDataProvider() webauthn.MetaDataProvider {
	return ctx.Providers.WebAuthnMetaData
}

// GetWebAuthnProvider initializes and returns a WebAuthn provider instance with the configured Relying Party (RP)
// settings.
func (ctx *AutheliaCtx) GetWebAuthnProvider() (w *webauthn.Provider, err error) {
	provider, err := webauthn.NewProvider(ctx)
	if err != nil {
		return nil, err
	}

	ctx.GetLogger().Tracef("Creating new WebAuthn RP instance with ID %s and Origins %s", provider.Config.RPID, strings.Join(provider.Config.RPOrigins, ", "))

	return provider, nil
}

// RecordAuthenticationDuration records the duration of an authentication attempt with the metrics provider.
func (ctx *AutheliaCtx) RecordAuthenticationDuration(success bool, elapsed time.Duration) {
	if ctx.Providers.Metrics != nil {
		ctx.Providers.Metrics.RecordAuthenticationDuration(success, elapsed)
	}
}

// Value is a shaded method of [context.Context] which returns the AutheliaCtx struct if the key is the internal key
// otherwise it returns the shaded value.
func (ctx *AutheliaCtx) Value(key any) any {
	if key == model.CtxKeyAutheliaCtx {
		return ctx
	}

	return ctx.RequestCtx.Value(key)
}

// GetCookie returns the value of the request cookie with the given name.
func (ctx *AutheliaCtx) GetCookie(name string) string {
	return string(ctx.Request.Header.Cookie(name))
}

// IsAuthzEndpointRequest returns true when the request is being handled by an authz endpoint, which is the case when
// the route which matched it was registered with the AuthzEndpoint middleware.
func (ctx *AutheliaCtx) IsAuthzEndpointRequest() bool {
	value, ok := ctx.UserValue(UserValueKeyAuthzEndpoint).(bool)

	return ok && value
}

// IsFirstPartyRequest returns true when the Sec-Fetch-Site request header indicates the request was initiated by the
// user or by a document with the same origin, and the Sec-Fetch-Dest request header doesn't indicate it's for a
// nested browsing context. A user agent sends cookies with the strict SameSite attribute on these requests, as a
// document with the same origin can't be framed by another site. The exception is the OpenID Connect Session Management
// 1.0 check session iframe, which other sites frame, so requests from it are same-origin but don't carry those cookies.
// A request from another site, including a same-site request which may have been initiated within a frame of another
// site, returns false, as does a request without the Sec-Fetch-Site request header.
func (ctx *AutheliaCtx) IsFirstPartyRequest() bool {
	site := ctx.Request.Header.PeekBytes(headerSecFetchSite)

	if !bytes.EqualFold(site, headerValueSameOrigin) && !bytes.EqualFold(site, headerValueNone) {
		return false
	}

	for _, dest := range headerValuesSecFetchDestNested {
		if bytes.EqualFold(ctx.Request.Header.PeekBytes(headerSecFetchDest), dest) {
			return false
		}
	}

	return true
}

// IsSameOriginRequest returns true when the Sec-Fetch-Site request header, or the Origin request header without it,
// indicates the request was initiated by the user or by a document with the same origin. A request with neither returns
// true, as a user agent which sends neither can't be told apart.
func (ctx *AutheliaCtx) IsSameOriginRequest() bool {
	return isSameOriginRequest(ctx.RequestCtx)
}

// SetCookie sets the given cookie on the response.
func (ctx *AutheliaCtx) SetCookie(cookie *http.Cookie) {
	setCookie := fasthttp.AcquireCookie()

	setCookie.SetKey(cookie.Name)
	setCookie.SetValue(cookie.Value)
	setCookie.SetDomain(cookie.Domain)
	setCookie.SetPath(cookie.Path)
	setCookie.SetSecure(cookie.Secure)
	setCookie.SetHTTPOnly(cookie.HttpOnly)
	setCookie.SetPartitioned(cookie.Partitioned)
	setCookie.SetMaxAge(cookie.MaxAge)
	setCookie.SetExpire(cookie.Expires)

	switch cookie.SameSite {
	case http.SameSiteDefaultMode:
		setCookie.SetSameSite(fasthttp.CookieSameSiteDefaultMode)
	case http.SameSiteLaxMode:
		setCookie.SetSameSite(fasthttp.CookieSameSiteLaxMode)
	case http.SameSiteStrictMode:
		setCookie.SetSameSite(fasthttp.CookieSameSiteStrictMode)
	case http.SameSiteNoneMode:
		setCookie.SetSameSite(fasthttp.CookieSameSiteNoneMode)
	}

	ctx.Request.Header.SetCookieBytesKV(setCookie.Key(), setCookie.Value())
	ctx.Response.Header.SetCookie(setCookie)

	fasthttp.ReleaseCookie(setCookie)
}

// ClearCookie expires the given cookie with the user agent. The cookie is expected to already be expired, and must
// carry the same name, domain, and path as the cookie being cleared, as user agents key cookies on all three and would
// otherwise retain the original alongside the expired one.
func (ctx *AutheliaCtx) ClearCookie(cookie *http.Cookie) {
	ctx.Request.Header.DelCookie(cookie.Name)
	ctx.Response.Header.DelCookie(cookie.Name)

	//nolint:gosec // The security attributes are carried over from the cookie being cleared, which must match it for the user agent to discard the original.
	deletion := *cookie

	deletion.Value = ""

	ctx.SetCookie(&deletion)
}

// CachedSession returns the session retained for the given cookie domain during this request, if there is one. It
// implements session.CachingContext so a session read by a middleware isn't read again by the handler behind it.
func (ctx *AutheliaCtx) CachedSession(domain string) (userSession *session.UserSession, ok bool) {
	userSession, ok = ctx.sessions[domain]

	return userSession, ok
}

// CacheSession retains the session for the given cookie domain for the remainder of this request. A nil session
// discards what is retained, which the session provider does when it destroys a session.
func (ctx *AutheliaCtx) CacheSession(domain string, userSession *session.UserSession) {
	if userSession == nil {
		delete(ctx.sessions, domain)

		return
	}

	if ctx.sessions == nil {
		ctx.sessions = map[string]*session.UserSession{}
	}

	ctx.sessions[domain] = userSession
}

// PathParam returns the percent-decoded value of the named route path parameter. The router matches against the original
// encoded path, so values such as an email address arrive encoded. An empty string is returned when the parameter is
// not present, and an error when the value is not correctly encoded.
func PathParam(ctx *AutheliaCtx, name string) (value string, err error) {
	raw, ok := ctx.UserValue(name).(string)
	if !ok {
		return "", nil
	}

	return url.PathUnescape(raw)
}

var (
	_ session.CachingContext = (*AutheliaCtx)(nil)
	_ session.LoggingContext = (*AutheliaCtx)(nil)
)
