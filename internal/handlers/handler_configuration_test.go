// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
)

type ConfigurationHandlerFixture struct {
	suite.Suite
	mock *mocks.MockAutheliaCtx
}

func (s *ConfigurationHandlerFixture) SetupTest() {
	s.mock = mocks.NewMockAutheliaCtx(s.T())
	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&schema.Configuration{
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules:         []schema.AccessControlRule{},
		}})
}

func (s *ConfigurationHandlerFixture) TearDownTest() {
	s.mock.Close()
}

func (s *ConfigurationHandlerFixture) TestShouldHaveAllConfiguredMethods() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: false,
		},
		TOTP: schema.TOTP{
			Disable: false,
		},
		WebAuthn: schema.WebAuthn{
			Disable: false,
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"totp", "webauthn", "mobile_push", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldRemoveTOTPFromAvailableMethodsWhenDisabled() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: false,
		},
		TOTP: schema.TOTP{
			Disable: true,
		},
		WebAuthn: schema.WebAuthn{
			Disable: false,
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"webauthn", "mobile_push", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldRemoveWebAuthnFromAvailableMethodsWhenDisabled() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: false,
		},
		TOTP: schema.TOTP{
			Disable: false,
		},
		WebAuthn: schema.WebAuthn{
			Disable: true,
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"totp", "mobile_push", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldRemoveDuoFromAvailableMethodsWhenNotConfigured() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: true,
		},
		TOTP: schema.TOTP{
			Disable: false,
		},
		WebAuthn: schema.WebAuthn{
			Disable: false,
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"totp", "webauthn", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldRemoveAllMethodsWhenNoTwoFactorACLRulesConfigured() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: false,
		},
		TOTP: schema.TOTP{
			Disable: false,
		},
		WebAuthn: schema.WebAuthn{
			Disable: false,
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"example.com"},
					Policy:  "one_factor",
				},
			},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{},
	})
}

func (s *ConfigurationHandlerFixture) TestShouldRemoveAllMethodsWhenAllDisabledOrNotConfigured() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: true,
		},
		TOTP: schema.TOTP{
			Disable: true,
		},
		WebAuthn: schema.WebAuthn{
			Disable: true,
		},
		MobileCredential: schema.MobileCredential{
			Disable: true,
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "deny",
			Rules: []schema.AccessControlRule{
				{
					Domains: []string{"example.com"},
					Policy:  "two_factor",
				},
			},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{},
	})
}

func (s *ConfigurationHandlerFixture) TestDisablePasswordResetChangeOptions() {
	testCases := []struct {
		name                  string
		passwordChangeDisable bool
		passwordResetDisable  bool
	}{
		{
			name:                  "BothEnabled",
			passwordChangeDisable: false,
			passwordResetDisable:  false,
		},
		{
			name:                  "PasswordChangeDisabled",
			passwordChangeDisable: true,
			passwordResetDisable:  false,
		},
		{
			name:                  "PasswordResetDisabled",
			passwordChangeDisable: false,
			passwordResetDisable:  true,
		},
		{
			name:                  "BothDisabled",
			passwordChangeDisable: true,
			passwordResetDisable:  true,
		},
	}

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration = schema.Configuration{
				AuthenticationBackend: schema.AuthenticationBackend{
					PasswordChange: schema.AuthenticationBackendPasswordChange{
						Disable: tc.passwordChangeDisable,
					},
					PasswordReset: schema.AuthenticationBackendPasswordReset{
						Disable: tc.passwordResetDisable,
					},
				},
				DuoAPI: schema.DuoAPI{
					Disable: true,
				},
				TOTP: schema.TOTP{
					Disable: true,
				},
				WebAuthn: schema.WebAuthn{
					Disable: true,
				},
				MobileCredential: schema.MobileCredential{
					Disable: true,
				},
			}

			ConfigurationGET(mock.Ctx)

			mock.Assert200OK(s.T(), configurationBody{
				MobileCredentialNonceModes: []string{"number"},
				AvailableMethods:           []string{},
				PasswordChangeDisabled:     tc.passwordChangeDisable,
				PasswordResetDisabled:      tc.passwordResetDisable,
			})
		})
	}
}

