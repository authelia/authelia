// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

// Administration represents the administration configuration.
type Administration struct {
	Enabled              bool   `koanf:"enabled" yaml:"enabled" toml:"enabled" json:"enabled" jsonschema:"default=false,title=Enabled" jsonschema_description:"Enables administration interface features."`
	AdminGroup           string `koanf:"admin_group" yaml:"admin_group" toml:"admin_group" json:"admin_group" jsonschema:"default=authelia-admin,title=Admin Group" jsonschema_description:"The Group that will allow a user to access authelia administration features."`
	EnableUserManagement bool   `koanf:"enable_user_management" yaml:"enable_user_management" toml:"enable_user_management" json:"enable_user_management" jsonschema:"default=false,title=Enable User Management" jsonschema_description:"Enables the user management interface for users with the admin_group group."`
}

// DefaultAdministrationConfiguration represents the default administration configuration.
var DefaultAdministrationConfiguration = Administration{
	Enabled:              false,
	AdminGroup:           "authelia-admin",
	EnableUserManagement: false,
}
