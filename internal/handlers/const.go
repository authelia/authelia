// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"errors"
	"html/template"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/oidc"
)

const (
	// ActionResetPassword is the string representation of the action for which the token has been produced.
	ActionResetPassword = "ResetPassword"

	// ActionAdminResetPassword is the string representation of the action for which the token has been produced when
	// an administrator initiated the password reset.
	ActionAdminResetPassword = "AdminResetPassword"
)

const (
	anonymous = "<anonymous>"
)

const (
	passwordMaxLength = schema.PasswordMaxLength
)

const (
	oauth2RequestBodyMaxBytes = 64 << 10
	oauth2RequestFormMaxBytes = 64<<10 - 1
)

var (
	headerAuthorization   = []byte(fasthttp.HeaderAuthorization)
	headerWWWAuthenticate = []byte(fasthttp.HeaderWWWAuthenticate)

	headerProxyAuthorization = []byte(fasthttp.HeaderProxyAuthorization)
	headerProxyAuthenticate  = []byte(fasthttp.HeaderProxyAuthenticate)

	headerDPoP      = []byte(oidc.HeaderDPoP)
	headerDPoPNonce = []byte(oidc.HeaderDPoPNonce)

	headerSessionUsername = []byte("Session-Username")
	headerRemoteUser      = []byte(schema.HeaderRemoteUser)
	headerRemoteGroups    = []byte(schema.HeaderRemoteGroups)
	headerRemoteName      = []byte(schema.HeaderRemoteName)
	headerRemoteEmail     = []byte(schema.HeaderRemoteEmail)
)

const (
	headerAuthorizationSchemeBasic = "basic"
)

var (
	headerValueAuthenticateBasic = []byte(`Basic realm="Authorization Required"`)
)

const (
	queryArgRD                    = "rd"
	queryArgRM                    = "rm"
	queryArgAuth                  = "auth"
	queryArgConsentID             = "consent_id"
	queryArgFlow                  = "flow"
	queryArgSubflow               = "subflow"
	queryArgUserCode              = oidc.FormParameterUserCode
	queryArgFlowID                = oidc.FormParameterFlowID
	queryArgEC                    = "ec"
	queryArgState                 = oidc.FormParameterState
	queryArgCode                  = "code"
	queryArgISS                   = "iss"
	queryArgResponse              = "response"
	queryArgError                 = "error"
	queryArgErrorDescription      = "error_description"
	queryArgErrorHint             = "error_hint"
	queryArgLinkProvider          = "link_provider"
	queryArgExternalIdentityError = "external_identity_error"
	queryArgLogout                = "logout"
)

const (
	queryValueECForbidden = "forbidden"

	queryValueLogoutRPInitiated = "rp_initiated"

	pathError = "error"
)

const (
	formArgExternalIdentityRelay    = "external_identity_relay"
	formArgExternalIdentityFragment = "external_identity_fragment"

	formArgAccessToken = "access_token"
	formArgIDToken     = "id_token"
	formArgTokenType   = "token_type"
	formArgExpiresIn   = "expires_in"
	formArgScope       = "scope"

	formArgSessionState = "session_state"
)

var (
	qryArgRD        = []byte(queryArgRD)
	qryArgFlowID    = []byte(oidc.FormParameterFlowID)
	qryArgAuth      = []byte(queryArgAuth)
	qryArgConsentID = []byte(queryArgConsentID)
	qryArgSubflow   = []byte(queryArgSubflow)
)

var (
	qryValueBasic = []byte("basic")
)

