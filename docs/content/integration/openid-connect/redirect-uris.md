---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Redirect URIs"
description: "A guide on the redirect URIs and post logout redirect URIs OpenID Connect 1.0 clients can use, including loopback addresses and private-use URI schemes."
summary: "An introduction into the redirect URIs which OpenID Connect 1.0 clients can use."
date: 2027-01-01T00:00:00+11:00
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

This guide describes the URIs which can be used in the [redirect_uris] and [post_logout_redirect_uris] options of a
registered OpenID Connect 1.0 client. The user is sent to one of the [redirect_uris] after they authorize the client,
and to one of the [post_logout_redirect_uris] after the client requests a logout.

## Rules

The same rules apply to both options except where noted in [Post Logout Redirect URIs](#post-logout-redirect-uris). A
URI which does not follow these rules is a configuration error, so Authelia will not start. Which URIs are permitted
depends on the [application_type] of the client:

|                              URI                              |                 `web`                 |             `native`            |
|:-------------------------------------------------------------:|:-------------------------------------:|:-------------------------------:|
|                         `https` scheme                        |                  Yes                  |               Yes               |
| `https` scheme with a [loopback address](#loopback-addresses) | Yes, unless it uses the implicit flow |               Yes               |
|  `http` scheme with a [loopback address](#loopback-addresses) |                   No                  |               Yes               |
|               `http` scheme with any other host               |                   No                  |                No               |
|       [Private-use URI scheme](#private-use-uri-schemes)      |                   No                  |               Yes               |
|                  [Out-of-band](#out-of-band)                  |                   No                  | Yes, if it is a [public] client |
|            [Forbidden schemes](#forbidden-schemes)            |                   No                  |                No               |

Every URI must also:

- Be absolute, i.e. include a scheme.
- Include a host if it has the `http` or `https` scheme.
- Not include a fragment, i.e. a `#` character.
- Not include a query parameter which is part of the response, such as `code`, `state`, or `iss`.

A requested URI must exactly match a registered URI, including the case. The only exception is the port of some
[loopback addresses](#loopback-addresses).

### Forbidden Schemes

The following schemes evaluate content rather than directing the user to an application, and are never permitted:

- `javascript`
- `vbscript`
- `data`
- `blob`
- `file`

## Application Types

When the [application_type] option is not configured it is `native` for a [public] client which has a redirect URI only
a native application can use and does not use the implicit flow. Otherwise it is `web`. This means a confidential client
must have it configured as `native` to use these redirect URIs.

### Web Applications

A `web` application runs on a web server, and should only use `https` URIs. When the client uses the implicit flow the
host must also not be a [loopback address](#loopback-addresses) as required by
[OpenID Connect Dynamic Client Registration 1.0](https://openid.net/specs/openid-connect-registration-1_0.html#ClientMetadata).

### Native Applications

A `native` application is installed on the device of the user, such as a desktop or mobile application. This type is
also required for a web application which shares a client with a mobile application or command line tool. These clients
can use any of the following URIs in addition to any other `https` URI:

|                         URI                          |              Example              |                        Port                       |
|:----------------------------------------------------:|:---------------------------------:|:-------------------------------------------------:|
| [Loopback address](#loopback-addresses) with `http`  |    `http://127.0.0.1/callback`    | Any port for a loopback IP address or `localhost` |
| [Loopback address](#loopback-addresses) with `https` | `https://127.0.0.1:8443/callback` |           Must match the registered port          |
|  [Private-use URI scheme](#private-use-uri-schemes)  |    `com.example.app:/callback`    |                   Not applicable                  |
|             [Out-of-band](#out-of-band)              |    `urn:ietf:wg:oauth:2.0:oob`    |                   Not applicable                  |

A `native` client can not use the implicit flow, and must use PKCE unless the [enforce_pkce] option is `never`.

## Loopback Addresses

A loopback address is a loopback IP address such as `127.0.0.1` or `[::1]`, `localhost`, or a name ending in
`.localhost`.

Any port is permitted in an authorization request when the [application_type] is `native`, the scheme is `http`, and the
host is a loopback IP address or `localhost`, as described by
[RFC8252 Section 7.3](https://datatracker.ietf.org/doc/html/rfc8252#section-7.3). For example the registered redirect URI
`http://127.0.0.1/callback` matches the requested redirect URI `http://127.0.0.1:51004/callback`. The port must exactly
match the registered port for every other loopback address, which includes those with the `https` scheme or a name
ending in `.localhost`.

We recommend using `127.0.0.1` or `[::1]` instead of a name, as the name may not resolve to the address the application
is listening on. A warning is logged at startup for a name with the `http` scheme when the [application_type] is
explicitly configured as `native`, and it's a configuration error when the [security profile](security-profiles.md) is
`fapi2`.

## Private-Use URI Schemes

A `native` client can use any scheme which is not a [forbidden scheme](#forbidden-schemes), such as `com.example.app` or
`myapp`.

Developers of an application should use a domain name under their control expressed in reverse order, such as
`com.example.app`, as described by
[RFC8252 Section 7.1](https://datatracker.ietf.org/doc/html/rfc8252#section-7.1). This prevents it from being the same
as the scheme of another application, which could otherwise receive the response. The scheme is chosen by the
application, so you should configure the one it uses.

## Out-of-Band

The special value `urn:ietf:wg:oauth:2.0:oob` is used by installed applications which can not receive a redirect. It can
only be used in the [redirect_uris] option of a [public] client which is a `native` application.

## Post Logout Redirect URIs

The [post_logout_redirect_uris] option has the following differences:

- The `http` scheme is not permitted for a [public] client, including with a
  [loopback address](#loopback-addresses), as required by
  [OpenID Connect RP-Initiated Logout 1.0](https://openid.net/specs/openid-connect-rpinitiated-1_0.html#ClientMetadata).
- The port must always exactly match the registered port.
- The only query parameter which is part of the response is `state`.
- The [out-of-band](#out-of-band) value can not be used.

[redirect_uris]: ../../configuration/identity-providers/openid-connect/clients.md#redirect_uris
[post_logout_redirect_uris]: ../../configuration/identity-providers/openid-connect/clients.md#post_logout_redirect_uris
[application_type]: ../../configuration/identity-providers/openid-connect/clients.md#application_type
[public]: ../../configuration/identity-providers/openid-connect/clients.md#public
[enforce_pkce]: ../../configuration/identity-providers/openid-connect/provider.md#enforce_pkce
