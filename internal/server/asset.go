// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Usage is for collision avoidance not security.
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/klauspost/compress/gzip"
	brotli "github.com/molecule-man/go-brrr"

	"github.com/authelia/authelia/v4/internal/handlers"
	"github.com/authelia/authelia/v4/internal/headers"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/templates"
	"github.com/authelia/authelia/v4/internal/utils"
)

var (
	//go:embed public_html
	assets embed.FS

	//go:embed locales
	locales embed.FS
)

func newPublicHTMLEmbeddedHandler() http.Handler {
	return newEmbeddedHandler(assets, assetsRoot)
}

func newEmbeddedHandler(embedFS embed.FS, root string) http.Handler {
	etags := map[string][]byte{}

	getEmbedETags(embedFS, root, etags)

	encoded := getEmbedCompressed(embedFS, root)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Join(root, r.URL.Path)

		var variant *compressedAsset

		if variants, ok := encoded[p]; ok {
			w.Header().Set(headers.Vary, headers.AcceptEncoding)

			variant = getAcceptedCompressedAsset(r, variants)
		}

		etag, ok := etags[p]

		if variant != nil {
			etag, ok = variant.etag, true
		}

		if ok {
			w.Header().Set(headers.ETag, string(etag))
			w.Header().Set(headers.CacheControl, headerValueCacheControlETaggedAssets)

			if string(etag) == r.Header.Get(headers.IfNoneMatch) {
				w.WriteHeader(http.StatusNotModified)

				return
			}
		}

		var (
			data []byte
			err  error
		)

		if variant != nil {
			data = variant.data
		} else if data, err = embedFS.ReadFile(p); err != nil {
			hfsHandleErr(w, err)

			return
		}

		middlewares.SetBaseSecurityHeaders(w)
		middlewares.SetSecurityHeadersCSPNone(w)

		contentType := mime.TypeByExtension(path.Ext(p))
		if len(contentType) == 0 {
			contentType = http.DetectContentType(data)
		}

		w.Header().Set(headers.ContentType, contentType)

		if variant != nil {
			w.Header().Set(headers.ContentEncoding, variant.encoding)
		}

		w.Header().Set(headers.ContentLength, strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)

		if r.Method != http.MethodHead {
			_, _ = w.Write(data) //nolint:gosec // The data is an embedded asset rather than data from the request.
		}
	})
}

//nolint:gocyclo
func newLocalesPathResolver() (handler func(ctx *middlewares.AutheliaCtx) (supported bool, asset string, embedded bool), err error) {
	var (
		languages, embeddedDirs []string

		aliases map[string]string
		entries []fs.DirEntry
	)

	if entries, err = locales.ReadDir("locales"); err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			var lng string

			if lng, err = utils.GetLocaleParentOrBaseString(entry.Name()); err != nil {
				continue
			}

			if !utils.IsStringInSlice(entry.Name(), embeddedDirs) {
				embeddedDirs = append(embeddedDirs, entry.Name())
			}

			if utils.IsStringInSlice(lng, languages) {
				continue
			}

			languages = append(languages, lng)
		}
	}

	var languagesInfo *utils.Languages

	if languagesInfo, err = utils.GetEmbeddedLanguages(locales); err != nil {
		return nil, err
	}

	aliases = map[string]string{
		"cs": "cs-CZ",
		"da": "da-DK",
		"el": "el-GR",
		"ja": "ja-JP",
		"nb": "nb-NO",
		"sv": "sv-SE",
		"uk": "uk-UA",
		"zh": "zh-CN",
		"no": "no-NO",
	}

	for _, v := range languagesInfo.Languages {
		if v.Parent == "" {
			continue
		}

		_, ok := aliases[v.Parent]

		if !ok {
			aliases[v.Parent] = v.Locale
		}
	}

	return func(ctx *middlewares.AutheliaCtx) (supported bool, asset string, embedded bool) {
		var language, namespace, variant, locale string

		language, namespace = ctx.RouteParam("language"), ctx.RouteParam("namespace")

		if variant = ctx.RouteParam("variant"); variant != "" {
			locale = fmt.Sprintf("%s-%s", language, variant)
		} else {
			locale = language
		}

		ll := language + "-" + strings.ToUpper(language)

		alias, useAlias := aliases[locale]
		if useAlias {
			if language, err = utils.GetLocaleParentOrBaseString(alias); err != nil {
				return false, "", false
			}
		}

		if !utils.IsStringInSlice(language, languages) {
			return false, "", false
		}

		switch {
		case useAlias:
			return true, fmt.Sprintf("locales/%s/%s.json", alias, namespace), true
		case utils.IsStringInSlice(locale, embeddedDirs):
			return true, fmt.Sprintf("locales/%s/%s.json", locale, namespace), true
		case utils.IsStringInSlice(ll, embeddedDirs):
			return true, fmt.Sprintf("locales/%s-%s/%s.json", language, strings.ToUpper(language), namespace), true
		default:
			return true, fmt.Sprintf("locales/%s/%s.json", locale, namespace), true
		}
	}, nil
}

