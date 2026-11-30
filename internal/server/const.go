// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net/http"
	"regexp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const (
	assetsRoot = "public_html"

	fileLogo = "logo.png"
)

const (
	// Compression levels used to pre-compress the embedded assets during startup. Neither is the maximum level as the
	// returns diminish sharply: brotli level 11 takes roughly 32 times as long as level 6 while only producing output
	// approximately 7% smaller.
	compressionLevelBrotli = 6
	compressionLevelGzip   = 6

	compressionMinSize = 1024
)

const (
	pathAuthz           = "/api/authz"
	pathAuthzLegacy     = "/api/verify"
	pathParamAuthzEnvoy = "*"

	authzExtAuthzMethodMaxLength = 32

	requestBodyLimitMetrics = 4096
)

var (
	// Formats which are already compressed such as images and fonts are deliberately excluded as compressing them
	// again costs CPU and generally increases their size.
	extsCompressible = []string{".css", ".html", ".js", ".json", ".mjs", ".svg", ".txt", ".xml"}

	routerMethods = []string{http.MethodConnect, http.MethodDelete, http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPatch, http.MethodPost, http.MethodPut, schema.MethodQuery, http.MethodTrace}

	filesRoot    = []string{"manifest.json", "robots.txt"}
	filesSwagger = []string{
		"favicon-16x16.png",
		"favicon-32x32.png",
		"index.css",
		"oauth2-redirect.html",
		"swagger-ui-bundle.js",
		"swagger-ui-standalone-preset.js",
		"swagger-ui.css",
	}

	// Directories excluded from the not found handler proceeding to the next() handler.
	dirsHTTPServer = []struct {
		name, prefix string
	}{
		{name: "/api", prefix: prefixAPI},
		{name: "/.well-known", prefix: "/.well-known/"},
		{name: "/static", prefix: "/static/"},
		{name: "/locales", prefix: "/locales/"},
	}
)

const (
	strFalse  = "false"
	strTrue   = "true"
	prefixAPI = "/api/"
)

const (
	headerValueCacheControlETaggedAssets = "public, max-age=0, must-revalidate"

	encodingBrotli   = "br"
	encodingGzip     = "gzip"
	encodingWildcard = "*"

	paramQuality = "q"
)

const (
	errMessageServerGeneric = "An unknown error occurred while handling a request from client."
)

const (
	tmplCSPSwagger = "default-src 'self'; img-src 'self' data:; object-src 'none'; script-src 'self' 'nonce-%s'; style-src 'self' 'sha256-RL3ie0nH+Lzz2YNqQN83mnU0J1ot4QL7b99vMdIX99w='; base-uri 'self'"
)

var (
	reValidLanguageCodes = regexp.MustCompile(`^[a-zA-Z0-9-]{1,15}$`)
)
