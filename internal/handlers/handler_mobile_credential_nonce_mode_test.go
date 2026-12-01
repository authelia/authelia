// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/handlers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/suites/appdevice"
)

type appPicturesChallengeData struct {
	NonceMode   string `json:"nonce_mode"`
	Number      string `json:"number"`
	NonceLength int    `json:"nonce_length"`
	Pictures    []int  `json:"pictures"`
	ExpiresAt   int64  `json:"expires_at"`
}

func (s *appPortalSession) picturesChallenge() appPicturesChallengeData {
	s.p.t.Helper()

	data := appPicturesChallengeData{}

	appPortalOK(s.p.t, s.do(fasthttp.MethodPost, appSignBody(), handlers.MobileCredentialPOST), &data)

	return data
}

func (e *appTestEnv) registerWith(username string, opts ...appdevice.Option) *appdevice.Device {
	qr, number := e.registration(username, 2)

	d := e.device(opts...)
	require.NoError(e.t, d.Register(qr, number))

	return d
}

func (e *appTestEnv) storedNonceMode(d *appdevice.Device) string {
	device, err := e.storage.LoadMobileCredentialByDeviceID(e.t.Context(), d.DeviceID)
	require.NoError(e.t, err)

	return device.NonceMode
}

func (e *appTestEnv) setStoredNonceMode(d *appdevice.Device, mode string) {
	device, err := e.storage.LoadMobileCredentialByDeviceID(e.t.Context(), d.DeviceID)
	require.NoError(e.t, err)

	require.NoError(e.t, e.storage.UpdateMobileCredentialNonceMode(e.t.Context(), device.Username, device.ID, mode))
}

func (e *appTestEnv) nonceModeRequest(d *appdevice.Device, body string) (int, http.Header, []byte, *http.Request) {
	e.t.Helper()

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/device/nonce-mode", []byte(body))
	require.NoError(e.t, err)

	status, header, data := e.do(req)

	return status, header, data, req
}

func appWrongPicks(pictures, answer []int) []int {
	var wrong []int

	for _, picture := range pictures {
		if !slices.Contains(answer, picture) {
			wrong = append(wrong, picture)
		}

		if len(wrong) == mobile.PicturePicks {
			break
		}
	}

	return wrong
}

func TestMobileCredentialShouldOfferNonceModes(t *testing.T) {
	testCases := []struct {
		name     string
		opts     []appTestEnvOption
		expected []string
	}{
		{"ShouldOfferBoth", nil, []string{"number", "pictures"}},
		{"ShouldOnlyOfferNumberWhenDisabled", []appTestEnvOption{withAppDisablePictures()}, []string{"number"}},
		{"ShouldOnlyOfferNumberWithoutSignInNonce", []appTestEnvOption{withAppSignInNonceLength(0)}, []string{"number"}},
		{"ShouldOfferEveryMode", []appTestEnvOption{withAppEnableApproveOnly()}, []string{"number", "pictures", "none"}},
		{"ShouldOfferNumberAndNone", []appTestEnvOption{withAppDisablePictures(), withAppEnableApproveOnly()}, []string{"number", "none"}},
		{"ShouldOnlyOfferNumberWithoutSignInNonceWhenApproveOnlyEnabled", []appTestEnvOption{withAppSignInNonceLength(0), withAppEnableApproveOnly()}, []string{"number"}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			qr, number := env.registration("john", 2)

			d := env.device()

			begin, err := d.RegisterBegin(qr)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, begin.NonceModes)

			require.NoError(t, d.RegisterConfirm(number))
			assert.Equal(t, tc.expected, d.NonceModes)
			assert.Equal(t, "number", d.NonceMode)

			d.NonceModes = nil

			_, err = d.Check()
			require.NoError(t, err)
			assert.Equal(t, tc.expected, d.NonceModes)

			d.NonceModes = nil

			_, err = d.SetNonceMode("number")
			require.NoError(t, err)
			assert.Equal(t, tc.expected, d.NonceModes)
		})
	}
}

