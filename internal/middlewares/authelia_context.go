// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/asaskevich/govalidator/v12"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
	"github.com/authelia/authelia/v4/internal/webauthn"
)

// NewRequestLogger create a new request logger for the given request.
func NewRequestLogger(r *http.Request) (entry *logrus.Entry) {
	fields := logrus.Fields{
		logging.FieldMethod:   r.Method,
		logging.FieldRemoteIP: RequestCtxRemoteIP(r).String(),
		logging.FieldPath:     requestPath(r),
	}

	if uri, ok := UserValue(r, UserValueKeyRawURI).(string); ok {
		fields[logging.FieldPathRaw] = uri
	}

	return logging.Logger().WithFields(fields)
}

// NewAutheliaCtx instantiates an AutheliaCtx for the given request. When w is a *Response it is used as the response
// directly, otherwise a new *Response is used which the caller is responsible for flushing to w.
func NewAutheliaCtx(w http.ResponseWriter, r *http.Request, configuration schema.Configuration, providers Providers) (ctx *AutheliaCtx) {
	ctx = new(AutheliaCtx)
	ctx.Request = WithRequestState(r)

	if ctx.Response, ctx.buffered = ResponseFromWriter(w); !ctx.buffered {
		ctx.Response = NewResponse()
	}

	ctx.Providers = providers
	ctx.Configuration = configuration
	ctx.Logger = NewRequestLogger(ctx.Request)

	return ctx
}

// Deadline implements [context.Context] by delegating to the context of the request.
func (ctx *AutheliaCtx) Deadline() (deadline time.Time, ok bool) {
	return ctx.Request.Context().Deadline()
}

// Done implements [context.Context] by delegating to the context of the request.
func (ctx *AutheliaCtx) Done() <-chan struct{} {
	return ctx.Request.Context().Done()
}

// Err implements [context.Context] by delegating to the context of the request.
func (ctx *AutheliaCtx) Err() error {
	return ctx.Request.Context().Err()
}

// SetStatusCode sets the response status code.
func (ctx *AutheliaCtx) SetStatusCode(statusCode int) {
	ctx.Response.SetStatusCode(statusCode)
}

// SetBody replaces the response body.
func (ctx *AutheliaCtx) SetBody(body []byte) {
	ctx.Response.SetBody(body)
}

// SetBodyString replaces the response body with the given string.
func (ctx *AutheliaCtx) SetBodyString(body string) {
	ctx.Response.SetBodyString(body)
}

// SetContentType sets the Content-Type response header.
func (ctx *AutheliaCtx) SetContentType(contentType string) {
	ctx.Response.Header().Set(headers.ContentType, contentType)
}

// Method returns the request method.
func (ctx *AutheliaCtx) Method() string {
	return ctx.Request.Method
}

// Path returns the decoded request path.
func (ctx *AutheliaCtx) Path() string {
	return requestPath(ctx.Request)
}

// RequestURI returns the request URI in origin form, i.e. the path and query.
func (ctx *AutheliaCtx) RequestURI() string {
	return requestURI(ctx.Request)
}

// Host returns the request host.
func (ctx *AutheliaCtx) Host() string {
	return ctx.Request.Host
}

// IsTLS returns true if the request was received over TLS.
func (ctx *AutheliaCtx) IsTLS() bool {
	return ctx.Request.TLS != nil
}

// IsHead returns true if the request method is HEAD.
func (ctx *AutheliaCtx) IsHead() bool {
	return ctx.Request.Method == http.MethodHead
}

// RemoteAddr returns the address of the peer which sent the request.
func (ctx *AutheliaCtx) RemoteAddr() net.Addr {
	return requestRemoteAddr(ctx.Request)
}

// QueryArgs returns the parsed query arguments of the request. Unlike [url.ParseQuery], pairs are only separated by '&'
// and invalid percent escapes are kept literally, so pairs containing a ';' or an invalid escape are not dropped.
func (ctx *AutheliaCtx) QueryArgs() url.Values {
	if ctx.Request.URL == nil {
		return url.Values{}
	}

	return parseQuery(ctx.Request.URL.RawQuery)
}