var (
	messageOperationFailed                       = middlewares.ErrorMessageOperationFailed
	messageAuthenticationFailed                  = middlewares.ErrorMessageAuthenticationFailed
	messageUnableToOptionsOneTimePassword        = middlewares.ErrorMessageTOTPOptionsFailed
	messageUnableToRegisterOneTimePassword       = middlewares.ErrorMessageTOTPRegisterFailed
	messageUnableToDeleteRegisterOneTimePassword = middlewares.ErrorMessageTOTPRegisterSessionDeleteFailed
	messageUnableToDeleteOneTimePassword         = middlewares.ErrorMessageTOTPDeleteFailed
	messageUnableToRegisterSecurityKey           = middlewares.ErrorMessageWebAuthnRegisterFailed
	messageSecurityKeyDuplicateName              = middlewares.ErrorMessageWebAuthnDuplicateName
	messageUnableToResetPassword                 = middlewares.ErrorMessagePasswordResetFailed
	messageIncompletePasswordResetLogout         = middlewares.ErrorMessagePasswordResetLogoutIncomplete
	messageUnableToChangePassword                = middlewares.ErrorMessagePasswordChangeFailed
	messageIncompletePasswordChangeLogout        = middlewares.ErrorMessagePasswordChangeLogoutIncomplete
	messageIncompleteUserSessionsLogout          = middlewares.ErrorMessageUserSessionsLogoutIncomplete
	messageIncorrectPassword                     = middlewares.ErrorMessagePasswordIncorrect
	messageMFAValidationFailed                   = middlewares.ErrorMessageMFAValidationFailed
	messagePasswordWeak                          = middlewares.ErrorMessagePasswordPolicy
	messageTOTPConfigurationNotFound             = middlewares.ErrorMessageTOTPConfigurationNotFound
	messagePasswordBackendComplexity             = middlewares.ErrorMessagePasswordBackendComplexity
	messageExternalIdentityLoginFailed           = middlewares.ErrorMessageExternalIdentityLoginFailed
	messageExternalIdentityLinkFailed            = middlewares.ErrorMessageExternalIdentityLinkFailed
	messageExternalIdentityLinkNonePending       = middlewares.ErrorMessageExternalIdentityLinkNonePending
	messageExternalIdentityLinkConflict          = middlewares.ErrorMessageExternalIdentityLinkConflict
	messageExternalIdentityUnlinkFailed          = middlewares.ErrorMessageExternalIdentityUnlinkFailed
	messageInvalidRequest                        = middlewares.ErrorMessageInvalidRequest
	messageUserNotFound                          = middlewares.ErrorMessageUserNotFound
	messageUserAlreadyExists                     = middlewares.ErrorMessageUserAlreadyExists
	messageUsernameRequired                      = middlewares.ErrorMessageUserUsernameRequired
	messageUsernameInvalid                       = middlewares.ErrorMessageUserUsernameInvalid
	messageDisplayNameInvalid                    = middlewares.ErrorMessageUserDisplayNameInvalid
	messageGroupNameInvalid                      = middlewares.ErrorMessageGroupNameInvalid
	messageUserInvalid                           = middlewares.ErrorMessageUserInvalid
	messageInvalidEmailAddress                   = middlewares.ErrorMessageUserEmailInvalid
	messageEmailMultiple                         = middlewares.ErrorMessageUserEmailMultiple
	messageUserAttributeRequired                 = middlewares.ErrorMessageUserAttributeRequired
	messageIncompleteUserCreation                = middlewares.ErrorMessageUserCreateIncomplete
	messageUnableToUpdateUser                    = middlewares.ErrorMessageUserModifyFailed
	messageUnableToDeleteUser                    = middlewares.ErrorMessageUserDeleteFailed
	messageUserSelfPasswordChangeForbidden       = middlewares.ErrorMessageUserSelfPasswordChangeForbidden
	messageUserSelfDeleteForbidden               = middlewares.ErrorMessageUserSelfDeleteForbidden
	messageUserSelfDemoteForbidden               = middlewares.ErrorMessageUserSelfDemoteForbidden
	messageGroupProtected                        = middlewares.ErrorMessageGroupProtected
	messageGroupInUse                            = middlewares.ErrorMessageGroupInUse
	messageIncompleteUserDeletion                = middlewares.ErrorMessageUserDeleteIncomplete
	messageIncompleteUserPasswordChangeLogout    = middlewares.ErrorMessageUserPasswordLogoutIncomplete
	messageUpdateMaskInvalid                     = middlewares.ErrorMessageUserUpdateMaskInvalid
	messagePasswordModifyUnsupported             = middlewares.ErrorMessageUserPasswordModifyUnsupported
	messageUserSelfResetForbidden                = middlewares.ErrorMessageUserSelfResetForbidden
	messageUserSelfLogoutForbidden               = middlewares.ErrorMessageUserSelfLogoutForbidden
	messageIncompleteUserLogout                  = middlewares.ErrorMessageUserLogoutIncomplete
	messageUserNoEmail                           = middlewares.ErrorMessageUserNoEmail
	messageUnableToSendPasswordResetEmail        = middlewares.ErrorMessageUserPasswordResetEmailFailed
	messageGroupNotFound                         = middlewares.ErrorMessageGroupNotFound
	messageGroupAlreadyExists                    = middlewares.ErrorMessageGroupAlreadyExists
	messageGroupNameRequired                     = middlewares.ErrorMessageGroupNameRequired
	messageUnableToCreateGroup                   = middlewares.ErrorMessageGroupCreateFailed
)

