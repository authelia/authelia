# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

FROM caddy:2.11.9-builder@sha256:debf8261e1329521375b2b780e854f0fd0f34d47d866df1cd31647f21b139257 AS builder

RUN xcaddy build fix-empty-copy-headers

FROM caddy:2.11.9@sha256:05d7be1eb161002c57802c6e55758fb833decec4de0ad085a91306d42c7dba41

COPY --from=builder /usr/bin/caddy /usr/bin/caddy
