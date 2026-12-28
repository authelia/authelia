// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	oauthelia2 "authelia.com/provider/oauth2"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/session"
)

// MethodList is the list of available methods.
type MethodList = []string

type bodyGETExternalIdentityProviders struct {
	Providers []bodyExternalIdentityProvider `json:"providers"`
}

type bodyExternalIdentityProvider struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	LogoURI string `json:"logo_uri,omitempty"`
}

type bodyPOSTExternalIdentityStart struct {
	TargetURL      string `json:"targetURL"`
	RequestMethod  string `json:"requestMethod"`
	KeepMeLoggedIn bool   `json:"keepMeLoggedIn"`
	Language       string `json:"language"`
	FlowID         string `json:"flowID"`
	Flow           string `json:"flow"`
	SubFlow        string `json:"subflow"`
	UserCode       string `json:"userCode"`
}

type bodyPOSTExternalIdentityStartResponse struct {
	AuthorizationURL string `json:"authorization_url"`
}

type bodyGETExternalIdentityLinks struct {
	Links   []bodyExternalIdentityLink   `json:"links"`
	Pending *bodyExternalIdentityPending `json:"pending,omitempty"`
}

type bodyExternalIdentityLink struct {
	ID             int        `json:"id"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
	Provider       string     `json:"provider"`
	ProviderName   string     `json:"provider_name"`
	Issuer         string     `json:"issuer"`
	Subject        string     `json:"subject"`
	RemoteUsername string     `json:"remote_username,omitempty"`
	Invalid        bool       `json:"invalid,omitempty"`
}

type bodyExternalIdentityPending struct {
	Provider       string `json:"provider"`
	ProviderName   string `json:"provider_name"`
	Issuer         string `json:"issuer"`
	Subject        string `json:"subject"`
	RemoteUsername string `json:"remote_username,omitempty"`
	DisplayName    string `json:"display_name,omitempty"`
	Email          string `json:"email,omitempty"`
}

type configurationBody struct {
	AvailableMethods       MethodList `json:"available_methods"`
	PasswordChangeDisabled bool       `json:"password_change_disabled"`
	PasswordResetDisabled  bool       `json:"password_reset_disabled"`
	RecoveryCodesDisabled  bool       `json:"recovery_codes_disabled"`
}

type bodyOAuth2ConsentUserCode struct {
	UserCode string `json:"user_code"`
}

type bodySignTOTPRequest struct {
	Token     string `json:"token" valid:"required"`
	TargetURL string `json:"targetURL"`
	FlowID    string `json:"flowID"`
	Flow      string `json:"flow"`
	SubFlow   string `json:"subflow"`
	UserCode  string `json:"userCode"`
}

type bodyRegisterTOTP struct {
	Algorithm string `json:"algorithm"`
	Length    int64  `json:"length"`
	Period    int    `json:"period"`
}

type bodyRegisterFinishTOTP struct {
	Token string `json:"token" valid:"required"`
}

type bodySignRecoveryCodeRequest struct {
	Code      string `json:"code" valid:"required"`
	TargetURL string `json:"targetURL"`
	FlowID    string `json:"flowID"`
	Flow      string `json:"flow"`
	SubFlow   string `json:"subflow"`
	UserCode  string `json:"userCode"`
}

type bodySignWebAuthnRequest struct {
	TargetURL string `json:"targetURL"`
	FlowID    string `json:"flowID"`
	Flow      string `json:"flow"`
	SubFlow   string `json:"subflow"`
	UserCode  string `json:"userCode"`

	Response json.RawMessage `json:"response"`
}

type bodySignPasskeyRequest struct {
	TargetURL      string `json:"targetURL"`
	RequestMethod  string `json:"requestMethod"`
	KeepMeLoggedIn *bool  `json:"keepMeLoggedIn"`
	FlowID         string `json:"flowID"`
	Flow           string `json:"flow"`
	SubFlow        string `json:"subflow"`
	UserCode       string `json:"userCode"`

	Response json.RawMessage `json:"response"`
}

type bodyGETUserSessionElevate struct {
	RequireSecondFactor bool `json:"require_second_factor"`
	SkipSecondFactor    bool `json:"skip_second_factor"`
	CanSkipSecondFactor bool `json:"can_skip_second_factor"`

	// RequireSecondFactorSessions is true when the user must perform second factor authentication to end their other
	// sessions, which includes changing their password, even when it isn't required to elevate the session.
	RequireSecondFactorSessions bool `json:"require_second_factor_sessions"`
	FactorKnowledge             bool `json:"factor_knowledge"`
	Elevated                    bool `json:"elevated"`
	Expires                     int  `json:"expires"`
}

type bodyPOSTUserSessionElevate struct {
	DeleteID string `json:"delete_id"`
}

type bodyPUTUserSessionElevate struct {
	OneTimeCode string `json:"otc"`
}

type bodyGETAdminSessionElevation struct {
	Elevated                bool     `json:"elevated"`
	Expires                 int      `json:"expires"`
	SecondFactor            bool     `json:"second_factor"`
	HasSecondFactor         bool     `json:"has_second_factor"`
	RequireReauthentication bool     `json:"require_reauthentication"`
	ReauthenticationMethods []string `json:"reauthentication_methods"`
}

type bodyPOSTAdminSessionElevation struct {
	DeleteID string `json:"delete_id"`
}

type bodyPUTAdminSessionElevation struct {
	OneTimeCode string `json:"otc"`
}

type bodyRegisterWebAuthnPUTRequest struct {
	Description string `json:"description"`
}

type bodyEditWebAuthnCredentialRequest struct {
	Description string `json:"description"`
}

type bodySignDuoRequest struct {
	TargetURL string `json:"targetURL"`
	Passcode  string `json:"passcode"`
	FlowID    string `json:"flowID"`
	Flow      string `json:"flow"`
	SubFlow   string `json:"subflow"`
	UserCode  string `json:"userCode"`
}

type bodyPreferred2FAMethod struct {
	Method string `json:"method" valid:"required"`
}

type bodyFirstFactorRequest struct {
	Username       string `json:"username" valid:"required"`
	Password       string `json:"password" valid:"required"`
	TargetURL      string `json:"targetURL"`
	RequestMethod  string `json:"requestMethod"`
	KeepMeLoggedIn *bool  `json:"keepMeLoggedIn"`
	FlowID         string `json:"flowID"`
	Flow           string `json:"flow"`
	SubFlow        string `json:"subflow"`
	UserCode       string `json:"userCode"`
}

type bodySecondFactorPasswordRequest struct {
	Password  string `json:"password" valid:"required"`
	TargetURL string `json:"targetURL"`
	FlowID    string `json:"flowID"`
	Flow      string `json:"flow"`
	SubFlow   string `json:"subflow"`
	UserCode  string `json:"userCode"`
}

type bodyFirstFactorReauthenticateRequest struct {
	Password      string `json:"password" valid:"required"`
	TargetURL     string `json:"targetURL"`
	RequestMethod string `json:"requestMethod"`
	FlowID        string `json:"flowID"`
	Flow          string `json:"flow"`
	SubFlow       string `json:"subflow"`
	UserCode      string `json:"userCode"`
}

type bodyLogout struct {
	TargetURL string `json:"targetURL"`

	RestoreURL string `json:"restoreURL"`

	FlowID    string `json:"flowID"`
	Confirmed bool   `json:"confirmed"`
}

type bodyLogoutResponse struct {
	SafeTargetURL          bool     `json:"safeTargetURL"`
	RedirectURL            string   `json:"redirectURL,omitempty"`
	FrontChannelLogoutURIs []string `json:"frontChannelLogoutURIs,omitempty"`

	OtherDomains bool `json:"otherDomains,omitzero"`

	// ProviderName is the name of the external identity provider the RedirectURL signs the user out of.
	ProviderName string `json:"providerName,omitempty"`
}

type bodyLogoutPendingResponse struct {
	Pending bool `json:"pending"`

	Mismatch     bool   `json:"mismatch,omitzero"`
	ClientID     string `json:"clientID,omitempty"`
	ClientName   string `json:"clientName,omitempty"`
	RedirectHost string `json:"redirectHost,omitempty"`

	ReturnURL string `json:"returnURL,omitempty"`

	// ProviderName is the name of the external identity provider the user is also signed out of if they confirm the
	// logout. It's present whether or not a logout is pending.
	ProviderName string `json:"providerName,omitempty"`
}

type checkURIWithinDomainRequestBody struct {
	URI string `json:"uri"`
}

type checkURIWithinDomainResponseBody struct {
	OK bool `json:"ok"`
}

type redirectResponse struct {
	Redirect string `json:"redirect"`
}

// TOTPKeyResponse is the model of response that is sent to the client up successful identity verification.
type TOTPKeyResponse struct {
	Base32Secret string `json:"base32_secret"`
	OTPAuthURL   string `json:"otpauth_url"`
}

// DuoDeviceBody the selected Duo device and method.
type DuoDeviceBody struct {
	Device string `json:"device" valid:"required"`
	Method string `json:"method" valid:"required"`
}

// DuoDevice represents Duo devices and methods.
type DuoDevice struct {
	Device       string   `json:"device"`
	DisplayName  string   `json:"display_name"`
	Capabilities []string `json:"capabilities"`
}

// DuoDevicesResponse represents all available user devices and methods, the user's preferred device and method selections, and an optional enrollment url.
type DuoDevicesResponse struct {
	Result          string      `json:"result" valid:"required"`
	Devices         []DuoDevice `json:"devices,omitempty"`
	EnrollURL       string      `json:"enroll_url,omitempty"`
	PreferredDevice string      `json:"preferred_device,omitempty"`
	PreferredMethod string      `json:"preferred_method,omitempty"`
}

// DuoSignResponse represents a result of the preauth and or auth call with further optional info.
type DuoSignResponse struct {
	Result    string      `json:"result" valid:"required"`
	Devices   []DuoDevice `json:"devices,omitempty"`
	Redirect  string      `json:"redirect,omitempty"`
	EnrollURL string      `json:"enroll_url,omitempty"`
}

// StateResponse represents the response sent by the state endpoint.
type StateResponse struct {
	Username              string               `json:"username"`
	AuthenticationLevel   authentication.Level `json:"authentication_level"`
	FactorKnowledge       bool                 `json:"factor_knowledge"`
	DefaultRedirectionURL string               `json:"default_redirection_url,omitempty"`

	PasswordChangeRequired bool `json:"password_change_required,omitempty"`
}

type resetPasswordStep1RequestBody struct {
	Username string `json:"username"`
}

type resetPasswordStep2RequestBody struct {
	Password string `json:"password"`
}

type bodyRequestPasswordResetDELETE struct {
	Token string `json:"token"`
}

type changePasswordRequestBody struct {
	Username    string `json:"username"`
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`

	// LogoutEverywhere also revokes every access token and refresh token of the user including those granted offline
	// access. The current session is left for the sign out page to end, as that's what performs the Front-Channel Logout.
	LogoutEverywhere bool `json:"logout_everywhere"`
}

type bodyPOSTUserSessionsLogout struct {
	// LogoutEverywhere also revokes every access token and refresh token of the user including those granted offline
	// access. The current session is left for the sign out page to end, as that's what performs the Front-Channel Logout.
	LogoutEverywhere bool `json:"logout_everywhere"`
}

// PasswordPolicyBody represents the response sent by the password reset step 2.
type PasswordPolicyBody struct {
	Mode             string `json:"mode"`
	MinLength        int    `json:"min_length"`
	MaxLength        int    `json:"max_length"`
	MinScore         int    `json:"min_score"`
	RequireUppercase bool   `json:"require_uppercase"`
	RequireLowercase bool   `json:"require_lowercase"`
	RequireNumber    bool   `json:"require_number"`
	RequireSpecial   bool   `json:"require_special"`
}

type handlerAuthorizationConsent func(
	ctx *middlewares.AutheliaCtx, issuer *url.URL, client oidc.Client,
	userSession session.UserSession, details *authentication.UserDetailsExtended, subject uuid.UUID,
	rw http.ResponseWriter, r *http.Request,
	requester oauthelia2.Requester) (consent *model.OAuth2ConsentSession, handled bool)

type oauth2AuthorizationBounceData struct {
	Target string
}
