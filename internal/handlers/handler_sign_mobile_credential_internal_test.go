// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
)

func TestAppUserAgentSummary(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected string
	}{
		{"ShouldSummarizeFirefoxMacOS", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox on macOS"},
		{"ShouldSummarizeFirefoxLinux", "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox on Linux"},
		{"ShouldSummarizeFirefoxIOS", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15", "Firefox on iOS"},
		{"ShouldSummarizeChromeWindows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome on Windows"},
		{"ShouldSummarizeChromeAndroid", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", "Chrome on Android"},
		{"ShouldSummarizeChromeIOS", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1", "Chrome on iOS"},
		{"ShouldSummarizeChromeChromeOS", "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome on ChromeOS"},
		{"ShouldSummarizeEdgeWindows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.2903.70", "Edge on Windows"},
		{"ShouldSummarizeOperaWindows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0", "Opera on Windows"},
		{"ShouldSummarizeSafariIOS", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", "Safari on iOS"},
		{"ShouldSummarizeSafariIPadOS", "Mozilla/5.0 (iPad; CPU OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", "Safari on iPadOS"},
		{"ShouldSummarizeSafariMacOS", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", "Safari on macOS"},
		{"ShouldSummarizeUnknownBrowserWithOS", "SomeClient/1.0 (Windows NT 10.0)", "Unknown browser on Windows"},
		{"ShouldSummarizeUnknown", "curl/8.7.1", "Unknown browser"},
		{"ShouldSummarizeEmpty", "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, appUserAgentSummary(tc.have))
		})
	}
}

func TestAppSignInNonceMode(t *testing.T) {
	pictures := model.MobileCredential{NonceMode: "pictures"}
	none := model.MobileCredential{NonceMode: "none"}
	number := model.MobileCredential{NonceMode: "number"}
	legacy := model.MobileCredential{}

	testCases := []struct {
		name     string
		disable  bool
		enable   bool
		length   int
		devices  []model.MobileCredential
		expected string
	}{
		{"ShouldUsePicturesWhenEveryDeviceDoes", false, false, 2, []model.MobileCredential{pictures, pictures}, "pictures"},
		{"ShouldUseNoneWhenEveryDeviceDoes", false, true, 2, []model.MobileCredential{none, none}, "none"},
		{"ShouldUseNumberForPicturesAndNone", false, true, 2, []model.MobileCredential{pictures, none}, "number"},
		{"ShouldUseNumberWhenAnyDeviceUsesNumber", false, true, 2, []model.MobileCredential{pictures, number}, "number"},
		{"ShouldUseNumberForUnknownMode", false, false, 2, []model.MobileCredential{pictures, legacy}, "number"},
		{"ShouldUseNumberWithoutDevices", false, true, 2, nil, "number"},
		{"ShouldUseNumberWhenPicturesDisabled", true, false, 2, []model.MobileCredential{pictures}, "number"},
		{"ShouldUseNumberWhenApproveOnlyNotEnabled", false, false, 2, []model.MobileCredential{none}, "number"},
		{"ShouldUseNoneWhenPicturesDisabled", true, true, 2, []model.MobileCredential{none}, "none"},
		{"ShouldUseNumberWithoutSignInNonce", false, true, 0, []model.MobileCredential{none}, "number"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &middlewares.AutheliaCtx{Configuration: schema.Configuration{MobileCredential: schema.MobileCredential{DisablePictures: tc.disable, EnableApproveOnly: tc.enable, SignInNonceLength: tc.length}}}

			assert.Equal(t, tc.expected, appSignInNonceMode(ctx, tc.devices))
		})
	}
}

func TestAppNewCheckChallenge(t *testing.T) {
	check, err := appNewCheckChallenge(&model.MobileCredentialChallenge{NonceMode: "number", NonceLength: 0})
	require.NoError(t, err)
	assert.Equal(t, "number", check.NonceMode)
	require.NotNil(t, check.NonceLength)
	assert.Equal(t, 0, *check.NonceLength)
	assert.Nil(t, check.Pictures)

	check, err = appNewCheckChallenge(&model.MobileCredentialChallenge{NonceLength: 4})
	require.NoError(t, err)
	assert.Equal(t, "number", check.NonceMode)
	require.NotNil(t, check.NonceLength)
	assert.Equal(t, 4, *check.NonceLength)

	check, err = appNewCheckChallenge(&model.MobileCredentialChallenge{NonceMode: "pictures", NonceLength: 6, Pictures: sql.NullString{String: "63,7,91,0,42,13,77,21,99,34,55,88", Valid: true}})
	require.NoError(t, err)
	assert.Equal(t, "pictures", check.NonceMode)
	assert.Nil(t, check.NonceLength)
	assert.Equal(t, []int{63, 7, 91, 0, 42, 13, 77, 21, 99, 34, 55, 88}, check.Pictures)

	check, err = appNewCheckChallenge(&model.MobileCredentialChallenge{NonceMode: "none"})
	require.NoError(t, err)
	assert.Equal(t, "none", check.NonceMode)
	assert.Nil(t, check.NonceLength)
	assert.Nil(t, check.Pictures)

	_, err = appNewCheckChallenge(&model.MobileCredentialChallenge{NonceMode: "pictures", Pictures: sql.NullString{String: "1,2,3", Valid: true}})
	assert.EqualError(t, err, "pictures must have 12 values but had 3")
}

func TestAppNewChallengePOSTResponse(t *testing.T) {
	response, err := appNewChallengePOSTResponse(model.MobileCredentialChallenge{NonceMode: "number", Number: "42", NonceLength: 2, ExpiresAt: time.Unix(100, 0)})
	require.NoError(t, err)
	assert.Equal(t, appChallengePOSTResponse{NonceMode: "number", Number: "42", NonceLength: 2, ExpiresAt: 100}, response)

	response, err = appNewChallengePOSTResponse(model.MobileCredentialChallenge{NonceMode: "pictures", Number: "071342", NonceLength: 6, ExpiresAt: time.Unix(100, 0), Pictures: sql.NullString{String: "63,7,91,0,42,13,77,21,99,34,55,88", Valid: true}})
	require.NoError(t, err)
	assert.Equal(t, appChallengePOSTResponse{NonceMode: "pictures", Pictures: []int{7, 13, 42}, ExpiresAt: 100}, response)

	response, err = appNewChallengePOSTResponse(model.MobileCredentialChallenge{NonceMode: "none", ExpiresAt: time.Unix(100, 0)})
	require.NoError(t, err)
	assert.Equal(t, appChallengePOSTResponse{NonceMode: "none", ExpiresAt: 100}, response)

	_, err = appNewChallengePOSTResponse(model.MobileCredentialChallenge{NonceMode: "pictures", Number: "0713"})
	assert.EqualError(t, err, "the challenge has an invalid picture nonce")
}
