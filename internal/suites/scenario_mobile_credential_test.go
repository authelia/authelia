// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/suites/appdevice"
)

//nolint:gosec // The following are JavaScript snippets, not hard coded credentials.
const (
	mobileCredentialTextValue = `(selector) => {
	const element = document.querySelector(selector);

	if (!element) {
		return '';
	}

	return (element.value || element.textContent || '').trim();
}`

	mobileCredentialTextMatches = `(selector, pattern) => {
	const element = document.querySelector(selector);

	if (!element) {
		return false;
	}

	return new RegExp(pattern).test((element.value || element.textContent || '').trim());
}`

	mobileCredentialPictures = `() => Array.from(document.querySelectorAll('#mobile-credential-pictures li')).map((element) => Number(element.dataset.picture))`

	mobileCredentialPicturesCount = `(count) => document.querySelectorAll('#mobile-credential-pictures li').length === count`

	mobileCredentialDeviceText = "fake-device, fake-device"
)

var (
	reMobileCredentialQR     = regexp.MustCompile(`^authelia-mobile://login\.example\.com:8080/api/register/app/[A-Za-z0-9_-]+\?k=[A-Za-z0-9_-]{43}$`)
	reMobileCredentialNumber = regexp.MustCompile(`^[0-9]{2,4}$`)
)

type MobileCredentialScenario struct {
	*RodSuite

	nonceLength int
	pictures    bool
	approveOnly bool
	signIn      bool

	approvalCheckMinimum string
}

func NewMobileCredentialScenario(nonceLength int, pictures, approveOnly bool) *MobileCredentialScenario {
	return &MobileCredentialScenario{
		RodSuite:    NewRodSuite(""),
		nonceLength: nonceLength,
		pictures:    pictures,
		approveOnly: approveOnly,
		signIn:      true,

		approvalCheckMinimum: appdevice.ApprovalCheckNone,
	}
}

func NewMobileCredentialApprovalCheckScenario(nonceLength int, minimum string) *MobileCredentialScenario {
	return &MobileCredentialScenario{
		RodSuite:    NewRodSuite(""),
		nonceLength: nonceLength,
		pictures:    true,
		signIn:      true,

		approvalCheckMinimum: minimum,
	}
}

func NewMobileCredentialRegistrationOnlyScenario() *MobileCredentialScenario {
	return &MobileCredentialScenario{
		RodSuite: NewRodSuite(""),
		pictures: true,

		approvalCheckMinimum: appdevice.ApprovalCheckNone,
	}
}

func (s *MobileCredentialScenario) requireSignIn(enabled bool) {
	if s.signIn != enabled {
		s.T().Skipf("skipping as the server signing in with the app is %t", s.signIn)
	}
}

func (s *MobileCredentialScenario) requireApprovalCheckMinimum(enforced bool) {
	if (s.approvalCheckMinimum != appdevice.ApprovalCheckNone) != enforced {
		s.T().Skipf("skipping as the server approval check minimum is %s", s.approvalCheckMinimum)
	}
}

func (s *MobileCredentialScenario) approvalChecksBelowMinimum() (levels []string) {
	for _, level := range []string{appdevice.ApprovalCheckNone, appdevice.ApprovalCheckReauthentication, appdevice.ApprovalCheckBiometrics} {
		if level == s.approvalCheckMinimum {
			break
		}

		levels = append(levels, level)
	}

	return levels
}

func (s *MobileCredentialScenario) requirePictures(offered bool) {
	if s.pictures != offered {
		s.T().Skipf("skipping as the server offering pictures is %t", s.pictures)
	}
}

func (s *MobileCredentialScenario) requireApproveOnly(offered bool) {
	if s.approveOnly != offered {
		s.T().Skipf("skipping as the server offering approve only is %t", s.approveOnly)
	}
}

func (s *MobileCredentialScenario) nonceModes() []string {
	modes := []string{appdevice.NonceModeNumber}

	if s.pictures {
		modes = append(modes, appdevice.NonceModePictures)
	}

	if s.approveOnly {
		modes = append(modes, appdevice.NonceModeNone)
	}

	return modes
}

