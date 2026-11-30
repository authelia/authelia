// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/metrics"
)

func TestSetContentType(t *testing.T) {
	testCases := []struct {
		name     string
		fn       func(http.ResponseWriter)
		expected string
	}{
		{
			name:     "ShouldSetContentTypeApplicationJSON",
			fn:       SetContentTypeApplicationJSON,
			expected: "application/json; charset=utf-8",
		},
		{
			name:     "ShouldSetContentTypeTextPlain",
			fn:       SetContentTypeTextPlain,
			expected: "text/plain; charset=utf-8",
		},
	}

	for i := range testCases {
		t.Run(testCases[i].name, func(t *testing.T) {
			tc := testCases[i]

			w := NewResponse()

			tc.fn(w)

			require.Equal(t, tc.expected, w.Header().Get(headers.ContentType))
		})
	}
}

func TestNewAuthenticationProvider(t *testing.T) {
	testCases := []struct {
		name   string
		config schema.Configuration
	}{
		{
			name:   "ShouldReturnNilProviderWhenNoBackendConfigured",
			config: schema.Configuration{},
		},
	}

	for i := range testCases {
		t.Run(testCases[i].name, func(t *testing.T) {
			tc := testCases[i]
			provider := NewAuthenticationProvider(&tc.config, nil)
			require.Nil(t, provider)
		})
	}
}

func TestNewAuthenticationProviderFile(t *testing.T) {
	dir := t.TempDir()

	dbPath := filepath.Join(dir, "users.yml")

	require.NoError(t, os.WriteFile(dbPath, []byte("users: {}\n"), 0600))

	config := schema.Configuration{
		AuthenticationBackend: schema.AuthenticationBackend{
			File: &schema.AuthenticationBackendFile{
				Path:     dbPath,
				Password: schema.DefaultCIPasswordConfig,
			},
		},
	}

	provider := NewAuthenticationProvider(&config, nil)

	assert.NotNil(t, provider)
}

func TestNewAuthenticationProviderLDAP(t *testing.T) {
	config := schema.Configuration{
		AuthenticationBackend: schema.AuthenticationBackend{
			LDAP: &schema.AuthenticationBackendLDAP{
				Address: &schema.AddressLDAP{},
			},
		},
	}

	provider := NewAuthenticationProvider(&config, nil)

	assert.NotNil(t, provider)
}

func TestNewProvidersBasic(t *testing.T) {
	providers := NewProvidersBasic()

	assert.NotNil(t, providers.Clock)
	assert.NotNil(t, providers.Random)
	assert.Nil(t, providers.StorageProvider)
	assert.Nil(t, providers.Authorizer)
	assert.Nil(t, providers.UserProvider)
	assert.Nil(t, providers.Session)
	assert.Nil(t, providers.Notifier)
	assert.Nil(t, providers.OpenIDConnect)
	assert.Nil(t, providers.Metrics)
}

