// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConformanceBrowserShouldCorrectFrontChannelLogout(t *testing.T) {
	const issuer = "https://conformance.example.com/test/a/rp/"

	driver := newConformanceTestBrowser(t)

	requests := make(chan url.Values, 4)

	portal := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		query, err := url.ParseQuery(r.URL.RawQuery)
		assert.NoError(t, err)

		requests <- query
	}))

	t.Cleanup(portal.Close)

	var sid string

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		uri := strings.Replace(portal.URL, "127.0.0.1", "localhost", 1) + "/api/oidc/frontchannel-logout?iss=" + issuer + "&sid=" + sid

		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<body><script>const f = document.createElement('iframe'); f.src = %q; document.body.append(f);</script></body>`, html.EscapeString(uri))
	}))

	t.Cleanup(provider.Close)

	testCases := []struct {
		name string
		have string
	}{
		{"ShouldKeepAPlainValue", "plain"},
		{"ShouldEncodeQuotesAndParentheses", `eCxYbLGmvTpgXQwjugxT3775039465"!'(^`},
		{"ShouldEncodeAFragment", `CiZmqBXjWSInfeBuseiB4090849417{;#_|`},
		{"ShouldEncodeABackslash", `SYiYwMklIHWLmbpOOlKW5203722052 \^}(`},
		{"ShouldEncodeAnAmpersand", `gvOvsKsortBxpYOzlPbm7487932077&*;@&`},
		{"ShouldEncodeAngleBrackets", `kFxYAuTgMbJWUQuJkVtA7322438030,<# >`},
		{"ShouldEncodeAPlusSign", `lohsCqnoEqgDDtaxeDtl5874302734}/$ +`},
		{"ShouldEncodeAPercentSign", `wFOPEPusvccDQnyRPTVK1660702069{*]%#`},
		{"ShouldEncodeAnEqualsSign", `IvflQaUwjbjRjckkfmrr5031912840=,<> `},
		{"ShouldEncodeAFragmentBeforeTrailingSpaces", `IvflQaUwjbjRjckkfmrr5031912840=,#  `},
		{"ShouldKeepTrailingSpaces", `IvflQaUwjbjRjckkfmrr5031912840     `},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sid = tc.have

			stop, err := driver.correctFrontChannelLogout()
			require.NoError(t, err)

			defer stop()

			require.NoError(t, driver.page.Navigate(provider.URL))

			select {
			case query := <-requests:
				assert.Equal(t, url.Values{"iss": {issuer}, "sid": {sid}}, query)
			case <-time.After(time.Second * 10):
				require.Fail(t, "the browser did not request the front-channel logout")
			}
		})
	}
}
