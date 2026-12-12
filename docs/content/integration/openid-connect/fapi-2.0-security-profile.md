---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "FAPI 2.0 Security Profile"
description: "A guide on configuring Authelia as an OpenID Connect 1.0 Provider which meets the FAPI 2.0 Security Profile."
summary: "The provider and client settings which make up a FAPI 2.0 Security Profile deployment."
date: 2026-12-12T00:00:00+11:00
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

The [FAPI 2.0 Security Profile](https://openid.net/specs/fapi-security-profile-2_0-final.html) is a profile of OAuth 2.0
which places additional requirements on the authorization server, the client, and how they interact. This page lists the
settings which make up a deployment of Authelia that meets it.

The configuration on this page is exercised by the `OIDCConformanceFAPI2` integration suite, which runs the OpenID
Foundation conformance suite `fapi2-security-profile-final-test-plan` and `fapi2-message-signing-final-test-plan` against
Authelia. This is testing of the profiles and is not a claim of certification.

## Supported Variants

The suite tests the following variant of both plans:

| Variant                    | Value             |
| -------------------------- | ----------------- |
| Client Authentication Type | `private_key_jwt` |
| Sender Constraining        | `dpop`            |
| FAPI Profile               | `plain_fapi`      |
| Authorization Request Type | `simple`          |
| OpenID                     | `openid_connect`  |

The Security Profile plan itself fixes the FAPI Authorization Request Method as `unsigned` and the FAPI Response Mode as
`plain_response`. The Message Signing plan is run with `signed_non_repudiation` and `jarm` respectively, see
[Message Signing](#message-signing).

The following are not supported:

- HTTP message signatures.
- Mutual TLS, both for sender constraining and for client authentication. Sender constrained tokens are supported with
  DPoP only.
- The `plain_oauth` variant, as the userinfo endpoint requires the `openid` scope and Authelia has no other protected
  resource to call.

## Provider Configuration

{{< callout context="caution" title="Important" icon="outline/alert-triangle" >}}
The `enforce_pkce`, `require_pushed_authorization_requests`, `require_pushed_authorization_requests_redirect_uri`, and
`dpop` options are Issuer-wide. They apply to every client registered with the provider and not only to the clients
which are intended to meet the profile. Clients which do not support these requirements will stop working.
{{< /callout >}}

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    hmac_secret: 'insecure_secret_replace_me'
    enforce_pkce: 'always'
    require_pushed_authorization_requests: true
    require_pushed_authorization_requests_redirect_uri: true
    dpop:
      enabled: true
      enforced: true
      nonce_enforced: true
    jwks:
      - key_id: 'rs256'
        algorithm: 'RS256'
        key: |
          -----BEGIN RSA PRIVATE KEY-----
          MIIEpAIBAAKCAQEA... (the RS256 RSA key)
          -----END RSA PRIVATE KEY-----
        certificate_chain: |
          -----BEGIN CERTIFICATE-----
          MIIDdzCCAl+gAwIBAgIE... (the RS256 certificate)
          -----END CERTIFICATE-----
      - key_id: 'ps256'
        algorithm: 'PS256'
        key: |
          -----BEGIN RSA PRIVATE KEY-----
          MIIEowIBAAKCAQEB... (a separate RSA key for PS256)
          -----END RSA PRIVATE KEY-----
        certificate_chain: |
          -----BEGIN CERTIFICATE-----
          MIIDeTCCAmGgAwIBAgIF... (the PS256 certificate)
          -----END CERTIFICATE-----
```

| Option                                                                                                                                                                     | Requirement                                                                                                                               |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| [enforce_pkce](../../configuration/identity-providers/openid-connect/provider.md#enforce_pkce)                                                                             | Section 5.3.2.2 requires PKCE with the `S256` code challenge method. `always` enforces it for every client.                               |
| [require_pushed_authorization_requests](../../configuration/identity-providers/openid-connect/provider.md#require_pushed_authorization_requests)                           | Section 5.3.2.2 requires pushed authorization requests.                                                                                   |
| [require_pushed_authorization_requests_redirect_uri](../../configuration/identity-providers/openid-connect/provider.md#require_pushed_authorization_requests_redirect_uri) | Section 5.3.2.2 requires the `redirect_uri` parameter in pushed authorization requests.                                                   |
| [dpop](../../configuration/identity-providers/openid-connect/provider.md#dpop)                                                                                             | Section 5.3.2.1 requires sender constrained access tokens. Enabling and enforcing DPoP, along with the server provided nonce, does this.  |
| [jwks](../../configuration/identity-providers/openid-connect/provider.md#jwks)                                                                                             | Section 5.4 does not permit `RS256` for FAPI clients, so a separate `PS256` key is needed for their ID Tokens, alongside the `RS256` key. |

The `RS256` key remains mandatory as it is required by OpenID Connect 1.0, while FAPI clients pin
`id_token_signed_response_alg` to `PS256` so that their ID Tokens are signed with the separate `PS256` key.

The [enable_client_assertion_legacy_audience](../../configuration/identity-providers/openid-connect/provider.md#enable_client_assertion_legacy_audience)
option must remain `false`, which is the default, so that client assertions are only accepted with the Issuer as the
audience.

## Client Configuration

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi2-example'
        client_name: 'FAPI 2.0 Example'
        public: false
        redirect_uris:
          - 'https://app.example.com/callback'
        scopes:
          - 'openid'
          - 'offline_access'
          - 'profile'
          - 'email'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        response_modes:
          - 'query'
        require_pushed_authorization_requests: true
        require_pkce: true
        pkce_challenge_method: 'S256'
        dpop_bound_access_tokens: true
        disable_refresh_token_rotation: true
        token_endpoint_auth_method: 'private_key_jwt'
        token_endpoint_auth_signing_alg: 'PS256'
        id_token_signed_response_alg: 'PS256'
        jwks:
          - key_id: 'example-ps256'
            use: 'sig'
            algorithm: 'PS256'
            key: |
              -----BEGIN PUBLIC KEY-----
              MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A...
              -----END PUBLIC KEY-----
```

| Option                                                                                                                                          | Purpose                                                                 |
| ----------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| [require_pushed_authorization_requests](../../configuration/identity-providers/openid-connect/clients.md#require_pushed_authorization_requests) | Requires this client to use pushed authorization requests.              |
| [require_pkce](../../configuration/identity-providers/openid-connect/clients.md#require_pkce)                                                   | Requires PKCE for this client.                                          |
| [pkce_challenge_method](../../configuration/identity-providers/openid-connect/clients.md#pkce_challenge_method)                                 | Requires the `S256` code challenge method.                              |
| [token_endpoint_auth_method](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method)                       | Must be `private_key_jwt`.                                              |
| [token_endpoint_auth_signing_alg](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_signing_alg)             | The algorithm the client signs its assertions with.                     |
| [id_token_signed_response_alg](../../configuration/identity-providers/openid-connect/clients.md#id_token_signed_response_alg)                   | Must be `PS256`, as `RS256` is not permitted.                           |
| [dpop_bound_access_tokens](../../configuration/identity-providers/openid-connect/clients.md#dpop_bound_access_tokens)                           | Binds access tokens issued to this client to its DPoP key.              |
| [disable_refresh_token_rotation](../../configuration/identity-providers/openid-connect/clients.md#disable_refresh_token_rotation)               | Keeps the refresh token rather than rotating it.                        |
| [jwks](../../configuration/identity-providers/openid-connect/clients.md#jwks)                                                                   | The public keys used to verify the `private_key_jwt` client assertions. |

The client must authenticate using `private_key_jwt` with an algorithm permitted by section 5.4, such as `PS256` or
`ES256`.

By default Authelia only accepts client assertions which carry the explicit `client-authentication+jwt` value in the
JWT `typ` header. Clients which omit the `typ` header, including the OpenID Foundation conformance suite, are rejected
unless the client is configured with
[client_assertion_jwt_validation_header_allow_empty_type](../../configuration/identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_empty_type)
set to `true`. An assertion without the header is treated as having the `JWT` type, so
[client_assertion_jwt_validation_header_allow_types](../../configuration/identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_types)
must also include `JWT`, alongside `client-authentication+jwt`. Only enable these for clients which cannot be configured
to send the header.

## Message Signing

[FAPI 2.0 Message Signing](https://openid.net/specs/fapi-message-signing-2_0-final.html) extends the Security Profile with
signed authorization requests (JAR) and signed authorization responses (JARM). It requires the same provider
configuration, and the following options in addition to the [Client Configuration](#client-configuration) above:

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi2-example'
        response_modes:
          - 'jwt'
        require_signed_request_object: true
        require_request_object_audience_and_lifetime: true
        request_object_signing_alg: 'PS256'
        authorization_signed_response_alg: 'PS256'
```

| Option                                                                                                                                                        | Purpose                                                                               |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| [require_signed_request_object](../../configuration/identity-providers/openid-connect/clients.md#require_signed_request_object)                               | Requires this client to send signed authorization requests.                           |
| [request_object_signing_alg](../../configuration/identity-providers/openid-connect/clients.md#request_object_signing_alg)                                     | The algorithm the client signs its Request Objects with, such as `PS256` or `ES256`.  |
| [require_request_object_audience_and_lifetime](../../configuration/identity-providers/openid-connect/clients.md#require_request_object_audience_and_lifetime) | Requires the `aud`, `nbf`, and `exp` claims, with a lifetime of at most 60 minutes.   |
| [response_modes](../../configuration/identity-providers/openid-connect/clients.md#response_modes)                                                             | Must only include JWT response modes, so that every authorization response is signed. |
| [authorization_signed_response_alg](../../configuration/identity-providers/openid-connect/clients.md#authorization_signed_response_alg)                       | Must be `PS256`, as `RS256` is not permitted.                                         |

The client signs its Request Objects with a key registered in its
[jwks](../../configuration/identity-providers/openid-connect/clients.md#jwks), and must request the `jwt` response mode.

By default Authelia requires the JWT `typ` header of a signed Request Object. Clients which omit it, including the OpenID
Foundation conformance suite, are rejected unless the client is configured with
[request_object_jwt_validation_header_allow_empty_type](../../configuration/identity-providers/openid-connect/clients.md#request_object_jwt_validation_header_allow_empty_type)
set to `true`. Only enable this for clients which cannot be configured to send the header.

## Transport Layer Security

Section 5.2.2 only permits the [BCP 195] recommended cipher suites when TLS 1.2 is used. The TLS connection is
terminated by the proxy in front of Authelia, so the proxy must be configured to only offer TLS 1.2 and TLS 1.3 and,
for TLS 1.2, only the recommended cipher suites. For example with an RSA certificate in NGINX:

```nginx
ssl_protocols TLSv1.2 TLSv1.3;
ssl_ciphers ECDHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-AES256-GCM-SHA384;
ssl_prefer_server_ciphers on;
```

## Refresh Tokens

Section 5.3.2.1 does not permit refresh token rotation except in extraordinary circumstances. Authelia rotates refresh
tokens by default, so FAPI clients should set
[disable_refresh_token_rotation](../../configuration/identity-providers/openid-connect/clients.md#disable_refresh_token_rotation)
to `true`, which keeps the refresh token rather than issuing a new one with each use. The
[refresh_token_grace_period](../../configuration/identity-providers/openid-connect/provider.md#refresh_token_grace_period)
is not a substitute: its maximum of `10 seconds` is shorter than the OpenID Foundation conformance suite waits before
it reuses a rotated refresh token.

[BCP 195]: https://www.rfc-editor.org/info/bcp195
