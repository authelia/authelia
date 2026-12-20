// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/suites/appdevice"
)

func withAppReadBuffer(n int) appTestEnvOption {
	return func(o *appTestEnvOptions) { o.readBuffer = n }
}

func appTestRandom(qr string) string {
	return qr[strings.Index(qr, "/api/register/app/")+len("/api/register/app/") : strings.Index(qr, "?k=")]
}

func (e *appTestEnv) registrationByQR(qr string) *model.MobileCredentialRegistration {
	registration, err := e.storage.LoadMobileCredentialRegistrationByCode(e.t.Context(), mobile.HashID(appTestRandom(qr)))
	require.NoError(e.t, err)

	return registration
}

func (e *appTestEnv) beginBody(qr, preference string) (int, map[string]any) {
	d := e.device()

	_, registrationURL, err := d.ParseQR(qr)
	require.NoError(e.t, err)

	body := `{"code_challenge":"` + mobile.CodeChallengeS256("verifier") + `","code_challenge_method":"S256","device":{}`

	if preference != "" {
		body += `,"key_preference":` + preference
	}

	return e.post(registrationURL, []byte(body+`}`))
}

func TestMobileCredentialRegistrationBeginShouldNotConsumeCodeOnRefusedKeyPreference(t *testing.T) {
	testCases := []struct {
		name       string
		preference string
		code       string
	}{
		{"ShouldRefuseMissing", "", "invalid_request"},
		{"ShouldRefuseNull", `null`, "invalid_request"},
		{"ShouldRefuseEmpty", `[]`, "invalid_request"},
		{"ShouldRefuseString", `"ES256"`, "invalid_request"},
		{"ShouldRefuseObject", `{"ES256":true}`, "invalid_request"},
		{"ShouldRefuseNine", `["a","b","c","d","e","f","g","h","ES256"]`, "invalid_request"},
		{"ShouldRefuseNonString", `["ES256",1]`, "invalid_request"},
		{"ShouldRefuseNullMember", `["ES256",null]`, "invalid_request"},
		{"ShouldRefuseRepeated", `["ES256","ML-DSA-65","ES256"]`, "invalid_request"},
		{"ShouldRefuseUnsupported", `["ES384","EdDSA"]`, "unsupported_key_algorithm"},
		{"ShouldRefuseWrongCase", `["es256"]`, "unsupported_key_algorithm"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t)

			qr := env.registration("john")

			status, body := env.beginBody(qr, tc.preference)
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Equal(t, tc.code, body["error"])
			assertServerTime(t, env, body)

			registration := env.registrationByQR(qr)
			assert.Equal(t, model.MobileCredentialRegistrationStateIssued, registration.State)
			assert.NotEmpty(t, registration.RegistrationPrivateKey)
			assert.Nil(t, registration.ServerPrivateKey)

			d := env.device()
			require.NoError(t, d.Register(qr))
			assert.Equal(t, mobile.KeyAlgorithmES256, d.KeyAlgorithm)
		})
	}
}

func TestMobileCredentialRegistrationBeginShouldRefuseUnsupportedKeyAlgorithmFromDevice(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	_, err := env.device(appdevice.WithKeyPreference("ES384")).RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusBadRequest, "unsupported_key_algorithm")

	d := env.device(appdevice.WithKeyPreference("ES384", "ML-DSA-65"))
	require.NoError(t, d.Register(qr))
	assert.Equal(t, mobile.KeyAlgorithmMLDSA65, d.KeyAlgorithm)
}

func TestMobileCredentialRegistrationBeginShouldCheckCodeBeforeRequest(t *testing.T) {
	env := newAppTestEnv(t)

	unknown, err := mobile.NewID()
	require.NoError(t, err)

	status, body := env.post(env.base+"/api/register/app/"+unknown, []byte(`not json`))
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "unknown", body["error"])

	qr := env.registration("john")

	require.NoError(t, env.device().Register(qr))

	status, body = env.beginBody(qr, `["ES384"]`)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "already_used", body["error"])

	expired := env.registration("john")

	env.clock.Advance(301 * time.Second)

	status, body = env.beginBody(expired, `[]`)
	assert.Equal(t, http.StatusGone, status)
	assert.Equal(t, "expired", body["error"])
}

