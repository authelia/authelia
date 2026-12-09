#!/bin/sh

# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

# Fetches the swagger-ui assets served under /api/ into the embedded assets, which only the release build otherwise
# provides. Run from the root of the repository.

set -e

SWAGGER_UI_VERSION="$(sed -n 's/^[[:space:]]*versionSwaggerUI = "\(.*\)"$/\1/p' cmd/authelia-scripts/cmd/gen.go)"
SWAGGER_UI_DIR="internal/server/public_html/api"
SWAGGER_UI_MARKER="${SWAGGER_UI_DIR}/.swagger-ui-version"
SWAGGER_UI_DIST="swagger-ui-${SWAGGER_UI_VERSION}/dist"

if [ "$(cat "${SWAGGER_UI_MARKER}" 2>/dev/null)" = "${SWAGGER_UI_VERSION}" ]; then
  exit 0
fi

echo "Fetching swagger-ui v${SWAGGER_UI_VERSION}"

mkdir -p "${SWAGGER_UI_DIR}"

wget -qO- "https://github.com/swagger-api/swagger-ui/archive/v${SWAGGER_UI_VERSION}.tar.gz" | \
  tar -xz -C "${SWAGGER_UI_DIR}" --strip-components=2 \
    "${SWAGGER_UI_DIST}/favicon-16x16.png" \
    "${SWAGGER_UI_DIST}/favicon-32x32.png" \
    "${SWAGGER_UI_DIST}/index.css" \
    "${SWAGGER_UI_DIST}/oauth2-redirect.html" \
    "${SWAGGER_UI_DIST}/swagger-ui-bundle.js" \
    "${SWAGGER_UI_DIST}/swagger-ui-standalone-preset.js" \
    "${SWAGGER_UI_DIST}/swagger-ui.css"

echo "${SWAGGER_UI_VERSION}" > "${SWAGGER_UI_MARKER}"