// UserValue returns the request scoped value for the key.
func (ctx *AutheliaCtx) UserValue(key string) any {
	return UserValue(ctx.Request, key)
}

// SetUserValue sets the request scoped value for the key.
func (ctx *AutheliaCtx) SetUserValue(key string, value any) {
	SetUserValue(ctx.Request, key, value)
}

// RemoveUserValue removes the request scoped value for the key.
func (ctx *AutheliaCtx) RemoveUserValue(key string) {
	SetUserValue(ctx.Request, key, nil)
}

// RouteParam returns the value of the named route parameter.
func (ctx *AutheliaCtx) RouteParam(name string) string {
	return chi.URLParam(ctx.Request, name)
}

// Error resets the response and replies with the given message as a text/plain body and the given status code.
func (ctx *AutheliaCtx) Error(msg string, statusCode int) {
	ctx.Response.Reset()
	ctx.SetStatusCode(statusCode)
	ctx.SetContentTypeTextPlain()
	ctx.SetBodyString(msg)
}

// Redirect sets the Location header to the uri resolved against the request URL and sets the status code, which is
// changed to 302 Found if it's not a redirect status code.
func (ctx *AutheliaCtx) Redirect(uri string, statusCode int) {
	switch statusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		break
	default:
		statusCode = http.StatusFound
	}

	ctx.Response.Header().Set(headers.Location, ctx.resolveURI(uri))
	ctx.SetStatusCode(statusCode)
}

// PostBody reads the request body once, caching the bytes and any error, and replaces the request body with a reader
// of the cached bytes so it can be read again.
func (ctx *AutheliaCtx) PostBody() (body []byte, err error) {
	if !ctx.bodyRead {
		ctx.bodyRead = true

		if ctx.Request.Body != nil && ctx.Request.Body != http.NoBody {
			ctx.body, ctx.bodyErr = io.ReadAll(ctx.Request.Body)
		}

		if ctx.bodyErr == nil {
			ctx.Request.ContentLength = int64(len(ctx.body))
		}
	}

	ctx.resetBody()

	return ctx.body, ctx.bodyErr
}

// PostArgs returns the arguments of the request body parsed with the same lenient rules as QueryArgs when the
// Content-Type starts with application/x-www-form-urlencoded, otherwise it returns no arguments. The error is the error
// which occurred reading the request body, if any.
func (ctx *AutheliaCtx) PostArgs() (args url.Values, err error) {
	var body []byte

	if body, err = ctx.PostBody(); err != nil {
		return url.Values{}, err
	}

	if !strings.HasPrefix(ctx.Request.Header.Get(headers.ContentType), contentTypeApplicationFormURLEncoded) {
		return url.Values{}, nil
	}

	return parseQuery(string(body)), nil
}

// ResetBody discards the cached request body, error and read state so the next PostBody reads Request.Body again.
func (ctx *AutheliaCtx) ResetBody() {
	ctx.body = nil
	ctx.bodyErr = nil
	ctx.bodyRead = false
}

func (ctx *AutheliaCtx) resetBody() {
	if !ctx.bodyRead {
		return
	}

	ctx.Request.Body = io.NopCloser(bytes.NewReader(ctx.body))
}

func (ctx *AutheliaCtx) isBodyTooLarge() bool {
	var e *http.MaxBytesError

	return errors.As(ctx.bodyErr, &e)
}

func (ctx *AutheliaCtx) resolveURI(uri string) string {
	base := &url.URL{Scheme: strProtoHTTP, Host: ctx.Request.Host}

	if ctx.IsTLS() {
		base.Scheme = strProtoHTTPS
	}

	if ctx.Request.URL != nil {
		base.Path, base.RawPath, base.RawQuery = ctx.Request.URL.Path, ctx.Request.URL.RawPath, ctx.Request.URL.RawQuery
	}

	if base.Path == "" {
		base.Path = strSlash
	}

	ref, err := url.Parse(uri)
	if err != nil {
		return uri
	}

	resolved := base.ResolveReference(ref)

	if resolved.Host != "" && resolved.Path == "" && resolved.Opaque == "" {
		resolved.Path = strSlash
	}

	return resolved.String()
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
	if err := ctx.ReplyJSON(ErrorResponse{Status: "KO", Code: message.Code, Message: message.Message}, 0); err != nil {
		ctx.Logger.Error(err)
	}
}

