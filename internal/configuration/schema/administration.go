// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"time"
)

// Administration represents the administration configuration.
type Administration struct {
	Enabled              bool                          `koanf:"enabled" yaml:"enabled" toml:"enabled" json:"enabled" jsonschema:"default=false,title=Enabled" jsonschema_description:"Enables administration interface features."`
	AdminGroup           string                        `koanf:"admin_group" yaml:"admin_group" toml:"admin_group" json:"admin_group" jsonschema:"default=authelia-admin,title=Admin Group" jsonschema_description:"The Group that will allow a user to access authelia administration features."`
	EnableUserManagement bool                          `koanf:"enable_user_management" yaml:"enable_user_management" toml:"enable_user_management" json:"enable_user_management" jsonschema:"default=false,title=Enable User Management" jsonschema_description:"Enables the user management interface for users with the admin_group group."`
	ElevatedSession      AdministrationElevatedSession `koanf:"elevated_session" yaml:"elevated_session,omitempty" toml:"elevated_session,omitempty" json:"elevated_session,omitempty" jsonschema:"title=Elevated Session" jsonschema_description:"Administration options for obtaining an administrator Elevated Session which is required for the administration features."`
}

// IsUserManagementEnabled returns true when both the administration features and user management are enabled.
func (a Administration) IsUserManagementEnabled() bool {
	return a.Enabled && a.EnableUserManagement
}

// AdministrationElevatedSession represents the tunable aspects of the administrator elevated session.
type AdministrationElevatedSession struct {
	CodeLifespan        time.Duration `koanf:"code_lifespan" yaml:"code_lifespan,omitempty" toml:"code_lifespan,omitempty" json:"code_lifespan,omitempty" jsonschema:"title=Code Lifespan,default=5 minutes" jsonschema_description:"The lifespan of the randomly generated administrator One Time Code after which it's considered invalid."`
	ElevationLifespan   time.Duration `koanf:"elevation_lifespan" yaml:"elevation_lifespan,omitempty" toml:"elevation_lifespan,omitempty" json:"elevation_lifespan,omitempty" jsonschema:"title=Elevation Lifespan,default=30 minutes" jsonschema_description:"The lifespan of the administrator elevation after initially validating the One-Time Code before it expires."`
	Characters          int           `koanf:"characters" yaml:"characters" toml:"characters" json:"characters" jsonschema:"title=OTP Characters,minimum=6,maximum=12,default=8" jsonschema_description:"Number of characters in the generated administrator OTP codes."`
	RequireSecondFactor bool          `koanf:"require_second_factor" yaml:"require_second_factor" toml:"require_second_factor" json:"require_second_factor" jsonschema:"title=Require Second Factor,default=true" jsonschema_description:"Requires the administrator use a second factor to obtain and use an administrator elevated session."`

	RequireReauthentication  string        `koanf:"require_reauthentication" yaml:"require_reauthentication,omitempty" toml:"require_reauthentication,omitempty" json:"require_reauthentication,omitempty" jsonschema:"title=Require Reauthentication,enum=password,enum=second_factor,enum=any" jsonschema_description:"Requires the administrator has recently authenticated using the specified method before an administrator elevated session can be obtained or used. When not configured it defaults to second_factor if require_second_factor is enabled and a second factor method is enabled, otherwise it defaults to password."`
	ReauthenticationLifespan time.Duration `koanf:"reauthentication_lifespan" yaml:"reauthentication_lifespan,omitempty" toml:"reauthentication_lifespan,omitempty" json:"reauthentication_lifespan,omitempty" jsonschema:"title=Reauthentication Lifespan" jsonschema_description:"The duration after an authentication during which it satisfies the administrator reauthentication requirement. When not configured it defaults to the elevation_lifespan value, and it must not be lower than the elevation_lifespan value."`
}

// DefaultAdministrationConfiguration represents the default administration configuration.
var DefaultAdministrationConfiguration = Administration{
	Enabled:              false,
	AdminGroup:           "authelia-admin",
	EnableUserManagement: false,
	ElevatedSession: AdministrationElevatedSession{
		CodeLifespan:      time.Minute * 5,
		ElevationLifespan: time.Minute * 30,
		Characters:        8,
	},
}