const (
	messageInvalidEmail = "invalid email address"
)

const (
	flowNameOpenIDConnect = "openid_connect"

	flowOpenIDConnectSubFlowNameDeviceAuthorization = "device_authorization"
)

const (
	logFmtActionAuthentication = "authentication"
	logFmtActionRegistration   = "registration"

	logFmtErrParseRequestBody     = "Failed to parse %s request body"
	logFmtErrRegulationFail       = "Failed to perform %s authentication regulation for user '%s'"
	logFmtErrSessionRegenerate    = "Could not regenerate session during %s authentication for user '%s'"
	logFmtErrSessionSave          = "Could not save session with the %s during %s %s for user '%s'"
	logFmtErrObtainProfileDetails = "Could not obtain profile details during %s authentication for user '%s'"
	logFmtTraceProfileDetails     = "Profile details for user '%s' => groups: %s, emails %s"

	logFmtErrExternalIdentityCallback = "Error occurred handling an external identity callback"

	logFmtErrExternalIdentityInitiateLogin = "Error occurred handling a login which was initiated by a third party"

	logFmtErrExternalIdentityFrontChannelLogout = "Error occurred handling an external identity front-channel logout"
	logFmtErrExternalIdentityBackChannelLogout  = "Error occurred handling a Back-Channel Logout request of an external identity provider"
)

