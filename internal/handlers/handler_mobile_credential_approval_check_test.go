// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/suites/appdevice"
)

func withAppEnforceReauthentication() appTestEnvOption {
	return func(o *appTestEnvOptions) { o.enforceReauthentication = true }
}

func withAppEnforceBiometrics() appTestEnvOption {
	return func(o *appTestEnvOptions) { o.enforceBiometrics = true }
}

func (e *appTestEnv) setApprovalCheckMinimum(reauthentication, biometrics bool) {
	e.config.MobileCredential.EnforceReauthentication = reauthentication || biometrics
	e.config.MobileCredential.EnforceBiometrics = biometrics

	e.restart()
}

func (e *appTestEnv) storedDevice(d *appdevice.Device) *model.MobileCredential {
	device, err := e.storage.LoadMobileCredentialByDeviceID(e.t.Context(), d.DeviceID)
	require.NoError(e.t, err)

	return device
}

func (e *appTestEnv) begin(opts ...appdevice.Option) (*appdevice.Device, *appdevice.BeginResult) {
	qr := e.registration("john")

	d := e.device(opts...)

	begin, err := d.RegisterBegin(qr)
	require.NoError(e.t, err)

	return d, begin
}

func appTestSPKI(t *testing.T, key *appdevice.PrivateKey) []byte {
	spki, err := key.SPKI()
	require.NoError(t, err)

	return spki
}

func appTestSign(t *testing.T, key *appdevice.PrivateKey, message string) string {
	sig, err := key.Sign(message)
	require.NoError(t, err)

	return sig
}

func appTestKey(t *testing.T, alg string) *appdevice.PrivateKey {
	key, err := appdevice.GenerateKey(alg)
	require.NoError(t, err)

	return key
}

func appTestPublicKey(t *testing.T, key *mobile.ServerPrivateKey) *appdevice.PublicKey {
	pub, err := appdevice.NewPublicKey(key.Public())
	require.NoError(t, err)

	return pub
}

func TestMobileCredentialShouldReportApprovalCheckMinimum(t *testing.T) {
	testCases := []struct {
		name     string
		opts     []appTestEnvOption
		expected string
	}{
		{"ShouldReportNone", nil, mobile.ApprovalCheckNone},
		{"ShouldReportReauthentication", []appTestEnvOption{withAppEnforceReauthentication()}, mobile.ApprovalCheckReauthentication},
		{"ShouldReportBiometrics", []appTestEnvOption{withAppEnforceBiometrics()}, mobile.ApprovalCheckBiometrics},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			d, begin := env.begin()
			assert.Equal(t, tc.expected, begin.ApprovalCheckMinimum)

			require.NoError(t, d.RegisterConfirm())
			assert.Equal(t, tc.expected, d.ApprovalCheckMinimum)

			d.ApprovalCheckMinimum = ""

			c, err := d.Check()
			require.NoError(t, err)
			assert.Nil(t, c)
			assert.Equal(t, tc.expected, d.ApprovalCheckMinimum)

			ch := env.challenge("john", 2)

			c, err = d.Check()
			require.NoError(t, err)
			require.NotNil(t, c)
			assert.Equal(t, tc.expected, d.ApprovalCheckMinimum)
			assert.Equal(t, tc.expected, env.row(ch).BoundApprovalCheckMinimum.String)
		})
	}
}

func TestMobileCredentialRegistrationShouldStoreExactlyTheApprovalKeysSent(t *testing.T) {
	testCases := []struct {
		name     string
		opts     []appTestEnvOption
		keys     []string
		expected []string
	}{
		{"ShouldAcceptOnlyPresenceKey", nil, []string{appdevice.ApprovalCheckNone}, []string{mobile.ApprovalCheckNone}},
		{"ShouldAcceptOnlyDeviceKey", nil, []string{appdevice.ApprovalCheckBiometrics}, []string{mobile.ApprovalCheckBiometrics}},
		{"ShouldAcceptKeysBelowMinimumAlongsideOne", []appTestEnvOption{withAppEnforceReauthentication()}, []string{appdevice.ApprovalCheckNone, appdevice.ApprovalCheckReauthentication}, []string{mobile.ApprovalCheckNone, mobile.ApprovalCheckReauthentication}},
		{"ShouldAcceptEveryKeyUnderBiometrics", []appTestEnvOption{withAppEnforceBiometrics()}, []string{appdevice.ApprovalCheckNone, appdevice.ApprovalCheckReauthentication, appdevice.ApprovalCheckBiometrics}, mobile.ApprovalChecks()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			d := env.registerWith("john", appdevice.WithApprovalKeys(tc.keys...))

			device := env.storedDevice(d)
			assert.Equal(t, tc.expected, device.ApprovalChecks())

			for _, level := range mobile.ApprovalChecks() {
				if key := d.ApprovalKey(level); key != nil {
					assert.Equal(t, appTestSPKI(t, key), device.ApprovalKey(level))
				} else {
					assert.Nil(t, device.ApprovalKey(level))
				}
			}
		})
	}
}