func TestMobileCredentialRegistrationShouldRequireValidNoncePreference(t *testing.T) {
	testCases := []struct {
		name   string
		tamper func(body map[string]any)
	}{
		{"ShouldRejectMissing", func(body map[string]any) { delete(body, "nonce_preference") }},
		{"ShouldRejectNull", func(body map[string]any) { body["nonce_preference"] = nil }},
		{"ShouldRejectString", func(body map[string]any) { body["nonce_preference"] = "number" }},
		{"ShouldRejectObject", func(body map[string]any) { body["nonce_preference"] = map[string]any{"number": true} }},
		{"ShouldRejectEmpty", func(body map[string]any) { body["nonce_preference"] = []string{} }},
		{"ShouldRejectTooLong", func(body map[string]any) {
			body["nonce_preference"] = []string{"number", "pictures", "none", "a", "b", "c", "d", "e", "f"}
		}},
		{"ShouldRejectNumber", func(body map[string]any) { body["nonce_preference"] = []any{1} }},
		{"ShouldRejectNotAllStrings", func(body map[string]any) { body["nonce_preference"] = []any{"number", 1} }},
		{"ShouldRejectNullEntry", func(body map[string]any) { body["nonce_preference"] = []any{"number", nil} }},
		{"ShouldRejectRepeatedMode", func(body map[string]any) { body["nonce_preference"] = []string{"number", "pictures", "number"} }},
		{"ShouldRejectRepeatedUnknownMode", func(body map[string]any) { body["nonce_preference"] = []string{"emoji", "emoji"} }},
		{"ShouldRejectSingleMode", func(body map[string]any) {
			delete(body, "nonce_preference")
			body["nonce_mode"] = "number"
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t)

			qr, number := env.registration("john", 2)

			d := env.device(appdevice.WithNoncePreference("pictures", "number"))

			_, err := d.RegisterBegin(qr)
			require.NoError(t, err)

			d.TamperRegistration = func(_ string, body map[string]any) { tc.tamper(body) }

			requireHTTPError(t, d.RegisterConfirm(number), http.StatusBadRequest, "invalid_request")

			d.TamperRegistration = nil

			require.NoError(t, d.RegisterConfirm(number), "a shape error must not consume the session")
			assert.Equal(t, "pictures", env.storedNonceMode(d))
		})
	}
}

func TestMobileCredentialRegistrationShouldChooseFirstOfferedNonceMode(t *testing.T) {
	testCases := []struct {
		name       string
		opts       []appTestEnvOption
		preference []string
		expected   string
	}{
		{"ShouldChooseFirst", []appTestEnvOption{withAppEnableApproveOnly()}, []string{"pictures", "number", "none"}, "pictures"},
		{"ShouldChooseNone", []appTestEnvOption{withAppEnableApproveOnly()}, []string{"none", "pictures"}, "none"},
		{"ShouldFallBackPastTurnedOffPictures", []appTestEnvOption{withAppDisablePictures(), withAppEnableApproveOnly()}, []string{"pictures", "none", "number"}, "none"},
		{"ShouldFallBackPastApproveOnlyNotEnabled", nil, []string{"none", "pictures", "number"}, "pictures"},
		{"ShouldPassOverUnknownMode", nil, []string{"emoji", "pictures"}, "pictures"},
		{"ShouldPassOverWrongCase", nil, []string{"Pictures", "number"}, "number"},
		{"ShouldUseNumberWhenNoModeOffered", []appTestEnvOption{withAppDisablePictures()}, []string{"pictures", "none"}, "number"},
		{"ShouldUseNumberForOnlyUnknownModes", nil, []string{"emoji"}, "number"},
		{"ShouldUseNumberWithoutSignInNonce", []appTestEnvOption{withAppSignInNonceLength(0), withAppEnableApproveOnly()}, []string{"none", "pictures"}, "number"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			d := env.registerWith("john", appdevice.WithNoncePreference(tc.preference...))
			assert.Equal(t, tc.expected, d.NonceMode, "the signed confirm response reports the chosen mode")
			assert.Equal(t, tc.expected, env.storedNonceMode(d))
		})
	}
}

