// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestShouldSetDefaultServerValues(t *testing.T) {
	validator := schema.NewStructValidator()
	config := &schema.Configuration{}

	ValidateServer(config, validator)

	assert.Len(t, validator.Errors(), 0)
	assert.Len(t, validator.Warnings(), 0)

	assert.Equal(t, schema.DefaultServerConfiguration.Address, config.Server.Address)
	assert.Equal(t, schema.DefaultServerConfiguration.Buffers.Read, config.Server.Buffers.Read)
	assert.Equal(t, schema.DefaultServerConfiguration.Buffers.Write, config.Server.Buffers.Write)
	assert.Equal(t, schema.DefaultServerConfiguration.Timeouts.Read, config.Server.Timeouts.Read)
	assert.Equal(t, schema.DefaultServerConfiguration.Timeouts.Write, config.Server.Timeouts.Write)
	assert.Equal(t, schema.DefaultServerConfiguration.Timeouts.Idle, config.Server.Timeouts.Idle)
	assert.Equal(t, schema.DefaultServerConfiguration.TLS.Key, config.Server.TLS.Key)
	assert.Equal(t, schema.DefaultServerConfiguration.TLS.Certificate, config.Server.TLS.Certificate)
	assert.Equal(t, schema.DefaultServerConfiguration.Endpoints.EnableExpvars, config.Server.Endpoints.EnableExpvars)
	assert.Equal(t, schema.DefaultServerConfiguration.Endpoints.EnablePprof, config.Server.Endpoints.EnablePprof)
	assert.Equal(t, schema.DefaultServerConfiguration.Endpoints.Authz, config.Server.Endpoints.Authz)
}

func TestShouldDefaultServerReadBufferTo16KB(t *testing.T) {
	assert.Equal(t, 16384, schema.DefaultServerConfiguration.Buffers.Read)
	assert.Equal(t, 4096, schema.DefaultServerConfiguration.Buffers.Write)
	assert.Equal(t, 4096, schema.DefaultTelemetryConfig.Metrics.Buffers.Read)
}

func TestShouldWarnOnSmallServerReadBuffer(t *testing.T) {
	testCases := []struct {
		name     string
		read     int
		expected int
		warning  string
	}{
		{"ShouldDefaultUnset", 0, 16384, ""},
		{"ShouldDefaultNegative", -1, 16384, ""},
		{"ShouldNotWarnAtMinimum", 8192, 8192, ""},
		{"ShouldNotWarnAboveMinimum", 65536, 65536, ""},
		{"ShouldWarnBelowMinimum", 4096, 4096, "server: buffers: option 'read' is configured as '4096' which is less than the recommended minimum of 8192 bytes, so requests with large headers such as those from mobile credentials using post-quantum keys will be rejected"},
		{"ShouldWarnJustBelowMinimum", 8191, 8191, "server: buffers: option 'read' is configured as '8191' which is less than the recommended minimum of 8192 bytes, so requests with large headers such as those from mobile credentials using post-quantum keys will be rejected"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := &schema.Configuration{Server: schema.Server{Buffers: schema.ServerBuffers{Read: tc.read}}}

			ValidateServer(config, validator)

			assert.Len(t, validator.Errors(), 0)
			assert.Equal(t, tc.expected, config.Server.Buffers.Read)

			if tc.warning == "" {
				assert.Len(t, validator.Warnings(), 0)
			} else {
				require.Len(t, validator.Warnings(), 1)
				assert.EqualError(t, validator.Warnings()[0], tc.warning)
			}
		})
	}
}

func TestShouldSetDefaultConfigRateLimits(t *testing.T) {
	testCases := []struct {
		name     string
		config   *schema.Configuration
		expected schema.ServerEndpointRateLimits
	}{
		{
			name: "ShouldSetDefaults",
			config: &schema.Configuration{
				IdentityValidation: schema.IdentityValidation{
					ResetPassword: schema.IdentityValidationResetPassword{
						JWTSecret: "dfgdfgdzfgdgdfgdfg",
					},
					ElevatedSession: schema.IdentityValidationElevatedSession{
						Characters: 8,
					},
				},
			},
			expected: schema.ServerEndpointRateLimits{
				Health: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 60},
					},
				},
				ResetPasswordStart: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 10 * time.Minute, Requests: 5},
						{Period: 15 * time.Minute, Requests: 10},
						{Period: 30 * time.Minute, Requests: 15},
					},
				},
				ResetPasswordFinish: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 2 * time.Minute, Requests: 15},
					},
				},
				SecondFactorTOTP: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
					},
				},
				SecondFactorDuo: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 2 * time.Minute, Requests: 15},
					},
				},
				SecondFactorApp: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 2 * time.Minute, Requests: 15},
					},
				},
				SecondFactorAppUser: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 5},
						{Period: 10 * time.Minute, Requests: 20},
					},
				},
				SecondFactorRecoveryCode: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 2 * time.Minute, Requests: 15},
					},
				},
				MobileCredentialRegistration: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 10 * time.Minute, Requests: 20},
					},
				},
				MobileCredentialCheck: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 10 * time.Minute, Requests: 120},
					},
				},
				MobileCredentialConfirmation: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 10 * time.Minute, Requests: 30},
					},
				},
				SecondFactorPassword: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 5 * time.Minute, Requests: 30},
						{Period: 60 * time.Minute, Requests: 40},
					},
				},
				SessionElevationStart: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: schema.DefaultIdentityValidation.ElevatedSession.CodeLifespan * 1, Requests: 3},
						{Period: schema.DefaultIdentityValidation.ElevatedSession.CodeLifespan * 2, Requests: 5},
						{Period: schema.DefaultIdentityValidation.ElevatedSession.CodeLifespan * 12, Requests: 15},
					},
				},
				SessionElevationFinish: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: schema.DefaultIdentityValidation.ElevatedSession.ElevationLifespan * 1, Requests: 3},
						{Period: schema.DefaultIdentityValidation.ElevatedSession.ElevationLifespan * 2, Requests: 5},
						{Period: schema.DefaultIdentityValidation.ElevatedSession.ElevationLifespan * 6, Requests: 15},
					},
				},
				OpenIDConnectAuthorization: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 10 * time.Second, Requests: 60},
						{Period: 1 * time.Minute, Requests: 200},
					},
				},
				OpenIDConnectToken: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				OpenIDConnectPushedAuthorizationRequest: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				OpenIDConnectUserInfo: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				OpenIDConnectIntrospection: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				OpenIDConnectRevocation: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				OpenIDConnectEndSession: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				OpenIDConnectCheckSession: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 30},
						{Period: 2 * time.Minute, Requests: 40},
						{Period: 10 * time.Minute, Requests: 50},
						{Period: time.Hour, Requests: 100},
					},
				},
				ExternalIdentityStart: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 10},
						{Period: 10 * time.Minute, Requests: 30},
						{Period: time.Hour, Requests: 60},
					},
				},
				ExternalIdentityCallback: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 20},
						{Period: 10 * time.Minute, Requests: 60},
						{Period: time.Hour, Requests: 120},
					},
				},
				OpenIDConnectUserCode: schema.ServerEndpointRateLimit{
					IPv6Mask: 64,
					Buckets: []schema.ServerEndpointRateLimitBucket{
						{Period: 1 * time.Minute, Requests: 5},
						{Period: 10 * time.Minute, Requests: 10},
						{Period: time.Hour, Requests: 20},
					},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()

			ValidateIdentityValidation(tc.config, validator)
			ValidateServer(tc.config, validator)

			assert.Len(t, validator.Errors(), 0)
			assert.Len(t, validator.Warnings(), 0)

			assert.Equal(t, tc.expected, tc.config.Server.Endpoints.RateLimits)
		})
	}
}

