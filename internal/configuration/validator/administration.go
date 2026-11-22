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

// ValidateAdministration validates and updates the administration configuration.
func ValidateAdministration(config *schema.Configuration, validator *schema.StructValidator) {
	if config.Administration.AdminGroup == "" {
		config.Administration.AdminGroup = schema.DefaultAdministrationConfiguration.AdminGroup
	}

	if config.Administration.EnableUserManagement && !config.Administration.Enabled {
		validator.PushWarning(errors.New(errAdministrationUserManagementWithoutAdministration))
	}

	if !utils.ValidateGroup(config.Administration.AdminGroup) {
		validator.PushWarning(fmt.Errorf(errFmtAdministrationAdminGroupInvalid, config.Administration.AdminGroup))
	}

	validateAdministrationElevatedSession(&config.Administration.ElevatedSession, validator)
}

func validateAdministrationElevatedSession(config *schema.AdministrationElevatedSession, validator *schema.StructValidator) {
	if config.CodeLifespan <= 0 {
		config.CodeLifespan = schema.DefaultAdministrationConfiguration.ElevatedSession.CodeLifespan
	}

	if config.ElevationLifespan <= 0 {
		config.ElevationLifespan = schema.DefaultAdministrationConfiguration.ElevatedSession.ElevationLifespan
	}

	switch {
	case config.ReauthenticationLifespan <= 0:
		config.ReauthenticationLifespan = config.ElevationLifespan
	case config.ReauthenticationLifespan < config.ElevationLifespan:
		validator.Push(fmt.Errorf(errFmtAdministrationElevatedSessionReauthenticationLifespan, config.ReauthenticationLifespan, config.ElevationLifespan))
	}

	if config.Characters < 6 || config.Characters > 12 {
		validator.Push(fmt.Errorf(errFmtAdministrationElevatedSessionCharacters, config.Characters))
	}

	switch config.RequireReauthentication {
	case "", schema.ElevatedSessionReauthenticationPassword, schema.ElevatedSessionReauthenticationSecondFactor, schema.ElevatedSessionReauthenticationAny:
		break
	case schema.ElevatedSessionReauthenticationDisabled:
		validator.Push(fmt.Errorf(errFmtAdministrationElevatedSessionRequireReauthenticationOff, utils.StringJoinOr(validAdministrationElevatedSessionReauthentication)))
	default:
		validator.Push(fmt.Errorf(errFmtAdministrationElevatedSessionRequireReauthentication, utils.StringJoinOr(validAdministrationElevatedSessionReauthentication), config.RequireReauthentication))
	}
}

func validateAdministrationElevatedSessionSecondFactor(config *schema.Configuration, validator *schema.StructValidator) {
	hasSecondFactor := isAdministrationSecondFactorMethodEnabled(config)

	if config.Administration.ElevatedSession.RequireReauthentication == "" {
		if config.Administration.ElevatedSession.RequireSecondFactor && hasSecondFactor {
			config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationSecondFactor
		} else {
			config.Administration.ElevatedSession.RequireReauthentication = schema.ElevatedSessionReauthenticationPassword
		}
	}

	if config.Administration.Enabled && config.Administration.ElevatedSession.RequireSecondFactor && !hasSecondFactor {
		validator.Push(errors.New(errFmtAdministrationElevatedSessionRequireSecondFactorNoMethods))
	}
}

func isAdministrationSecondFactorMethodEnabled(config *schema.Configuration) bool {
	return !config.TOTP.Disable || !config.WebAuthn.Disable || !config.DuoAPI.Disable
}
