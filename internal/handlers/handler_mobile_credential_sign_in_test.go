// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers_test

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/handlers"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/suites/appdevice"
)

func withAppDisableSignIn() appTestEnvOption {
	return func(o *appTestEnvOptions) { o.disableSignIn = true }
}

func (p *appPortal) setSignIn(enabled bool) {
	p.env.config.MobileCredential.DisableSignIn = !enabled
	p.mock.Ctx.Configuration.MobileCredential.DisableSignIn = !enabled

	p.env.restart()
}

func TestMobileCredentialShouldReportSignInEnabled(t *testing.T) {
	testCases := []struct {
		name     string
		opts     []appTestEnvOption
		expected bool
	}{
		{"ShouldReportEnabled", nil, true},
		{"ShouldReportDisabled", []appTestEnvOption{withAppDisableSignIn()}, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			qr := env.registration("john")

			d := env.device()

			begin, err := d.RegisterBegin(qr)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, begin.SignInEnabled)

			require.NoError(t, d.RegisterConfirm())
			assert.Equal(t, tc.expected, d.SignInEnabled)

			d.SignInEnabled = !tc.expected

			challenge, err := d.Check()
			require.NoError(t, err)
			assert.Nil(t, challenge)
			assert.Equal(t, tc.expected, d.SignInEnabled)
		})
	}
}

func TestMobileCredentialSignInDisabledShouldBeRegistrationOnly(t *testing.T) {
	p := newAppPortal(t, withAppDisableSignIn())
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNoncePreference("pictures", "number"))

	assert.False(t, d.SignInEnabled)
	assert.Equal(t, "pictures", d.NonceMode)
	assert.Equal(t, "pictures", p.env.storedNonceMode(d))

	appPortalKO(t, s.do(fasthttp.MethodPost, appSignBody(), handlers.MobileCredentialPOST), fasthttp.StatusUnauthorized)

	_, err := p.env.storage.LoadMobileCredentialChallengePending(t.Context(), "john", p.env.clock.Now())
	assert.ErrorIs(t, err, sql.ErrNoRows)

	pullID := d.PullID

	for range 2 {
		challenge, err := d.Check()
		require.NoError(t, err)
		assert.Nil(t, challenge)
		assert.False(t, d.SignInEnabled)
		assert.NotEqual(t, pullID, d.PullID)

		pullID = d.PullID
	}

	var devices []map[string]any

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	require.Len(t, devices, 1)

	appPortalOK(t, s.do(fasthttp.MethodPut, map[string]any{"name": "Work phone"}, handlers.MobileCredentialPUT, "id", p.rowID(d.DeviceID)), nil)

	require.NoError(t, d.Remove())

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	assert.Empty(t, devices)

	other := s.registerDevice()

	p.mock.UserProviderMock.EXPECT().GetDetailsCached("john").Return(&authentication.UserDetails{Username: "john", DisplayName: "john", Emails: []string{"john@example.com"}}, nil)
	p.mock.NotifierMock.EXPECT().Send(gomock.Any(), gomock.Any(), "Second Factor Method Removed", gomock.Any(), gomock.Any()).Return(nil)

	appPortalOK(t, s.do(fasthttp.MethodDelete, nil, handlers.MobileCredentialRemoveDELETE, "id", p.rowID(other.DeviceID)), nil)

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	assert.Empty(t, devices)
}

func TestMobileCredentialSignInDisabledShouldNotDeliverExistingChallenge(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice()

	number := s.challenge()

	p.setSignIn(false)

	challenge, err := d.Check()
	require.NoError(t, err)
	assert.Nil(t, challenge, "a challenge created before sign in was switched off is not delivered")
	assert.False(t, d.SignInEnabled)

	ctx, _ := s.status()
	assert.Equal(t, fasthttp.StatusUnauthorized, ctx.Response.StatusCode())

	p.setSignIn(true)

	challenge, err = d.Check()
	require.NoError(t, err)
	require.NotNil(t, challenge, "switching sign in on takes effect at the next check")
	assert.True(t, d.SignInEnabled)

	result, err := d.Approve(number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialSignInDisabledShouldRefuseNonceModeChanges(t *testing.T) {
	p := newAppPortal(t, withAppDisableSignIn())
	s := p.login("john")
	d := s.registerDevice()

	for _, body := range []string{`{"nonce_mode":"pictures"}`, `{"nonce_mode":"emoji"}`, `not json`} {
		t.Run(body, func(t *testing.T) {
			status, header, data, _ := p.env.nonceModeRequest(d, body)
			assert.Equal(t, http.StatusForbidden, status)
			assert.Equal(t, "application/json", header.Get("Content-Type"))

			response := map[string]any{}
			require.NoError(t, json.Unmarshal(data, &response))
			assert.Equal(t, "sign_in_disabled", response["error"])
			assertServerTime(t, p.env, response)
		})
	}

	_, err := d.SetNonceMode("pictures")

	var httpErr *appdevice.HTTPError

	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusForbidden, httpErr.Status)
	assert.Equal(t, "sign_in_disabled", httpErr.Code)

	appPortalKO(t, s.do(fasthttp.MethodPut, map[string]any{"nonce_mode": "pictures"}, handlers.MobileCredentialPUT, "id", p.rowID(d.DeviceID)), fasthttp.StatusForbidden)

	assert.Equal(t, "number", p.env.storedNonceMode(d))
}

func TestMobileCredentialSignInDisabledShouldRequireAuthenticationBeforeRefusingNonceModeChanges(t *testing.T) {
	env := newAppTestEnv(t, withAppDisableSignIn())

	d := env.register("john")

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/device/nonce-mode", []byte(`{"nonce_mode":"pictures"}`))
	require.NoError(t, err)

	req.Header.Set("Authorization", req.Header.Get("Authorization")+"x")

	status, _, data := env.do(req)
	assert.Equal(t, http.StatusUnauthorized, status, string(data))
}

func TestMobileCredentialSignInShouldKeepNonceModeWhenSwitched(t *testing.T) {
	p := newAppPortal(t, withAppDisableSignIn())
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNoncePreference("pictures", "number"))

	_, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, "pictures", d.NonceMode)

	p.setSignIn(true)

	_, err = d.Check()
	require.NoError(t, err)
	assert.True(t, d.SignInEnabled)
	assert.Equal(t, "pictures", d.NonceMode)

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)

	challenge, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, challenge)
	assert.Equal(t, "pictures", challenge.NonceMode)

	result, err := d.ApprovePictures(data.Pictures...)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)

	p.setSignIn(false)

	_, err = d.Check()
	require.NoError(t, err)
	assert.False(t, d.SignInEnabled)
	assert.Equal(t, "pictures", d.NonceMode)
	assert.Equal(t, "pictures", p.env.storedNonceMode(d))
}

