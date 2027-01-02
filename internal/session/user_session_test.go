// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/authorization"
)

func TestUserSession_SetFactors(t *testing.T) {
	testCases := []struct {
		name   string
		setup  func(session *UserSession)
		expect *UserSession
	}{
		{
			"ShouldSetOneFactorPassword",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), true)
			},
			&UserSession{
				Username:                  "john",
				KeepMeLoggedIn:            true,
				LastActivity:              10000,
				FirstFactorAuthnTimestamp: 10000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
				},
			},
		},
		{
			"ShouldSetOneFactorPasskey",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPasskey(time.Unix(10000, 0), true, true, true, true)
			},
			&UserSession{
				Username:                  "john",
				KeepMeLoggedIn:            true,
				LastActivity:              10000,
				FirstFactorAuthnTimestamp: 10000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					WebAuthn:             true,
					WebAuthnHardware:     true,
					WebAuthnUserVerified: true,
					WebAuthnUserPresence: true,
				},
			},
		},
		{
			"ShouldSetTwoFactorPassword",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPasskey(time.Unix(10000, 0), true, true, true, true)
				session.SetTwoFactorPassword(time.Unix(20000, 0))
			},
			&UserSession{
				Username:                   "john",
				KeepMeLoggedIn:             true,
				LastActivity:               20000,
				FirstFactorAuthnTimestamp:  10000,
				SecondFactorAuthnTimestamp: 20000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					WebAuthn:                     true,
					WebAuthnHardware:             true,
					WebAuthnUserVerified:         true,
					WebAuthnUserPresence:         true,
				},
			},
		},
		{
			"ShouldSetOneFactorExternalIdentityWithOnlyTheFederatedIdentityReference",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorExternalIdentity(time.Unix(10000, 0), time.Time{}, true)
			},
			&UserSession{
				Username:                   "john",
				KeepMeLoggedIn:             true,
				LastActivity:               10000,
				FirstFactorAuthnTimestamp:  10000,
				FirstFactorAuthnUnverified: true,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					FederatedIdentity: true,
				},
			},
		},
		{
			"ShouldSetOneFactorExternalIdentityAndMergeTrustedAuthenticationMethodReferences",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorExternalIdentity(time.Unix(10000, 0), time.Time{}, true)
				session.AuthenticationMethodRefs = session.AuthenticationMethodRefs.Merge(authorization.NewAuthenticationMethodsReferencesFromClaim([]string{"pwd", "otp"}))
			},
			&UserSession{
				Username:                   "john",
				KeepMeLoggedIn:             true,
				LastActivity:               10000,
				FirstFactorAuthnTimestamp:  10000,
				FirstFactorAuthnUnverified: true,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					FederatedIdentity:   true,
					UsernameAndPassword: true,
					TOTP:                true,
				},
			},
		},
		{
			"ShouldSetOneFactorPasswordAndTwoFactorDuo",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), true)
				session.SetTwoFactorDuo(time.Unix(20000, 0))
			},
			&UserSession{
				Username:                             "john",
				KeepMeLoggedIn:                       true,
				LastActivity:                         20000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           20000,
				SecondFactorPossessionAuthnTimestamp: 20000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					Duo:                          true,
				},
			},
		},
		{
			"ShouldSetOneFactorPasswordAndTwoFactorRecoveryCode",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), false)
				session.SetTwoFactorRecoveryCode(time.Unix(20000, 0))
			},
			&UserSession{
				Username:                   "john",
				LastActivity:               20000,
				FirstFactorAuthnTimestamp:  10000,
				SecondFactorAuthnTimestamp: 20000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					RecoveryCode:                 true,
				},
			},
		},
		{
			"ShouldSetOneFactorPasswordAndTwoFactorTOTP",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), true)
				session.SetTwoFactorTOTP(time.Unix(20000, 0))
			},
			&UserSession{
				Username:                             "john",
				KeepMeLoggedIn:                       true,
				LastActivity:                         20000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           20000,
				SecondFactorPossessionAuthnTimestamp: 20000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					TOTP:                         true,
				},
			},
		},
		{
			"ShouldSetOneFactorPasswordAndTwoFactorWebAuthn",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), true)
				session.SetTwoFactorWebAuthn(time.Unix(20000, 0), true, true, true)
			},
			&UserSession{
				Username:                             "john",
				KeepMeLoggedIn:                       true,
				LastActivity:                         20000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           20000,
				SecondFactorPossessionAuthnTimestamp: 20000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					WebAuthn:                     true,
					WebAuthnHardware:             true,
					WebAuthnUserVerified:         true,
					WebAuthnUserPresence:         true,
				},
			},
		},
		{
			"ShouldSetPossessionTimestampForTOTP",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), false)
				session.SetTwoFactorRecoveryCode(time.Unix(20000, 0))
				session.SetTwoFactorTOTP(time.Unix(30000, 0))
			},
			&UserSession{
				Username:                             "john",
				LastActivity:                         30000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           30000,
				SecondFactorPossessionAuthnTimestamp: 30000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					RecoveryCode:                 true,
					TOTP:                         true,
				},
			},
		},
		{
			"ShouldSetPossessionTimestampForWebAuthn",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), false)
				session.SetTwoFactorRecoveryCode(time.Unix(20000, 0))
				session.SetTwoFactorWebAuthn(time.Unix(30000, 0), false, true, false)
			},
			&UserSession{
				Username:                             "john",
				LastActivity:                         30000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           30000,
				SecondFactorPossessionAuthnTimestamp: 30000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					RecoveryCode:                 true,
					WebAuthn:                     true,
					WebAuthnSoftware:             true,
					WebAuthnUserPresence:         true,
				},
			},
		},
		{
			"ShouldSetPossessionTimestampForDuo",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), false)
				session.SetTwoFactorRecoveryCode(time.Unix(20000, 0))
				session.SetTwoFactorDuo(time.Unix(30000, 0))
			},
			&UserSession{
				Username:                             "john",
				LastActivity:                         30000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           30000,
				SecondFactorPossessionAuthnTimestamp: 30000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					RecoveryCode:                 true,
					Duo:                          true,
				},
			},
		},
		{
			"ShouldNotSetPossessionTimestampForRecoveryCode",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPassword(time.Unix(10000, 0), false)
				session.SetTwoFactorTOTP(time.Unix(20000, 0))
				session.SetTwoFactorRecoveryCode(time.Unix(30000, 0))
			},
			&UserSession{
				Username:                             "john",
				LastActivity:                         30000,
				FirstFactorAuthnTimestamp:            10000,
				SecondFactorAuthnTimestamp:           30000,
				SecondFactorPossessionAuthnTimestamp: 20000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					TOTP:                         true,
					RecoveryCode:                 true,
				},
			},
		},
		{
			"ShouldNotSetPossessionTimestampForPasswordAsSecondFactor",
			func(session *UserSession) {
				*session = NewUserSession("john")
				session.SetOneFactorPasskey(time.Unix(10000, 0), false, true, true, true)
				session.SetTwoFactorPassword(time.Unix(30000, 0))
			},
			&UserSession{
				Username:                   "john",
				LastActivity:               30000,
				FirstFactorAuthnTimestamp:  10000,
				SecondFactorAuthnTimestamp: 30000,
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					UsernameAndPassword:          true,
					WebAuthn:                     true,
					WebAuthnHardware:             true,
					WebAuthnUserVerified:         true,
					WebAuthnUserPresence:         true,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			session := &UserSession{}

			tc.setup(session)

			assert.Equal(t, tc.expect, session)
		})
	}
}