const (
	logFmtAuthzRedirect          = "Access to %s (method %s) is not authorized to user %s, responding with status code %d with location redirect to %s"
	logFmtAuthzForbiddenRedirect = "Access to %s (method %s) is forbidden to user %s, responding with status code %d with location redirect to %s"

	logFmtAuthorizationPrefix = "Authorization Request with id '%s' on client with id '%s' "

	logFmtErrConsentCantDetermineConsentMode = logFmtAuthorizationPrefix + "could not be processed: error occurred generating consent: client consent mode could not be reliably determined"

	logFmtConsentPrefix = logFmtAuthorizationPrefix + "using consent mode '%s' "

	logFmtErrConsentParseChallengeID     = logFmtConsentPrefix + "could not be processed: error occurred parsing the consent id (challenge) '%s': %+v"
	logFmtErrConsentPreConfLookup        = logFmtConsentPrefix + "had error looking up pre-configured consent sessions: %+v"
	logFmtErrConsentPreConfRowsClose     = logFmtConsentPrefix + "had error closing rows while looking up pre-configured consent sessions: %+v"
	logFmtErrConsentZeroID               = logFmtConsentPrefix + "could not be processed: the consent id had a zero value"
	logFmtErrConsentCantGetSubject       = logFmtConsentPrefix + "could not be processed: error occurred retrieving subject identifier for user '%s' and sector identifier '%s': %+v"
	logFmtWarnAuthorizationCodeInjection = "Authorization Request with id '%s' on client with id '%s' was issued an authorization code without the 'code_challenge' or 'nonce' parameters, so the client can't detect a code which was injected into it: it's recommended to enable Proof Key for Code Exchange in the client, a future version may reject these requests by default"

	logFmtErrConsentGenerateError = logFmtConsentPrefix + "could not be processed: error occurred %s consent: %+v"
	logFmtErrConsentMatchError    = logFmtConsentPrefix + "could not be processed: error occurred matching the consent session to the request"

	logFmtDbgConsentGenerate                  = logFmtConsentPrefix + "proceeding to generate a new consent session"
	logFmtDbgConsentAuthenticationSufficiency = logFmtConsentPrefix + "authentication level '%s' is %s for client level '%s'"
	logFmtDbgConsentRedirect                  = logFmtConsentPrefix + "is being redirected to '%s'"
	logFmtDbgConsentPreConfSuccessfulLookup   = logFmtConsentPrefix + "successfully looked up pre-configured consent with signature of client id '%s' and subject '%s' and scopes '%s' with id '%d'"
	logFmtDbgConsentPreConfUnsuccessfulLookup = logFmtConsentPrefix + "unsuccessfully looked up pre-configured consent with signature of client id '%s' and subject '%s' and scopes '%s' and audience '%s' and resource '%s'"
	logFmtDbgConsentPreConfTryingLookup       = logFmtConsentPrefix + "attempting to discover pre-configurations with signature of client id '%s' and subject '%s' and scopes '%s'"

	logFmtErrConsentWithIDCouldNotBeProcessed = logFmtConsentPrefix + "could not be processed: error occurred performing consent for consent session with id '%s': "

	logFmtErrConsentLookupLoadingSession        = logFmtErrConsentWithIDCouldNotBeProcessed + "error occurred while loading session: %+v"
	logFmtErrConsentSessionSubjectNotAuthorized = logFmtErrConsentWithIDCouldNotBeProcessed + "user '%s' with subject '%s' is not authorized to consent for subject '%s'"
	logFmtErrConsentCantGrant                   = logFmtErrConsentWithIDCouldNotBeProcessed + "the session does not appear to be valid for %s consent: either the subject is null, the consent has already been granted, or the consent session is a pre-configured session"
	logFmtErrConsentCantGrantPreConf            = logFmtErrConsentWithIDCouldNotBeProcessed + "the session does not appear to be valid for pre-configured consent: either the subject is null, the consent has been granted and is either not pre-configured, or the pre-configuration is expired"
	logFmtErrConsentCantGrantRejected           = logFmtErrConsentWithIDCouldNotBeProcessed + "the user explicitly rejected this consent session"
	logFmtErrConsentSaveSessionResponse         = logFmtErrConsentWithIDCouldNotBeProcessed + "error occurred saving consent session response: %+v"
	logFmtErrConsentSaveSession                 = logFmtErrConsentWithIDCouldNotBeProcessed + "error occurred saving consent session: %+v"
)

const (
	logFmtErrPasskeyAuthenticationChallengeGenerate     = "Error occurred generating a WebAuthn passkey authentication challenge: %s"
	logFmtErrPasskeyAuthenticationChallengeValidate     = "Error occurred validating a WebAuthn passkey authentication challenge: %s"
	logFmtErrPasskeyAuthenticationChallengeValidateUser = "Error occurred validating a WebAuthn passkey authentication challenge for user '%s': %s"
)

// Duo constants.
const (
	allow  = "allow"
	deny   = "deny"
	enroll = "enroll"
	auth   = "auth"
)

var ldapPasswordComplexityCodes = []string{
	"0000052D", "SynoNumber", "SynoMixedCase", "SynoExcludeNameDesc", "SynoSpecialChar",
}

var ldapPasswordComplexityErrors = []string{
	"LDAP Result Code 19 \"Constraint Violation\": Password fails quality checking policy",
	"LDAP Result Code 19 \"Constraint Violation\": Password is too young to change",
}

var ldapPasswordReuseErrors = []string{
	// OpenLDAP, servers/slapd/overlays/ppolicy.c.
	"Password is not being changed from existing value",
	"Password is in history of old passwords",

	// 389 Directory Server and therefore FreeIPA, ldap/servers/slapd/pw.c.
	"password in history",
}

var ldapPasswordTooYoungErrors = []string{
	// OpenLDAP, servers/slapd/overlays/ppolicy.c.
	"Password is too young to change",

	// 389 Directory Server and therefore FreeIPA, ldap/servers/slapd/pw.c.
	"within password minimum age",
}

const (
	errStrReqBodyParse                    = "error parsing the request body"
	errStrRespBody                        = "error occurred writing the response body"
	errStrUserSessionData                 = "error occurred retrieving the user session data"
	errStrUserSessionDataSave             = "error occurred saving the user session data"
	errStrExternalIdentityProviderUnknown = "the external provider is not configured"
	errStrSessionProvider                 = "error occurred retrieving the session provider"
)

