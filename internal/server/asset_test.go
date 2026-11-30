// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"embed"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"testing"

	"github.com/klauspost/compress/gzip"
	brotli "github.com/molecule-man/go-brrr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestGenerateEtag(t *testing.T) {
	testCases := []struct {
		name      string
		payloadA  []byte
		payloadB  []byte
		wantEqual bool
	}{
		{
			name:      "ShouldReturnSameEtagForSamePayload",
			payloadA:  []byte("hello world"),
			payloadB:  []byte("hello world"),
			wantEqual: true,
		},
		{
			name:      "ShouldReturnDifferentEtagForDifferentPayload",
			payloadA:  []byte("hello world"),
			payloadB:  []byte("HELLO WORLD"),
			wantEqual: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			etagA := generateEtag(tc.payloadA)
			etagB := generateEtag(tc.payloadB)

			if tc.wantEqual {
				assert.Equal(t, etagA, etagB, "etags should be equal for identical payloads")
			} else {
				assert.NotEqual(t, etagA, etagB, "etags should differ for different payloads")
			}

			assert.Len(t, etagA, 42, "etag should be a quoted 40 character sha1 hex digest")
			assert.Regexp(t, `^"[0-9a-f]{40}"$`, string(etagA), "etag should be a quoted opaque string")
		})
	}
}

func TestGetEmbedETags(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{
			name: "ShouldComputeETagsForEmbeddedLocalesRecursively",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			etags := map[string][]byte{}

			getEmbedETags(locales, "locales", etags)

			assert.Greater(t, len(etags), 0, "expected at least one embedded locale file to have an etag")

			for p, etag := range etags {
				data, err := locales.ReadFile(p)
				assert.NoError(t, err, "should be able to read embedded file %s", p)
				assert.Equal(t, generateEtag(data), etag, "etag for %s should match generateEtag(data)", p)

				break
			}
		})
	}
}

func TestHFSHandleErr(t *testing.T) {
	testCases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{
			name:       "ShouldSet404ForNotExist",
			err:        fs.ErrNotExist,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "ShouldSet403ForPermission",
			err:        fs.ErrPermission,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "ShouldSet500ForOtherErrors",
			err:        errors.New("some other error"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := middlewares.NewResponse()

			hfsHandleErr(w, tc.err)

			assert.Equal(t, tc.wantStatus, w.StatusCode())
		})
	}
}

func TestNewPublicHTMLEmbeddedHandler(t *testing.T) {
	handler := newPublicHTMLEmbeddedHandler()

	require.NotNil(t, handler)

	testCases := []struct {
		name               string
		path               string
		method             string
		expectedStatusCode int
	}{
		{"ShouldServeExistingFile", "/api/openapi.yml", http.MethodGet, http.StatusOK},
		{"ShouldServeIndexHTML", "/api/index.html", http.MethodGet, http.StatusOK},
		{"ShouldReturn404ForMissing", "/nonexistent.file", http.MethodGet, http.StatusNotFound},
		{"ShouldHandleHEADRequest", "/api/openapi.yml", http.MethodHead, http.StatusOK},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w, r := newAssetRequest(tc.method, tc.path, "")

			handler.ServeHTTP(w, r)

			assert.Equal(t, tc.expectedStatusCode, w.StatusCode())
		})
	}
}

func TestNewPublicHTMLEmbeddedHandlerETagCaching(t *testing.T) {
	handler := newPublicHTMLEmbeddedHandler()

	testCases := []struct {
		name               string
		path               string
		sendETag           bool
		expectedStatusCode int
	}{
		{"ShouldReturn200WithoutETag", "/api/openapi.yml", false, http.StatusOK},
		{"ShouldReturn304WithMatchingETag", "/api/openapi.yml", true, http.StatusNotModified},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w1, r1 := newAssetRequest(http.MethodGet, tc.path, "")

			handler.ServeHTTP(w1, r1)

			etag := w1.Header().Get("ETag")

			if tc.sendETag && len(etag) > 0 {
				w2, r2 := newAssetRequest(http.MethodGet, tc.path, "")

				r2.Header.Set("If-None-Match", etag)

				handler.ServeHTTP(w2, r2)

				assert.Equal(t, tc.expectedStatusCode, w2.StatusCode())
			} else {
				assert.Equal(t, tc.expectedStatusCode, w1.StatusCode())
			}
		})
	}
}

