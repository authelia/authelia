# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.5.0-alpine@sha256:e2f143f24f03c0139b94fb8a5bc833e8921c895baec9eb598b643924d51c2e68
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
