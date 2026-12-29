// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oauthelia2 "authelia.com/provider/oauth2"
)

func TestSigningAlgEdwardsPair(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected string
		ok       bool
	}{
		{name: "ShouldPairEd25519WithEdDSA", have: SigningAlgEd25519, expected: SigningAlgEdDSA, ok: true},
		{name: "ShouldPairEdDSAWithEd25519", have: SigningAlgEdDSA, expected: SigningAlgEd25519, ok: true},
		{name: "ShouldNotPairRS256", have: SigningAlgRSAUsingSHA256, expected: "", ok: false},
		{name: "ShouldNotPairMLDSA44", have: SigningAlgMLDSA44, expected: "", ok: false},
		{name: "ShouldNotPairNone", have: SigningAlgNone, expected: "", ok: false},
		{name: "ShouldNotPairEmpty", have: "", expected: "", ok: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			paired, ok := SigningAlgEdwardsPair(tc.have)

			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.expected, paired)
		})
	}
}

func TestSortedSigningAlgs(t *testing.T) {
	testCases := []struct {
		name     string
		have     SortedSigningAlgs
		expected SortedSigningAlgs
	}{
		{
			"ShouldSortRSABeforeECDSA",
			SortedSigningAlgs{SigningAlgECDSAUsingP256AndSHA256, SigningAlgRSAUsingSHA256},
			SortedSigningAlgs{SigningAlgRSAUsingSHA256, SigningAlgECDSAUsingP256AndSHA256},
		},
		{
			"ShouldSortHMACBeforeRSA",
			SortedSigningAlgs{SigningAlgRSAUsingSHA256, SigningAlgHMACUsingSHA256},
			SortedSigningAlgs{SigningAlgHMACUsingSHA256, SigningAlgRSAUsingSHA256},
		},
		{
			"ShouldSortNoneLast",
			SortedSigningAlgs{SigningAlgNone, SigningAlgRSAUsingSHA256, SigningAlgHMACUsingSHA256},
			SortedSigningAlgs{SigningAlgHMACUsingSHA256, SigningAlgRSAUsingSHA256, SigningAlgNone},
		},
		{
			"ShouldHandleAlreadySorted",
			SortedSigningAlgs{SigningAlgHMACUsingSHA256, SigningAlgRSAUsingSHA256},
			SortedSigningAlgs{SigningAlgHMACUsingSHA256, SigningAlgRSAUsingSHA256},
		},
		{
			"ShouldHandleSingleElement",
			SortedSigningAlgs{SigningAlgRSAUsingSHA256},
			SortedSigningAlgs{SigningAlgRSAUsingSHA256},
		},
		{
			"ShouldHandleEmpty",
			SortedSigningAlgs{},
			SortedSigningAlgs{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sort.Sort(tc.have)

			assert.Equal(t, tc.expected, tc.have)
		})
	}
}

func TestIsSigningAlgLess(t *testing.T) {
	testCases := []struct {
		name     string
		i        string
		j        string
		expected bool
	}{
		{"ShouldReturnFalseForEqual", SigningAlgRSAUsingSHA256, SigningAlgRSAUsingSHA256, false},
		{"ShouldReturnFalseRSABeforeHMAC", SigningAlgRSAUsingSHA256, SigningAlgHMACUsingSHA256, false},
		{"ShouldReturnTrueHMACBeforeNone", SigningAlgHMACUsingSHA256, SigningAlgNone, true},
		{"ShouldReturnTrueHMACBeforeRSA", SigningAlgHMACUsingSHA256, SigningAlgRSAUsingSHA512, true},
		{"ShouldReturnTrueHMACBeforeRSAPSS", SigningAlgHMACUsingSHA256, SigningAlgRSAPSSUsingSHA256, true},
		{"ShouldReturnTrueHMACBeforeECDSA", SigningAlgHMACUsingSHA256, SigningAlgECDSAUsingP521AndSHA512, true},
		{"ShouldReturnTrueRSABeforeECDSA", SigningAlgRSAUsingSHA256, SigningAlgECDSAUsingP521AndSHA512, true},
		{"ShouldReturnTrueECDSABeforeUnknown", SigningAlgECDSAUsingP521AndSHA512, "JS121", true},
		{"ShouldReturnFalseUnknownBeforeECDSA", "JS121", SigningAlgECDSAUsingP521AndSHA512, false},
		{"ShouldReturnFalseUnknownPair", "JS121", "TS512", false},
		{"ShouldReturnFalseNoneBeforeRSA", SigningAlgNone, SigningAlgRSAUsingSHA256, false},
		{"ShouldReturnFalseNoneBeforeHMAC", SigningAlgNone, SigningAlgHMACUsingSHA256, false},
		{"ShouldReturnFalseNoneBeforeECDSA", SigningAlgNone, SigningAlgECDSAUsingP256AndSHA256, false},
		{"ShouldReturnFalseRSAPSSBeforeRSA", SigningAlgRSAPSSUsingSHA256, SigningAlgRSAUsingSHA256, false},
		{"ShouldReturnFalseRSAPSSBeforeECDSA", SigningAlgRSAPSSUsingSHA256, SigningAlgECDSAUsingP256AndSHA256, false},
		{"ShouldReturnTrueRSABeforeRSAPSS", SigningAlgRSAUsingSHA256, SigningAlgRSAPSSUsingSHA256, true},
		{"ShouldReturnTrueECDSABeforeRSAPSS", SigningAlgECDSAUsingP256AndSHA256, SigningAlgRSAPSSUsingSHA256, true},
		{"ShouldReturnTrueSamePrefixLexicographic", SigningAlgRSAUsingSHA256, SigningAlgRSAUsingSHA512, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, isSigningAlgLess(tc.i, tc.j))
		})
	}
}

