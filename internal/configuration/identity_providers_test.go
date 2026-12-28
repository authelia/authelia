// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package configuration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/configuration/validator"
)

func TestShouldLoadIdentityProviders(t *testing.T) {
	config, errs := testLoadIdentityProviders(t, "./test_resources/config_identity_providers.yml")

	require.Empty(t, errs)

	clients := config.AuthenticationBackend.IdentityProviders.Clients

	require.Len(t, clients, 2)
	require.NotNil(t, clients["example"].OAuth2)
	require.NotNil(t, clients["discord"].OAuth2)

	assert.Equal(t, "openid_connect", clients["example"].OAuth2.Type)
	assert.Equal(t, "code id_token", clients["example"].OAuth2.ResponseType)
	assert.Equal(t, "form_post", clients["example"].OAuth2.ResponseMode)
	assert.Equal(t, "discord", clients["discord"].OAuth2.Type)
	assert.Equal(t, "code", clients["discord"].OAuth2.ResponseType)
}

func TestShouldNotAllowUnknownIdentityProviderOptions(t *testing.T) {
	val := schema.NewStructValidator()

	const prefix = "authentication_backend.identity_providers.clients."

	validator.ValidateKeys([]string{
		prefix + "example", prefix + "example.oauth2.name", prefix + "example.oauth2.authorization_parameters.hd",
		prefix + "example.oauth2.label", prefix + "example.saml", prefix + "example.oauth2.saml.name",
	}, nil, DefaultEnvPrefix, val)

	errs := make([]string, 0, len(val.Errors()))

	for _, err := range val.Errors() {
		errs = append(errs, err.Error())
	}

	assert.Equal(t, []string{
		"configuration key not expected: " + prefix + "example.oauth2.label",
		"configuration key not expected: " + prefix + "example.saml",
		"configuration key not expected: " + prefix + "example.oauth2.saml.name",
	}, errs)
}

func testLoadIdentityProviders(t *testing.T, path string) (config *schema.Configuration, errs []string) {
	t.Helper()

	val := schema.NewStructValidator()

	keys, config, err := Load(val, NewDefaultSources([]string{path}, DefaultEnvPrefix, DefaultEnvDelimiter)...)
	require.NoError(t, err)

	validator.ValidateKeys(keys, nil, DefaultEnvPrefix, val)

	if config.AuthenticationBackend.IdentityProviders != nil {
		validator.ValidateAuthenticationBackendIdentityProviders(config.AuthenticationBackend.IdentityProviders, val)
	}

	for _, err := range val.Errors() {
		errs = append(errs, err.Error())
	}

	return config, errs
}