func TestValidateRateLimitErrors(t *testing.T) {
	have := &schema.Configuration{
		Server: schema.Server{
			Endpoints: schema.ServerEndpoints{
				RateLimits: schema.ServerEndpointRateLimits{
					ResetPasswordStart: schema.ServerEndpointRateLimit{
						Buckets: []schema.ServerEndpointRateLimitBucket{
							{Period: time.Second, Requests: 5},
						},
					},
					ResetPasswordFinish: schema.ServerEndpointRateLimit{
						Buckets: []schema.ServerEndpointRateLimitBucket{
							{Period: time.Second, Requests: 5},
						},
					},
					SecondFactorTOTP: schema.ServerEndpointRateLimit{
						Buckets: []schema.ServerEndpointRateLimitBucket{
							{Period: time.Second, Requests: 5},
						},
					},
					SecondFactorDuo: schema.ServerEndpointRateLimit{
						Buckets: []schema.ServerEndpointRateLimitBucket{
							{Period: time.Second, Requests: 5},
						},
					},
					SessionElevationStart: schema.ServerEndpointRateLimit{
						Buckets: []schema.ServerEndpointRateLimitBucket{
							{Period: time.Second, Requests: 5},
						},
					},
					SessionElevationFinish: schema.ServerEndpointRateLimit{
						Buckets: []schema.ServerEndpointRateLimitBucket{
							{Period: time.Duration(0), Requests: 0},
						},
					},
				},
			},
		},
	}

	validator := schema.NewStructValidator()

	ValidateServer(have, validator)

	require.Len(t, validator.Errors(), 7)
	assert.EqualError(t, validator.Errors()[0], "server: endpoints: rate_limits: reset_password_start: bucket 1: option 'period' has a value of '1s' but it must be greater than 10 seconds")
	assert.EqualError(t, validator.Errors()[1], "server: endpoints: rate_limits: reset_password_finish: bucket 1: option 'period' has a value of '1s' but it must be greater than 10 seconds")
	assert.EqualError(t, validator.Errors()[2], "server: endpoints: rate_limits: second_factor_totp: bucket 1: option 'period' has a value of '1s' but it must be greater than 10 seconds")
	assert.EqualError(t, validator.Errors()[3], "server: endpoints: rate_limits: second_factor_duo: bucket 1: option 'period' has a value of '1s' but it must be greater than 10 seconds")
	assert.EqualError(t, validator.Errors()[4], "server: endpoints: rate_limits: session_elevation_start: bucket 1: option 'period' has a value of '1s' but it must be greater than 10 seconds")
	assert.EqualError(t, validator.Errors()[5], "server: endpoints: rate_limits: session_elevation_finish: bucket 1: option 'period' must have a value")
	assert.EqualError(t, validator.Errors()[6], "server: endpoints: rate_limits: session_elevation_finish: bucket 1: option 'requests' has a value of '0' but it must be greater than 1")
}

func TestValidateRateLimitIPv6Mask(t *testing.T) {
	testCases := []struct {
		name     string
		have     int
		expected int
		err      string
	}{
		{"ShouldSetDefault", 0, 64, ""},
		{"ShouldAllowMinimum", 48, 48, ""},
		{"ShouldAllowCustom", 56, 56, ""},
		{"ShouldAllowMaximum", 128, 128, ""},
		{"ShouldErrorBelowMinimum", 47, 47, "server: endpoints: rate_limits: %s: option 'ipv6_mask' has a value of '47' but it must be between 48 and 128"},
		{"ShouldErrorAboveMaximum", 129, 129, "server: endpoints: rate_limits: %s: option 'ipv6_mask' has a value of '129' but it must be between 48 and 128"},
		{"ShouldErrorNegative", -1, -1, "server: endpoints: rate_limits: %s: option 'ipv6_mask' has a value of '-1' but it must be between 48 and 128"},
	}

	endpoints := []struct {
		name     string
		endpoint func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit
	}{
		{"reset_password_start", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.ResetPasswordStart
		}},
		{"reset_password_finish", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.ResetPasswordFinish
		}},
		{"second_factor_totp", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.SecondFactorTOTP
		}},
		{"second_factor_duo", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.SecondFactorDuo
		}},
		{"second_factor_recovery_code", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.SecondFactorRecoveryCode
		}},
		{"second_factor_password", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.SecondFactorPassword
		}},
		{"health", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.Health
		}},
		{"session_elevation_start", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.SessionElevationStart
		}},
		{"session_elevation_finish", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.SessionElevationFinish
		}},
		{"openid_connect_authorization", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectAuthorization
		}},
		{"openid_connect_token", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectToken
		}},
		{"openid_connect_pushed_authorization_request", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectPushedAuthorizationRequest
		}},
		{"openid_connect_userinfo", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectUserInfo
		}},
		{"openid_connect_introspection", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectIntrospection
		}},
		{"openid_connect_revocation", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectRevocation
		}},
		{"openid_connect_end_session", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectEndSession
		}},
		{"openid_connect_check_session", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectCheckSession
		}},
		{"openid_connect_user_code", func(limits *schema.ServerEndpointRateLimits) *schema.ServerEndpointRateLimit {
			return &limits.OpenIDConnectUserCode
		}},
	}

	for _, e := range endpoints {
		t.Run(e.name, func(t *testing.T) {
			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					config := &schema.Configuration{}

					e.endpoint(&config.Server.Endpoints.RateLimits).IPv6Mask = tc.have

					validator := schema.NewStructValidator()

					ValidateServer(config, validator)

					assert.Equal(t, tc.expected, e.endpoint(&config.Server.Endpoints.RateLimits).IPv6Mask)

					for _, other := range endpoints {
						if other.name != e.name {
							assert.Equal(t, 64, other.endpoint(&config.Server.Endpoints.RateLimits).IPv6Mask, other.name)
						}
					}

					if tc.err == "" {
						assert.Len(t, validator.Errors(), 0)
					} else {
						require.Len(t, validator.Errors(), 1)
						assert.EqualError(t, validator.Errors()[0], fmt.Sprintf(tc.err, e.name))
					}
				})
			}
		})
	}
}

func TestValidateSeverAddress(t *testing.T) {
	config := &schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{Address: MustParseAddress("tcp://:9091/path/")},
		},
	}

	validator := schema.NewStructValidator()
	ValidateServer(config, validator)

	require.Len(t, validator.Errors(), 1)
	assert.Len(t, validator.Warnings(), 0)

	assert.EqualError(t, validator.Errors()[0], "server: option 'address' must be a single subpath (i.e. '/path'), but '/path/' contains multiple segments")
}

