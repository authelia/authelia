// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/middlewares"
)

// ConfigurationGET get the configuration accessible to authenticated users.
func ConfigurationGET(ctx *middlewares.AutheliaCtx) {
	body := configurationBody{
		AvailableMethods:       make(MethodList, 0, 3),
		PasswordChangeDisabled: false,
		PasswordResetDisabled:  false,
	}

	if secondFactorUsable(ctx) {
		body.AvailableMethods = ctx.AvailableSecondFactorMethods()
	}

	body.PasswordChangeDisabled = ctx.Configuration.AuthenticationBackend.PasswordChange.Disable
	body.PasswordResetDisabled = ctx.Configuration.AuthenticationBackend.PasswordReset.Disable
	body.RecoveryCodesDisabled = ctx.Configuration.RecoveryCodes.Disable

	ctx.Logger.WithFields(
		map[string]any{
			"available_methods":        body.AvailableMethods,
			"password_change_disabled": body.PasswordChangeDisabled,
			"password_reset_disabled":  body.PasswordResetDisabled,
			"recovery_codes_disabled":  body.RecoveryCodesDisabled,
		}).Trace("Authelia configuration requested")

	if err := ctx.SetJSONBody(body); err != nil {
		ctx.Logger.Errorf("Unable to set configuration response in body: %s", err)
	}
}

// SupportsStandaloneGroupManagement checks if the user provider supports standalone group management.
// File-based providers do not support standalone groups; groups are managed as user attributes.
func SupportsStandaloneGroupManagement(ctx *middlewares.AutheliaCtx) bool {
	_, isFileProvider := ctx.Providers.UserProvider.(*authentication.FileUserProvider)
	return !isFileProvider
}

func secondFactorUsable(ctx *middlewares.AutheliaCtx) bool {
	if ctx.Providers.Authorizer.IsSecondFactorEnabled() {
		return true
	}

	elevation := ctx.Configuration.IdentityValidation.ElevatedSession

	return elevation.RequireSecondFactor || elevation.SkipSecondFactor
}
