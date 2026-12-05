# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM haproxy:3.5.0-alpine@sha256:3d582482834d79c27172e8fcfb4ca8d1e5b083bb13ad0381a4015d4e4ec05ad9
USER root

RUN \
apk add --no-cache \
  lua-json4

USER haproxy