func TestMobileCredentialRegistrationKeyShouldBeDeletedWhenCodeExpires(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	assert.NotEmpty(t, env.registrationByQR(qr).RegistrationPrivateKey)

	env.clock.Advance(301 * time.Second)

	_, err := env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusGone, "expired")

	registration := env.registrationByQR(qr)
	assert.Equal(t, model.MobileCredentialRegistrationStateExpired, registration.State)
	assert.Nil(t, registration.RegistrationPrivateKey)
	assert.False(t, registration.RegistrationKeyID.Valid)
	assert.Nil(t, registration.ServerPrivateKey)
}

func TestMobileCredentialRegistrationKeyShouldBeDeletedWhenBegun(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")
	registrationKey := env.registrationKey()

	d := env.device(appdevice.WithKeyPreference(mobile.KeyAlgorithmMLDSA87))

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	registration := env.registrationByQR(qr)
	assert.Equal(t, model.MobileCredentialRegistrationStateBegun, registration.State)
	assert.Nil(t, registration.RegistrationPrivateKey)
	assert.False(t, registration.RegistrationKeyID.Valid)
	assert.Equal(t, mobile.KeyAlgorithmMLDSA87, registration.KeyAlgorithm.String)
	assert.Equal(t, begin.ServerKeyID, registration.ServerKeyID.String)
	assert.NotEqual(t, registrationKey.KeyID, registration.ServerKeyID.String)

	require.NoError(t, d.RegisterConfirm())

	stored := env.storedDevice(d)
	assert.Equal(t, mobile.KeyAlgorithmMLDSA87, stored.KeyAlgorithm)
	assert.Equal(t, begin.ServerKeyID, stored.ServerKeyID)
	assert.NotEqual(t, registrationKey.KeyID, stored.ServerKeyID)
}

func TestMobileCredentialRegistrationShouldRegisterWithEachKeyAlgorithm(t *testing.T) {
	testCases := []struct {
		alg       string
		spki      int
		signature int
	}{
		{mobile.KeyAlgorithmES256, 0, 64},
		{mobile.KeyAlgorithmMLDSA65, 1974, 3309},
		{mobile.KeyAlgorithmMLDSA87, 2614, 4627},
	}

	for _, tc := range testCases {
		t.Run(tc.alg, func(t *testing.T) {
			env := newAppTestEnv(t)

			var responses [][]byte

			client := &http.Client{
				Timeout: env.client.Timeout,
				Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
					res, err := http.DefaultTransport.RoundTrip(req)
					if err != nil {
						return nil, err
					}

					data, err := readAndRestore(res)
					if err != nil {
						return nil, err
					}

					if res.StatusCode == http.StatusOK {
						responses = append(responses, data)
					}

					return res, nil
				}),
			}

			qr := env.registration("john")

			preference := []string{tc.alg}

			if tc.alg != mobile.KeyAlgorithmES256 {
				preference = append(preference, mobile.KeyAlgorithmES256)
			}

			d := env.device(appdevice.WithHTTPClient(client), appdevice.WithKeyPreference(preference...))

			begin, err := d.RegisterBegin(qr)
			require.NoError(t, err)
			assert.Equal(t, tc.alg, begin.KeyAlgorithm)
			assert.Equal(t, tc.alg, begin.ServerKey.Algorithm())

			require.NoError(t, d.RegisterConfirm())

			stored := env.storedDevice(d)
			assert.Equal(t, tc.alg, stored.KeyAlgorithm)

			if tc.spki != 0 {
				for _, key := range [][]byte{stored.DeviceTransportKey, stored.DeviceKey, stored.DeviceReauthenticationKey, stored.DevicePresenceKey} {
					assert.Len(t, key, tc.spki)
				}
			}

			serverKey := env.serverKey(d)
			assert.Equal(t, tc.alg, serverKey.Algorithm)
			assert.True(t, d.ServerKey.Equal(serverKey.Public()))

			ch := env.challenge("john", 2)

			_, err = d.Check()
			require.NoError(t, err)

			result, err := d.Approve(ch.Number)
			require.NoError(t, err)
			assert.Equal(t, "approved", result)

			_, err = d.Check()
			require.NoError(t, err)

			result, err = d.SetNonceMode(mobile.NonceModePictures)
			require.NoError(t, err)
			assert.Equal(t, "updated", result)

			require.NoError(t, d.Remove())

			types := []string{
				mobile.ResponseTypeBegin,
				mobile.ResponseTypeRegistration,
				mobile.ResponseTypeChallenge,
				mobile.ResponseTypeConfirmation,
				mobile.ResponseTypeChallenge,
				mobile.ResponseTypeNonceMode,
				mobile.ResponseTypeDeletion,
			}

			require.Len(t, responses, len(types))

			for i, token := range responses {
				parts := strings.Split(string(token), ".")
				require.Len(t, parts, 3)

				header, err := base64.RawURLEncoding.DecodeString(parts[0])
				require.NoError(t, err)

				var jose map[string]any

				require.NoError(t, json.Unmarshal(header, &jose))

				signature, err := base64.RawURLEncoding.DecodeString(parts[2])
				require.NoError(t, err)

				assert.Equal(t, types[i], jose["typ"])

				if i == 0 {
					assert.Equal(t, mobile.KeyAlgorithmES256, jose["alg"])
					assert.Len(t, signature, 64)

					continue
				}

				assert.Equal(t, tc.alg, jose["alg"], types[i])
				assert.Equal(t, serverKey.KeyID, jose["kid"], types[i])
				assert.Len(t, signature, tc.signature, types[i])
				assert.True(t, serverKey.VerifyResponse(string(token)), types[i])
			}
		})
	}
}

