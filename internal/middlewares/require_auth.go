// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"fmt"
	"slices"

	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

// Require1FA check if user has enough permissions to execute the next handler.
func Require1FA(next RequestHandler) RequestHandler {
	return func(ctx *AutheliaCtx) {
		if s, err := ctx.GetSession(); err != nil || s.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) < authentication.OneFactor {
			ctx.ReplyForbidden()
			return
		}

		next(ctx)
	}
}

// RequireAdminUser checks if user has the correct admin group to execute the next handler.
func RequireAdminUser(next RequestHandler) RequestHandler {
	return func(ctx *AutheliaCtx) {
		adminGroup := ctx.Configuration.Administration.AdminGroup

		s, err := ctx.GetSession()
		if err != nil {
			ctx.ReplyForbidden()
			return
		}

		if s.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) < authentication.OneFactor {
			ctx.ReplyForbidden()
			return
		}

		var details *authentication.UserDetails

		if details, err = ctx.GetUserProvider().GetDetails(s.Username); err != nil || details == nil {
			ctx.Logger.WithError(err).WithFields(map[string]any{"username": s.Username}).Error("Error occurred loading the user details while checking the administrator group membership.")

			ctx.ReplyForbidden()

			return
		}

		if !slices.Contains(details.Groups, adminGroup) {
			ctx.Logger.WithFields(map[string]any{"username": s.Username}).Debug("The user is not a member of the administrator group.")

			ctx.ReplyForbidden()

			return
		}

		next(ctx)
	}
}

// RequireAdminElevated requires the user to be a member of the administrator group, to have recently authenticated
// as required by the administrator elevated session, to have performed second factor authentication when required, and
// to have a valid administrator elevation. The group membership is always checked against the uncached user details.
func RequireAdminElevated(next RequestHandler) RequestHandler {
	return func(ctx *AutheliaCtx) {
		userSession, err := ctx.GetSession()
		if err != nil {
			ctx.Logger.WithError(err).Error("Error occurred attempting to lookup user session during an administrator elevation check.")

			replyAdminElevatedForbidden(ctx, AdminElevatedForbiddenResponse{FirstFactor: true})

			return
		}

		level := userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA)

		if level < authentication.OneFactor {
			ctx.Logger.Warn("An anonymous user attempted to access an administrator elevated protected endpoint.")

			replyAdminElevatedForbidden(ctx, AdminElevatedForbiddenResponse{FirstFactor: true})

			return
		}

		if !isAdminUserUncached(ctx, &userSession) {
			ctx.ReplyForbidden()

			return
		}

		if state := GetAdminReauthenticationState(ctx, &userSession); state.Required {
			ctx.Logger.WithFields(map[string]any{"username": userSession.Username}).Info("The administrator session elevation was not checked as the user must reauthenticate.")

			replyAdminElevatedForbidden(ctx, AdminElevatedForbiddenResponse{Reauthentication: true})

			return
		}

		if ctx.Configuration.Administration.ElevatedSession.RequireSecondFactor && level < authentication.TwoFactor {
			ctx.Logger.WithFields(map[string]any{"username": userSession.Username}).Info("The administrator session elevation was not checked as the user must have also performed second factor authentication.")

			replyAdminElevatedForbidden(ctx, AdminElevatedForbiddenResponse{SecondFactor: true})

			return
		}

		if !isAdminElevationValid(ctx, &userSession) {
			replyAdminElevatedForbidden(ctx, AdminElevatedForbiddenResponse{AdminElevation: true})

			return
		}

		next(ctx)
	}
}

func isAdminUserUncached(ctx *AutheliaCtx, userSession *session.UserSession) (admin bool) {
	details, err := ctx.GetUserProvider().GetDetails(userSession.Username)

	switch {
	case err != nil || details == nil:
		ctx.Logger.WithError(err).WithFields(map[string]any{"username": userSession.Username}).Error("Error occurred loading the user details during an administrator elevation check.")
	case !slices.Contains(details.Groups, ctx.Configuration.Administration.AdminGroup):
		ctx.Logger.WithFields(map[string]any{"username": userSession.Username}).Warn("A user who is not a member of the administrator group attempted to access an administrator elevated protected endpoint.")
	default:
		return true
	}

	if userSession.Elevations.Admin != nil {
		destroyAdminElevation(ctx, userSession)
	}

	return false
}