func TestUserSession_SetOneFactorExternalIdentityAuthenticatedTime(t *testing.T) {
	now := time.Unix(10000, 0)

	testCases := []struct {
		name          string
		authenticated time.Time
		expected      int64
	}{
		{"ShouldUseNowWhenUnknown", time.Time{}, 10000},
		{"ShouldUseAnEarlierTime", now.Add(-time.Hour), 6400},
		{"ShouldNotUseALaterTime", now.Add(time.Hour), 10000},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := new(NewUserSession("john"))

			s.SetOneFactorExternalIdentity(now, tc.authenticated, false)

			assert.Equal(t, tc.expected, s.FirstFactorAuthnTimestamp)
			assert.Equal(t, tc.expected, s.LastAuthenticatedTime().Unix())
			assert.Equal(t, int64(10000), s.LastActivity, "the user is active now whenever they authenticated")
		})
	}
}

func TestUserSession_LastVerifiedAuthenticatedTime(t *testing.T) {
	now := time.Unix(10000, 0)

	testCases := []struct {
		name     string
		have     func(session *UserSession)
		expected int64
		reported int64
	}{
		{
			"ShouldUseThePassword",
			func(session *UserSession) { session.SetOneFactorPassword(now, false) },
			10000, 10000,
		},
		{
			"ShouldUseTheTimeOfTheExternalProvider",
			func(session *UserSession) { session.SetOneFactorExternalIdentity(now, now.Add(-time.Hour), false) },
			6400, 6400,
		},
		{
			"ShouldNotUseAnUnknownTime",
			func(session *UserSession) { session.SetOneFactorExternalIdentity(now, time.Time{}, false) },
			time.Time{}.Unix(), 10000,
		},
		{
			"ShouldNotUseATimeWithoutAnAuthentication",
			func(session *UserSession) {},
			time.Time{}.Unix(), 0,
		},
		{
			"ShouldUseTheSecondFactorAfterAnUnknownTime",
			func(session *UserSession) {
				session.SetOneFactorExternalIdentity(now, time.Time{}, false)
				session.SetTwoFactorTOTP(now.Add(time.Minute))
			},
			10060, 10060,
		},
		{
			"ShouldUseThePasswordAfterAnUnknownTime",
			func(session *UserSession) {
				session.SetOneFactorExternalIdentity(now, time.Time{}, false)
				session.SetOneFactorReauthenticate(now.Add(time.Minute))
			},
			10060, 10060,
		},
		{
			"ShouldUseTheReauthenticationAtTheExternalProvider",
			func(session *UserSession) {
				session.SetOneFactorExternalIdentity(now, time.Time{}, false)
				session.SetOneFactorExternalIdentityReauthenticate(now.Add(time.Minute), now.Add(time.Second*50))
			},
			10050, 10050,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := new(NewUserSession("john"))

			tc.have(s)

			assert.Equal(t, tc.expected, s.LastVerifiedAuthenticatedTime().Unix())
			assert.Equal(t, tc.reported, s.LastAuthenticatedTime().Unix())
		})
	}
}