func TestNewLocalesPathResolver(t *testing.T) {
	resolver, err := newLocalesPathResolver()

	require.NoError(t, err)
	require.NotNil(t, resolver)

	testCases := []struct {
		name              string
		language          string
		namespace         string
		variant           string
		expectedSupported bool
		expectedAsset     string
		expectedEmbedded  bool
	}{
		{
			"ShouldResolveEnglishPortal",
			"en",
			"portal",
			"",
			true,
			"locales/en/portal.json",
			true,
		},
		{
			"ShouldResolveGermanWithVariant",
			"de",
			"portal",
			"DE",
			true,
			"locales/de-DE/portal.json",
			true,
		},
		{
			"ShouldResolveFrenchWithVariant",
			"fr",
			"portal",
			"FR",
			true,
			"locales/fr-FR/portal.json",
			true,
		},
		{
			"ShouldResolveChineseAlias",
			"zh",
			"portal",
			"",
			true,
			"locales/zh-CN/portal.json",
			true,
		},
		{
			"ShouldResolveCzechAlias",
			"cs",
			"portal",
			"",
			true,
			"locales/cs-CZ/portal.json",
			true,
		},
		{
			"ShouldResolveJapaneseAlias",
			"ja",
			"portal",
			"",
			true,
			"locales/ja-JP/portal.json",
			true,
		},
		{
			"ShouldReturnUnsupportedForUnknownLanguage",
			"xx",
			"portal",
			"",
			false,
			"",
			false,
		},
		{
			"ShouldResolveSpanishWithVariant",
			"es",
			"portal",
			"ES",
			true,
			"locales/es-ES/portal.json",
			true,
		},
		{
			"ShouldResolveWithDifferentNamespace",
			"en",
			"common",
			"",
			true,
			"locales/en/common.json",
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.SetRouteParams("language", tc.language, "namespace", tc.namespace, "variant", tc.variant)

			supported, asset, embedded := resolver(mock.Ctx)

			assert.Equal(t, tc.expectedSupported, supported)
			assert.Equal(t, tc.expectedAsset, asset)
			assert.Equal(t, tc.expectedEmbedded, embedded)
		})
	}
}

func TestNewLocalesEmbeddedHandler(t *testing.T) {
	handler, err := newLocalesEmbeddedHandler()

	require.NoError(t, err)
	require.NotNil(t, handler)

	testCases := []struct {
		name               string
		language           string
		namespace          string
		variant            string
		method             string
		ifNoneMatch        string
		expectedStatusCode int
		expectJSON         bool
	}{
		{
			"ShouldServeEnglishPortal",
			"en",
			"portal",
			"",
			http.MethodGet,
			"",
			http.StatusOK,
			true,
		},
		{
			"ShouldServeGermanPortalWithVariant",
			"de",
			"portal",
			"DE",
			http.MethodGet,
			"",
			http.StatusOK,
			true,
		},
		{
			"ShouldReturn404ForUnsupportedLanguage",
			"xx",
			"portal",
			"",
			http.MethodGet,
			"",
			http.StatusNotFound,
			false,
		},
		{
			"ShouldHandleHEADRequest",
			"en",
			"portal",
			"",
			http.MethodHead,
			"",
			http.StatusOK,
			false,
		},
		{
			"ShouldServeChineseAlias",
			"zh",
			"portal",
			"",
			http.MethodGet,
			"",
			http.StatusOK,
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.SetRequestMethod(tc.method)
			mock.SetRouteParams("language", tc.language, "namespace", tc.namespace, "variant", tc.variant)

			handler(mock.Ctx)

			assert.Equal(t, tc.expectedStatusCode, mock.Ctx.Response.StatusCode())

			if tc.expectJSON {
				assert.Contains(t, mock.Ctx.Response.Header().Get(headers.ContentType), "application/json")
			}
		})
	}
}