func TestMobileCredentialShouldStoreNonceMode(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.registerWith("john", appdevice.WithNonceMode("pictures"))
	assert.Equal(t, "pictures", d.NonceMode)
	assert.Equal(t, "pictures", env.storedNonceMode(d))

	d.NonceMode = ""

	_, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, "pictures", d.NonceMode)

	n := env.registerWith("john")
	assert.Equal(t, "number", n.NonceMode)
	assert.Equal(t, "number", env.storedNonceMode(n))
}

func TestMobileCredentialShouldReportNumberWhilePicturesAreNotOffered(t *testing.T) {
	env := newAppTestEnv(t, withAppDisablePictures())

	d := env.register("john")

	env.setStoredNonceMode(d, "pictures")

	_, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, "number", d.NonceMode)
	assert.Equal(t, []string{"number"}, d.NonceModes)

	result, err := d.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "unsupported", result)
	assert.Equal(t, "number", d.NonceMode)

	assert.Equal(t, "pictures", env.storedNonceMode(d))
}

func TestMobileCredentialShouldReportNonceModeInRegistrationResponse(t *testing.T) {
	env := newAppTestEnv(t, withAppEnableApproveOnly())

	qr, number := env.registration("john", 2)

	d := env.device(appdevice.WithNoncePreference("none", "number"))

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	var sent any

	d.TamperRegistration = func(_ string, body map[string]any) {
		sent = body["nonce_preference"]

		assert.NotContains(t, body, "nonce_mode")
	}

	d.NonceMode, d.NonceModes = "", nil

	require.NoError(t, d.RegisterConfirm(number))
	assert.Equal(t, []string{"none", "number"}, sent)
	assert.Equal(t, "none", d.NonceMode)
	assert.Equal(t, []string{"number", "pictures", "none"}, d.NonceModes)
}

func TestMobileCredentialChallengeShouldUsePicturesOnlyWhenEveryDeviceDoes(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")

	a := s.registerDevice(appdevice.WithNonceMode("pictures"))

	data := s.picturesChallenge()
	assert.Equal(t, "pictures", data.NonceMode)
	assert.Len(t, data.Pictures, mobile.PicturePicks)

	b := s.registerDevice()

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode)
	assert.Regexp(t, `^[0-9]{2}$`, data.Number)
	assert.Equal(t, 2, data.NonceLength)
	assert.Empty(t, data.Pictures)

	result, err := b.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	assert.Equal(t, "pictures", data.NonceMode)

	p.mock.Ctx.Configuration.MobileCredential.DisablePictures = true

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode)

	p.mock.Ctx.Configuration.MobileCredential.DisablePictures = false
	p.mock.Ctx.Configuration.MobileCredential.SignInNonceLength = 0

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode)
	assert.Equal(t, "", data.Number)
	assert.Equal(t, 0, data.NonceLength)

	p.mock.Ctx.Configuration.MobileCredential.SignInNonceLength = 2

	result, err = a.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode)

	harry := p.login("harry")
	harry.registerDevice()

	result, err = a.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	assert.Equal(t, "pictures", data.NonceMode, "the devices of another user must not change the mode")
}