func TestNewProviders(t *testing.T) {
	testCases := []struct {
		name           string
		config         func(t *testing.T) *schema.Configuration
		expectErrs     int
		expectWarns    int
		expectNotifier bool
		expectMetrics  bool
	}{
		{
			"ShouldCreateWithMinimalConfig",
			func(t *testing.T) *schema.Configuration {
				return &schema.Configuration{}
			},
			0,
			0,
			false,
			false,
		},
		{
			"ShouldCreateWithFileNotifier",
			func(t *testing.T) *schema.Configuration {
				return &schema.Configuration{
					Notifier: schema.Notifier{
						FileSystem: &schema.NotifierFileSystem{
							Filename: filepath.Join(t.TempDir(), "notification.txt"),
						},
					},
				}
			},
			0,
			0,
			true,
			false,
		},
		{
			"ShouldCreateWithSMTPNotifier",
			func(t *testing.T) *schema.Configuration {
				return &schema.Configuration{
					Notifier: schema.Notifier{
						SMTP: &schema.NotifierSMTP{
							Address: &schema.AddressSMTP{},
						},
					},
				}
			},
			0,
			0,
			true,
			false,
		},
		{
			"ShouldCreateWithMetrics",
			func(t *testing.T) *schema.Configuration {
				return &schema.Configuration{
					Telemetry: schema.Telemetry{
						Metrics: schema.TelemetryMetrics{
							Enabled: true,
						},
					},
				}
			},
			0,
			0,
			false,
			true,
		},
		{
			"ShouldCreateWithFileAuthBackend",
			func(t *testing.T) *schema.Configuration {
				dir := t.TempDir()
				dbPath := filepath.Join(dir, "users.yml")

				require.NoError(t, os.WriteFile(dbPath, []byte("users: {}\n"), 0600))

				return &schema.Configuration{
					AuthenticationBackend: schema.AuthenticationBackend{
						File: &schema.AuthenticationBackendFile{
							Path:     dbPath,
							Password: schema.DefaultCIPasswordConfig,
						},
					},
				}
			},
			0,
			0,
			false,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := tc.config(t)

			providers, warns, errs := NewProviders(config, nil)

			assert.Len(t, errs, tc.expectErrs)
			assert.Len(t, warns, tc.expectWarns)

			assert.NotNil(t, providers.Clock)
			assert.NotNil(t, providers.Random)
			assert.NotNil(t, providers.Authorizer)
			assert.NotNil(t, providers.Regulator)

			if tc.expectNotifier {
				assert.NotNil(t, providers.Notifier)
			} else {
				assert.Nil(t, providers.Notifier)
			}

			if tc.expectMetrics {
				assert.NotNil(t, providers.Metrics)
			} else {
				assert.Nil(t, providers.Metrics)
			}
		})
	}
}

func TestNewProvidersRecoveryCodeGauges(t *testing.T) {
	testCases := []struct {
		name       string
		disable    bool
		registered bool
	}{
		{"ShouldRegisterGaugesWhenRecoveryCodesEnabled", false, true},
		{"ShouldNotRegisterGaugesWhenRecoveryCodesDisabled", true, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := &schema.Configuration{
				Storage: schema.Storage{
					EncryptionKey: "a_not_so_secure_encryption_key_for_testing",
					Local: &schema.StorageLocal{
						Path: filepath.Join(t.TempDir(), "db.sqlite3"),
					},
				},
				Telemetry: schema.Telemetry{
					Metrics: schema.TelemetryMetrics{
						Enabled: true,
					},
				},
				RecoveryCodes: schema.RecoveryCodes{
					Disable: tc.disable,
				},
			}

			providers, _, errs := NewProviders(config, nil)

			require.Len(t, errs, 0)
			require.NotNil(t, providers.StorageProvider)
			require.NotNil(t, providers.Metrics)

			t.Cleanup(func() {
				assert.NoError(t, providers.StorageProvider.Close())
			})

			require.NoError(t, providers.StorageProvider.StartupCheck())

			prom, ok := providers.Metrics.(*metrics.Prometheus)
			require.True(t, ok)

			families, err := prom.GetGatherer().Gather()
			require.NoError(t, err)

			names := make([]string, 0, len(families))

			for _, family := range families {
				names = append(names, family.GetName())
			}

			for _, name := range []string{"authelia_recovery_codes_users_with_codes", "authelia_recovery_codes_users_low", "authelia_recovery_codes_users_depleted"} {
				if tc.registered {
					assert.Contains(t, names, name)
				} else {
					assert.NotContains(t, names, name)
				}
			}
		})
	}
}