func TestNewLocalesEmbeddedHandlerETagCaching(t *testing.T) {
	handler, err := newLocalesEmbeddedHandler()

	require.NoError(t, err)

	testCases := []struct {
		name               string
		expectedStatusCode int
	}{
		{"ShouldReturn304WithMatchingETag", http.StatusNotModified},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock1 := mocks.NewMockAutheliaCtx(t)
			defer mock1.Close()

			mock1.SetRouteParams("language", "en", "namespace", "portal")

			handler(mock1.Ctx)

			etag := mock1.Ctx.Response.Header().Get("ETag")
			require.NotEmpty(t, etag)

			mock2 := mocks.NewMockAutheliaCtx(t)
			defer mock2.Close()

			mock2.SetRouteParams("language", "en", "namespace", "portal")
			mock2.Ctx.Request.Header.Set("If-None-Match", etag)

			handler(mock2.Ctx)

			assert.Equal(t, tc.expectedStatusCode, mock2.Ctx.Response.StatusCode())
		})
	}
}

func TestNewLocalesListHandler(t *testing.T) {
	handler, err := newLocalesListHandler()

	require.NoError(t, err)
	require.NotNil(t, handler)

	testCases := []struct {
		name               string
		method             string
		ifNoneMatch        string
		expectedStatusCode int
		expectJSON         bool
	}{
		{
			"ShouldReturnLocaleList",
			http.MethodGet,
			"",
			http.StatusOK,
			true,
		},
		{
			"ShouldHandleHEADRequest",
			http.MethodHead,
			"",
			http.StatusOK,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock := mocks.NewMockAutheliaCtx(t)
			defer mock.Close()

			mock.SetRequestMethod(tc.method)

			handler(mock.Ctx)

			assert.Equal(t, tc.expectedStatusCode, mock.Ctx.Response.StatusCode())

			if tc.expectJSON {
				assert.Contains(t, mock.Ctx.Response.Header().Get(headers.ContentType), "application/json")
			}

			etag := mock.Ctx.Response.Header().Get("ETag")
			assert.NotEmpty(t, etag)
		})
	}
}

func TestNewLocalesListHandlerETagCaching(t *testing.T) {
	handler, err := newLocalesListHandler()

	require.NoError(t, err)

	testCases := []struct {
		name               string
		expectedStatusCode int
	}{
		{"ShouldReturn304WithMatchingETag", http.StatusNotModified},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mock1 := mocks.NewMockAutheliaCtx(t)
			defer mock1.Close()

			handler(mock1.Ctx)

			etag := mock1.Ctx.Response.Header().Get("ETag")
			require.NotEmpty(t, etag)

			mock2 := mocks.NewMockAutheliaCtx(t)
			defer mock2.Close()

			mock2.Ctx.Request.Header.Set("If-None-Match", etag)

			handler(mock2.Ctx)

			assert.Equal(t, tc.expectedStatusCode, mock2.Ctx.Response.StatusCode())
		})
	}
}

func TestGetEmbedCompressed(t *testing.T) {
	const asset = "locales/en/portal.json"

	identity, err := locales.ReadFile(asset)
	require.NoError(t, err)

	variants, ok := getEmbedCompressed(locales, "locales")[asset]

	require.True(t, ok)
	require.Len(t, variants, 2)

	assert.Equal(t, encodingBrotli, variants[0].encoding)
	assert.Equal(t, encodingGzip, variants[1].encoding)
	assert.NotEqual(t, variants[0].etag, variants[1].etag)

	for _, variant := range variants {
		assert.Less(t, len(variant.data), len(identity))
		assert.Equal(t, identity, decompressAsset(t, variant.encoding, variant.data))
		assert.Equal(t, generateEtag(variant.data), variant.etag)
		assert.NotEqual(t, generateEtag(identity), variant.etag)
	}
}

func TestGetEmbedCompressedShouldOnlyIncludeCompressibleAssets(t *testing.T) {
	testCases := []struct {
		name    string
		embedFS embed.FS
		root    string
	}{
		{"ShouldOnlyCompressPublicHTML", assets, assetsRoot},
		{"ShouldOnlyCompressLocales", locales, "locales"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for p, variants := range getEmbedCompressed(tc.embedFS, tc.root) {
				assert.Contains(t, extsCompressible, path.Ext(p))
				assert.NotContains(t, templates.AssetPathsTemplated, p)

				identity, err := tc.embedFS.ReadFile(p)
				require.NoError(t, err)

				assert.GreaterOrEqual(t, len(identity), compressionMinSize)

				for _, variant := range variants {
					assert.Less(t, len(variant.data), len(identity))
					assert.Equal(t, identity, decompressAsset(t, variant.encoding, variant.data))
				}
			}
		})
	}
}

