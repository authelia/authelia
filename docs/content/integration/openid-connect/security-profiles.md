---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Security Profiles"
description: "A guide on configuring Authelia as an OpenID Connect 1.0 Provider which meets the OpenID Foundation FAPI security profiles."
summary: "The provider and client settings which make up a deployment that meets each of the supported FAPI security profiles."
date: 2026-12-12T00:00:00+11:00
draft: false
images: []
weight: 614
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The OpenID Foundation [FAPI] working group publishes security profiles of OAuth 2.0 and OpenID Connect 1.0 which place
additional requirements on the authorization server, the client, and how they interact. This page lists the settings
which make up a deployment of Authelia that meets each of the supported profiles.

| Profile                   | Specification                     | Conformance Test Plan                    | `security_profile` | Section            |
| ------------------------- | --------------------------------- | ---------------------------------------- | ------------------ | ------------------ |
| FAPI 1.0 Baseline         | [FAPI 1.0 Baseline]               | None                                     | `fapi1_baseline`   | [FAPI 1.0](#fapi1) |
| FAPI 1.0 Advanced         | [FAPI 1.0 Advanced]               | `fapi1-advanced-final-test-plan`         | `fapi1_advanced`   | [FAPI 1.0](#fapi1) |
| FAPI 2.0 Security Profile | [FAPI 2.0 Security Profile Final] | `fapi2-security-profile-final-test-plan` | `fapi2`            | [FAPI 2.0](#fapi2) |
| FAPI 2.0 Message Signing  | [FAPI 2.0 Message Signing Final]  | `fapi2-message-signing-final-test-plan`  | `fapi2`            | [FAPI 2.0](#fapi2) |

A client is held to a profile with the
[security_profile](../../configuration/identity-providers/openid-connect/clients.md#security_profile) client option, or
every client is held to one by default with the
[security_profile](../../configuration/identity-providers/openid-connect/provider.md#security_profile) provider option.
A client value overrides the provider value, and the client value `none` opts the client out of the provider value.
When neither is configured the client is not held to a profile. At startup Authelia checks the registration of every
client held to a profile, including its `token_endpoint_auth_method` and the signing algorithms it is configured with,
and checks for each `authelia_url` of the
[session cookies](../../configuration/session/introduction.md#authelia_url) whether the provider is configured so that
the profile can be met. Authelia refuses to start with an error describing each problem found, and an `authelia_url` is
required to determine the issuer.

The option holds each client to what the profile requires of that client, so clients held to different profiles, and
clients which are not held to one, can share an Authelia instance. The provider wide options which the profiles rely on,
such as [dpop](#fapi2-provider-configuration) and [mtls](#fapi2-mutual-tls), still apply to every client registered
with the provider.

The configuration on this page is exercised by integration suites which run the OpenID Foundation conformance suite test
plans against Authelia. This is testing of the profiles and is not a claim of certification.

## FAPI 2.0 {#fapi2}

FAPI 2.0 is made up of the [FAPI 2.0 Security Profile Final], and [FAPI 2.0 Message Signing Final] which extends it with
signed authorization requests and responses. The configuration in this section is exercised by the
`OIDCConformanceFAPI` integration suite.

### Supported Variants {#fapi2-supported-variants}

The suite tests the following two variants of both plans:

| Variant                    | DPoP              | Mutual TLS       |
| -------------------------- | ----------------- | ---------------- |
| Client Authentication Type | `private_key_jwt` | `mtls`           |
| Sender Constraining        | `dpop`            | `mtls`           |
| FAPI Profile               | `plain_fapi`      | `plain_fapi`     |
| Authorization Request Type | `simple`          | `simple`         |
| OpenID                     | `openid_connect`  | `openid_connect` |

The `mtls` client authentication type is the `tls_client_auth` method, and the `mtls` sender constraining is certificate
bound access tokens, both of [RFC8705]. See [Mutual TLS](#fapi2-mutual-tls). Other combinations of these variants, such as
`private_key_jwt` client authentication with `mtls` sender constraining, are not tested.

The Security Profile plan itself fixes the FAPI Authorization Request Method as `unsigned` and the FAPI Response Mode as
`plain_response`. The Message Signing plan is run with `signed_non_repudiation` and `jarm` respectively, see
[Message Signing](#fapi2-message-signing).

The `plain_oauth` variant is not supported, as the userinfo endpoint requires the `openid` scope and Authelia has no
other protected resource to call.

### Provider Configuration {#fapi2-provider-configuration}

{{< callout context="caution" title="Important" icon="outline/alert-triangle" >}}
The `dpop` and `mtls` options are Issuer-wide. They apply to every client registered with the provider and not only to
the clients which are held to the profile. Clients which do not support these requirements will stop working.
{{< /callout >}}

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    hmac_secret: 'insecure_secret_replace_me'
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

| Option                                                                         | Requirement                                                                                                                               |
| ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| [dpop](../../configuration/identity-providers/openid-connect/provider.md#dpop) | Section 5.3.2.1 requires sender constrained access tokens. Enabling and enforcing DPoP, along with the server provided nonce, does this.  |
| [jwks](../../configuration/identity-providers/openid-connect/provider.md#jwks) | Section 5.4 does not permit `RS256` for FAPI clients, so a separate `PS256` key is needed for their ID Tokens, alongside the `RS256` key. |

Pushed authorization requests with the `redirect_uri` parameter and PKCE with the `S256` code challenge method are
required of each client by the `fapi2` security profile itself, see
[Client Configuration](#fapi2-client-configuration), so the provider wide options for them are not needed. Authelia
refuses to start when a client is held to the profile and neither DPoP nor mutual TLS is enabled.

When the [Mutual TLS](#fapi2-mutual-tls) variant is used alongside DPoP the `enforced` option of `dpop` must be `false`, as it
would require a DPoP proof from the Mutual TLS clients, and each DPoP client must set `dpop_bound_access_tokens` instead.

The `RS256` key remains mandatory as it is required by OpenID Connect 1.0, while FAPI clients pin
`id_token_signed_response_alg` to `PS256` so that their ID Tokens are signed with the separate `PS256` key.

The [enable_client_assertion_legacy_audience](../../configuration/identity-providers/openid-connect/provider.md#enable_client_assertion_legacy_audience)
option must remain `false`, which is the default, so that client assertions are only accepted with the Issuer as the
audience.

### Client Configuration {#fapi2-client-configuration}

The `security_profile` option with the value `fapi2` holds the client to the FAPI 2.0 Security Profile. The client must
be confidential and may only register the `code` response type, and the registration is checked at startup. For the
requests the client makes the profile enforces that:

- Authorization requests are pushed, include the `redirect_uri` parameter, use the `code` response type, and use PKCE
  with the `S256` code challenge method.
- The client authenticates with `private_key_jwt` or mutual TLS.
- Access tokens are sender constrained, and are refused when presented unbound or in the URI query.
- Refresh tokens are not rotated.
- The JWTs the client sends and is issued are signed with a permitted algorithm, which are `PS256`, `ES256`, and
  `EdDSA` using Ed25519.
- Authorization responses include the `iss` parameter when an issuer is configured.
- Authorization codes last at most 60 seconds.

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi2-example'
        client_name: 'FAPI 2.0 Example'
        public: false
        security_profile: 'fapi2'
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

| Option                                                                                                                              | Purpose                                                                       |
| ----------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| [security_profile](../../configuration/identity-providers/openid-connect/clients.md#security_profile)                               | Must be `fapi2`, which requires PAR with `redirect_uri` and PKCE with `S256`. |
| [token_endpoint_auth_method](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method)           | Must be `private_key_jwt`.                                                    |
| [token_endpoint_auth_signing_alg](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_signing_alg) | The algorithm the client signs its assertions with.                           |
| [id_token_signed_response_alg](../../configuration/identity-providers/openid-connect/clients.md#id_token_signed_response_alg)       | Must be `PS256`, as `RS256` is not permitted.                                 |
| [dpop_bound_access_tokens](../../configuration/identity-providers/openid-connect/clients.md#dpop_bound_access_tokens)               | Binds access tokens issued to this client to its DPoP key.                    |
| [disable_refresh_token_rotation](../../configuration/identity-providers/openid-connect/clients.md#disable_refresh_token_rotation)   | Keeps the refresh token rather than rotating it.                              |
| [jwks](../../configuration/identity-providers/openid-connect/clients.md#jwks)                                                       | The public keys used to verify the `private_key_jwt` client assertions.       |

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

### Message Signing {#fapi2-message-signing}

[FAPI 2.0 Message Signing Final] extends the Security Profile with signed authorization requests (JAR) and signed
authorization responses (JARM). It requires the same provider configuration, and the following options in addition to
the [Client Configuration](#fapi2-client-configuration) above:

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

### Mutual TLS {#fapi2-mutual-tls}

The Mutual TLS variant authenticates clients with the `tls_client_auth` method and binds their access tokens to the
client certificate, as described by [RFC8705]. The TLS connection is terminated by the proxy in front of Authelia, which
forwards the client certificate to Authelia in a header. The suite uses NGINX, which is configured as described in the
[NGINX](oauth-2.0-mutual-tls-client-authentication-and-binding.md#nginx) section of the
[OAuth 2.0 Mutual-TLS Client Authentication and Binding](oauth-2.0-mutual-tls-client-authentication-and-binding.md)
guide.

The proxy only requests a client certificate on a dedicated hostname, so browsers are never asked for one. This
hostname is advertised to clients in the `mtls_endpoint_aliases` metadata, which clients use for every endpoint they
call directly, such as the token, pushed authorization request, userinfo, and revocation endpoints. The authorization
endpoint is never included as it's called by the browser. The suite uses `https://mtls.example.com:8080` for this, and
its plans use the userinfo endpoint of this hostname as the protected resource, so the access token is presented with
the certificate it's bound to.

```yaml {title="configuration.yml"}
server:
  headers:
    trusted_proxies:
      enable: true
      networks:
        - '10.0.0.5/32'
identity_providers:
  oidc:
    mtls:
      enabled: true
      implementation: 'nginx'
      trust_anchors: |
        -----BEGIN CERTIFICATE-----
        MIIBkTCCATegAwIBAgIQ... (the certificate authority of the client certificates)
        -----END CERTIFICATE-----
      endpoint_aliases:
        - issuer: 'https://auth.example.com'
          url: 'https://mtls.auth.example.com'
```

| Option                                                                                                 | Purpose                                                                                                        |
| ------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------- |
| [trusted_proxies](../../configuration/miscellaneous/server.md#trusted_proxies)                         | Authelia only accepts the certificate header from a trusted proxy, so only the address of the proxy is listed. |
| [implementation](../../configuration/identity-providers/openid-connect/provider.md#implementation)     | The proxy which forwards the client certificate, which determines the header it's read from.                   |
| [trust_anchors](../../configuration/identity-providers/openid-connect/provider.md#trust_anchors)       | The certificate authorities which issue the client certificates for the `tls_client_auth` method.              |
| [endpoint_aliases](../../configuration/identity-providers/openid-connect/provider.md#endpoint_aliases) | The base URL of the hostname which requests the client certificate, advertised in `mtls_endpoint_aliases`.     |

The clients use the following options in place of the `private_key_jwt` and DPoP options of the
[Client Configuration](#fapi2-client-configuration) above. The `jwks` are still required for the
[Message Signing](#fapi2-message-signing) plan, as the client signs its Request Objects with them.

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi2-example'
        token_endpoint_auth_method: 'tls_client_auth'
        tls_client_auth_subject_dn: 'CN=fapi2-example,O=Example'
        tls_client_certificate_bound_access_tokens: true
```

| Option                                                                                                                                                    | Purpose                                                                                           |
| --------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| [token_endpoint_auth_method](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method)                                 | Must be `tls_client_auth`.                                                                        |
| [tls_client_auth_subject_dn](../../configuration/identity-providers/openid-connect/clients.md#tls_client_auth_subject_dn)                                 | The subject distinguished name of the client certificate, which must be issued by a trust anchor. |
| [tls_client_certificate_bound_access_tokens](../../configuration/identity-providers/openid-connect/clients.md#tls_client_certificate_bound_access_tokens) | Binds access tokens issued to this client to its client certificate.                              |

The certificate header must be removed by the proxy on every other hostname and location which reaches Authelia,
including the authorization subrequests of protected applications, as a request through any of them also comes from the
trusted proxy.

### Transport Layer Security {#fapi2-transport-layer-security}

Section 5.2.2 only permits the [BCP 195] recommended cipher suites when TLS 1.2 is used. The TLS connection is
terminated by the proxy in front of Authelia, so the proxy must be configured to only offer TLS 1.2 and TLS 1.3 and,
for TLS 1.2, only the recommended cipher suites. This includes the hostname of the Mutual TLS endpoint aliases. For
example with an RSA certificate in NGINX:

```nginx
ssl_protocols TLSv1.2 TLSv1.3;
ssl_ciphers ECDHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-AES256-GCM-SHA384;
ssl_prefer_server_ciphers on;
```

### Refresh Tokens {#fapi2-refresh-tokens}

Section 5.3.2.1 does not permit refresh token rotation except in extraordinary circumstances. Authelia rotates refresh
tokens by default, so FAPI clients should set
[disable_refresh_token_rotation](../../configuration/identity-providers/openid-connect/clients.md#disable_refresh_token_rotation)
to `true`, which keeps the refresh token rather than issuing a new one with each use. The
[refresh_token_grace_period](../../configuration/identity-providers/openid-connect/provider.md#refresh_token_grace_period)
is not a substitute: its maximum of `10 seconds` is shorter than the OpenID Foundation conformance suite waits before
it reuses a rotated refresh token.

## FAPI 1.0 {#fapi1}

FAPI 1.0 is made up of [FAPI 1.0 Baseline] and [FAPI 1.0 Advanced], which are held to with the `fapi1_baseline` and
`fapi1_advanced` values of the `security_profile` option respectively. The Advanced configuration in this section is
exercised by the `OIDCConformanceFAPI` integration suite, which runs the `fapi1-advanced-final-test-plan` plan.

The FAPI 1.0 specification does not permit access tokens in the URI query. Authelia refuses an access token in the URI
query at runtime for the clients held to a profile, even when
[enable_access_token_uri_query_parameter](../../configuration/identity-providers/openid-connect/provider.md#enable_access_token_uri_query_parameter)
is enabled, but it is recommended to leave that option at its default `false` anyway.

Unlike FAPI 2.0, FAPI 1.0 does not prohibit refresh token rotation, so the examples omit
`disable_refresh_token_rotation`.

### Baseline {#fapi1-baseline}

There is no OpenID Foundation conformance suite test plan for FAPI 1.0 Baseline. It is enforced by the provider and is
covered by unit tests.

The `fapi1_baseline` value of the `security_profile` option holds the client to the following:

- Authorization requests carry a `redirect_uri` using the `https` scheme, and the client must only register `https`
  redirect URIs.
- The `code` or `code id_token` response types are used.
- PKCE is used with the `S256` code challenge method.
- A `nonce` is required when the `openid` scope is requested, and a `state` is required otherwise.
- Confidential clients authenticate with `tls_client_auth`, `self_signed_tls_client_auth`, `client_secret_jwt`, or
  `private_key_jwt`, and public clients may use `none`.

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi1-baseline-example'
        client_name: 'FAPI 1.0 Baseline Example'
        public: false
        security_profile: 'fapi1_baseline'
        redirect_uris:
          - 'https://app.example.com/callback'
        response_types:
          - 'code'
        token_endpoint_auth_method: 'private_key_jwt'
        token_endpoint_auth_signing_alg: 'PS256'
        jwks:
          - key_id: 'example-ps256'
            use: 'sig'
            algorithm: 'PS256'
            key: |
              -----BEGIN PUBLIC KEY-----
              MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A...
              -----END PUBLIC KEY-----
```

### Advanced {#fapi1-advanced}

The `fapi1_advanced` value of the `security_profile` option holds the client to everything in
[Baseline](#fapi1-baseline) which applies to it, and the following:

- The client is confidential and authenticates with `tls_client_auth`, `self_signed_tls_client_auth`, or
  `private_key_jwt`.
- Every authorization request, including those which are pushed, carries a signed request object which holds every
  parameter, with the `aud` claim containing the issuer and the `nbf` and `exp` claims at most 60 minutes apart.
- The `code id_token` response type is used, or the `code` response type with the `jwt` response mode.
- Pushed authorization requests use PKCE with the `S256` code challenge method.
- Access tokens are sender constrained using certificate bound access tokens.
- The JWTs the client sends and is issued are signed with `PS256` or `ES256` only.

The provider must have [mtls](#fapi1-mutual-tls) enabled, an issuer, and a signing key with a permitted algorithm in its
[jwks](../../configuration/identity-providers/openid-connect/provider.md#jwks), which are checked at startup alongside
the registration of each client held to the profile.

The suite tests the four combinations of the following variants, with certificate bound access tokens in every one:

| Client Authentication Type | Authorization Request Method | Response Mode    | Response Type   |
| -------------------------- | ---------------------------- | ---------------- | --------------- |
| `mtls`                     | `by_value`                   | `plain_response` | `code id_token` |
| `mtls`                     | `pushed`                     | `jarm`           | `code`          |
| `private_key_jwt`          | `by_value`                   | `jarm`           | `code`          |
| `private_key_jwt`          | `pushed`                     | `plain_response` | `code id_token` |

The client for a plain response, which sends `code id_token` in the fragment:

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi1-advanced-example'
        client_name: 'FAPI 1.0 Advanced Example'
        public: false
        security_profile: 'fapi1_advanced'
        redirect_uris:
          - 'https://app.example.com/callback'
        scopes:
          - 'openid'
          - 'offline_access'
          - 'profile'
          - 'email'
        response_types:
          - 'code id_token'
        grant_types:
          - 'authorization_code'
          - 'implicit'
          - 'refresh_token'
        response_modes:
          - 'fragment'
        token_endpoint_auth_method: 'private_key_jwt'
        token_endpoint_auth_signing_alg: 'PS256'
        id_token_signed_response_alg: 'PS256'
        request_object_signing_alg: 'PS256'
        require_signed_request_object: true
        require_request_object_audience_and_lifetime: true
        tls_client_certificate_bound_access_tokens: true
        jwks:
          - key_id: 'example-ps256'
            use: 'sig'
            algorithm: 'PS256'
            key: |
              -----BEGIN PUBLIC KEY-----
              MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A...
              -----END PUBLIC KEY-----
```

The client for a signed JWT secured authorization response (JARM) uses the following in place of the response options
above:

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'fapi1-advanced-example'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        response_modes:
          - 'jwt'
        authorization_signed_response_alg: 'PS256'
```

Clients which push their authorization requests also set `require_pushed_authorization_requests`, `require_pkce`, and
`pkce_challenge_method` to `true`, `true`, and `S256` respectively. Clients which authenticate with mutual TLS use the
`tls_client_auth` method in place of `private_key_jwt`, as shown in [Mutual TLS](#fapi1-mutual-tls). See
[Message Signing](#fapi2-message-signing) for the options which sign request objects and responses.

When [mtls](../../configuration/identity-providers/openid-connect/provider.md#mtls) is enabled and an endpoint alias is
configured for the issuer, a `private_key_jwt` client assertion may also use the token endpoint or the pushed
authorization request endpoint of that alias as its audience, in addition to the issuer and those endpoints of the
issuer. A client held to a FAPI 1.0 profile may carry its audience alone or within an array, and at the pushed
authorization request endpoint it may also use the token endpoint as its audience, as RFC 9126 requires.

The OpenID Foundation conformance suite sends request objects and client assertions without the JWT `typ` header, so the
suite clients also enable the
[request_object_jwt_validation_header_allow_empty_type](../../configuration/identity-providers/openid-connect/clients.md#request_object_jwt_validation_header_allow_empty_type)
and
[client_assertion_jwt_validation_header_allow_empty_type](../../configuration/identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_empty_type)
options, which are described in the [FAPI 2.0](#fapi2-client-configuration) section.

### Mutual TLS {#fapi1-mutual-tls}

FAPI 1.0 Advanced requires certificate bound access tokens, so the provider must have `mtls` enabled whichever client
authentication method is used, and the clients must set `tls_client_certificate_bound_access_tokens` to `true`. The
provider configuration, the proxy, and the client options for `tls_client_auth` are the same as those described in the
FAPI 2.0 [Mutual TLS](#fapi2-mutual-tls) section, and in the
[OAuth 2.0 Mutual-TLS Client Authentication and Binding](oauth-2.0-mutual-tls-client-authentication-and-binding.md)
guide.

[BCP 195]: https://www.rfc-editor.org/info/bcp195
[FAPI]: https://openid.net/wg/fapi/
[FAPI 1.0 Baseline]: https://openid.net/specs/openid-financial-api-part-1-1_0.html
[FAPI 1.0 Advanced]: https://openid.net/specs/openid-financial-api-part-2-1_0.html
[FAPI 2.0 Security Profile Final]: https://openid.net/specs/fapi-security-profile-2_0-final.html
[FAPI 2.0 Message Signing Final]: https://openid.net/specs/fapi-message-signing-2_0-final.html
[RFC8705]: https://datatracker.ietf.org/doc/html/rfc8705