func TestFormatRequestMethod(t *testing.T) {
	testCases := []struct {
		name     string
		method   string
		expected string
	}{
		{"ShouldReturnRFC7231Method", http.MethodGet, http.MethodGet},
		{"ShouldReturnRFC7231MethodPatch", http.MethodPatch, http.MethodPatch},
		{"ShouldReturnRFC4918Method", schema.MethodPropFind, schema.MethodPropFind},
		{"ShouldReturnIANAMethod", schema.MethodQuery, schema.MethodQuery},
		{"ShouldReturnIANAMethodWithHyphen", schema.MethodVersionControl, schema.MethodVersionControl},
		{"ShouldUppercaseLowercaseMethod", "get", http.MethodGet},
		{"ShouldUppercaseMixedCaseMethod", "PropFind", schema.MethodPropFind},
		{"ShouldReturnEmptyForUnknownMethod", "FOO", ""},
		{"ShouldReturnEmptyForEmptyMethod", "", ""},
		{"ShouldReturnEmptyForMethodWithWhitespace", " GET", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, formatRequestMethod(tc.method))
		})
	}
}

func TestSetRequestCookie(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		set      string
		value    string
		expected string
	}{
		{"ShouldAppendWhenEmpty", "", "a", "1", "a=1"},
		{"ShouldPreserveQuotedValues", `q="quoted value"; other=2`, "a", "1", `q="quoted value"; other=2; a=1`},
		{"ShouldPreserveCookiesNetHTTPRejects", `bad name=1; ok=2`, "a", "1", `bad name=1; ok=2; a=1`},
		{"ShouldReplaceExisting", `a=0; ok="2"`, "a", "1", `ok="2"; a=1`},
		{"ShouldReplaceExistingWithSpacing", `ok="2" ;  a=0`, "a", "1", `ok="2"; a=1`},
		{"ShouldNotMatchPrefixedNames", `ab=0; ok=2`, "a", "1", `ab=0; ok=2; a=1`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRequest()

			if tc.have != "" {
				r.Header.Set(headers.Cookie, tc.have)
			}

			setRequestCookie(r, tc.set, tc.value)

			assert.Equal(t, tc.expected, r.Header.Get(headers.Cookie))
		})
	}
}

func TestDelRequestCookie(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		del      string
		expected string
		removed  bool
	}{
		{"ShouldRemoveHeaderWhenOnlyCookie", "a=1", "a", "", true},
		{"ShouldPreserveQuotedValues", `a=1; q="quoted value"; other=2`, "a", `q="quoted value"; other=2`, false},
		{"ShouldPreserveCookiesNetHTTPRejects", `bad name=1; a=1; ok=2`, "a", `bad name=1; ok=2`, false},
		{"ShouldNotMatchPrefixedNames", `ab=0; a=1`, "a", `ab=0`, false},
		{"ShouldIgnoreMissing", `q="x"; other=2`, "a", `q="x"; other=2`, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRequest()
			r.Header.Set(headers.Cookie, tc.have)

			delRequestCookie(r, tc.del)

			if tc.removed {
				assert.Empty(t, r.Header.Values(headers.Cookie))
			} else {
				assert.Equal(t, tc.expected, r.Header.Get(headers.Cookie))
			}
		})
	}
}