// The repository holds placeholders for the templated assets which the build replaces: two are empty and the third is
// under compressionMinSize, so asserting against the embedded tree would pass for a reason that stops holding once they
// carry the content they ship with.
func TestIsPreCompressibleShouldExcludeTemplatedAssets(t *testing.T) {
	require.NotEmpty(t, templates.AssetPathsTemplated)

	for _, asset := range templates.AssetPathsTemplated {
		t.Run(asset, func(t *testing.T) {
			assert.False(t, isPreCompressible(asset), "a templated asset is rendered per request, so a representation compressed ahead of time could never be sent")
		})
	}

	assert.True(t, isPreCompressible("public_html/static/js/index.js"))
	assert.False(t, isPreCompressible("public_html/favicon.ico"))
}

func TestTemplatedAssetsShouldBeEmbedded(t *testing.T) {
	for _, asset := range templates.AssetPathsTemplated {
		t.Run(asset, func(t *testing.T) {
			_, err := assets.ReadFile(asset)
			assert.NoError(t, err)
		})
	}
}

func TestExtsCompressibleShouldHaveKnownContentTypes(t *testing.T) {
	for _, ext := range extsCompressible {
		t.Run(ext, func(t *testing.T) {
			assert.NotEmpty(t, mime.TypeByExtension(ext), "the content type of a compressed asset can't be detected from its content")
		})
	}
}

func TestGetAcceptedCompressedAsset(t *testing.T) {
	variants := []compressedAsset{
		{encoding: encodingBrotli},
		{encoding: encodingGzip},
	}

	testCases := []struct {
		name             string
		acceptEncoding   string
		expectedEncoding string
	}{
		{"ShouldNotMatchWithoutHeader", "", ""},
		{"ShouldNotMatchIdentity", "identity", ""},
		{"ShouldNotMatchUnsupported", "zstd, deflate", ""},
		{"ShouldMatchBrotli", "br", encodingBrotli},
		{"ShouldMatchGzip", "gzip", encodingGzip},
		{"ShouldPreferBrotli", "gzip, deflate, br", encodingBrotli},
		{"ShouldFallbackToGzip", "gzip, deflate", encodingGzip},
		{"ShouldMatchBrotliWithQuality", "br;q=1", encodingBrotli},
		{"ShouldMatchCaseInsensitively", "GZIP", encodingGzip},
		{"ShouldPreferHigherQuality", "br;q=0.5, gzip;q=1", encodingGzip},
		{"ShouldFallbackToGzipWhenBrotliRefused", "gzip;q=1, br;q=0", encodingGzip},
		{"ShouldNotMatchWhenAllRefused", "br;q=0, gzip;q=0", ""},
		{"ShouldMatchWildcard", "*", encodingBrotli},
		{"ShouldMatchWildcardWithQuality", "identity, *;q=0.5", encodingBrotli},
		{"ShouldPreferExplicitCodingOverWildcard", "*, br;q=0", encodingGzip},
		{"ShouldNotMatchRefusedWildcard", "identity, *;q=0", ""},
		{"ShouldNotMatchMalformedQuality", "br;q=nope, gzip;q=2", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := newAssetRequest(http.MethodGet, "/", tc.acceptEncoding)

			variant := getAcceptedCompressedAsset(r, variants)

			if tc.expectedEncoding == "" {
				assert.Nil(t, variant)

				return
			}

			require.NotNil(t, variant)
			assert.Equal(t, tc.expectedEncoding, variant.encoding)
		})
	}
}

func TestNewEmbeddedHandlerCompression(t *testing.T) {
	handler := newEmbeddedHandler(locales, "locales")

	identity, err := locales.ReadFile("locales/en/portal.json")
	require.NoError(t, err)

	testCases := []struct {
		name             string
		acceptEncoding   string
		expectedEncoding string
	}{
		{"ShouldServeIdentityWithoutAcceptEncoding", "", ""},
		{"ShouldServeIdentityForUnsupportedEncoding", "zstd", ""},
		{"ShouldServeBrotli", "br", encodingBrotli},
		{"ShouldServeGzip", "gzip", encodingGzip},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w, r := newAssetRequest(http.MethodGet, "/en/portal.json", tc.acceptEncoding)

			handler.ServeHTTP(w, r)

			assert.Equal(t, http.StatusOK, w.StatusCode())
			assert.Equal(t, headers.AcceptEncoding, w.Header().Get(headers.Vary))
			assert.Contains(t, w.Header().Get(headers.ContentType), "application/json")

			encoding := w.Header().Get(headers.ContentEncoding)

			if tc.expectedEncoding == "" {
				assert.Empty(t, encoding)
				assert.Equal(t, identity, w.Body())

				return
			}

			assert.Equal(t, tc.expectedEncoding, encoding)
			assert.Less(t, len(w.Body()), len(identity))
			assert.Equal(t, identity, decompressAsset(t, encoding, w.Body()))
		})
	}
}