func TestValidateServerShouldCorrectlyIdentifyValidAddressSchemes(t *testing.T) {
	testCases := []struct {
		have     string
		expected string
	}{
		{schema.AddressSchemeTCP, ""},
		{schema.AddressSchemeTCP4, ""},
		{schema.AddressSchemeTCP6, ""},
		{schema.AddressSchemeUDP, "server: option 'address' with value 'udp://:9091' is invalid: scheme must be one of 'tcp', 'tcp4', 'tcp6', 'unix', or 'fd' but is configured as 'udp'"},
		{schema.AddressSchemeUDP4, "server: option 'address' with value 'udp4://:9091' is invalid: scheme must be one of 'tcp', 'tcp4', 'tcp6', 'unix', or 'fd' but is configured as 'udp4'"},
		{schema.AddressSchemeUDP6, "server: option 'address' with value 'udp6://:9091' is invalid: scheme must be one of 'tcp', 'tcp4', 'tcp6', 'unix', or 'fd' but is configured as 'udp6'"},
		{schema.AddressSchemeUnix, ""},
		{"http", "server: option 'address' with value 'http://:9091' is invalid: scheme must be one of 'tcp', 'tcp4', 'tcp6', 'unix', or 'fd' but is configured as 'http'"},
	}

	validator := schema.NewStructValidator()

	for _, tc := range testCases {
		t.Run(tc.have, func(t *testing.T) {
			have := &schema.Configuration{
				Server: schema.Server{
					Buffers: schema.ServerBuffers{
						Read:  -1,
						Write: -1,
					},
					Timeouts: schema.ServerTimeouts{
						Read:  time.Second * -1,
						Write: time.Second * -1,
						Idle:  time.Second * -1,
					},
				},
			}

			validator.Clear()

			switch tc.have {
			case schema.AddressSchemeUnix:
				have.Server.Address = &schema.AddressTCP{Address: schema.NewAddressUnix("/path/to/authelia.sock")}
			default:
				have.Server.Address = &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues(tc.have, "", 9091)}
			}

			ValidateServer(have, validator)

			assert.Len(t, validator.Warnings(), 0)

			if tc.expected == "" {
				assert.Len(t, validator.Errors(), 0)
			} else {
				require.Len(t, validator.Errors(), 1)
				assert.EqualError(t, validator.Errors()[0], tc.expected)
			}
		})
	}
}

func TestShouldDefaultOnNegativeValues(t *testing.T) {
	validator := schema.NewStructValidator()
	config := &schema.Configuration{
		Server: schema.Server{
			Buffers: schema.ServerBuffers{
				Read:  -1,
				Write: -1,
			},
			Timeouts: schema.ServerTimeouts{
				Read:  time.Second * -1,
				Write: time.Second * -1,
				Idle:  time.Second * -1,
			},
		},
	}

	ValidateServer(config, validator)

	require.Len(t, validator.Errors(), 0)

	assert.Equal(t, schema.DefaultServerConfiguration.Buffers.Read, config.Server.Buffers.Read)
	assert.Equal(t, schema.DefaultServerConfiguration.Buffers.Write, config.Server.Buffers.Write)

	assert.Equal(t, schema.DefaultServerConfiguration.Timeouts.Read, config.Server.Timeouts.Read)
	assert.Equal(t, schema.DefaultServerConfiguration.Timeouts.Write, config.Server.Timeouts.Write)
	assert.Equal(t, schema.DefaultServerConfiguration.Timeouts.Idle, config.Server.Timeouts.Idle)
}

func TestShouldRaiseOnNonAlphanumericCharsInPath(t *testing.T) {
	validator := schema.NewStructValidator()
	config := &schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{
				Address: MustParseAddress("tcp://:9091/app-le"),
			},
		},
	}

	ValidateServer(config, validator)

	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], "server: option 'address' must have a path with only alphanumeric characters but it's configured as '/app-le'")
}

func TestShouldRaiseOnForwardSlashInPath(t *testing.T) {
	validator := schema.NewStructValidator()
	config := &schema.Configuration{
		Server: schema.Server{
			Address: &schema.AddressTCP{
				Address: MustParseAddress("tcp://:9091/app/le"),
			},
		},
	}

	ValidateServer(config, validator)

	require.Len(t, validator.Errors(), 1)

	assert.Error(t, validator.Errors()[0], "server path must not contain any forward slashes")
}

func TestShouldValidateAndUpdateAddress(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()
	config.Server.Address = nil

	ValidateServer(&config, validator)

	require.Len(t, validator.Errors(), 0)
	assert.Equal(t, "tcp://:9091/", config.Server.Address.String())
}

func TestShouldDisableHealthcheckForUnixSocketAndFileDescriptor(t *testing.T) {
	testCases := []struct {
		name     string
		address  *schema.AddressTCP
		expected bool
	}{
		{
			name:     "ShouldDisableHealthcheckForUnixSocket",
			address:  &schema.AddressTCP{Address: schema.NewAddressUnix("/path/to/authelia.sock")},
			expected: true,
		},
		{
			name:     "ShouldDisableHealthcheckForFileDescriptor",
			address:  &schema.AddressTCP{Address: MustParseAddress("fd://3")},
			expected: true,
		},
		{
			name:     "ShouldNotDisableHealthcheckForTCP",
			address:  &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp", "127.0.0.1", 9091)},
			expected: false,
		},
		{
			name:     "ShouldNotDisableHealthcheckForTCP4",
			address:  &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp4", "127.0.0.1", 9091)},
			expected: false,
		},
		{
			name:     "ShouldNotDisableHealthcheckForTCP6",
			address:  &schema.AddressTCP{Address: schema.NewAddressFromNetworkValues("tcp6", "::1", 9091)},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := &schema.Configuration{
				Server: schema.Server{
					Address:            tc.address,
					DisableHealthcheck: false,
				},
			}

			ValidateServerAddress(config, validator)

			assert.Len(t, validator.Errors(), 0)
			assert.Equal(t, tc.expected, config.Server.DisableHealthcheck)
		})
	}
}

func TestShouldRaiseErrorWhenTLSCertWithoutKeyIsProvided(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	file, err := os.CreateTemp("", "cert")
	require.NoError(t, err)

	defer os.Remove(file.Name())

	config.Server.TLS.Certificate = file.Name()

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "server: tls: option 'certificate' must also be accompanied by option 'key'")
}

func TestShouldRaiseErrorWhenTLSCertDoesNotExist(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	file, err := os.CreateTemp("", "key")
	require.NoError(t, err)

	defer os.Remove(file.Name())

	config.Server.TLS.Certificate = unexistingFilePath
	config.Server.TLS.Key = file.Name()

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "server: tls: option 'certificate' with path '/tmp/unexisting_file' refers to a file that doesn't exist")
}

func TestShouldRaiseErrorWhenTLSKeyWithoutCertIsProvided(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	file, err := os.CreateTemp("", "key")
	require.NoError(t, err)

	defer os.Remove(file.Name())

	config.Server.TLS.Key = file.Name()

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "server: tls: option 'key' must also be accompanied by option 'certificate'")
}

func TestShouldRaiseErrorWhenTLSKeyDoesNotExist(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	file, err := os.CreateTemp("", "key")
	require.NoError(t, err)

	defer os.Remove(file.Name())

	config.Server.TLS.Key = unexistingFilePath
	config.Server.TLS.Certificate = file.Name()

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "server: tls: option 'key' with path '/tmp/unexisting_file' refers to a file that doesn't exist")
}

func TestShouldNotRaiseErrorWhenBothTLSCertificateAndKeyAreProvided(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	certFile, err := os.CreateTemp("", "cert")
	require.NoError(t, err)

	defer os.Remove(certFile.Name())

	keyFile, err := os.CreateTemp("", "key")
	require.NoError(t, err)

	defer os.Remove(keyFile.Name())

	config.Server.TLS.Certificate = certFile.Name()
	config.Server.TLS.Key = keyFile.Name()

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 0)
}

