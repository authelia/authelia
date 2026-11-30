// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
)

// AuthzContext describes the context implementation that must be used within the Authz concrete implementation.
type AuthzContext interface {
	context.Context

	// GetLogger should return a relevant *logrus.Entry which can be used to log information for this request.
	GetLogger() (entry *logrus.Entry)

	// GetConfiguration should return the global configuration.
	GetConfiguration() (config *schema.Configuration)

	// GetClock should return the clock.Provider.
	GetClock() (provider clock.Provider)

	// GetProviders should return the middlewares.Providers.
	GetProviders() (providers middlewares.Providers)

	// GetUserProvider should return a authentication.UserProvider.
	GetUserProvider() (provider authentication.UserProvider)

	// GetRandom should return a random.Provider.
	GetRandom() (provider random.Provider)

	// GetProviderUserAttributeResolver should return a expression.UserAttributeResolver.
	GetProviderUserAttributeResolver() (provider expression.UserAttributeResolver)

	// GetProviderStorage should return a storage.Provider.
	GetProviderStorage() (provider storage.Provider)

	// GetJWTWithTimeFuncOption should return a jwt.ParserOption.
	GetJWTWithTimeFuncOption() (option jwt.ParserOption)

	// Method should return the HTTP method used for the request.
	Method() (method string)

	// Host should return the Host of the request.
	Host() (host string)

	// XForwardedMethod should return the X-Forwarded-Method header of the request.
	XForwardedMethod() (method string)

	// XForwardedProto should return the X-Forwarded-Proto header of the request.
	XForwardedProto() (proto string)

	// XForwardedHost should return the X-Forwarded-Host header of the request.
	XForwardedHost() (host string)

	// GetXForwardedHost should return the X-Forwarded-Host header of the request falling back to the Host header.
	GetXForwardedHost() (host string)

	// XForwardedURI should return the X-Forwarded-URI header of the request.
	XForwardedURI() (uri string)

	// GetXForwardedURI should return the X-Forwarded-URI header of the request falling back to the start line request
	// path.
	GetXForwardedURI() (uri string)

	// XOriginalMethod should return the X-Original-Method header of the request.
	XOriginalMethod() (method string)

	// XOriginalURL should return the X-Original-URL header of the request.
	XOriginalURL() (url string)

	// GetXOriginalURLOrXForwardedURL should return the X-Original-URL header or X-Forwarded-* headers of the request.
	GetXOriginalURLOrXForwardedURL() (requestURI *url.URL, err error)

	// XAutheliaURL should return the X-Authelia-URL header of the request.
	XAutheliaURL() (url string)

	// QueryArgAutheliaURL should return the authelia_url query argument from the request.
	QueryArgAutheliaURL() (url string)

	// IssuerURL should return the issuer URL of the request.
	IssuerURL() (issuerURL *url.URL, err error)

	// GetAuthzSessionManagerByTargetURI should return the authz session manager for the target URL.
	GetAuthzSessionManagerByTargetURI(targetURL *url.URL) (manager session.AuthzManager, err error)

	// GetRequestQueryArgValue should return the request URI of the request.
	GetRequestQueryArgValue(key string) (value string)

	// GetRequestHeaderValue returns the value of the header with the given key.
	GetRequestHeaderValue(key string) (value string)

	// GetRequestQueryArgValues should return all values of the query argument with the given key, which is nil if it is
	// absent and contains an empty string if it is present with an empty value.
	GetRequestQueryArgValues(key string) (values []string)

	// GetRequestHeaderValues should return all values of the header with the given key, which is nil if it is absent
	// and contains an empty string if it is present with an empty value.
	GetRequestHeaderValues(key string) (values []string)

	// SetResponseHeaderValue should set the value of the header with the given key.
	SetResponseHeaderValue(key, value string)

	// AuthzPath should return the path of the authorization request.
	AuthzPath() (uri string)

	// IsNavigation should return true if the request is a top-level browser navigation.
	IsNavigation() (navigation bool)

	// ReplyStatusCode should reply with the given status code.
	ReplyStatusCode(statusCode int)

	// ReplyUnauthorized should reply with the Unauthorized status code.
	ReplyUnauthorized()

	// ReplyForbidden should reply with the Forbidden status code.
	ReplyForbidden()

	// SpecialRedirect should perform a redirect to the given URI with the given status code and write a HTML body with
	// the redirect anchor.
	SpecialRedirect(uri string, statusCode int)

	// SpecialRedirectNoBody should perform a redirect to the given URI with the given status code without a body.
	SpecialRedirectNoBody(uri string, statusCode int)

	// RecordAuthn should record the authentication of the user.
	RecordAuthn(success, banned bool, authType string)

	// RecordAuthenticationDuration should record the time taken by the user to perform an authentication attempt.
	RecordAuthenticationDuration(success bool, elapsed time.Duration)

	// RemoteIP Should return the remote IP of the request.
	RemoteIP() net.IP
}

