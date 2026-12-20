---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Server Authz Endpoints"
description: "Configuring the Authelia server authorization endpoints including ForwardAuth, ExtAuthz, AuthRequest, and Legacy implementations with authentication strategies."
summary: "Authelia supports several authorization endpoints on the internal web server. This section describes how to configure and tune them."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
menu:
configuration:
parent: "miscellaneous"
weight: 199210
toc: true
aliases:
  - /c/authz
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

## Configuration

{{< config-alert-example >}}

```yaml {title=configuration.yaml}
server:
  endpoints:
    authz:
      forward-auth:
        implementation: 'ForwardAuth'
        headers:
          Remote-User:
            user_attribute: 'username'
          Remote-Groups:
            user_attribute: 'groups'
          Remote-Name:
            user_attribute: 'display_name'
          Remote-Email:
            user_attribute: 'email'
        authn_strategies:
          - name: 'HeaderAuthorization'
            schemes:
              - 'Basic'
            scheme_basic_cache_lifespan: 0
          - name: 'CookieSession'
        uri_parser: 'default'
      ext-authz:
        implementation: 'ExtAuthz'
        headers:
          Remote-User:
            user_attribute: 'username'
          Remote-Groups:
            user_attribute: 'groups'
          Remote-Name:
            user_attribute: 'display_name'
          Remote-Email:
            user_attribute: 'email'
        authn_strategies:
          - name: 'HeaderAuthorization'
            schemes:
              - 'Basic'
            scheme_basic_cache_lifespan: 0
          - name: 'CookieSession'
      auth-request:
        implementation: 'AuthRequest'
        headers:
          Remote-User:
            user_attribute: 'username'
          Remote-Groups:
            user_attribute: 'groups'
          Remote-Name:
            user_attribute: 'display_name'
          Remote-Email:
            user_attribute: 'email'
        authn_strategies:
          - name: 'HeaderAuthorization'
            schemes:
              - 'Basic'
            scheme_basic_cache_lifespan: 0
          - name: 'CookieSession'
      legacy:
        implementation: 'Legacy'
```

## name

{{< confkey type="string" required="yes" >}}

The first level under the `authz` directive is the name of the endpoint. In the example these names are `forward-auth`,
`ext-authz`, `auth-request`, and `legacy`.

The name correlates with the path of the endpoint. All endpoints start with `/api/authz/`, and end with the name. In the
example the `forward-auth` endpoint has a full path of `/api/authz/forward-auth`.

Valid characters for the name are alphanumeric as well as `-`, `_`, and `/`. They MUST start AND end with an
alphanumeric character.

### implementation

{{< confkey type="string" required="yes" >}}