func TestShouldRaiseErrorWhenTLSClientCertificateDoesNotExist(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	certFile, err := os.CreateTemp("", "cert")
	require.NoError(t, err)

	defer os.Remove(certFile.Name())

	keyFile, err := os.CreateTemp("", "key")
	require.NoError(t, err)

	defer os.Remove(keyFile.Name())

	config.Server.TLS.Certificate = certFile.Name()
	config.Server.TLS.Key = keyFile.Name()
	config.Server.TLS.ClientCertificates = []string{"/tmp/unexisting"}

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "server: tls: option 'client_certificates' with path '/tmp/unexisting' refers to a file that doesn't exist")
}

func TestShouldRaiseErrorWhenTLSClientAuthIsDefinedButNotServerCertificate(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	certFile, err := os.CreateTemp("", "cert")
	require.NoError(t, err)

	defer os.Remove(certFile.Name())

	config.Server.TLS.ClientCertificates = []string{certFile.Name()}

	ValidateServer(&config, validator)
	require.Len(t, validator.Errors(), 1)
	assert.EqualError(t, validator.Errors()[0], "server: tls: client authentication cannot be configured if no server certificate and key are provided")
}

func TestShouldNotUpdateConfig(t *testing.T) {
	validator := schema.NewStructValidator()
	config := newDefaultConfig()

	ValidateServer(&config, validator)

	require.Len(t, validator.Errors(), 0)
	assert.Equal(t, "tcp://127.0.0.1:9090/", config.Server.Address.String())
}

func TestServerEndpointsDevelShouldWarn(t *testing.T) {
	config := &schema.Configuration{
		Server: schema.Server{
			Endpoints: schema.ServerEndpoints{
				EnablePprof:   true,
				EnableExpvars: true,
			},
		},
	}

	validator := schema.NewStructValidator()

	ValidateServer(config, validator)

	require.Len(t, validator.Warnings(), 2)
	assert.Len(t, validator.Errors(), 0)

	assert.EqualError(t, validator.Warnings()[0], "server: endpoints: option 'enable_expvars' should not be enabled in production")
	assert.EqualError(t, validator.Warnings()[1], "server: endpoints: option 'enable_pprof' should not be enabled in production")
}

func TestServerAuthzEndpointErrors(t *testing.T) {
	testCases := []struct {
		name string
		have map[string]schema.ServerEndpointsAuthz
		errs []string
	}{
		{"ShouldAllowDefaultEndpoints", schema.DefaultServerConfiguration.Endpoints.Authz, nil},
		{"ShouldAllowSetDefaultEndpoints", nil, nil},
		{
			"ShouldErrorOnInvalidEndpointImplementations",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "zero"},
			},
			[]string{
				"server: endpoints: authz: example: option 'implementation' must be one of 'AuthRequest', 'ForwardAuth', 'ExtAuthz', or 'Legacy' but it's configured as 'zero'",
			},
		},
		{
			"ShouldErrorOnInvalidEndpointImplementationLegacy",
			map[string]schema.ServerEndpointsAuthz{
				"legacy": {Implementation: "zero"},
			},
			[]string{
				"server: endpoints: authz: legacy: option 'implementation' must be one of 'AuthRequest', 'ForwardAuth', 'ExtAuthz', or 'Legacy' but it's configured as 'zero'",
			},
		},
		{
			"ShouldErrorOnInvalidEndpointLegacyImplementation",
			map[string]schema.ServerEndpointsAuthz{
				"legacy": {Implementation: "ExtAuthz"},
			},
			[]string{"server: endpoints: authz: legacy: option 'implementation' is invalid: the endpoint with the name 'legacy' must use the 'Legacy' implementation"},
		},
		{
			"ShouldErrorOnInvalidAuthnStrategies",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ExtAuthz", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "bad-name"}}},
			},
			[]string{
				"server: endpoints: authz: example: authn_strategies: option 'name' must be one of 'CookieSession', 'HeaderAuthorization', 'HeaderProxyAuthorization', 'HeaderAuthRequestProxyAuthorization', or 'HeaderLegacy' but it's configured as 'bad-name'",
			},
		},
		{
			"ShouldErrorOnDuplicateName",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ExtAuthz", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "CookieSession"}, {Name: "CookieSession"}}},
			},
			[]string{"server: endpoints: authz: example: authn_strategies: duplicate strategy name detected with name 'CookieSession'"},
		},
		{
			"ShouldErrorOnSchemesForInvalidStrategy",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "CookieSession", Schemes: []string{"basic"}}}},
			},
			[]string{"server: endpoints: authz: example: authn_strategies: strategy #1 (CookieSession): option 'schemes' is not valid for the strategy"},
		},
		{
			"ShouldNotErrorOnSchemeCase",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "HeaderAuthorization", Schemes: []string{"basIc"}}}},
			},
			nil,
		},
		{
			"ShouldErrorOnInvalidStrategySchemesAndUnnamedStrategy",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "HeaderAuthorization", Schemes: []string{"basic", "bearer", "abc"}}}},
			},
			[]string{
				"server: endpoints: authz: example: authn_strategies: strategy #1 (HeaderAuthorization): option 'schemes' must only include the values 'basic', 'bearer', or 'dpop' but has 'abc'",
			},
		},
		{
			"ShouldErrorOnDPoPSchemeWhenDPoPDisabled",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "HeaderAuthorization", Schemes: []string{"bearer", "DPoP"}}}},
			},
			[]string{
				"server: endpoints: authz: example: authn_strategies: strategy #1 (HeaderAuthorization): option 'schemes' can't include the 'dpop' scheme unless the 'identity_providers.oidc.dpop.enabled' option is enabled",
			},
		},
		{
			"ShouldErrorOnUnnamedStrategy",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "", Schemes: []string{"basic", "bearer", "abc"}}}},
			},
			[]string{
				"server: endpoints: authz: example: authn_strategies: strategy #1: option 'name' must be configured",
			},
		},
		{
			"ShouldErrorOnInvalidSchemeOption",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "HeaderAuthorization", SchemeBasicCacheLifespan: time.Minute, Schemes: []string{"bearer"}}}},
			},
			[]string{
				"server: endpoints: authz: example: authn_strategies: strategy #1: option 'scheme_basic_cache_lifespan' can't be configured unless the 'basic' scheme is configured but only the 'bearer' schemes are configured",
			},
		},
		{
			"ShouldNotErrorOnValidSchemeCase",
			map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "HeaderAuthorization", SchemeBasicCacheLifespan: time.Minute, Schemes: []string{"BASIC"}}}},
			},
			[]string{},
		},
		{
			"ShouldRaiseErrorOnUndefinedURIParser",
			map[string]schema.ServerEndpointsAuthz{
				"forward-auth": {Implementation: "ForwardAuth", URIParser: "nope"},
			},
			[]string{
				"server: endpoints: authz: forward-auth: option 'uri_parser' must be the name of a uri parser definition but it's configured as 'nope'",
			},
		},
		{
			"ShouldAllowDefaultURIParserWithoutDefinition",
			map[string]schema.ServerEndpointsAuthz{
				"forward-auth": {Implementation: "ForwardAuth", URIParser: "default"},
			},
			nil,
		},
		{
			"ShouldAllowDefinedURIParserOnLegacy",
			map[string]schema.ServerEndpointsAuthz{
				"legacy": {Implementation: "Legacy", URIParser: "custom"},
			},
			nil,
		},
		{
			"ShouldErrorOnInvalidChars",
			map[string]schema.ServerEndpointsAuthz{
				"/abc":  {Implementation: "ForwardAuth"},
				"/abc/": {Implementation: "ForwardAuth"},
				"abc/":  {Implementation: "ForwardAuth"},
				"1abc":  {Implementation: "ForwardAuth"},
				"1abc1": {Implementation: "ForwardAuth"},
				"abc1":  {Implementation: "ForwardAuth"},
				"-abc":  {Implementation: "ForwardAuth"},
				"-abc-": {Implementation: "ForwardAuth"},
				"abc-":  {Implementation: "ForwardAuth"},
			},
			[]string{
				"server: endpoints: authz: -abc: contains invalid characters",
				"server: endpoints: authz: -abc-: contains invalid characters",
				"server: endpoints: authz: /abc: contains invalid characters",
				"server: endpoints: authz: /abc/: contains invalid characters",
				"server: endpoints: authz: 1abc: contains invalid characters",
				"server: endpoints: authz: 1abc1: contains invalid characters",
				"server: endpoints: authz: abc-: contains invalid characters",
				"server: endpoints: authz: abc/: contains invalid characters",
				"server: endpoints: authz: abc1: contains invalid characters",
			},
		},
		{
			"ShouldErrorOnEndpointsWithDuplicatePrefix",
			map[string]schema.ServerEndpointsAuthz{
				"apple":         {Implementation: "ForwardAuth"},
				"apple/abc":     {Implementation: "ForwardAuth"},
				"pear/abc":      {Implementation: "ExtAuthz"},
				"pear":          {Implementation: "ExtAuthz"},
				"another":       {Implementation: "ExtAuthz"},
				"another/test":  {Implementation: "ForwardAuth"},
				"anotherb/test": {Implementation: "ForwardAuth"},
				"anothe":        {Implementation: "ExtAuthz"},
				"anotherc/test": {Implementation: "ForwardAuth"},
				"anotherc":      {Implementation: "ExtAuthz"},
				"anotherd/test": {Implementation: "ForwardAuth"},
				"anotherd":      {Implementation: "Legacy"},
				"anothere/test": {Implementation: "ExtAuthz"},
				"anothere":      {Implementation: "ExtAuthz"},
			},
			[]string{
				"server: endpoints: authz: another/test: endpoint starts with the same prefix as the 'another' endpoint with the 'ExtAuthz' implementation which accepts prefixes as part of its implementation",
				"server: endpoints: authz: anotherc/test: endpoint starts with the same prefix as the 'anotherc' endpoint with the 'ExtAuthz' implementation which accepts prefixes as part of its implementation",
				"server: endpoints: authz: anotherd/test: endpoint starts with the same prefix as the 'anotherd' endpoint with the 'Legacy' implementation which accepts prefixes as part of its implementation",
				"server: endpoints: authz: anothere/test: endpoint starts with the same prefix as the 'anothere' endpoint with the 'ExtAuthz' implementation which accepts prefixes as part of its implementation",
				"server: endpoints: authz: pear/abc: endpoint starts with the same prefix as the 'pear' endpoint with the 'ExtAuthz' implementation which accepts prefixes as part of its implementation",
			},
		},
	}

	validator := schema.NewStructValidator()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator.Clear()

			config := newDefaultConfig()

			config.Definitions.URIParsers = map[string]schema.URIParser{"custom": {}}
			config.Server.Endpoints.Authz = tc.have

			ValidateServerEndpoints(&config, validator)

			if tc.errs == nil {
				assert.Len(t, validator.Warnings(), 0)
				assert.Len(t, validator.Errors(), 0)
			} else {
				require.Len(t, validator.Errors(), len(tc.errs))

				for i, expected := range tc.errs {
					assert.EqualError(t, validator.Errors()[i], expected)
				}
			}
		})
	}
}

