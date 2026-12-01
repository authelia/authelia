# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.4.9-alpine@sha256:ffa84b4c5b27c1d120340a90d2c1f4aa67c0fe4751903863d7253ef6249d4947
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