func TestToStringSlice(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		expected []string
	}{
		{
			"ShouldParseStringSlice",
			[]string{"abc", "123"},
			[]string{"abc", "123"},
		},
		{
			"ShouldParseAnySlice",
			[]any{"abc", "123"},
			[]string{"abc", "123"},
		},
		{
			"ShouldParseAnySlice",
			"abc",
			[]string{"abc"},
		},
		{
			"ShouldParseNil",
			nil,
			nil,
		},
		{
			"ShouldParseInt",
			5,
			nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, toStringSlice(tc.have))
		})
	}
}

func TestToTime(t *testing.T) {
	testCases := []struct {
		name     string
		have     any
		def      time.Time
		expected time.Time
	}{
		{
			"ShouldParseFloat64",
			float64(123),
			time.Unix(0, 0).UTC(),
			time.Unix(123, 0).UTC(),
		},
		{
			"ShouldParseInt64",
			int64(123),
			time.Unix(0, 0).UTC(),
			time.Unix(123, 0).UTC(),
		},
		{
			"ShouldParseInt",
			123,
			time.Unix(0, 0).UTC(),
			time.Unix(123, 0).UTC(),
		},
		{
			"ShouldParseTime",
			time.Unix(1235, 0).UTC(),
			time.Unix(0, 0).UTC(),
			time.Unix(1235, 0).UTC(),
		},
		{
			"ShouldReturnDefault",
			"abc",
			time.Unix(0, 0).UTC(),
			time.Unix(0, 0).UTC(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, toTime(tc.have, tc.def))
		})
	}
}

func TestGetSectorIdentifierURICache(t *testing.T) {
	testCases := []struct {
		name         string
		setup        func(t *testing.T) (*url.URL, *http.Client, map[string][]string)
		expected     []string
		err          string
		expectCached bool
	}{
		{
			"ShouldReturnFromCache",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				u, _ := url.Parse("https://example.com/sector")

				cache := map[string][]string{
					u.String(): {"https://app.example.com/callback"},
				}

				return u, nil, cache
			},
			[]string{"https://app.example.com/callback"},
			"",
			false,
		},
		{
			"ShouldFetchFromServer",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode([]string{"https://app.example.com/callback"})
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string][]string{}
			},
			[]string{"https://app.example.com/callback"},
			"",
			true,
		},
		{
			"ShouldPopulateCache",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode([]string{"https://app.example.com/cb1", "https://app.example.com/cb2"})
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string][]string{}
			},
			[]string{"https://app.example.com/cb1", "https://app.example.com/cb2"},
			"",
			true,
		},
		{
			"ShouldErrOnServerFailure",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				u, _ := url.Parse("https://127.0.0.1:1/sector")

				return u, &http.Client{Timeout: 50 * time.Millisecond}, nil
			},
			nil,
			"error occurred making request",
			false,
		},
		{
			"ShouldErrOnInvalidJSON",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = w.Write([]byte("not json"))
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), nil
			},
			nil,
			"error occurred decoding request",
			false,
		},
		{
			"ShouldErrOnTrailingData",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = w.Write([]byte(`["https://app.example.com/callback"]["https://other.example.com/callback"]`))
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), nil
			},
			nil,
			"error occurred decoding request",
			false,
		},
		{
			"ShouldFetchWithNilCache",
			func(t *testing.T) (*url.URL, *http.Client, map[string][]string) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode([]string{"https://app.example.com/callback"})
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), nil
			},
			[]string{"https://app.example.com/callback"},
			"",
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sectorURI, client, cache := tc.setup(t)

			ctx := &testClientContext{client: client}

			result, err := getSectorIdentifierURICache(ctx, cache, sectorURI)

			if tc.err != "" {
				assert.ErrorContains(t, err, tc.err)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.expected, result)
			}

			if tc.expectCached && cache != nil {
				cached, ok := cache[sectorURI.String()]

				assert.True(t, ok)
				assert.Equal(t, tc.expected, cached)
			}
		})
	}
}

