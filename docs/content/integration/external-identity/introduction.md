---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "External Identity"
description: "An introduction into integrating external identity providers users can sign in to Authelia with"
summary: "An introduction into integrating external identity providers users can sign in to Authelia with."
date: 2026-09-13T18:00:00+10:00
draft: false
images: []
weight: 651
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Authelia can sign users in with an account they hold at an external identity provider, such as an
[OpenID Connect 1.0] Provider like GitLab, or Discord, GitHub, or Plex, which each have a provider type of their own.
This section contains guides for integrating specific external identity providers. See the
[External Identity configuration] for a reference of every option and how signing in with an external identity provider
works.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Authelia never creates users from an external identity provider. Every user who signs in this way must already exist in
the configured user provider, and must have linked their external account to their Authelia account.
{{< /callout >}}

## Guides

- [Discord](discord.md)
- [GitHub](github.md)
- [GitLab](gitlab.md)
- [Google](google.md)
- [Microsoft Entra ID](microsoft-entra-id.md)
- [Plex](plex.md)

## Common Steps

Every integration follows the same steps.

### Redirect URI

Most external identity providers require the Redirect URI to be registered with them. The Redirect URI is fixed, where
`<id>` is the [key](../../configuration/first-factor/external-identity.md#clients) of the provider in the configuration:

```text
https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/identity/<id>/callback
```

See the [Redirect URI](../../configuration/first-factor/external-identity.md#redirect-uri) reference for how it is
derived when the portal is served under a path or reached over more than one name.

### Linking Accounts

Once the provider is configured, each user links their external account to their Authelia account:

1. Sign in to Authelia.
2. Open _Settings_ and select _Linked Accounts_.
3. Select the provider, and sign in to it when prompted.
4. Accept the proposed link, and complete the identity verification Authelia asks for.

Once linked, the user can sign in by selecting the provider on the login page. A user who selects the provider on the
login page before linking is asked to sign in to Authelia first, and the link is proposed once they have. See
[Linking](../../configuration/first-factor/external-identity.md#linking) for the details.

## Support Chart

This chart lists what Authelia supports when it signs users in with an [OpenID Connect 1.0] Provider. See the
[OpenID Connect 1.0 Provider support chart](../openid-connect/introduction.md#support-chart) for what Authelia supports when
it is the provider.

Features marked as coming soon are in development, see the
[roadmap](../../roadmap/active/openid-connect-1.0-relying-party.md) for more information.

| Specification                             | Feature                                  | Support                                               |
| :---------------------------------------- | :--------------------------------------- | :---------------------------------------------------- |
| [OpenID Connect Core 1.0]                 | Authorization Code Flow                  | {{< spec-support level="complete" >}}                 |
| [OpenID Connect Core 1.0]                 | Implicit Flow and Hybrid Flow            | {{< spec-support level="coming" version="v4.40.0" >}} |
| [OpenID Connect Core 1.0]                 | Signed UserInfo responses                | {{< spec-support level="complete" >}}                 |
| [OpenID Connect Core 1.0]                 | Login initiated by a provider            | {{< spec-support level="coming" version="v4.40.0" >}} |
| [OpenID Connect Discovery 1.0]            | All                                      | {{< spec-support level="complete" >}}                 |
| [RFC7636]                                 | Proof Key for Code Exchange (PKCE)       | {{< spec-support level="complete" >}}                 |
| [RFC9126]                                 | Pushed Authorization Requests            | {{< spec-support level="complete" >}}                 |
| [RFC9207]                                 | Issuer identification                    | {{< spec-support level="complete" >}}                 |
| [OAuth 2.0 Form Post Response Mode]       | All                                      | {{< spec-support level="complete" >}}                 |
| [RFC6749]                                 | Client authentication with a secret      | {{< spec-support level="complete" >}}                 |
| [RFC7523]                                 | Client authentication with a private key | {{< spec-support level="coming" version="v4.40.0" >}} |
| [OpenID Connect RP-Initiated Logout 1.0]  | All                                      | {{< spec-support level="coming" version="v4.40.0" >}} |
| [OpenID Connect Back-Channel Logout 1.0]  | All                                      | {{< spec-support level="coming" version="v4.40.0" >}} |
| [OpenID Connect Front-Channel Logout 1.0] | All                                      | {{< spec-support level="coming" version="v4.40.0" >}} |

Discord, GitHub, and Plex aren't [OpenID Connect 1.0] Providers, so this chart doesn't apply to them.

[OpenID Connect Core 1.0]: https://openid.net/specs/openid-connect-core-1_0.html
[OpenID Connect Discovery 1.0]: https://openid.net/specs/openid-connect-discovery-1_0.html
[OpenID Connect RP-Initiated Logout 1.0]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[OpenID Connect Front-Channel Logout 1.0]: https://openid.net/specs/openid-connect-frontchannel-1_0.html
[OAuth 2.0 Form Post Response Mode]: https://openid.net/specs/oauth-v2-form-post-response-mode-1_0.html
[RFC6749]: https://datatracker.ietf.org/doc/html/rfc6749
[RFC7523]: https://datatracker.ietf.org/doc/html/rfc7523
[RFC7636]: https://datatracker.ietf.org/doc/html/rfc7636
[RFC9126]: https://datatracker.ietf.org/doc/html/rfc9126
[RFC9207]: https://datatracker.ietf.org/doc/html/rfc9207
[OpenID Connect 1.0]: https://openid.net/specs/openid-connect-core-1_0.html
[External Identity configuration]: ../../configuration/first-factor/external-identity.md
