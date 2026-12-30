---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0 Provider"
description: "Configuring the Authelia OpenID Connect 1.0 Provider including issuer settings, signing keys, CORS policy, and all available provider configuration opts."
summary: "Authelia can operate as an OpenID Connect 1.0 Provider. This section describes how to configure this."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 110200
toc: true
aliases:
  - /c/oidc
  - /c/oidc/provider
  - /docs/configuration/identity-providers/oidc.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

**Authelia** currently supports the [OpenID Connect 1.0] Provider role as an open
[**beta**](../../../roadmap/active/openid-connect-1.0-provider.md) feature. We currently do not support the [OpenID Connect 1.0] Relying
Party role. This means other applications that implement the [OpenID Connect 1.0] Relying Party role can use Authelia as
an [OpenID Connect 1.0] Provider similar to how you may use social media or development platforms for login.

The [OpenID Connect 1.0] Relying Party role is the role which allows an application to use GitHub, Google, or other
[OpenID Connect 1.0] Providers for authentication and authorization. We do not intend to support this functionality at
this moment in time.

This section covers the [OpenID Connect 1.0] Provider configuration. For information on configuring individual
registered clients see the [OpenID Connect 1.0 Clients](clients.md) documentation.

More information about the beta can be found in the [roadmap](../../../roadmap/active/openid-connect-1.0-provider.md) and in the
[integration](../../../integration/openid-connect/introduction.md) documentation.

## OpenID Certified™

Authelia is [OpenID Certified™] to conform to the [OpenID Connect™ protocol].

{{< figure src="/images/oid-certification.jpg" width="240" class="center" >}}