func TestValidateSectorIdentifierURI(t *testing.T) {
	sectorURI, _ := url.Parse("https://example.com/sector")

	testCases := []struct {
		name         string
		cache        map[string][]string
		redirectURIs []string
		err          string
	}{
		{
			"ShouldSucceedAllRedirectURIsMatch",
			map[string][]string{
				sectorURI.String(): {"https://app.example.com/callback"},
			},
			[]string{"https://app.example.com/callback"},
			"",
		},
		{
			"ShouldSucceedMultipleRedirectURIsAllMatch",
			map[string][]string{
				sectorURI.String(): {"https://app.example.com/cb1", "https://app.example.com/cb2"},
			},
			[]string{"https://app.example.com/cb1", "https://app.example.com/cb2"},
			"",
		},
		{
			"ShouldSucceedNoRedirectURIs",
			map[string][]string{
				sectorURI.String(): {"https://app.example.com/callback"},
			},
			nil,
			"",
		},
		{
			"ShouldErrSingleRedirectURIMismatch",
			map[string][]string{
				sectorURI.String(): {"https://other.example.com/callback"},
			},
			[]string{"https://app.example.com/callback"},
			"error checking redirect_uri 'https://app.example.com/callback' against ''https://other.example.com/callback''",
		},
		{
			"ShouldErrMultipleRedirectURIsMismatch",
			map[string][]string{
				sectorURI.String(): {"https://other.example.com/callback"},
			},
			[]string{"https://app.example.com/cb1", "https://app.example.com/cb2"},
			"error checking redirect_uris ''https://app.example.com/cb1' and 'https://app.example.com/cb2'' against ''https://other.example.com/callback''",
		},
		{
			"ShouldErrPartialMismatch",
			map[string][]string{
				sectorURI.String(): {"https://app.example.com/cb1"},
			},
			[]string{"https://app.example.com/cb1", "https://app.example.com/cb2"},
			"error checking redirect_uri 'https://app.example.com/cb2' against ''https://app.example.com/cb1''",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &testClientContext{}

			err := ValidateSectorIdentifierURI(ctx, tc.cache, sectorURI, tc.redirectURIs)

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestFloat64Match(t *testing.T) {
	testCases := []struct {
		name     string
		expected float64
		value    any
		values   []any
		result   bool
	}{
		{
			"ShouldMatchFloat64Value",
			1.0,
			float64(1.0),
			nil,
			true,
		},
		{
			"ShouldMatchInt64Value",
			5.0,
			int64(5),
			nil,
			true,
		},
		{
			"ShouldNotMatchDifferentValue",
			1.0,
			float64(2.0),
			nil,
			false,
		},
		{
			"ShouldMatchInValues",
			3.0,
			nil,
			[]any{float64(1.0), float64(3.0)},
			true,
		},
		{
			"ShouldNotMatchInValuesWhenAbsent",
			5.0,
			nil,
			[]any{float64(1.0), float64(3.0)},
			false,
		},
		{
			"ShouldReturnFalseForNilValueAndEmptyValues",
			1.0,
			nil,
			nil,
			false,
		},
		{
			"ShouldReturnFalseForNonNumericValue",
			1.0,
			"not a number",
			nil,
			false,
		},
		{
			"ShouldReturnFalseForNonNumericValues",
			1.0,
			nil,
			[]any{"not a number"},
			false,
		},
		{
			"ShouldPreferValueOverValues",
			1.0,
			float64(1.0),
			[]any{float64(2.0)},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.result, float64Match(tc.expected, tc.value, tc.values))
		})
	}
}

func TestAudienceMatchesGrantedAudienceOrResource(t *testing.T) {
	testCases := []struct {
		name      string
		audience  oauthelia2.Arguments
		resource  oauthelia2.Arguments
		requested []string
		expected  bool
	}{
		{
			"ShouldMatchExactGrantedAudience",
			oauthelia2.Arguments{"https://app.example.com"},
			nil,
			[]string{"https://app.example.com"},
			true,
		},
		{
			"ShouldMatchExactGrantedAudienceWithPath",
			oauthelia2.Arguments{"https://app.example.com/api"},
			nil,
			[]string{"https://app.example.com/api"},
			true,
		},
		{
			"ShouldNotMatchGrantedAudienceByPrefix",
			oauthelia2.Arguments{"https://app.example.com"},
			nil,
			[]string{"https://app.example.com/api"},
			false,
		},
		{
			"ShouldMatchGrantedResourceExact",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api"},
			[]string{"https://app.example.com/api"},
			true,
		},
		{
			"ShouldMatchGrantedResourceByPathPrefix",
			nil,
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://app.example.com/api/v1/users"},
			true,
		},
		{
			"ShouldMatchGrantedResourceByPathPrefixWithTrailingSlash",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api/"},
			[]string{"https://app.example.com/api/v1"},
			true,
		},
		{
			"ShouldMatchGrantedResourceWithTrailingSlashAgainstBarePath",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api/"},
			[]string{"https://app.example.com/api"},
			true,
		},
		{
			"ShouldNotMatchGrantedResourceOnPartialSegment",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api"},
			[]string{"https://app.example.com/apiv2"},
			false,
		},
		{
			"ShouldNotMatchGrantedResourceParentPath",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api"},
			[]string{"https://app.example.com/"},
			false,
		},
		{
			"ShouldNotMatchGrantedResourceDifferentHost",
			nil,
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://other.example.com/api"},
			false,
		},
		{
			"ShouldNotMatchGrantedResourceDifferentScheme",
			nil,
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"http://app.example.com/api"},
			false,
		},
		{
			"ShouldNotMatchGrantedResourceDifferentPort",
			nil,
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://app.example.com:8443/api"},
			false,
		},
		{
			"ShouldMatchGrantedResourceWhenGrantedAudienceDoesNot",
			oauthelia2.Arguments{"https://other.example.com"},
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://app.example.com/api"},
			true,
		},
		{
			"ShouldMatchAnyOfMultipleGrantedResources",
			nil,
			oauthelia2.Arguments{"https://other.example.com", "https://app.example.com/api"},
			[]string{"https://app.example.com/api/v1"},
			true,
		},
		{
			"ShouldNotMatchWhenOnlySomeRequestedAudiencesMatch",
			nil,
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://app.example.com/api", "https://other.example.com/api"},
			false,
		},
		{
			"ShouldNotMatchWithoutGrants",
			nil,
			nil,
			[]string{"https://app.example.com"},
			false,
		},
		{
			"ShouldMatchEmptyRequestedAudience",
			nil,
			nil,
			nil,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, AudienceMatchesGrantedAudienceOrResource(oauthelia2.DefaultAudienceStrategy, tc.audience, oauthelia2.DefaultResourceStrategy, tc.resource, tc.requested))
		})
	}
}