func (s *MobileCredentialScenario) SetupSuite() {
	browser, err := NewRodSession(RodSessionWithCredentials(s))
	if err != nil {
		log.Fatal(err)
	}

	s.RodSession = browser
}

func (s *MobileCredentialScenario) TearDownSuite() {
	err := s.Stop()
	if err != nil {
		log.Fatal(err)
	}
}

func (s *MobileCredentialScenario) SetupTest() {
	s.doSetupTest(HomeBaseURL)
}

func (s *MobileCredentialScenario) TearDownTest() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)

		s.collectCoverage(s.Page)
		s.MustClose()
	}()

	provider, err := storage.NewSQLiteProvider(&storageLocalTmpConfig)
	require.NoError(s.T(), err)

	devices, err := provider.LoadMobileCredentialsByUsername(ctx, "john")
	require.NoError(s.T(), err)

	for _, device := range devices {
		require.NoError(s.T(), provider.DeleteMobileCredential(ctx, device.DeviceID))
	}

	require.NoError(s.T(), provider.SavePreferred2FAMethod(ctx, "john", "totp"))
}

func (s *MobileCredentialScenario) TestShouldRegisterAndSignIn() {
	s.requireSignIn(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	targetURL := fmt.Sprintf("%s/secret.html", SecureBaseURL)

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx))

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(s.nonceLength, challenge.NonceLength)

	result, err := device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)

	number = s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err = device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)

	result, err = device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldShowDeniedWhenDeviceDenies() {
	s.requireSignIn(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx))

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, "")
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")
	s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)

	result, err := device.Deny()
	s.Require().NoError(err)
	s.Equal("denied", result)

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-denied")
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldNotApproveWithWrongNumber() {
	s.requireSignIn(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx))

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, "")
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)

	result, err := device.Approve(mobileCredentialWrongNumber(number))
	s.Require().NoError(err)
	s.Equal("rejected", result)

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-not-approved")
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldRemoveDeviceInSettings() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx))

	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-0-delete")
	s.doMaybeVerifyIdentity(s.T(), s.Context(ctx), "#dialog-delete")
	s.ClickElementLocatedByID(s.T(), s.Context(ctx), "dialog-delete")
	s.verifyNotificationDisplayed(s.T(), s.Context(ctx), "Successfully deleted the Authelia app device")
	s.WaitElementLocatedBySelector(s.T(), s.Context(ctx), `#mobile-credential-panel[data-loading="false"]`)
	s.Require().False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-0"))

	_, err := device.Check()
	s.Require().Error(err)

	var herr *appdevice.HTTPError

	s.Require().True(errors.As(err, &herr))
	s.Equal(http.StatusUnauthorized, herr.Status)
	s.Equal("bad_signature", herr.Code)
}

func (s *MobileCredentialScenario) TestShouldSignInWithPictures() {
	s.requireSignIn(true)
	s.requirePictures(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	targetURL := fmt.Sprintf("%s/secret.html", SecureBaseURL)

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithNonceMode(appdevice.NonceModePictures))
	s.Equal(appdevice.NonceModePictures, device.NonceMode)
	s.Equal(s.nonceModes(), device.NonceModes)

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	pictures := s.doWaitAppPictures(s.T(), s.Context(ctx))
	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-number"))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(appdevice.NonceModePictures, challenge.NonceMode)
	s.Len(challenge.Pictures, 12)

	for _, picture := range pictures {
		s.Contains(challenge.Pictures, picture)
	}

	result, err := device.ApprovePictures(pictures[2], pictures[0], pictures[1])
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldNotApproveWithWrongPictures() {
	s.requireSignIn(true)
	s.requirePictures(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx))

	result, err := device.SetNonceMode(appdevice.NonceModePictures)
	s.Require().NoError(err)
	s.Equal("updated", result)

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, "")
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	pictures := s.doWaitAppPictures(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Require().Equal(appdevice.NonceModePictures, challenge.NonceMode)

	var wrong []int

	for _, picture := range challenge.Pictures {
		if !slices.Contains(pictures, picture) && len(wrong) < 3 {
			wrong = append(wrong, picture)
		}
	}

	result, err = device.ApprovePictures(wrong...)
	s.Require().NoError(err)
	s.Equal("rejected", result)

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-not-approved")
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))

	challenge, err = device.Check()
	s.Require().NoError(err)
	s.Nil(challenge, "the wrong pictures must void the challenge")
}