func TestMobileCredentialShouldApprovePictures(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("pictures"))

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)
	require.Len(t, data.Pictures, mobile.PicturePicks)
	assert.Equal(t, "", data.Number)
	assert.Equal(t, 0, data.NonceLength)
	assert.True(t, slices.IsSorted(data.Pictures))

	row, err := p.env.storage.LoadMobileCredentialChallengeByPortalBinding(t.Context(), s.binding())
	require.NoError(t, err)
	assert.Equal(t, "pictures", row.NonceMode)
	assert.Equal(t, mobile.PictureNonce(data.Pictures), row.Number)
	assert.Equal(t, mobile.PictureNonceLength, row.NonceLength)

	offered, err := mobile.ParsePictures(row.Pictures.String)
	require.NoError(t, err)
	assert.True(t, mobile.IsValidPictureNonce(row.Number, offered))

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, "pictures", pulled.NonceMode)
	assert.Equal(t, offered, pulled.Pictures)

	for _, picture := range data.Pictures {
		assert.Contains(t, pulled.Pictures, picture)
	}

	assert.Equal(t, "pending", s.state())

	result, err := d.ApprovePictures(data.Pictures[2], data.Pictures[0], data.Pictures[1])
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialShouldRejectWrongPictures(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("pictures"))

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)

	wrong := appWrongPicks(pulled.Pictures, data.Pictures)
	require.Len(t, wrong, mobile.PicturePicks)

	result, err := d.ApprovePictures(wrong...)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)

	row, err := p.env.storage.LoadMobileCredentialChallengeByPortalBinding(t.Context(), s.binding())
	require.NoError(t, err)
	assert.Equal(t, "voided", row.State)

	assert.Equal(t, "rejected", s.state())

	_, err = d.ApprovePictures(data.Pictures...)
	assert.ErrorIs(t, err, appdevice.ErrRejected, "the device has no challenge left to approve")

	pulled, err = d.Check()
	require.NoError(t, err)
	assert.Nil(t, pulled)
}

func TestMobileCredentialShouldRejectPicturesSignedForNumberOrder(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("pictures"))

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)

	pulled.NonceMode = "number"
	pulled.NonceLength = 6

	nonce := fmt.Sprintf("%02d%02d%02d", data.Pictures[2], data.Pictures[0], data.Pictures[1])

	result, err := d.Confirm(pulled, "approve", nonce, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
}

func TestMobileCredentialCheckShouldDescribeChallengeByNonceMode(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("pictures"))

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)

	check := func() map[string]any {
		checkURL := d.BaseURL + "/api/secondfactor/app/challenge/" + d.PullID

		req, err := d.SignRequest(http.MethodPost, checkURL, p.env.checkBody(t))
		require.NoError(t, err)

		status, claims := p.env.sendAs(d, appdevice.TypeChallenge, req)
		require.Equal(t, http.StatusOK, status)

		pullID, ok := claims["pull_id"].(string)
		require.True(t, ok)

		d.PullID = pullID

		return claims
	}

	claims := check()
	assert.Equal(t, "pictures", claims["nonce_mode"])
	assert.Equal(t, []any{"number", "pictures"}, claims["nonce_modes"])

	challenge, ok := claims["challenge"].(map[string]any)
	require.True(t, ok)

	keys := make([]string, 0, len(challenge))

	for key := range challenge {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	assert.Equal(t, []string{"challenge", "confirmation_id", "details", "expires_at", "nonce_mode", "pictures"}, keys)
	assert.Equal(t, "pictures", challenge["nonce_mode"])

	pictures, ok := challenge["pictures"].([]any)
	require.True(t, ok)
	assert.Len(t, pictures, mobile.PictureChoices)

	raw, err := json.Marshal(claims)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), mobile.PictureNonce(data.Pictures))

	result, err := d.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	require.Equal(t, "number", data.NonceMode)

	claims = check()
	assert.Equal(t, "number", claims["nonce_mode"])

	challenge, ok = claims["challenge"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "number", challenge["nonce_mode"])
	assert.Equal(t, float64(2), challenge["nonce_length"])
	assert.NotContains(t, challenge, "pictures")
}

func TestMobileCredentialCheckShouldIncludeZeroNonceLength(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(0))

	d := env.register("john")
	env.challenge("john", 0)

	checkURL := d.BaseURL + "/api/secondfactor/app/challenge/" + d.PullID

	req, err := d.SignRequest(http.MethodPost, checkURL, env.checkBody(t))
	require.NoError(t, err)

	status, claims := env.sendAs(d, appdevice.TypeChallenge, req)
	require.Equal(t, http.StatusOK, status)

	challenge, ok := claims["challenge"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "number", challenge["nonce_mode"])
	assert.Equal(t, float64(0), challenge["nonce_length"])
}

