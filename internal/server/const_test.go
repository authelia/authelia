// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"regexp"
)

const tmplTestPortalIndex = `<!doctype html>
<html lang="{{ .Language }}">
    <head>
        <meta property="csp-nonce" content="{{ .CSPNonce }}" />
    </head>
    <body data-theme="{{ .Theme }}" data-rememberme="{{ .RememberMe }}" data-passkeylogin="{{ .PasskeyLogin }}">
        <div id="root"></div>
    </body>
</html>`

var (
	regexpTestCSRFRouteParam = regexp.MustCompile(`\{[^}]+}`)
	reTestCSPNonce           = regexp.MustCompile(`'nonce-([a-zA-Z0-9]{32})'`)
)

const (
	testCSPClientIDLogo   = "logo"
	testCSPClientIDNoLogo = "no-logo"
)

const (
	testResetRouteStart  = "POST /api/reset-password/identity/start"
	testResetRouteFinish = "POST /api/reset-password/identity/finish"
	testResetRoutePOST   = "POST /api/reset-password"
	testResetRouteDELETE = "DELETE /api/reset-password"
	testResetRouteAdmin  = "POST /api/admin/users/{username}/password/reset"
)

const (
	assetsOpenAPIPath = "public_html/api/openapi.yml"
	localOpenAPIPath  = "../../api/openapi.yml"
)
