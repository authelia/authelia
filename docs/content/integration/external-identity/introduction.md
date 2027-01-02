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
[OpenID Connect 1.0] Provider like GitLab, or Discord or GitHub, which each have a provider type of their own.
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

### Back-Channel Logout URI

An OpenID Connect 1.0 provider which supports Back-Channel Logout can sign users out of Authelia when they sign out of
the provider. This is optional, and only requires registering the following URI with the provider:

```text
https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/backchannel-logout
```

Some providers don't mark the token they send as a Logout Token, in which case the request is refused unless the
[allow_untyped_logout_tokens](../../configuration/first-factor/external-identity.md#allow_untyped_logout_tokens) option is
enabled. See the [Back-Channel Logout URI](../../configuration/first-factor/external-identity.md#back-channel-logout-uri)
reference for details.

### Front-Channel Logout URI

An OpenID Connect 1.0 provider which supports Front-Channel Logout but not Back-Channel Logout can also sign users out of
Authelia. This is optional and disabled by default. See the
[Front-Channel Logout URI](../../configuration/first-factor/external-identity.md#front-channel-logout-uri) reference for
details.

### Post Logout Redirect URI

An OpenID Connect 1.0 provider which supports RP-Initiated Logout can sign users out when they sign out of Authelia. This is
optional, and is enabled by configuring the
[end_session](../../configuration/first-factor/external-identity.md#end_session) endpoint of the provider. See the
[Post Logout Redirect URI](../../configuration/first-factor/external-identity.md#post-logout-redirect-uri) reference for the
URI to register.

### Initiate Login URI

An OpenID Connect 1.0 provider can also start a sign in to Authelia, for example when a user selects Authelia from a list
of applications. This is optional and disabled by default. See the
[Initiate Login URI](../../configuration/first-factor/external-identity.md#initiate-login-uri) reference for details.

Some of the values presented in these guides can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

### Linking Accounts

Once the provider is configured, each user links their external account to their Authelia account:

1. Sign in to Authelia.
2. Open _Settings_ and select _Linked Accounts_.
3. Select the provider, and sign in to it when prompted.
4. Accept the proposed link, and complete the identity verification Authelia asks for.

Once linked, the user can sign in by selecting the provider on the login page. A user who selects the provider on the
login page before linking is asked to sign in to Authelia first, and the link is proposed once they have. See
[Linking](../../configuration/first-factor/external-identity.md#linking) for the details.

[OpenID Connect 1.0]: https://openid.net/specs/openid-connect-core-1_0.html
[External Identity configuration]: ../../configuration/first-factor/external-identity.md
