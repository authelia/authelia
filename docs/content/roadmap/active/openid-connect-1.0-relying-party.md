---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0 Relying Party"
description: "The Authelia roadmap item for the OpenID Connect 1.0 Relying Party role allowing delegation of authentication to external identity providers like Google."
summary: "The OpenID Connect 1.0 Relying Party role is a great addition to the existing authentication methods Authelia provides."
date: 2025-03-23T19:03:40+11:00
draft: false
images: []
weight: 330
toc: true
aliases:
  - /r/openid-connect-rp
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The [OpenID Connect 1.0] Relying Party role is often described as the client. Effectively the relying party relies on an
[OpenID Connect 1.0] Provider for authentication and authorization information, delegating the validation to the
Provider.

See the [configuration documentation](../../configuration/first-factor/external-identity.md) for how to configure it.

## Anchoring Implementation

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

For the [OpenID Connect 1.0] Relying Party implementation to operate users must be able to anchor their Provider account
to their Relying Party account (i.e. Authelia).

Accounts are anchored on the pairwise `iss` and `sub` claims, i.e. the issuer and subject identifier respectively,
which are stored in the `user_external_identity_links` table. Neither the `email` claim nor the `preferred_username` claim
participates in finding, matching, or creating a link.

Linking is a proposal and accept flow performed by a user who is already signed in. A user may start it from the
_Linked Accounts_ page in their settings, which offers a link action for each configured Provider they have not
already linked. When a validated external identity has no link it is held as a proposal against their session and they
are returned to that page to accept or decline it. Accepting a proposal, and removing an existing link, both require
an elevated session.

A flow started from the login page reaches the same place by a different route. Nothing describing the external
identity is carried across the sign in which must follow it: the validated identity is discarded and the user is
returned to the login page carrying only the Provider identifier, and the portal performs the flow again on their
behalf once the authentication their policy requires is complete. Authorization requests include `prompt=login` by
default, so the Provider asks the user to authenticate again at that point unless the `prompt` authorization parameter
is configured with an empty value.

See the
[FAQ](../../integration/openid-connect/frequently-asked-questions.md#how-should-i-link-user-accounts-to-authelia-openid-connect-10-responses-in-the-application-im-designing)
for an explainer on why we've chosen these claims.

## Authorization Implementation

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

The user is identified on an authorization attempt by the pairwise `iss` and `sub` claims, i.e. the issuer and subject
identifier respectively as previously [anchored](#anchoring-implementation).

This appears to the user as a button per configured Provider on the first factor login page, in the same place the
Login with Passkey button appears.

A sign in performed this way satisfies the `one_factor` policy. It does not satisfy the `two_factor` policy unless the
administrator opts in to trusting the Provider's asserted Authentication Method Reference values, as Authelia does not
observe the authentication the user performed at the Provider.

## Authentication Methods Reference Values

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

The Authentication Methods Reference Values could theoretically be used to derive the effective authentication level of
the user in combination with [Granular Authorization](granular-authorization.md). This is implemented as an opt-in
setting per Provider which trusts the Provider's `amr` claim and merges its values into the session.

## Supported Providers

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

Any [OpenID Connect 1.0] Provider can be configured, and Discord and GitHub which don't support it are
implemented individually. The claims of a Provider can be mapped using expressions when they differ from those Authelia
expects.

{{< callout context="note" title="Why Plex was removed" icon="outline/info-circle" >}}
Signing in with Plex was implemented during development, but was removed before it was included in a release. Plex doesn't
support [OpenID Connect 1.0] or OAuth 2.0 for third parties, and doesn't tell Authelia which browser approved a sign in.
Someone could start a sign in, convince another user to approve it, and be signed in as that user. Authelia has no way to
prevent this.
{{< /callout >}}

## Flows and Client Authentication

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

- The Authorization Code Flow, with the Implicit Flow and Hybrid Flow for a Provider which requires them
- The `query`, `form_post`, and `fragment` response modes
- Proof Key for Code Exchange (PKCE)
- [OAuth 2.0 Pushed Authorization Requests](https://datatracker.ietf.org/doc/html/rfc9126)
- The `private_key_jwt` client authentication method, so a secret is never shared with the Provider

## Logout

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

Signing out at either side can end the session at the other:

- [OpenID Connect RP-Initiated Logout 1.0](https://openid.net/specs/openid-connect-rpinitiated-1_0.html): a user who
  signs out of Authelia is also signed out of the Provider they signed in with.
- [OpenID Connect Back-Channel Logout 1.0](https://openid.net/specs/openid-connect-backchannel-1_0.html) and
  [OpenID Connect Front-Channel Logout 1.0](https://openid.net/specs/openid-connect-frontchannel-1_0.html): a user who
  signs out of the Provider is also signed out of Authelia, and the applications which used that session are notified.

See the [OpenID Connect 1.0 Provider](openid-connect-1.0-provider.md#ending-sessions-and-offline-access) roadmap for
what happens to the access of those applications.

## Login Initiated by a Provider

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

A Provider or another site can send a user to Authelia to sign in with that Provider, for example from a list of
applications, as per
[OpenID Connect Core 1.0 Section 4](https://openid.net/specs/openid-connect-core-1_0.html#ThirdPartyInitiatedLogin). This
is disabled by default.

## Authentication Time

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

The time a Provider says it authenticated the user is what Authelia reports to applications. A user can also
authenticate again with their Provider, rather than their password, when an application requires a recent
authentication.

[OpenID Connect 1.0]: https://openid.net/connect/