// ReplyStatusCode resets a response and replies with the given status code and relevant message.
func (ctx *AutheliaCtx) ReplyStatusCode(statusCode int) {
	ctx.Response.Reset()
	ctx.SetStatusCode(statusCode)
	ctx.SetContentTypeTextPlain()
	ctx.SetBodyString(fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)))
}

// ReplyJSON writes a JSON response.
func (ctx *AutheliaCtx) ReplyJSON(data any, statusCode int) (err error) {
	var (
		body []byte
	)

	if body, err = json.Marshal(data); err != nil {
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
	ctx.ReplyStatusCode(http.StatusUnauthorized)
}

// ReplyForbidden response sent when access is forbidden to user.
func (ctx *AutheliaCtx) ReplyForbidden() {
	ctx.ReplyStatusCode(http.StatusForbidden)
}

// ReplyBadRequest response sent when bad request has been sent.
func (ctx *AutheliaCtx) ReplyBadRequest() {
	ctx.ReplyStatusCode(http.StatusBadRequest)
}

// XForwardedMethod returns the content of the X-Forwarded-Method header.
func (ctx *AutheliaCtx) XForwardedMethod() (method string) {
	return ctx.Request.Header.Get(headerXForwardedMethod)
}

// XForwardedProto returns the content of the X-Forwarded-Proto header.
func (ctx *AutheliaCtx) XForwardedProto() (proto string) {
	return getXForwardedProto(ctx.Request)
}

func getXForwardedProto(r *http.Request) (proto string) {
	if proto = r.Header.Get(headers.XForwardedProto); len(proto) == 0 {
		if r.TLS != nil {
			return strProtoHTTPS
		}

		return strProtoHTTP
	}

	return proto
}

// XForwardedHost returns the content of the X-Forwarded-Host header.
func (ctx *AutheliaCtx) XForwardedHost() (host string) {
	return ctx.Request.Header.Get(headers.XForwardedHost)
}

// GetXForwardedHost returns the content of the X-Forwarded-Host header falling back to the Host header.
func (ctx *AutheliaCtx) GetXForwardedHost() (host string) {
	return getXForwardedHost(ctx.Request)
}

func getXForwardedHost(r *http.Request) (host string) {
	if host = r.Header.Get(headers.XForwardedHost); len(host) == 0 {
		return r.Host
	}

	return host
}

// XForwardedURI returns the content of the X-Forwarded-URI header.
func (ctx *AutheliaCtx) XForwardedURI() (uri string) {
	return ctx.Request.Header.Get(headerXForwardedURI)
}

// GetXForwardedURI returns the content of the X-Forwarded-URI header, falling back to the start-line request path.
func (ctx *AutheliaCtx) GetXForwardedURI() (uri string) {
	if uri = ctx.XForwardedURI(); len(uri) == 0 {
		return ctx.RequestURI()
	}

	return uri
}

// XOriginalMethod returns the content of the X-Original-Method header.
func (ctx *AutheliaCtx) XOriginalMethod() (method string) {
	return ctx.Request.Header.Get(headerXOriginalMethod)
}

// XOriginalURL returns the content of the X-Original-URL header.
func (ctx *AutheliaCtx) XOriginalURL() (uri string) {
	return ctx.Request.Header.Get(headerXOriginalURL)
}

// XAutheliaURL returns the content of the X-Authelia-URL header which is used to communicate the location of the
// portal when using proxies like Envoy.
func (ctx *AutheliaCtx) XAutheliaURL() string {
	return ctx.Request.Header.Get(headerXAutheliaURL)
}

// QueryArgRedirect returns the content of the 'rd' query argument.
func (ctx *AutheliaCtx) QueryArgRedirect() string {
	return ctx.QueryArgs().Get(queryArgRedirect)
}

// QueryArgAutheliaURL returns the content of the 'authelia_url' query argument.
func (ctx *AutheliaCtx) QueryArgAutheliaURL() string {
	return ctx.QueryArgs().Get(queryArgAutheliaURL)
}

// AuthzPath returns the path matched by the wildcard of the authz route including the query string if one is present,
// or an empty string if the route has no wildcard.
func (ctx *AutheliaCtx) AuthzPath() (uri string) {
	rctx := chi.RouteContext(ctx.Request.Context())
	if rctx == nil || !slices.Contains(rctx.URLParams.Keys, "*") {
		return ""
	}

	uri = rctx.URLParam("*")

	if ctx.Request.URL != nil && len(ctx.Request.URL.RawQuery) != 0 {
		return uri + "?" + ctx.Request.URL.RawQuery
	}

	return uri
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

// TemplateRootURL is the same as RootURL but includes a final slash as well.
func (ctx *AutheliaCtx) TemplateRootURL() (issuerURL *url.URL) {
	return &url.URL{
		Scheme: ctx.XForwardedProto(),
		Host:   ctx.GetXForwardedHost(),
		Path:   ctx.BasePathSlash(),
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
	ctx.SetBodyString(okMessage)
}

// ParseBody parse the request body into the type of value.
func (ctx *AutheliaCtx) ParseBody(value any) (err error) {
	var body []byte

	if body, err = ctx.PostBody(); err != nil {
		return fmt.Errorf("unable to read body: %w", err)
	}

	if err = json.Unmarshal(body, &value); err != nil {
		return fmt.Errorf("unable to parse body: %w", err)
	}

	if _, err = govalidator.ValidateStruct(value); err != nil {
		return fmt.Errorf("unable to validate body: %w", err)
	}

	return nil
}

// SetContentTypeApplicationJSON sets the Content-Type header to 'application/json; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeApplicationJSON() {
	ctx.SetContentType(contentTypeApplicationJSON)
}

// SetContentTypeTextPlain efficiently sets the Content-Type header to 'text/plain; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeTextPlain() {
	ctx.SetContentType(contentTypeTextPlain)
}

// SetContentTypeTextHTML efficiently sets the Content-Type header to 'text/html; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeTextHTML() {
	ctx.SetContentType(contentTypeTextHTML)
}

