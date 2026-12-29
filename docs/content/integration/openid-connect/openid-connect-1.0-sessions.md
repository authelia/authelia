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

Authelia implements [OpenID Connect RP-Initiated Logout 1.0], [OpenID Connect Back-Channel Logout 1.0],
[OpenID Connect Front-Channel Logout 1.0], and [OpenID Connect Session Management 1.0]. Together these allow a client to
ask Authelia to log the End-User out, allow Authelia to tell clients that the End-User logged out, and allow a client to
detect that the login state of the End-User changed.

[RP-Initiated Logout](#rp-initiated-logout) and [Back-Channel Logout](#back-channel-logout) are the recommended
mechanisms. [Front-Channel Logout](#front-channel-logout) and [Session Management](#session-management) rely on the
browser loading Authelia or the client in a third-party iframe, which browsers increasingly restrict by blocking
third-party cookies, so they are discouraged and should only be used when a client supports neither of the recommended
mechanisms. See [Recommendations](#recommendations).

See the [Ending Sessions](../../reference/guides/ending-sessions.md) guide for a summary of which actions end a session
and which applications keep their access.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Each client manages its own session, which Authelia has no control over. These mechanisms notify a client that the
End-User's session with Authelia ended, and each client decides how to act on that notification. Authelia makes a best
effort attempt to notify every client which participated in a session, but a client may be unreachable, may not support
any of these mechanisms, or may not end its own session when notified. Access Tokens and ID Tokens which were already
issued are not revoked by a logout and remain valid until they expire, except that
[signing out everywhere](#sign-out-everywhere) also revokes the Access Tokens.
{{< /callout >}}

## Sessions

An OpenID Connect session is linked to the Authelia session of the End-User which was used to authorize the client. A
client participates in an OpenID Connect session once it has been issued an ID Token for it, i.e. once it has been
granted the `openid` scope during an authorization. Every ID Token issued for a session includes the `sid` claim which
identifies the session, and the same value identifies the session in the Logout Tokens and Front-Channel Logout requests
sent to that client.

The following table summarizes how each mechanism functions:

|                   Mechanism                   | Initiated By  | Delivered By | Requires the Browser |       Notifies When a Session Expires        |                                Configuration                                | Recommended |
| :-------------------------------------------: | :-----------: | :----------: | :------------------: | :------------------------------------------: | :-------------------------------------------------------------------------: | :---------: |
|  [RP-Initiated Logout](#rp-initiated-logout)  | Relying Party |   Browser    |         Yes          |                    _N/A_                     |                         [post_logout_redirect_uris]                         |     Yes     |
|  [Back-Channel Logout](#back-channel-logout)  |   Authelia    |   Authelia   |          No          |                     Yes                      | [backchannel_logout_uri], [backchannel_logout][provider backchannel_logout] |     Yes     |
| [Front-Channel Logout](#front-channel-logout) |   Authelia    |   Browser    |         Yes          |                      No                      |                          [frontchannel_logout_uri]                          |     No      |
|   [Session Management](#session-management)   | Relying Party |   Browser    |         Yes          | Not until the browser next reads the session |                            [session_management]                             |     No      |

### Refresh Tokens

A refresh token is either offline or online. An offline refresh token is issued to a grant with the `offline_access` or
`offline` scope and remains valid after the End-User logs out until it expires or is revoked by the client. An online
refresh token is issued to a grant with the [online_access](openid-connect-1.0-claims.md#online_access) scope instead,
including to OAuth 2.0 grants which weren't granted the `openid` scope, and a grant can't have both. It lets the client
keep its access token fresh for the lifetime of the End-User's session. A refresh token obtained by refreshing a token
issued for a session belongs to the same session and is of the same kind as the grant, even when the `scope` parameter
of the refresh request omits the `offline_access`, `offline`, and `online_access` scopes.

See [ADR4](../../reference/architecture-decision-log/4.md) for why an offline refresh token is retained when the End-User
logs out, and what does revoke it.

### Session Termination

When the End-User logs out of Authelia, either directly or via the [End Session] endpoint, Authelia attempts to end the
OpenID Connect sessions they participated in. A Logout Token is queued for every client configured with a
[backchannel_logout_uri] which was issued an ID Token for the session, as described by
[Back-Channel Logout](#back-channel-logout), and the online refresh tokens issued for the session are revoked.

Once a session has ended, its online refresh tokens are no longer accepted, and the authorization codes and device codes
issued for it are no longer exchanged, including those of grants with the `offline_access` or `offline` scope. The ended
session is recorded until every authorization code and device code which may have been issued for it has expired, and
its online refresh tokens are revoked again shortly after it ended and once more when the record expires, so a refresh
token issued by a request which was in progress when it ended is also revoked. A failed revocation is retried.

When the `id_token_hint` of a logout request identifies an OpenID Connect session of the same End-User which outlived
the Authelia session it was issued for, Authelia also attempts to end that session, and queues a Logout Token for the
requesting client when it's still registered and configured with a [backchannel_logout_uri].

Sessions which end other than by the End-User logging out, such as by expiring, through inactivity, by being destroyed
by a security check, or when the End-User signs in again and their previous session is replaced, are handled in the same
way once Authelia determines that the session no longer exists, which it checks every 5 minutes. Until then the OpenID
Connect sessions, including their online refresh tokens, may remain usable for up to about 5 minutes after the session
ended. When the End-User changes their own password their other sessions are ended straight away instead, and they can
choose to [sign out everywhere](#sign-out-everywhere). The same applies when they sign out their other sessions in the
settings, and when they reset their password unless they have a second factor method or Authelia can't determine if they
do, see [Resetting a Password](../../reference/guides/ending-sessions.md#resetting-a-password). Likewise all of their sessions are ended
straight away when an administrator deletes them or changes their password.

Authelia also checks every 5 minutes whether each user with an OpenID Connect session or a usable refresh token still
exists in the authentication backend, where a user who is disabled is treated as not existing. The sessions of a user are
ended the first time they don't exist, and their Access Tokens and the refresh tokens granted with the `offline_access`
scope are revoked once they haven't existed for 3 checks in a row. Refresh tokens are always refused while the user
doesn't exist, however once revoked they also can't be used if the user is enabled again. A failure to reach the
authentication backend is never treated as a user not existing, and when 3 or more users don't exist and none do these
tokens are retained until a check finds a user which exists, as this is more likely to be a problem with the
configuration of the authentication backend. A user who has no session or usable refresh token left by then is no longer
checked, so their Access Tokens expire rather than being revoked. The checks aren't performed when the
[refresh_interval](../../configuration/first-factor/introduction.md#refresh_interval) is `disable`.

As a session is determined to no longer exist when it's absent from the
[session provider](../../configuration/session/introduction.md#providers), a
[cache](../../configuration/cache/introduction.md) used as the session provider should not be configured to evict keys
or to discard them on restart, and every instance of Authelia must use the same stateless session provider, otherwise
End-Users may be signed out of their clients while they're still using them.

Tokens issued before upgrading to a version which supports this functionality are not linked to a session, so they
remain valid until they expire.

### Sign Out Everywhere

The End-User can choose to sign out everywhere in the settings, either when they change their password or when they sign
out their other sessions. In addition to ending their other sessions, this revokes all of their refresh tokens including
those granted with the `offline_access` scope, all of their Access Tokens, and any consent they chose to have remembered.
It then signs them out in their browser which performs the [Front-Channel Logout](#front-channel-logout) for the session
they're using.

As their remembered consent is revoked, the End-User is asked for consent again the next time each client which requires
it requests authorization. The remembered consent is revoked in every case below where the refresh tokens granted with the
`offline_access` scope are revoked.

A revoked Access Token is refused by Authelia, including by the introspection and userinfo endpoints. A Resource Server
which validates a [JWT Access Token](../../configuration/identity-providers/openid-connect/clients.md#access_token_signed_response_alg)
itself rather than introspecting it can't determine that it was revoked, and may accept it until it expires.

An End-User who resets their password and has no second factor method is treated in the same way, i.e. all of their
refresh tokens and Access Tokens are revoked in addition to ending their other sessions. The Access Tokens and the
refresh tokens granted with the `offline_access` scope of an End-User who has a second factor method are retained, as a
reset only proves access to their mailbox. They're offered to sign in and sign out everywhere instead.

An administrator who signs out a user, or changes their password, always ends all of their sessions, and can also choose
to sign the user out everywhere, which revokes all of their refresh tokens and Access Tokens in the same way.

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

The logout page of the portal, i.e. `/logout`, logs the End-User out without asking when it's opened directly, or by an
application on the same site as the portal such as one protected by Authelia. When any other site opens it the End-User
is asked to confirm the logout first, which relies on the browser sending the `Sec-Fetch-Site` header.

A request to the [End Session] endpoint can be confirmed for 5 minutes. After this, or once it has been used, the End-User is told that it's no
longer valid, and can still choose to log out but is not redirected to the `post_logout_redirect_uri`.

An End-User who cancels the request remains logged in and is not redirected automatically, as the client may have already
ended its own session. When the request had a trusted `id_token_hint` and a `post_logout_redirect_uri` which uses the
`https` or `http` scheme, they're offered a link to the root of the host of that URI instead.

### Mismatched Sessions

When the End-User is logged in, a request with an `id_token_hint` issued to another End-User, or identifying another
logged in session, is declined: the End-User is told that the request was made for another account or session, and is
asked to confirm an ordinary logout of their own session, after which they are not redirected to the
`post_logout_redirect_uri`. When the End-User is not logged in, for example because their
session already expired, confirming the logout only redirects them to the `post_logout_redirect_uri` and doesn't end any
other session, as an ID Token alone does not prove the browser belongs to the End-User it was issued to.

## Back-Channel Logout

[OpenID Connect Back-Channel Logout 1.0] allows Authelia to notify a client that a session ended by making a request
directly to the client, without involving the browser of the End-User. When a session ends, Authelia attempts to send
every participating client configured with a [backchannel_logout_uri] its own Logout Token, which includes the `sid`
claim of the ID Tokens it was issued. The Logout Tokens are queued straight away when the End-User logs out, when their
other sessions are ended by changing or resetting their own password or from the settings, or when an administrator
deletes them or changes their password, and within a few minutes when the session ends in any other way, see
[Session Termination](#session-termination).

### Delivery

The Logout Tokens are delivered in the background, so they don't delay or prevent the logout. They're recorded in the
[storage](../../configuration/storage/introduction.md) in the same transaction that ends the session, so their delivery
is attempted even if Authelia restarts, and can be performed by any instance. If the session can't be ended during the
logout because the storage is unavailable, Authelia attempts to end it later as if it had expired and queues its Logout
Tokens then.

A delivery which fails because the client can't be reached, is rate limiting, or responds with a server error is retried
with an increasing delay, from one minute up to one hour, for up to 24 hours, and each attempt is sent a newly generated
Logout Token so it hasn't expired when it's sent. A delivery which the client rejects with any other error is not
retried. Failed deliveries are logged and don't prevent the other clients being notified. Once the retries are exhausted
the client is not notified.

A client may receive more than one Logout Token for the same session, for example when the session ended in the
background and the client later sends a logout request with an `id_token_hint` for it. As described by
[OpenID Connect Back-Channel Logout 1.0], a client which receives a Logout Token for a session it has already logged out
treats it as a successful logout.

The [backchannel_logout](../../configuration/identity-providers/openid-connect/provider.md#backchannel_logout) options
configure the lifespan of the Logout Tokens and how many are delivered at the same time, including how the deliveries
are shared between clients so a client which doesn't respond doesn't hold up the others.

### Reachability

Only clients which Authelia can make a request to can be notified, which are usually web applications with a server side
component. A client such as a native or single page application which only runs on the End-User's device has no URI
Authelia can reach, so it can't be notified by this mechanism. The
[special_use_address_guard](../../configuration/identity-providers/openid-connect/provider.md#special_use_address_guard)
applies to the deliveries, so a client reachable at a loopback or private address must be permitted by it. A delivery
refused by it is not retried.

## Front-Channel Logout

{{< callout context="caution" title="Discouraged" icon="outline/alert-triangle" >}}
Front-Channel Logout is discouraged. It depends on the browser of the End-User loading the client in a third-party
iframe, which browsers that block third-party cookies prevent from functioning, and it can't notify clients of sessions
which end without the End-User signing out in the browser. Use [Back-Channel Logout](#back-channel-logout) instead, and
only configure Front-Channel Logout for a client which doesn't support Back-Channel Logout.
{{< /callout >}}

[OpenID Connect Front-Channel Logout 1.0] allows Authelia to notify a client that a session ended by having the browser of
the End-User load a URI of the client, which allows the client to clear its own session cookies. When the End-User signs
out in their browser, either via the Authelia portal, by switching user, or via the [End Session] endpoint, the sign out
page loads the [frontchannel_logout_uri] of each participating client in a hidden iframe, and redirects the End-User
once every iframe has loaded. When an iframe hasn't loaded after 5 seconds the page tells the End-User which hosts didn't
respond and that they may still be signed in to them, and redirects the End-User 4 seconds later or once the remaining
iframes load, whichever comes first. When [frontchannel_logout_session_required] is `true` the `iss` and `sid` query
parameters are added to the URI, where the `sid` is the same value as the `sid` claim of the ID Tokens issued to that
client.

Front-Channel Logout only occurs when the End-User signs out in the browser. Sessions which end by expiring, through
inactivity, or by being revoked have no browser to load the iframes, so their clients are only notified by
[Back-Channel Logout](#back-channel-logout).

As the notification depends on the browser, Authelia can't determine whether the client received it or ended its
session. The End-User is only told about a client which didn't respond at all. A client which responds but can't end its
session, for example because the browser blocks its cookies, is indistinguishable from one which did.

### Redirects

The browser applies the `frame-src` directive of the Content-Security-Policy to every redirect within the iframe, so the
[frontchannel_logout_uri] must respond without redirecting to a different origin, for example from `https://example.com`
to `https://www.example.com` or to a separate single sign-on host. Such a redirect is blocked by the browser, and the
client isn't notified even though the sign out page proceeds as normal. Redirects to the same origin are not affected.

### Third-Party Cookies

Browsers which block third-party cookies may prevent a client from clearing its session within the iframe, as the
request is made in a third-party context.

### Content Security Policy

The origin of every client configured with a [frontchannel_logout_uri] is added to the `frame-src` directive of the
Content-Security-Policy of the sign out page; on every other page the directive remains `'none'`. The sign out page is
served before the session of the End-User is known, so these origins are visible to anyone who requests it, including
visitors who aren't signed in. These origins are not secret, as each is the origin of one of the client's
[redirect_uris](../../configuration/identity-providers/openid-connect/clients.md#redirect_uris) which the browser of
every End-User of the client is sent to.

A custom [csp_template](../../configuration/miscellaneous/server.md#csp_template) must use the
`${OIDC_CLIENT_FRONTCHANNEL_LOGOUT_URIS}` placeholder as the entire value of the `frame-src` directive for Front-Channel
Logout to function, as the placeholder expands to `'none'` when no origins are applicable.

For these reasons [Back-Channel Logout](#back-channel-logout) is recommended instead of Front-Channel Logout.

## Session Management

{{< callout context="caution" title="Discouraged" icon="outline/alert-triangle" >}}
Session Management is discouraged. It depends on the browser of the End-User loading Authelia in a third-party iframe
and reading a cookie within it, which browsers that block third-party cookies prevent from functioning, and it doesn't
report a session which expires or is revoked until the browser next reads the session. Use
[Back-Channel Logout](#back-channel-logout) to be notified when a session ends, and
[RP-Initiated Logout](#rp-initiated-logout) to log the End-User out, instead.
{{< /callout >}}

[OpenID Connect Session Management 1.0] allows a client to detect that the login state of the End-User changed without
redirecting them. It is not enabled by default, see
[session_management](../../configuration/identity-providers/openid-connect/provider.md#session_management).

When enabled, authorization responses to requests with the `openid` scope include the `session_state` parameter, unless
the `redirect_uri` has no host, such as the private-use redirect URI `com.example.app:/callback` of a native
application, as it has no origin the parameter can be calculated for. The client loads the [Check Session] endpoint in a
hidden iframe and periodically sends it a message containing the client identifier and the `session_state` separated by
a space. The iframe responds with one of the following values:

|   Value   |                                                      Meaning                                                       |
| :-------: | :----------------------------------------------------------------------------------------------------------------: |
| unchanged |                         The login state is the same as when the `session_state` was issued                         |
|  changed  | The login state changed, and the client should make an Authorization Request with the `prompt` parameter of `none` |
|   error   |                                      The login state could not be determined                                       |

A client must treat `error` as the login state being unknown. It must not make another Authorization Request or sign the
End-User out because of it, as the same response is likely to be received again which leads to a loop.

The Authorization Request with the `prompt` parameter of `none` must be made by redirecting the browser when the client
is on a different site to Authelia. The session cookie isn't sent when it's made in a hidden iframe on another site, so
the response is always the `login_required` error even when the End-User is signed in.

The iframe only responds about a client to the origins of the `redirect_uris` registered for that client. The requests
it makes to determine this are subject to the
[openid_connect_check_session](../../configuration/miscellaneous/server-endpoint-rate-limits.md#openid_connect_check_session)
rate limit, which only counts the requests where the origin isn't one of them.

### User Agent State Cookie

The iframe determines the login state from the user agent state cookie, which is issued beside the
[session cookies](../../configuration/session/introduction.md#same_site-1) and named with the suffix `_ua_state`. It
holds a keyed hash which changes when the End-User signs in or out. The hash is keyed with the session CSRF HMAC key, so
[rotating that key](../../reference/cli/authelia/authelia_storage_encryption_rotate_hmac_session-csrf.md) causes every
client to observe a change once. It is always issued with a SameSite value of None and is readable by scripts of the
Authelia host, as the iframe is loaded by other sites. It can't be used to identify the session or the End-User, or to
access the session, and it's replaced rather than removed when the End-User signs out.

### Limitations

The following limitations apply:

- A session which expires or is revoked reports `unchanged` until the browser next makes a request which reads the
  session, such as loading the Authelia portal, as the iframe only reads a cookie in the browser. Loading the iframe
  doesn't read the session. A request which carries the session cookie updates it unless reading the session fails, for
  example because the storage is unavailable. A request which doesn't carry the session cookie only updates it when the
  browser indicates with the `Sec-Fetch-Site` and `Sec-Fetch-Dest` headers that the request was made by the End-User or
  by Authelia itself and isn't for a frame, as the browser may otherwise have withheld the session cookie. The exception
  is an Authorization Request which carries neither cookie, which is always issued a signed out value so the
  `session_state` can be calculated, even when the End-User is signed in. Requests from other sites never carry the
  session cookie.
- The cookie read by the iframe expires with the session cookie when the End-User is signed in, or after 30 days when
  they're signed out. Once it has expired, or been removed, the iframe reports `error` until the browser next makes a
  request which updates it as described above, which issues it again.
- Browsers which block third-party cookies report `error` for every client which is on a different site to Authelia.
- A reverse proxy which adds its own framing headers, such as `X-Frame-Options`, to the responses of Authelia prevents
  the iframe from loading.

For these reasons [Back-Channel Logout](#back-channel-logout) is recommended instead of Session Management, as it
doesn't depend on the browser or its cookies.

## Recommendations

- Configure a [backchannel_logout_uri] for every client which supports it and which Authelia can reach, as it doesn't
  depend on the browser of the End-User and it's the only mechanism which notifies clients of sessions which expire or
  end without the End-User signing out in the browser.
- Configure [post_logout_redirect_uris] for every client which supports [RP-Initiated Logout](#rp-initiated-logout), so
  the client can log the End-User out of Authelia when they log out of the client and return them to it afterwards.
- Avoid [Front-Channel Logout](#front-channel-logout), and only configure a [frontchannel_logout_uri] for a client which
  doesn't support [Back-Channel Logout](#back-channel-logout), accepting that it may not function in browsers which
  block third-party cookies.
- Leave [session_management] disabled unless a client requires it and supports neither of the recommended mechanisms,
  as it may not function in browsers which block third-party cookies.
- Use the [online_access](openid-connect-1.0-claims.md#online_access) scope rather than the `offline_access` scope for
  clients which should lose access when the End-User logs out.
- Keep the lifespans of Access Tokens and ID Tokens short, as they remain valid after the session ends, see
  [lifespans](../../configuration/identity-providers/openid-connect/provider.md#lifespans).

## Discovery

The following provider discovery metadata relates to this functionality:

|                Attribute                |                                  Value                                  |
| :-------------------------------------: | :---------------------------------------------------------------------: |
|         `end_session_endpoint`          |                       The [End Session] endpoint                        |
|     `backchannel_logout_supported`      |                                 `true`                                  |
| `backchannel_logout_session_supported`  |                                 `true`                                  |
|     `frontchannel_logout_supported`     |                                 `true`                                  |
| `frontchannel_logout_session_supported` |                                 `true`                                  |
|         `check_session_iframe`          | The [Check Session] endpoint, only when [session_management] is enabled |

See the [Discoverable Endpoints](introduction.md#discoverable-endpoints) for the paths of the endpoints.

[OpenID Connect RP-Initiated Logout 1.0]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html
[OpenID Connect Session Management 1.0]: https://openid.net/specs/openid-connect-session-1_0.html
[OpenID Connect Front-Channel Logout 1.0]: https://openid.net/specs/openid-connect-frontchannel-1_0.html
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[End Session]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html#RPLogout
[Check Session]: https://openid.net/specs/openid-connect-session-1_0.html#OPiframe
[post_logout_redirect_uris]: ../../configuration/identity-providers/openid-connect/clients.md#post_logout_redirect_uris
[backchannel_logout_uri]: ../../configuration/identity-providers/openid-connect/clients.md#backchannel_logout_uri
[frontchannel_logout_uri]: ../../configuration/identity-providers/openid-connect/clients.md#frontchannel_logout_uri
[frontchannel_logout_session_required]: ../../configuration/identity-providers/openid-connect/clients.md#frontchannel_logout_session_required
[provider backchannel_logout]: ../../configuration/identity-providers/openid-connect/provider.md#backchannel_logout
[session_management]: ../../configuration/identity-providers/openid-connect/provider.md#session_management