func (s *MobileCredentialScenario) TestShouldNotOfferPicturesWhenDisabled() {
	s.requireSignIn(true)
	s.requirePictures(false)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doBeginAppRegistration(s.T(), s.Context(ctx))

	device.TamperRegistration = func(_ string, body map[string]any) { body["nonce_preference"] = []string{} }

	err := device.RegisterConfirm()

	var herr *appdevice.HTTPError

	s.Require().True(errors.As(err, &herr), "expected an http error but got %v", err)
	s.Equal(http.StatusBadRequest, herr.Status)
	s.Equal("invalid_request", herr.Code)

	device.TamperRegistration = func(_ string, body map[string]any) {
		body["nonce_preference"] = []string{appdevice.NonceModePictures, appdevice.NonceModeNumber}
	}

	s.Require().NoError(device.RegisterConfirm(), "a shape error must not consume the session")
	s.Equal(appdevice.NonceModeNumber, device.NonceMode, "pictures must be passed over while they are not offered")
	s.Equal(s.nonceModes(), device.NonceModes)

	s.verifyNotificationDisplayed(s.T(), s.Context(ctx), "Successfully added the Authelia app device")
	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-0")

	result, err := device.SetNonceMode(appdevice.NonceModePictures)
	s.Require().NoError(err)
	s.Equal("unsupported", result)
	s.Equal(appdevice.NonceModeNumber, device.NonceMode)

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, "")
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))
	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-pictures"))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(appdevice.NonceModeNumber, challenge.NonceMode)

	result, err = device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)
}

func (s *MobileCredentialScenario) TestShouldRefuseApproveOnlyWhenNotEnabled() {
	s.requireSignIn(true)
	s.requireApproveOnly(false)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithNoncePreference(appdevice.NonceModeNone, appdevice.NonceModeNumber))
	s.Equal(appdevice.NonceModeNumber, device.NonceMode, "approve only must be passed over while it is not enabled")
	s.NotContains(device.NonceModes, appdevice.NonceModeNone)

	result, err := device.SetNonceMode(appdevice.NonceModeNone)
	s.Require().NoError(err)
	s.Equal("unsupported", result)
	s.Equal(appdevice.NonceModeNumber, device.NonceMode)

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, "")
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))
	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-approve"))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(appdevice.NonceModeNumber, challenge.NonceMode)

	_, err = device.Approve("")
	s.Require().ErrorIs(err, appdevice.ErrRejected, "the device must not approve a number challenge without the number")

	result, err = device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)
}

func (s *MobileCredentialScenario) TestShouldSignInApproveOnly() {
	s.requireSignIn(true)
	s.requireApproveOnly(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	targetURL := fmt.Sprintf("%s/secret.html", SecureBaseURL)

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithNoncePreference(appdevice.NonceModePictures, appdevice.NonceModeNone, appdevice.NonceModeNumber))
	s.Equal(appdevice.NonceModeNone, device.NonceMode, "the first offered mode of the preference must be chosen")
	s.Equal(s.nonceModes(), device.NonceModes)

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-approve")
	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-number"))
	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-pictures"))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(appdevice.NonceModeNone, challenge.NonceMode)
	s.Empty(challenge.Pictures)

	result, err := device.Approve("")
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))

	result, err = device.SetNonceMode(appdevice.NonceModeNumber)
	s.Require().NoError(err)
	s.Equal("updated", result)

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err = device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(appdevice.NonceModeNumber, challenge.NonceMode)

	result, err = device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldRegisterCheckAndRemoveWithoutSignIn() {
	s.requireSignIn(false)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithNoncePreference(appdevice.NonceModePictures, appdevice.NonceModeNumber))
	s.False(device.SignInEnabled)
	s.Equal(appdevice.NonceModePictures, device.NonceMode)

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-sign-in-disabled")

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, fmt.Sprintf("%s/secret.html", SecureBaseURL))
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))

	if s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "methods-button") {
		s.ClickElementLocatedByID(s.T(), s.Context(ctx), "methods-button")
		s.WaitElementLocatedByID(s.T(), s.Context(ctx), "methods-dialog")
		s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-option"))
	}

	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-number"))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Nil(challenge)
	s.False(device.SignInEnabled)
	s.Equal(appdevice.NonceModePictures, device.NonceMode)

	_, err = device.SetNonceMode(appdevice.NonceModeNumber)

	var herr *appdevice.HTTPError

	s.Require().True(errors.As(err, &herr))
	s.Equal(http.StatusForbidden, herr.Status)
	s.Equal("sign_in_disabled", herr.Code)

	s.Require().NoError(device.Remove())

	_, err = device.Check()
	s.Require().True(errors.As(err, &herr))
	s.Equal(http.StatusUnauthorized, herr.Status)
}