func TestAudienceMatchesGrantedAudienceOrResourceExactStrategies(t *testing.T) {
	testCases := []struct {
		name      string
		audience  oauthelia2.Arguments
		resource  oauthelia2.Arguments
		requested []string
		expected  bool
	}{
		{
			"ShouldMatchExactGrantedAudience",
			oauthelia2.Arguments{"https://app.example.com/api"},
			nil,
			[]string{"https://app.example.com/api"},
			true,
		},
		{
			"ShouldNotMatchPrefixWithExactAudienceStrategy",
			oauthelia2.Arguments{"https://app.example.com"},
			nil,
			[]string{"https://app.example.com/api"},
			false,
		},
		{
			"ShouldStillMatchPrefixViaResourceStrategy",
			oauthelia2.Arguments{"https://app.example.com"},
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://app.example.com/api"},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, AudienceMatchesGrantedAudienceOrResource(oauthelia2.ExactAudienceStrategy, tc.audience, oauthelia2.DefaultResourceStrategy, tc.resource, tc.requested))
		})
	}
}

func TestAudienceMatchesRequester(t *testing.T) {
	testCases := []struct {
		name      string
		audience  oauthelia2.Arguments
		resource  oauthelia2.Arguments
		requested []string
		expected  bool
	}{
		{
			"ShouldMatchGrantedAudience",
			oauthelia2.Arguments{"https://app.example.com"},
			nil,
			[]string{"https://app.example.com"},
			true,
		},
		{
			"ShouldMatchGrantedResourceByPathPrefix",
			nil,
			oauthelia2.Arguments{"https://app.example.com"},
			[]string{"https://app.example.com/api/v1"},
			true,
		},
		{
			"ShouldMatchGrantedResourceExact",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api"},
			[]string{"https://app.example.com/api"},
			true,
		},
		{
			"ShouldNotMatchGrantedResourceSibling",
			nil,
			oauthelia2.Arguments{"https://app.example.com/api"},
			[]string{"https://app.example.com/admin"},
			false,
		},
		{
			"ShouldNotMatchWithoutGrants",
			nil,
			nil,
			[]string{"https://app.example.com"},
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			requester := &oauthelia2.AccessRequest{
				Request: oauthelia2.Request{
					GrantedAudience: tc.audience,
					GrantedResource: tc.resource,
				},
			}

			assert.Equal(t, tc.expected, AudienceMatchesRequester(oauthelia2.DefaultAudienceStrategy, oauthelia2.DefaultResourceStrategy, requester, tc.requested))
		})
	}
}

