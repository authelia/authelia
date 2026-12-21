# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.5.1-alpine@sha256:41d4b184a81d499ecd2fbb5cd3e268a7c93d7c0a4398c26133e1efada4766cd4
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