func TestMobileCredentialNonceModeShouldUpdateAndAnswerSigned(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	status, header, data, req := env.nonceModeRequest(d, `{"nonce_mode":"pictures"}`)
	require.Equal(t, http.StatusOK, status, string(data))
	assert.Equal(t, "application/authelia-mobile-nonce-mode-v1+jwt", header.Get("Content-Type"))

	m := reAuthorizationNonce.FindStringSubmatch(req.Header.Get("Authorization"))
	require.Len(t, m, 2)

	claims, err := d.VerifyResponse(appdevice.TypeNonceMode, status, header, data, http.MethodPost, req.URL.String(), m[1], env.clock.Now())
	require.NoError(t, err)

	assert.Equal(t, "updated", claims["result"])
	assert.Equal(t, "pictures", claims["nonce_mode"])
	assert.Equal(t, []any{"number", "pictures"}, claims["nonce_modes"])
	assert.Equal(t, "john", claims["sub"])
	assert.Equal(t, d.DeviceID, claims["aud"])

	_, err = d.VerifyResponse(appdevice.TypeChallenge, status, header, data, http.MethodPost, req.URL.String(), m[1], env.clock.Now())
	assert.ErrorIs(t, err, appdevice.ErrUnverified)

	assert.Equal(t, "pictures", env.storedNonceMode(d))

	result, err := d.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)
	assert.Equal(t, "number", d.NonceMode)
	assert.Equal(t, "number", env.storedNonceMode(d))

	other := env.register("john")

	result, err = other.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	assert.Equal(t, "number", env.storedNonceMode(d), "changing one device must not change another")
}

func TestMobileCredentialNonceModeShouldAnswerUnsupportedWhenNotOffered(t *testing.T) {
	env := newAppTestEnv(t, withAppDisablePictures())

	d := env.register("john")

	result, err := d.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "unsupported", result)
	assert.Equal(t, "number", d.NonceMode)
	assert.Equal(t, []string{"number"}, d.NonceModes)
	assert.Equal(t, "number", env.storedNonceMode(d))

	result, err = d.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)
}

func TestMobileCredentialNonceModeShouldRejectMalformedRequests(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	for _, body := range []string{
		``,
		`not json`,
		`[]`,
		`null`,
		`{}`,
		`{"nonce_mode":""}`,
		`{"nonce_mode":"emoji"}`,
		`{"nonce_mode":"PICTURES"}`,
		`{"nonce_mode":1}`,
		`{"nonce_mode":null}`,
	} {
		t.Run(body, func(t *testing.T) {
			status, header, data, _ := env.nonceModeRequest(d, body)
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, "application/json", header.Get("Content-Type"))

			response := map[string]any{}
			require.NoError(t, json.Unmarshal(data, &response))
			assert.Equal(t, "invalid_request", response["error"])
			assertServerTime(t, env, response)
		})
	}

	assert.Equal(t, "number", env.storedNonceMode(d))
}

func TestMobileCredentialNonceModeShouldRequireAuthentication(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	req, err := http.NewRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/device/nonce-mode", bytes.NewReader([]byte(`{"nonce_mode":"pictures"}`)))
	require.NoError(t, err)

	req.Header.Set("Content-Type", "application/json")

	status, body := env.send(req)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "bad_signature", body["error"])

	signed, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/device/nonce-mode", []byte(`{"nonce_mode":"pictures"}`))
	require.NoError(t, err)

	tampered := signed.Clone(t.Context())
	tampered.ContentLength = int64(len(`{"nonce_mode":"number"}`))
	tampered.Body = http.NoBody
	tampered.GetBody = func() (r io.ReadCloser, err error) {
		return io.NopCloser(bytes.NewReader([]byte(`{"nonce_mode":"number"}`))), nil
	}

	status, body = env.send(tampered)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "bad_signature", body["error"])

	require.NoError(t, d.Remove())

	_, err = d.SetNonceMode("pictures")
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
}

