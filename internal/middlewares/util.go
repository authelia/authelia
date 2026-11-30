// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/duo"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/metrics"
	"github.com/authelia/authelia/v4/internal/notification"
	"github.com/authelia/authelia/v4/internal/ntp"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/totp"
	"github.com/authelia/authelia/v4/internal/webauthn"
)

// SetContentTypeApplicationJSON sets the Content-Type header to `application/json; charset=utf-8`.
func SetContentTypeApplicationJSON(w http.ResponseWriter) {
	w.Header().Set(headers.ContentType, contentTypeApplicationJSON)
}

// SetContentTypeTextPlain sets the Content-Type header to `text/plain; charset=utf-8`.
func SetContentTypeTextPlain(w http.ResponseWriter) {
	w.Header().Set(headers.ContentType, contentTypeTextPlain)
}

// NewProviders provisions all providers based on the configuration provided.
func NewProviders(config *schema.Configuration, caCertPool *x509.CertPool) (providers Providers, warns, errs []error) {
	providers = NewProvidersBasic()

	var err error

	if providers.StorageProvider, err = storage.NewProvider(config, caCertPool); err != nil {
		errs = append(errs, err)
	}

	if providers.Templates, err = templates.New(templates.Config{EmailTemplatesPath: config.Notifier.TemplatePath}); err != nil {
		errs = append(errs, err)
	}

	if providers.WebAuthnMetaData, err = webauthn.NewMetaDataProvider(config, providers.StorageProvider); err != nil {
		errs = append(errs, err)
	}

	providers.Authorizer = authorization.NewAuthorizer(config)
	providers.ExternalIdentity = identity.NewProviders(config.AuthenticationBackend.ExternalIdentity, caCertPool)
	providers.NTP = ntp.NewProvider(&config.NTP)
	providers.PasswordPolicy = NewPasswordPolicyProvider(config.PasswordPolicy)
	providers.Regulator = regulation.NewRegulator(config.Regulation, providers.StorageProvider, providers.Clock)
	providers.TOTP = totp.NewTimeBasedProvider(config.TOTP)
	providers.UserAttributeResolver = expression.NewUserAttributes(config)
	providers.UserProvider = NewAuthenticationProvider(config, caCertPool)
	providers.Duo = duo.New(config)

	switch {
	case config.Cache.Redis != nil:
		providers.Cache = cache.NewRedisStandalone(config.Cache.Redis, caCertPool)
	case config.Cache.RedisSentinel != nil:
		providers.Cache = cache.NewRedisSentinel(config.Cache.RedisSentinel, caCertPool)
	case config.Cache.RedisCluster != nil:
		providers.Cache = cache.NewRedisCluster(config.Cache.RedisCluster, caCertPool)
	default:
		providers.Cache = cache.NewMemory()
	}

	switch {
	case config.Notifier.SMTP != nil:
		providers.Notifier = notification.NewSMTPNotifier(config.Notifier.SMTP, caCertPool)
	case config.Notifier.FileSystem != nil:
		providers.Notifier = notification.NewFileNotifier(*config.Notifier.FileSystem)
	}

	providers.OpenIDConnect = oidc.NewOpenIDConnectProvider(config, providers.StorageProvider, providers.Templates)

	if config.Telemetry.Metrics.Enabled {
		var prom *metrics.Prometheus

		if prom, err = metrics.NewPrometheus(); err != nil {
			errs = append(errs, err)
		} else {
			if !config.RecoveryCodes.Disable {
				prom.RegisterRecoveryCodeGauges(providers.StorageProvider)
			}

			providers.Metrics = prom
		}
	}

	return providers, warns, errs
}

// NewProvidersBasic returns a new Providers with the simple providers.
func NewProvidersBasic() Providers {
	return Providers{
		GarbageCollector: NewGarbageCollector(),
		Clock:            clock.New(),
		Random:           random.New(),
	}
}

// NewAuthenticationProvider returns a new authentication.UserProvider.
func NewAuthenticationProvider(config *schema.Configuration, caCertPool *x509.CertPool) (provider authentication.UserProvider) {
	switch {
	case config.AuthenticationBackend.File != nil:
		return authentication.NewFileUserProvider(config.AuthenticationBackend.File)
	case config.AuthenticationBackend.LDAP != nil:
		provider = authentication.NewLDAPUserProvider(config.AuthenticationBackend, caCertPool)
	default:
		return nil
	}

	return authentication.NewCachedUserProvider(provider, config.AuthenticationBackend.RefreshInterval)
}

func formatRequestMethod(method string) string {
	method = strings.ToUpper(method)

	if slices.Contains(schema.HTTPMethods, method) {
		return method
	}

	return ""
}