func TestServerAuthzEndpointDPoPScheme(t *testing.T) {
	testCases := []struct {
		name string
		oidc *schema.IdentityProvidersOpenIDConnect
		errs []string
	}{
		{
			"ShouldNotErrorWhenDPoPEnabled",
			&schema.IdentityProvidersOpenIDConnect{DPoP: schema.IdentityProvidersOpenIDConnectDPoP{Enabled: true}},
			nil,
		},
		{
			"ShouldErrorWhenDPoPDisabled",
			&schema.IdentityProvidersOpenIDConnect{},
			[]string{"server: endpoints: authz: example: authn_strategies: strategy #1 (HeaderAuthorization): option 'schemes' can't include the 'dpop' scheme unless the 'identity_providers.oidc.dpop.enabled' option is enabled"},
		},
		{
			"ShouldErrorWhenOpenIDConnectNotConfigured",
			nil,
			[]string{"server: endpoints: authz: example: authn_strategies: strategy #1 (HeaderAuthorization): option 'schemes' can't include the 'dpop' scheme unless the 'identity_providers.oidc.dpop.enabled' option is enabled"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()

			config := newDefaultConfig()

			config.IdentityProviders.OIDC = tc.oidc
			config.Server.Endpoints.Authz = map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: "ForwardAuth", AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{{Name: "HeaderAuthorization", Schemes: []string{"dpop"}}}},
			}

			ValidateServerEndpoints(&config, validator)

			assert.Len(t, validator.Warnings(), 0)
			require.Len(t, validator.Errors(), len(tc.errs))

			for i, expected := range tc.errs {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestServerAuthzEndpointDefaults(t *testing.T) {
	testCases := []struct {
		name     string
		have     map[string]schema.ServerEndpointsAuthz
		expected map[string]schema.ServerEndpointsAuthz
	}{
		{
			"ShouldSetDefaultSchemes",
			map[string]schema.ServerEndpointsAuthz{
				"example": {
					Implementation: "ForwardAuth",
					AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{
						{
							Name:    "HeaderAuthorization",
							Schemes: []string{},
						},
					}},
			},
			map[string]schema.ServerEndpointsAuthz{
				"example": {
					Implementation: "ForwardAuth",
					Headers:        schema.DefaultServerConfiguration.Endpoints.Authz[schema.AuthzEndpointNameForwardAuth].Headers,
					URIParser:      schema.DefinitionURIParserDefault,
					AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{
						{
							Name:    "HeaderAuthorization",
							Schemes: []string{"basic"},
						},
					}},
			},
		},
		{
			"ShouldSetDefaultStrategies",
			map[string]schema.ServerEndpointsAuthz{
				"example": {
					Implementation: "ForwardAuth",
				},
			},
			map[string]schema.ServerEndpointsAuthz{
				"example": {
					Implementation: "ForwardAuth",
					Headers:        schema.DefaultServerConfiguration.Endpoints.Authz[schema.AuthzEndpointNameForwardAuth].Headers,
					URIParser:      schema.DefinitionURIParserDefault,
					AuthnStrategies: []schema.ServerEndpointsAuthzAuthnStrategy{
						{
							Name:    "HeaderAuthorization",
							Schemes: []string{"basic"},
						},
						{
							Name: "CookieSession",
						},
					}},
			},
		},
	}

	validator := schema.NewStructValidator()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator.Clear()

			config := newDefaultConfig()

			config.Server.Endpoints.Authz = tc.have

			ValidateServerEndpoints(&config, validator)

			assert.Len(t, validator.Warnings(), 0)
			assert.Len(t, validator.Errors(), 0)

			assert.Equal(t, tc.expected, config.Server.Endpoints.Authz)
		})
	}
}