func TestMobileCredentialRegistrationShouldVoidKeysOfAnotherAlgorithm(t *testing.T) {
	testCases := []struct {
		name         string
		registration string
		device       string
	}{
		{"ShouldVoidES256KeyInMLDSA65Registration", mobile.KeyAlgorithmMLDSA65, mobile.KeyAlgorithmES256},
		{"ShouldVoidMLDSA87KeyInMLDSA65Registration", mobile.KeyAlgorithmMLDSA65, mobile.KeyAlgorithmMLDSA87},
		{"ShouldVoidMLDSA65KeyInES256Registration", mobile.KeyAlgorithmES256, mobile.KeyAlgorithmMLDSA65},
		{"ShouldVoidMLDSA65KeyInMLDSA87Registration", mobile.KeyAlgorithmMLDSA87, mobile.KeyAlgorithmMLDSA65},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t)

			qr := env.registration("john")

			d := env.device(appdevice.WithKeyPreference(tc.registration), appdevice.WithDeviceKeyAlgorithm(tc.device))

			begin, err := d.RegisterBegin(qr)
			require.NoError(t, err)
			assert.Equal(t, tc.registration, begin.KeyAlgorithm)

			requireHTTPError(t, d.RegisterConfirm(), http.StatusUnauthorized, "bad_signature")

			registration := env.registrationByQR(qr)
			assert.Equal(t, model.MobileCredentialRegistrationStateVoided, registration.State)
			assert.Nil(t, registration.ServerPrivateKey)

			requireHTTPError(t, d.RegisterConfirm(), http.StatusConflict, "already_used")
		})
	}
}

func TestMobileCredentialRegistrationShouldVoidApprovalKeyOfAnotherAlgorithm(t *testing.T) {
	for _, alg := range []string{mobile.KeyAlgorithmES256, mobile.KeyAlgorithmMLDSA87} {
		t.Run(alg, func(t *testing.T) {
			env := newAppTestEnv(t)

			qr := env.registration("john")

			d := env.device(appdevice.WithKeyPreference(mobile.KeyAlgorithmMLDSA65))

			_, err := d.RegisterBegin(qr)
			require.NoError(t, err)

			other := appTestKey(t, alg)

			d.TamperRegistration = func(message string, body map[string]any) {
				body["device_presence_key"] = base64.RawURLEncoding.EncodeToString(appTestSPKI(t, other))
				body["device_presence_signature"] = appTestSign(t, other, message)
			}

			requireHTTPError(t, d.RegisterConfirm(), http.StatusUnauthorized, "bad_signature")
		})
	}
}

func TestMobileCredentialShouldAcceptMLDSA87RequestWithDefaultReadBuffer(t *testing.T) {
	env := newAppTestEnv(t)

	reSig := regexp.MustCompile(`sig="([A-Za-z0-9_-]+)"`)

	var lengths []int

	client := &http.Client{
		Timeout: env.client.Timeout,
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			if m := reSig.FindStringSubmatch(req.Header.Get("Authorization")); m != nil {
				lengths = append(lengths, len(m[1]))
			}

			return http.DefaultTransport.RoundTrip(req)
		}),
	}

	d := env.device(appdevice.WithHTTPClient(client), appdevice.WithKeyPreference(mobile.KeyAlgorithmMLDSA87))
	require.NoError(t, d.Register(env.registration("john")))

	ch := env.challenge("john", 2)

	_, err := d.Check()
	require.NoError(t, err)

	result, err := d.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)

	require.NotEmpty(t, lengths)

	for _, length := range lengths {
		assert.Equal(t, 6170, length)
	}
}

