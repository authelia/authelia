# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.5.1-alpine@sha256:b3655cd258dd979783745f9b58f9779c6943775a8c6846d84f5cb1308b8ccab2
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