func TestUserSession_SetOneFactorExternalIdentityAuthenticationLevel(t *testing.T) {
	testCases := []struct {
		Name     string
		Claim    []string
		Trust    bool
		Expected authentication.Level
	}{
		{
			Name:     "ShouldBeOneFactorWithoutTrustedAuthenticationMethodReferences",
			Claim:    []string{"pwd"},
			Trust:    false,
			Expected: authentication.OneFactor,
		},
		{
			Name:     "ShouldBeOneFactorWithTrustedKnowledgeFactor",
			Claim:    []string{"pwd"},
			Trust:    true,
			Expected: authentication.OneFactor,
		},
		{
			Name:     "ShouldBeTwoFactorWithTrustedKnowledgeAndPossessionFactors",
			Claim:    []string{"pwd", "otp"},
			Trust:    true,
			Expected: authentication.TwoFactor,
		},
		{
			Name:     "ShouldBeOneFactorWithTrustedButUnmappedAuthenticationMethodReferences",
			Claim:    []string{"face"},
			Trust:    true,
			Expected: authentication.OneFactor,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			s := new(NewUserSession("john"))

			s.SetOneFactorExternalIdentity(time.Unix(10000, 0), time.Time{}, false)

			if tc.Trust {
				s.AuthenticationMethodRefs = s.AuthenticationMethodRefs.Merge(authorization.NewAuthenticationMethodsReferencesFromClaim(tc.Claim))
			}

			assert.Equal(t, tc.Expected, s.AuthenticationLevel(false))
			assert.False(t, s.IsAnonymous())
		})
	}
}