type testClientContext struct {
	context.Context
	client *http.Client
}

func (c *testClientContext) GetHTTPClient() *http.Client {
	return c.client
}

func TestValidateLogoURIIsImage(t *testing.T) {
	pngBody := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0}

	testCases := []struct {
		name        string
		setup       func(t *testing.T) (*url.URL, *http.Client, map[string]error)
		errContains string
		expectCache bool
	}{
		{
			"ShouldAcceptImageContentType",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "image/png")
					_, _ = w.Write(pngBody)
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string]error{}
			},
			"",
			true,
		},
		{
			"ShouldAcceptSniffedImageWhenContentTypeWrong",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/octet-stream")
					_, _ = w.Write(pngBody)
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string]error{}
			},
			"",
			true,
		},
		{
			"ShouldRejectHTMLContentType",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/html")
					_, _ = w.Write([]byte("<html></html>"))
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string]error{}
			},
			"response Content-Type was 'text/html' which is not an image",
			true,
		},
		{
			"ShouldRejectNon2xxStatus",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusNotFound)
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string]error{}
			},
			"response status code was '404'",
			true,
		},
		{
			"ShouldRejectMissingContentTypeWithNonImageBody",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header()["Content-Type"] = nil
					_, _ = w.Write([]byte("not an image"))
				}))

				t.Cleanup(srv.Close)

				u, _ := url.Parse(srv.URL)

				return u, srv.Client(), map[string]error{}
			},
			"response did not include a Content-Type header and the response body was not recognized as an image",
			true,
		},
		{
			"ShouldErrOnInvalidRequestURL",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				return &url.URL{Scheme: "https", Host: "invalid host", Path: "/logo.png"}, &http.Client{}, map[string]error{}
			},
			"error occurred building request to 'https://invalid%20host/logo.png'",
			true,
		},
		{
			"ShouldReturnCachedResult",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				u, _ := url.Parse("https://example.com/logo.png")

				return u, &http.Client{}, map[string]error{u.String(): nil}
			},
			"",
			true,
		},
		{
			"ShouldReturnCachedError",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				u, _ := url.Parse("https://example.com/logo.png")

				return u, &http.Client{}, map[string]error{u.String(): fmt.Errorf("response status code was '500'")}
			},
			"response status code was '500'",
			true,
		},
		{
			"ShouldErrOnNetworkFailure",
			func(t *testing.T) (*url.URL, *http.Client, map[string]error) {
				u, _ := url.Parse("https://127.0.0.1:1/logo.png")

				return u, &http.Client{Timeout: 50 * time.Millisecond}, map[string]error{}
			},
			"error occurred making request",
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logoURI, client, cache := tc.setup(t)

			ctx := &testClientContext{Context: context.Background(), client: client}

			err := ValidateLogoURIIsImage(ctx, cache, logoURI)

			if tc.errContains != "" {
				assert.ErrorContains(t, err, tc.errContains)
			} else {
				assert.NoError(t, err)
			}

			if tc.expectCache && cache != nil {
				cached, ok := cache[logoURI.String()]
				assert.True(t, ok)

				if tc.errContains == "" {
					assert.NoError(t, cached)
				} else {
					assert.ErrorContains(t, cached, tc.errContains)
				}
			}
		})
	}
}
