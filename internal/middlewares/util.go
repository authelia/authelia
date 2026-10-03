// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"crypto/x509"
	"slices"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/cache"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/duo"
	"github.com/authelia/authelia/v4/internal/events"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/logging"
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
	"github.com/authelia/authelia/v4/internal/webhooks"
)

// SetContentTypeApplicationJSON sets the Content-Type header to `application/json; charset=utf-8`.
func SetContentTypeApplicationJSON(ctx *fasthttp.RequestCtx) {
	ctx.SetContentTypeBytes(contentTypeApplicationJSON)
}

// SetContentTypeTextPlain sets the Content-Type header to `text/plain; charset=utf-8`.
func SetContentTypeTextPlain(ctx *fasthttp.RequestCtx) {
	ctx.SetContentTypeBytes(contentTypeTextPlain)
}

// NewCacheProvider provisions the cache provider based on the configuration provided. The provider only holds what this
// process stores in it when no other is configured.
func NewCacheProvider(config *schema.Configuration, caCertPool *x509.CertPool) (provider cache.Provider) {
	switch {
	case config.Cache.Redis != nil:
		return cache.NewRedisStandalone(config.Cache.Redis, caCertPool)
	case config.Cache.RedisSentinel != nil:
		return cache.NewRedisSentinel(config.Cache.RedisSentinel, caCertPool)
	case config.Cache.RedisCluster != nil:
		return cache.NewRedisCluster(config.Cache.RedisCluster, caCertPool)
	default:
		return cache.NewMemory()
	}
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

	if providers.ExternalIdentity, err = identity.NewProviders(config.AuthenticationBackend.IdentityProviders, caCertPool, providers.Clock, providers.Random); err != nil {
		errs = append(errs, err)
	}

	providers.NTP = ntp.NewProvider(&config.NTP)
	providers.PasswordPolicy = NewPasswordPolicyProvider(config.PasswordPolicy)
	providers.Regulator = regulation.NewRegulator(config.Regulation, providers.StorageProvider, providers.Clock)
	providers.TOTP = totp.NewTimeBasedProvider(config.TOTP)
	providers.UserAttributeResolver = expression.NewUserAttributes(config)
	providers.UserProvider = NewAuthenticationProvider(config, caCertPool)
	providers.Duo = duo.New(config)

	providers.Cache = NewCacheProvider(config, caCertPool)

	switch {
	case config.Notifier.Disable:
		providers.Notifier = notification.NewDisabledNotifier()
	case config.Notifier.SMTP != nil:
		providers.Notifier = notification.NewSMTPNotifier(config.Notifier.SMTP, caCertPool)
	case config.Notifier.FileSystem != nil:
		providers.Notifier = notification.NewFileNotifier(*config.Notifier.FileSystem)
	}

	if providers.OpenIDConnect, err = oidc.NewOpenIDConnectProvider(config, providers.StorageProvider, providers.Templates); err != nil {
		errs = append(errs, err)
	}

	if providers.OpenIDConnect != nil {
		providers.OpenIDConnect.HTTPClient = oidc.NewHTTPClient(caCertPool)

		providers.GarbageCollector.Register(providers.OpenIDConnect)
	}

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

	newProvidersEvents(config, caCertPool, &providers)

	return providers, warns, errs
}

func newProvidersEvents(config *schema.Configuration, caCertPool *x509.CertPool, providers *Providers) {
	if len(config.Webhooks.Destinations) == 0 {
		return
	}

	dispatcher := webhooks.NewDispatcher(config, caCertPool, logging.Logger().WithField("service", "webhooks"))

	if providers.Metrics != nil {
		dispatcher.SetMetrics(providers.Metrics)
	}

	if providers.StorageProvider != nil {
		dispatcher.SetStore(providers.StorageProvider)
	}

	providers.Events = dispatcher
}

// NewProvidersBasic returns a new Providers with the simple providers.
func NewProvidersBasic() Providers {
	return Providers{
		GarbageCollector: NewGarbageCollector(),
		Clock:            clock.New(),
		Random:           random.New(),
		Events:           events.NewNoOpEmitter(),
	}
}

// NewAuthenticationProvider returns a new authentication.UserProvider.
func NewAuthenticationProvider(config *schema.Configuration, caCertPool *x509.CertPool) (provider authentication.UserProvider) {
	switch {
	case config.AuthenticationBackend.File != nil:
		return authentication.NewFileUserProvider(config.AuthenticationBackend.File)
	case config.AuthenticationBackend.LDAP != nil:
		provider = authentication.NewLDAPUserProvider(config.AuthenticationBackend, caCertPool, authentication.WithAdminPasswordWrites(IsPasswordResetAdminEnabled(config)))
	default:
		return nil
	}

	return authentication.NewCachedUserProvider(provider, config.AuthenticationBackend.RefreshInterval)
}

// IsPasswordResetSelfServiceEnabled returns true when users can start a password reset themselves using the built-in
// password reset flow, i.e. the password reset is not disabled and no custom URL replaces it.
func IsPasswordResetSelfServiceEnabled(config *schema.Configuration) bool {
	return !config.AuthenticationBackend.PasswordReset.Disable && config.AuthenticationBackend.PasswordReset.CustomURL.String() == ""
}

// IsPasswordResetAdminEnabled returns true when administrators can send a user a password reset, i.e. administration
// and user management are both enabled.
func IsPasswordResetAdminEnabled(config *schema.Configuration) bool {
	return config.Administration.IsUserManagementEnabled()
}

func formatRequestMethod(method string) string {
	method = strings.ToUpper(method)

	if slices.Contains(schema.HTTPMethods, method) {
		return method
	}

	return ""
}