// SetContentTypeApplicationYAML efficiently sets the Content-Type header to 'application/yaml; charset=utf-8'.
func (ctx *AutheliaCtx) SetContentTypeApplicationYAML() {
	ctx.SetContentType(contentTypeApplicationYAML)
}

// SetJSONBody Set json body.
func (ctx *AutheliaCtx) SetJSONBody(value any) error {
	return ctx.ReplyJSON(OKResponse{Status: "OK", Data: value}, 0)
}

// GetRequestQueryArgValue returns the value of the query argument with the given key.
func (ctx *AutheliaCtx) GetRequestQueryArgValue(key string) (value string) {
	return ctx.QueryArgs().Get(key)
}

// GetRequestQueryArgValues returns the values of the query argument with the given key.
func (ctx *AutheliaCtx) GetRequestQueryArgValues(key string) (values []string) {
	return ctx.QueryArgs()[key]
}

// GetRequestHeaderValue returns the value of the header with the given key.
func (ctx *AutheliaCtx) GetRequestHeaderValue(key string) (value string) {
	return ctx.Request.Header.Get(key)
}

// GetRequestHeaderValues returns the values of the request header with the given key, which is nil if the header is
// absent and may contain empty strings if the header is present with an empty value.
func (ctx *AutheliaCtx) GetRequestHeaderValues(key string) (values []string) {
	return ctx.Request.Header.Values(key)
}

// SetResponseHeaderValue sets a response header with the specified key and value.
func (ctx *AutheliaCtx) SetResponseHeaderValue(key, value string) {
	ctx.Response.Header().Set(key, value)
}