func isAdminElevationValid(ctx *AutheliaCtx, userSession *session.UserSession) (valid bool) {
	if userSession.Elevations.Admin == nil {
		return false
	}

	valid = true

	if ctx.GetClock().Now().After(userSession.Elevations.Admin.Expires) {
		valid = false

		ctx.Logger.WithFields(map[string]any{"username": userSession.Username, "expired": userSession.Elevations.Admin.Expires.Unix()}).Info("The administrator session elevation was expired. It will be destroyed and the users access will be forbidden.")
	}

	if !ctx.RemoteIP().Equal(userSession.Elevations.Admin.RemoteIP) {
		valid = false

		ctx.Logger.WithFields(map[string]any{"username": userSession.Username, "expected_ip": userSession.Elevations.Admin.RemoteIP.String()}).Warn("The administrator session elevation did not have a matching IP. It will be destroyed and the users access will be forbidden.")
	}

	if !valid {
		destroyAdminElevation(ctx, userSession)

		return false
	}

	var err error

	if valid, err = IsAdminElevationRecordValid(ctx, userSession); err != nil {
		ctx.Logger.WithError(err).WithFields(map[string]any{"username": userSession.Username}).Error("Error occurred loading the administrator session elevation record. The users access will be forbidden.")

		return false
	}

	if !valid {
		ctx.Logger.WithFields(map[string]any{"username": userSession.Username}).Warn("The administrator session elevation was revoked or is otherwise no longer valid. It will be destroyed and the users access will be forbidden.")

		userSession.Elevations.Admin = nil

		destroyAdminElevation(ctx, userSession)
	}

	return valid
}

// IsAdminElevationRecordValid checks the stored record of the administrator session elevation of a user session. The
// record is the one-time code consumed to create the elevation, and it's only valid if it exists, was issued to the
// user of the session for an administrator session elevation, was consumed, and has not been revoked. An error is only
// returned when the record could not be loaded.
func IsAdminElevationRecordValid(ctx *AutheliaCtx, userSession *session.UserSession) (valid bool, err error) {
	if userSession.Elevations.Admin == nil {
		return false, nil
	}

	var code *model.OneTimeCode

	if code, err = ctx.Providers.StorageProvider.LoadOneTimeCodeByID(ctx, userSession.Elevations.Admin.ID); err != nil {
		return false, err
	}

	if code == nil {
		return false, nil
	}

	return code.Intent == model.OTCIntentAdminSessionElevation && code.Username == userSession.Username &&
		code.ConsumedAt.Valid && !code.RevokedAt.Valid, nil
}

// RevokeAdminElevation revokes the stored record of the administrator session elevation of a user session and removes
// the elevation from the user session. The elevation is removed even when revoking the record fails, and the user
// session is not saved.
func RevokeAdminElevation(ctx *AutheliaCtx, userSession *session.UserSession) (err error) {
	if userSession.Elevations.Admin == nil {
		return nil
	}

	id := userSession.Elevations.Admin.ID

	userSession.Elevations.Admin = nil

	if err = ctx.Providers.StorageProvider.RevokeOneTimeCodeByID(ctx, id, model.NewIP(ctx.RemoteIP())); err != nil {
		return fmt.Errorf("error revoking the administrator session elevation record: %w", err)
	}

	return nil
}

func destroyAdminElevation(ctx *AutheliaCtx, userSession *session.UserSession) {
	if err := RevokeAdminElevation(ctx, userSession); err != nil {
		ctx.Logger.WithError(err).WithFields(map[string]any{"username": userSession.Username}).Error("Error occurred trying to revoke the administrator session elevation.")
	}

	if err := ctx.SaveSession(userSession); err != nil {
		ctx.Logger.WithError(err).Error("Error occurred trying to save the user session after destroying the administrator session elevation.")
	}
}

func replyAdminElevatedForbidden(ctx *AutheliaCtx, response AdminElevatedForbiddenResponse) {
	_ = ctx.ReplyJSON(OKResponse{Status: "KO", Data: response}, fasthttp.StatusForbidden)
}

// RequireElevated requires various elevation criteria.
func RequireElevated(next RequestHandler) RequestHandler {
	return requireElevated(next, IsElevationSecondFactorRequired)
}