func TestServerAuthzEndpointLegacyAsImplementationLegacyWhenBlank(t *testing.T) {
	have := map[string]schema.ServerEndpointsAuthz{
		"legacy": {},
	}

	config := newDefaultConfig()

	config.Server.Endpoints.Authz = have

	validator := schema.NewStructValidator()

	ValidateServerEndpoints(&config, validator)

	assert.Len(t, validator.Warnings(), 0)
	assert.Len(t, validator.Errors(), 0)

	assert.Equal(t, schema.AuthzImplementationLegacy, config.Server.Endpoints.Authz[legacy].Implementation)
}

func TestValidateTLSPathStatInvalidArgument(t *testing.T) {
	validator := schema.NewStructValidator()

	validateServerTLSFileExists("key", string([]byte{0x0, 0x1}), validator)

	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], "server: tls: option 'key' with path '\x00\x01' could not be verified due to a file system error: stat \x00\x01: invalid argument")
}

func TestValidateTLSPathIsDir(t *testing.T) {
	dir := t.TempDir()

	validator := schema.NewStructValidator()

	validateServerTLSFileExists("key", dir, validator)

	require.Len(t, validator.Errors(), 1)

	assert.EqualError(t, validator.Errors()[0], fmt.Sprintf("server: tls: option 'key' with path '%s' refers to a directory but it should refer to a file", dir))
}

func TestValidateServerAssets(t *testing.T) {
	testCases := []struct {
		name   string
		have   string
		setup  func(t *testing.T, have string) string
		errors []any
	}{
		{
			name: "ShouldValidateEmbedded",
			have: "../../server",
		},
		{
			name: "ShouldValidateEmptyPath",
			have: "",
		},
		{
			name: "ShouldValidateNoPath",
			have: "../../nopath",
			errors: []any{
				"server: asset_path: error occurred reading the '../../nopath' directory: the directory does not exist",
			},
		},
		{
			name: "ShouldValidateValueExcludePlaceholder",
			have: "../test_resources/i18n/example1",
			errors: []any{
				"server: asset_path: error occurred decoding the '../test_resources/i18n/example1/locales/en/portal.json' file: translation key 'Powered by {{authelia}}' has a value which is missing a required placeholder",
			},
		},
		{
			name: "ShouldValidateValueExcludePlaceholder",
			have: "../test_resources/i18n/example2",
			errors: []any{
				"server: asset_path: error occurred decoding the '../test_resources/i18n/example2/locales/en/portal.json' file: translation key 'Powered by {{authelia}}' has a value which is not the required type",
			},
		},
		{
			name: "ShouldErrorReadDirectory",
			setup: func(t *testing.T, have string) (out string) {
				out = t.TempDir()

				require.NoError(t, os.Mkdir(filepath.Join(out, "locales"), 0000))

				return out
			},
			errors: []any{
				regexp.MustCompile(`server: asset_path: error occurred reading the '[\w#/.\\-]+/locales' directory: open [\w#/.\\-]+locales: permission denied`),
			},
		},
		{
			name: "ShouldErrorReadLocaleDirectory",
			setup: func(t *testing.T, have string) (out string) {
				out = t.TempDir()

				require.NoError(t, os.Mkdir(filepath.Join(out, "locales"), 0777))
				require.NoError(t, os.Mkdir(filepath.Join(out, "locales", "en"), 0000))

				return out
			},
			errors: []any{
				regexp.MustCompile(`server: asset_path: error occurred reading the '[\w#/.\\-]+/locales/en' directory: open [\w#/.\\-]+locales/en: permission denied`),
			},
		},
		{
			name: "ShouldErrorReadNamespaceFile",
			setup: func(t *testing.T, have string) (out string) {
				out = t.TempDir()

				require.NoError(t, os.Mkdir(filepath.Join(out, "locales"), 0777))
				require.NoError(t, os.Mkdir(filepath.Join(out, "locales", "en"), 0777))

				f, err := os.Create(filepath.Join(out, "locales", "en", "portal.json"))
				require.NoError(t, err)

				require.NoError(t, f.Chmod(0000))

				require.NoError(t, f.Close())

				return out
			},
			errors: []any{
				regexp.MustCompile(`server: asset_path: error occurred reading the '[\w#/.\\-]+/locales/en/portal.json' file: open [\w#/.\\-]+locales/en/portal.json: permission denied`),
			},
		},
		{
			name: "ShouldErrorDecodeJSON",
			setup: func(t *testing.T, have string) (out string) {
				out = t.TempDir()

				require.NoError(t, os.Mkdir(filepath.Join(out, "locales"), 0777))
				require.NoError(t, os.Mkdir(filepath.Join(out, "locales", "en"), 0777))
				require.NoError(t, os.Mkdir(filepath.Join(out, "locales", "en", "notafile"), 0777))

				f, err := os.Create(filepath.Join(out, "locales", "notadir"))
				require.NoError(t, err)
				require.NoError(t, f.Close())

				f, err = os.Create(filepath.Join(out, "locales", "en", "x.notjson"))
				require.NoError(t, err)
				require.NoError(t, f.Close())

				f, err = os.Create(filepath.Join(out, "locales", "en", "portal.json"))
				require.NoError(t, err)

				_, err = f.Write([]byte("not json"))
				require.NoError(t, err)

				require.NoError(t, f.Close())

				return out
			},
			errors: []any{
				regexp.MustCompile(`server: asset_path: error occurred decoding the '[\w#/.\\-]+/locales/en/portal.json' file: jsontext: invalid character 'o' in literal null \(expecting 'u'\) after offset 1`),
			},
		},
		{
			name: "ShouldErrorDuplicateKeyJSON",
			setup: func(t *testing.T, have string) (out string) {
				out = t.TempDir()

				require.NoError(t, os.Mkdir(filepath.Join(out, "locales"), 0777))
				require.NoError(t, os.Mkdir(filepath.Join(out, "locales", "en"), 0777))
				require.NoError(t, os.Mkdir(filepath.Join(out, "locales", "en", "notafile"), 0777))

				f, err := os.Create(filepath.Join(out, "locales", "notadir"))
				require.NoError(t, err)
				require.NoError(t, f.Close())

				f, err = os.Create(filepath.Join(out, "locales", "en", "x.notjson"))
				require.NoError(t, err)
				require.NoError(t, f.Close())

				f, err = os.Create(filepath.Join(out, "locales", "en", "portal.json"))
				require.NoError(t, err)

				_, err = f.Write([]byte(`{"Accept": "One", "Accept": "Two"}`))
				require.NoError(t, err)

				require.NoError(t, f.Close())

				return out
			},
			errors: []any{
				regexp.MustCompile(`server: asset_path: error occurred decoding the '[\w#/.\\-]+/locales/en/portal.json' file: jsontext: duplicate object member name "Accept"`),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have := tc.have

			if tc.setup != nil {
				have = tc.setup(t, have)
			}

			config := &schema.Configuration{Server: schema.Server{AssetPath: have}}

			validator := schema.NewStructValidator()

			validateServerAssets(config, validator)

			warnings := validator.Warnings()
			errors := validator.Errors()

			assert.Len(t, warnings, 0)
			require.Len(t, errors, len(tc.errors))

			for i, expected := range tc.errors {
				switch e := expected.(type) {
				case *regexp.Regexp:
					assert.Regexp(t, e, errors[i])
				case string:
					assert.EqualError(t, errors[i], e)
				default:
					t.Fatal("Expected regex or string for error type")
				}
			}
		})
	}
}