func (s *MobileCredentialScenario) TestShouldSignInWithOnlyPresenceKey() {
	s.requireSignIn(true)
	s.requireApprovalCheckMinimum(false)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	targetURL := fmt.Sprintf("%s/secret.html", SecureBaseURL)

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithApprovalKeys(appdevice.ApprovalCheckNone))
	s.Nil(device.DevicePrivateKey)
	s.Nil(device.DeviceReauthenticationPrivateKey)
	s.Equal(appdevice.ApprovalCheckNone, device.ApprovalLevel())

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)
	s.Equal(appdevice.ApprovalCheckNone, device.ApprovalCheckMinimum)

	result, err := device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldSignInAtApprovalCheckMinimum() {
	s.requireSignIn(true)
	s.requireApprovalCheckMinimum(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	targetURL := fmt.Sprintf("%s/secret.html", SecureBaseURL)

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithApprovalCheck(appdevice.ApprovalCheckNone))
	s.Equal(s.approvalCheckMinimum, device.ApprovalCheckMinimum)
	s.Equal(s.approvalCheckMinimum, device.ApprovalLevel(), "the device must step up to the minimum")

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, targetURL)
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)

	result, err := device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldRejectApprovalBelowApprovalCheckMinimum() {
	s.requireSignIn(true)
	s.requireApprovalCheckMinimum(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx))

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, "")
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)

	below := s.approvalChecksBelowMinimum()
	level := below[len(below)-1]

	result, err := device.ConfirmWithApprovalCheck(challenge, "approve", number, level, device.ApprovalKey(level))
	s.Require().NoError(err)
	s.Equal("rejected", result)

	s.WaitElementLocatedByID(s.T(), s.Context(ctx), "mobile-credential-not-approved")
	s.verifyIsSecondFactorPage(s.T(), s.Context(ctx))
}

