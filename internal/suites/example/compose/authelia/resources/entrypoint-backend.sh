#!/bin/sh

# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

set -x

cd /resources || exit

echo "Installing pinned CLI tools from go.mod"
go run .

cd /app || exit

/resources/swagger-ui.sh

echo "Use hot reloaded version of Authelia backend"
export AUTHELIA_SERVER_DISABLE_HEALTHCHECK=true CGO_ENABLED=1
exec air -c /resources/air.toml
