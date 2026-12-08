# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.5.0-alpine@sha256:3a59e9cdcd338d3281c2af5e0382cf3ac887c1b8f478685b8ffb4980dd36c785
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