func TestMobileCredentialChallengeShouldKeepNonceModeInFlight(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("pictures"))

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)

	result, err := d.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, "pictures", pulled.NonceMode)
	assert.Equal(t, "number", d.NonceMode)

	result, err = d.ApprovePictures(data.Pictures...)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)

	number := s.picturesChallenge()
	require.Equal(t, "number", number.NonceMode)

	result, err = d.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	pulled, err = d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, "number", pulled.NonceMode)
	assert.Equal(t, 2, pulled.NonceLength)

	result, err = d.Approve(number.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialChallengeShouldKeepPicturesWhenTurnedOff(t *testing.T) {
	p := newAppPortal(t, withAppDisablePictures())
	s := p.login("john")
	d := s.registerDevice()

	p.env.setStoredNonceMode(d, "pictures")

	p.mock.Ctx.Configuration.MobileCredential.DisablePictures = false

	data := s.picturesChallenge()
	require.Equal(t, "pictures", data.NonceMode)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, "pictures", pulled.NonceMode, "the challenge keeps its mode though the server no longer offers pictures")
	assert.Len(t, pulled.Pictures, mobile.PictureChoices)
	assert.Equal(t, "number", d.NonceMode)
	assert.Equal(t, []string{"number"}, d.NonceModes)

	result, err := d.ApprovePictures(data.Pictures...)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialsShouldChangeNonceMode(t *testing.T) {
	p := newAppPortal(t)
	s := p.login("john")
	d := s.registerDevice()

	harry := p.login("harry")
	h := harry.registerDevice()

	id := p.rowID(d.DeviceID)

	var devices []map[string]any

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	require.Len(t, devices, 1)
	assert.Equal(t, "number", devices[0]["nonce_mode"])

	appPortalOK(t, s.do(fasthttp.MethodPut, map[string]any{"nonce_mode": "pictures"}, handlers.MobileCredentialPUT, "id", id), nil)
	assert.Equal(t, "pictures", p.env.storedNonceMode(d))

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	require.Len(t, devices, 1)
	assert.Equal(t, "pictures", devices[0]["nonce_mode"])
	assert.Equal(t, "fake-device", devices[0]["name"])

	_, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, "pictures", d.NonceMode, "the app picks the change up from the next check")

	appPortalOK(t, s.do(fasthttp.MethodPut, map[string]any{"name": "Work phone", "nonce_mode": "number"}, handlers.MobileCredentialPUT, "id", id), nil)

	device, err := p.env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)
	assert.Equal(t, "Work phone", device.Name)
	assert.Equal(t, "number", device.NonceMode)

	for _, body := range []map[string]any{
		{},
		{"nonce_mode": "emoji"},
		{"nonce_mode": ""},
		{"nonce_mode": 1},
		{"name": "Phone", "nonce_mode": "emoji"},
	} {
		appPortalKO(t, s.do(fasthttp.MethodPut, body, handlers.MobileCredentialPUT, "id", id), fasthttp.StatusBadRequest)
	}

	device, err = p.env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)
	assert.Equal(t, "Work phone", device.Name, "a rejected nonce mode must not rename the device")
	assert.Equal(t, "number", device.NonceMode)

	appPortalKO(t, s.do(fasthttp.MethodPut, map[string]any{"nonce_mode": "pictures"}, handlers.MobileCredentialPUT, "id", p.rowID(h.DeviceID)), fasthttp.StatusNotFound)
	assert.Equal(t, "number", p.env.storedNonceMode(h))

	p.mock.Ctx.Configuration.MobileCredential.DisablePictures = true

	appPortalKO(t, s.do(fasthttp.MethodPut, map[string]any{"nonce_mode": "pictures"}, handlers.MobileCredentialPUT, "id", id), fasthttp.StatusBadRequest)
	assert.Equal(t, "number", p.env.storedNonceMode(d))

	p.env.setStoredNonceMode(d, "pictures")

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	require.Len(t, devices, 1)
	assert.Equal(t, "number", devices[0]["nonce_mode"], "the portal reports the mode in use while pictures are not offered")
}