func TestMobileCredentialRegistrationShouldRefuseApprovalKeyShapes(t *testing.T) {
	testCases := []struct {
		name   string
		opts   []appTestEnvOption
		tamper func(body map[string]any)
	}{
		{"ShouldRefuseKeyWithoutSignature", nil, func(body map[string]any) { delete(body, "device_reauthentication_signature") }},
		{"ShouldRefuseSignatureWithoutKey", nil, func(body map[string]any) { delete(body, "device_presence_key") }},
		{"ShouldRefuseDeviceKeyWithoutSignature", nil, func(body map[string]any) { delete(body, "device_signature") }},
		{"ShouldRefuseMalformedApprovalKey", nil, func(body map[string]any) { body["device_presence_key"] = "!!" }},
		{"ShouldRefuseMalformedApprovalSignature", nil, func(body map[string]any) { body["device_presence_signature"] = 42 }},
		{"ShouldRefuseNoApprovalKey", nil, func(body map[string]any) {
			for _, field := range []string{"device", "device_reauthentication", "device_presence"} {
				delete(body, field+"_key")
				delete(body, field+"_signature")
			}
		}},
		{"ShouldRefuseNoKeyAtReauthentication", []appTestEnvOption{withAppEnforceReauthentication()}, func(body map[string]any) {
			for _, field := range []string{"device", "device_reauthentication"} {
				delete(body, field+"_key")
				delete(body, field+"_signature")
			}
		}},
		{"ShouldRefuseNoKeyAtBiometrics", []appTestEnvOption{withAppEnforceBiometrics()}, func(body map[string]any) {
			delete(body, "device_key")
			delete(body, "device_signature")
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			d, _ := env.begin()

			d.TamperRegistration = func(_ string, body map[string]any) { tc.tamper(body) }

			requireHTTPError(t, d.RegisterConfirm(), http.StatusBadRequest, "invalid_request")

			d.TamperRegistration = nil

			require.NoError(t, d.RegisterConfirm())
		})
	}
}

func TestMobileCredentialRegistrationShouldRefuseApprovalKeysBelowMinimumFromDevice(t *testing.T) {
	env := newAppTestEnv(t, withAppEnforceBiometrics())

	d, begin := env.begin(appdevice.WithApprovalKeys(appdevice.ApprovalCheckNone, appdevice.ApprovalCheckReauthentication))
	assert.Equal(t, mobile.ApprovalCheckBiometrics, begin.ApprovalCheckMinimum)

	requireHTTPError(t, d.RegisterConfirm(), http.StatusBadRequest, "invalid_request")
}

func TestMobileCredentialRegistrationShouldVoidOnUnacceptableApprovalKeys(t *testing.T) {
	raw384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)

	p384 := appdevice.NewECDSAPrivateKey(raw384)
	other := appTestKey(t, appdevice.KeyAlgorithmES256)

	testCases := []struct {
		name   string
		setup  func(t *testing.T, d *appdevice.Device)
		tamper func(t *testing.T, d *appdevice.Device, message string, body map[string]any)
	}{
		{
			name: "ShouldVoidNonP256ApprovalKey",
			tamper: func(t *testing.T, d *appdevice.Device, message string, body map[string]any) {
				body["device_presence_key"] = base64.RawURLEncoding.EncodeToString(appTestSPKI(t, p384))
				body["device_presence_signature"] = appTestSign(t, p384, message)
			},
		},
		{
			name: "ShouldVoidIdenticalApprovalKeys",
			setup: func(t *testing.T, d *appdevice.Device) {
				d.DevicePresencePrivateKey = d.DeviceReauthenticationPrivateKey
			},
		},
		{
			name: "ShouldVoidApprovalKeyIdenticalToTransportKey",
			setup: func(t *testing.T, d *appdevice.Device) {
				d.DevicePresencePrivateKey = d.DeviceTransportPrivateKey
			},
		},
		{
			name: "ShouldVoidBadReauthenticationSignature",
			tamper: func(t *testing.T, d *appdevice.Device, message string, body map[string]any) {
				body["device_reauthentication_signature"] = appTestSign(t, other, message)
			},
		},
		{
			name: "ShouldVoidBadPresenceSignature",
			tamper: func(t *testing.T, d *appdevice.Device, message string, body map[string]any) {
				body["device_presence_signature"] = appTestSign(t, other, message)
			},
		},
		{
			name: "ShouldVoidPresenceSignatureOverOldRegistrationString",
			setup: func(t *testing.T, d *appdevice.Device) {
				d.DeviceReauthenticationPrivateKey, d.DevicePrivateKey = nil, nil
			},
			tamper: func(t *testing.T, d *appdevice.Device, message string, body map[string]any) {
				parts := strings.Split(message, "::")
				require.Len(t, parts, 9)
				assert.Empty(t, parts[4])
				assert.Empty(t, parts[6])

				old := strings.Join(append(append([]string{}, parts[:6]...), parts[8]), "::")

				body["device_presence_signature"] = appTestSign(t, d.DevicePresencePrivateKey, old)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t)

			d, _ := env.begin()

			if tc.setup != nil {
				tc.setup(t, d)
			}

			if tc.tamper != nil {
				d.TamperRegistration = func(message string, body map[string]any) { tc.tamper(t, d, message, body) }
			}

			requireHTTPError(t, d.RegisterConfirm(), http.StatusUnauthorized, "bad_signature")

			d.TamperRegistration = nil

			requireHTTPError(t, d.RegisterConfirm(), http.StatusConflict, "already_used")
		})
	}
}

