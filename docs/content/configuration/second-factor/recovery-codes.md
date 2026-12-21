---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Recovery Codes"
description: "Configuring the Recovery Codes second-factor fallback."
summary: "Authelia supports user-managed single-use recovery codes that can be entered at sign-in if the user has lost access to their primary second-factor device."
date: 2026-09-10T21:07:03+10:00
draft: false
images: []
weight: 103400
toc: true
seo:
  title: ""
  description: ""
  canonical: ""
  noindex: false
---

Recovery codes are user-managed single-use codes that act as a fallback at the second-factor step. A user generates a
batch of codes from the _Settings > Two-Factor Authentication_ page, saves them somewhere safe, and can then enter one
of them at sign-in if they have lost access to their primary 2FA device (TOTP authenticator, WebAuthn key, Duo).

## Configuration

```yaml {title="configuration.yaml"}
recovery_codes:
  disable: false
```

### disable

{{< confkey type="boolean" default="false" required="no" >}}

Setting this to `true` disables the recovery codes feature for all users: the _Settings_ panel, the sign-in
fallback link, and the related API endpoints all become unavailable.

## See Also

See the [Recovery Codes Reference Guide](../../reference/guides/recovery-codes.md) for more information about this
feature.