func TestMobileCredentialSignInDisabledShouldHideAppFromUserInfo(t *testing.T) {
	p := newAppPortal(t, withAppDisableSignIn())
	s := p.login("john")
	s.registerDevice()

	require.NoError(t, p.env.storage.SavePreferred2FAMethod(t.Context(), "john", model.SecondFactorMethodMobileApp))

	info, err := p.env.storage.LoadUserInfo(t.Context(), "john")
	require.NoError(t, err)
	assert.True(t, info.HasMobileApp)

	p.mock.Ctx.Configuration.TOTP.Disable = false
	p.mock.Ctx.Configuration.WebAuthn.Disable = true
	p.mock.Ctx.Configuration.DuoAPI.Disable = true

	p.mock.UserProviderMock.EXPECT().GetDetailsCached("john").Return(&authentication.UserDetails{Username: "john", DisplayName: "john"}, nil)

	data := model.UserInfo{}

	appPortalOK(t, s.do(fasthttp.MethodPost, nil, handlers.UserInfoPOST), &data)
	assert.False(t, data.HasMobileApp)
	assert.Equal(t, model.SecondFactorMethodTOTP, data.Method)
}

type appResponseForger struct {
	next   http.RoundTripper
	key    func() *mobile.ServerPrivateKey
	claims map[string]any
	active bool
}

func (f *appResponseForger) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := f.next.RoundTrip(req)
	if err != nil || !f.active || resp.Header.Get("Content-Type") != "application/"+appdevice.TypeChallenge {
		return resp, err
	}

	data, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if err != nil {
		return nil, err
	}

	parts := strings.Split(string(data), ".")
	if len(parts) != 3 {
		return nil, io.ErrUnexpectedEOF
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}

	claims := map[string]any{}

	if err = json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}

	for name, value := range f.claims {
		claims[name] = value
	}

	token, err := f.key().Sign(appdevice.TypeChallenge, claims)
	if err != nil {
		return nil, err
	}

	resp.Body = io.NopCloser(strings.NewReader(token))
	resp.ContentLength = int64(len(token))
	resp.Header.Del("Content-Length")

	return resp, nil
}

func TestMobileCredentialDeviceShouldRefuseChallengeWhileSignInDisabled(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")

	next := p.env.client.Transport
	if next == nil {
		next = http.DefaultTransport
	}

	forger := &appResponseForger{next: next, claims: map[string]any{"sign_in_enabled": false}}

	d := s.registerDevice(appdevice.WithHTTPClient(&http.Client{Transport: forger, Timeout: p.env.client.Timeout}))

	stored, err := p.env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)

	key, err := mobile.ParseServerPrivateKey(stored.KeyAlgorithm, stored.ServerKeyID, stored.ServerPrivateKey)
	require.NoError(t, err)

	forger.key = func() *mobile.ServerPrivateKey { return key }

	forger.active = true

	challenge, err := d.Check()
	require.NoError(t, err, "a forged response without a challenge is well formed")
	assert.Nil(t, challenge)
	assert.False(t, d.SignInEnabled)

	s.challenge()

	pullID := d.PullID

	challenge, err = d.Check()
	assert.ErrorIs(t, err, appdevice.ErrInvalidResponse)
	assert.Nil(t, challenge)
	assert.Nil(t, d.Last)
	assert.NotEqual(t, pullID, d.PullID, "the next pull id is kept even from a malformed response")
}