func TestMobileCredentialApprovalShouldCheckApprovalCheck(t *testing.T) {
	testCases := []struct {
		name     string
		opts     []appTestEnvOption
		keys     []string
		level    string
		signer   string
		expected string
		state    string
	}{
		{"ShouldApproveNoneWithoutEnforcement", nil, nil, mobile.ApprovalCheckNone, mobile.ApprovalCheckNone, "approved", model.MobileCredentialChallengeStateApproved},
		{"ShouldApproveReauthenticationWithoutEnforcement", nil, nil, mobile.ApprovalCheckReauthentication, mobile.ApprovalCheckReauthentication, "approved", model.MobileCredentialChallengeStateApproved},
		{"ShouldApproveBiometricsUnderReauthentication", []appTestEnvOption{withAppEnforceReauthentication()}, nil, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckBiometrics, "approved", model.MobileCredentialChallengeStateApproved},
		{"ShouldApproveBiometricsUnderBiometrics", []appTestEnvOption{withAppEnforceBiometrics()}, nil, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckBiometrics, "approved", model.MobileCredentialChallengeStateApproved},
		{"ShouldRejectMissingApprovalCheck", nil, nil, "", mobile.ApprovalCheckReauthentication, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectUnknownApprovalCheck", nil, nil, "face", mobile.ApprovalCheckReauthentication, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectNoneUnderReauthentication", []appTestEnvOption{withAppEnforceReauthentication()}, nil, mobile.ApprovalCheckNone, mobile.ApprovalCheckNone, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectReauthenticationUnderBiometrics", []appTestEnvOption{withAppEnforceBiometrics()}, nil, mobile.ApprovalCheckReauthentication, mobile.ApprovalCheckReauthentication, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectApprovalCheckWithoutKey", nil, []string{appdevice.ApprovalCheckNone}, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckNone, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectPresenceSignatureNamedReauthentication", nil, nil, mobile.ApprovalCheckReauthentication, mobile.ApprovalCheckNone, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectReauthenticationSignatureNamedBiometrics", nil, nil, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckReauthentication, "rejected", model.MobileCredentialChallengeStateVoided},
		{"ShouldRejectBiometricsSignatureNamedNone", nil, nil, mobile.ApprovalCheckNone, mobile.ApprovalCheckBiometrics, "rejected", model.MobileCredentialChallengeStateVoided},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			var opts []appdevice.Option

			if tc.keys != nil {
				opts = append(opts, appdevice.WithApprovalKeys(tc.keys...))
			}

			d := env.registerWith("john", opts...)
			ch := env.challenge("john", 2)

			pulled, err := d.Check()
			require.NoError(t, err)
			require.NotNil(t, pulled)

			result, err := d.ConfirmWithApprovalCheck(pulled, "approve", ch.Number, tc.level, d.ApprovalKey(tc.signer))
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result)

			row := env.row(ch)
			assert.Equal(t, tc.state, row.State)

			if tc.state == model.MobileCredentialChallengeStateApproved {
				assert.Equal(t, tc.level, row.DecidedApprovalCheck.String)
			} else {
				assert.False(t, row.DecidedApprovalCheck.Valid)
			}
		})
	}
}