func TestUserSession_FederatedIdentitySecondFactor(t *testing.T) {
	testCases := []struct {
		Name     string
		Setup    func(s *UserSession)
		Second   func(s *UserSession)
		Expected authentication.Level
		RFC8176  []string
	}{
		{
			Name:     "ShouldBeOneFactorWithFederatedIdentityAlone",
			Setup:    nil,
			Second:   nil,
			Expected: authentication.OneFactor,
			RFC8176:  nil,
		},
		{
			Name:     "ShouldBeTwoFactorWithFederatedIdentityAndTOTP",
			Setup:    nil,
			Second:   func(s *UserSession) { s.SetTwoFactorTOTP(time.Unix(20000, 0)) },
			Expected: authentication.TwoFactor,
			RFC8176:  []string{"otp"},
		},
		{
			Name:     "ShouldBeTwoFactorWithFederatedIdentityAndDuo",
			Setup:    nil,
			Second:   func(s *UserSession) { s.SetTwoFactorDuo(time.Unix(20000, 0)) },
			Expected: authentication.TwoFactor,
			RFC8176:  []string{"sms"},
		},
		{
			Name:     "ShouldBeTwoFactorWithFederatedIdentityAndWebAuthn",
			Setup:    nil,
			Second:   func(s *UserSession) { s.SetTwoFactorWebAuthn(time.Unix(20000, 0), true, true, false) },
			Expected: authentication.TwoFactor,
			RFC8176:  []string{"pop", "hwk", "user"},
		},
		{
			Name:     "ShouldRemainOneFactorWithFederatedIdentityAndAKnowledgeFactor",
			Setup:    nil,
			Second:   func(s *UserSession) { s.SetTwoFactorPassword(time.Unix(20000, 0)) },
			Expected: authentication.OneFactor,
			RFC8176:  []string{"pwd", "kba"},
		},
		{
			Name: "ShouldBeTwoFactorWithPasswordAndTOTP",
			Setup: func(s *UserSession) {
				s.SetOneFactorPassword(time.Unix(10000, 0), false)
			},
			Second:   func(s *UserSession) { s.SetTwoFactorTOTP(time.Unix(20000, 0)) },
			Expected: authentication.TwoFactor,
			RFC8176:  []string{"pwd", "kba", "otp", "mfa"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			s := new(NewUserSession("john"))

			if tc.Setup != nil {
				tc.Setup(s)
			} else {
				s.SetOneFactorExternalIdentity(time.Unix(10000, 0), time.Time{}, false)
			}

			if tc.Second != nil {
				tc.Second(s)
			}

			assert.Equal(t, tc.Expected, s.AuthenticationLevel(false))
			assert.Equal(t, tc.RFC8176, s.AuthenticationMethodRefs.MarshalRFC8176())
		})
	}
}

func TestUserSession_FederatedIdentityIsNotAFactor(t *testing.T) {
	s := new(NewUserSession("john"))

	s.SetOneFactorExternalIdentity(time.Unix(10000, 0), time.Time{}, false)

	assert.True(t, s.AuthenticationMethodRefs.FederatedIdentity)
	assert.False(t, s.AuthenticationMethodRefs.FactorKnowledge())
	assert.False(t, s.AuthenticationMethodRefs.FactorPossession())
	assert.False(t, s.AuthenticationMethodRefs.MultiFactorAuthentication())
	assert.Empty(t, s.AuthenticationMethodRefs.MarshalRFC8176())
	assert.Equal(t, authentication.OneFactor, s.AuthenticationLevel(false))
	assert.Equal(t, authentication.OneFactor, s.AuthenticationLevel(true))
	assert.False(t, s.IsAnonymous())
}