const (
	titleUserSessionElevation  = "Confirm your identity"
	titleAdminSessionElevation = "Confirm your identity for administration"

	descriptionUserSessionElevation  = "user session elevation"
	descriptionAdminSessionElevation = "administrator session elevation"
)

const (
	timeoutExternalIdentityFlow    = time.Minute * 3
	timeoutExternalIdentityPending = time.Minute * 15

	lifespanExternalIdentityLogout = time.Minute * 5
)

const (
	pathRoot                             = "/"
	pathExternalIdentityLinkedAccounts   = "/settings/external-identity"
	pathExternalIdentityLink             = "/external-identity/link"
	pathExternalIdentityError            = pathRoot + "?" + queryArgExternalIdentityError + "=true"
	pathExternalIdentitySharedCallback   = "/api/identity/callback"
	pathExternalIdentityPostLogout       = "/api/oidc/post-logout"
	pathFmtExternalIdentityInitiateLogin = "/api/oidc/initiate-login/%s"
	pathFmtExternalIdentityCallback      = "/api/identity/%s/callback"
)

var (
	errUserAnonymous                     = errors.New("user is anonymous")
	errUserIsAlreadyAuthenticated        = errors.New("user is already authenticated")
	errUserOpenIDConnectSessionsNotEnded = errors.New("error ending the OpenID Connect sessions")
)

const (
	cookieNameOAuth2AuthorizationBounce   = "authelia_authorization_bounce"
	cookieValueOAuth2AuthorizationBounce  = "1"
	cookieMaxAgeOAuth2AuthorizationBounce = 60

	headerSecFetchSite            = "Sec-Fetch-Site"
	headerXFAPIInteractionID      = "X-Fapi-Interaction-Id"
	headerSecFetchMode            = "Sec-Fetch-Mode"
	headerSecFetchDest            = "Sec-Fetch-Dest"
	valueSecFetchSiteCrossSite    = "cross-site"
	valueSecFetchModeNavigate     = "navigate"
	valueSecFetchDestDocument     = "document"
	valueReferrerPolicyNoReferrer = "no-referrer"
	valueContentTypeTextHTML      = "text/html; charset=utf-8"
)

const (
	fmtCSPCheckSessionIFrame = "default-src 'none'; script-src 'nonce-%s'; connect-src 'self'; base-uri 'none'; frame-ancestors *"

	headerCrossOriginEmbedderPolicy = "Cross-Origin-Embedder-Policy"
	valueCrossOriginResourcePolicy  = "cross-origin"
	valueCrossOriginEmbedderPolicy  = "require-corp"

	queryArgOrigin = "origin"
)

const tmplSourceOAuth2AuthorizationBounce = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="0;url={{ .Target }}">
<title>Authelia</title>
</head>
<body>
<a href="{{ .Target }}">Continue</a>
</body>
</html>
`

var tmplOAuth2AuthorizationBounce = template.Must(template.New("bounce").Parse(tmplSourceOAuth2AuthorizationBounce))

const (
	oidcFrontendEndpointPathLogout = "/logout"
	oidcEndSessionLifespan         = time.Minute * 5
	oidcEndSessionMaxBodySize      = 1 << 20
	oidcEndSessionMaxStateLength   = 2048
)

const headerClearSiteData = "Clear-Site-Data"

const (
	errDescriptionBearerTokenInvalid = "The access token is expired, revoked, malformed, or invalid for other reasons. The client can obtain a new access token and try again."
)

const (
	logoutTriggerUser                     = "user"
	logoutTriggerClient                   = "client"
	logoutTriggerPasswordChange           = "password_change"
	logoutTriggerPasswordReset            = "password_reset"
	logoutTriggerExternalIdentity         = "external_identity"
	logoutTriggerExternalIdentityUnlinked = "external_identity_unlinked"
)

var (
	externalIdentityCallbackRelayParameters = []string{queryArgResponse, queryArgCode, queryArgState, queryArgISS, queryArgError, queryArgErrorDescription, queryArgErrorHint, formArgAccessToken, formArgIDToken, formArgTokenType, formArgExpiresIn, formArgScope, formArgSessionState}
)