// Handler is the middlewares.RequestHandler for Authz.
func (authz *Authz) Handler(ctx AuthzContext) {
	var (
		object      authorization.Object
		autheliaURL *url.URL
		manager     session.AuthzManager
		err         error
	)

	if object, err = authz.handleGetObject(ctx, authz.config.URIParser); err != nil {
		ctx.GetLogger().WithError(err).Error("Error getting Target URL and Request Method")

		ctx.ReplyStatusCode(authz.config.StatusCodeBadRequest)

		return
	}

	if !utils.IsURISecure(object.URL) {
		ctx.GetLogger().Errorf("Target URL '%s' has an insecure scheme '%s', only the 'https' and 'wss' schemes are supported so session cookies can be transmitted securely", object.URL.Redacted(), object.URL.Scheme)

		ctx.ReplyStatusCode(authz.config.StatusCodeBadRequest)

		return
	}

	if manager, err = ctx.GetAuthzSessionManagerByTargetURI(object.URL); err != nil || manager.GetSessionConfig().Domain == "" {
		ctx.GetLogger().WithError(err).WithField("target_url", object.URL.Redacted()).Error("Target URL does not appear to have a relevant session cookies configuration")

		ctx.ReplyStatusCode(authz.config.StatusCodeBadRequest)

		return
	}

	if autheliaURL, err = authz.getAutheliaURL(ctx, manager); err != nil {
		ctx.GetLogger().WithError(err).WithField("target_url", object.URL.Redacted()).Error("Error occurred trying to determine the external Authelia URL for Target URL")

		ctx.ReplyStatusCode(authz.config.StatusCodeBadRequest)

		return
	}

	var (
		authn    *Authn
		strategy AuthnStrategy
	)

	authn, strategy, err = authz.authn(ctx, manager, &object)

	authn.Object = object
	authn.Method = friendlyMethod(authn.Object.Method)

	ruleHasSubject, required := ctx.GetProviders().Authorizer.GetRequiredLevel(
		authorization.Subject{
			Username: authn.Details.GetUsername(),
			Groups:   authn.Details.GetGroups(),
			ClientID: authn.ClientID,
			IP:       ctx.RemoteIP(),
		},
		object,
	)

	if err != nil && authz.handleAuthnError(ctx, authn, strategy, &object, autheliaURL, err, ruleHasSubject, required) {
		return
	}

	switch isAuthzResult(authn.Level, required, ruleHasSubject) {
	case AuthzResultForbidden:
		ctx.GetLogger().Infof("Access to '%s' is forbidden to user '%s'", object.URL.Redacted(), authn.Username)

		authz.handleForbidden(ctx, authn, authz.getForbiddenRedirectionURL(&object, autheliaURL))
	case AuthzResultUnauthorized:
		var handler HandlerAuthzUnauthorized

		if strategy != nil {
			handler = strategy.HandleUnauthorized
		} else {
			handler = authz.handleUnauthorized
		}

		handler(ctx, authn, authz.getRedirectionURL(&object, autheliaURL))
	case AuthzResultAuthorized:
		authz.handleAuthorized(ctx, authz.headers, authn)
	}
}

func (authz *Authz) handleAuthnError(ctx AuthzContext, authn *Authn, strategy AuthnStrategy, object *authorization.Object, autheliaURL *url.URL, err error, ruleHasSubject bool, required authorization.Level) (handled bool) {
	authn.Object = *object

	bypass := !ruleHasSubject && required == authorization.Bypass

	if bypass {
		ctx.GetLogger().WithError(err).Debug("The matched rule was a bypass rule however an error occurred processing the authorization request")
	} else {
		ctx.GetLogger().WithError(err).Error("Error occurred while attempting to authenticate a request")
	}

	if ruleHasSubject || bypass {
		return false
	}

	switch {
	case strategy == nil:
		ctx.ReplyUnauthorized()
	case strategy.HeaderStrategy():
		strategy.HandleUnauthorized(ctx, authn, authz.getRedirectionURL(object, autheliaURL))

		return true
	}

	return false
}

func (authz *Authz) getAutheliaURL(ctx AuthzContext, manager session.AuthzManager) (autheliaURL *url.URL, err error) {
	if autheliaURL, err = authz.handleGetAutheliaURL(ctx, authz.config.URIParser); err != nil {
		return nil, err
	}

	config := manager.GetSessionConfig()

	switch {
	case autheliaURL != nil:
		return getSafeAutheliaURL(autheliaURL, config.Domain)
	case authz.implementation == AuthzImplLegacy:
		return nil, nil
	}

	if config.AutheliaURL != nil {
		return config.AutheliaURL, nil
	}

	return nil, fmt.Errorf("authelia url lookup failed")
}

func (authz *Authz) getRedirectionURL(object *authorization.Object, autheliaURL *url.URL) (redirectionURL *url.URL) {
	if autheliaURL == nil {
		return nil
	}

	u := *autheliaURL

	redirectionURL = &u

	if redirectionURL.Path == "" {
		redirectionURL.Path = "/"
	}

	qry := redirectionURL.Query()

	qry.Set(queryArgRD, object.URL.String())

	if object.Method != "" {
		qry.Set(queryArgRM, object.Method)
	}

	redirectionURL.RawQuery = qry.Encode()

	return redirectionURL
}

func (authz *Authz) getForbiddenRedirectionURL(object *authorization.Object, autheliaURL *url.URL) (redirectionURL *url.URL) {
	if redirectionURL = authz.getRedirectionURL(object, autheliaURL); redirectionURL == nil {
		return nil
	}

	redirectionURL = redirectionURL.JoinPath(pathError)

	qry := redirectionURL.Query()

	qry.Set(queryArgEC, queryValueECForbidden)

	redirectionURL.RawQuery = qry.Encode()

	return redirectionURL
}

func (authz *Authz) authn(ctx AuthzContext, manager session.AuthzManager, object *authorization.Object) (authn *Authn, strategy AuthnStrategy, err error) {
	for _, strategy = range authz.strategies {
		if authn, err = strategy.Get(ctx, manager, object); err != nil {
			// Ensure an error returned can never result in an authenticated user.
			authn.Level = authentication.NotAuthenticated
			authn.Username = anonymous
			authn.ClientID = ""
			authn.Details = authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

			if strategy.CanHandleUnauthorized() {
				return authn, strategy, err
			}

			return authn, nil, err
		}

		if authn.Level != authentication.NotAuthenticated {
			break
		}
	}

	if strategy != nil && strategy.CanHandleUnauthorized() {
		return authn, strategy, err
	}

	return authn, nil, nil
}
