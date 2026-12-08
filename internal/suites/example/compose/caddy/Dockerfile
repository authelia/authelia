# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM caddy:2.11.9-builder@sha256:0d050ef6a4631dce247bf0a33cc9c131ad3cf88b81f67f745d22c916a00202af AS builder

RUN xcaddy build fix-empty-copy-headers

FROM caddy:2.11.9@sha256:4851e54a46b206517c574821bb5cc67f170d2156041e9fbc4c9193b45e84a75b

COPY --from=builder /usr/bin/caddy /usr/bin/caddy
