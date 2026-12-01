// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/session"
)

func TestNewReauthenticationState(t *testing.T) {
	now := time.Unix(1700000000, 0)
	fresh := now.Add(-time.Minute).Unix()
	boundary := now.Add(-time.Minute * 5).Unix()
	stale := now.Add(-time.Minute*5 - time.Second).Unix()

	notRequired := middlewares.ReauthenticationState{Methods: []string{}}
	password := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodPassword}}
	secondFactor := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodSecondFactor}}
	both := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodPassword, middlewares.ReauthenticationMethodSecondFactor}}

	testCases := []struct {
		name       string
		mode       string
		first      int64
		possession int64
		enrollment middlewares.Enrollment
		expected   middlewares.ReauthenticationState
	}{
		{"ShouldNotRequireWhenEmpty", "", 0, 0, middlewares.EnrollmentUnknown, notRequired},
		{"ShouldNotRequireWhenDisabled", schema.ElevatedSessionReauthenticationDisabled, 0, 0, middlewares.EnrollmentUnknown, notRequired},
		{"ShouldPasswordFresh", schema.ElevatedSessionReauthenticationPassword, fresh, 0, middlewares.EnrollmentUnknown, notRequired},
		{"ShouldPasswordBoundary", schema.ElevatedSessionReauthenticationPassword, boundary, 0, middlewares.EnrollmentUnknown, notRequired},
		{"ShouldPasswordStale", schema.ElevatedSessionReauthenticationPassword, stale, 0, middlewares.EnrollmentUnknown, password},
		{"ShouldPasswordNever", schema.ElevatedSessionReauthenticationPassword, 0, 0, middlewares.EnrollmentUnknown, password},
		{"ShouldPasswordIgnoreSecondFactor", schema.ElevatedSessionReauthenticationPassword, stale, fresh, middlewares.EnrollmentSecondFactor, password},
		{"ShouldSecondFactorEnrolledFresh", schema.ElevatedSessionReauthenticationSecondFactor, stale, fresh, middlewares.EnrollmentSecondFactor, notRequired},
		{"ShouldSecondFactorEnrolledStale", schema.ElevatedSessionReauthenticationSecondFactor, fresh, stale, middlewares.EnrollmentSecondFactor, secondFactor},
		{"ShouldSecondFactorNoneFallbackPasswordFresh", schema.ElevatedSessionReauthenticationSecondFactor, fresh, 0, middlewares.EnrollmentNone, notRequired},
		{"ShouldSecondFactorNoneFallbackPasswordStale", schema.ElevatedSessionReauthenticationSecondFactor, stale, 0, middlewares.EnrollmentNone, password},
		{"ShouldSecondFactorUnknownFailClosedEvenIfFresh", schema.ElevatedSessionReauthenticationSecondFactor, fresh, fresh, middlewares.EnrollmentUnknown, secondFactor},
		{"ShouldAnyEnrolledPasswordFresh", schema.ElevatedSessionReauthenticationAny, fresh, stale, middlewares.EnrollmentSecondFactor, notRequired},
		{"ShouldAnyEnrolledSecondFactorFresh", schema.ElevatedSessionReauthenticationAny, stale, fresh, middlewares.EnrollmentSecondFactor, notRequired},
		{"ShouldAnyEnrolledStale", schema.ElevatedSessionReauthenticationAny, stale, stale, middlewares.EnrollmentSecondFactor, both},
		{"ShouldAnyNonePasswordOnly", schema.ElevatedSessionReauthenticationAny, stale, fresh, middlewares.EnrollmentNone, password},
		{"ShouldAnyUnknownFailClosedPasswordOnly", schema.ElevatedSessionReauthenticationAny, fresh, fresh, middlewares.EnrollmentUnknown, password},
		{"ShouldNotRequireForUnknownMode", "unknown", 0, 0, middlewares.EnrollmentSecondFactor, notRequired},
		{"ShouldSecondFactorEnrolledNever", schema.ElevatedSessionReauthenticationSecondFactor, fresh, 0, middlewares.EnrollmentSecondFactor, secondFactor},
		{"ShouldSecondFactorEnrolledBoundary", schema.ElevatedSessionReauthenticationSecondFactor, stale, boundary, middlewares.EnrollmentSecondFactor, notRequired},
		{"ShouldAnyEnrolledNever", schema.ElevatedSessionReauthenticationAny, 0, 0, middlewares.EnrollmentSecondFactor, both},
		{"ShouldAnyEnrolledBoundary", schema.ElevatedSessionReauthenticationAny, boundary, boundary, middlewares.EnrollmentSecondFactor, notRequired},
		{"ShouldAnyNoneFresh", schema.ElevatedSessionReauthenticationAny, fresh, 0, middlewares.EnrollmentNone, notRequired},
		{"ShouldAnyNoneNever", schema.ElevatedSessionReauthenticationAny, 0, 0, middlewares.EnrollmentNone, password},
		{"ShouldSecondFactorNoneFallbackPasswordNever", schema.ElevatedSessionReauthenticationSecondFactor, 0, 0, middlewares.EnrollmentNone, password},
		{"ShouldSecondFactorUnknownFailClosedWhenStale", schema.ElevatedSessionReauthenticationSecondFactor, stale, stale, middlewares.EnrollmentUnknown, secondFactor},
		{"ShouldAnyUnknownFailClosedWhenNever", schema.ElevatedSessionReauthenticationAny, 0, 0, middlewares.EnrollmentUnknown, password},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			userSession := &session.UserSession{
				FirstFactorAuthnTimestamp:            tc.first,
				SecondFactorPossessionAuthnTimestamp: tc.possession,
			}

			assert.Equal(t, tc.expected, middlewares.NewReauthenticationState(tc.mode, time.Minute*5, userSession, now, tc.enrollment))
		})
	}
}

