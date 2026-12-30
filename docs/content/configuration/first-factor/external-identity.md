---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "External Identity"
description: "Configuring external identity providers such as OpenID Connect 1.0 Providers, Discord, GitHub, and Plex as a first factor authentication method."
summary: "Authelia supports signing users in with an external identity provider. This section describes configuring this."
date: 2026-09-04T09:00:00+10:00
draft: false
images: []
weight: 102400
toc: true
aliases:
  - /c/oidc-rp
  - /c/external-identity
  - /configuration/first-factor/openid-connect/
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Authelia can sign users in with an external identity provider. The following types of provider are supported:

- `openid_connect`: any [OpenID Connect 1.0] Provider, such as another Authelia instance, an enterprise identity
  provider, or a public provider. Authelia acts as an [OpenID Connect 1.0] Relying Party.
- `discord`: [Discord](https://discord.com/developers/docs/topics/oauth2), which is an OAuth 2.0 provider rather than an
  [OpenID Connect 1.0] Provider.
- `github`: [GitHub](https://docs.github.com/en/apps/oauth-apps), which is an OAuth 2.0 provider rather than an
  [OpenID Connect 1.0] Provider.
- `plex`: [Plex](https://www.plex.tv), which signs users in with their Plex account using the PIN flow Plex apps use
  rather than OAuth 2.0 or [OpenID Connect 1.0].

Step-by-step guides for specific providers are available in the
[External Identity integration](../../integration/external-identity/introduction.md) documentation.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
This is _**not**_ a user provider. Authelia never creates users from an external provider. A
[File](file.md) or [LDAP](ldap.md) user provider is still required, and every user who signs in this way must already
exist in it with an account they have linked to their external identity.
{{< /callout >}}

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      example:
        oauth2:
          type: 'openid_connect'
          name: 'Example'
          logo_uri: ''
          issuer: 'https://id.{{< sitevar name="domain" nojs="example.com" >}}'
          client_id: 'authelia'
          client_secret: 'insecure_secret'
          security_profile: 'none'
          scopes:
            - 'openid'
            - 'profile'
            - 'email'
          response_type: 'code'
          response_mode: 'query'
          authorization_parameters:
            prompt: 'login'
          authorization_response_iss_parameter_supported: false
          allow_missing_issuer_parameter: false
          allow_undeclared_pkce: false
          allow_incomplete_userinfo: false
          allow_ignored_login_prompt: false
          allow_invalid_auth_time: false
          disable_nonce: false
          require_pushed_authorization_requests: false
          token_endpoint_auth_method: 'private_key_jwt'
          token_endpoint_auth_signing_alg: ''
          token_endpoint_auth_signing_key:
            key_id: 'authelia'
            algorithm: 'RS256'
            key: |
              -----BEGIN PRIVATE KEY-----
              ...
              -----END PRIVATE KEY-----
          request_object_signing_key:
            key_id: 'authelia'
            algorithm: 'RS256'
            key: |
              -----BEGIN PRIVATE KEY-----
              ...
              -----END PRIVATE KEY-----
          dpop_signing_key:
            algorithm: 'RS256'
            key: |
              -----BEGIN PRIVATE KEY-----
              ...
              -----END PRIVATE KEY-----
          tls:
            certificate_chain: |
              -----BEGIN CERTIFICATE-----
              ...
              -----END CERTIFICATE-----
            private_key: |
              -----BEGIN PRIVATE KEY-----
              ...
              -----END PRIVATE KEY-----
          authorization_signed_response_alg: ''
          id_token_signed_response_alg: 'RS256'
          userinfo_signed_response_alg: ''
          pkce:
            challenge_method: 'S256'
          authentication_methods_reference:
            trust: false
            default: []
            override: false
          claims_mapping: {}
          discovery:
            disable: false
          endpoints:
            authorization: ''
            token: ''
            userinfo: ''
            jwks: ''
            pushed_authorization_request: ''
      discord:
        oauth2:
          type: 'discord'
          name: 'Discord'
          client_id: 'example_client_id'
          client_secret: 'insecure_secret'
          scopes:
            - 'identify'
            - 'email'
          token_endpoint_auth_method: 'client_secret_basic'
          authentication_methods_reference:
            default: []
      github:
        oauth2:
          type: 'github'
          name: 'GitHub'
          client_id: 'example_client_id'
          client_secret: 'insecure_secret'
          scopes:
            - 'read:user'
            - 'user:email'
          token_endpoint_auth_method: 'client_secret_basic'
          authentication_methods_reference:
            default: []
      plex:
        plex:
          name: 'Plex'
          client_id: '71f3a2c8-5d4b-4e6a-9c0f-3b8e2d1a7f64'
```

## Options

This section describes the individual configuration options. Options which only apply to one type of provider are noted
as such, and configuring an option a type does not support is a configuration error rather than being ignored.

### clients

{{< confkey type="dictionary(object)" required="yes" >}}

The external providers users may sign in with. At least one must be configured when the `identity_providers` section is
present.

Each key is the identifier Authelia uses for the provider. It must match the regular expression
`^[a-z0-9][a-z0-9_-]{0,31}$`, i.e. it must begin with a lowercase letter or digit, may otherwise contain lowercase
letters, digits, underscores, and hyphens, and must be at most 32 characters long. The login page lists the providers in
the alphabetical order of their keys.

Each value must have exactly one of [oauth2](#oauth2) or [plex](#plex) configured.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The key appears in the [Redirect URI](#redirect-uri) and is recorded against every account link. Changing it invalidates the
[Redirect URI](#redirect-uri) registered with the external provider, so nobody can sign in with the provider until the new
one is registered.

Changing it doesn't disable the existing links, and users can sign in with them again once the new
[Redirect URI](#redirect-uri) is registered. The settings of a user continue to show the old key for these links, and offer
the provider as if it isn't linked.
{{< /callout >}}

### oauth2

{{< confkey type="object" required="situational" >}}

Configures an [OpenID Connect 1.0] or OAuth 2.0 provider. Either this or [plex](#plex) is required, and they can't both
be configured for the same key.

#### type

{{< confkey type="string" default="openid_connect" required="no" >}}

The type of the external provider. Must be one of `openid_connect`, `discord`, or `github`. At most one
`discord` and one `github` provider may be configured, and every `openid_connect` provider must have a
different [issuer](#issuer), as links are anchored to the issuer.

#### name

{{< confkey type="string" required="yes" >}}

The display name for this provider. It is what the sign in button on the login page shows, i.e. a value of `Example`
renders a button labeled `Sign in with Example`.

#### logo_uri

{{< confkey type="string" syntax="uri" required="no" >}}

The logo displayed on the sign in button of this provider, which follows the `logo_uri` client metadata value. It must
either be an `https` URI, or a `data` URI which declares an image media type.

When it's not configured the button shows the logo bundled for the [type](#type) of the provider: the logo of the
service for the `discord` and `github` types, and the OpenID logo for the `openid_connect` type. The bundled
logo is also shown when the configured logo fails to load.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
The logo is loaded by the browser of the user before they sign in. An `https` URI hosted by a third party therefore
discloses the IP address and User-Agent of every user who opens the login page to that third party. A `data` URI, or a
URI served by Authelia itself, avoids this.
{{< /callout >}}

#### client_id

{{< confkey type="string" required="yes" >}}

The client identifier issued to Authelia by the external provider.

#### client_secret

{{< confkey type="string" required="situational" >}}

The client secret issued to Authelia by the external provider. This is required unless
[token_endpoint_auth_method](#token_endpoint_auth_method) is `private_key_jwt`, `tls_client_auth`, or
`self_signed_tls_client_auth`, or is `none` which is the default for the Implicit Flow when no secret is configured and
[require_pushed_authorization_requests](#require_pushed_authorization_requests) is not enabled.

Unlike the client secrets of the [OpenID Connect 1.0 Provider](../identity-providers/openid-connect/clients.md) role,
this value is the plaintext secret rather than a hash of it, as Authelia must present it to the external provider.

#### security_profile

{{< confkey type="string" default="none" required="no" >}}

_This option only applies to `openid_connect` providers._

Holds Authelia to one of the security profiles of the OpenID Foundation [FAPI](https://openid.net/wg/fapi/) working group
when it uses this provider. Must be one of `none`, `fapi1_baseline`, `fapi1_advanced`, or `fapi2`. Only configure this for a
provider which supports the profile. Authelia refuses to start with an error describing each option the profile doesn't
permit.

The equivalent option of the applications which use Authelia as their provider is described in
[Security Profiles](../../integration/openid-connect/security-profiles.md).

| Requirement                                               | `fapi1_baseline`                                                             | `fapi1_advanced`                                                             | `fapi2`                                                                                         |
| :-------------------------------------------------------- | :--------------------------------------------------------------------------- | :--------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------- |
| [token_endpoint_auth_method](#token_endpoint_auth_method) | any but `client_secret_basic` and `client_secret_post`                       | `private_key_jwt` or one of the mutual TLS methods                           | `private_key_jwt` or one of the mutual TLS methods                                              |
| [response_type](#response_type)                           | `code` or `code id_token`                                                    | `code` or `code id_token`                                                    | `code`                                                                                          |
| [response_mode](#response_mode)                           | any                                                                          | `jwt` when the response type is `code`                                       | any                                                                                             |
| [request_object_signing_key](#request_object_signing_key) | optional                                                                     | required                                                                     | optional                                                                                        |
| Bound access tokens                                       | optional                                                                     | [tls](#tls)                                                                  | [tls](#tls) or [dpop_signing_key](#dpop_signing_key)                                            |
| Pushed Authorization Requests                             | optional                                                                     | optional                                                                     | always used                                                                                     |
| Algorithms                                                | any                                                                          | `ES256` or `PS256`                                                           | `ES256` or `PS256`                                                                              |
| Must not be enabled                                       | [shared_redirect_uri](#shared_redirect_uri), [disable_nonce](#disable_nonce) | [shared_redirect_uri](#shared_redirect_uri), [disable_nonce](#disable_nonce) | [allow_missing_issuer_parameter](#allow_missing_issuer_parameter) unless the response is signed |

With every profile the [endpoints](#endpoints) and [jwks](#jwks) can't be configured and [discovery](#disable) can't be
disabled, as the profiles require that these are those of the discovery document, and only the TLS 1.2 cipher suites the
profile permits are used. The default algorithm of an RSA key is `PS256` with `fapi1_advanced` and `fapi2`, and the default
[response_mode](#response_mode) of `fapi1_advanced` is `jwt` when the [response_type](#response_type) is `code`.

FAPI 2.0 Message Signing is the `fapi2` profile with the [request_object_signing_key](#request_object_signing_key) and the
`jwt` [response_mode](#response_mode).

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      example:
        oauth2:
          name: 'Example'
          issuer: 'https://id.{{< sitevar name="domain" nojs="example.com" >}}'
          client_id: 'authelia'
          security_profile: 'fapi2'
          token_endpoint_auth_method: 'private_key_jwt'
          token_endpoint_auth_signing_key:
            key: |
              -----BEGIN PRIVATE KEY-----
              ...
              -----END PRIVATE KEY-----
          dpop_signing_key:
            key: |
              -----BEGIN PRIVATE KEY-----
              ...
              -----END PRIVATE KEY-----
```

#### scopes

{{< confkey type="list(string)" default="openid, profile, email" required="no" >}}

The scopes requested from the external provider.

- `openid_connect`: the default is `openid`, `profile`, and `email`. The `openid` scope is mandatory and is
  automatically prepended to this list if it is not included in it. The `profile` and `email` scopes are not required,
  however the claims they grant are what allows the linking prompt to show the user which external account is being
  proposed. Without them the proposal can only show the subject identifier.
  The `offline_access` scope should not be included and logs a warning, as Authelia never uses the refresh token it
  requests.
- `discord`: the default is `identify` and `email`. The `identify` scope is mandatory and is automatically prepended to
  this list if it is not included in it. The `email` scope is not required, and the email address is only shown when
  Discord has verified it.
- `github`: the default is `read:user` and `user:email`. No scope is mandatory, as GitHub grants access to the public
  profile without one. The `user:email` scope is not required, and the email address is only shown when it is the
  primary email address of the account and GitHub has verified it. A sign in fails if the `user:email` or `user` scope is
  configured and the email addresses can't be retrieved.

#### response_type

{{< confkey type="string" default="code" required="no" >}}

The [response type](https://openid.net/specs/openid-connect-core-1_0.html#Authentication) requested from the external
provider, which determines the flow. Must be `code` for `discord` and `github` providers, and one of the following for
`openid_connect` providers:

| Value                 | Flow               | Delivered by the browser                 | Token Endpoint |
| :-------------------- | :----------------- | :--------------------------------------- | :------------- |
| `code`                | Authorization Code | the code                                 | used           |
| `id_token`            | Implicit           | the ID Token                             | not used       |
| `id_token token`      | Implicit           | the ID Token and access token            | not used       |
| `code id_token`       | Hybrid             | the code and ID Token                    | used           |
| `code token`          | Hybrid             | the code and access token                | used           |
| `code id_token token` | Hybrid             | the code, the ID Token, and access token | used           |

With the Implicit Flow a [client_secret](#client_secret) is only necessary when
[Pushed Authorization Requests](#require_pushed_authorization_requests) are used, and
[Proof Key for Code Exchange](#pkce) does not apply as there is no code. With `id_token` there is also no access token,
so the UserInfo endpoint is not used and every claim is taken from the ID Token. Providers often leave the `profile` and
`email` claims out of the ID Token in the other flows.

The response type must be enabled for the client at the external provider, and must be one of the
`response_types_supported` of the [discovery](#disable) document when it advertises them.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Use `code` unless the external provider does not support it. Every other value sends tokens through the browser of the
user, where the browser history, extensions, or other software may observe them. The
[OAuth 2.0 Security Best Current Practice](https://datatracker.ietf.org/doc/html/rfc9700#section-2.1.2) advises
against response types which return an access token this way.
{{< /callout >}}

#### response_mode

{{< confkey type="string" required="no" >}}

The [response mode](https://openid.net/specs/oauth-v2-multiple-response-types-1_0.html#ResponseModes) the external
provider is asked to deliver the authorization response with. The permitted values and the default depend on the
[response_type](#response_type):

| Response Type   | Permitted                                                    | Default     |
| :-------------- | :----------------------------------------------------------- | :---------- |
| `code`          | `query`, `form_post`, `jwt`, `query.jwt`, or `form_post.jwt` | `query`     |
| any other value | `form_post`, `fragment`, or `form_post.jwt`                  | `form_post` |

It must be `query` for `discord` and `github` providers.

- `query`: the provider redirects the browser to the [Redirect URI](#redirect-uri) with the response in the query.
- `form_post`: the provider has the browser `POST` the response to the [Redirect URI](#redirect-uri) as a form.
- `fragment`: the provider redirects the browser to the [Redirect URI](#redirect-uri) with the response in the fragment.
  Browsers don't send the fragment to the server, so Authelia answers with a page which removes the fragment from the
  address and submits it to the same [Redirect URI](#redirect-uri). This page requires JavaScript. Only use this for a
  provider which does not support `form_post`.
- `query.jwt` and `form_post.jwt`: the response is delivered the same way as `query` and `form_post`, but as a
  [JSON Web Token the provider signed](https://openid.net/specs/oauth-v2-jarm-final.html). It can't have been changed by the
  browser or another party, and a response which isn't signed is rejected. The
  [authorization_signed_response_alg](#authorization_signed_response_alg) is the algorithm it must be signed with.
- `jwt`: the same as `query.jwt`.

An authorization response delivered any other way than the configured response mode is rejected.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
The session cookie of the portal always has a SameSite value of `Strict` regardless of the
[same_site](../session/introduction.md#same_site-1) option, so browsers do not send it when an external provider on another
site returns the user to Authelia. Whatever the response mode is, Authelia therefore answers the external provider with a
page from the portal which immediately submits the same authorization response to the [Redirect URI](#redirect-uri) again,
this time as a same-site `POST` the session cookie is sent with. This page requires JavaScript.
{{< /callout >}}

#### authorization_parameters

{{< confkey type="dictionary(string)" default="prompt: login" required="no" >}}

Additional parameters included in every authorization request sent to the external provider, where each key is the
name of a parameter and each value is its value. This is how provider specific parameters such as `hd` for Google or
`domain_hint` for Microsoft Entra ID are sent, as well as standard parameters such as `prompt`, `max_age`,
`acr_values`, and `login_hint`. Parameters are sent with the authorization request itself, or with the
[Pushed Authorization Request](#require_pushed_authorization_requests) when one is used.

Parameter names must match the regular expression `^[A-Za-z0-9_-]+$`. The parameters Authelia sets itself cannot be
configured, which are `client_assertion`, `client_assertion_type`, `client_id`, `client_secret`, `code_challenge`,
`code_challenge_method`, `dpop_jkt`, `nonce`, `redirect_uri`, `request`, `request_uri`, `response_mode`,
`response_type`, `scope`, `state`, and `ui_locales`. A parameter configured with an empty value is not sent.

When `max_age` is configured for an `openid_connect` provider the ID Token must include an `auth_time` claim which
satisfies it, otherwise the sign in is rejected.

When an `openid_connect` provider advertises `claims_parameter_supported` in its discovery document, Authelia sends a
`claims` parameter which asks for the `auth_time` claim without requiring it, see
[Authentication Time](#authentication-time). A configured `claims` parameter is sent instead of it, and one with an empty
value turns it off.

When `acr_values` is configured for an `openid_connect` provider the ID Token must include an `acr` claim which is one of
the values, otherwise the sign in is rejected. The value is a space delimited list. Only configure this for a provider which
includes the `acr` claim, there is no way to request the values without requiring one of them.

For `openid_connect` providers the `prompt` parameter is configured with the value `login` unless it is configured
explicitly, which asks the external provider to authenticate the user again even when they already have a session with
it. This ensures the person signing in to Authelia is the person who controls the external account at that moment,
rather than whoever last signed in to the external provider in the same browser. To turn this off configure `prompt`
with an empty value, and to request other behavior configure it with any value the external provider supports, for
example `select_account` or `login consent`. A sign in is rejected when the external provider was asked to authenticate
the user again and reports that it didn't, see [Authentication Time](#authentication-time).

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      google:
        oauth2:
          authorization_parameters:
            prompt: ''
            hd: '{{< sitevar name="domain" nojs="example.com" >}}'
```

#### authorization_response_iss_parameter_supported

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Declares that the external provider sends the `iss` parameter in the authorization response as described by
[RFC9207](https://datatracker.ietf.org/doc/html/rfc9207). The parameter is already required by default, so this option has no
effect other than to prevent the [allow_missing_issuer_parameter](#allow_missing_issuer_parameter) option from being
enabled.

#### shared_redirect_uri

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` and `github` providers._

Uses the [Redirect URI](#redirect-uri) shared by every provider with this option enabled instead of the
[Redirect URI](#redirect-uri) of this provider. The shared [Redirect URI](#redirect-uri) does not identify the provider,
so the authorization response delivered to it must include the `iss` parameter described by
[RFC9207](https://datatracker.ietf.org/doc/html/rfc9207), and that parameter must exactly match the
[issuer](#issuer) of the provider the flow was started with. An authorization response without it is rejected,
including error responses.

Only enable this option for a provider which sends the `iss` parameter, otherwise every sign in with it fails. An
authorization response for this provider delivered to its own [Redirect URI](#redirect-uri) is rejected, as is an
authorization response for any other provider delivered to the shared [Redirect URI](#redirect-uri).

#### allow_missing_issuer_parameter

{{< confkey type="boolean" default="false" required="no" >}}

Accepts an authorization response which does not include the `iss` parameter described by
[RFC9207](https://datatracker.ietf.org/doc/html/rfc9207). This parameter names the provider the response is from, which prevents
a response from one provider being mistaken for the response of another. By default an authorization response without it
is rejected, including error responses, and the error level logs record that the issuer is missing.

Only enable this option for a provider which does not support the parameter. A provider supports it if its discovery
document has `authorization_response_iss_parameter_supported` with the value `true`, and the parameter is always required
from such an `openid_connect` provider regardless of this option. An `iss` parameter which is sent and does not exactly
match the issuer of the provider is also always rejected.

This option can't be enabled with [shared_redirect_uri](#shared_redirect_uri) or
[authorization_response_iss_parameter_supported](#authorization_response_iss_parameter_supported).

#### allow_undeclared_pkce

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Permits a provider which does not declare the [Proof Key for Code Exchange](#pkce) code challenge methods it supports.
Authelia always uses Proof Key for Code Exchange, however a provider which doesn't support it ignores it without any
indication. By default a sign in which uses a code is therefore refused when the discovery document does not have
`code_challenge_methods_supported`.

This option must be enabled when [discovery](#disable) is disabled, unless the [response_type](#response_type) is one of
the Implicit Flow, as there is then no document which declares the methods. It should otherwise only be enabled for a
provider which omits them. A provider which declares methods which do not include `S256` is always refused.

#### allow_incomplete_userinfo

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Accepts a signed UserInfo Response which does not have the `iss` or `aud` claims. By default both are required, as
without them nothing shows that the response is from the provider and was made for Authelia. They are always validated
when they are present. This option has no effect unless
[userinfo_signed_response_alg](#userinfo_signed_response_alg) is configured.

#### allow_ignored_login_prompt

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Accepts a sign in when the external provider was asked to authenticate the user again, and the `auth_time` claim of the ID
Token shows that it didn't. By default such a sign in is rejected, as the user may be anyone who uses the same browser. See
[Authentication Time](#authentication-time) for when the provider is asked.

With this option the time of the earlier authentication is still what Authelia records and reports. An application which
requires a more recent one therefore isn't satisfied, and may send the user back to sign in each time.

#### allow_invalid_auth_time

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Accepts an ID Token which has an `auth_time` claim that is in the future or isn't a number. By default a sign in with one is
rejected. With this option Authelia uses the time the user returned instead, as it does when there is no claim, see
[Authentication Time](#authentication-time) for what that means. The claim must still be valid when `max_age` is configured
in the [authorization_parameters](#authorization_parameters).

#### disable_nonce

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Sends no `nonce` in the authorization request, for a provider which doesn't support it. The `nonce` is what ties the ID Token
to the sign in it was requested for. Without it only [Proof Key for Code Exchange](#pkce) prevents a stolen authorization
code from being used in another sign in. An ID Token which has a `nonce` is then rejected, as it wasn't requested.

This option should only be enabled for a provider which fails when the parameter is sent, or which leaves it out of the ID
Token. It can't be enabled with [allow_undeclared_pkce](#allow_undeclared_pkce), and therefore can't be used when
[discovery](#disable) is disabled. It also can't be enabled unless the [response_type](#response_type) is `code`.

#### require_pushed_authorization_requests

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Sends every authorization request as a [Pushed Authorization Request](https://datatracker.ietf.org/doc/html/rfc9126).
The authorization request parameters are sent directly to the provider's Pushed Authorization Request endpoint, which
authenticates Authelia with the configured [token_endpoint_auth_method](#token_endpoint_auth_method), and the browser
is only sent the `client_id` and the `request_uri` the provider issued in return. None of the authorization request
parameters therefore pass through the browser.

The endpoint is the [endpoints.pushed_authorization_request](#pushed_authorization_request) option when it is
configured, and otherwise the `pushed_authorization_request_endpoint` of the [discovery](#disable) document. Pushed
Authorization Requests are also used, regardless of this option, whenever the discovery document advertises
`require_pushed_authorization_requests` as `true`. An advertised endpoint alone does not cause them to be used.

When Pushed Authorization Requests are used and no endpoint is known, the provider fails to resolve.

#### request_object_signing_key

_This option only applies to `openid_connect` providers._

The private key Authelia signs every authorization request with, as a
[JWT-Secured Authorization Request](https://datatracker.ietf.org/doc/html/rfc9101). The parameters of a request then can't be
changed by the browser or another party. Requests aren't signed when this isn't configured, and a sign in fails when the
discovery document says that the provider requires it.

A signed request makes the URL considerably longer. We recommend
[Pushed Authorization Requests](#require_pushed_authorization_requests) as well for any provider which supports them.

It has the same options as the [token_endpoint_auth_signing_key](#token_endpoint_auth_signing_key), and may be the same key.
The public key must be registered with the external provider.

#### dpop_signing_key

_This option only applies to `openid_connect` providers._

The private key the access tokens issued to Authelia are bound to with
[Demonstrating Proof of Possession](https://datatracker.ietf.org/doc/html/rfc9449). An access token which is stolen can't be
used without the key. A sign in fails when the provider issues an access token which isn't bound to it, so only configure this
for a provider which supports it.

It has the [algorithm](#algorithm) and [key](#key) options of the
[token_endpoint_auth_signing_key](#token_endpoint_auth_signing_key). The key doesn't have to be registered with the external
provider, as each request includes the public key. It must be the same for every instance of Authelia, and a sign in which is
in progress when it's changed has to be started again.

#### tls

_This option only applies to `openid_connect` providers._

The certificate Authelia presents to the external provider with
[mutual TLS](https://datatracker.ietf.org/doc/html/rfc8705). It's required when the
[token_endpoint_auth_method](#token_endpoint_auth_method) is `tls_client_auth` or `self_signed_tls_client_auth`. With any
other method it doesn't authenticate Authelia, but a provider which supports it then binds the access tokens to the
certificate.

Authelia uses the `mtls_endpoint_aliases` of the [discovery](#disable) document when it has them. The certificate is only
presented for the requests which have credentials, and not for the discovery document or the JSON Web Key Set.

##### certificate_chain

{{< confkey type="string" required="situational" >}}

The certificate chain in the PEM format, which starts with the certificate itself. Authelia doesn't check when it expires.

##### private_key

{{< confkey type="string" required="situational" >}}

The private key of the certificate in the PEM format.

#### token_endpoint_auth_method

{{< confkey type="string" default="client_secret_basic" required="no" >}}

The client authentication method used at the token endpoint. Must be one of `client_secret_basic`,
`client_secret_post`, `client_secret_jwt`, `private_key_jwt`, `tls_client_auth`, `self_signed_tls_client_auth`, or `none` for
`openid_connect` providers, and one of `client_secret_basic` or `client_secret_post` for `discord` and `github` providers.

- `client_secret_jwt`: Authelia signs an assertion with the [client_secret](#client_secret), which is never sent. The
  [token_endpoint_auth_signing_alg](#token_endpoint_auth_signing_alg) is the algorithm.
- `private_key_jwt`: Authelia signs an assertion with the
  [token_endpoint_auth_signing_key](#token_endpoint_auth_signing_key).
- `tls_client_auth` and `self_signed_tls_client_auth`: Authelia presents the certificate of the [tls](#tls) option. The
  provider knows the certificate by its subject with the former, and by its public key with the latter.

We recommend `private_key_jwt` for any provider which supports it. Authelia then proves its identity with a signature made
with the [token_endpoint_auth_signing_key](#token_endpoint_auth_signing_key), and never sends or shares a secret.

The default is `none` instead when the [response_type](#response_type) is one of the Implicit Flow, no
[client_secret](#client_secret) is configured, and
[require_pushed_authorization_requests](#require_pushed_authorization_requests) is not enabled.

#### token_endpoint_auth_signing_alg

{{< confkey type="string" default="HS256" required="no" >}}

_This option only applies to `openid_connect` providers._

The algorithm of the `client_secret_jwt` [token_endpoint_auth_method](#token_endpoint_auth_method), and can't be configured
with any other. Must be one of `HS256`, `HS384`, or `HS512`. The [client_secret](#client_secret) must have at least 32, 48, or
64 bytes respectively.

#### token_endpoint_auth_signing_key

_This option only applies to `openid_connect` providers._

The private key Authelia authenticates to the external provider with. It's required when the
[token_endpoint_auth_method](#token_endpoint_auth_method) is `private_key_jwt`, and can't be configured otherwise.

The public key must be registered with the external provider, which only accepts the signatures of a key it knows. Authelia
doesn't publish this key. A key pair can be generated with the [authelia crypto pair](../../reference/cli/authelia/authelia_crypto_pair.md)
command:

```bash
authelia crypto pair rsa generate --directory /keys
```

##### key_id

{{< confkey type="string" required="no" >}}

The identifier of the key, which is the `kid` header of the signature. Configure this when the external provider assigned an
identifier to the key or was given one. The default is derived from the key and the [algorithm](#algorithm).

##### algorithm

{{< confkey type="string" required="no" >}}

The algorithm the signature is made with. Must be one of `ES256`, `ES384`, `ES512`, `PS256`, `PS384`, `PS512`, `RS256`,
`RS384`, or `RS512`, and suit the [key](#key). The default is `RS256` for an RSA key, and for an ECDSA key it's the algorithm
of its curve.

##### key

{{< confkey type="string" required="situational" >}}

The private key in the PEM format. It must be an RSA key with at least 2048 bits, or an ECDSA key which uses the P-256, P-384,
or P-521 curve.

#### pkce

Controls [Proof Key for Code Exchange](https://datatracker.ietf.org/doc/html/rfc7636).

##### challenge_method

{{< confkey type="string" default="S256" required="no" >}}

The code challenge method. `S256` is the only permitted value; Authelia performs
[Proof Key for Code Exchange](https://datatracker.ietf.org/doc/html/rfc7636) whenever the
[response_type](#response_type) includes a code and it cannot be disabled.

#### issuer

{{< confkey type="string" syntax="uri" required="situational" >}}

_This option only applies to `openid_connect` providers, for which it is required._

The issuer identifier of the external provider. It must be an `https` URI.

This value must be _**exactly**_ the value of the `iss` claim the provider issues, including or omitting a trailing
slash exactly as the provider does. It is compared exactly in three places: against the `issuer` value of the
[discovery](#disable) document, against the `iss` parameter of the callback when the provider sends one, and against
the `iss` claim of the ID Token. It is also the value recorded against every account link.

The `aud` claim of the ID Token must be the [client_id](#client_id) alone. An ID Token which is also issued for any other
audience is rejected.

#### id_token_signed_response_alg

{{< confkey type="string" required="no" >}}

_This option only applies to `openid_connect` providers._

The [JSON Web Signature](https://datatracker.ietf.org/doc/html/rfc7515) algorithm the ID Token must be signed with. An
ID Token signed with any other algorithm is rejected. Must be one of `ES256`, `ES384`, `ES512`, `PS256`, `PS384`,
`PS512`, `RS256`, `RS384`, or `RS512`.

When this option is not configured the algorithm is selected from the `id_token_signing_alg_values_supported` values of
the [discovery](#disable) document. `RS256` is selected when the document includes it or does not include the values at
all, and otherwise the first value Authelia supports is selected in the order the document lists them. The provider
fails to resolve when the document includes none which Authelia supports. When [discovery](#disable) is disabled the
default is `RS256`.

#### authorization_signed_response_alg

{{< confkey type="string" required="no" >}}

_This option only applies to `openid_connect` providers._

The [JSON Web Signature](https://datatracker.ietf.org/doc/html/rfc7515) algorithm the authorization response must be signed
with, which can only be configured when the [response_mode](#response_mode) is `jwt`, `query.jwt`, or `form_post.jwt`. Must be
one of `ES256`, `ES384`, `ES512`, `PS256`, `PS384`, `PS512`, `RS256`, `RS384`, or `RS512`.

When this option is not configured the algorithm is selected from the `authorization_signing_alg_values_supported` values of
the [discovery](#disable) document the same way as the [id_token_signed_response_alg](#id_token_signed_response_alg), and is
`RS256` when [discovery](#disable) is disabled.

#### userinfo_signed_response_alg

{{< confkey type="string" required="no" >}}

_This option only applies to `openid_connect` providers._

The [JSON Web Signature](https://datatracker.ietf.org/doc/html/rfc7515) algorithm the
[UserInfo Response](https://openid.net/specs/openid-connect-core-1_0.html#UserInfoResponse) must be signed with. Must
be one of `ES256`, `ES384`, `ES512`, `PS256`, `PS384`, `PS512`, `RS256`, `RS384`, or `RS512`. This must match the
`userinfo_signed_response_alg` Authelia is registered with at the provider.

When configured, the UserInfo Response must have the `application/jwt` content type and be signed with this algorithm
by a key from the same JSON Web Key Set the ID Token is verified with. The `iss` and `aud` claims of the response
must be the configured [issuer](#issuer) and include the [client_id](#client_id) respectively, and are required unless
[allow_incomplete_userinfo](#allow_incomplete_userinfo) is enabled. A response which has expired is rejected. When not configured the UserInfo Response must be unsigned JSON. A response in
the other form is rejected in either case.

When [discovery](#disable) is enabled and the discovery document advertises `userinfo_signing_alg_values_supported`,
the configured algorithm must be one of those values.

#### authentication_methods_reference

Controls the Authentication Method References a session adopts when a user signs in with this provider. Only the
[default](#default) option applies to `discord` and `github` providers, as neither Discord nor GitHub asserts anything
about how the user authenticated. These providers always adopt the [default](#default) values, and
when none are configured they adopt `pwd` and `kba`, the values of a password sign in with Authelia.

The values an `openid_connect` provider adopts are decided as follows:

1. When [override](#override) is enabled, the [default](#default) values are adopted.
2. Otherwise, when the provider asserts no `amr` claim, or an empty one, the [default](#default) values are adopted.
3. Otherwise, when [trust](#trust) is enabled, the values of the provider's `amr` claim are adopted.
4. Otherwise, no values are adopted.

##### trust

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Trusts the `amr` claim from this provider and merges its values into the session's Authentication Method References.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Authelia does not observe the authentication the user performed at the external provider; it only observes what the
provider asserts about it. Enabling this makes the external provider able to decide the authentication level of the
session, including satisfying a `two_factor` policy. See
[Authentication Level](#authentication-level) for how this interacts with access control.
{{< /callout >}}

##### default

{{< confkey type="list(string)" required="no" >}}

The [RFC8176](https://datatracker.ietf.org/doc/html/rfc8176) Authentication Method Reference values adopted when the
provider asserts no `amr` claim, or in place of the values it asserts when [override](#override) is enabled. The
values must not be empty.

For `discord` and `github` providers these values are always adopted, and when none are configured the
values of a password sign in with Authelia, `pwd` and `kba`, are adopted instead.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
These values are adopted on the administrator's assertion alone, without [trust](#trust) and without Authelia observing
the authentication. Values asserting both a knowledge factor and a possession factor, such as `pwd` and `otp`, produce
a session which satisfies the `two_factor` policy. See [Authentication Level](#authentication-level) for how this
interacts with access control.
{{< /callout >}}

##### override

{{< confkey type="boolean" default="false" required="no" >}}

_This option only applies to `openid_connect` providers._

Adopts the [default](#default) values in place of the values of the provider's `amr` claim, even when the provider
asserts one. When enabled, [default](#default) is required.

#### claims_mapping

{{< confkey type="dictionary(string, string)" required="no" >}}

Remaps the claims the provider returned to the claims Authelia uses, with a
[Common Expression Language](https://cel.dev/) expression for each claim. Only the configured claims are overridden.
The expressions are checked at startup, and a sign in fails when an expression can't be evaluated, for example when it
references a claim the provider did not return. Use `has(claims.userinfo.example)` for a claim which may be absent.

The claims which can be configured are `preferred_username`, `name`, and `email`, which must evaluate to a string, and
`amr`, which must evaluate to a list of strings. The `iss` and `sub` claims identify the [link](#linking) to an account
and can't be configured.

The `disabled` option is an expression which must evaluate to a boolean. When it evaluates to `true` the sign in is
refused, including when linking an account, and the reason is logged. It doesn't end sessions which already exist.

The expressions have access to the following variables:

- `claims.id_token`: the claims of the ID Token. This is empty for a provider which does not issue an ID Token.
- `claims.userinfo`: the claims of the UserInfo Response. This is empty when the provider has no UserInfo Endpoint or the
  [response_type](#response_type) is `id_token`.
- `claims.discord`: the user the provider returned for the `discord` provider, and absent for any other provider.
- `claims.github`: the user the provider returned for the `github` provider, and absent for any other provider. See
  [GitHub](../../integration/external-identity/github.md#email-addresses) for the email addresses and
  [GitHub](../../integration/external-identity/github.md#organizations-and-teams) for the organizations and teams.
- `claims.plex`: the user Plex returned excluding its tokens for a [plex](#plex) provider, and absent for any other
  provider. See [Plex](../../integration/external-identity/plex.md#claims) for the layout.
- `amr`: the values decided by [authentication_methods_reference](#authentication_methods_reference), which are the
  values adopted when the `amr` claim is not configured.

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      example:
        oauth2:
          claims_mapping:
            email: 'has(claims.userinfo.contact_email) ? claims.userinfo.contact_email : claims.id_token.email'
            # Add to the values.
            amr: 'claims.id_token.example_mfa == true ? amr + ["otp"] : amr'
            # Or replace the values.
            # amr: '["pwd", "otp"]'
            # Refuse the sign in.
            disabled: 'has(claims.id_token.locked) && claims.id_token.locked == true'
```

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Adding to the `amr` claim changes the [Authentication Level](#authentication-level) of a session in the same way as
[default](#default). Only add values you trust the provider's claims to justify. The `mfa` value alone does not satisfy
the `two_factor` policy, which requires values which represent both a knowledge and a possession factor such as `pwd`
and `otp`.
{{< /callout >}}

#### discovery

_This option only applies to `openid_connect` providers._

Controls [OpenID Connect Discovery 1.0](https://openid.net/specs/openid-connect-discovery-1_0.html).

##### disable

{{< confkey type="boolean" default="false" required="no" >}}

Disables discovery. When discovery is enabled, which is the default, Authelia fetches
`<issuer>/.well-known/openid-configuration`, requires that document's `issuer` to exactly match the configured
[issuer](#issuer), and requires it to include the authorization endpoint, the JSON Web Key Set URI, and the token
endpoint unless the [response_type](#response_type) is one of the Implicit Flow.

The configuration is also checked against the capabilities the document advertises. The provider fails to resolve with
an error naming the mismatch when the document advertises `id_token_signing_alg_values_supported` without the
configured [id_token_signed_response_alg](#id_token_signed_response_alg), `code_challenge_methods_supported` without
`S256`, `token_endpoint_auth_methods_supported` without the configured
[token_endpoint_auth_method](#token_endpoint_auth_method), `response_types_supported` without the configured
[response_type](#response_type) when it is not `code`, `response_modes_supported` without the configured
[response_mode](#response_mode) when it is not `query`, or `prompt_values_supported` without a configured `prompt`
[authorization parameter](#authorization_parameters), which is `login` by default. A capability the document does not
advertise at all is not checked, except that `code_challenge_methods_supported` is required unless
[allow_undeclared_pkce](#allow_undeclared_pkce) is enabled.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Discovery occurs in the background once Authelia has started, and the result is cached for up to 24 hours. An external
provider which cannot be reached does not prevent or delay Authelia from starting or affect any other authentication
method; only logins through that provider fail, and the document is fetched again the next time the provider is used. A
failure during startup is recorded in the warning level logs, and a failure during a login in the error level logs.

The warning may be expected when the provider starts at the same time as Authelia, for example when both are behind the
same reverse proxy. It can be ignored when users are able to sign in with the provider afterwards.
{{< /callout >}}

When discovery is disabled [endpoints.authorization](#authorization) is required, [endpoints.token](#token) is required
unless the [response_type](#response_type) is one of the Implicit Flow, and either [endpoints.jwks](#jwks) or
[jwks](#jwks-1) is required. The [allow_undeclared_pkce](#allow_undeclared_pkce) option is also required unless the
[response_type](#response_type) is one of the Implicit Flow.

#### endpoints

_This option only applies to `openid_connect` providers._

Explicit endpoints. Any endpoint configured here takes precedence over the equivalent value from discovery, so they may
be used to override an individual endpoint of a provider whose discovery document is otherwise correct. Each endpoint
configured here must be a valid URL with the `https` scheme.

##### authorization

{{< confkey type="string" syntax="uri" required="situational" >}}

The authorization endpoint of the external provider. Required when [discovery.disable](#disable) is `true`.

##### token

{{< confkey type="string" syntax="uri" required="situational" >}}

The token endpoint of the external provider. Required when [discovery.disable](#disable) is `true`, unless the
[response_type](#response_type) is one of the Implicit Flow, which does not use it.

##### userinfo

{{< confkey type="string" syntax="uri" required="no" >}}

The UserInfo endpoint of the external provider. When discovery is enabled this defaults to the `userinfo_endpoint` of
the discovery document.

When the provider has a UserInfo endpoint, Authelia requests it with the access token once the ID Token has been
validated. The `sub` claim of the response must exactly match the `sub` claim of the ID Token or the login is
rejected. The `preferred_username`, `name`, and `email` claims of the response are used in place of those of the ID
Token, and the claims of the ID Token are only used where the response does not include them. When the provider has
no UserInfo endpoint, or the [response_type](#response_type) is `id_token`, the claims are taken from the ID Token
alone.

##### jwks

{{< confkey type="string" syntax="uri" required="situational" >}}

The JSON Web Key Set URI of the external provider, used to fetch the keys which verify the ID Token signature.
Required when [discovery.disable](#disable) is `true` and no inline [jwks](#jwks-1) are configured.

##### pushed_authorization_request

{{< confkey type="string" syntax="uri" required="situational" >}}

The Pushed Authorization Request endpoint of the external provider. When discovery is enabled this defaults to the
`pushed_authorization_request_endpoint` of the discovery document. Required when
[require_pushed_authorization_requests](#require_pushed_authorization_requests) is `true` and
[discovery.disable](#disable) is `true`.

#### jwks

{{< confkey type="list(object)" required="no" >}}

_This option only applies to `openid_connect` providers._

Inline JSON Web Keys used to verify the ID Token signature. When any are configured they are used instead of fetching
the key set, and no JSON Web Key Set URI is consulted at all. This is intended for providers which do not publish a key
set over HTTP.

### plex

{{< confkey type="object" required="situational" >}}

Configures signing in with [Plex](https://www.plex.tv). Either this or [oauth2](#oauth2) is required, and they can't both
be configured for the same key. At most one `plex` provider may be configured.

Plex has no types, and uses neither OAuth 2.0 nor [OpenID Connect 1.0], so the options below are the only ones it has.
See [Signing In with Plex](#signing-in-with-plex) for how it works.

A sign in with Plex is always treated as a password sign in with Authelia, and there is intentionally no
`authentication_methods_reference` option to change this. Plex only returns the account which approved the sign in and
says nothing about how the user authenticated, so there is no `amr` claim to trust or override, and nothing which could
justify any other value. See [Authentication Level](#authentication-level) for how this interacts with access control.

#### name

{{< confkey type="string" required="yes" >}}

The display name for this provider, which the sign in button on the login page shows.

#### logo_uri

{{< confkey type="string" syntax="uri" required="no" >}}

The logo displayed on the sign in button in place of the Plex logo. It has the same requirements as the
[logo_uri](#logo_uri) of an `oauth2` provider.

#### client_id

{{< confkey type="string" required="yes" >}}

The client identifier Authelia presents to Plex. Nothing is issued by Plex, so this may be any value such as a UUID. It
should be unique to this Authelia instance and should not change, as Plex treats every value as a different device.

#### claims_mapping

{{< confkey type="dictionary(string, string)" required="no" >}}

Remaps the claims of the Plex account, which are available as the `claims.plex` variable. See the
[claims_mapping](#claims_mapping) of an `oauth2` provider for the claims and expressions, and
[Plex](../../integration/external-identity/plex.md#claims) for the layout of the variable. The `amr` claim can't be
configured, as a sign in with Plex is always a password sign in.

## Discord

A `discord` provider signs users in with [Discord](https://discord.com/developers/docs/topics/oauth2) using the OAuth
2.0 authorization code flow with [Proof Key for Code Exchange](https://datatracker.ietf.org/doc/html/rfc7636). Discord's
endpoints are fixed, so none of the endpoint or discovery options apply.

To configure it, create an application in the
[Discord Developer Portal](https://discord.com/developers/applications), add the [Redirect URI](#redirect-uri) to its
OAuth2 redirects, and use the application's client ID and client secret as the [client_id](#client_id) and
[client_secret](#client_secret). See the [Discord integration guide](../../integration/external-identity/discord.md)
for step-by-step instructions.

Discord is not an [OpenID Connect 1.0] Provider, so there is no ID Token to validate. The identity is instead the
Discord user the access token belongs to, as returned by Discord's current user endpoint, with the access token
obtained directly from Discord's token endpoint over TLS. Accounts are linked on the Discord user ID, which never
changes; the username, display name, and email address are only displayed.

## GitHub

A `github` provider signs users in with [GitHub](https://docs.github.com/en/apps/oauth-apps) using the OAuth 2.0
authorization code flow with [Proof Key for Code Exchange](https://datatracker.ietf.org/doc/html/rfc7636). GitHub's
endpoints are fixed, so none of the endpoint or discovery options apply.

To configure it, register an OAuth App or a GitHub App with GitHub, use the [Redirect URI](#redirect-uri) as its
callback URL, and use its client ID and client secret as the [client_id](#client_id) and
[client_secret](#client_secret). See the [GitHub integration guide](../../integration/external-identity/github.md) for
step-by-step instructions.

GitHub is not an [OpenID Connect 1.0] Provider, so there is no ID Token to validate. The identity is instead the GitHub
user the access token belongs to, as returned by GitHub's authenticated user endpoint, with the access token obtained
directly from GitHub's token endpoint over TLS. Accounts are linked on the GitHub user ID, which never changes; the
username, display name, and email address are only displayed. The email address is the primary email address of the
account from GitHub's user emails endpoint, and is only used when GitHub has verified it.

## Signing In with Plex

A [plex](#plex) provider signs users in with their [Plex](https://www.plex.tv) account. Plex does not offer OAuth 2.0 or
[OpenID Connect 1.0] to third parties, so users are signed in with the PIN flow Plex apps use instead:

1. Authelia creates a PIN with Plex.
2. The user is sent to Plex to sign in and approve the PIN, and Plex returns them to the [Redirect URI](#redirect-uri).
3. Authelia retrieves the token Plex issued for the approved PIN directly from Plex over TLS, and uses it to retrieve
   the Plex account it belongs to.

There is nothing to register with Plex and no client secret. The [client_id](#client_id-1) is the client identifier
Authelia presents to Plex, which identifies the device Plex shows the user as `Authelia (<origin>)`. It may be any
value, such as a UUID, but it should be unique to this Authelia instance and should not change, as Plex treats every
value as a different device. See the
[Plex integration guide](../../integration/external-identity/plex.md) for step-by-step instructions.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Plex does not tell Authelia which browser approved a PIN. Someone can start a sign in, send the Plex link to another
person, and be signed in as that person if they approve it. The same applies to linking an account. Users should only
approve a sign in they started themselves. As Authelia can't prevent this, a sign in with Plex never counts as a possession
factor, and we recommend the `two_factor` policy for any resource where this matters.
{{< /callout >}}

The PIN is retained in the session of the user who started the flow, and the PIN the browser returns with must be that
PIN. This ensures the browser which completes the flow is the one which started it, not that it is the one which approved
the PIN. Accounts are linked on the Plex account UUID, which never changes; the username, display name, and email address
are only displayed.

Authelia describes itself to Plex with the Authelia version, a device name of `Authelia (<origin>)` where `<origin>` is
the origin of the portal the flow was started from, and the language the user chose in the portal. Plex shows these
when the user approves the PIN and in the list of devices authorized to their Plex account.

## Trusted Certificates

Every request Authelia makes to the external provider is made over TLS and verifies the certificate of the provider.
This includes the discovery document, the JSON Web Key Set, the token endpoint, the UserInfo endpoint, Discord's current
user endpoint, GitHub's user and user emails endpoints, and Plex's PIN and user endpoints. The certificate is trusted
when it is issued by an authority trusted by the system, or by a certificate in the
[certificates_directory](../miscellaneous/introduction.md#certificates_directory). A provider whose certificate is
issued by a private certificate authority is therefore trusted by placing that certificate authority in the
[certificates_directory](../miscellaneous/introduction.md#certificates_directory); certificate verification cannot be
disabled.

## Redirect URI

The Redirect URI is fixed. It cannot be configured, and it must be registered with the external provider exactly as
below, where `<portal>` is the URL of the Authelia portal including any path it is served under, and `<id>` is the
provider's [key](#clients):

```text
<portal>/api/identity/<id>/callback
```

For example, a provider with the [key](#clients) `example` on a portal at
`https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` has
the following Redirect URI:

```text
https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/identity/example/callback
```

A provider with [shared_redirect_uri](#shared_redirect_uri) enabled instead uses the Redirect URI shared by every such
provider, which does not include the provider's [key](#clients):

```text
<portal>/api/identity/callback
```

The Redirect URI is derived from the origin of the request which starts the flow, so a portal reached over more than
one name produces more than one Redirect URI, and each must be registered with the external provider.

## Linking

External identities are anchored to local accounts on the type of the provider, which is the [type](#type) of an
`oauth2` provider or `plex`, together with the issuer and
the subject. The following table lists the attribute each type of provider takes each value from. Only the issuer and
the subject identify the account; the username, display name, and email are only displayed.

| Type             | Issuer                           | Subject                   | Username                       | Display Name                                 | Email                                                                       |
| :--------------- | :------------------------------- | :------------------------ | :----------------------------- | :------------------------------------------- | :-------------------------------------------------------------------------- |
| `openid_connect` | the `iss` claim                  | the `sub` claim           | the `preferred_username` claim | the `name` claim                             | the `email` claim                                                           |
| `discord`        | `https://discord.com`            | the `id` of the user      | the `username` of the user     | the `global_name`, or `username` when absent | the `email` of the user, only when `verified` is `true`                     |
| `github`         | `https://github.com/login/oauth` | the `id` of the user      | the `login` of the user        | the `name`, or `login` when absent           | the `email` of the user emails entry which is both `primary` and `verified` |
| `plex`           | `https://plex.tv`                | the `uuid` of the account | the `username` of the account  | the `title`, or `username` when absent       | the `email` of the account                                                  |

The username, display name, and email of an `openid_connect` provider are the claims of the UserInfo response, and
are only taken from the ID Token when the UserInfo response does not include them, the provider has no UserInfo
endpoint, or the [response_type](#response_type) is `id_token`. The issuer and subject are the claims of the ID Token.
The attributes of a `discord` provider are
those of the user returned by Discord's current user endpoint, of a `github` provider those of the user returned by
GitHub's authenticated user endpoint and its user emails endpoint, and of a `plex` provider those of the account
returned by Plex's user endpoint. The GitHub `id` is a number, and is recorded as its decimal representation.

A link is only ever matched when all three are the same, so an identity from a provider of one type never signs in with
a link made through a provider of another type, even if the issuer and subject are the same. All three are covered by
the signature every link is stored with.

Neither the email address nor the username participates in finding, matching, or creating a link; they are stored for
display purposes only. This means a change of email address or username at the external provider does not affect an
existing link, and an external account cannot be used to take over a local account which happens to share an email
address. The email address is recorded whenever the provider returns one, and is otherwise left blank: an
`openid_connect` provider only returns it when the `email` scope is requested and granted, a `discord` provider only
when Discord has verified it, a `github` provider only when the `user:email` or `user` scope is configured and GitHub
has verified the primary email address, and a `plex` provider always returns it.

A linking flow can be started from either of two places:

- the provider's button on the login page, which is also how a user with an existing link signs in;
- the _Linked Accounts_ page in the user's settings, which offers a link action for every configured provider the user
  has neither linked nor already has a proposal for.

### Signing in with a link that already exists

1. The user selects the provider's button on the login page.
2. They authenticate at the external provider.
3. The external provider returns them to the [Redirect URI](#redirect-uri).
4. The issuer and subject pair matches an existing link, so they are signed in to that local account and taken to the
   resource they were trying to reach.

### Linking while signed in

1. From the _Linked Accounts_ page the user selects the link action for the provider.
2. They authenticate at the external provider.
3. The external provider returns them to the [Redirect URI](#redirect-uri), and the validated identity is held as a
   proposal against the session they are signed in to.
4. They are returned to the _Linked Accounts_ page where the proposal is shown, and they accept or decline it.

When the external identity is already linked no proposal is made and the session they are signed in to is left
unchanged. If it is linked to the account they are signed in to they are returned to the _Linked Accounts_ page, and if
it is linked to any other account the link is rejected and they remain signed in to their own account.

### Linking from the login page

The same flow started from the login page reaches the [Redirect URI](#redirect-uri) with no one signed in, and the
proposal in step 3 above has no account to be held against. Rather than carry the identity across the sign in which
must follow, Authelia discards it and has the user perform the flow again once they are signed in:

1. The user selects the provider's button on the login page.
2. They authenticate at the external provider.
3. The external provider returns them to the [Redirect URI](#redirect-uri) and the issuer and subject pair matches no
   link.
4. Every value of the validated identity is discarded. The user is sent to a dedicated link page, which carries
   nothing but the provider's [key](#clients) in the URL as the `link_provider` query parameter. The page explains that the
   external account is not linked yet, that they must sign in to link it, and that they will return to the external
   provider to confirm. The external sign in buttons are not shown on this page, and a link returns to the normal login
   page.
5. They sign in with their Authelia account.
6. Once the authentication their policy requires is complete, the portal performs the flow again on their behalf. The
   external provider asks them to authenticate again, as the authorization request includes `prompt=login` by default.
   When the `prompt` [authorization parameter](#authorization_parameters) is configured with an empty value the
   external provider usually does not prompt a second time, because the session they established there in step 2 still
   exists.
7. The proposal, now produced by a flow the signed in user performed, is shown on the _Linked Accounts_ page for them
   to accept or decline.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
A user who still owes a second factor after step 5 is not interrupted: the flow is only performed again once the
authentication their policy requires is complete.
{{< /callout >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
No value describing the external identity crosses the sign in boundary. Only the provider's [key](#clients) does, and it is
taken from the configured provider rather than from the request. This is what prevents someone who can plant a session
cookie on the Authelia domain from planting a proposal for an external account they control, which a user might then
accept believing it to be their own.
{{< /callout >}}

Accepting a proposal and removing an existing link both require an elevated session, i.e. the user must confirm their
identity again before either takes effect. Declining a proposal requires no elevation since it can only remove a
proposal.

Users manage their links from the _Linked Accounts_ page in their settings, which lists each linked provider along with
when the link was created and when it was last used to sign in. Only one link per provider per user is permitted, so a
provider which is already linked is not offered again.

A link whose signature cannot be verified, for example because its values were altered in the database, is never used
to sign in. It is still listed, marked as not verified, so the user is able to remove it and link the provider again.

When a sign in with an external provider is rejected for any reason, the user is returned to the login page with a
generic error notification. The reason is only recorded in the logs.

## Authentication Level

A sign in with an external provider satisfies the `one_factor` policy. By default it does not satisfy the `two_factor`
policy, regardless of how the user authenticated at the external provider, because Authelia does not observe that
authentication. A session produced by an external provider only satisfies `two_factor` when it adopts `amr` values from
an `openid_connect` provider with [authentication_methods_reference.trust](#trust) enabled, or adopts
[authentication_methods_reference.default](#default) values, which together add both a knowledge factor and a possession
factor, as described below.

A sign in with a `discord` or `github` provider is treated as a password sign in with Authelia unless
[authentication_methods_reference.default](#default) is configured, and a sign in with a [plex](#plex) provider always is:
the session adopts `pwd` and `kba`, exactly as a
username and password sign in does. A resource with the `two_factor` policy therefore asks the user for a second factor
with Authelia, just as it does after a password sign in.

To let an `openid_connect` provider's assertion count towards `two_factor`, set
[authentication_methods_reference.trust](#trust) for that provider. The provider's `amr` claim values are then merged
into the session's Authentication Method References, and a claim asserting both a knowledge factor and a possession
factor produces a session which satisfies the `two_factor` policy. This is opt-in per provider because it makes the
external provider trusted to decide the authentication level of the session. None of Discord, GitHub, or Plex asserts
anything about how the user authenticated, so a `discord`, `github`, or `plex` provider never counts towards
`two_factor` on its own assertion.

The [authentication_methods_reference.default](#default) values count towards `two_factor` in the same way, for any
type of `oauth2` provider, whenever they are adopted. This lets an administrator who knows how a provider authenticates its users
decide the authentication level of the sessions it produces, including for providers which assert no `amr` claim.

Users may still perform a second factor with Authelia itself after signing in with an external provider, which
satisfies `two_factor` without trusting the provider's assertion at all.

## Authentication Time

Authelia records when a user authenticated, and reports it to an application which uses
[OpenID Connect 1.0](../identity-providers/openid-connect/provider.md) as the `auth_time` claim. An application may refuse
an authentication which is too old by including the `max_age` parameter in its request, or may require a new one with a
`prompt` of `login`.

When a user signs in with an `openid_connect` provider which includes the `auth_time` claim in the ID Token, the time is the
value of that claim rather than the time the user returned to Authelia:

|             The external provider             |                                                   Result                                                   |
| :-------------------------------------------: | :--------------------------------------------------------------------------------------------------------: |
|   Was asked to authenticate the user again    | The sign in is rejected when the claim is from more than 1 minute before the user was sent to the provider |
| Was not asked to authenticate the user again  |                 The time of the claim is used, which may be long before the user returned                  |
| Doesn't include the claim, or can't issue one |       The time the user returned to Authelia is used, which never satisfies a `max_age` or `prompt`        |

A sign in is also rejected when the claim is in the future or isn't a number, unless
[allow_invalid_auth_time](#allow_invalid_auth_time) is enabled.

Authelia asks for the claim in every request to an `openid_connect` provider which advertises `claims_parameter_supported`
in its discovery document. The provider doesn't have to return it. A provider which does return it, and which ignores the
request to authenticate the user again, has the sign in rejected as described above.

The external provider is asked to authenticate the user again when the `prompt`
[authorization parameter](#authorization_parameters) includes `login`, which is the default. It's also asked regardless of
that parameter when the application the user is signing in to included `max_age` or a `prompt` of `login` in its request, as the
user couldn't satisfy the application otherwise. In that case Authelia also sends a `max_age` of `0`, which requires the
provider to include the `auth_time` claim, and the sign in is rejected without it.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Authelia can't tell how old the authentication is when the external provider doesn't include the `auth_time` claim. If the
provider lets the user through with a session it already has, the time Authelia reports is more recent than the
authentication. This is always the case for the `discord`, `github`, and `plex` providers, which don't have the claim and may
not ask the user to authenticate.

An application which includes `max_age` or a `prompt` of `login` in its request is never satisfied by such a sign in. The user
is asked for their Authelia password before they return to the application. An application which doesn't include either is
still given the time the user returned to Authelia.

To rule this out for every application configure the `max_age` [authorization parameter](#authorization_parameters) of an
`openid_connect` provider, which always requires the provider to include the claim. A sign in without it is then rejected.
{{< /callout >}}

The time is also what decides whether the user has to authenticate again when that's configured for an
[elevated session](../identity-validation/elevated-session.md).

If sign ins are rejected because the provider ignores the request to authenticate the user again, configure `prompt` with an
empty value, or enable [allow_ignored_login_prompt](#allow_ignored_login_prompt), to accept its earlier authentication and
have Authelia report the time of it. Only the latter also accepts it for an application which requires a recent
authentication, which may then refuse it. With the latter Authelia also doesn't send the `max_age` of `0`, so it's the option
to enable for a provider which never includes the `auth_time` claim. The user is then asked for their Authelia password when an
application requires a recent authentication.

## Signing Out

Signing out of Authelia only ends the user's session with Authelia and the applications which use it, see
[OpenID Connect 1.0 Sessions](../../integration/openid-connect/openid-connect-1.0-sessions.md). It doesn't sign the user
out of the external provider, and signing out of the external provider or having the account disabled there doesn't end
the user's session with Authelia.

As a result a user who signs out of Authelia, but who is still signed in to the external provider, may be able to sign
in again by selecting the provider's button without entering a password. OpenID Connect 1.0 providers are asked to
authenticate the user again by default, see [authorization_parameters](#authorization_parameters), but not every
provider supports this. Users of a shared device should also sign out of the external provider.

To stop a user from signing in, disable them in the
[authentication backend](introduction.md) rather than only at the external provider.

## See Also

- [External Identity integration](../../integration/external-identity/introduction.md) for step-by-step guides for
  specific providers.
- [OpenID Connect 1.0 Provider](../identity-providers/openid-connect/provider.md) for the opposite role, where Authelia
  is the provider other applications rely on.

[OpenID Connect 1.0]: https://openid.net/connect/