func TestParseQuery(t *testing.T) {
	testCases := []struct {
		name     string
		raw      string
		expected url.Values
	}{
		{"ShouldParseEmpty", "", url.Values{}},
		{"ShouldParseSimple", "a=1&b=2", url.Values{"a": {"1"}, "b": {"2"}}},
		{"ShouldKeepOrderOfRepeatedKeys", "a=1&a=2", url.Values{"a": {"1", "2"}}},
		{"ShouldKeepSemicolonInValue", "rd=https://x.example.com/a;b", url.Values{"rd": {"https://x.example.com/a;b"}}},
		{"ShouldKeepSemicolonInEncodedValue", "rd=https%3A%2F%2Fx.example.com%2Fa;b", url.Values{"rd": {"https://x.example.com/a;b"}}},
		{"ShouldKeepSemicolonInKey", "x=1;y=2&rd=a", url.Values{"x": {"1;y=2"}, "rd": {"a"}}},
		{"ShouldKeepInvalidEscapeLiterally", "rd=a%zzb", url.Values{"rd": {"a%zzb"}}},
		{"ShouldKeepTrailingPercentLiterally", "rd=a%", url.Values{"rd": {"a%"}}},
		{"ShouldKeepShortEscapeLiterally", "rd=a%2", url.Values{"rd": {"a%2"}}},
		{"ShouldKeepInvalidEscapeInKey", "%zz=1&rd=a", url.Values{"%zz": {"1"}, "rd": {"a"}}},
		{"ShouldDecodePlusAsSpace", "rd=a+b", url.Values{"rd": {"a b"}}},
		{"ShouldDecodeEncodedPlus", "rd=a%2Bb", url.Values{"rd": {"a+b"}}},
		{"ShouldDecodeKey", "r%64=a", url.Values{"rd": {"a"}}},
		{"ShouldParseKeyWithoutValue", "rd", url.Values{"rd": {""}}},
		{"ShouldParseKeyWithEmptyValue", "rd=", url.Values{"rd": {""}}},
		{"ShouldSkipEmptySegments", "&&rd=a&&", url.Values{"rd": {"a"}}},
		{"ShouldParseEmptyKey", "=x&rd=a", url.Values{"": {"x"}, "rd": {"a"}}},
		{"ShouldSplitOnFirstEquals", "rd=a=b", url.Values{"rd": {"a=b"}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, parseQuery(tc.raw))
		})
	}
}

func TestDeleteQueryArgShouldKeepLenientValues(t *testing.T) {
	r := &http.Request{URL: &url.URL{Path: "/api/verify", RawQuery: "x=a;b&rd=https://x.example.com/&y=%zz"}}

	deleteQueryArg(r, "rd")

	assert.Equal(t, url.Values{"x": {"a;b"}, "y": {"%zz"}}, parseQuery(r.URL.RawQuery))
}

func TestAutheliaCtxQueryArgsShouldBeLenient(t *testing.T) {
	ctx := &AutheliaCtx{Request: &http.Request{URL: &url.URL{Path: "/api/verify", RawQuery: "rd=https://x.example.com/?x=a;b&authelia_url=https://x.example.com/%zz"}}}

	assert.Equal(t, "https://x.example.com/?x=a;b", ctx.GetRequestQueryArgValue("rd"))
	assert.Equal(t, []string{"https://x.example.com/%zz"}, ctx.GetRequestQueryArgValues("authelia_url"))
	assert.Equal(t, "https://x.example.com/?x=a;b", ctx.QueryArgRedirect())
	assert.Equal(t, "https://x.example.com/%zz", ctx.QueryArgAutheliaURL())
}

func TestAutheliaCtxPostArgs(t *testing.T) {
	testCases := []struct {
		name        string
		contentType string
		body        string
		limit       int64
		expected    url.Values
		err         bool
	}{
		{"ShouldParseLeniently", "application/x-www-form-urlencoded", "a=x;y&b=%zz&c=1+2", 0, url.Values{"a": {"x;y"}, "b": {"%zz"}, "c": {"1 2"}}, false},
		{"ShouldParseWithCharset", "application/x-www-form-urlencoded; charset=utf-8", "a=1", 0, url.Values{"a": {"1"}}, false},
		{"ShouldIgnoreOtherContentType", "text/plain", "a=1", 0, url.Values{}, false},
		{"ShouldIgnoreMissingContentType", "", "a=1", 0, url.Values{}, false},
		{"ShouldReturnBodyError", "application/x-www-form-urlencoded", "a=1&b=2", 3, url.Values{}, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))

			if tc.contentType != "" {
				r.Header.Set(headers.ContentType, tc.contentType)
			}

			if tc.limit != 0 {
				r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, tc.limit)
			}

			ctx := &AutheliaCtx{Request: r}

			args, err := ctx.PostArgs()

			if tc.err {
				var e *http.MaxBytesError

				assert.ErrorAs(t, err, &e)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.expected, args)
		})
	}
}