func (s *MobileCredentialScenario) TestShouldRefuseRegistrationBelowApprovalCheckMinimum() {
	s.requireApprovalCheckMinimum(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doBeginAppRegistration(s.T(), s.Context(ctx), appdevice.WithApprovalKeys(s.approvalChecksBelowMinimum()...))

	err := device.RegisterConfirm()

	var herr *appdevice.HTTPError

	s.Require().True(errors.As(err, &herr))
	s.Equal(http.StatusBadRequest, herr.Status)
	s.Equal("invalid_request", herr.Code)

	s.False(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-0"))
}

func (s *MobileCredentialScenario) TestShouldRegisterAndSignInWithES256() {
	s.testRegisterAndSignInWithKeyAlgorithm(appdevice.KeyAlgorithmES256)
}

func (s *MobileCredentialScenario) TestShouldRegisterAndSignInWithMLDSA65() {
	s.testRegisterAndSignInWithKeyAlgorithm(appdevice.KeyAlgorithmMLDSA65)
}

func (s *MobileCredentialScenario) TestShouldRegisterAndSignInWithMLDSA87() {
	s.testRegisterAndSignInWithKeyAlgorithm(appdevice.KeyAlgorithmMLDSA87)
}

func (s *MobileCredentialScenario) testRegisterAndSignInWithKeyAlgorithm(alg string) {
	s.requireSignIn(true)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doRegisterAppDevice(s.T(), s.Context(ctx), appdevice.WithKeyPreference("ES384", alg))
	s.Equal(alg, device.KeyAlgorithm)
	s.Equal(alg, device.ServerKey.Algorithm())

	s.doLogout(s.T(), s.Context(ctx))
	s.doLoginOneFactor(s.T(), s.Context(ctx), "john", "password", false, BaseDomain, fmt.Sprintf("%s/secret.html", SecureBaseURL))
	s.doChangeMethod(s.T(), s.Context(ctx), "mobile-credential")

	number := s.doWaitAppNumber(s.T(), s.Context(ctx))

	challenge, err := device.Check()
	s.Require().NoError(err)
	s.Require().NotNil(challenge)

	result, err := device.Approve(number)
	s.Require().NoError(err)
	s.Equal("approved", result)

	s.verifySecretAuthorized(s.T(), s.Context(ctx))

	s.Require().NoError(device.Remove())
}

func (s *MobileCredentialScenario) TestShouldRegisterWithSameQRAfterUnsupportedKeyAlgorithm() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	qr := s.doOpenAppRegistrationQR(s.T(), s.Context(ctx))

	_, err := s.newAppDevice(s.T(), appdevice.WithKeyPreference("ES384", "EdDSA")).RegisterBegin(qr)

	var herr *appdevice.HTTPError

	s.Require().True(errors.As(err, &herr), "expected an http error but got %v", err)
	s.Equal(http.StatusBadRequest, herr.Status)
	s.Equal("unsupported_key_algorithm", herr.Code)

	s.True(s.CheckElementExistsLocatedByID(s.T(), s.Context(ctx), "mobile-credential-qr"), "a refused key preference must not use the code up")

	device := s.doBeginAppRegistrationQR(s.T(), s.Context(ctx), qr, appdevice.WithKeyPreference(appdevice.KeyAlgorithmMLDSA65))
	s.doConfirmAppRegistration(s.T(), s.Context(ctx), device)
	s.Equal(appdevice.KeyAlgorithmMLDSA65, device.KeyAlgorithm)
}

func (s *MobileCredentialScenario) TestShouldVoidES256KeyInMLDSA65Registration() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)

	defer func() {
		cancel()
		s.collectScreenshot(ctx.Err(), s.Page)
	}()

	device := s.doBeginAppRegistration(s.T(), s.Context(ctx), appdevice.WithKeyPreference(appdevice.KeyAlgorithmMLDSA65), appdevice.WithDeviceKeyAlgorithm(appdevice.KeyAlgorithmES256))

	err := device.RegisterConfirm()

	var herr *appdevice.HTTPError

	s.Require().True(errors.As(err, &herr), "expected an http error but got %v", err)
	s.Equal(http.StatusUnauthorized, herr.Status)
	s.Equal("bad_signature", herr.Code)

	err = device.RegisterConfirm()

	s.Require().True(errors.As(err, &herr), "expected an http error but got %v", err)
	s.Equal(http.StatusConflict, herr.Status)
	s.Equal("already_used", herr.Code)
}

func (s *MobileCredentialScenario) doRegisterAppDevice(t *testing.T, page *rod.Page, opts ...appdevice.Option) *appdevice.Device {
	device := s.doBeginAppRegistration(t, page, opts...)

	return s.doConfirmAppRegistration(t, page, device)
}

func (s *MobileCredentialScenario) doConfirmAppRegistration(t *testing.T, page *rod.Page, device *appdevice.Device) *appdevice.Device {
	device.TamperRegistration = nil

	require.NoError(t, device.RegisterConfirm())
	require.Equal(t, "john", device.Username)

	s.verifyNotificationDisplayed(t, page, "Successfully added the Authelia app device")
	s.waitElementTextIs(t, page, "#mobile-credential-registered-device", mobileCredentialDeviceText)
	s.WaitElementLocatedByID(t, page, "mobile-credential-registered-remove")
	s.WaitElementLocatedByID(t, page, "mobile-credential-0")
	s.ClickElementLocatedByID(t, page, "dialog-cancel")

	return device
}

func (s *MobileCredentialScenario) doBeginAppRegistration(t *testing.T, page *rod.Page, opts ...appdevice.Option) *appdevice.Device {
	return s.doBeginAppRegistrationQR(t, page, s.doOpenAppRegistrationQR(t, page), opts...)
}

