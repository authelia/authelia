# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.5.2-alpine@sha256:18fa3042158162bc4864a6bd2a2f21e39eb3f3bf612ecc0733c9727c05aff3ca
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