func (s *ConfigurationHandlerFixture) TestShouldReportRecoveryCodesDisabled() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI: schema.DuoAPI{
			Disable: true,
		},
		TOTP: schema.TOTP{
			Disable: true,
		},
		WebAuthn: schema.WebAuthn{
			Disable: true,
		},
		RecoveryCodes: schema.RecoveryCodes{
			Disable: true,
		},
		MobileCredential: schema.MobileCredential{
			Disable: true,
		},
	}

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{},
		RecoveryCodesDisabled:      true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldExposeMobileCredentialNonceModes() {
	testCases := []struct {
		name     string
		have     schema.MobileCredential
		expected []string
	}{
		{"ShouldOfferBoth", schema.MobileCredential{SignInNonceLength: 2}, []string{"number", "pictures"}},
		{"ShouldOnlyOfferNumberWhenDisabled", schema.MobileCredential{SignInNonceLength: 2, DisablePictures: true}, []string{"number"}},
		{"ShouldOnlyOfferNumberWithoutSignInNonce", schema.MobileCredential{SignInNonceLength: 0}, []string{"number"}},
		{"ShouldOfferEveryMode", schema.MobileCredential{SignInNonceLength: 2, EnableApproveOnly: true}, []string{"number", "pictures", "none"}},
		{"ShouldOnlyOfferNumberWithoutSignInNonceWhenApproveOnlyEnabled", schema.MobileCredential{SignInNonceLength: 0, EnableApproveOnly: true}, []string{"number"}},
	}

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			tc.have.Attestation.Mode = schema.MobileCredentialAttestationModeNone

			mock.Ctx.Configuration = schema.Configuration{
				DuoAPI:           schema.DuoAPI{Disable: true},
				TOTP:             schema.TOTP{Disable: true},
				WebAuthn:         schema.WebAuthn{Disable: true},
				MobileCredential: tc.have,
			}

			ConfigurationGET(mock.Ctx)

			mock.Assert200OK(t, configurationBody{
				MobileCredentialNonceModes:   tc.expected,
				AvailableMethods:             []string{"mobile_app"},
				MobileCredentialEnabled:      true,
				MobileCredentialRegistration: true,
			})
		})
	}
}

func (s *ConfigurationHandlerFixture) TestShouldExposeMobileCredentialRegistration() {
	testCases := []struct {
		name     string
		have     schema.MobileCredential
		methods  []string
		expected bool
	}{
		{
			"ShouldBeUnavailableWhenRequiredWithoutIdentities",
			schema.MobileCredential{Attestation: schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModeRequired}},
			[]string{"mobile_app"},
			false,
		},
		{
			"ShouldBeAvailableWhenRequiredWithAppleIdentity",
			schema.MobileCredential{Attestation: schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModeRequired, Apple: []schema.MobileCredentialAppleIdentity{{}}}},
			[]string{"mobile_app"},
			true,
		},
		{
			"ShouldBeAvailableWhenRequiredWithAndroidIdentity",
			schema.MobileCredential{Attestation: schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModeRequired, Android: []schema.MobileCredentialAndroidIdentity{{}}}},
			[]string{"mobile_app"},
			true,
		},
		{
			"ShouldBeAvailableWhenPreferred",
			schema.MobileCredential{Attestation: schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModePreferred}},
			[]string{"mobile_app"},
			true,
		},
		{
			"ShouldBeAvailableWhenNone",
			schema.MobileCredential{Attestation: schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModeNone}},
			[]string{"mobile_app"},
			true,
		},
		{
			"ShouldBeUnavailableWhenDisabled",
			schema.MobileCredential{Disable: true, Attestation: schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModeNone}},
			[]string{},
			false,
		},
	}

	for _, tc := range testCases {
		s.T().Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.Ctx.Configuration = schema.Configuration{
				DuoAPI:           schema.DuoAPI{Disable: true},
				TOTP:             schema.TOTP{Disable: true},
				WebAuthn:         schema.WebAuthn{Disable: true},
				MobileCredential: tc.have,
			}

			ConfigurationGET(mock.Ctx)

			mock.Assert200OK(t, configurationBody{
				MobileCredentialNonceModes:   []string{"number"},
				AvailableMethods:             tc.methods,
				MobileCredentialEnabled:      len(tc.methods) != 0,
				MobileCredentialRegistration: tc.expected,
			})
		})
	}
}

