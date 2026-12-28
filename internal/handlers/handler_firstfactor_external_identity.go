// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/identity"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

var reExternalIdentityLanguage = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,7}$`)

// FirstFactorExternalIdentityProvidersGET returns the list of external identity providers for the login page.
func FirstFactorExternalIdentityProvidersGET(ctx *middlewares.AutheliaCtx) {
	all := ctx.Providers.ExternalIdentity.All()

	body := bodyGETExternalIdentityProviders{Providers: make([]bodyExternalIdentityProvider, 0, len(all))}

	for _, provider := range all {
		body.Providers = append(body.Providers, bodyExternalIdentityProvider{ID: provider.ID(), Type: provider.Type(), Name: provider.Name(), LogoURI: provider.LogoURI()})
	}

	if err := ctx.SetJSONBody(body); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred listing external identity providers: %s", errStrRespBody)
	}
}

// FirstFactorExternalIdentityPOST starts an external identity login and returns the authorization URL.
func FirstFactorExternalIdentityPOST(ctx *middlewares.AutheliaCtx) {
	var (
		id  string
		ok  bool
		err error
	)

	if id, ok = ctx.UserValue("provider").(string); !ok {
		ctx.Logger.Error("Error occurred starting an external identity login: the provider user value wasn't set")

		ctx.SetJSONError(messageExternalIdentityLoginFailed)

		return
	}

	provider, ok := ctx.Providers.ExternalIdentity.Get(id)
	if !ok {
		ctx.Logger.WithField("provider", id).Errorf("Error occurred starting an external identity login: %s", errStrExternalIdentityProviderUnknown)

		ctx.SetJSONError(messageExternalIdentityLoginFailed)

		return
	}

	bodyJSON := bodyPOSTExternalIdentityStart{}

	if err = ctx.ParseBody(&bodyJSON); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred starting an external identity login: %s", errStrReqBodyParse)

		ctx.SetJSONError(messageExternalIdentityLoginFailed)

		return
	}

	if err = validateExternalIdentityStartFlow(&bodyJSON); err != nil {
		ctx.Logger.WithError(err).WithField("provider", provider.ID()).Error("Error occurred starting an external identity login")

		ctx.SetJSONError(messageExternalIdentityLoginFailed)

		return
	}

	uri, ok := startExternalIdentityFlow(ctx, provider, &session.ExternalIdentityFlow{
		Language:       bodyJSON.Language,
		TargetURL:      bodyJSON.TargetURL,
		RequestMethod:  bodyJSON.RequestMethod,
		KeepMeLoggedIn: bodyJSON.KeepMeLoggedIn,
		FlowID:         bodyJSON.FlowID,
		Flow:           bodyJSON.Flow,
		SubFlow:        bodyJSON.SubFlow,
		UserCode:       bodyJSON.UserCode,
	}, identity.AuthorizationRequestOptions{Reauthenticate: isExternalIdentityReauthenticationRequired(ctx, &bodyJSON)})
	if !ok {
		ctx.SetJSONError(messageExternalIdentityLoginFailed)

		return
	}

	if err = ctx.SetJSONBody(bodyPOSTExternalIdentityStartResponse{AuthorizationURL: uri}); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred starting an external identity login: %s", errStrRespBody)
	}
}

func startExternalIdentityFlow(ctx *middlewares.AutheliaCtx, provider identity.Provider, flow *session.ExternalIdentityFlow, options identity.AuthorizationRequestOptions) (uri string, ok bool) {
	var err error

	if options.RedirectURI, err = externalIdentityRedirectURI(ctx, provider); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred starting an external identity login")

		return "", false
	}

	// The language is only ever sent to the external provider as a hint, and it is discarded unless it is a language tag.
	if !reExternalIdentityLanguage.MatchString(flow.Language) {
		flow.Language = ""
	}

	options.Language = flow.Language

	request, err := provider.AuthorizationRequest(ctx, options)
	if err != nil {
		ctx.Logger.WithError(err).Error("Error occurred starting an external identity login")

		return "", false
	}

	userSession, err := ctx.GetSession()
	if err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred starting an external identity login: %s", errStrUserSessionData)

		return "", false
	}

	flow.Provider = provider.ID()
	flow.Handle = request.Handle
	flow.Expires = ctx.GetClock().Now().Add(timeoutExternalIdentityFlow)

	userSession.ExternalIdentity = flow

	if err = ctx.SaveSession(&userSession); err != nil {
		ctx.Logger.WithError(err).Errorf("Error occurred starting an external identity login: %s", errStrUserSessionDataSave)

		return "", false
	}

	return request.URL, true
}

// isExternalIdentityReauthenticationRequired returns true if the application the user is signing in to requires a recent
// authentication. The provider must then be asked for one, as otherwise it may only repeat the time of an earlier one, and
// the user could never satisfy the application. The provider is also asked when what the application requires isn't known.
func isExternalIdentityReauthenticationRequired(ctx *middlewares.AutheliaCtx, body *bodyPOSTExternalIdentityStart) bool {
	if body.Flow != flowNameOpenIDConnect || body.SubFlow != "" || body.FlowID == "" {
		return false
	}

	required, err := isOAuth2ConsentReauthenticationRequired(ctx, body.FlowID)
	if err != nil {
		ctx.Logger.WithError(err).WithField(logging.FieldFlowID, body.FlowID).Error("Error occurred determining if an external identity login must be a new authentication: the provider is asked for one")

		return true
	}

	return required
}

func isOAuth2ConsentReauthenticationRequired(ctx *middlewares.AutheliaCtx, id string) (required bool, err error) {
	var (
		flowID  uuid.UUID
		consent *model.OAuth2ConsentSession
		form    url.Values
	)

	if flowID, err = uuid.Parse(id); err != nil {
		return false, fmt.Errorf("error parsing the flow id: %w", err)
	}

	if consent, err = handleOAuth2ConsentSessionLoadBound(ctx, flowID); err != nil {
		return false, fmt.Errorf("error loading the consent session: %w", err)
	}

	if form, err = consent.GetForm(); err != nil {
		return false, fmt.Errorf("error parsing the form of the consent session: %w", err)
	}

	// Only a request which limits the time of the authentication requires a login from a user who never authenticated. One
	// which only has to be told the time doesn't, as the provider is asked for it without being asked for a new login.
	return oidc.RequestFormRequiresRecentLogin(form, consent.RequestedAt, time.Time{}, ctx.GetClock().Now()), nil
}

func validateExternalIdentityStartFlow(body *bodyPOSTExternalIdentityStart) (err error) {
	switch {
	case body.Flow == "" && (body.FlowID != "" || body.SubFlow != "" || body.UserCode != ""):
		return fmt.Errorf("error validating the flow: the flow parameters were provided without a flow")
	case body.Flow != "" && body.Flow != flowNameOpenIDConnect:
		return fmt.Errorf("error validating the flow: the flow is not a known flow")
	case body.SubFlow != "" && body.SubFlow != flowOpenIDConnectSubFlowNameDeviceAuthorization:
		return fmt.Errorf("error validating the flow: the subflow is not a known subflow")
	case len(body.FlowID) > 64:
		return fmt.Errorf("error validating the flow: the flow id is too long")
	case len(body.UserCode) > 32:
		return fmt.Errorf("error validating the flow: the user code is too long")
	case len(body.TargetURL) > 4096:
		return fmt.Errorf("error validating the flow: the target url is too long")
	case len(body.RequestMethod) > 32:
		return fmt.Errorf("error validating the flow: the request method is too long")
	}

	return nil
}

func externalIdentityRedirectURI(ctx *middlewares.AutheliaCtx, provider identity.Provider) (uri string, err error) {
	var origin *url.URL

	if origin, err = ctx.GetOrigin(); err != nil {
		return "", fmt.Errorf("error determining the redirect uri: %w", err)
	}

	path := fmt.Sprintf(pathFmtExternalIdentityCallback, provider.ID())

	if provider.SharedRedirectURI() {
		path = pathExternalIdentitySharedCallback
	}

	return fmt.Sprintf("%s://%s%s%s", origin.Scheme, origin.Host, strings.TrimSuffix(ctx.BasePath(), "/"), path), nil
}

func externalIdentityRedirect(ctx *middlewares.AutheliaCtx, location string) {
	root := ctx.TemplateRootURL()

	reference, err := url.Parse(strings.TrimPrefix(location, "/"))

	if err != nil || root.Host == "" {
		ctx.SpecialRedirect(location, fasthttp.StatusFound)

		return
	}

	ctx.SpecialRedirect(root.ResolveReference(reference).String(), fasthttp.StatusFound)
}

func externalIdentityLinkingErrorLocation(id string) string {
	values := url.Values{queryArgExternalIdentityError: []string{"true"}}

	if id != "" {
		values.Set(queryArgLinkProvider, id)
	}

	return pathExternalIdentityLinkedAccounts + "?" + values.Encode()
}