// RemoteIP return the remote IP taking X-Forwarded-For header into account if provided.
func (ctx *AutheliaCtx) RemoteIP() net.IP {
	return RequestCtxRemoteIP(ctx.Request)
}

// GetXForwardedURL returns the parsed X-Forwarded-Proto, X-Forwarded-Host, and X-Forwarded-URI request header as a
// *[url.URL].
func (ctx *AutheliaCtx) GetXForwardedURL() (requestURI *url.URL, err error) {
	forwardedProto, forwardedHost, forwardedURI := ctx.XForwardedProto(), ctx.GetXForwardedHost(), ctx.GetXForwardedURI()

	if len(forwardedHost) == 0 {
		return nil, ErrMissingXForwardedHost
	}

	if requestURI, err = url.ParseRequestURI(forwardedProto + "://" + forwardedHost + forwardedURI); err != nil {
		return nil, fmt.Errorf("failed to parse X-Forwarded Headers: %w", err)
	}

	return requestURI, nil
}

// GetXOriginalURL returns the parsed X-OriginalURL request header as a *[url.URL].
func (ctx *AutheliaCtx) GetXOriginalURL() (requestURI *url.URL, err error) {
	values, ok := ctx.Request.Header[http.CanonicalHeaderKey(headerXOriginalURL)]
	if !ok || len(values) == 0 || len(values[0]) == 0 {
		return nil, ErrMissingXOriginalURL
	}

	if requestURI, err = url.ParseRequestURI(values[0]); err != nil {
		return nil, fmt.Errorf("failed to parse X-Original-URL header: %w", err)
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
	issuerURL = &url.URL{
		Scheme: strings.ToLower(ctx.XForwardedProto()),
		Host:   strings.ToLower(ctx.GetXForwardedHost()),
		Path:   ctx.BasePath(),
	}

	if len(issuerURL.Host) == 0 {
		return nil, ErrMissingXForwardedHost
	}

	switch issuerURL.Scheme {
	case "":
		return nil, ErrMissingXForwardedProto
	case strProtoHTTPS:
		break
	default:
		return nil, fmt.Errorf("invalid X-Forwarded-Proto header value '%s'", issuerURL.Scheme)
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

// IsNavigation returns true if the request is a top-level browser navigation. The Fetch Metadata request headers are
// used when present, otherwise this falls back to the X-Requested-With and Accept headers. Navigations of nested
// browsing contexts such as iframes are not considered top-level navigations.
func (ctx *AutheliaCtx) IsNavigation() (navigation bool) {
	if mode := ctx.Request.Header.Get(headerSecFetchMode); len(mode) != 0 {
		if !strings.EqualFold(mode, headerValueSecFetchModeNavigate) {
			return false
		}

		dest := ctx.Request.Header.Get(headerSecFetchDest)

		return len(dest) == 0 || strings.EqualFold(dest, headerValueSecFetchDestDocument)
	}

	return !ctx.IsXHR() && ctx.AcceptsMIME("text/html")
}

// IsXHR returns true if the request is a XMLHttpRequest.
func (ctx *AutheliaCtx) IsXHR() (xhr bool) {
	if requestedWith := ctx.Request.Header.Get(headers.XRequestedWith); strings.EqualFold(requestedWith, headerValueXRequestedWithXHR) {
		return true
	}

	return false
}

// AcceptsMIME takes a mime type and returns true if the request accepts that type or the wildcard type.
func (ctx *AutheliaCtx) AcceptsMIME(mime string) (acceptsMime bool) {
	accepts := strings.Split(ctx.Request.Header.Get(headers.Accept), ",")

	for i, accept := range accepts {
		mimeType := strings.Trim(strings.SplitN(accept, ";", 2)[0], " ")
		if mimeType == mime || (i == 0 && mimeType == "*/*") {
			return true
		}
	}

	return false
}

// SpecialRedirect performs a redirect similar to Redirect except it allows statusCode 401 and 403 and
// includes body content in the form of a link to the location if the request method was not head.
func (ctx *AutheliaCtx) SpecialRedirect(uri string, statusCode int) {
	var u string

	u, statusCode = ctx.setSpecialRedirect(uri, statusCode)

	ctx.SetContentTypeTextHTML()
	ctx.SetBodyString(fmt.Sprintf(`<a href="%s">%d %s</a>`, utils.StringHTMLEscape(u), statusCode, http.StatusText(statusCode)))
}

// SpecialRedirectNoBody performs a redirect similar to Redirect except it allows statusCode 401 and 403 and
// includes no body.
func (ctx *AutheliaCtx) SpecialRedirectNoBody(uri string, statusCode int) {
	_, _ = ctx.setSpecialRedirect(uri, statusCode)
}

func (ctx *AutheliaCtx) setSpecialRedirect(uri string, statusCode int) (string, int) {
	if statusCode < http.StatusMovedPermanently || (statusCode > http.StatusSeeOther && statusCode != http.StatusTemporaryRedirect && statusCode != http.StatusPermanentRedirect && statusCode != http.StatusUnauthorized && statusCode != http.StatusForbidden) {
		statusCode = http.StatusFound
	}

	ctx.SetStatusCode(statusCode)

	raw := ctx.resolveURI(uri)

	ctx.Response.Header().Set(headers.Location, raw)

	return raw, statusCode
}

// RecordAuthn records authentication metrics.
func (ctx *AutheliaCtx) RecordAuthn(success, regulated bool, authType string) {
	if ctx.Providers.Metrics == nil {
		return
	}

	ctx.Providers.Metrics.RecordAuthn(success, regulated, authType)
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

// Value is a shaded method of [context.Context] which returns the AutheliaCtx struct if the key is the internal key,
// the request scoped value if the key is a string with a value, otherwise the value from the context of the request.
func (ctx *AutheliaCtx) Value(key any) any {
	if key == model.CtxKeyAutheliaCtx {
		return ctx
	}

	if k, ok := key.(string); ok {
		if value := UserValue(ctx.Request, k); value != nil {
			return value
		}
	}

	return ctx.Request.Context().Value(key)
}

// GetCookie returns the value of the request cookie with the given name.
func (ctx *AutheliaCtx) GetCookie(name string) string {
	cookie, err := ctx.Request.Cookie(name)
	if err != nil {
		return ""
	}

	return cookie.Value
}

// IsAuthzEndpointRequest returns true when the request is being handled by an authz endpoint, which is the case when
// the route which matched it was registered with the AuthzEndpoint middleware.
func (ctx *AutheliaCtx) IsAuthzEndpointRequest() bool {
	value, ok := ctx.UserValue(UserValueKeyAuthzEndpoint).(bool)

	return ok && value
}

// SetCookie sets the given cookie on the response, replacing any cookie with the same name already set on it. The
// cookie is also applied to the request so the remainder of the request observes it.
func (ctx *AutheliaCtx) SetCookie(cookie *http.Cookie) {
	setRequestCookie(ctx.Request, cookie.Name, cookie.Value)

	ctx.setResponseCookie(cookie)
}

func (ctx *AutheliaCtx) setResponseCookie(cookie *http.Cookie) {
	h := ctx.Response.Header()

	delResponseCookie(h, cookie.Name)

	if value := cookie.String(); value != "" {
		h.Add(headers.SetCookie, value)
	}
}

// ClearCookie expires the given cookie with the user agent. The cookie is expected to already be expired, and must
// carry the same name, domain, and path as the cookie being cleared, as user agents key cookies on all three and would
// otherwise retain the original alongside the expired one.
func (ctx *AutheliaCtx) ClearCookie(cookie *http.Cookie) {
	delRequestCookie(ctx.Request, cookie.Name)
	delResponseCookie(ctx.Response.Header(), cookie.Name)

	//nolint:gosec // The security attributes are carried over from the cookie being cleared, which must match it for the user agent to discard the original.
	deletion := *cookie

	deletion.Value = ""

	ctx.setResponseCookie(&deletion)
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

var (
	_ session.CachingContext = (*AutheliaCtx)(nil)
	_ session.LoggingContext = (*AutheliaCtx)(nil)
)
