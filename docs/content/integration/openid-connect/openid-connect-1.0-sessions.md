---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0 Sessions"
description: "A guide on how the Authelia OpenID Connect 1.0 Provider tracks sessions and how it attempts to end them, covering RP-Initiated Logout, Back-Channel Logout, Front-Channel Logout, and Session Management."
summary: "An introduction into how Authelia tracks OpenID Connect 1.0 sessions and notifies clients when they end."
date: 2026-12-18T00:00:00+11:00
draft: false
images: []
weight: 612
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

## Introduction

Authelia implements [OpenID Connect RP-Initiated Logout 1.0], which allows a client to ask Authelia to log the
End-User out. [OpenID Connect Back-Channel Logout 1.0], [OpenID Connect Front-Channel Logout 1.0], and
[OpenID Connect Session Management 1.0] are not supported.

[RP-Initiated Logout](#rp-initiated-logout) is the recommended mechanism for a client to log the End-User out of
Authelia. See [Recommendations](#recommendations).

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Each client manages its own session, which Authelia has no control over. Logging the End-User out of Authelia doesn't
notify the clients they used, so a client may keep its own session until it ends it by other means. Access Tokens and
ID Tokens which were already issued are not revoked by a logout and remain valid until they expire.
{{< /callout >}}

## Sessions

An OpenID Connect session is linked to the Authelia session of the End-User which was used to authorize the client. A
client participates in an OpenID Connect session once it has been issued an ID Token for it, i.e. once it has been
granted the `openid` scope during an authorization. Every ID Token issued for a session includes the `sid` claim which
identifies the session.

### Refresh Tokens

A refresh token is either offline or online. An offline refresh token is issued to a grant with the `offline_access` or
`offline` scope and remains valid after the End-User logs out until it expires or is revoked by the client. An online
refresh token is issued to a grant with the [online_access](openid-connect-1.0-claims.md#online_access) scope instead,
including to OAuth 2.0 grants which weren't granted the `openid` scope, and a grant can't have both. It lets the client
keep its access token fresh for the lifetime of the End-User's session. A refresh token obtained by refreshing a token
issued for a session belongs to the same session and is of the same kind as the grant, even when the `scope` parameter
of the refresh request omits the `offline_access`, `offline`, and `online_access` scopes.

### Session Termination

When the End-User logs out of Authelia, either directly or via the [End Session] endpoint, Authelia attempts to end the
OpenID Connect sessions they participated in, and the online refresh tokens issued for the session are revoked.

Once a session has ended, its online refresh tokens are no longer accepted, and the authorization codes and device codes
issued for it are no longer exchanged, including those of grants with the `offline_access` or `offline` scope. The ended
session is recorded until every authorization code and device code which may have been issued for it has expired, and
its online refresh tokens are revoked again shortly after it ended and once more when the record expires, so a refresh
token issued by a request which was in progress when it ended is also revoked. A failed revocation is retried.

When the `id_token_hint` of a logout request identifies an OpenID Connect session of the same End-User which outlived
the Authelia session it was issued for, Authelia also attempts to end that session.

Sessions which end other than by the End-User logging out, such as by expiring, through inactivity, by being destroyed
by a security check, or by the End-User signing in again, are handled in the same way once Authelia determines that the
session no longer exists, which it checks every 5 minutes. Until then the OpenID Connect sessions, including their
online refresh tokens, may remain usable for up to about 5 minutes after the session ended.

As a session is determined to no longer exist when it's absent from the
[session provider](../../configuration/session/introduction.md#providers), a
[cache](../../configuration/cache/introduction.md) used as the session provider should not be configured to evict keys
or to discard them on restart, and every instance of Authelia must use the same stateless session provider.

Tokens issued before upgrading to a version which supports this functionality are not linked to a session, so they
remain valid until they expire.

## RP-Initiated Logout

[OpenID Connect RP-Initiated Logout 1.0] allows a Relying Party to log the End-User out by redirecting them to the
[End Session] endpoint using either the `GET` or `POST` method with the following parameters:

|         Parameter          |                                                    Description                                                    |
| :------------------------: | :---------------------------------------------------------------------------------------------------------------: |
|      `id_token_hint`       | An ID Token previously issued to the Relying Party, which may have expired. See [ID Token Hint](#id-token-hint).  |
|        `client_id`         |      The client identifier, required with a `post_logout_redirect_uri` when `id_token_hint` is not provided.      |
| `post_logout_redirect_uri` | Where the End-User is redirected after the logout, which must be one of the client's [post_logout_redirect_uris]. |
|          `state`           |         An opaque value of at most 2048 characters returned to the `post_logout_redirect_uri` unchanged.          |
|        `ui_locales`        |                                               Accepted and ignored.                                               |
|       `logout_hint`        |                                               Accepted and ignored.                                               |

The End-User is always asked to confirm the logout. The `post_logout_redirect_uri` is honored even without an
`id_token_hint`, provided it exactly matches one registered for the `client_id`, and the logout page shows the host the
End-User will be redirected to so they confirm the destination as well as the logout. The logout page only names the
client which requested the logout when the request includes a trusted `id_token_hint`, as anyone can make a request with
the `client_id` parameter.

Requests to the [End Session] endpoint are subject to the
[openid_connect_end_session](../../configuration/miscellaneous/server-endpoint-rate-limits.md#openid_connect_end_session)
rate limit.

### ID Token Hint

An `id_token_hint` is only trusted to identify the End-User and the session to end when it hasn't expired, or when it
has expired but the session it identifies is still current or is recent, i.e. a refresh token issued alongside it may
still be valid. An `id_token_hint` for a client which uses a client secret based `id_token_signed_response_alg` such as
`HS256` is never trusted, as the client could have produced it rather than Authelia. A hint which isn't trusted is
treated as if it wasn't provided.

### Cross-Site Requests

The [End Session] endpoint doesn't use the session of the End-User, as the browser doesn't send the session cookie with
a cross-site `POST`, nor with any cross-site request when the session cookie has the
[same_site](../../configuration/session/introduction.md#same_site) option set to `strict`. It stores the validated
request and redirects the End-User to the logout page, which checks the request against their session when they confirm
the logout. Both the `GET` and `POST` methods, and every `same_site` value, are supported.

### Mismatched Sessions

When the End-User is logged in, a request with an `id_token_hint` issued to another End-User, or identifying another
logged in session, is declined: the End-User is asked to confirm an ordinary logout of their own session, after which
they are not redirected to the `post_logout_redirect_uri`. When the End-User is not logged in, for example because their
session already expired, confirming the logout only redirects them to the `post_logout_redirect_uri` and doesn't end any
other session, as an ID Token alone does not prove the browser belongs to the End-User it was issued to.

## Recommendations

- Configure [post_logout_redirect_uris] for every client which supports [RP-Initiated Logout](#rp-initiated-logout), so
  the client can log the End-User out of Authelia when they log out of the client and return them to it afterwards.
- Use the [online_access](openid-connect-1.0-claims.md#online_access) scope rather than the `offline_access` scope for
  clients which should lose access when the End-User logs out.
- Keep the lifespans of Access Tokens and ID Tokens short, as they remain valid after the session ends, see
  [lifespans](../../configuration/identity-providers/openid-connect/provider.md#lifespans).

## Discovery

The following provider discovery metadata relates to this functionality:

|       Attribute        |           Value            |
| :--------------------: | :------------------------: |
| `end_session_endpoint` | The [End Session] endpoint |

See the [Discoverable Endpoints](introduction.md#discoverable-endpoints) for the paths of the endpoints.

[OpenID Connect RP-Initiated Logout 1.0]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html
[OpenID Connect Session Management 1.0]: https://openid.net/specs/openid-connect-session-1_0.html
[OpenID Connect Front-Channel Logout 1.0]: https://openid.net/specs/openid-connect-frontchannel-1_0.html
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[End Session]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html#RPLogout
[post_logout_redirect_uris]: ../../configuration/identity-providers/openid-connect/clients.md#post_logout_redirect_uris
