---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Session"
description: "Configuring the Authelia session cookies including the secret, cookie name, domain settings, expiration, inactivity timeout, and remember me duration."
summary: "Configuring the Session / Cookie settings."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 106100
toc: true
aliases:
  - /c/session
  - /docs/configuration/session/
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

**Authelia** relies on session cookies to authorize user access to various protected websites. This section configures
the session cookie behavior and the domains which Authelia can service authorization requests for.

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yml"}
session:
  secret: 'insecure_session_secret'
  storage: 'internal'
  name: 'authelia_session'
  same_site: 'lax'
  inactivity: '5m'
  expiration: '1h'
  remember_me: '1M'
  anonymous_expiration: '10m'
  cookies:
    - domain: '{{< sitevar name="domain" nojs="example.com" >}}'
      authelia_url: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      default_redirection_url: 'https://www.{{< sitevar name="domain" nojs="example.com" >}}'
      name: 'authelia_session'
      same_site: 'lax'
      inactivity: '5m'
      expiration: '1h'
      remember_me: '1d'
      anonymous_expiration: '10m'
      clear_site_data:
        - 'cache'
```

See the [Ending Sessions](../../reference/guides/ending-sessions.md) guide for what ends a session and what is signed out
as a result.

## Providers

Session data is persisted to one of two backends, selected with the [storage](#storage) option:

- `internal` (default): the configured [storage](../storage/introduction.md) provider. This is stateless when using the
  [PostgreSQL](../storage/postgres.md) or [MySQL](../storage/mysql.md) providers, and stateful when using the
  [SQLite](../storage/sqlite.md) provider.
- `cache`: the configured [cache](../cache/introduction.md) provider, which is one of [Redis](../cache/redis.md),
  [Redis Sentinel](../cache/redis-sentinel.md), or [Redis Cluster](../cache/redis-cluster.md) (stateless).

### Kubernetes or High Availability

It's important to note when picking a backend, the stateful backends are not recommended in High Availability
scenarios like Kubernetes. Each backend has a note beside it indicating it is _stateful_ or _stateless_ the stateless
backends are recommended. See [statelessness](../../overview/authorization/statelessness.md) for more information.

## Options

This section describes the individual configuration options.

### secret

{{< confkey type="string" required="situational" secret="yes" >}}

The secret used to derive the key which encrypts session data before it's persisted to the [storage](#storage) backend.

This option is required when [storage](#storage) is `cache`. When [storage](#storage) is `internal` and this option is
not configured, the storage [encryption_key](../storage/introduction.md#encryption_key) is used to derive the session
encryption key instead and a warning is logged. It's strongly recommended this option is explicitly configured
regardless, as changing the storage [encryption_key](../storage/introduction.md#encryption_key) would otherwise
invalidate every session.

It's **strongly recommended** this is a
[Random Alphanumeric String](../../reference/guides/generating-secure-values.md#generating-a-random-alphanumeric-string) with 64 or more
characters.

### storage

{{< confkey type="string" default="internal" required="no" >}}

The backend session data is persisted to. Must be one of `internal` or `cache`. See [Providers](#providers) for more
information about each backend.

### name

{{< confkey type="string" default="authelia_session" required="no" >}}

The default `name` value for all [cookies](#cookies) configurations.

### same_site

{{< confkey type="string" default="lax" required="no" >}}

The default `same_site` value for all `cookies` configurations. See the cookie [same_site](#same_site-1) option for
what this value applies to.

### inactivity

{{< confkey type="string,integer" syntax="duration" default="5 minutes" required="no" >}}

The default `inactivity` value for all [cookies](#cookies) configurations.

### expiration

{{< confkey type="string,integer" syntax="duration" default="1 hour" required="no" >}}

The default `expiration` value for all [cookies](#cookies) configurations.

### remember_me

{{< confkey type="string,integer" syntax="duration" default="1 month" required="no" >}}

The default `remember_me` value for all [cookies](#cookies) configurations.

### anonymous_expiration

{{< confkey type="string,integer" syntax="duration" default="10 minutes" required="no" >}}

The default `anonymous_expiration` value for all [cookies](#cookies) configurations.

### cookies

The list of specific cookie domains that Authelia is configured to handle. Domains not properly configured will
automatically be denied by Authelia. The list allows administrators to define multiple session cookie domain
configurations with individual settings.

Each cookie domain has a session of its own, so a user signs in to each of them separately and logging out only ends the
session of the domain they log out of. The user is informed of this when they log out and more than one domain is
configured. Signing out their other sessions in the settings, or changing their password, ends their sessions on every
domain.

#### domain

{{< confkey type="string" required="yes" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Browsers have rules regarding which cookie domains a website can write. In particular the
[Public Suffix List](https://publicsuffix.org/list/) usually contains domains which are not permitted.
{{< /callout >}}

The domain the session cookie is assigned to protect.

This value:

1. Must be standard use domain i.e. the hostname portion of a URL (exclude the port) which a globally trusted
   Certificate Authority is willing to issue X.509 Certificates for (the use of TLS is a strict requirement).
2. Must either be a valid suffix of or exactly match the hostname portion of the [authelia_url](#authelia_url).
3. Must include at least one domain segment i.e. period.
4. Must not exactly match a public suffix domain i.e. a domain on the [Public Suffix List] like `duckdns.org` and should
   instead be something like `example.duckdns.org` as browsers will refuse to set cookies at all for these domains.
   Consequently, if you have `example.duckdns.org` and `example-auth.duckdns.org` you cannot share cookies between these
   domains.
5. Must not be a special use domain like `localhost` as browsers do not allow sites to set the cookies Authelia
   requires to operate properly for these domains.

For example if Authelia is accessible via the URL
`https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` the
domain should be either
`{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` or
`{{< sitevar name="domain" nojs="example.com" >}}`.

[Public Suffix List]: https://publicsuffix.org/list/

#### authelia_url

{{< confkey type="string" required="yes" >}}

This is a required URL which is the root URL of your Authelia installation for this cookie domain which can
be used to generate the appropriate redirection URL when authentication is required. This URL must:

1. Be able to read and write cookies for the configured [domain](#domain).
2. Use the `https://` scheme.
3. Include the path if relevant (i.e. `https://{{< sitevar name="domain" nojs="example.com" >}}/authelia` rather than `https://{{< sitevar name="domain" nojs="example.com" >}}` if you're using
   the [server address option](../miscellaneous/server.md#address) of `authelia` to specify a subpath and if the
   Authelia portal is inaccessible from `https://{{< sitevar name="domain" nojs="example.com" >}}`).

The appropriate query parameter or header for your relevant proxy can override this behavior.

#### default_redirection_url

{{< confkey type="string" required="no" >}}

This is a completely optional URL which is used as the redirection location when visiting Authelia directly. This option
deprecates the global [default_redirection_url](../miscellaneous/introduction.md#default_redirection_url) option. This URL
must:

1. Be able to read and write cookies for the configured [domain](#domain).
2. Use the `https://` scheme.
3. Not be the same as the [authelia_url](#authelia_url)

If this option is absent you must use the appropriate query parameter or header for your relevant proxy.

#### anchor_remote_ip

{{< confkey type="structure" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
This option is only as reliable as the remote IP Authelia determines for each request. By default the remote IP is the
left most value of the `X-Forwarded-For` header when it's present, falling back to the IP of the connection, which is
only safe when every proxy overwrites this header rather than appending to a value supplied by the client. Otherwise a
client can present any remote IP it likes and this option provides no protection.

If any proxy appends to this header, configure the [trusted_proxies](../miscellaneous/server.md#trusted_proxies) option
with [walk_x_forwarded_for](../miscellaneous/server.md#walk_x_forwarded_for) enabled, so the remote IP is the right most
value which isn't a trusted proxy. Every proxy between the client and Authelia must be included in its networks, as a
proxy which isn't is treated as the client, which anchors every session it forwards to the network of that proxy.
{{< /callout >}}

Anchors sessions for this session cookie domain to the network of the remote IP they're first saved from. When a session
is used from a remote IP outside of that network it's destroyed, and the request continues with a new anonymous session,
which requires the user to authenticate again. This includes a session anchored to an IPv4 network being used from an
IPv6 address, and a session anchored to an IPv6 network being used from an IPv4 address.

Sessions are not anchored by default. They're only anchored when this section is configured, in which case any of the
options within it which are absent use their default value. For example the following anchors sessions using the default
value for both options:

```yaml {title="configuration.yml"}
session:
  cookies:
    - domain: '{{< sitevar name="domain" nojs="example.com" >}}'
      anchor_remote_ip: {}
```

The network a session is anchored to is recorded with the session. Changing the options within this section only affects
the sessions which are created afterwards, and removing this section stops the check from being performed for every
session.

Sessions which were created before this option was enabled aren't anchored to any network, and are destroyed the first
time they're used after it's enabled.

Users whose remote IP regularly changes to one in another network, such as users of mobile networks, will be required to
authenticate each time it changes.

##### ipv4_mask

{{< confkey type="integer" default="32" required="no" >}}

The prefix length of the network sessions are anchored to when the remote IP is an IPv4 address, which must be between
`1` and `32`. The default of `32` anchors sessions to the exact IPv4 address.

##### ipv6_mask

{{< confkey type="integer" default="64" required="no" >}}

The prefix length of the network sessions are anchored to when the remote IP is an IPv6 address, which must be between
`1` and `128`. The default of `64` anchors sessions to the network which is typically assigned to a single site, so that
users of IPv6 temporary addresses aren't required to authenticate each time their address changes. A value of `128`
anchors sessions to the exact IPv6 address.

#### clear_site_data

{{< confkey type="list(string)" default="cache" required="no" >}}

The types of data the browser is asked to clear when the user logs out, using the [Clear-Site-Data] header. This only
affects the browser which logs out, and has no effect in browsers which don't support the header or the type. Authelia
removes its own session cookies when the user logs out regardless of this option.

The following values are supported:

|   Value   |                      What the browser clears                      |
| :-------: | :---------------------------------------------------------------: |
|  `cache`  |         The cached responses of the [authelia_url] origin         |
| `cookies` | The cookies of the entire registrable domain, for every subdomain |
| `storage` |    The storage of the [authelia_url] origin, such as the theme    |

For example the following clears all of them:

```yaml {title="configuration.yml"}
session:
  cookies:
    - domain: '{{< sitevar name="domain" nojs="example.com" >}}'
      clear_site_data:
        - 'cache'
        - 'cookies'
        - 'storage'
```

An empty list i.e. `clear_site_data: []` prevents the header from being sent.

The `storage` value resets the preferences the browser remembers for the portal, such as the theme.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The `cookies` value isn't limited to Authelia or to the [domain](#domain). Logging out of
`{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` clears the
cookies of every application hosted on `{{< sitevar name="domain" nojs="example.com" >}}` and all of its subdomains,
including applications which aren't protected by Authelia and any other session cookie domain on the same registrable
domain.

Those applications aren't informed, so a session they keep on the server isn't ended. An application on the same
registrable domain which relies on its cookies to process an OpenID Connect Front-Channel Logout 1.0 request may no
longer receive them.
{{< /callout >}}

The cookies are kept when the user switches to another user during an OpenID Connect 1.0 authorization request
regardless of this option, as the request can't be continued without them.

[Clear-Site-Data]: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Clear-Site-Data
[authelia_url]: #authelia_url

#### name

{{< confkey type="string" required="no" >}}

_**Default Value:** This option takes its default value from the [name](#name) setting above._

The name the session cookies are derived from. By default this is set to the `name` value in the main session
configuration section. Authelia adds a prefix to every cookie name, so with the default value of `authelia_session` the
following cookies are issued:

- `__Host-Http-authelia_session`: the session cookie.
- `__Secure-authelia_session_authz`: the authorization cookie.
- `__Host-authelia_session_csrf`: the CSRF token cookie.
- `__Host-Http-authelia_session_ua`: the user agent binding cookie.
- `__Host-authelia_session_ua_state`: the user agent state cookie, which is only issued when [OpenID Connect 1.0 Session
  Management](../identity-providers/openid-connect/provider.md#session_management) is enabled.

The prefixes are added automatically, so this value must not start with `__Host-`, `__Secure-`, or `__Http-`. See
[same_site](#same_site-1) for what each cookie is used for.

#### same_site

{{< confkey type="string" required="no" >}}

_**Default Value:** This option takes its default value from the [same_site](#same_site) setting above._

Sets the SameSite value of the authorization cookie. This option is defined in lower-case. So for example if you want
to set it to `Strict`, the value in configuration needs to be `strict`.

Two cookies are issued for every session once the user has signed in:

- The session cookie, which uses the configured [name](#name-1) with the prefix `__Host-Http-`, for example
  `__Host-Http-authelia_session`. It is always issued with a SameSite value of Strict regardless of this option, and it
  is the only cookie the portal and the API accept. It is accepted on every endpoint except the [authorization
  endpoints] (`/api/authz/*` and the legacy `/api/verify`). It is host only, which means it is only sent to the
  [authelia_url](#authelia_url) host which serves the portal and is never sent to the protected applications. The
  `__Host-Http-` prefix instructs the browser to reject the cookie unless it is host only, HTTP only, and set by the
  server, so neither another host such as a sibling subdomain nor a script can replace it.
- The authorization cookie, which uses the configured name with the prefix `__Secure-` and the suffix `_authz`, for
  example `__Secure-authelia_session_authz`. It is scoped to the [domain](#domain) so it is the only session cookie
  sent to the protected applications. It is issued with the SameSite value configured here, and it is only accepted by
  the [authorization endpoints] used by your proxy
  (`/api/authz/*` and the legacy `/api/verify`) and by no other endpoint. It can't be
  used to sign in, to change credentials, or to perform any other action against the API. The only exception is that
  signing in or signing out without a session cookie ends the session the authorization cookie belongs to.

A third cookie, which uses the configured name with the prefix `__Host-` and the suffix `_csrf`, for example
`__Host-authelia_session_csrf`, delivers the CSRF token
of the session to the portal. It isn't used to identify the session and is only accepted alongside the session cookie, as the value of the
`X-CSRF-Token` header which the portal includes with requests that change state. It is always issued with a SameSite
value of Strict to the Authelia host alone, is readable by the portal so that it can include the token, and is
replaced whenever the session cookie is replaced. The `__Host-` prefix instructs the browser to reject the cookie unless
the Authelia host itself set it, so another host such as a sibling subdomain can't replace it.

A fourth cookie, the user agent binding cookie, uses the configured name with the prefix `__Host-Http-` and the suffix
`_ua`, for example `__Host-Http-authelia_session_ua`. It binds records which must only be completed by the browser
which created them, such as the consent sessions of OpenID Connect 1.0 authorization requests, to that browser. It
holds a random value which every such record the browser creates is bound to, and a record is only accepted from a
browser which presents the same value, so for example an authorization request started in one browser can't be
completed in another. The value is kept for as long as the browser holds the cookie, so a browser can have several
authorization requests in progress at once, for example in different tabs. It is issued with a SameSite value of Lax
so it's sent when the client returns the browser to Authelia, to the Authelia host alone, and expires an hour after the
most recent record was bound to it. It isn't used to identify the session or the user, and it isn't removed when the
user signs out.

A fifth cookie, the user agent state cookie, uses the configured name with the prefix `__Host-` and the suffix
`_ua_state`, for example `__Host-authelia_session_ua_state`. It is only issued when
[OpenID Connect 1.0 Session Management](../identity-providers/openid-connect/provider.md#session_management) is enabled.
It holds a keyed hash which changes when the user signs in or out, which the check session iframe compares to determine
if the login state changed. It is always issued with a SameSite value of None and is readable by scripts of the Authelia
host, as the iframe is loaded by other sites. It can't be used to identify the session or the user, or to access the
session, and it's replaced rather than removed when the user signs out. See the
[OpenID Connect 1.0 Sessions](../../integration/openid-connect/openid-connect-1.0-sessions.md#session-management) guide
for how it's used.

The session cookie is replaced whenever the authentication level of the session changes, such as after each
authentication step. The previous session cookie stops working as soon as it's replaced, so a browser which never
received the response that replaced it, for example because the page was reloaded while signing in, has to sign in
again.

The authorization cookie is linked to the session. It is replaced whenever the session cookie is replaced and stops
working as soon as the session is destroyed. When the session cookie is valid but the authorization cookie is missing
or no longer matches the session, Authelia issues the authorization cookie again the next time the user visits the
portal. The authorization cookie is never issued to a session the user hasn't signed in to, and when the session cookie
belongs to such a session, or to a session which no longer exists, Authelia instructs the browser to discard the
authorization cookie.

Requests to the authorization endpoints count as activity for the [inactivity](#inactivity-1) timeout in the same way as
requests to the portal, so the session is kept alive by whichever of the two cookies is in use. They never extend the
[expiration](#expiration-1) of the session and don't reissue either cookie. Both cookies are issued with a
lifetime of at least 30 days, or the [remember_me](#remember_me-1) or [expiration](#expiration-1) value when either is
longer. The cookies only identify the session: whether the session is still valid, including whether it has expired,
is decided by Authelia alone, so a cookie which outlives its session is simply rejected.

You can read about the SameSite cookie in detail on the
[MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Headers/Set-Cookie/SameSite). In short setting SameSite to Lax
is generally the most desirable option for Authelia. None is not recommended unless you absolutely know what you're
doing and trust all the protected apps. Strict prevents a user who follows a link from another site to a protected
application from being recognized until they navigate within the application.

Because the session cookie is always Strict, it is not sent when a user arrives at Authelia from another site, such
as an OpenID Connect 1.0 relying party hosted on a different site. Authelia handles this for authorization requests
by continuing the request from a page it serves itself, after which the session cookie is sent. This only applies
when the user's browser performs an ordinary page navigation to Authelia; a relying party which performs silent
renewal in a hidden frame from another site, or which makes the request by script from another site, still receives
the `login_required` error. See the
[OpenID Connect 1.0 frequently asked questions](../../integration/openid-connect/frequently-asked-questions.md#why-does-an-authorization-request-with-promptnone-return-login_required-when-the-user-is-signed-in)
for the details and the limits of this.

[authorization endpoints]: ../miscellaneous/server-endpoints-authz.md

#### inactivity

{{< confkey type="string,integer" syntax="duration" required="no" >}}

_**Default Value:** This option takes its default value from the [inactivity](#inactivity) setting above._

The period of time the user can be inactive for until the session is destroyed. Useful if you want long session timers
but don't want unused devices to be vulnerable. It doesn't apply to sessions where the remember me box was checked.

Any request which uses the session counts as activity, whether it uses the session cookie on the portal or the
authorization cookie on the [authorization endpoints], so both cookies stay usable for as long as either one is in use.
Activity never keeps the session beyond its [expiration](#expiration-1).

The session is retained by the [storage](#storage) for the inactivity period, and each time the session is used the
period starts again. To avoid writing to the [storage](#storage) on every request this only happens once the period has
moved on by a tenth of the inactivity value or of the [expiration](#expiration-1) value, whichever is lower, and no less
than one second, but never more than half of that value. As a result a session may end up to that much earlier than the
full inactivity period after its last use. A session which ends for inactivity is no longer returned by the
[storage](#storage), although its record may remain until expired sessions are removed, so it can't be distinguished
from a session which has expired or been destroyed. This is logged at the debug level when the session is next used.

#### expiration

{{< confkey type="string,integer" syntax="duration" required="no" >}}

_**Default Value:** This option takes its default value from the [expiration](#expiration) setting above._

The period of time before the session is destroyed. It is extended whenever the portal saves the session, such as
when the user signs in, but never by activity alone, including requests to the authorization endpoints, so a user who
only uses protected applications is asked to sign in again once it elapses. Use [inactivity](#inactivity-1) to end sessions which are no
longer being used. The cookies themselves are issued with a longer lifetime, see [same_site](#same_site-1) for more
information. This is overridden by [remember_me](#remember_me) when the remember me box is checked.

#### remember_me

{{< confkey type="string,integer" syntax="duration" required="no" >}}

_**Default Value:** This option takes its default value from the [remember_me](#remember_me) setting above._

The period of time before the session is destroyed when the remember me box is checked. Setting
this to `-1` disables this feature entirely for this session cookie domain.

It should be noted that the Passkey Login Flow currently requires remembering sessions if enabled. This is because the
WebAuthn dialog is disruptive to the UI control, and several future features including Conditional Mediation and
essentially OpenID Connect 1.0 Relying Party logins feel clunky having to click the checkbox first.

As such the ability to control the remembered state in these scenarios will come as a feature which changes how
remember me operates today, where it will be a question asked of the user just after they complete any initial login.

#### anonymous_expiration

{{< confkey type="string,integer" syntax="duration" required="no" >}}

_**Default Value:** This option takes its default value from the [anonymous_expiration](#anonymous_expiration) setting
above._

The period of time before a session which does not belong to a user expires and is removed from the [storage](#storage)
backend. Anonymous sessions are only persisted when they hold state which must survive between requests, such as an
in-progress passkey login or password reset, and are otherwise never written to the [storage](#storage) backend.

#### federation

{{< confkey type="structure" required="no" >}}

Opt-in cross-domain session federation for this session cookie domain. It is disabled by default. When enabled, the
login screen displays a button that redirects the browser to another configured Authelia URL to authenticate. When
[auto_redirect](#auto_redirect) is enabled, unauthenticated browsers visiting the portal root are redirected
automatically instead. After the upstream Authelia instance verifies the user's session it redirects back with a
short-lived, single-use code. The callback consumes the code atomically and creates a separate local session for this
cookie domain; it never copies or reuses the upstream session token, and the upstream session is not changed.

This feature is supported with a single Authelia instance. The single-use code store is in-process, so codes are
not shared between multiple Authelia instances.

The flow requires HTTPS on both the upstream and federated domains. The callback verifies a signed, host-only,
`HttpOnly`, `Secure`, `SameSite=Lax` state cookie and rejects untrusted post-authentication redirect targets. The
federation code is included in a redirect URL for a single use and is never accompanied by a raw session token.

Example configuration where `example2.com` delegates authentication to the primary `example.com` domain:

```yaml {title="configuration.yml"}
session:
  secret: 'insecure_session_secret'
  cookies:
    - domain: 'example.com'
      authelia_url: 'https://auth.example.com'
    - domain: 'example2.com'
      authelia_url: 'https://auth.example2.com'
      default_redirection_url: 'https://www.example2.com'
      federation:
        enabled: true
        auto_redirect: false
        upstream_authelia_url: 'https://auth.example.com'
        callback_path: '/api/authz/federation/callback'
        code_ttl: '30s'
        allowed_redirect_domains:
          - 'app.example2.com'
```

##### enabled

{{< confkey type="boolean" default="false" required="no" >}}

Enables cross-domain session federation for this session cookie domain. When disabled or absent, this domain does
not initiate or accept federation and none of the other federation options are validated or used.

##### auto_redirect

{{< confkey type="boolean" default="false" required="no" >}}

When `false` (the default), the login screen displays a button that starts the redirect to
[upstream_authelia_url](#upstream_authelia_url) via `/api/authz/federation/start`. When `true`, unauthenticated
browsers visiting the portal root on this domain are redirected automatically to the upstream Authelia URL.

##### upstream_authelia_url

{{< confkey type="string" required="situational" >}}

The [authelia_url](#authelia_url) of another configured session cookie domain which authenticates users for this
federated domain. This option is required when [enabled](#enabled) is true. It must:

1. Use the `https://` scheme and be an absolute URL.
2. Exactly match the `authelia_url` of another configured session cookie.
3. Not reference this same session cookie configuration, and not reference a session cookie which itself has
   federation enabled. Federation chains are not permitted.

##### callback_path

{{< confkey type="string" default="/api/authz/federation/callback" required="no" >}}

The absolute path on this domain's [authelia_url](#authelia_url) which receives the federation callback. It must
start with `/` and must not contain a query string or fragment. The default is
`/api/authz/federation/callback`. Authelia registers the callback route automatically for the default path and for
each path configured by an enabled federation domain.

##### code_ttl

{{< confkey type="string,integer" syntax="duration" default="30 seconds" required="no" >}}

The lifetime of a single-use federation code. It must be between 5 seconds and 120 seconds. Codes are stored as
irreversible hashes and can only be consumed once; expired, replayed, and unknown codes are rejected. The default is
`30s`.

##### allowed_redirect_domains

{{< confkey type="list(string)" required="no" >}}

An optional list which further restricts post-authentication redirection targets to the listed domains. Each entry
must be a valid hostname within the [domain](#domain) scope of this session cookie configuration, and each
redirection target must still use `https://` and be within this cookie domain's scope. When the list is empty, any
hostname within the cookie domain's scope is accepted. When it's configured, the target's hostname must match one of
the listed domains or be a subdomain of one of them.
This restriction applies to explicit redirect targets; the configured `default_redirection_url` does not need to match
the allowlist.

## Security

Configuration of this section has an impact on security. You should read notes in
[security measures](../../overview/security/measures.md#session-security) for more information.
