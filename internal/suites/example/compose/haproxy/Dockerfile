# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.4.9-alpine@sha256:0a74f86677d1ca2c3a3bb3695e6d70924a7312b4354f61984cb71cdb241dbaea
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