func TestMobileCredentialApprovalShouldUseDeviceKeyOnlyCredential(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.registerWith("jane", appdevice.WithApprovalKeys(appdevice.ApprovalCheckBiometrics))
	assert.Equal(t, []string{mobile.ApprovalCheckBiometrics}, env.storedDevice(d).ApprovalChecks())

	ch := env.challenge("jane", 2)

	_, err := d.Check()
	require.NoError(t, err)

	assert.Equal(t, appdevice.ApprovalCheckBiometrics, d.ApprovalLevel())

	result, err := d.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialApprovalShouldUseMinimumRecordedAtBinding(t *testing.T) {
	testCases := []struct {
		name             string
		opts             []appTestEnvOption
		reauthentication bool
		biometrics       bool
		recorded         string
		next             string
		level            string
		expected         string
	}{
		{"ShouldApproveBelowRaisedMinimum", nil, false, true, mobile.ApprovalCheckNone, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckNone, "approved"},
		{"ShouldRejectBelowLoweredMinimum", []appTestEnvOption{withAppEnforceBiometrics()}, false, false, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckNone, mobile.ApprovalCheckNone, "rejected"},
		{"ShouldRejectReauthenticationBelowLoweredMinimum", []appTestEnvOption{withAppEnforceBiometrics()}, true, false, mobile.ApprovalCheckBiometrics, mobile.ApprovalCheckReauthentication, mobile.ApprovalCheckReauthentication, "rejected"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			env := newAppTestEnv(t, tc.opts...)

			d := env.register("john")
			ch := env.challenge("john", 2)

			pulled, err := d.Check()
			require.NoError(t, err)
			require.NotNil(t, pulled)
			assert.Equal(t, tc.recorded, d.ApprovalCheckMinimum)
			assert.Equal(t, tc.recorded, env.row(ch).BoundApprovalCheckMinimum.String)

			env.setApprovalCheckMinimum(tc.reauthentication, tc.biometrics)

			result, err := d.ConfirmWithApprovalCheck(pulled, "approve", ch.Number, tc.level, d.ApprovalKey(tc.level))
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result)

			next := env.challenge("john", 2)

			_, err = d.Check()
			require.NoError(t, err)
			assert.Equal(t, tc.next, d.ApprovalCheckMinimum)
			assert.Equal(t, tc.next, env.row(next).BoundApprovalCheckMinimum.String)
		})
	}
}

func TestMobileCredentialApprovalShouldRecordMinimumOfLatestCheck(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	first, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, mobile.ApprovalCheckNone, env.row(ch).BoundApprovalCheckMinimum.String)

	env.setApprovalCheckMinimum(true, false)

	second, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Equal(t, mobile.ApprovalCheckReauthentication, env.row(ch).BoundApprovalCheckMinimum.String)

	result, err := d.ConfirmWithApprovalCheck(second, "approve", ch.Number, mobile.ApprovalCheckNone, d.DevicePresencePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialDenyShouldIgnoreApprovalCheck(t *testing.T) {
	env := newAppTestEnv(t, withAppEnforceBiometrics())

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)

	body, err := json.Marshal(map[string]any{"decision": "deny", "verifier": pulled.Verifier, "approval_check": "face", "signature": "AAAA"})
	require.NoError(t, err)

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/confirmation/"+pulled.ConfirmationID, body)
	require.NoError(t, err)

	status, claims := env.sendAs(d, appdevice.TypeConfirmation, req)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, "denied", claims["result"])
	assert.Equal(t, model.MobileCredentialChallengeStateDenied, env.state(ch))
}

func TestMobileCredentialDeviceShouldStepUpToMinimum(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.registerWith("john", appdevice.WithApprovalCheck(appdevice.ApprovalCheckNone))
	assert.Equal(t, appdevice.ApprovalCheckNone, d.ApprovalLevel())

	env.setApprovalCheckMinimum(true, false)

	ch := env.challenge("john", 2)

	_, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, appdevice.ApprovalCheckReauthentication, d.ApprovalLevel())

	result, err := d.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialDeviceShouldRefuseUnknownApprovalCheckMinimum(t *testing.T) {
	for _, value := range []any{"face", "", nil, 2} {
		env := newAppTestEnv(t)

		forger := &appResponseForger{next: http.DefaultTransport, claims: map[string]any{"approval_check_minimum": value}}

		d := env.registerWith("john", appdevice.WithHTTPClient(&http.Client{Transport: forger, Timeout: env.client.Timeout}))

		stored := env.storedDevice(d)

		key, err := mobile.ParseServerPrivateKey(stored.KeyAlgorithm, stored.ServerKeyID, stored.ServerPrivateKey)
		require.NoError(t, err)

		forger.key = func() *mobile.ServerPrivateKey { return key }
		forger.active = true

		_, err = d.Check()
		assert.ErrorIs(t, err, appdevice.ErrInvalidResponse, "value %v", value)
		assert.Equal(t, mobile.ApprovalCheckNone, d.ApprovalCheckMinimum)
	}
}