For more information please see the
[OpenID Connect 1.0 Integration Documentation](../../../integration/openid-connect/introduction.md#openid-certified).

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    hmac_secret: 'this_is_a_secret_abc123abc123abc'
    jwks:
      - key_id: 'example'
        algorithm: 'RS256'
        use: 'sig'
        key: |
          -----BEGIN PRIVATE KEY-----
          ...
          -----END PRIVATE KEY-----
        certificate_chain: |
          -----BEGIN CERTIFICATE-----
          ...
          -----END CERTIFICATE-----
          -----BEGIN CERTIFICATE-----
          ...
          -----END CERTIFICATE-----
    enable_client_debug_messages: false
    minimum_parameter_entropy: 8
    enforce_pkce: 'public_clients_only'
    enable_pkce_plain_challenge: false
    enable_jwt_access_token_stateless_introspection: false
    discovery_signed_response_alg: 'none'
    discovery_signed_response_key_id: ''
    require_pushed_authorization_requests: false
    require_pushed_authorization_requests_redirect_uri: false
    require_signed_request_object: false
    audience_strategy: 'exact'
    resource_strategy: 'exact'
    security_profile: 'none'
    enable_client_assertion_legacy_audience: false
    enable_rsa1_5_key_management: false
    enable_access_token_uri_query_parameter: false
    enable_device_code_verification_uri_complete: false
    special_use_address_guard:
      disable: false
      allowed_networks:
        - '10.0.0.0/8'
    authorization_policies:
      policy_name:
        default_policy: 'two_factor'
        rules:
          - policy: 'deny'
            subject: 'group:services'
            networks:
              - '192.168.1.0/24'
              - '192.168.2.51'
    lifespans:
      access_token: '1h'
      authorize_code: '1m'
      id_token: '1h'
      refresh_token: '90m'
      refresh_token_maximum: '90 days'
      refresh_token_grace_period: 0
      pushed_authorization_request: '5m'
    token_exchange:
      max_actor_chain_depth: 8
      token_types:
        - 'urn:ietf:params:oauth:token-type:access_token'
        - 'urn:ietf:params:oauth:token-type:refresh_token'
        - 'urn:ietf:params:oauth:token-type:id_token'
        - 'urn:ietf:params:oauth:token-type:id-jag'
      default_requested_token_type: 'urn:ietf:params:oauth:token-type:access_token'
      transaction_tokens:
        trust_domain: ''
        issuer: ''
        lifespan: '5m'
        signing_algorithm: 'RS256'
        copy_request_parameters: false
        replacement:
          enabled: false
          max_chain_length: 8
    identity_assertion_authorization_grant:
      lifespan: '5 minutes'
      single_use: true
      access_token_allowance: 0
      resource_optional: false
      resource_authorization_servers:
        - issuer: 'https://rs.example.com'
          aliases: []
          signing_algorithm: 'RS256'
          max_age: 0
          subject_client_id: 'rs-sso'
          claims_policy: ''
          jwt_dpop_supported: false
          mtls_supported: false
      trusted_issuers:
        - issuer: 'https://idp.example.com'
          jwks_uri: 'https://idp.example.com/jwks.json'
          signing_algorithms:
            - 'RS256'
          clients:
            - 'myapp'
          resources: []
          username_claim: 'sub'
          authentication_methods_references: ''
    claims_policies:
      policy_name:
        id_token: []
        access_token: []
        id_token_audience_mode: 'specification'
        custom_claims:
          claim_name:
            name: 'claim_name'
            attribute: 'attribute_name'
    scopes:
      scope_name:
        claims: []
    dpop:
      enabled: false
      enforced: false
      key_binding: false
      nonce_enforced: false
      nonce_stateless: false
      nonce_lifespan: '5 minutes'
      proof_lifespan: '10 seconds'
      clock_skew: '30 seconds'
      strict_refresh_token_binding: false
      allowed_algorithms:
        - 'RS256'
        - 'RS384'
        - 'RS512'
        - 'ES256'
        - 'ES384'
        - 'ES512'
        - 'PS256'
        - 'PS384'
        - 'PS512'
        - 'Ed25519'
        - 'EdDSA'
    mtls:
      enabled: false
      enforced: false
      strict_refresh_token_binding: false
      implementation: ''
      trust_anchors: ''
      intermediates: ''
      endpoint_aliases:
        - issuer: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
          url: 'https://mtls.{{< sitevar name="domain" nojs="example.com" >}}'
    cors:
      endpoints:
        - 'token'
        - 'revocation'
        - 'introspection'
      allowed_origins:
        - 'https://{{< sitevar name="domain" nojs="example.com" >}}'
      allowed_origins_from_client_redirect_uris: false
    backchannel_logout:
      lifespan: '2 minutes'
      concurrency: 10
    session_management:
      enabled: false
```

## Options

### hmac_secret

{{< confkey type="string" required="yes" secret="yes" >}}

The HMAC secret used to sign the [JWT]'s. The provided string is hashed to a SHA256 ([RFC6234]) byte string for the
purpose of meeting the required format.

It's **strongly recommended** this is a
[Random Alphanumeric String](../../../reference/guides/generating-secure-values.md#generating-a-random-alphanumeric-string)
with 64 or more characters.

### jwks

{{< confkey type="list(object)" required="yes" >}}

The list of issuer JSON Web Keys. At least one of these must be an RSA Private key and be configured with the RS256
algorithm. Can also be used to configure many types of JSON Web Keys for the issuer such as the other RSA based JSON Web
Key formats and ECDSA JSON Web Key formats.

The default key for each algorithm is decided based on the order of this list. The first key for each algorithm is
considered the default if a client is not configured to use a specific key id. For example if a client has
[id_token_signed_response_alg](clients.md#id_token_signed_response_alg) `ES256` and
[id_token_signed_response_key_id](clients.md#id_token_signed_response_key_id) is not specified then the first `ES256`
key in this list is used.

The following is a contextual example (see below for information regarding each option):

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    jwks:
      - key_id: 'example'
        algorithm: 'RS256'
        use: 'sig'
        key: |
          -----BEGIN PRIVATE KEY-----
          ...
          -----END PRIVATE KEY-----
        certificate_chain: |
          -----BEGIN CERTIFICATE-----
          ...
          -----END CERTIFICATE-----
          -----BEGIN CERTIFICATE-----
          ...
          -----END CERTIFICATE-----
```

#### key_id

{{< confkey type="string" default="<thumbprint of public key>" required="no" >}}

Completely optional, and generally discouraged unless there is a collision between the automatically generated key id's.
If provided must be a unique string with 100 or fewer characters, with a recommendation to use a length less
than 15. In addition, it must meet the following rules:

- Match the regular expression `^[a-zA-Z0-9](([a-zA-Z0-9._~-]*)([a-zA-Z0-9]))?$` which should enforce the following rules:
  - Start with an alphanumeric character.
  - End with an alphanumeric character.
  - Only contain the [RFC3986 Unreserved Characters](https://datatracker.ietf.org/doc/html/rfc3986#section-2.3).

The default if this value is omitted is the first 7 characters of the public key SHA256 thumbprint encoded into
hexadecimal, followed by a hyphen, then followed by the lowercase algorithm value.

#### use

{{< confkey type="string" default="sig" required="no" >}}

The key usage. Defaults to `sig`. Available options are `sig` and `enc`.

#### algorithm

{{< confkey type="string" default="RS256" required="situational" >}}

The algorithm for this key. This value typically optional as it can be automatically detected based on the type of key
in some situations.

See the response object table in the [integration guide](../../../integration/openid-connect/introduction.md#response-object)
for more information. The `Algorithm` column lists supported values, the `Key` column references the required
[key](#key) type constraints that exist for the algorithm, and the `JWK Default Conditions` column briefly explains the
conditions under which it's the default algorithm.

The deprecated `EdDSA` identifier is accepted as an alternative to `Ed25519` for compatibility with clients
implementing [RFC8037], and a key configured with either identifier satisfies a request for the other, however
`Ed25519` is recommended.

At least one `RSA256` key must be provided.

#### key

{{< confkey type="string" required="yes" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The methods described to generate this value often output both a Private Key and Public Key. This option only accepts
a Private Key. See the [certificate_chain](#certificate_chain) for Public Key configuration options; though this isn't
necessary in most situations.
{{< /callout >}}

The private key used to sign or encrypt the [OpenID Connect 1.0] issued [JWT]'s when using this JWK. The key must be
generated by the administrator and can be done by following the
[Generating an RSA Keypair](../../../reference/guides/generating-secure-values.md#generating-an-rsa-keypair) guide.

The key _**MUST**_:

- Be a PEM block encoded in the DER base64 format ([RFC4648]).
- Be either:
  - An RSA private key:
    - Encoded in conformance to the [PKCS#8] or [PKCS#1] specifications.
    - Have a key size of at least 2048 bits.
    - Have a public exponent which is odd and at least 3.
  - An ECDSA private key:
    - Encoded in conformance to the [PKCS#8] or [SECG1] specifications.
    - Use one of the following elliptical curves:
      - P-256.
      - P-384.
      - P-512.
- Include matching public key data if the [certificate_chain](#certificate_chain) is provided for the first certificate in the chain.
- Be consistent, i.e. the public key data must be derived from the private key data.
- Be usable with the configured [algorithm](#algorithm), for example the `ES384` algorithm requires an ECDSA key using
  the P-384 curve.

[PKCS#8]: https://datatracker.ietf.org/doc/html/rfc5208
[PKCS#1]: https://datatracker.ietf.org/doc/html/rfc8017
[SECG1]: https://datatracker.ietf.org/doc/html/rfc5915

It is recommended that you use a file to specify this particular option. In particular we recommend enabling the
`template` [file filter](../../methods/files.md#file-filters) and using the following example to assuming the path to
the file is `/config/secrets/oidc/jwks/rsa.2048.key`:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    jwks:
      - key: {{ secret "/config/secrets/oidc/jwks/rsa.2048.key" | mindent 10 "|" | msquote }}
```

#### certificate_chain

{{< confkey type="string" required="no" >}}

{{< callout context="tip" title="Not Required" icon="outline/alert-triangle" >}}
This option is rarely required as most clients do not support validating these values in the JSON Web Key Set document.
{{< /callout >}}

The certificate chain/bundle to be used with the [key](#key) DER base64 ([RFC4648])
encoded PEM format used to sign/encrypt the [OpenID Connect 1.0] [JWT]'s. When configured it enables the [x5c] and [x5t]
JSON Web Key's in the JSON Web Key Set
[Discoverable Endpoint](../../../integration/openid-connect/introduction.md#discoverable-endpoints) as per [RFC7517].

[RFC7517]: https://datatracker.ietf.org/doc/html/rfc7517
[x5c]: https://datatracker.ietf.org/doc/html/rfc7517#section-4.7
[x5t]: https://datatracker.ietf.org/doc/html/rfc7517#section-4.8

The certificate chain _**MUST**_:

- Include matching public key data for the [key](#key).
- Include only certificates valid for the current date.
- Contain only generally valid certificates.
- Include only sequentially signed certificates i.e. the first certificate must be signed by the second certificate
  (if provided) and the second certificate must be signed by the third (if provided), and so on.

### enable_client_debug_messages

{{< confkey type="boolean" default="false" required="no" >}}

Allows additional debug messages to be sent to the clients.

### minimum_parameter_entropy

{{< confkey type="integer" default="8" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Changing this value is generally discouraged, reducing it from the default can theoretically
make certain scenarios less secure. It is highly encouraged that if your OpenID Connect 1.0 Relying Party sends these
parameters with a lower length than the default that they implement a change rather than changing this value.
{{< /callout >}}

This controls the minimum length of the `nonce` and `state` parameters when they are present in an authorization
request. Setting this value to `-1` completely disables this validation.

The `state` parameter is optional, as described in
[RFC6749 Section 4.1.1](https://datatracker.ietf.org/doc/html/rfc6749#section-4.1.1), and an authorization request
which omits it is not rejected. Relying Parties which do not use [PKCE](#enforce_pkce) or the OpenID Connect 1.0
`nonce` parameter should send a `state` parameter which is bound to the user-agent to protect against Cross-Site Request
Forgery as described in [RFC9700 Section 4.7.1](https://datatracker.ietf.org/doc/html/rfc9700#section-4.7.1). The
`nonce` parameter remains required where OpenID Connect 1.0 requires it, such as for the implicit and hybrid flows.

### enforce_pkce

{{< confkey type="string" default="public_clients_only" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Changing this value to `never` is generally discouraged, reducing it from the default can
theoretically make certain client-side applications (mobile applications, SPA) vulnerable to CSRF and authorization code
interception attacks.
{{< /callout >}}

[Proof Key for Code Exchange](https://datatracker.ietf.org/doc/html/rfc7636) enforcement policy: if specified, must be
either `never`, `public_clients_only` or `always`.

If set to `public_clients_only` (default), [PKCE] will be required for public clients and for clients with the `native`
[application_type](clients.md#application_type) using the [Authorization Code Flow], as described by
[RFC9700 Section 2.1.1](https://datatracker.ietf.org/doc/html/rfc9700#section-2.1.1) and
[RFC8252 Section 8.1](https://datatracker.ietf.org/doc/html/rfc8252#section-8.1).

When set to `always`, [PKCE] will be required for all clients using the Authorization Code flow.

Without [PKCE] only the `nonce` parameter allows a client to detect an authorization code which was injected into it. Unless
this is set to `always` a warning is logged when an authorization code is issued for a request which has neither. The
[OAuth 2.1](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1-18#section-7.5.1.1) draft requires these requests
to be rejected, so a future version may do so by default.

We recommend setting this to `always` for new installations, as
[RFC9700 Section 2.1.1](https://datatracker.ietf.org/doc/html/rfc9700#section-2.1.1) also recommends [PKCE] for
confidential clients. It's not the default because the authorization requests of an existing client which doesn't use
[PKCE] would be rejected. An existing installation should check that every client supports it first, or can require it
for one client at a time with the [require_pkce](clients.md#require_pkce) client option. There is no client option which
exempts a client when this is set to `always`.

### enable_pkce_plain_challenge

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Changing this value is generally discouraged. Applications should use the `S256`
[PKCE](https://datatracker.ietf.org/doc/html/rfc7636) challenge method instead.
{{< /callout >}}

Allows [PKCE] `plain` challenges when set to `true`.

### enable_jwt_access_token_stateless_introspection

{{< confkey type="boolean" default="false" required="no" >}}

Allows [JWT Access Tokens](https://oauth.net/2/jwt-access-tokens/) to be introspected using a stateless model where
the JWT claims have all of the required introspection information, and assumes that they have not been revoked. This is
strongly discouraged unless you have a very specific use case.

A client with an [access_token_signed_response_alg](clients.md#access_token_signed_response_alg) or
[access_token_signed_response_key_id](clients.md#access_token_signed_response_key_id) must be configured for this option to
be enabled.

### discovery_signed_response_alg

{{< confkey type="string" default="none" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Many clients do not support this option and it has a performance cost. It's therefore recommended
unless you have a specific need that you do not enable this option.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
When the [discovery_signed_response_key_id](#discovery_signed_response_key_id) is defined this value must either not be
configured or be the algorithm of that key. Prior to v4.40.0 this value was ignored in that situation.
{{< /callout >}}

The algorithm used to sign the [OAuth 2.0 Authorization Server Metadata] and [OpenID Connect Discovery 1.0] responses.
Per the specifications this Signed JSON Web Token is stored in the `signed_metadata` value using the compact encoding.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information including
the algorithm column for supported values.

With the exclusion of `none` which excludes the `signed_metadata` value, the algorithm chosen must have a key
configured in the [jwks](#jwks) section to be considered valid.

See the response object section of the [integration guide](../../../integration/openid-connect/introduction.md#response-object)
for more information including the algorithm column for supported values.

### discovery_signed_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Many clients do not support this option and it has a performance cost. It's therefore recommended
unless you have a specific need that you do not enable this option.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value automatically configures the [discovery_signed_response_alg](#discovery_signed_response_alg)
value with the algorithm of the specified key.
{{< /callout >}}

The algorithm used to sign the [OAuth 2.0 Authorization Server Metadata] and [OpenID Connect Discovery 1.0] responses.
The value of this must one of those provided or calculated in the [jwks](#jwks). Per the specifications this Signed JSON
Web Token is stored in the `signed_metadata` value using the compact encoding.

### require_pushed_authorization_requests

{{< confkey type="boolean" default="false" required="no" >}}

When enabled all authorization requests must use the [Pushed Authorization Requests] flow.

### require_pushed_authorization_requests_redirect_uri

{{< confkey type="boolean" default="false" required="no" >}}

When enabled every [Pushed Authorization Requests] request must include the `redirect_uri` parameter, even when the
client has only a single registered redirect URI. This is required by the FAPI 2.0 Security Profile. This applies to
every client of the Issuer.

### require_signed_request_object

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option as it requires every client to sign its authorization requests.
{{< /callout >}}

When enabled all authorization requests for all clients must be provided as a signed
[Request Object](../../../integration/openid-connect/introduction.md#request-object) via either the `request` or
`request_uri` parameter as described in [JWT-Secured Authorization Request]. Unsigned Request Objects (i.e. those using
the `none` algorithm) do not satisfy this requirement, and as such no client may be configured with a
[request_object_signing_alg](clients.md#request_object_signing_alg) of `none` when this option is enabled.

This applies to requests made to the [Pushed Authorization Requests] endpoint in addition to the Authorization Endpoint.
To enforce it for individual clients see the client [require_signed_request_object](clients.md#require_signed_request_object)
configuration option.

### audience_strategy

{{< confkey type="string" default="exact" required="no" >}}

The strategy used to match the values a client requests via the `audience` parameter against the client
[audience](clients.md#audience). This can be overridden for individual clients via the client
[audience_strategy](clients.md#audience_strategy) option.

|  Value   | Description                                                                                                                                                     |
| :------: | :-------------------------------------------------------------------------------------------------------------------------------------------------------------- |
|  exact   | Each requested value must exactly match a permitted value. Values may be any opaque string.                                                                     |
| wildcard | As per `exact`, with the addition that a permitted absolute URI ending in `/*` also permits any requested URI which has the portion before the `*` as a prefix. |

### resource_strategy

{{< confkey type="string" default="exact" required="no" >}}

The strategy used to match the [RFC8707] resource indicators a client requests via the `resource` parameter, as well as
the URL of a request using [Bearer Authorization](../../../integration/openid-connect/oauth-2.0-bearer-token-usage.md),
against the client [resource](clients.md#resource). This can be overridden for individual clients via the client
[resource_strategy](clients.md#resource_strategy) option.

|  Value   | Description                                                                                                                                                                                                                   |
| :------: | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
|  exact   | Each requested resource must exactly match a permitted resource.                                                                                                                                                              |
|  prefix  | Each requested resource must be a permitted resource or a path beneath one on a path segment boundary, i.e. `https://app.example.com/api` permits `https://app.example.com/api/users` but not `https://app.example.com/api2`. |
| wildcard | As per `exact`, with the addition that a permitted resource ending in `/*` also permits any requested resource which has the portion before the `*` as a prefix.                                                              |

Neither the `prefix` nor the `wildcard` strategy matches a requested resource which contains a dot segment, an encoded
slash, or a fragment. The `prefix` strategy additionally requires the scheme, host, and query to be identical and never
matches a requested resource which contains userinfo.

### security_profile

{{< confkey type="string" default="none" required="no" >}}

The security profile clients are held to by default. A client may override it with the client
[security_profile](clients.md#security_profile) option, and the value `none` opts a client out.

|      Value       | Description                                        |
| :--------------: | :------------------------------------------------- |
|      `none`      | Clients are not held to a security profile.        |
| `fapi1_baseline` | Clients are held to FAPI 1.0 Baseline.             |
| `fapi1_advanced` | Clients are held to FAPI 1.0 Advanced.             |
|     `fapi2`      | Clients are held to the FAPI 2.0 Security Profile. |

The registrations of the clients held to a profile are checked at startup. See the
[Security Profiles](../../../integration/openid-connect/security-profiles.md) integration guide for details.

### enable_client_assertion_legacy_audience

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Enabling this option is generally discouraged. Clients should be configured to use the issuer identifier as the sole
audience of their client assertions instead.
{{< /callout >}}

By default, and as required by [RFC10070], the `aud` claim of a client assertion used by the `client_secret_jwt` and
`private_key_jwt` [token_endpoint_auth_method](clients.md#token_endpoint_auth_method) values must contain the issuer
identifier as its sole value. Enabling this option permits the legacy behavior where the `aud` claim may instead
contain the URL of the endpoint the client is authenticating to, and may contain more than one value.

### enable_rsa1_5_key_management

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Enabling this option is generally discouraged. Clients should be configured to use `RSA-OAEP-256` or one of the
`ECDH-ES` key management algorithms instead.
{{< /callout >}}

Permits the `RSA1_5` JSON Web Encryption key management algorithm. This algorithm is vulnerable to Bleichenbacher
padding oracle attacks and both [RFC8725 Section 3.2] and [RFC7518 Section 8.3] advise against its use. When disabled
the algorithm is not advertised in the discovery metadata, is not used to encrypt any response, and is not accepted to
decrypt any request object or client assertion. Any client `*_encrypted_response_alg` option or issuer
[jwks](#jwks) key configured with the `RSA1_5` algorithm is a configuration error unless this option is enabled.

### enable_access_token_uri_query_parameter

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Enabling this option is generally discouraged. Clients should send the Bearer Access Token in the `Authorization`
header instead.
{{< /callout >}}

Permits the Bearer Access Token to be sent in the `access_token` URI query parameter at the UserInfo and Introspection
endpoints as described in [RFC6750 Section 2.3]. Access Tokens in a URI leak through logs, browser history, and the
`Referer` header, and the [OAuth 2.1] draft requires them to be ignored. When disabled only the `Authorization` header
and the form-encoded body parameter are accepted.

### enable_device_code_verification_uri_complete

{{< confkey type="boolean" default="false" required="no" >}}

Includes the `verification_uri_complete` in the [RFC8628] Device Authorization Response. This value embeds the user
code in the verification URI so the user does not have to enter it, which is convenient, but [RFC10027 Section 6.1.14]
recommends omitting it as it makes it easier for an attacker to trick a user into approving a device they do not
control.

### special_use_address_guard

The guard refuses connections to special-use addresses, such as loopback, private, and link-local addresses, when
fetching a location supplied by a client such as the `jwks_uri` or a `request_uri`, as required by
[draft-ietf-oauth-rfc8725bis Section 3.10], and when delivering a Logout Token to a client's
[backchannel_logout_uri](clients.md#backchannel_logout_uri). The HTTP proxy is not used for these requests while the
guard is enabled.

#### disable

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Disabling the guard is generally discouraged. Use [allowed_networks](#allowed_networks) to permit specific internal
networks instead.
{{< /callout >}}

Disables the guard entirely which permits locations supplied by clients to be fetched from any address.

#### allowed_networks

{{< confkey type="list(string)" syntax="network" required="no" >}}

The list of networks the guard permits connections to even when they are special-use addresses. This is useful when a
client has a `jwks_uri` or `backchannel_logout_uri` hosted on an internal network. Items in this list can also be named
[Network Definitions](../../definitions/network.md).

### authorization_policies

{{< confkey type="dictionary(object)" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This section is aimed at providing authorization customization for various
[OpenID Connect 1.0 Registered Clients](clients.md#authorization_policy). This section should not be confused with the
[Access Control Rules](../../security/access-control.md#rules) section, the way these policies are used and the options
available are distinctly and intentionally different to those of the
[Access Control Rules](../../security/access-control.md#rules) unless explicitly specified in this section. The reasons
for the differences are clearly explained in the
[OpenID Connect 1.0 FAQ](../../../integration/openid-connect/frequently-asked-questions.md#why-doesnt-the-access-control-configuration-work-with-openid-connect-10)
and [ADR1](../../../reference/architecture-decision-log/1.md). These policies specifically apply solely to Authorization Requests and
should not be used as a crutch for applications which do not implement the most basic
level of access control on their end.
{{< /callout >}}

The authorization policies section allows creating custom authorization policies which can be applied to clients. This
is useful if you wish to only allow specific users to access specific clients i.e. RBAC. It's generally recommended
however that users rely on the [OpenID Connect 1.0] relying party to provide RBAC controls based on the available
claims.

Each policy applies one of the effective policies which can be either `one_factor` or `two_factor` as per the standard
policies, or also the `deny` policy which is exclusively available via these configuration options.

Each rule within a policy is matched in order where the first fully matching rule is the applied policy. If the `deny`
rule is matched the user is not asked for consent and it is considered a rejected consent and returns an
[OpenID Connect 1.0] `access_denied` error.

The key for the policy itself is the name of the policy, which is used when configuring the client
[authorization_policy](clients.md#authorization_policy) option. In the example we name the policy `policy_name`.

The follow example shows a policy named `policy_name` which will `deny` access to users in the `services` group, with
a default policy of `two_factor` for everyone else. This policy is applied to the client with id
`client_with_policy_name`. You should refer to the below headings which describe each configuration key in more detail.

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    authorization_policies:
      policy_name:
        default_policy: 'two_factor'
        rules:
          - policy: 'deny'
            subject: 'group:services'
            networks:
              - '192.168.1.0/24'
              - '192.168.2.51'
    clients:
      - client_id: 'client_with_policy_name'
        authorization_policy: 'policy_name'
```

#### default_policy

{{< confkey type="string" default="two_factor" required="no" >}}

The default effective policy if none of the rules are able to determine the effective policy.

#### rules

{{< confkey type="list(object)" required="yes" >}}

The list of rules which this policy should consider when choosing the effective policy. This must be included for the
policy to be considered valid.

##### policy

{{< confkey type="string" default="two_factor" required="no" >}}

The policy which is applied if this rule matches. Valid values are `one_factor`, `two_factor`, and `deny`.

##### subject

{{< confkey type="list(list(string))" required="situational" >}}

_**Situational Note:** Either this option or the [networks](#networks) must be configured or this rule is considered
invalid._

The subjects criteria as per the [Access Control Configuration](../../security/access-control.md#subject).

##### networks

{{< confkey type="list(string)" syntax="network" required="situational" >}}
{{< callout context="danger" title="Security Note" icon="outline/rocket" >}}
The rules can only apply to the Authorization Code Flow when the resource owner is optionally providing
consent to the Authorization Request. While this is not a major issue for the [subject](#subject) criteria, the users
IP address may change and there is no technical way to enforce this check after consent has been granted and the tokens
have been issued. See [ADR1](../../../reference/architecture-decision-log/1.md) for more information.

At the Token Endpoint the request comes from the client and not the user, so these rules are never matched against the
IP address of the client. When the grant was authorized by the user, such as the Authorization Code and Device
Authorization grants and the Refresh Token grant which continues them, the rules are evaluated against the IP address
the user authorized the grant from, so a change to the policy or to the user is enforced when tokens are issued or
refreshed. A grant authorized before the IP address of the user was recorded is only refused when no rule could permit
the user from any network. For a Token Exchange the rules are evaluated against the user the token was issued for and a
rule with networks which matches the user is treated as possibly applying: the required level is the strictest of those
rules and the rule that would otherwise decide (the first matching rule without networks, or the
[default_policy](#default_policy)).
{{< /callout >}}

_**Situational Note:** Either this option or the [subject](#subject) must be configured or this rule is considered
invalid._

The list of networks this rule applies to. Items in this list can also be named
[Network Definitions](../../definitions/network.md).

### lifespans

Token lifespans configuration. It's generally recommended keeping these values similar to the default values and to
utilize refresh tokens. For more information read this documentation about the [token lifespan].

#### access_token

{{< confkey type="string,integer" syntax="duration" default="1 hour" required="no" >}}

The default maximum lifetime of an access token.

#### refresh_token

{{< confkey type="string,integer" syntax="duration" default="1 hour 30 minutes" required="no" >}}

The default maximum lifetime of a refresh token. The refresh token can be used to obtain new refresh tokens as well as
access tokens or id tokens with an up-to-date expiration.

A good starting point is 50% more or 30 minutes more (which ever is less) time than the highest lifespan out of the
[access token](#access_token) lifespan and the [id token](#id_token) lifespan. For instance the default for all of these
is 60 minutes, so the default refresh token lifespan is 90 minutes.

#### refresh_token_maximum

{{< confkey type="string,integer" syntax="duration" default="90 days" required="no" >}}

The default maximum lifetime of the refresh tokens of a single authorization grant, measured from when the first refresh
token of the grant is issued. When a refresh token is used to obtain a new refresh token, the new refresh token has the
[refresh_token](#refresh_token) lifespan but never expires after this maximum, so a client which continually refreshes
its tokens must eventually send the user through a new authorization. This includes refresh tokens granted with the
`offline_access` scope. The value `0` uses the default, and a negative value such as `-1` applies no maximum.

When a client requests the `offline_access` scope the user is told this maximum when they're asked for consent.

When this option isn't configured and a [refresh_token](#refresh_token) lifespan is configured to be longer than the
default, that lifespan is the maximum instead so it isn't shortened.

The maximum of a grant which was authorized before a maximum applied to it, such as before upgrading to a version with
this default, is measured from the next time its refresh token is used.

Setting a maximum is required for browser-based applications by
[RFC10017 Section 6.3.2.3](https://datatracker.ietf.org/doc/html/rfc10017#section-6.3.2.3) and is recommended for all
clients. A value lower than the [refresh_token](#refresh_token) lifespan shortens the lifespan of every refresh token
of the grant.

#### refresh_token_grace_period

{{< confkey type="string,integer" syntax="duration" default="0 seconds" required="no" >}}

The default time a rotated refresh token remains redeemable after it is first redeemed. Each redemption within this
period issues a new access token and refresh token, which allows a client to retry a refresh token request whose
response was lost. Once the period ends, redeeming the refresh token is treated as a replay and revokes every token of
the authorization grant. The value `0` disables the grace period so a refresh token can only be redeemed once.

The grace period never extends past the expiration of the refresh token, does not apply to clients with refresh token
rotation disabled, and does not apply to public clients unless their refresh tokens are sender-constrained via DPoP or
mutual TLS, as recommended by [RFC9700 Section 4.14.2](https://datatracker.ietf.org/doc/html/rfc9700#section-4.14.2).
It should be kept short, as a few seconds is generally sufficient to recover from a lost response. The maximum value
is `10 seconds`.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Each redemption within the grace period issues its own refresh token, and all of them remain valid after the period
ends. If a refresh token is stolen and redeemed within the period this is not detected as a replay, and the stolen
access lasts until a rotated refresh token is replayed, the grant is revoked, or the refresh tokens expire. Configuring
a [refresh_token_maximum](#refresh_token_maximum) limits how long this is possible.
{{< /callout >}}

#### id_token

{{< confkey type="string,integer" syntax="duration" default="1 hour" required="no" >}}

The default maximum lifetime of an ID token.

#### authorize_code

{{< confkey type="string,integer" syntax="duration" default="1 minute" required="no" >}}

The default maximum lifetime of an authorize code.

#### device_code

{{< confkey type="string,integer" syntax="duration" default="10 minutes" required="no" >}}

The default maximum lifetime of an device code.

#### pushed_authorization_request

{{< confkey type="string,integer" syntax="duration" default="5 minutes" required="no" >}}

The maximum lifetime of a [Pushed Authorization Request](https://datatracker.ietf.org/doc/html/rfc9126), returned to the
client as `expires_in`. It must be at least `5 seconds` and less than `10 minutes`, which is the limit set by the
[FAPI 2.0 Security Profile](https://openid.net/specs/fapi-security-profile-2_0-final.html#section-5.3.2.2).

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The lifetime is measured from when the client pushes the request and is not extended while the user signs in. A user who
takes longer than this to sign in, including any second factor, has to start again from the client. Lowering this value
is not recommended.
{{< /callout >}}

#### custom

{{< confkey type="dictionary(object)" required="no" >}}

The custom lifespan configuration allows customizing the lifespans per-client. The custom lifespans must be utilized
with the client [lifespan](clients.md#lifespan) option which applies those settings to that client. Custom lifespans
can be configured in a very granular way, either solely by the token type, or by the token type for each grant type.
If a value is omitted it automatically uses the next value in the precedence tree. The tree is as follows:

1. Custom by token type and by grant.
2. Custom by token type.
3. Global default value.

The key for the custom lifespan itself is the name of the lifespan, which is used when configuring the client
[lifespan](clients.md#lifespan) option. In the example we name the lifespan `lifespan_name`.

The `refresh_token_maximum` and `refresh_token_grace_period` options apply to the whole authorization grant rather
than an individual token, so they are only available directly in the custom lifespan and not per grant type. When they
are omitted or `0` the global [refresh_token_maximum](#refresh_token_maximum) and
[refresh_token_grace_period](#refresh_token_grace_period) values are used respectively. A `refresh_token_grace_period`
of `-1` disables the grace period, and a `refresh_token_maximum` of `-1` applies no maximum, for the clients using the
custom lifespan regardless of the global value.

##### Example

The following is an exhaustive example of all of the options available. Each of these options must follow all of the
same rules as the [access_token](#access_token), [authorize_code](#authorize_code), [id_token](#id_token), and
[refresh_token](#refresh_token) global default options. The global lifespan options are included for reference purposes.

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    lifespans:
      access_token: '1h'
      refresh_token: '90m'
      refresh_token_maximum: '30d'
      refresh_token_grace_period: '0s'
      id_token: '1h'
      authorize_code: '1m'
      device_code: '10m'
      custom:
        lifespan_name:
          access_token: '1h'
          refresh_token: '90m'
          refresh_token_maximum: '7d'
          refresh_token_grace_period: '10s'
          id_token: '1h'
          authorize_code: '1m'
          device_code: '10m'
          grants:
            authorize_code:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
            device_code:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
            implicit:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
            client_credentials:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
            refresh_token:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
            jwt_bearer:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
            token_exchange:
              access_token: '1h'
              refresh_token: '90m'
              id_token: '1h'
```

### token_exchange

Global [OAuth 2.0 Token Exchange](https://oauth.net/2/token-exchange/) configuration. Per-client options are documented
in the [clients](clients.md#subject_token_types_supported) section. See the
[OAuth 2.0 Token Exchange](../../../integration/openid-connect/oauth-2.0-token-exchange.md) integration guide for how
these options are used.

#### max_actor_chain_depth

{{< confkey type="integer" default="8" required="no" >}}

The maximum depth of the nested `act` claim chain permitted in a token exchange. The minimum value is `1`.

#### token_types

{{< confkey type="list(string)" default="urn:ietf:params:oauth:token-type:access_token, urn:ietf:params:oauth:token-type:refresh_token, urn:ietf:params:oauth:token-type:id_token" required="no" >}}

The token types the token exchange grant is enabled for. Each value must be the exact token type identifier, and
the values are used to validate the per-client [subject_token_types_supported](clients.md#subject_token_types_supported),
[actor_token_types_supported](clients.md#actor_token_types_supported), and
[request_token_types_supported](clients.md#request_token_types_supported) options, which may only contain values listed
here. The supported values are:

- `urn:ietf:params:oauth:token-type:access_token`
- `urn:ietf:params:oauth:token-type:refresh_token`
- `urn:ietf:params:oauth:token-type:id_token`
- `urn:ietf:params:oauth:token-type:txn_token`
- `urn:ietf:params:oauth:token-type:id-jag`

The `urn:ietf:params:oauth:token-type:txn_token` value enables [Transaction Tokens](#transaction_tokens) and is never
accepted as an `actor_token` type.

The `urn:ietf:params:oauth:token-type:id-jag` value enables issuing Identity Assertion JWT Authorization Grants, and is
required when, and only permitted when, the
[resource_authorization_servers](#resource_authorization_servers) option is configured. It may only be requested and is
never accepted as a `subject_token` or `actor_token` type.

#### default_requested_token_type

{{< confkey type="string" default="urn:ietf:params:oauth:token-type:access_token" required="no" >}}

The token type issued when a token exchange request omits the `requested_token_type` parameter. It must be one of the
configured [token_types](#token_types), and it may not be `urn:ietf:params:oauth:token-type:refresh_token`,
`urn:ietf:params:oauth:token-type:txn_token`, or `urn:ietf:params:oauth:token-type:id-jag`. A client which does not configure
[request_token_types_supported](clients.md#request_token_types_supported) defaults to a list containing only this value.

#### transaction_tokens

{{< confkey type="object" required="no" >}}

Configures the issuance of Transaction Tokens as per the
[Transaction Tokens](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-transaction-tokens-11) draft. This section
may only be configured when [token_types](#token_types) includes `urn:ietf:params:oauth:token-type:txn_token`.

See [Transaction Tokens](../../../integration/openid-connect/oauth-2.0-token-exchange.md#transaction-tokens) in
the integration guide for the requirements of a Transaction Token request.

##### trust_domain

{{< confkey type="string" required="yes" >}}

The trust domain of the Transaction Tokens. This value is required when [token_types](#token_types) includes
`urn:ietf:params:oauth:token-type:txn_token`, and is the `aud` claim of every Transaction Token issued.

##### issuer

{{< confkey type="string" required="no" >}}

The issuer of the Transaction Tokens. When not configured the issuer of the provider is used. When configured it must
differ from the issuer of the provider.

##### lifespan

{{< confkey type="duration" default="5m" required="no" >}}

The lifespan of Transaction Tokens. This should be kept short as Transaction Tokens are intended to represent a single
call chain.

##### signing_algorithm

{{< confkey type="string" default="RS256" required="no" >}}

The algorithm used to sign Transaction Tokens. It must match the algorithm of one of the keys configured in the
[jwks](#jwks) option.

##### copy_request_parameters

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Only enable this option when every workload which is permitted to request Transaction Tokens is trusted for the values
it sends, as these values are included in the Transaction Token and are relied upon by downstream workloads.
{{< /callout >}}

When enabled the `request_context` and `request_details` parameters of the request are copied into the `rctx` and
`tctx` claims of the Transaction Token respectively.

##### replacement

{{< confkey type="object" required="no" >}}

Configures the replacement of an existing Transaction Token with a new Transaction Token. Only clients which enable
[token_exchange_txn_token_replacement](clients.md#token_exchange_txn_token_replacement) may perform a replacement. See
[Replacement](../../../integration/openid-connect/oauth-2.0-token-exchange.md#replacement) in the integration guide.

###### enabled

{{< confkey type="boolean" default="false" required="no" >}}

Enables the replacement of Transaction Tokens.

###### max_chain_length

{{< confkey type="integer" default="8" required="no" >}}

The maximum length of the chain of replaced Transaction Tokens. The minimum value is `1`.

### identity_assertion_authorization_grant

Global configuration for the Identity Assertion JWT Authorization Grant ([ID-JAG]), as described in the
[IETF Draft](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-identity-assertion-authz-grant). Both roles of the
draft are supported:

- **Issue:** Authelia acts as the Identity Provider. A client exchanges a user's ID Token or refresh token, using
  [OAuth 2.0 Token Exchange](https://oauth.net/2/token-exchange/) with the `requested_token_type` of
  `urn:ietf:params:oauth:token-type:id-jag`, for a signed grant which a Resource Authorization Server accepts. This is
  enabled by listing `urn:ietf:params:oauth:token-type:id-jag` in the [token_exchange: token_types](#token_types)
  option, and configured by [resource_authorization_servers](#resource_authorization_servers) and the per-client
  [relationships](clients.md#identity_assertion_authorization_grant_relationships).
- **Redeem:** Authelia acts as the Resource Authorization Server. A client presents a grant issued by an external
  trusted issuer using the `urn:ietf:params:oauth:grant-type:jwt-bearer` grant type, or the
  `urn:ietf:params:oauth:grant-type:jwt-dpop` grant type for a [dpop](#dpop) bound grant, and receives an Access Token.
  This is configured by [trusted_issuers](#trusted_issuers).

See the [Identity Assertion JWT Authorization Grant](clients.md#identity-assertion-jwt-authorization-grant) section of
the clients documentation for the security model and examples.

#### lifespan

{{< confkey type="duration" syntax="duration" default="5 minutes" required="no" >}}

The duration an issued grant is valid for. This should be short. A value above `1 hour` produces a warning. A value of
`0` applies the default.

#### single_use

{{< confkey type="boolean" default="true" required="no" >}}

Determines if a presented grant may only be redeemed once. The `jti` of every redeemed grant is recorded until the grant
expires, and a second presentation is rejected with `invalid_grant`. Disabling this is not recommended.

#### access_token_allowance

{{< confkey type="duration" syntax="duration" default="0" required="no" >}}

The additional duration the Access Token issued from a redeemed grant may remain valid beyond the remaining lifetime of
the grant. When `0` the Access Token does not outlive the grant.

#### resource_optional

{{< confkey type="boolean" default="false" required="no" >}}

Determines if the `resource` parameter is optional when a client requests a grant for a relationship which defines
[resources](clients.md#resources). When `false` the `resource` parameter is required for those relationships. This can
be overridden per client with
[identity_assertion_authorization_grant_resource_optional](clients.md#identity_assertion_authorization_grant_resource_optional).

#### resource_authorization_servers

{{< confkey type="list(object)" required="no" >}}

The Resource Authorization Servers which grants may be issued for. A client can only request a grant for a Resource
Authorization Server which it has a [relationship](clients.md#identity_assertion_authorization_grant_relationships)
with. This option may only be configured, and must be configured, when the
[token_exchange: token_types](#token_types) option includes `urn:ietf:params:oauth:token-type:id-jag`.

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    token_exchange:
      token_types:
        - 'urn:ietf:params:oauth:token-type:access_token'
        - 'urn:ietf:params:oauth:token-type:refresh_token'
        - 'urn:ietf:params:oauth:token-type:id_token'
        - 'urn:ietf:params:oauth:token-type:id-jag'
    identity_assertion_authorization_grant:
      resource_authorization_servers:
        - issuer: 'https://rs.example.com'
          aliases:
            - 'https://rs.example.com/alias'
          signing_algorithm: 'RS256'
          max_age: 0
          subject_client_id: 'rs-sso'
          claims_policy: 'rs-claims'
          jwt_dpop_supported: false
          mtls_supported: false
```

##### issuer

{{< confkey type="string" syntax="uri" required="yes" >}}

The issuer identifier of the Resource Authorization Server. It becomes the `aud` claim of the grant. It must be an
absolute URL with the `https` scheme, must be unique across all Resource Authorization Servers, and must not be the same
as the issuer of this provider.

##### aliases

{{< confkey type="list(string)" required="no" >}}

Additional values of the `audience` request parameter which identify this Resource Authorization Server. Each value must
be unique across the [issuer](#issuer) and aliases of all Resource Authorization Servers, and must not be the same as the
issuer of this provider. The grant is always issued with the [issuer](#issuer) as the audience.

##### signing_algorithm

{{< confkey type="string" default="RS256" required="no" >}}

The JWS algorithm used to sign grants issued for this Resource Authorization Server. Authelia must have a
[JSON Web Key](#jwks) for the algorithm.

##### max_age

{{< confkey type="duration" syntax="duration" default="0" required="no" >}}

The maximum duration since the user last authenticated which is permitted for a grant to be issued. When `0` no maximum
is applied.

##### subject_client_id

{{< confkey type="string" required="yes" >}}

The identifier of the registered client which represents this Resource Authorization Server as an SSO relying party. The
`sub` claim of the grant is the subject an ID Token issued to this client carries, which means the Resource
Authorization Server sees the same `sub` for the user as it does at SSO login, including when the client uses the
pairwise [subject identifier type](clients.md#sector_identifier_uri).

The [authorization_policy](clients.md#authorization_policy) of this client is also evaluated against the user when a
grant is issued, in addition to that of the requesting client.

##### claims_policy

{{< confkey type="string" required="no" >}}

The name of a [claims_policies](#claims_policies) entry. The claims the policy lists for the ID Token are included in
the grant (for example `email`), resolved from the user's current attributes with every scope treated as granted. When
not configured no claims are included in the grant. The `tenant` and `aud_tenant` claims are never included.

##### jwt_dpop_supported

{{< confkey type="boolean" default="false" required="no" >}}

Determines if the Resource Authorization Server supports the `urn:ietf:params:oauth:grant-type:jwt-dpop` grant type, i.e.
DPoP bound grants. When [dpop](#dpop) is enabled and the token exchange request carries a DPoP proof, the grant is bound
to the key of the proof. When this option is `false` such a request is refused with `invalid_request` rather than being
issued an unbound grant. This option has no effect when [dpop](#dpop) is not enabled.

##### mtls_supported

{{< confkey type="boolean" default="false" required="no" >}}

Determines if the Resource Authorization Server supports client certificate bound grants, i.e. it enforces the
`x5t#S256` confirmation of the grant. When [mtls](#mtls) is enabled and the token exchange request must be bound to the
client certificate, the grant is bound to that certificate. When this option is `false` such a request is refused with
`invalid_request`, as a server which ignores the confirmation would issue unbound tokens. This option has no effect when
[mtls](#mtls) is not enabled or when the grant is bound to a DPoP key instead.

#### trusted_issuers

{{< confkey type="list(object)" required="no" >}}

The external issuers whose grants this provider accepts. A grant can only be redeemed by a client listed in the
`clients` option of the issuer of the grant.

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    identity_assertion_authorization_grant:
      trusted_issuers:
        - issuer: 'https://idp.example.com'
          jwks_uri: 'https://idp.example.com/jwks.json'
          signing_algorithms:
            - 'RS256'
          clients:
            - 'myapp'
          resources:
            - 'https://api.example.com'
          username_claim: 'sub'
          authentication_methods_references: >-
            has(claims.amr) && 'mfa' in claims.amr ? ['pwd', 'otp'] : ['pwd']
```

##### issuer

{{< confkey type="string" syntax="uri" required="yes" >}}

The issuer identifier matched with an exact string comparison against the `iss` claim of the presented grant. It must be
unique across all trusted issuers, must not be the same as the issuer of this provider, and must not be longer than 512
characters.

##### jwks_uri

{{< confkey type="string" syntax="uri" required="situational" >}}

The URI of the JWKS endpoint used to validate grants from this issuer. It must use the `https` scheme. Exactly one of
this option and `jwks` is required.

##### jwks

{{< confkey type="list(object)" required="situational" >}}

The static public keys used to validate grants from this issuer, in the same format as the client
[jwks](clients.md#jwks) option. Exactly one of this option and [jwks_uri](#jwks_uri) is required. Every key must have
the `use` of `sig`, an RS, PS, or ES algorithm, and a unique `key_id`, and RSA keys must be at least 2048 bits.

##### signing_algorithms

{{< confkey type="list(string)" default="RS256" required="no" >}}

The JWS algorithms grants from this issuer may be signed with. Only the RS, PS, and ES families are accepted.

##### clients

{{< confkey type="list(string)" required="yes" >}}

The identifiers of the registered clients which are permitted to present grants from this issuer. At least one client is
required: an empty list never means every client. Each client must exist, must be confidential, and must have the
`urn:ietf:params:oauth:grant-type:jwt-bearer` or `urn:ietf:params:oauth:grant-type:jwt-dpop` grant type. A client which
has either grant type must be listed here by at least one trusted issuer. Each client must also have a
[consent_mode](clients.md#consent_mode) which resolves to `implicit` or `pre-configured`, as explicit consent cannot be
obtained when redeeming a grant; a client whose `consent_mode` is `explicit`, or is `auto` and resolves to `explicit`, is
rejected when the configuration is loaded.

##### resources

{{< confkey type="list(string)" required="no" >}}

The resources this provider governs for grants from this issuer. A grant which names a resource not listed here is
rejected. Each value must be an absolute URI.

##### username_claim

{{< confkey type="string" required="yes" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
The trusted issuer is fully trusted to assert the identity of any user of this provider, including administrators: a
grant naming a user is accepted as that user without any further authentication. The claim configured here must
therefore be immutable and controlled by administrators of the external identity provider, never by its users. The
`preferred_username` claim is not suitable unless the external identity provider guarantees this, as
[OpenID Connect Core 1.0 Section 5.7](https://openid.net/specs/openid-connect-core-1_0.html#ClaimStability) states it is
neither guaranteed to be unique nor stable. The [authorization_policy](clients.md#authorization_policy) of the redeeming
client is the only per-user restriction applied to redeemed grants.
{{< /callout >}}

The claim of the verified grant whose value is the username of the user in this provider, for example `sub` when the
external identity provider uses the usernames of this provider as subject identifiers. The claim must be a non-empty
string. The user is looked up in the user provider at the time of redemption: a user which does not exist or is
disabled is rejected with `invalid_grant`. The username returned by the user provider, not the value of the claim, is
used to identify the user, so values which the user provider resolves to the same user identify the same user.

##### authentication_methods_references

{{< confkey type="string" required="no" >}}

A [Common Expression Language](https://cel.dev/) expression which maps the verified claims of the grant to the
[RFC8176](https://datatracker.ietf.org/doc/html/rfc8176) `amr` values recorded for the redeemed Access Token. External
identity providers use their own `amr` values (for example `mfa`) which Authelia does not recognize, so this mapping is
how the strength of the original authentication is conveyed. The mapped `amr` values are stored on the redeemed Access
Token, are used to evaluate the [authorization_policy](clients.md#authorization_policy) of the redeeming client, and are
reported by introspection.

The expression has a single variable, `claims`, which is a map of the verified claims of the grant, and it must return
a `list(string)`. The type is checked when the configuration is loaded, and `claims.amr` on its own has the dynamic type
so it is rejected; produce the list explicitly.

```yaml {title="configuration.yaml"}
authentication_methods_references: >-
  has(claims.amr) && 'mfa' in claims.amr ? ['pwd', 'otp'] : ['pwd']
```

Authelia treats a user as having authenticated with multiple factors only when the result contains both a knowledge
factor (for example `pwd`) and a possession factor (for example `otp`, `hwk`, or `sw`). Other values are recorded but do
not affect the level.

An expression which fails to evaluate, for example because it references a claim which is missing without checking it
with `has()`, rejects the redemption with `invalid_grant`; it never falls back to a level. When the expression is empty
a single factor is recorded. The `auth_time` claim of the grant is recorded as the authentication time.

As the default [authorization_policy](clients.md#authorization_policy) of a client is `two_factor`, a client listed in
`clients` can only redeem grants from an issuer without this expression when its policy permits `one_factor`. A
warning is logged at startup for each listed client whose policy never permits `one_factor`.

### claims_policies

{{< confkey type="string" syntax="dictionary" common="dictionary-reference" required="no" >}}

The claims policies are policies which allow customizing the behavior of claims and the available claims for a
particular client.

The keys under `claims_policies` is an arbitrary value that can be used in the
[OpenID Connect 1.0 Client](clients.md#claims_policy) as the [claims_policy](clients.md#claims_policy) value.

#### id_token

{{< confkey type="list(string)" required="no" >}}

{{< callout context="danger" title="Security Notice" icon="outline/alert-octagon" >}}
This option is a escape hatch which should not normally be used. It allows confidential personally identifiable
information to be hydrated into the ID Token which is not normally encrypted. In addition this behavior is only
necessary for clients which do not actually support OpenID Connect 1.0 and indicates a significant bug with the client.

This also is a common indicator that the client uses claims other than `iss` and `sub` to link users with the provider,
which is a fairly significant security issue.

For these reasons this option is highly discouraged and it's recommended the client in question fixes this significant
bug instead. This option is provided only on a best effort basis
{{< /callout >}}

The list of claims automatically copied to the ID Token in addition to the standard ID Token claims provided the
relevant scope was granted.

#### id_token_audience_mode

{{< confkey type="string" default="specification" required="no" >}}

The ID Token audience derivation mode for clients using this claims policy. It's recommended this is not configured
as the default mode is the correct mode in almost all situations, and if are considering changing this first read
the section on audiences in the [Integration Guide](../../../integration/openid-connect/introduction.md#audiences),
as there may be unintended security issues caused for relying parties that trust Authelia as a provider if you're not
cautious.

The following table describes all of the modes. Please note that any mode value prefixed with `experimental-` may be
removed or renamed without notice, and it's suggested if you're using these modes that you start a
[Discussion](https://github.com/authelia/authelia/discussions/new?category=show-and-tell) showcasing how you're using
a specific mode so we can adequately gauge its overall value.

|         Value         |                                                   Description                                                   |
| :-------------------: | :-------------------------------------------------------------------------------------------------------------: |
|    `specification`    |           This is the specification compliant mode where only the client id is recorded in the claim.           |
| `experimental-merged` | This mode includes the same value as `specification` but also merges the granted audience from the Access Token |

#### access_token

{{< confkey type="list(string)" required="no" >}}

The list of claims automatically copied to the Access Token in addition to the standard JWT Profile claims provided the
relevant scope was granted.

#### custom_claims

{{< confkey type="string" syntax="dictionary" common="dictionary-reference" required="no" >}}

The list of claims available in this policy in addition to the standard claims. These claims are anchored to attributes
which can either be concrete attributes from the [first factor](../../first-factor/introduction.md) backend or can be
those defined via [definitions](../../definitions/user-attributes.md).

The keys under `custom_claims` are arbitrary values, and by default are the claim name and attribute values.

##### name

{{< confkey type="string" required="no" >}}

The claim name for this claim. By default it's the same as the dictionary key.

##### attribute

{{< confkey type="string" required="no" >}}

The attribute name that this claim returns. By default it's the same as the dictionary key.

### scopes

{{< confkey type="string" syntax="dictionary" common="dictionary-reference" required="no" >}}

A list of scope definitions available in addition to the standard ones.

The keys under `scopes` are arbitrary values which are the names of the scopes.

#### claims

{{< confkey type="list(string)" required="no" >}}

The claims to be available to this scope.

If the scope is configured in a [OpenID Connect 1.0 Client](clients.md#scopes) in the [scopes](clients.md#scopes) then
every claim available in this list must either be a Standard Claim or must be fulfilled by the
[claims_policy](clients.md#claims_policy).

### dpop

Configures the Demonstrating Proof of Possession characteristics of this issuer.

{{< callout context="note" title="Storage Considerations" icon="outline/info-circle" >}}
Demonstrating Proof of Possession adds writes to the [storage](../../storage/introduction.md) backend which should be
considered when sizing it:

- Every accepted proof is recorded so that it can't be replayed, which
  [RFC9449 Section 11.1](https://datatracker.ietf.org/doc/html/rfc9449#section-11.1) requires. This is one write for
  every request to the `token`, `pushed-authorization-request`, and `userinfo` endpoints which carries a proof, and for
  every request to the [authz endpoints](../../miscellaneous/server-endpoints-authz.md#schemes) which presents a `DPoP`
  bound Access Token. The authz endpoints are typically called for every request to a protected application so this is
  usually the dominant source.
- When [nonce_enforced](#nonce_enforced) is enabled every nonce challenge and every successful token response writes
  a new nonce. A nonce challenge is issued before the client has authenticated, so the
  [rate limits](../../miscellaneous/server-endpoint-rate-limits.md#openid_connect_token) of the `token`,
  `pushed-authorization-request`, and `userinfo` endpoints are what bounds this. Enabling
  [nonce_stateless](#nonce_stateless) removes these writes entirely.

Both records are only retained until they expire, which is fixed by [proof_lifespan](#proof_lifespan) and
[clock_skew](#clock_skew) for proofs and by [nonce_lifespan](#nonce_lifespan) for nonces, and expired records are
removed every 30 minutes. Keeping these options short keeps the tables small. The SQLite backend serializes writes, so
deployments which expect a high request rate with `DPoP` bound Access Tokens should use PostgreSQL or MySQL instead.
{{< /callout >}}

#### enabled

{{< confkey type="boolean" default="false" required="no" >}}

Enables Demonstrating Proof of Possession functionality. Disabling it causes tokens and grants which are already bound
by it to be rejected, with `invalid_grant` at the token endpoint, `invalid_token` when used as a bearer credential, and
as inactive at the introspection endpoint.

#### enforced

{{< confkey type="boolean" default="false" required="no" >}}

Enforces Demonstrating Proof of Possession usage by all clients.

#### key_binding

{{< confkey type="boolean" default="false" required="no" >}}

Enables [OpenID Connect Key Binding 1.0] functionality, which allows a client to request an ID Token bound to the same
proof-of-possession key its Access Token is bound to, by requesting the `bound_key` scope alongside `openid` and
supplying the `dpop_jkt` parameter.

This requires [enabled](#enabled) to also be true as the key binding is established from the Demonstrating Proof of
Possession proof. Key binding is available to the Authorization Code Flow and the Device Authorization Flow only.

When enabled the `bound_key` scope is advertised in the discovery document, and clients which should be able to request
it must include it in their [scopes](clients.md#scopes).

Disabling this option after a grant was granted the `bound_key` scope prevents that grant, including its Refresh Tokens,
from being redeemed, as the ID Token issued for it would no longer carry the key binding. The client must perform a new
authorization to obtain a grant.

As [OpenID Connect Key Binding 1.0 Section 2.2](https://openid.net/specs/openid-connect-key-binding-1_0.html#section-2.2)
requires the End-User to consent to a key which was not previously bound to the client, a remembered consent of a client
using the `pre-configured` [consent_mode](clients.md#consent_mode) only applies to a request for the `bound_key` scope
when that consent was given for the same key. A request binding any other key prompts the End-User for consent again.
Clients using the `implicit` [consent_mode](clients.md#consent_mode) never prompt for consent, including for a newly
bound key.

#### nonce_enforced

{{< confkey type="boolean" default="false" required="no" >}}

Enforces the Demonstrating Proof of Possession nonce mechanism.

#### nonce_stateless

{{< confkey type="boolean" default="false" required="no" >}}

Issues Demonstrating Proof of Possession nonces which carry the time at the server and are authenticated with a key
derived from the [hmac_secret](#hmac_secret), as permitted by
[RFC9449 Section 11.1](https://datatracker.ietf.org/doc/html/rfc9449#section-11.1), rather than storing each nonce. Such
a nonce is validated without the storage backend, removing the write every nonce otherwise requires.

The security properties are the same in both modes: a nonce is valid for any client until it expires per
[nonce_lifespan](#nonce_lifespan), and it is the proof replay protection which prevents a proof being used twice.
Every instance of Authelia must share the same [hmac_secret](#hmac_secret), and changing it invalidates every
outstanding nonce, which clients recover from by retrying with the nonce provided in the resulting challenge.

#### nonce_lifespan

{{< confkey type="string,integer" syntax="duration" default="5 minutes" required="no" >}}

Configures how long the Demonstrating Proof of Possession nonce values are valid for.

#### proof_lifespan

{{< confkey type="string,integer" syntax="duration" default="10 seconds" required="no" >}}

Configures how long after the issued at `iat` claim a Demonstrating Proof of Possession proof remains valid. Together
with [clock_skew](#clock_skew) this fixes the window a proof is accepted in: a proof is accepted from one clock skew
before its `iat` until one lifespan plus one clock skew after it.

#### clock_skew

{{< confkey type="string,integer" syntax="duration" default="30 seconds" required="no" >}}

Configures the tolerance allowed for disagreement between this server's clock and the client's when judging the issued
at `iat` claim of a Demonstrating Proof of Possession proof. It widens the acceptance window fixed by
[proof_lifespan](#proof_lifespan) at both ends, i.e. the default allows the `iat` to be up to 30 seconds ahead of this
server's clock.

A warning is logged when this option or [proof_lifespan](#proof_lifespan) is greater than 1 minute, or when
[nonce_lifespan](#nonce_lifespan) is greater than 1 hour. Every proof remains replayable to a party which captured it
for the window these options fix, and its replay record is retained for that same window, so a long window both weakens
the protection and grows the storage it requires.

#### strict_refresh_token_binding

{{< confkey type="boolean" default="false" required="no" >}}

Requires the Demonstrating Proof of Possession bound Refresh Tokens of confidential clients to only be redeemed with a
proof for the key they are bound to.

[RFC9449 Section 5](https://datatracker.ietf.org/doc/html/rfc9449#section-5) only binds the Refresh Tokens of public
clients to the proof-of-possession key, as a confidential client already authenticates when it redeems one. When this
option is disabled the grant of a confidential client is re-bound to the key of the proof presented with the refresh
request, which permits the client to rotate its key. When enabled a Refresh Token which was stolen alongside the client
credentials can't be redeemed without the original key.

The Refresh Tokens of public clients, and of grants whose ID Tokens are key bound via [key_binding](#key_binding), are
always strictly bound regardless of this option. Individual clients can opt into strict binding with the
[dpop_strict_refresh_token_binding](clients.md#dpop_strict_refresh_token_binding) client option.

#### allowed_algorithms

{{< confkey type="list(string)" default="RS256, RS384, RS512, ES256, ES384, ES512, PS256, PS384, PS512, Ed25519, EdDSA" required="no" >}}

The JWS algorithms a Demonstrating Proof of Possession proof may be signed with. This list is also advertised in the
`dpop_signing_alg_values_supported` discovery metadata value and in the `algs` parameter of the `DPoP`
`WWW-Authenticate` challenge. Only asymmetric algorithms are permitted, as a proof demonstrates possession of a private
key.

The following values are permitted: `RS256`, `RS384`, `RS512`, `ES256`, `ES384`, `ES512`, `PS256`, `PS384`, `PS512`,
`Ed25519`, `EdDSA`, `ML-DSA-44`, `ML-DSA-65`, and `ML-DSA-87`.

Deployments which must comply with [FAPI 2.0 Security Profile](https://openid.net/specs/fapi-security-profile-2_0-final.html)
should restrict this to `PS256`, `ES256`, and `Ed25519` (or its deprecated `EdDSA` identifier), as that profile does
not permit any other algorithms.

### mtls

Configures the [RFC8705](https://datatracker.ietf.org/doc/html/rfc8705) Mutual-TLS characteristics of this issuer,
which are Mutual-TLS client authentication (the `tls_client_auth` and `self_signed_tls_client_auth` client
authentication methods) and certificate-bound Access Tokens. See the
[OAuth 2.0 Mutual-TLS Client Authentication and Binding](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md) integration guide for an explanation of
these features, the trust model, and the configuration of each proxy.

{{< callout context="danger" title="Security Notice" icon="outline/alert-octagon" >}}
When a reverse proxy terminates TLS, Authelia trusts the certificate header forwarded by a trusted proxy as the client's
certificate. Every proxy must overwrite or remove the certificate headers on every route which reaches Authelia, and
not only on the Mutual-TLS host. See the [Trust Model](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#trust-model) and
[Proxy Configuration](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#proxy-configuration) sections of the integration guide.
{{< /callout >}}

The certificate is obtained in [proxy mode](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#proxy-mode) when the [implementation](#implementation) option is
configured, and in [connection mode](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#connection-mode) from Authelia's own TLS listener otherwise.

#### enabled

{{< confkey type="boolean" default="false" required="no" >}}

Enables Mutual-TLS functionality. Disabling it causes tokens and grants which are already bound by it to be rejected,
with `invalid_grant` at the token endpoint, `invalid_token` when used as a bearer credential, and as inactive at the
introspection endpoint.

#### enforced

{{< confkey type="boolean" default="false" required="no" >}}

Enforces certificate-bound Access Tokens for all clients. This option can't be enabled at the same time as the
`enforced` option of [dpop](#dpop). Configuration validation fails if this option is enabled while [enabled](#enabled-2)
is disabled. See the [integration guide](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#certificate-bound-tokens).

#### strict_refresh_token_binding

{{< confkey type="boolean" default="false" required="no" >}}

Requires the certificate-bound Refresh Tokens of confidential clients to only be redeemed with the certificate they are
bound to, instead of being re-bound to the certificate presented with the refresh request. Configuration validation
fails if this option is enabled while [enabled](#enabled-2) is disabled. See the
[integration guide](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#refresh-token-binding).

#### implementation

{{< confkey type="string" required="no" >}}

The TLS terminating proxy implementation which forwards the client certificate in headers. When empty Authelia is in
connection mode, which requires Authelia to [serve TLS](../../miscellaneous/server.md#tls) with the
[client_authentication](../../miscellaneous/server.md#client_authentication) option configured as `verify_if_given` or
`request`. Valid values are `rfc9440`, `nginx`, `envoy`, `caddy`, `traefik`, and `haproxy`. The header names are
determined by the implementation and can't be configured, see the [integration guide](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#proxy-mode) for the headers
of each value.

This option always requires [trusted_proxies](../../miscellaneous/server.md#trusted_proxies) to be enabled, and
requires at least one of its networks to be configured unless Authelia listens on a unix socket.

#### trust_anchors

{{< confkey type="string" required="situational" >}}

The PEM encoded certificates which are trusted to issue client certificates for the `tls_client_auth` method. Without
this option the `tls_client_auth` method is unavailable, and any client configured to use it fails validation, unless
Authelia is in connection mode with the [client_authentication](../../miscellaneous/server.md#client_authentication)
option configured as `verify_if_given` and [client_certificates](../../miscellaneous/server.md#client_certificates)
configured. See the [integration guide](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#pki-client-authentication).

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    mtls:
      trust_anchors: |
        -----BEGIN CERTIFICATE-----
        MIIC...
        -----END CERTIFICATE-----
```

#### intermediates

{{< confkey type="string" required="situational" >}}

The PEM encoded intermediate certificates used to build the chain of a client certificate for the `tls_client_auth`
method. These are required when using the `nginx` or `caddy` [implementation](#implementation) as these proxies forward
only the leaf certificate. See the [integration guide](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#pki-client-authentication).

#### endpoint_aliases

{{< confkey type="list(object)" required="no" >}}

A list of Mutual-TLS endpoint aliases which are advertised in the `mtls_endpoint_aliases` discovery metadata value. It is
strongly recommended to use a dedicated hostname for the Mutual-TLS endpoints, so that browsers are never asked to
present a certificate. Configuration validation fails if this option is configured while [enabled](#enabled-2) is
disabled. See the [integration guide](../../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#endpoint-aliases) for the behavior of an alias host.

##### issuer

{{< confkey type="string" required="yes" >}}

The `authelia_url` of a [session cookie](../../session/introduction.md#authelia_url) which is the issuer the alias
applies to. It must be an absolute URL with the `https` scheme.

##### url

{{< confkey type="string" required="yes" >}}

The base URL of the alias. It must be an absolute URL with the `https` scheme, must have no path, must be unique, and
must not have the same host as the `authelia_url` of any session cookie. A request is only treated as an alias request
when its host matches the host of this URL exactly, including any port, as forwarded by the proxy.

### cors

Some [OpenID Connect 1.0] Endpoints need to allow cross-origin resource sharing; however, some are optional. This section allows
you to configure the optional parts. We reply with CORS headers when the request includes the Origin header.

#### endpoints

{{< confkey type="list(string)" required="no" >}}

A list of endpoints to configure with cross-origin resource sharing headers. It is recommended that the `userinfo`
option is at least in this list. The potential endpoints which this can be enabled on are as follows:

- device-authorization
- pushed-authorization-request
- token
- revocation
- introspection
- userinfo
- end-session

The `authorization` endpoint is not permitted as Cross-Origin Resource Sharing must not be supported by the
Authorization Endpoint as the client does not access this endpoint directly, instead the client redirects the user-agent
to it, as described by [RFC9700 Section 2.6](https://datatracker.ietf.org/doc/html/rfc9700#section-2.6). If it is
configured it is ignored and a warning is logged.

When [dpop](#dpop) is [enabled](#enabled) the `DPoP-Nonce` response header is added to the
`Access-Control-Expose-Headers` header on the `pushed-authorization-request`, `token`, and `userinfo` endpoints, which
are the endpoints that issue a nonce challenge. Without this a browser based client cannot read the nonce it is required
to echo in the proof of its next request, so the challenge can never be satisfied. The `WWW-Authenticate` response
header is also exposed on the `userinfo` endpoint, as
[RFC9449 Section 7.1](https://datatracker.ietf.org/doc/html/rfc9449#section-7.1) requires for a browser based client to
read the challenge of a protected resource.

The `device-authorization`, `pushed-authorization-request`, and `token` endpoints permit the `Authorization` request
header in a preflight request, as clients may authenticate at these endpoints using the `client_secret_basic` method.

#### allowed_origins

{{< confkey type="list(string)" required="no" >}}

A list of permitted origins.

Any origin with https is permitted unless this option is configured or the
[allowed_origins_from_client_redirect_uris](#allowed_origins_from_client_redirect_uris) option is enabled. This means
you must configure this option manually if you want http endpoints to be permitted to make cross-origin requests to the
[OpenID Connect 1.0] endpoints, however this is not recommended.

Origins must only have the scheme, hostname and port, they may not have a trailing slash or path.
Origins are compared in the same form browsers send them: the scheme and hostname are lowercased, internationalized
domain names are converted to Punycode, and the default port for the scheme is removed.

In addition to an Origin URI, you may specify the wildcard origin in the allowed_origins. It MUST be specified by itself
and the [allowed_origins_from_client_redirect_uris](#allowed_origins_from_client_redirect_uris) MUST NOT be enabled. The
wildcard origin is denoted as `*`. Examples:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    cors:
      allowed_origins: "*"
```

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    cors:
      allowed_origins:
        - "*"
```

#### allowed_origins_from_client_redirect_uris

{{< confkey type="boolean" default="false" required="no" >}}

Automatically adds the origin portion of all redirect URI's on all clients to the list of
[allowed_origins](#allowed_origins), provided they have the scheme http or https and do not have the hostname of
localhost.

### backchannel_logout

Configures the delivery of the Logout Tokens of [OpenID Connect Back-Channel Logout 1.0], which is described in
[Back-Channel Logout](../../../integration/openid-connect/openid-connect-1.0-sessions.md#back-channel-logout).

#### lifespan

{{< confkey type="string,integer" syntax="duration" default="2 minutes" required="no" >}}

The duration a Logout Token is valid for, which also bounds how long Authelia waits for a client to respond to a single
delivery, up to 30 seconds. This should be long enough for a client to accept a token which was delayed in transit, and
short enough that a token which is intercepted is of little use. [OpenID Connect Back-Channel Logout 1.0] recommends a
lifespan of no more than two minutes, and a longer lifespan logs a warning at startup. The lifespan must be at least one
second, as the times in a Logout Token are measured in seconds.

#### concurrency

{{< confkey type="integer" default="10" required="no" >}}

The maximum number of Logout Tokens each instance of Authelia delivers at the same time, which applies to the
deliveries of every logout combined. Raising this notifies a large number of clients sooner at the cost of more simultaneous outbound requests. A
delivery waiting for one of these to become available doesn't spend its [lifespan](#lifespan) waiting. A single client is
delivered at most a quarter of this many at the same time, rounded down but at least one, so a client which doesn't
respond can't delay the deliveries to the others. The exception is a value of 1, as the deliveries are then made one at
a time and each waits for the one before it. This must be at least 1.

### session_management

Configures [OpenID Connect Session Management 1.0], which is described in
[Session Management](../../../integration/openid-connect/openid-connect-1.0-sessions.md#session-management) along with
its limitations.

#### enabled

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="caution" title="Discouraged" icon="outline/alert-triangle" >}}
Session Management is discouraged as it may not function in browsers which block third-party cookies. Clients should use
[Back-Channel Logout](clients.md#backchannel_logout_uri) and
[RP-Initiated Logout](clients.md#post_logout_redirect_uris) instead, and this option should only be enabled for a client
which requires it and supports neither. See the
[Recommendations](../../../integration/openid-connect/openid-connect-1.0-sessions.md#recommendations).
{{< /callout >}}

Enables [OpenID Connect Session Management 1.0], which allows a client to detect that the login state of the End-User
changed. Enabling this has the following effects:

- The check session iframe is served and advertised in the provider discovery metadata. This is the only page of Authelia
  which any site can load in an iframe, and it has no content the End-User can interact with.
- An additional cookie which the script of this iframe reads, named with the suffix `_ua_state`, is issued beside the
  [session cookies](../../session/introduction.md#same_site-1). The value is a keyed hash which changes when the End-User
  signs in or out, and it can't be used to access the session.
- Authorization responses include the `session_state` parameter when the `openid` scope is requested, unless the
  `redirect_uri` has no host, such as the private-use redirect URI `com.example.app:/callback`.

Browsers which block third-party cookies prevent this from functioning for clients on a different site to Authelia,
see the [limitations](../../../integration/openid-connect/openid-connect-1.0-sessions.md#limitations).

### clients

{{< confkey type="list(object)" required="yes" >}}

See the [OpenID Connect 1.0 Registered Clients](clients.md) documentation for configuring clients.

## Integration

To integrate Authelia's [OpenID Connect 1.0] implementation with a relying party please see the
[integration docs](../../../integration/openid-connect/introduction.md).

[token lifespan]: https://docs.apigee.com/api-platform/antipatterns/oauth-long-expiration
[OpenID Connect 1.0]: https://openid.net/connect/
[OAuth 2.0 Authorization Server Metadata]: https://oauth.net/2/authorization-server-metadata/
[OpenID Connect Discovery 1.0]: https://openid.net/specs/openid-connect-discovery-1_0.html
[Token Endpoint]: https://openid.net/specs/openid-connect-core-1_0.html#TokenEndpoint
[JWT]: https://datatracker.ietf.org/doc/html/rfc7519
[RFC8037]: https://datatracker.ietf.org/doc/html/rfc8037
[RFC6234]: https://datatracker.ietf.org/doc/html/rfc6234
[RFC4648]: https://datatracker.ietf.org/doc/html/rfc4648
[RFC7468]: https://datatracker.ietf.org/doc/html/rfc7468
[RFC6749 Section 2.1]: https://datatracker.ietf.org/doc/html/rfc6749#section-2.1
[PKCE]: https://datatracker.ietf.org/doc/html/rfc7636
[Authorization Code Flow]: https://openid.net/specs/openid-connect-core-1_0.html#CodeFlowAuth
[Subject Identifier Type]: https://openid.net/specs/openid-connect-core-1_0.html#SubjectIDTypes
[Pairwise Identifier Algorithm]: https://openid.net/specs/openid-connect-core-1_0.html#PairwiseAlg
[Pushed Authorization Requests]: https://datatracker.ietf.org/doc/html/rfc9126
[RFC8707]: https://datatracker.ietf.org/doc/html/rfc8707
[RFC10070]: https://datatracker.ietf.org/doc/html/rfc10070
[RFC8725 Section 3.2]: https://datatracker.ietf.org/doc/html/rfc8725#section-3.2
[RFC7518 Section 8.3]: https://datatracker.ietf.org/doc/html/rfc7518#section-8.3
[RFC6750 Section 2.3]: https://datatracker.ietf.org/doc/html/rfc6750#section-2.3
[OAuth 2.1]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1
[RFC8628]: https://datatracker.ietf.org/doc/html/rfc8628
[RFC10027 Section 6.1.14]: https://datatracker.ietf.org/doc/html/rfc10027#section-6.1.14
[draft-ietf-oauth-rfc8725bis Section 3.10]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-rfc8725bis#section-3.10
[JWT-Secured Authorization Request]: https://datatracker.ietf.org/doc/html/rfc9101
[OpenID Certified™]: https://openid.net/certification/certified-openid-providers-profiles/
[OpenID Connect™ protocol]: https://openid.net/developers/how-connect-works/
[OpenID Connect Key Binding 1.0]: https://openid.net/specs/openid-connect-key-binding-1_0.html
[ID-JAG]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-identity-assertion-authz-grant
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[OpenID Connect Session Management 1.0]: https://openid.net/specs/openid-connect-session-1_0.html