func TestValidateServerEndpointsHealth(t *testing.T) {
	duration := func(d time.Duration) *time.Duration {
		return &d
	}

	testCases := []struct {
		name     string
		have     schema.ServerEndpointHealth
		expected schema.ServerEndpointHealth
		errs     []string
		warnings []string
	}{
		{
			"ShouldSetDefaults",
			schema.ServerEndpointHealth{},
			schema.ServerEndpointHealth{
				Providers: []string{schema.ProviderNameStorage, schema.ProviderNameCache, schema.ProviderNameUser},
				Cache:     duration(time.Second * 10),
			},
			nil,
			nil,
		},
		{
			"ShouldKeepConfiguredProviders",
			schema.ServerEndpointHealth{Verbose: true, Providers: []string{schema.ProviderNameNotification}, Cache: duration(time.Minute)},
			schema.ServerEndpointHealth{Verbose: true, Providers: []string{schema.ProviderNameNotification}, Cache: duration(time.Minute)},
			nil,
			nil,
		},
		{
			"ShouldKeepExplicitZeroCache",
			schema.ServerEndpointHealth{Providers: []string{schema.ProviderNameStorage}, Cache: duration(0)},
			schema.ServerEndpointHealth{Providers: []string{schema.ProviderNameStorage}, Cache: duration(0)},
			nil,
			nil,
		},
		{
			"ShouldRaiseErrorOnUnknownProvider",
			schema.ServerEndpointHealth{Providers: []string{"nonexistent"}},
			schema.ServerEndpointHealth{Providers: []string{"nonexistent"}, Cache: duration(time.Second * 10)},
			[]string{"server: endpoints: health: option 'providers' must only include the values 'storage', 'cache', 'user', 'notification', 'ntp', 'expressions', 'duo', or 'webauthn-metadata' but it's configured as 'nonexistent'"},
			nil,
		},
		{
			"ShouldRaiseErrorOnDuplicateProvider",
			schema.ServerEndpointHealth{Providers: []string{schema.ProviderNameStorage, schema.ProviderNameStorage}},
			schema.ServerEndpointHealth{Providers: []string{schema.ProviderNameStorage, schema.ProviderNameStorage}, Cache: duration(time.Second * 10)},
			[]string{"server: endpoints: health: option 'providers' has a duplicate value 'storage'"},
			nil,
		},
		{
			"ShouldRaiseErrorOnNegativeCache",
			schema.ServerEndpointHealth{Providers: []string{schema.ProviderNameStorage}, Cache: duration(-time.Second)},
			schema.ServerEndpointHealth{Providers: []string{schema.ProviderNameStorage}, Cache: duration(-time.Second)},
			[]string{"server: endpoints: health: option 'cache' must be greater than or equal to 0 but it's configured as '-1s'"},
			nil,
		},
		{
			"ShouldWarnWhenDetailedWithoutVerbose",
			schema.ServerEndpointHealth{Detailed: true, Providers: []string{schema.ProviderNameStorage}, Cache: duration(time.Second)},
			schema.ServerEndpointHealth{Detailed: true, Providers: []string{schema.ProviderNameStorage}, Cache: duration(time.Second)},
			nil,
			[]string{"server: endpoints: health: option 'detailed' has no effect unless option 'verbose' is enabled"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := &schema.Configuration{Server: schema.Server{Endpoints: schema.ServerEndpoints{Health: tc.have}}}

			validateServerEndpointsHealth(config, validator)

			assert.Equal(t, tc.expected, config.Server.Endpoints.Health)

			errs := validator.Errors()
			require.Len(t, errs, len(tc.errs))

			for i, expected := range tc.errs {
				assert.EqualError(t, errs[i], expected)
			}

			warnings := validator.Warnings()
			require.Len(t, warnings, len(tc.warnings))

			for i, expected := range tc.warnings {
				assert.EqualError(t, warnings[i], expected)
			}
		})
	}
}