func (s *MobileCredentialScenario) newAppDevice(t *testing.T, opts ...appdevice.Option) *appdevice.Device {
	return appdevice.New(append([]appdevice.Option{appdevice.WithHTTPClient(newMobileCredentialHTTPClient(t))}, opts...)...)
}

func (s *MobileCredentialScenario) doOpenAppRegistrationQR(t *testing.T, page *rod.Page) string {
	s.doLoginOneFactor(t, page, "john", "password", false, BaseDomain, "")
	s.doOpenSettings(t, page)
	s.doOpenSettingsMenuClickTwoFactor(t, page)
	s.WaitElementLocatedBySelector(t, page, `#mobile-credential-panel[data-loading="false"]`)
	s.ClickElementLocatedByID(t, page, "mobile-credential-add")
	s.doMaybeVerifyIdentity(t, page, "#mobile-credential-qr")

	return s.doWaitAppText(t, page, "#mobile-credential-qr", reMobileCredentialQR)
}

func (s *MobileCredentialScenario) doBeginAppRegistrationQR(t *testing.T, page *rod.Page, qr string, opts ...appdevice.Option) *appdevice.Device {
	device := s.newAppDevice(t, opts...)

	begin, err := device.RegisterBegin(qr)
	require.NoError(t, err)
	require.Equal(t, "none", begin.Attestation)
	require.Equal(t, LoginBaseURL, begin.BaseURL)

	require.Equal(t, s.nonceModes(), begin.NonceModes)
	require.Equal(t, s.signIn, begin.SignInEnabled)
	require.Equal(t, s.approvalCheckMinimum, begin.ApprovalCheckMinimum)

	s.WaitElementLocatedByID(t, page, "mobile-credential-registering")
	s.waitElementTextIs(t, page, "#mobile-credential-register-device", mobileCredentialDeviceText)
	require.False(t, s.CheckElementExistsLocatedByID(t, page, "mobile-credential-qr"), "the qr code must be hidden once a phone is registering")

	return device
}

func (s *MobileCredentialScenario) doWaitAppPictures(t *testing.T, page *rod.Page) []int {
	s.WaitElementLocatedByID(t, page, "mobile-credential-pictures")

	require.NoError(t, page.Timeout(elementLocateTimeout).Wait(rod.Eval(mobileCredentialPicturesCount, 3)))

	result, err := page.Eval(mobileCredentialPictures)
	require.NoError(t, err)

	values := result.Value.Arr()
	pictures := make([]int, 0, len(values))

	for _, value := range values {
		pictures = append(pictures, value.Int())
	}

	require.Len(t, pictures, 3)

	return pictures
}

func (s *MobileCredentialScenario) doWaitAppNumber(t *testing.T, page *rod.Page) string {
	number := s.doWaitAppText(t, page, "#mobile-credential-number", reMobileCredentialNumber)

	require.Len(t, number, s.nonceLength)

	return number
}

func (s *MobileCredentialScenario) doWaitAppText(t *testing.T, page *rod.Page, selector string, pattern *regexp.Regexp) string {
	s.WaitElementLocatedBySelector(t, page, selector)

	if err := page.Timeout(elementLocateTimeout).Wait(rod.Eval(mobileCredentialTextMatches, selector, pattern.String())); err != nil {
		observed := "unavailable"

		if result, errEval := page.Eval(mobileCredentialTextValue, selector); errEval == nil {
			observed = result.Value.Str()
		}

		require.Failf(t, "Element text did not match", "expected '%s' to match '%s', observed '%s': %v", selector, pattern, observed, err)
	}

	result, err := page.Eval(mobileCredentialTextValue, selector)
	require.NoError(t, err)

	return result.Value.Str()
}

func mobileCredentialWrongNumber(number string) string {
	wrong := []byte(number)

	wrong[0] = '0' + (wrong[0]-'0'+1)%10

	return string(wrong)
}

func newMobileCredentialHTTPClient(t *testing.T) *http.Client {
	data, err := os.ReadFile("common/pki/ca.public.crt")
	require.NoError(t, err)

	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(data))

	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:    pool,
				MinVersion: tls.VersionTLS12,
			},
			DialContext: DialContext,
		},
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