func newLocalesEmbeddedHandler() (handler func(ctx *middlewares.AutheliaCtx), err error) {
	etags := map[string][]byte{}

	getEmbedETags(locales, "locales", etags)

	var getAssetName func(ctx *middlewares.AutheliaCtx) (supported bool, asset string, embedded bool)

	if getAssetName, err = newLocalesPathResolver(); err != nil {
		return nil, fmt.Errorf("error occurred initializing the embedded locales handler: %w", err)
	}

	return func(ctx *middlewares.AutheliaCtx) {
		supported, asset, useEmbedded := getAssetName(ctx)

		if !supported {
			handlers.SetStatusCodeResponse(ctx.Response, http.StatusNotFound)

			return
		}

		if etag, ok := etags[asset]; ok {
			ctx.SetResponseHeaderValue(headers.ETag, string(etag))
			ctx.SetResponseHeaderValue(headers.CacheControl, headerValueCacheControlETaggedAssets)

			if string(etag) == ctx.GetRequestHeaderValue(headers.IfNoneMatch) {
				ctx.SetStatusCode(http.StatusNotModified)

				return
			}
		}

		var (
			data []byte
			err  error
		)

		if useEmbedded {
			if data, err = locales.ReadFile(asset); err != nil {
				data = []byte("{}")
			}
		} else {
			fileSystem := os.DirFS(filepath.Dir(asset))

			if data, err = fs.ReadFile(fileSystem, filepath.Base(asset)); err != nil {
				data = []byte("{}")
			}
		}

		middlewares.SetBaseSecurityHeaders(ctx.Response)
		middlewares.SetSecurityHeadersCSPNone(ctx.Response)
		ctx.SetContentTypeApplicationJSON()

		setBodyOrContentLength(ctx, data)
	}, nil
}

func getEmbedETags(embedFS embed.FS, root string, etags map[string][]byte) {
	var (
		err     error
		entries []fs.DirEntry
	)
	if entries, err = embedFS.ReadDir(root); err != nil {
		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			getEmbedETags(embedFS, filepath.Join(root, entry.Name()), etags)

			continue
		}

		p := filepath.Join(root, entry.Name())

		var data []byte

		if data, err = embedFS.ReadFile(p); err != nil {
			continue
		}

		etags[p] = generateEtag(data)
	}
}

type compressedAsset struct {
	encoding string
	etag     []byte
	data     []byte
}

func isPreCompressible(p string) bool {
	return utils.IsStringInSlice(path.Ext(p), extsCompressible) && !utils.IsStringInSlice(p, templates.AssetPathsTemplated)
}

func getEmbedCompressed(embedFS embed.FS, root string) (encoded map[string][]compressedAsset) {
	encoded = map[string][]compressedAsset{}

	_ = fs.WalkDir(embedFS, root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !isPreCompressible(p) {
			return nil
		}

		var data []byte

		// Files which are unreadable are handled by the request handler, and files which are tiny aren't worth
		// compressing as the framing overhead outweighs the saving.
		if data, err = embedFS.ReadFile(p); err != nil || len(data) < compressionMinSize {
			return nil
		}

		// Ordered by preference, since the first variant the client accepts is the one served.
		for _, variant := range []compressedAsset{
			{encoding: encodingBrotli, data: compressBrotli(data)},
			{encoding: encodingGzip, data: compressGzip(data)},
		} {
			if len(variant.data) >= len(data) {
				continue
			}

			variant.etag = generateEtag(variant.data)

			encoded[p] = append(encoded[p], variant)
		}

		return nil
	})

	return encoded
}