// RequireElevatedSecondFactor is RequireElevated which always requires second factor authentication from a user who has a
// second factor method, regardless of the configuration.
//
// It's for the endpoints which end the other sessions of the user. An elevated session may only prove access to the
// mailbox of the user, which is also all a password reset proves, so somebody with nothing else could sign them out.
//
// ASVS v5.0.0-7.5.2: ending every session needs a further factor from a user who has a second one.
func RequireElevatedSecondFactor(next RequestHandler) RequestHandler {
	return requireElevated(next, HasSecondFactorMethod)
}

func requireElevated(next RequestHandler, required func(ctx *AutheliaCtx, username string) (required bool, err error)) RequestHandler {
	return func(ctx *AutheliaCtx) {
		var (
			userSession session.UserSession
			err         error
		)
		if userSession, err = ctx.GetSession(); err != nil {
			ctx.Logger.WithError(err).Error("Error occurred attempting to lookup user session during an elevation check.")

			if err = ctx.ReplyJSON(OKResponse{Status: "KO", Data: ElevatedForbiddenResponse{FirstFactor: true}}, fasthttp.StatusForbidden); err != nil {
				ctx.Logger.WithError(err).Error("Error occurred encoding JSON response during an elevation check.")
			}

			return
		}

		if userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA) < authentication.OneFactor {
			ctx.Logger.Warn("An anonymous user attempted to access an elevated protected endpoint.")

			if err = ctx.ReplyJSON(OKResponse{Status: "KO", Data: ElevatedForbiddenResponse{FirstFactor: true}}, fasthttp.StatusForbidden); err != nil {
				ctx.Logger.WithError(err).Error("Error occurred encoding JSON response during an elevation check.")
			}

			return
		}

		if !handleRequireElevatedShouldDoNext(ctx, &userSession, required) {
			return
		}

		next(ctx)
	}
}

// RequireElevatedOrPasswordChangeRequired is RequireElevatedSecondFactor which additionally admits a session held at sign in
// pending a required password change.
//
// Such a session deliberately holds no authentication level, so RequireElevatedSecondFactor alone would refuse it and the user
// would have no way to perform the change they are being held for. It is applied to the password change endpoint
// only: it must never guard the credential registration endpoints, where a held session would let somebody with an
// administrator issued password enroll or remove a second factor without ever completing authentication.
func RequireElevatedOrPasswordChangeRequired(next RequestHandler) RequestHandler {
	elevated := RequireElevatedSecondFactor(next)

	return func(ctx *AutheliaCtx) {
		userSession, err := ctx.GetSession()
		if err == nil && userSession.IsPasswordChangeRequired() {
			next(ctx)

			return
		}

		elevated(ctx)
	}
}

// IsElevationSecondFactorRequired returns true when the user must perform second factor authentication before an elevated
// session can be used, which is when the configuration requires it and the user has a second factor method. It returns
// an error when it can't be determined if the user has one, which must be handled as if it's required.
func IsElevationSecondFactorRequired(ctx *AutheliaCtx, username string) (required bool, err error) {
	if !ctx.Configuration.IdentityValidation.ElevatedSession.RequireSecondFactor {
		return false, nil
	}

	info, err := ctx.Providers.StorageProvider.LoadUserInfo(ctx, username)
	if err != nil {
		return true, err
	}

	return info.HasTOTP || info.HasWebAuthn || info.HasDuo || (info.HasMobileApp && !ctx.Configuration.MobileCredential.DisableSignIn), nil
}

// HasSecondFactorMethod returns true when the user has a second factor method which isn't disabled by the configuration. It
// returns an error when it can't be determined, which must be handled as if they have one.
//
// A WebAuthn credential counts on every domain, including one WebAuthn isn't available on, otherwise the domain could be
// chosen to avoid it.
func HasSecondFactorMethod(ctx *AutheliaCtx, username string) (has bool, err error) {
	info, err := ctx.Providers.StorageProvider.LoadUserInfo(ctx, username)
	if err != nil {
		return true, err
	}

	return HasSecondFactorMethodInfo(ctx, info), nil
}

// HasSecondFactorMethodInfo is HasSecondFactorMethod for a user whose information was already loaded.
func HasSecondFactorMethodInfo(ctx *AutheliaCtx, info model.UserInfo) (has bool) {
	return (info.HasTOTP && !ctx.Configuration.TOTP.Disable) ||
		(info.HasWebAuthn && !ctx.Configuration.WebAuthn.Disable) ||
		(info.HasDuo && !ctx.Configuration.DuoAPI.Disable) ||
		(info.HasMobileApp && isMobileCredentialSignInEnabled(ctx))
}

