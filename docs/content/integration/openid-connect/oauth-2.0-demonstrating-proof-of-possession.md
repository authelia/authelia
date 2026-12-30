---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OAuth 2.0 Demonstrating Proof of Possession (DPoP)"
description: "A guide on binding OAuth 2.0 tokens to a key held by the client using DPoP with Authelia, including how to configure it and use it at your proxy."
summary: "An introduction into binding tokens to a key held by the client using DPoP."
date: 2026-12-28T00:00:00+11:00
draft: false
images: []
weight: 613
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The [RFC9449: OAuth 2.0 Demonstrating Proof of Possession (DPoP)] specification binds a token to a key held by the
client. The client signs a small proof with that key for every request, so somebody who steals the token can't use it
without also having the key.

This guide describes how to enable DPoP, what a client has to do, and how to accept DPoP tokens at your proxy. The
individual options are documented in the [provider](../../configuration/identity-providers/openid-connect/provider.md#dpop)
and [clients](../../configuration/identity-providers/openid-connect/clients.md#dpop_bound_access_tokens) configuration
reference.

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Choosing Between DPoP and Mutual TLS

Both bind a token to a key, and both can be enabled at the same time for different clients.

|                        |                      DPoP                      |                  [Mutual TLS]                   |
| :--------------------: | :--------------------------------------------: | :---------------------------------------------: |
|   The key belongs to   |          The application, in its code          |        The TLS certificate of the client        |
|     Proxy changes      | None, unless the tokens are used at your proxy | The proxy must pass the certificate to Authelia |
|   Works in a browser   |                      Yes                       |                   Not usually                   |
| Authenticates a client |                       No                       |               Yes, if configured                |
|    Cost per request    |    A signature, and a write to the storage     |                      None                       |

## Configuration

DPoP is disabled by default. The following example enables it, and requires it for one client:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    dpop:
      enabled: true
    clients:
      - client_id: 'agent'
        client_name: 'AI Agent'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        redirect_uris:
          - 'https://agent.{{< sitevar name="domain" nojs="example.com" >}}/callback'
        scopes:
          - 'openid'
          - 'offline_access'
        audience:
          - 'https://api.{{< sitevar name="domain" nojs="example.com" >}}'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        dpop_bound_access_tokens: true
```

When DPoP is enabled any client may use it. Use these options to decide who must:

|           Option           |           Effect           |
| :------------------------: | :------------------------: |
| [dpop_bound_access_tokens] | This client must use DPoP  |
|         [enforced]         | Every client must use DPoP |

Enable DPoP first and require it for clients one at a time. Enabling [enforced] stops every client which doesn't support
DPoP from working.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Every proof is recorded so it can't be used twice, which is a write to the storage. If DPoP is used for every request to
your applications we recommend PostgreSQL or MySQL rather than SQLite. See the
[storage considerations](../../configuration/identity-providers/openid-connect/provider.md#dpop).
{{< /callout >}}

## How a Client Uses It

Many OAuth 2.0 libraries support DPoP and do the following for you. The client creates a key pair, which it keeps, and
makes a new proof for each request. A proof is a JSON Web Token with this header and these claims:

```json
{
  "typ": "dpop+jwt",
  "alg": "ES256",
  "jwk": { "kty": "EC", "crv": "P-256", "x": "<x>", "y": "<y>" }
}
```

```json
{
  "jti": "<unique value>",
  "htm": "POST",
  "htu": "https://auth.example.com/api/oidc/token",
  "iat": 1798416000
}
```

The `htm` and `htu` claims are the method and URL of the request, without the query. A proof for one request can't be used
for another.

### Requesting a Token

The client sends the proof in the `DPoP` header of the token request:

```text
POST /api/oidc/token HTTP/1.1
Authorization: Basic <base64 of agent:<client secret>>
Content-Type: application/x-www-form-urlencoded
DPoP: <proof>

grant_type=authorization_code
&code=<authorization code>
&redirect_uri=https://agent.example.com/callback
&code_verifier=<PKCE verifier>
```

The `token_type` in the response is `DPoP` rather than `Bearer`, which shows the token was bound to the key.

### Using a Token

The client uses the `DPoP` scheme rather than the `Bearer` scheme, with a new proof. This proof also has the `ath` claim,
which is a SHA-256 hash of the access token:

```text
GET /files HTTP/1.1
Authorization: DPoP <access token>
DPoP: <proof>
```

An API which receives the token must check that the proof was signed by the key the token is bound to, which is the `jkt`
member of the `cnf` claim. An API which accepts the token without checking this gets no protection from DPoP.

### Refreshing a Token

A refresh request also needs a proof. The refresh token of a public client only works with the original key. A confidential
client can change its key when it refreshes, as it also has to authenticate. To require the original key for confidential
clients as well, enable [strict_refresh_token_binding] or the [dpop_strict_refresh_token_binding] option of the client.

## Using DPoP at Your Proxy

Applications behind your proxy can accept DPoP tokens in the same way as
[bearer tokens](oauth-2.0-bearer-token-usage.md). The client restrictions in that guide apply, and the `DPoP` scheme has to
be allowed on the authorization endpoint:

```yaml {title="configuration.yaml"}
server:
  endpoints:
    authz:
      forward-auth:
        implementation: 'ForwardAuth'
        authn_strategies:
          - name: 'HeaderAuthorization'
            schemes:
              - 'DPoP'
          - name: 'CookieSession'
```

Authelia checks the proof for you, so the application doesn't need to support DPoP. A token which is bound to a key is
refused if it's presented with the `Bearer` scheme.

The proxy must pass the `401` response and its headers to the client. If you use NGINX see
[authelia-location-token.conf](../proxies/nginx.md#authelia-location-tokenconf), as the standard snippets redirect to the
login page instead.

## Nonces

By default the client decides when a proof was made using its own clock. With [nonce_enforced] the proof must include a
value provided by Authelia, which prevents proofs from being made in advance. A client which doesn't have a current value
receives the `use_dpop_nonce` error with the value in the `DPoP-Nonce` header, and must retry with a new proof which
includes it.

Check that your clients support this before enabling it. If you enable it, also consider [nonce_stateless], which avoids
storing each value.

## Troubleshooting

|                Symptom                |                                                               Likely cause                                                                |
| :-----------------------------------: | :---------------------------------------------------------------------------------------------------------------------------------------: |
| `invalid_dpop_proof` on every request | The clock of the client is wrong, or the `htu` claim doesn't match the public URL of Authelia. Check the [required headers] of your proxy |
| `invalid_dpop_proof` on some requests |                     The client is reusing a proof. It must make a new one for each request, including when it retries                     |
|           `use_dpop_nonce`            |                             Expected with [nonce_enforced]. The client must retry with the value it was given                             |
|       `token_type` is `Bearer`        |                                           DPoP isn't enabled, or the client didn't send a proof                                           |
|     Redirected to the login page      |                            The `DPoP` scheme isn't allowed on the authorization endpoint which your proxy uses                            |

[RFC9449: OAuth 2.0 Demonstrating Proof of Possession (DPoP)]: https://datatracker.ietf.org/doc/html/rfc9449
[Mutual TLS]: oauth-2.0-mutual-tls-client-authentication-and-binding.md
[required headers]: ../proxies/introduction.md#required-headers
[enforced]: ../../configuration/identity-providers/openid-connect/provider.md#enforced
[nonce_enforced]: ../../configuration/identity-providers/openid-connect/provider.md#nonce_enforced
[nonce_stateless]: ../../configuration/identity-providers/openid-connect/provider.md#nonce_stateless
[strict_refresh_token_binding]: ../../configuration/identity-providers/openid-connect/provider.md#strict_refresh_token_binding
[dpop_bound_access_tokens]: ../../configuration/identity-providers/openid-connect/clients.md#dpop_bound_access_tokens
[dpop_strict_refresh_token_binding]: ../../configuration/identity-providers/openid-connect/clients.md#dpop_strict_refresh_token_binding