func TestMobileCredentialChallengeShouldUseSharedNonceMode(t *testing.T) {
	p := newAppPortal(t, withAppEnableApproveOnly())
	s := p.login("john")

	a := s.registerDevice(appdevice.WithNonceMode("pictures"))
	b := s.registerDevice(appdevice.WithNonceMode("none"))

	assert.Equal(t, "pictures", p.env.storedNonceMode(a))
	assert.Equal(t, "none", p.env.storedNonceMode(b))

	data := s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode, "a user whose devices disagree gets numbers")
	assert.Regexp(t, `^[0-9]{2}$`, data.Number)

	result, err := a.SetNonceMode("none")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	assert.Equal(t, "none", data.NonceMode)

	result, err = b.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode)

	result, err = a.SetNonceMode("pictures")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	data = s.picturesChallenge()
	assert.Equal(t, "pictures", data.NonceMode)

	p.mock.Ctx.Configuration.MobileCredential.DisablePictures = true

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode, "devices whose mode is not offered count as number")

	p.mock.Ctx.Configuration.MobileCredential.DisablePictures = false

	result, err = a.SetNonceMode("none")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	result, err = b.SetNonceMode("none")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	p.mock.Ctx.Configuration.MobileCredential.EnableApproveOnly = false

	data = s.picturesChallenge()
	assert.Equal(t, "number", data.NonceMode, "approve only devices count as number while it is not offered")
	assert.Regexp(t, `^[0-9]{2}$`, data.Number)
}

func TestMobileCredentialShouldApproveOnly(t *testing.T) {
	p := newAppPortal(t, withAppEnableApproveOnly())
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNoncePreference("none", "number"))
	require.Equal(t, "none", d.NonceMode)

	data := s.picturesChallenge()
	assert.Equal(t, "none", data.NonceMode)
	assert.Equal(t, "", data.Number)
	assert.Equal(t, 0, data.NonceLength)
	assert.Empty(t, data.Pictures)

	row, err := p.env.storage.LoadMobileCredentialChallengeByPortalBinding(t.Context(), s.binding())
	require.NoError(t, err)
	assert.Equal(t, "none", row.NonceMode)
	assert.Equal(t, "", row.Number)
	assert.Equal(t, 0, row.NonceLength)
	assert.False(t, row.Pictures.Valid)

	checkURL := d.BaseURL + "/api/secondfactor/app/challenge/" + d.PullID

	req, err := d.SignRequest(http.MethodPost, checkURL, p.env.checkBody(t))
	require.NoError(t, err)

	status, claims := p.env.sendAs(d, appdevice.TypeChallenge, req)
	require.Equal(t, http.StatusOK, status)

	pullID, ok := claims["pull_id"].(string)
	require.True(t, ok)

	d.PullID = pullID

	assert.Equal(t, "none", claims["nonce_mode"])
	assert.Equal(t, []any{"number", "pictures", "none"}, claims["nonce_modes"])

	challenge, ok := claims["challenge"].(map[string]any)
	require.True(t, ok)

	keys := make([]string, 0, len(challenge))

	for key := range challenge {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	assert.Equal(t, []string{"challenge", "confirmation_id", "details", "expires_at", "nonce_mode"}, keys)
	assert.Equal(t, "none", challenge["nonce_mode"])

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, "none", pulled.NonceMode)
	assert.Equal(t, 0, pulled.NonceLength)
	assert.Empty(t, pulled.Pictures)

	_, err = d.Approve("42")
	assert.ErrorIs(t, err, appdevice.ErrRejected, "the device refuses a number for an approve only challenge")

	assert.Equal(t, "pending", s.state())

	result, err := d.Approve("")
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialShouldRejectApproveOnlySignedWithNumber(t *testing.T) {
	p := newAppPortal(t, withAppEnableApproveOnly())
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("none"))

	data := s.picturesChallenge()
	require.Equal(t, "none", data.NonceMode)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)

	forged := *pulled
	forged.NonceMode = "number"
	forged.NonceLength = 2

	result, err := d.Confirm(&forged, "approve", "42", d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)

	row, err := p.env.storage.LoadMobileCredentialChallengeByPortalBinding(t.Context(), s.binding())
	require.NoError(t, err)
	assert.Equal(t, "voided", row.State)
}