func TestUserSession_AuthenticationLevel(t *testing.T) {
	testCases := []struct {
		name     string
		have     *UserSession
		passkey  bool
		expected authentication.Level
	}{
		{
			"ShouldHandleAnonymous",
			&UserSession{},
			false,
			authentication.NotAuthenticated,
		},
		{
			"ShouldHandleTwoFactorTOTP",
			&UserSession{
				Username: "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					TOTP:                         true,
				},
			},
			false,
			authentication.TwoFactor,
		},
		{
			"ShouldHandleTwoFactorWebAuthn",
			&UserSession{
				Username: "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					WebAuthn:                     true,
				},
			},
			false,
			authentication.TwoFactor,
		},
		{
			"ShouldHandleTwoFactorDuo",
			&UserSession{
				Username: "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					Duo:                          true,
				},
			},
			false,
			authentication.TwoFactor,
		},
		{
			"ShouldHandleTwoFactorWebAuthnPasskey",
			&UserSession{
				Username: "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					KnowledgeBasedAuthentication: true,
					WebAuthn:                     true,
				},
			},
			true,
			authentication.TwoFactor,
		},
		{
			"ShouldHandleTwoFactorWebAuthnPasskeyWithoutKnowledge",
			&UserSession{
				Username: "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					WebAuthn: true,
				},
			},
			true,
			authentication.OneFactor,
		},
		{
			"ShouldHandleTwoFactorWebAuthnPasskeyWithoutKnowledgeWithUserVerification",
			&UserSession{
				Username: "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
					WebAuthn:             true,
					WebAuthnUserVerified: true,
				},
			},
			true,
			authentication.TwoFactor,
		},
		{
			"ShouldHandleNoAMR",
			&UserSession{
				Username:                 "john",
				AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{},
			},
			true,
			authentication.NotAuthenticated,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.AuthenticationLevel(tc.passkey))
		})
	}
}

func TestUserSession_SetTwoFactorWebAuthn(t *testing.T) {
	testCases := []struct {
		name                         string
		at                           time.Time
		hardware, presence, verified bool
		expected                     authorization.AuthenticationMethodsReferences
	}{
		{
			"ShouldHandleHardware",
			time.Unix(1000, 0),
			true,
			true,
			true,
			authorization.AuthenticationMethodsReferences{
				WebAuthn:             true,
				WebAuthnHardware:     true,
				WebAuthnUserPresence: true,
				WebAuthnUserVerified: true,
			},
		},
		{
			"ShouldHandleSoftware",
			time.Unix(1000, 0),
			false,
			true,
			true,
			authorization.AuthenticationMethodsReferences{
				WebAuthn:             true,
				WebAuthnSoftware:     true,
				WebAuthnUserPresence: true,
				WebAuthnUserVerified: true,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := &UserSession{}

			actual.SetTwoFactorWebAuthn(tc.at, tc.hardware, tc.presence, tc.verified)

			assert.Equal(t, tc.expected, actual.AuthenticationMethodRefs)
		})
	}
}

func TestUserSession_Misc(t *testing.T) {
	session := &UserSession{}

	assert.True(t, session.IsAnonymous())
}

func TestUserSessionPasswordChangeRequired(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()

	session := NewDefaultUserSession()
	assert.False(t, session.IsPasswordChangeRequired())

	session.SetPasswordChangeRequired(now, "john")

	assert.True(t, session.IsPasswordChangeRequired())
	assert.Equal(t, now.Unix(), session.LastActivity)
	require.NotNil(t, session.PasswordChangeRequiredUsername)
	assert.Equal(t, "john", *session.PasswordChangeRequiredUsername)
	assert.Equal(t, authentication.NotAuthenticated, session.AuthenticationLevel(false))

	session.PasswordChangeRequiredUsername = new("")
	assert.False(t, session.IsPasswordChangeRequired())
}

func TestUserSessionAuthenticatedTimes(t *testing.T) {
	first := time.Unix(1700000010, 0).UTC()
	second := time.Unix(1700000020, 0).UTC()

	session := &UserSession{
		FirstFactorAuthnTimestamp:  first.Unix(),
		SecondFactorAuthnTimestamp: second.Unix(),
	}

	assert.Equal(t, first, session.GetFirstFactorAuthn())
	assert.Equal(t, second, session.GetSecondFactorAuthn())
	assert.Equal(t, second, session.LastAuthenticatedTime())

	actual, err := session.AuthenticatedTime(authorization.OneFactor)
	require.NoError(t, err)
	assert.Equal(t, first, actual)

	actual, err = session.AuthenticatedTime(authorization.TwoFactor)
	require.NoError(t, err)
	assert.Equal(t, second, actual)

	actual, err = session.AuthenticatedTime(authorization.Denied)
	assert.EqualError(t, err, "invalid authorization level")
	assert.Equal(t, time.Unix(0, 0).UTC(), actual)

	session.FirstFactorAuthnTimestamp = second.Add(time.Minute).Unix()

	assert.Equal(t, session.GetFirstFactorAuthn(), session.LastAuthenticatedTime())
}