func isMobileCredentialSignInEnabled(ctx *AutheliaCtx) bool {
	return !ctx.Configuration.MobileCredential.Disable && !ctx.Configuration.MobileCredential.DisableSignIn
}

func handleRequireElevatedShouldDoNext(ctx *AutheliaCtx, userSession *session.UserSession, check func(ctx *AutheliaCtx, username string) (required bool, err error)) (doNext bool) {
	var err error

	level := userSession.AuthenticationLevel(ctx.Configuration.WebAuthn.EnablePasskey2FA)

	if ctx.Configuration.IdentityValidation.ElevatedSession.SkipSecondFactor && level >= authentication.TwoFactor {
		ctx.Logger.WithFields(map[string]any{"user": userSession.Username}).Trace("The user session elevation was not checked as the user has performed second factor authentication and the policy to skip this is enabled.")

		return true
	}

	if level < authentication.TwoFactor {
		var required bool

		if required, err = check(ctx, userSession.Username); err != nil {
			ctx.Logger.WithError(err).Error("Error occurred attempting to lookup user information during a elevation check.")

			if err = ctx.ReplyJSON(OKResponse{Status: "KO", Data: ElevatedForbiddenResponse{SecondFactor: true}}, fasthttp.StatusForbidden); err != nil {
				ctx.Logger.WithError(err).Error("Error occurred encoding JSON response during an elevation check.")
			}

			return
		}

		if required {
			ctx.Logger.WithFields(map[string]any{"user": userSession.Username}).Info("The user session elevation was not checked as the user must have also performed second factor authentication.")

			if err = ctx.ReplyJSON(OKResponse{Status: "KO", Data: ElevatedForbiddenResponse{SecondFactor: true}}, fasthttp.StatusForbidden); err != nil {
				ctx.Logger.WithError(err).Error("Error occurred encoding JSON response during an elevation check.")
			}

			return
		}
	}

	if userSession.Elevations.User == nil {
		if err = ctx.ReplyJSON(OKResponse{Status: "KO", Data: ElevatedForbiddenResponse{Elevation: true}}, fasthttp.StatusForbidden); err != nil {
			ctx.Logger.WithError(err).Error("Error occurred encoding JSON response during an elevation check.")
		}

		return
	}

	return handleRequireElevatedShouldDoNextValidate(ctx, userSession)
}

func handleRequireElevatedShouldDoNextValidate(ctx *AutheliaCtx, userSession *session.UserSession) (doNext bool) {
	var err error

	invalid := false

	if ctx.GetClock().Now().After(userSession.Elevations.User.Expires) {
		invalid = true

		ctx.Logger.WithFields(map[string]any{"user": userSession.Username, "expired": userSession.Elevations.User.Expires.Unix()}).Info("The user session elevation was expired. It will be destroyed and the users access will be forbidden.")
	}

	if !ctx.RemoteIP().Equal(userSession.Elevations.User.RemoteIP) {
		if ctx.Configuration.IdentityValidation.ElevatedSession.DisableRemoteIPCheck {
			ctx.Logger.WithFields(map[string]any{"user": userSession.Username, "expected_ip": userSession.Elevations.User.RemoteIP.String()}).Warn("The user session elevation did not have a matching IP. The remote IP check is disabled so it has been ignored.")
		} else {
			invalid = true

			ctx.Logger.WithFields(map[string]any{"user": userSession.Username, "expected_ip": userSession.Elevations.User.RemoteIP.String()}).Warn("The user session elevation did not have a matching IP. It will be destroyed and the users access will be forbidden.")
		}
	}

	if invalid {
		userSession.Elevations.User = nil

		if err = ctx.SaveSession(userSession); err != nil {
			ctx.Logger.WithError(err).Error("Error occurred trying to save the user session after a policy constraint violation occurred.")
		}

		if err = ctx.ReplyJSON(OKResponse{Status: "KO", Data: ElevatedForbiddenResponse{Elevation: true}}, fasthttp.StatusForbidden); err != nil {
			ctx.Logger.WithError(err).Error("Error occurred encoding JSON response during an elevation check.")
		}

		return
	}

	return true
}