func TestNewReauthenticationStateShouldNotAcceptNonPossessionSecondFactor(t *testing.T) {
	now := time.Unix(1700000000, 0)
	fresh := now.Add(-time.Minute).Unix()
	stale := now.Add(-time.Hour).Unix()

	userSession := &session.UserSession{
		FirstFactorAuthnTimestamp:  stale,
		SecondFactorAuthnTimestamp: fresh,
	}

	expected := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodSecondFactor}}

	assert.Equal(t, expected, middlewares.NewReauthenticationState(schema.ElevatedSessionReauthenticationSecondFactor, time.Minute*5, userSession, now, middlewares.EnrollmentSecondFactor))

	expected = middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodPassword, middlewares.ReauthenticationMethodSecondFactor}}

	assert.Equal(t, expected, middlewares.NewReauthenticationState(schema.ElevatedSessionReauthenticationAny, time.Minute*5, userSession, now, middlewares.EnrollmentSecondFactor))
}

func TestGetAdminReauthenticationState(t *testing.T) {
	now := time.Unix(1700000000, 0)
	fresh := now.Add(-time.Minute).Unix()
	stale := now.Add(-time.Minute*5 - time.Second).Unix()

	notRequired := middlewares.ReauthenticationState{Methods: []string{}}
	password := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodPassword}}
	secondFactor := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodSecondFactor}}
	both := middlewares.ReauthenticationState{Required: true, Methods: []string{middlewares.ReauthenticationMethodPassword, middlewares.ReauthenticationMethodSecondFactor}}

	testCases := []struct {
		Name     string
		Mode     string
		Session  session.UserSession
		Setup    func(mock *mocks.MockAutheliaCtx)
		Expected middlewares.ReauthenticationState
	}{
		{
			Name:     "ShouldNotLoadUserInfoForPassword",
			Mode:     schema.ElevatedSessionReauthenticationPassword,
			Session:  session.UserSession{Username: john},
			Expected: password,
		},
		{
			Name:    "ShouldLoadEnrollmentForSecondFactor",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldFallbackToPasswordWhenNotEnrolled",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldLoadEnrollmentForAny",
			Mode:    schema.ElevatedSessionReauthenticationAny,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected: both,
		},
		{
			Name:    "ShouldLoadEnrollmentForSecondFactorWebAuthnOnly",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasWebAuthn: true}, nil)
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldLoadEnrollmentForSecondFactorDuoOnly",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasDuo: true}, nil)
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldFallbackToPasswordWhenOnlyMethodTOTPDisabled",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.TOTP.Disable = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldFallbackToPasswordWhenOnlyMethodWebAuthnDisabled",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.WebAuthn.Disable = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasWebAuthn: true}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldFallbackToPasswordWhenOnlyMethodDuoDisabled",
			Mode:    schema.ElevatedSessionReauthenticationAny,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.DuoAPI.Disable = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasDuo: true}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldFallbackToPasswordWhenOnlyMethodMobileAppDisabled",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.MobileCredential.Disable = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasMobileApp: true}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldFallbackToPasswordWhenOnlyMethodMobileAppSignInDisabled",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.MobileCredential.DisableSignIn = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasMobileApp: true}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldCountRemainingEnabledMethodWhenAnotherDisabled",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.TOTP.Disable = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true, HasDuo: true}, nil)
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldNotOfferPasswordOnStorageErrorForSecondFactor",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{}, errors.New("bad storage"))
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldOfferPasswordOnStorageErrorForAny",
			Mode:    schema.ElevatedSessionReauthenticationAny,
			Session: session.UserSession{Username: john},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{}, errors.New("bad storage"))
			},
			Expected: password,
		},
		{
			Name:     "ShouldRequirePasswordWhenFirstFactorIsStale",
			Mode:     schema.ElevatedSessionReauthenticationPassword,
			Session:  session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Expected: password,
		},
		{
			Name:     "ShouldNotRequireWhenFirstFactorIsFresh",
			Mode:     schema.ElevatedSessionReauthenticationPassword,
			Session:  session.UserSession{Username: john, FirstFactorAuthnTimestamp: fresh},
			Expected: notRequired,
		},
		{
			Name:     "ShouldNotLoadUserInfoInPasswordMode",
			Mode:     schema.ElevatedSessionReauthenticationPassword,
			Session:  session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: stale},
			Expected: password,
		},
		{
			Name:    "ShouldRequireSecondFactorWhenPossessionFactorIsStale",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: fresh, SecondFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: stale},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldNotRequireWhenPossessionFactorIsFresh",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorAuthnTimestamp: fresh, SecondFactorPossessionAuthnTimestamp: fresh},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasWebAuthn: true}, nil)
			},
			Expected: notRequired,
		},
		{
			Name: "ShouldNotAcceptTwoFactorSessionWithoutPossessionFactor",
			Mode: schema.ElevatedSessionReauthenticationSecondFactor,
			Session: func() session.UserSession {
				userSession := session.NewUserSession(john)

				userSession.SetOneFactorPassword(now.Add(-time.Hour), false)
				userSession.SetTwoFactorRecoveryCode(now.Add(-time.Minute))

				return userSession
			}(),
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected: secondFactor,
		},
		{
			Name:    "ShouldFallBackToPasswordWhenAdministratorHasNoMethod",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldIgnoreMethodsDisabledInConfiguration",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.TOTP.Disable = true
				mock.Ctx.Configuration.WebAuthn.Disable = true
				mock.Ctx.Configuration.DuoAPI.Disable = true
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true, HasWebAuthn: true, HasDuo: true}, nil)
			},
			Expected: password,
		},
		{
			Name:    "ShouldAcceptEitherInAnyMode",
			Mode:    schema.ElevatedSessionReauthenticationAny,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{HasTOTP: true}, nil)
			},
			Expected: notRequired,
		},
		{
			Name:    "ShouldRequireWhenUserInfoLookupFails",
			Mode:    schema.ElevatedSessionReauthenticationSecondFactor,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: fresh, SecondFactorPossessionAuthnTimestamp: fresh},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.StorageMock.EXPECT().LoadUserInfo(mock.Ctx, john).Return(model.UserInfo{}, errors.New("bad storage"))
			},
			Expected: secondFactor,
		},
		{
			Name:     "ShouldTreatEmptyModeAsPassword",
			Mode:     "",
			Session:  session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Expected: password,
		},
		{
			Name:     "ShouldTreatDisabledModeAsPassword",
			Mode:     schema.ElevatedSessionReauthenticationDisabled,
			Session:  session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Expected: password,
		},
		{
			Name:     "ShouldTreatUnknownModeAsPassword",
			Mode:     "unknown",
			Session:  session.UserSession{Username: john, FirstFactorAuthnTimestamp: stale, SecondFactorPossessionAuthnTimestamp: fresh},
			Expected: password,
		},
		{
			Name:    "ShouldUseAdministrationLifespanNotIdentityValidation",
			Mode:    schema.ElevatedSessionReauthenticationPassword,
			Session: session.UserSession{Username: john, FirstFactorAuthnTimestamp: now.Add(-time.Minute * 10).Unix()},
			Setup: func(mock *mocks.MockAutheliaCtx) {
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.CodeLifespan = time.Hour
				mock.Ctx.Configuration.IdentityValidation.ElevatedSession.ElevationLifespan = time.Hour
				mock.Ctx.Configuration.Administration.ElevatedSession.ElevationLifespan = time.Hour
			},
			Expected: password,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)

			defer mock.Close()

			mock.Ctx.Providers.Clock = &mock.Clock
			mock.Clock.Set(now)

			mock.Ctx.Configuration.Administration.ElevatedSession.RequireReauthentication = tc.Mode
			mock.Ctx.Configuration.Administration.ElevatedSession.ReauthenticationLifespan = time.Minute * 5

			if tc.Setup != nil {
				tc.Setup(mock)
			}

			userSession := tc.Session

			assert.Equal(t, tc.Expected, middlewares.GetAdminReauthenticationState(mock.Ctx, &userSession))
		})
	}
}
