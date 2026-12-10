// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

// UserSettings represents the configuration for the user settings in the portal.
type UserSettings struct {
	RequireSecondFactor bool `koanf:"require_second_factor" yaml:"require_second_factor" toml:"require_second_factor" json:"require_second_factor" jsonschema:"title=Require Second Factor,default=false" jsonschema_description:"Requires the user use a second factor to access the user settings if they have any known second factor methods."`
}