func TestServerAuthzEndpointHeaders(t *testing.T) {
	testCases := []struct {
		name    string
		setup   func(config *schema.Configuration)
		headers map[string]schema.ServerEndpointsAuthzHeader
		errs    []string
	}{
		{
			name: "ShouldAllowDefaultAttributes",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				schema.HeaderRemoteUser:   {UserAttribute: "username"},
				schema.HeaderRemoteGroups: {UserAttribute: "groups"},
				schema.HeaderRemoteName:   {UserAttribute: "display_name"},
				schema.HeaderRemoteEmail:  {UserAttribute: "email"},
			},
		},
		{
			name: "ShouldAllowDerivedAttributes",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Emails-Extra":          {UserAttribute: "emails_extra"},
				"Remote-Email-Verified":        {UserAttribute: "email_verified"},
				"Remote-Updated-At":            {UserAttribute: "updated_at"},
				"Remote-Address":               {UserAttribute: "address"},
				"Remote-Phone-Number-RFC3966":  {UserAttribute: "phone_number_rfc3966"},
				"Remote-Phone-Number-Verified": {UserAttribute: "phone_number_verified"},
			},
		},
		{
			name: "ShouldAllowExtraAttributeFromFileBackend",
			setup: func(config *schema.Configuration) {
				config.AuthenticationBackend.File.ExtraAttributes = map[string]schema.AuthenticationBackendExtraAttribute{
					"employee_id": {ValueType: "integer"},
				}
			},
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Employee-Id": {UserAttribute: "employee_id"},
			},
		},
		{
			name: "ShouldAllowDefinedUserAttribute",
			setup: func(config *schema.Configuration) {
				config.Definitions.UserAttributes = map[string]schema.UserAttribute{
					"is_admin": {Expression: "'admins' in groups"},
				}
			},
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Is-Admin": {UserAttribute: "is_admin"},
			},
		},
		{
			name: "ShouldErrorOnUnknownAttributes",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Mail":  {UserAttribute: "mail"},
				"Remote-Teams": {UserAttribute: "teams"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Remote-Mail: option 'user_attribute' must be a known user attribute but it's configured as 'mail'",
				"server: endpoints: authz: example: headers: Remote-Teams: option 'user_attribute' must be a known user attribute but it's configured as 'teams'",
			},
		},
		{
			name: "ShouldErrorOnInvalidHeaderNames",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote User":  {UserAttribute: "username"},
				"Remote:Group": {UserAttribute: "groups"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Remote User: header name must only contain valid header name characters",
				"server: endpoints: authz: example: headers: Remote:Group: header name must only contain valid header name characters",
			},
		},
		{
			name: "ShouldErrorOnReservedHeaderNames",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Content-Type":     {UserAttribute: "username"},
				"Location":         {UserAttribute: "username"},
				"set-cookie":       {UserAttribute: "username"},
				"WWW-Authenticate": {UserAttribute: "username"},
				"X-Authelia-URL":   {UserAttribute: "username"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Content-Type: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: Location: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: WWW-Authenticate: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: X-Authelia-URL: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: set-cookie: header name must not be a standard or reserved header",
			},
		},
		{
			name: "ShouldErrorOnReservedHeaderNamePrefixes",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Access-Control-Allow-Origin": {UserAttribute: "username"},
				"Sec-Fetch-Site":              {UserAttribute: "username"},
				"X-Forwarded-User":            {UserAttribute: "username"},
				"X-Original-User":             {UserAttribute: "username"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Access-Control-Allow-Origin: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: Sec-Fetch-Site: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: X-Forwarded-User: header name must not be a standard or reserved header",
				"server: endpoints: authz: example: headers: X-Original-User: header name must not be a standard or reserved header",
			},
		},
		{
			name: "ShouldErrorOnDuplicateHeaderNames",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-User": {UserAttribute: "username"},
				"remote-user": {UserAttribute: "display_name"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: remote-user: header name duplicates the 'Remote-User' header as header names are case-insensitive",
			},
		},
		{
			name: "ShouldAllowUncommonButValidHeaderNames",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote_User":   {UserAttribute: "username"},
				"X-Team+Name":   {UserAttribute: "display_name"},
				"Remote-Groups": {UserAttribute: "groups"},
			},
		},
		{
			name: "ShouldErrorOnMissingUserAttribute",
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-User": {},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Remote-User: option 'user_attribute' is required",
			},
		},
		{
			name: "ShouldErrorOnAttributeNotMappedByLDAPBackend",
			setup: func(config *schema.Configuration) {
				config.AuthenticationBackend.File = nil
				config.AuthenticationBackend.LDAP = &schema.AuthenticationBackendLDAP{}
			},
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Given-Name": {UserAttribute: "given_name"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Remote-Given-Name: option 'user_attribute' must be a known user attribute but it's configured as 'given_name'",
			},
		},
		{
			name: "ShouldAllowAttributeMappedByLDAPBackend",
			setup: func(config *schema.Configuration) {
				config.AuthenticationBackend.File = nil
				config.AuthenticationBackend.LDAP = &schema.AuthenticationBackendLDAP{}
				config.AuthenticationBackend.LDAP.Attributes.GivenName = "givenName"
				config.AuthenticationBackend.LDAP.Attributes.PhoneNumber = "telephoneNumber"
			},
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Given-Name":           {UserAttribute: "given_name"},
				"Remote-Phone-Number-RFC3966": {UserAttribute: "phone_number_rfc3966"},
				"Remote-Updated-At":           {UserAttribute: "updated_at"},
			},
		},
		{
			name: "ShouldErrorOnDerivedAddressNotMappedByLDAPBackend",
			setup: func(config *schema.Configuration) {
				config.AuthenticationBackend.File = nil
				config.AuthenticationBackend.LDAP = &schema.AuthenticationBackendLDAP{}
			},
			headers: map[string]schema.ServerEndpointsAuthzHeader{
				"Remote-Address": {UserAttribute: "address"},
			},
			errs: []string{
				"server: endpoints: authz: example: headers: Remote-Address: option 'user_attribute' must be a known user attribute but it's configured as 'address'",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()

			config := newDefaultConfig()

			if tc.setup != nil {
				tc.setup(&config)
			}

			config.Server.Endpoints.Authz = map[string]schema.ServerEndpointsAuthz{
				"example": {Implementation: schema.AuthzImplementationForwardAuth, Headers: tc.headers},
			}

			ValidateServerEndpoints(&config, validator)

			assert.Len(t, validator.Warnings(), 0)
			require.Len(t, validator.Errors(), len(tc.errs))

			for i, expected := range tc.errs {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestValidateServerTrustedProxies(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.ServerHeadersTrustedProxies
		expected []string
	}{
		{"ShouldAllowDisabled", schema.ServerHeadersTrustedProxies{}, nil},
		{"ShouldAllowEnabled", schema.ServerHeadersTrustedProxies{Enable: true}, nil},
		{"ShouldAllowWalkWhenEnabled", schema.ServerHeadersTrustedProxies{Enable: true, WalkXForwardedFor: true}, nil},
		{"ShouldAllowNetworksWhenEnabled", schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{{IP: net.IPv4(10, 0, 0, 0), Mask: net.CIDRMask(8, 32)}}}, nil},
		{"ShouldAllowEmptyNetworksWhenDisabled", schema.ServerHeadersTrustedProxies{Networks: []*net.IPNet{}}, nil},
		{
			"ShouldErrorNetworksWhenDisabled",
			schema.ServerHeadersTrustedProxies{Networks: []*net.IPNet{{IP: net.IPv4(10, 0, 0, 0), Mask: net.CIDRMask(8, 32)}}},
			[]string{"server: headers: trusted_proxies: option 'networks' must not be configured unless option 'enable' is also enabled"},
		},
		{
			"ShouldErrorWalkWhenDisabled",
			schema.ServerHeadersTrustedProxies{WalkXForwardedFor: true},
			[]string{"server: headers: trusted_proxies: option 'walk_x_forwarded_for' must not be enabled unless option 'enable' is also enabled"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := &schema.Configuration{}

			config.Server.Headers.TrustedProxies = tc.have

			ValidateServer(config, validator)

			require.Len(t, validator.Errors(), len(tc.expected))

			for i, expected := range tc.expected {
				assert.EqualError(t, validator.Errors()[i], expected)
			}
		})
	}
}

func TestValidateServerTLSClientAuthentication(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		certs    bool
		expected string
		err      string
	}{
		{name: "ShouldDefaultToRequire", have: "", expected: schema.ServerTLSClientAuthenticationRequire},
		{name: "ShouldAllowRequire", have: schema.ServerTLSClientAuthenticationRequire, certs: true, expected: schema.ServerTLSClientAuthenticationRequire},
		{name: "ShouldAllowRequest", have: schema.ServerTLSClientAuthenticationRequest, expected: schema.ServerTLSClientAuthenticationRequest},
		{name: "ShouldAllowVerifyIfGivenWithClientCertificates", have: schema.ServerTLSClientAuthenticationVerifyIfGiven, certs: true, expected: schema.ServerTLSClientAuthenticationVerifyIfGiven},
		{
			name:     "ShouldRaiseErrorOnVerifyIfGivenWithoutClientCertificates",
			have:     schema.ServerTLSClientAuthenticationVerifyIfGiven,
			expected: schema.ServerTLSClientAuthenticationVerifyIfGiven,
			err:      "server: tls: option 'client_authentication' with the value 'verify_if_given' requires the option 'client_certificates' to be configured",
		},
		{
			name:     "ShouldRaiseErrorOnInvalidValue",
			have:     "always",
			expected: "always",
			err:      "server: tls: option 'client_authentication' must be one of 'require', 'verify_if_given', or 'request' but it's configured as 'always'",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			validator := schema.NewStructValidator()
			config := newDefaultConfig()

			config.Server.TLS.ClientAuthentication = tc.have

			if tc.certs {
				file, err := os.CreateTemp(t.TempDir(), "ca")
				require.NoError(t, err)

				config.Server.TLS.ClientCertificates = []string{file.Name()}
			}

			validateServerTLSClientAuthentication(&config, validator)

			assert.Equal(t, tc.expected, config.Server.TLS.ClientAuthentication)

			if tc.err == "" {
				assert.Len(t, validator.Errors(), 0)

				return
			}

			require.Len(t, validator.Errors(), 1)
			assert.EqualError(t, validator.Errors()[0], tc.err)
		})
	}
}