func (s *ConfigurationHandlerFixture) TestShouldExposeMobileCredentialWithoutSignIn() {
	s.mock.Ctx.Configuration = schema.Configuration{
		DuoAPI:   schema.DuoAPI{Disable: true},
		TOTP:     schema.TOTP{Disable: false},
		WebAuthn: schema.WebAuthn{Disable: true},
		MobileCredential: schema.MobileCredential{
			DisableSignIn:     true,
			SignInNonceLength: 2,
			Attestation:       schema.MobileCredentialAttestation{Mode: schema.MobileCredentialAttestationModeNone},
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "two_factor",
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes:   []string{"number", "pictures"},
		AvailableMethods:             []string{"totp"},
		MobileCredentialEnabled:      true,
		MobileCredentialRegistration: true,
	})
}

func TestRunSuite(t *testing.T) {
	s := new(ConfigurationHandlerFixture)
	suite.Run(t, s)
}

func (s *ConfigurationHandlerFixture) TestShouldHaveNoMethodsWhenNothingUsesASecondFactor() {
	s.mock.Ctx.Configuration = schema.Configuration{
		TOTP:     schema.TOTP{Disable: false},
		WebAuthn: schema.WebAuthn{Disable: false},
		DuoAPI:   schema.DuoAPI{Disable: false},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules:         []schema.AccessControlRule{},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{},
	})
}

func (s *ConfigurationHandlerFixture) TestShouldHaveMethodsWhenElevationRequiresASecondFactor() {
	s.mock.Ctx.Configuration = schema.Configuration{
		TOTP:     schema.TOTP{Disable: false},
		WebAuthn: schema.WebAuthn{Disable: false},
		DuoAPI:   schema.DuoAPI{Disable: false},
		IdentityValidation: schema.IdentityValidation{
			ElevatedSession: schema.IdentityValidationElevatedSession{RequireSecondFactor: true},
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules:         []schema.AccessControlRule{},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"totp", "webauthn", "mobile_push", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldHaveMethodsWhenElevationSkipsOnASecondFactor() {
	s.mock.Ctx.Configuration = schema.Configuration{
		TOTP:     schema.TOTP{Disable: false},
		WebAuthn: schema.WebAuthn{Disable: false},
		DuoAPI:   schema.DuoAPI{Disable: false},
		IdentityValidation: schema.IdentityValidation{
			ElevatedSession: schema.IdentityValidationElevatedSession{SkipSecondFactor: true},
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules:         []schema.AccessControlRule{},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"totp", "webauthn", "mobile_push", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}

func (s *ConfigurationHandlerFixture) TestShouldRespectDisabledMethodsWhenOnlyElevationUsesThem() {
	s.mock.Ctx.Configuration = schema.Configuration{
		TOTP:     schema.TOTP{Disable: true},
		WebAuthn: schema.WebAuthn{Disable: false},
		DuoAPI:   schema.DuoAPI{Disable: true},
		IdentityValidation: schema.IdentityValidation{
			ElevatedSession: schema.IdentityValidationElevatedSession{RequireSecondFactor: true},
		},
		AccessControl: schema.AccessControl{
			DefaultPolicy: "one_factor",
			Rules:         []schema.AccessControlRule{},
		}}

	s.mock.Ctx.Providers.Authorizer = authorization.NewAuthorizer(&s.mock.Ctx.Configuration)

	ConfigurationGET(s.mock.Ctx)

	s.mock.Assert200OK(s.T(), configurationBody{
		MobileCredentialNonceModes: []string{"number"},
		AvailableMethods:           []string{"webauthn", "mobile_app"},
		MobileCredentialEnabled:    true,
	})
}
