// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"errors"
	"fmt"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

// ValidateIdentityValidation validates and updates the IdentityValidation configuration.
func ValidateIdentityValidation(config *schema.Configuration, validator *schema.StructValidator) {
	if config.IdentityValidation.ResetPassword.JWTExpiration <= 0 {
		config.IdentityValidation.ResetPassword.JWTExpiration = schema.DefaultIdentityValidation.ResetPassword.JWTExpiration
	}

	switch {
	case len(config.IdentityValidation.ResetPassword.JWTAlgorithm) == 0:
		config.IdentityValidation.ResetPassword.JWTAlgorithm = schema.DefaultIdentityValidation.ResetPassword.JWTAlgorithm
	case !utils.IsStringInSlice(config.IdentityValidation.ResetPassword.JWTAlgorithm, validIdentityValidationJWTAlgorithms):
		validator.Push(fmt.Errorf(errFmtIdentityValidationResetPasswordJWTAlgorithm, utils.StringJoinOr(validIdentityValidationJWTAlgorithms), config.IdentityValidation.ResetPassword.JWTAlgorithm))
	}

	if len(config.IdentityValidation.ResetPassword.JWTSecret) == 0 {
		switch {
		case !config.AuthenticationBackend.PasswordReset.Disable:
			validator.Push(errors.New(errFmtIdentityValidationResetPasswordJWTSecret))
		case config.Administration.IsUserManagementEnabled():
			validator.Push(errors.New(errFmtIdentityValidationResetPasswordJWTSecretUserManagement))
		}
	}

	if config.IdentityValidation.ElevatedSession.CodeLifespan <= 0 {
		config.IdentityValidation.ElevatedSession.CodeLifespan = schema.DefaultIdentityValidation.ElevatedSession.CodeLifespan
	}

	if config.IdentityValidation.ElevatedSession.ElevationLifespan <= 0 {
		config.IdentityValidation.ElevatedSession.ElevationLifespan = schema.DefaultIdentityValidation.ElevatedSession.ElevationLifespan
	}

	if config.IdentityValidation.ElevatedSession.Characters < 6 || config.IdentityValidation.ElevatedSession.Characters > 12 {
		validator.Push(fmt.Errorf(errFmtIdentityValidationElevatedSessionCharacterLength, config.IdentityValidation.ElevatedSession.Characters))
	}

	if config.IdentityValidation.ElevatedSession.DisableRemoteIPCheck {
		validator.PushWarning(errors.New(errIdentityValidationElevatedSessionDisableRemoteIPCheckWarning))
	}
}