func getAcceptedCompressedAsset(r *http.Request, variants []compressedAsset) (variant *compressedAsset) {
	header := r.Header.Get(headers.AcceptEncoding)

	if len(header) == 0 {
		return nil
	}

	// A quality of zero is a refusal, so the comparison also excludes the codings the client has explicitly ruled out.
	// Ties keep the earlier variant since the slice is ordered by our own preference.
	var quality float64

	for i := range variants {
		if q := getAcceptEncodingQuality(header, variants[i].encoding); q > quality {
			variant, quality = &variants[i], q
		}
	}

	return variant
}

func getAcceptEncodingQuality(header, coding string) (quality float64) {
	var element string

	for len(header) != 0 {
		element, header, _ = strings.Cut(header, ",")

		name, q := element, 1.0

		if i := strings.IndexByte(element, ';'); i >= 0 {
			name, q = element[:i], getAcceptEncodingParamsQuality(element[i+1:])
		}

		switch name = strings.TrimSpace(name); {
		case strings.EqualFold(name, coding):
			return q
		case name == encodingWildcard:
			// A coding the header names explicitly takes precedence over the wildcard, so the wildcard is only
			// remembered as a fallback and the scan continues in case the coding is named later on.
			quality = q
		}
	}

	return quality
}

func getAcceptEncodingParamsQuality(params string) float64 {
	var param string

	for len(params) != 0 {
		param, params, _ = strings.Cut(params, ";")

		key, value, ok := strings.Cut(param, "=")

		if !ok || !strings.EqualFold(strings.TrimSpace(key), paramQuality) {
			continue
		}

		// A malformed or out of range quality is treated as a refusal rather than guessed at, which just means the
		// identity representation is served.
		quality, err := strconv.ParseFloat(strings.TrimSpace(value), 64)

		if err != nil || quality < 0 || quality > 1 {
			return 0
		}

		return quality
	}

	return 1
}

func compressBrotli(data []byte) []byte {
	buf := &bytes.Buffer{}

	w, _ := brotli.NewWriter(buf, compressionLevelBrotli)

	_, _ = w.Write(data)
	_ = w.Close()

	return buf.Bytes()
}

func compressGzip(data []byte) []byte {
	buf := &bytes.Buffer{}

	w, _ := gzip.NewWriterLevel(buf, compressionLevelGzip)

	_, _ = w.Write(data)
	_ = w.Close()

	return buf.Bytes()
}

func setBodyOrContentLength(ctx *middlewares.AutheliaCtx, data []byte) {
	if ctx.IsHead() {
		ctx.Response.ResetBody()
		ctx.SetResponseHeaderValue(headers.ContentLength, strconv.Itoa(len(data)))

		return
	}

	ctx.SetBody(data)
}

func hfsHandleErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		handlers.SetStatusCodeResponse(w, http.StatusNotFound)
	case errors.Is(err, fs.ErrPermission):
		handlers.SetStatusCodeResponse(w, http.StatusForbidden)
	default:
		handlers.SetStatusCodeResponse(w, http.StatusInternalServerError)
	}
}

func newLocalesListHandler() (handler func(ctx *middlewares.AutheliaCtx), err error) {
	var (
		data []byte
	)

	localeInfo, err := utils.GetEmbeddedLanguages(locales)
	if err != nil {
		return nil, fmt.Errorf("error occurred initializing the locale list handler: error occurred loading embedded languages: %w", err)
	}

	data, err = json.Marshal(middlewares.OKResponse{Status: "OK", Data: localeInfo})
	if err != nil {
		return nil, fmt.Errorf("error occurred initializing the locale list handler: error occurred marshaling the locale list: %w", err)
	}

	etag := generateEtag(data)

	return func(ctx *middlewares.AutheliaCtx) {
		ctx.SetResponseHeaderValue(headers.ETag, string(etag))
		ctx.SetResponseHeaderValue(headers.CacheControl, headerValueCacheControlETaggedAssets)

		if string(etag) == ctx.GetRequestHeaderValue(headers.IfNoneMatch) {
			ctx.SetStatusCode(http.StatusNotModified)
			return
		}

		middlewares.SetStandardSecurityHeaders(ctx.Response)
		ctx.SetContentTypeApplicationJSON()

		setBodyOrContentLength(ctx, data)
	}, nil
}

func generateEtag(payload []byte) []byte {
	sum := sha1.New() //nolint:gosec // Usage is for collision avoidance not security.
	sum.Write(payload)

	// The digest is wrapped in double quotes as an ETag is an opaque quoted string, and an unquoted value is liable
	// to be dropped or rewritten by intermediaries.
	return []byte(fmt.Sprintf(`"%x"`, sum.Sum(nil)))
}