func TestMobileCredentialShouldRefuseMLDSA87RequestWithSmallReadBuffer(t *testing.T) {
	env := newAppTestEnv(t, withAppReadBuffer(4096))

	d := env.device(appdevice.WithKeyPreference(mobile.KeyAlgorithmMLDSA87))
	require.NoError(t, d.Register(env.registration("john")))

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, env.checkBody(t))
	require.NoError(t, err)

	res, err := env.client.Do(req)
	if err == nil {
		defer res.Body.Close()

		assert.NotEqual(t, http.StatusOK, res.StatusCode)
	}
}

func readAndRestore(res *http.Response) ([]byte, error) {
	var buf bytes.Buffer

	if _, err := buf.ReadFrom(res.Body); err != nil {
		return nil, err
	}

	_ = res.Body.Close()

	data := buf.Bytes()
	res.Body = readCloser{bytes.NewReader(data)}

	return data, nil
}

type readCloser struct {
	*bytes.Reader
}

func (readCloser) Close() error {
	return nil
}

func TestMobileCredentialDeviceShouldRefuseForgedBeginResponse(t *testing.T) {
	testCases := []struct {
		name   string
		forge  func(claims map[string]any)
		signer func(env *appTestEnv) *mobile.ServerPrivateKey
		err    error
	}{
		{"ShouldAcceptUnchanged", nil, nil, nil},
		{"ShouldRefuseChangedKeyPreferenceEcho", func(claims map[string]any) { claims["key_preference"] = []string{"ES256"} }, nil, appdevice.ErrUnverified},
		{"ShouldRefuseDroppedKeyPreferenceEcho", func(claims map[string]any) { delete(claims, "key_preference") }, nil, appdevice.ErrUnverified},
		{"ShouldRefuseUnofferedKeyAlgorithm", func(claims map[string]any) { claims["key_algorithm"] = "ML-DSA-87" }, nil, appdevice.ErrUnverified},
		{"ShouldRefuseChangedCodeChallenge", func(claims map[string]any) { claims["code_challenge"] = strings.Repeat("A", 43) }, nil, appdevice.ErrUnverified},
		{"ShouldRefuseSubject", func(claims map[string]any) { claims["sub"] = "john" }, nil, appdevice.ErrUnverified},
		{"ShouldRefuseServerKeyOfAnotherAlgorithm", func(claims map[string]any) {
			claims["key_algorithm"] = "ES256"
		}, nil, appdevice.ErrInvalidResponse},
		{"ShouldRefuseAnotherRegistrationKey", nil, func(env *appTestEnv) *mobile.ServerPrivateKey {
			key, err := mobile.GenerateRegistrationPrivateKey()
			require.NoError(env.t, err)

			return key
		}, appdevice.ErrKeyMismatch},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t)

			qr := env.registration("john")

			signer := env.registrationKey()

			if tc.signer != nil {
				signer = tc.signer(env)
			}

			client := &http.Client{
				Timeout: env.client.Timeout,
				Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
					res, err := http.DefaultTransport.RoundTrip(req)
					if err != nil || res.StatusCode != http.StatusOK {
						return res, err
					}

					data, err := readAndRestore(res)
					if err != nil {
						return nil, err
					}

					claims := appTestClaims(t, data)

					if tc.forge != nil {
						tc.forge(claims)
					}

					token, err := signer.SignBegin(claims)
					require.NoError(t, err)

					res.Body = readCloser{bytes.NewReader([]byte(token))}
					res.ContentLength = int64(len(token))

					return res, nil
				}),
			}

			d := env.device(appdevice.WithHTTPClient(client), appdevice.WithKeyPreference("ES384", mobile.KeyAlgorithmMLDSA65, mobile.KeyAlgorithmES256))

			_, err := d.RegisterBegin(qr)

			if tc.err == nil {
				require.NoError(t, err)
				assert.NotNil(t, d.DeviceTransportPrivateKey)

				return
			}

			assert.ErrorIs(t, err, tc.err)
			assert.Nil(t, d.DeviceTransportPrivateKey)
		})
	}
}
