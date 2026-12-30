---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0"
description: "An overview of Authelia's OpenID Connect 1.0 Provider implementation allowing applications to authenticate users via the OpenID Connect and OAuth 2.0 protocols."
summary: ""
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 330
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

[OpenID Connect 1.0](https://openid.net/connect/) is an authorization identity framework supported by Authelia. You can
configure your applications to use Authelia as an [OpenID Connect 1.0 Provider](https://openid.net/connect/). This like
all single-sign on technologies requires support by the protected application.

From v4.40.0 Authelia can also operate as an [OpenID Connect 1.0 Relying Party](https://openid.net/connect/), which allows
users to sign in to Authelia using an account they have with another provider. See the
[External Identity Integration Guide](../../integration/external-identity/introduction.md) for more information.

See the [OpenID Connect 1.0 Provider Configuration Guide](../../configuration/identity-providers/openid-connect/provider.md), and the
[OpenID Connect 1.0 Integration Guide](../../integration/openid-connect/introduction.md) for more information.

## Protocol Support

The [Support Chart](../../integration/openid-connect/introduction.md#support-chart) lists the OAuth 2.0 and OpenID
Connect 1.0 specifications and protocols we support.

## OpenID Certified™

Authelia is [OpenID Certified™] to conform to the [OpenID Connect™ protocol].

{{< figure src="/images/oid-certification.jpg" width="240" class="center" >}}

For more information please see the
[OpenID Connect 1.0 Integration Documentation](../../integration/openid-connect/introduction.md#openid-certified).

[OpenID Certified™]: https://openid.net/certification/certified-openid-providers-profiles/
[OpenID Connect™ protocol]: https://openid.net/developers/how-connect-works/