func TestNewEmbeddedHandlerCompressionHEAD(t *testing.T) {
	handler := newEmbeddedHandler(locales, "locales")

	identity, err := locales.ReadFile("locales/en/portal.json")
	require.NoError(t, err)

	w, r := newAssetRequest(http.MethodHead, "/en/portal.json", "br")

	handler.ServeHTTP(w, r)

	assert.Equal(t, http.StatusOK, w.StatusCode())
	assert.Empty(t, w.Body())
	assert.Equal(t, encodingBrotli, w.Header().Get(headers.ContentEncoding))

	contentLength, err := strconv.Atoi(w.Header().Get(headers.ContentLength))
	require.NoError(t, err)

	assert.Positive(t, contentLength)
	assert.Less(t, contentLength, len(identity))
}

func TestNewEmbeddedHandlerCompressionETag(t *testing.T) {
	handler := newEmbeddedHandler(locales, "locales")

	wIdentity, rIdentity := newAssetRequest(http.MethodGet, "/en/portal.json", "")

	handler.ServeHTTP(wIdentity, rIdentity)

	wBrotli, rBrotli := newAssetRequest(http.MethodGet, "/en/portal.json", "br")

	handler.ServeHTTP(wBrotli, rBrotli)

	etagIdentity := wIdentity.Header().Get(headers.ETag)
	etagBrotli := wBrotli.Header().Get(headers.ETag)

	require.NotEmpty(t, etagIdentity)
	require.NotEmpty(t, etagBrotli)

	assert.Regexp(t, `^"[0-9a-f]{40}"$`, etagIdentity)
	assert.Regexp(t, `^"[0-9a-f]{40}"$`, etagBrotli)
	assert.NotEqual(t, etagIdentity, etagBrotli)

	testCases := []struct {
		name               string
		acceptEncoding     string
		ifNoneMatch        string
		expectedStatusCode int
	}{
		{"ShouldReturn304ForMatchingIdentityETag", "", etagIdentity, http.StatusNotModified},
		{"ShouldReturn304ForMatchingBrotliETag", "br", etagBrotli, http.StatusNotModified},
		{"ShouldReturn200ForBrotliETagWithoutAcceptEncoding", "", etagBrotli, http.StatusOK},
		{"ShouldReturn200ForIdentityETagWithAcceptEncoding", "br", etagIdentity, http.StatusOK},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w, r := newAssetRequest(http.MethodGet, "/en/portal.json", tc.acceptEncoding)

			r.Header.Set(headers.IfNoneMatch, tc.ifNoneMatch)

			handler.ServeHTTP(w, r)

			assert.Equal(t, tc.expectedStatusCode, w.StatusCode())
			assert.Equal(t, headers.AcceptEncoding, w.Header().Get(headers.Vary))
		})
	}
}

func newAssetRequest(method, uri, acceptEncoding string) (w *middlewares.Response, r *http.Request) {
	r = httptest.NewRequest(method, uri, nil)

	if acceptEncoding != "" {
		r.Header.Set(headers.AcceptEncoding, acceptEncoding)
	}

	return middlewares.NewResponse(), middlewares.WithRequestState(r)
}

func decompressAsset(t *testing.T, encoding string, data []byte) (decompressed []byte) {
	t.Helper()

	var (
		reader io.Reader
		err    error
	)

	switch encoding {
	case encodingBrotli:
		reader = brotli.NewReader(bytes.NewReader(data))
	case encodingGzip:
		reader, err = gzip.NewReader(bytes.NewReader(data))
		require.NoError(t, err)
	default:
		t.Fatalf("unexpected content encoding '%s'", encoding)
	}

	decompressed, err = io.ReadAll(reader)
	require.NoError(t, err)

	return decompressed
}