func withBuffer(w http.ResponseWriter, r *http.Request, handler func(resp *Response, r *http.Request)) {
	if resp, ok := ResponseFromWriter(w); ok {
		handler(resp, WithRequestState(r))

		return
	}

	resp := NewResponse()

	handler(resp, WithRequestState(r))

	_ = resp.Flush(w, r.Method == http.MethodHead)
}

func writeStatusText(w http.ResponseWriter, statusCode int) {
	body := fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode))

	SetContentTypeTextPlain(w)

	if resp, ok := ResponseFromWriter(w); ok {
		resp.SetStatusCode(statusCode)
		resp.SetBodyString(body)

		return
	}

	w.Header().Set(headers.ContentLength, strconv.Itoa(len(body)))
	w.WriteHeader(statusCode)

	_, _ = w.Write([]byte(body))
}

func requestPath(r *http.Request) string {
	if r.URL == nil || r.URL.Path == "" {
		return strSlash
	}

	return r.URL.Path
}

func requestURI(r *http.Request) string {
	if len(r.RequestURI) != 0 && r.RequestURI[0] == '/' {
		return r.RequestURI
	}

	if r.URL == nil {
		return strSlash
	}

	return r.URL.RequestURI()
}

func requestRemoteAddr(r *http.Request) net.Addr {
	addr := r.RemoteAddr

	if addr == "" || addr[0] == '@' || addr[0] == '/' {
		return &net.UnixAddr{Name: addr, Net: "unix"}
	}

	if ap, err := netip.ParseAddrPort(addr); err == nil {
		return &net.TCPAddr{IP: addrIP(ap.Addr()), Port: int(ap.Port())}
	}

	if a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(addr, "["), "]")); err == nil {
		return &net.TCPAddr{IP: addrIP(a)}
	}

	return &net.TCPAddr{IP: net.IPv4zero}
}

func addrIP(a netip.Addr) net.IP {
	b := a.WithZone("").As16()

	return net.IP(b[:])
}

func requestPeerIP(r *http.Request) net.IP {
	if addr, ok := requestRemoteAddr(r).(*net.TCPAddr); ok {
		return addr.IP
	}

	return net.IPv4zero
}

func requestCookieSegments(r *http.Request, name string) (kept []string) {
	for _, line := range r.Header.Values(headers.Cookie) {
		for _, segment := range strings.Split(line, ";") {
			segment = strings.TrimSpace(segment)

			if segment == "" {
				continue
			}

			if n, _, _ := strings.Cut(segment, "="); strings.TrimSpace(n) == name {
				continue
			}

			kept = append(kept, segment)
		}
	}

	return kept
}

func setRequestCookie(r *http.Request, name, value string) {
	cookies := append(requestCookieSegments(r, name), name+"="+value)

	r.Header.Set(headers.Cookie, strings.Join(cookies, "; "))
}

func delRequestCookie(r *http.Request, name string) {
	cookies := requestCookieSegments(r, name)

	if len(cookies) == 0 {
		r.Header.Del(headers.Cookie)

		return
	}

	r.Header.Set(headers.Cookie, strings.Join(cookies, "; "))
}

func delResponseCookie(h http.Header, name string) {
	values := h.Values(headers.SetCookie)

	if len(values) == 0 {
		return
	}

	kept := make([]string, 0, len(values))

	for _, value := range values {
		if n, _, _ := strings.Cut(value, "="); strings.TrimSpace(n) == name {
			continue
		}

		kept = append(kept, value)
	}

	if len(kept) == 0 {
		h.Del(headers.SetCookie)

		return
	}

	h[http.CanonicalHeaderKey(headers.SetCookie)] = kept
}

// parseQuery parses a raw query string the way fasthttp did: pairs are separated by '&' only, keys and values are
// split on the first '=', '+' decodes to a space, and invalid percent escapes are kept literally rather than causing
// the pair to be dropped.
func parseQuery(raw string) (values url.Values) {
	values = url.Values{}

	for len(raw) != 0 {
		var segment string

		segment, raw, _ = strings.Cut(raw, "&")

		key, value, _ := strings.Cut(segment, "=")

		if key == "" && value == "" {
			continue
		}

		key, value = decodeQueryComponent(key), decodeQueryComponent(value)

		values[key] = append(values[key], value)
	}

	return values
}

func decodeQueryComponent(s string) string {
	if !strings.ContainsAny(s, "%+") {
		return s
	}

	b := make([]byte, 0, len(s))

	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '%':
			if i+2 >= len(s) {
				return string(append(b, s[i:]...))
			}

			hi, okHi := unhexQueryByte(s[i+1])
			lo, okLo := unhexQueryByte(s[i+2])

			if !okHi || !okLo {
				b = append(b, '%')

				continue
			}

			b = append(b, hi<<4|lo)
			i += 2
		case '+':
			b = append(b, ' ')
		default:
			b = append(b, c)
		}
	}

	return string(b)
}

func unhexQueryByte(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}