func TestMobileCredentialNonceModeShouldAcceptApproveOnly(t *testing.T) {
	disabled := newAppTestEnv(t)

	d := disabled.register("john")

	result, err := d.SetNonceMode("none")
	require.NoError(t, err)
	assert.Equal(t, "unsupported", result)
	assert.Equal(t, "number", d.NonceMode)
	assert.Equal(t, []string{"number", "pictures"}, d.NonceModes)
	assert.Equal(t, "number", disabled.storedNonceMode(d))

	enabled := newAppTestEnv(t, withAppEnableApproveOnly())

	e := enabled.register("john")

	result, err = e.SetNonceMode("none")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)
	assert.Equal(t, "none", e.NonceMode)
	assert.Equal(t, []string{"number", "pictures", "none"}, e.NonceModes)
	assert.Equal(t, "none", enabled.storedNonceMode(e))
}

func TestMobileCredentialShouldReportNumberWhileApproveOnlyIsNotOffered(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	env.setStoredNonceMode(d, "none")

	_, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, "number", d.NonceMode)

	result, err := d.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)
}

func TestMobileCredentialChallengeShouldKeepApproveOnlyInFlight(t *testing.T) {
	p := newAppPortal(t, withAppEnableApproveOnly())
	s := p.login("john")
	d := s.registerDevice(appdevice.WithNonceMode("none"))

	data := s.picturesChallenge()
	require.Equal(t, "none", data.NonceMode)

	result, err := d.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)

	p.mock.Ctx.Configuration.MobileCredential.EnableApproveOnly = false

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, "none", pulled.NonceMode, "the challenge keeps its mode after the device and the offered modes change")

	result, err = d.Approve("")
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialApproveOnlyShouldDetermineStricterRateLimit(t *testing.T) {
	p := newAppPortal(t, withAppEnableApproveOnly())
	s := p.login("john")

	approveOnly := func(session *appPortalSession) bool {
		var result bool

		session.do(fasthttp.MethodPost, nil, func(ctx *middlewares.AutheliaCtx) {
			result = handlers.MobileCredentialApproveOnly(ctx)
		})

		return result
	}

	assert.False(t, approveOnly(s), "a user without devices is not approve only")

	a := s.registerDevice(appdevice.WithNonceMode("none"))
	assert.True(t, approveOnly(s))

	b := s.registerDevice(appdevice.WithNonceMode("pictures"))
	assert.False(t, approveOnly(s), "a user whose devices disagree gets numbers")

	result, err := b.SetNonceMode("none")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)
	assert.True(t, approveOnly(s))

	p.mock.Ctx.Configuration.MobileCredential.EnableApproveOnly = false

	assert.False(t, approveOnly(s))

	p.mock.Ctx.Configuration.MobileCredential.EnableApproveOnly = true

	result, err = a.SetNonceMode("number")
	require.NoError(t, err)
	assert.Equal(t, "updated", result)
	assert.False(t, approveOnly(s))

	assert.False(t, approveOnly(&appPortalSession{p: p}), "a request without a user is not approve only")
}

func TestMobileCredentialsShouldChangeNonceModeToApproveOnly(t *testing.T) {
	p := newAppPortal(t, withAppEnableApproveOnly())
	s := p.login("john")
	d := s.registerDevice()

	id := p.rowID(d.DeviceID)

	appPortalOK(t, s.do(fasthttp.MethodPut, map[string]any{"nonce_mode": "none"}, handlers.MobileCredentialPUT, "id", id), nil)
	assert.Equal(t, "none", p.env.storedNonceMode(d))

	p.mock.Ctx.Configuration.MobileCredential.EnableApproveOnly = false

	appPortalKO(t, s.do(fasthttp.MethodPut, map[string]any{"nonce_mode": "none"}, handlers.MobileCredentialPUT, "id", id), fasthttp.StatusBadRequest)

	var devices []map[string]any

	appPortalOK(t, s.do(fasthttp.MethodGet, nil, handlers.MobileCredentialsGET), &devices)
	require.Len(t, devices, 1)
	assert.Equal(t, "number", devices[0]["nonce_mode"])
}