The underlying implementation for the endpoint. Valid case-sensitive values are `ForwardAuth`, `ExtAuthz`,
`AuthRequest`, and `Legacy`. Read more about the implementations in the
[reference guide](../../reference/guides/proxy-authorization.md#implementations).

### disable_access_denied_redirect

{{< confkey type="boolean" default="false" required="no" >}}

Disables redirecting users who are denied by an access control rule to the access denied page, responding with the
[403 Forbidden](https://developer.mozilla.org/en-US/docs/Web/HTTP/Status/403) status instead. This restores the
behavior from before the access denied page existed, and is useful for an endpoint which predominantly serves API
clients. It has no effect on the `Legacy` implementation which always responds with the
[403 Forbidden](https://developer.mozilla.org/en-US/docs/Web/HTTP/Status/403) status.

### headers

{{< confkey type="dictionary(object)" required="no" >}}

The headers value contains a dictionary where the dictionary key is the header name and the dictionary value is an
object which determines the header value.

The header name must only contain valid header name characters, and must not be a standard or otherwise reserved header
such as `Content-Type`, `Location`, `Set-Cookie`, `WWW-Authenticate`, or any of the `Access-Control-*`, `X-Forwarded-*`,
and `X-Original-*` headers. As header names are case-insensitive the same header must not be configured more than once
in differing cases.

Configuring this option replaces the default headers entirely, so the `Remote-User`, `Remote-Groups`, `Remote-Name`, and
`Remote-Email` headers must be included if they are still required.

#### user_attribute

{{< confkey type="string" required="yes" >}}

The user attribute to derive the header value from. This attribute can be one available from the authentication backend
or one determined via the [User Attribute Definitions](../definitions/user-attributes.md). Attribute names which are not
known to Authelia, and attributes which are not mapped by the configured authentication backend, cause a startup error.

Attributes which resolve to a list are joined with a comma.

### authn_strategies

{{< confkey type="list" required="no" >}}

A list of authentication strategies and their configuration options. These strategies are in order, and the first one
which succeeds is used. Failures other than lacking the sufficient information in the request to perform the strategy
immediately short-circuit the authentication, otherwise the next strategy in the list is attempted.

#### name

{{< confkey type="string" required="yes" >}}

The name of the strategy. Valid case-sensitive values are `CookieSession`, `HeaderAuthorization`,
`HeaderProxyAuthorization`, `HeaderAuthRequestProxyAuthorization`, and `HeaderLegacy`. Read more about the strategies in
the [reference guide](../../reference/guides/proxy-authorization.md#authn-strategies).

#### schemes

{{< confkey type="list(string)" default="Basic" required="no" >}}

The list of schemes allowed on this endpoint. Options are `Basic`, `Bearer`, and `DPoP`. This option is only applicable
to the `HeaderAuthorization`, `HeaderProxyAuthorization`, and `HeaderAuthRequestProxyAuthorization` strategies and
unavailable with the `legacy` endpoint which only uses `Basic`.

The `Bearer` and `DPoP` schemes both present an OAuth 2.0 Access Token issued by the
[OpenID Connect 1.0 Provider](../identity-providers/openid-connect/provider.md), however the `DPoP` scheme additionally
requires the token to be bound to a proof-of-possession key in accordance with
[RFC9449](https://datatracker.ietf.org/doc/html/rfc9449) which requires the
[dpop](../identity-providers/openid-connect/provider.md#dpop) provider option to be enabled, and configuring the `DPoP`
scheme while it is disabled is a configuration error. Every request which presents a `DPoP` bound Access Token is
introspected and records its proof in the storage backend to prevent replay, so each such request costs a database
write in addition to the read. As this endpoint is typically called for every request to a protected application, the
throughput of `DPoP` protected applications is bounded by the write throughput of the storage backend, which is
particularly limited with SQLite as it serializes writes. See the
[storage considerations](../identity-providers/openid-connect/provider.md#dpop) for more information.

Clients presenting an Access Token rely on the `401` response containing the `WWW-Authenticate` challenge and, when
nonces are enforced, the `DPoP-Nonce` header. Proxies which convert every `401` response from an `AuthRequest` endpoint
into a redirection, such as NGINX using the standard snippets, must be configured to only redirect when a redirection
URL is provided. See the
[authelia-location-token.conf](../../integration/proxies/nginx.md#authelia-location-tokenconf) NGINX snippet for an
example.

_**Important Note:** this option defaults to `['Basic']`. A request which uses a scheme this strategy does not list is
not rejected, the strategy ignores the credential and the next configured strategy such as `CookieSession` is
attempted. The request is only handled as an anonymous request if no strategy authenticates it. Endpoints which are
expected to accept `Bearer` or `DPoP` tokens must therefore explicitly list those schemes, otherwise the token is
silently ignored._

#### scheme_basic_cache_lifespan

{{< confkey type="string,integer" syntax="duration" default="0 seconds" required="no" >}}

The lifespan to cache username and password combinations when using the `Basic` scheme. This option enables the use
of the caching which is completely disabled by default. This option must only be used when the `Basic` scheme is
configured, and like all new options may not be used with the `Legacy` implementation.

### uri_parser

{{< confkey type="string" default="default" required="no" >}}

The name of the [URI Parser Definition](../definitions/uri-parsers.md) used to parse the request URI of this endpoint. A
URI containing a pattern which is ambiguous, meaning different systems may interpret it differently, is rejected by
default. This option is available for all implementations including `Legacy`.

A rejected request results in a `400 Bad Request` response for the `ForwardAuth`, `AuthRequest`, and `ExtAuthz`
implementations, and a `401 Unauthorized` response for the `Legacy` implementation, and the log entry states which
ambiguity classes matched.

```yaml {title=configuration.yaml}
definitions:
  uri_parsers:
    example_application:
      allow: ['path_parameter']
server:
  endpoints:
    authz:
      forward-auth:
        implementation: 'ForwardAuth'
        uri_parser: 'legacy_application'
```

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The URI parser definitions apply to the authz endpoints and the `authelia access-control check-policy` CLI command, which
uses the `default` definition unless the `--uri-parser` flag names another one. The post-login redirect handling allows
every ambiguity class as the authz endpoint applies the configured rules when the browser follows the redirect.
{{< /callout >}}

#### Security Hardening

The inclusion of this customizable URI parser system introduced intentional defaults to prevent likely ambiguity between
Authelia and a proxy or application which does not parse URI's per the HTTP standard. This may break some setups which
is why we've made them customizable.

Generally speaking this should not affect any users, but if it does it's likely it will only be a single application. As
such we recommend configuring a separate authz endpoint for those applications.

Previously these requests were normalized and evaluated against the access control rules, and they now fail with the
response described above. Requests which previously relied on, for example, `/foo/..%2fbar` being normalized must either
be fixed or the relevant class added to the `allow` option of the
[URI Parser Definition](../definitions/uri-parsers.md#allow) used by the endpoint.

A request URI with an empty path, such as `https://app.example.com` or `https://app.example.com?x=1`, is now evaluated
against the access control rules as the path `/` as it is the same resource per RFC 3986 and RFC 9110. Previously the
path was evaluated as `.`, so rules such as `^/$` didn't match these requests.

The following ambiguity classes are rejected by default, and every other class is allowed by default:

- `user_info`
- `control_character`
- `fragment`
- `path_encoded_dot_segment`
- `path_parameter_dot_segment`
- `path_double_encoded_dot_segment`
- `path_empty_dot_segment`
- `path_leading_dot_segment`
- `path_backslash`
- `path_invalid_utf8`
- `path_parameter`
