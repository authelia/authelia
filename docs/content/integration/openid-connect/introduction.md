---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0"
description: "An introduction into integrating the Authelia OpenID Connect 1.0 Provider with an OpenID Connect 1.0 Relying Party including key implementation specifics."
summary: "An introduction into integrating the Authelia OpenID Connect 1.0 Provider with an OpenID Connect 1.0 Relying Party."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 610
toc: true
aliases:
  - /docs/community/oidc-integrations.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Authelia can act as an [OpenID Connect 1.0] Provider as part of an open beta. This section details implementation
specifics that can be used for integrating Authelia with an [OpenID Connect 1.0] Relying Party, as well as specific
documentation for some [OpenID Connect 1.0] Relying Party implementations.

See the [OpenID Connect 1.0 Provider](../../configuration/identity-providers/openid-connect/provider.md) and
[OpenID Connect 1.0 Clients](../../configuration/identity-providers/openid-connect/clients.md) configuration guides for
information on how to configure the Authelia [OpenID Connect 1.0] Provider (note the clients guide is for configuring
the registered clients in the provider).

This page is intended as an integration reference point for any implementers who wish to integrate an
[OpenID Connect 1.0] Relying Party (client application) either as a developer or user of the third party Relying Party.

## OpenID Certified™

Authelia is [OpenID Certified™] to the Basic OP / Implicit OP / Hybrid OP / Form Post OP / Config OP profiles of the
[OpenID Connect™ protocol].

{{< figure src="/images/oid-certification.jpg" class="center" sizes="50dvh" >}}

For more information on certified implementations please see the [OpenID Foundations](https://openid.net/foundation/)
publicized [Certified OpenID Providers & Profiles] and [Certified OpenID Providers for Logout Profiles] tables. We will
actively perform the tests on each version of Authelia to maintain the latest conformance standard.

You can view our published conformance tests at [Certified OpenID Providers & Profiles] and
[Certified OpenID Providers for Logout Profiles].

In addition to the published conformance tests, all commits that change any part of the code run integration tests
against every module of the conformance plans that Authelia is certified for or is planning to get certified for. These
plans and modules are all of the tests required for an implementation to become certified. This is both done as a
quality assurance measure to ensure confidence in Authelia's implementation and also to thoroughly test the
implementation against normal use cases.

### OpenID Connect Protocol Suite

<figure>
  <map name="GraffleExport">
    <area coords="127,240,258,299" shape="rect" href="https://openid.net/specs/openid-connect-session-1_0.html" target="_blank">
    <area coords="385,480,465,519" shape="rect" href="https://tools.ietf.org/html/rfc7518" target="_blank">
    <area coords="250,411,346,463" shape="rect" href="https://tools.ietf.org/html/rfc7521" target="_blank">
    <area coords="465,411,570,463" shape="rect" href="https://openid.net/specs/oauth-v2-multiple-response-types-1_0.html" target="_blank">
    <area coords="358,411,453,463" shape="rect" href="https://tools.ietf.org/html/rfc7523" target="_blank">
    <area coords="149,411,238,463" shape="rect" href="https://tools.ietf.org/html/rfc6750" target="_blank">
    <area coords="42,480,121,519" shape="rect" href="https://tools.ietf.org/html/rfc7519" target="_blank">
    <area coords="129,480,202,519" shape="rect" href="https://tools.ietf.org/html/rfc7515" target="_blank">
    <area coords="298,480,377,519" shape="rect" href="https://tools.ietf.org/html/rfc7517" target="_blank">
    <area coords="211,480,290,519" shape="rect" href="https://tools.ietf.org/html/rfc7516" target="_blank">
    <area coords="473,480,569,519" shape="rect" href="https://tools.ietf.org/html/rfc7033" target="_blank">
    <area coords="42,411,137,463" shape="rect" href="https://tools.ietf.org/html/rfc6749" target="_blank">
    <area coords="93,110,224,168" shape="rect" href="https://openid.net/specs/openid-connect-core-1_0.html" target="_blank">
    <area coords="363,240,493,299" shape="rect" href="https://openid.net/specs/oauth-v2-form-post-response-mode-1_0.html" target="_blank">
    <area coords="293,110,403,168" shape="rect" href="https://openid.net/specs/openid-connect-discovery-1_0.html" target="_blank">
    <area coords="436,110,557,168" shape="rect" href="https://openid.net/specs/openid-connect-registration-1_0.html" target="_blank">
  </map>
  <img decoding="async" src="/images/oid-map.png" alt="OpenID Connect Spec Map" usemap="#GraffleExport" border="0" fetchpriority="auto" loading="lazy" class="blur-up center lazyautosizes lazyloaded">
  <figcaption class="center"><a href="https://openid.net/developers/how-connect-works/" target="_blank">The OpenID Connect 1.0 Protocol Suite, image is a trademark of the OpenID Foundation, click here for the source of this image, click the individual specifications to view them.</a></figcaption>
</figure>

The elements we support are Core, Discovery, and the Form Post Response Mode; as well as all the underpinnings except
WebFinger. Session Management is also supported but is not enabled by default, see
[Session Management](#session-management). This leaves Dynamic Client Registration as an obvious goal which is planned.

## Request Subset Rules

There are a number of unique situations where certain flows may grant more or fewer `scopes` or `audiences` than
intended.

In particular the common issues are that during the Refresh Flow if the `scope` is widened to more scopes than
originally granted by the user, or during the Refresh Flow if the client is no longer allowed to request the same
scopes.

To this end we implement the same strategies for the `scope`, `resource`, and `audience` parameters. i.e. the requested
scopes and audience of the [Access Token]:

1. If the grant type had a previous interaction which requested scopes or audiences, the scopes and audiences granted
   regardless of the scopes and audiences the client is permitted to obtain are the maximum scopes and audiences
   allowed (they may request less, not more). The [Authorization Code Flow] is a prime example of this i.e. if either of
   these parameters were used then the request to the token endpoint cannot exceed those.
2. If the client does not currently have the scopes or audiences requested, regardless of what they were previously
   granted, they are not allowed to request more than their currently allowed scopes and audiences.

## Audiences

This section describes the audience strategy of Authelia.

### Implementation

Authelia supports three key audience issuance modes.

1. Using the `audience` parameter in the authorization request (at the authorization endpoint) or in the access request
   (at the token endpoint). This allows for opaque and arbitrary audiences.
2. Using the `resource` parameter in the authorization request (at the authorization endpoint) or in the access request
   (at the token endpoint). This allows for audiences that are absolute URIs, which allows for special matching
   behaviors. These are compared with the
   [resource](../../configuration/identity-providers/openid-connect/clients.md#resource) values of the client and not
   the [audience](../../configuration/identity-providers/openid-connect/clients.md#audience) values.
3. Implicitly granting all audiences or all resources when neither the `audience` or `resource` parameters are used (by
   policy only). See the
   [requested_audience_mode](../../configuration/identity-providers/openid-connect/clients.md#requested_audience_mode)
   and [requested_resource_mode](../../configuration/identity-providers/openid-connect/clients.md#requested_resource_mode)
   client options.

Both the `audience` and `resource` parameters can be used together. The matching strategy for the `audience` parameter
only allows for exact matches.

The matching strategy for the `resource` parameter however allows for exact matches and also
allows for special matching behaviors, specifically they can request a path beneath an allowed resource if the client
is allowed to request the `https://example.com/example` they can request the `https://example.com/example` or
`https://example.com/example/admin` resource using the resource parameter, but cannot request the
`https://example.com/notexample/admin/users` resource.

Please note that this only applies to absolute URLs and both the `resource` allowed to the client and the `resource`
requested by the client must be absolute URLs, otherwise they are skipped and will eventually result in an error.

### Access Token Audience vs ID Token Audience

When it comes to [OpenID Connect 1.0] there are effectively two types of audiences. There is the audience embedded in
the [ID Token] which should always include the requesting clients identifier and audience of the [Access Token] and
[Refresh Token]. The intention of the audience in the [ID Token] is used to convey which Relying Party or client was the
intended audience of the token. In contrast, the audience of the [Access Token] is used by the Authorization Server or
Resource Server to satisfy an internal policy. You could consider the [ID Token] and its audience to be a public facing
audience, and the audience of other tokens to be private or have private meaning even when the [Access Token] is using
the [JWT Profile for OAuth 2.0 Access Tokens].

It's also important to note that except [RFC9068] there is basically no standardized token format for
an [Access Token] or a [Refresh Token]. Therefore, there is no way without the use of the [Introspection] endpoint to
determine what audiences these tokens are meant for. It should also be noted that like the scope of a [Refresh Token]
should effectively never change this also applies to the audience of this token.

For these reasons the audience of the [Access Token], [Refresh Token], and [ID Token] are effectively completely
separate and Authelia treats them in this manner. An [ID Token] will always and by default only have the client
identifier of the specific client that requested it and will lack the audiences granted to the [Access Token] as per the
specification, the [Access Token] will always have the granted audience of the Authorization Flow or last successful
Refresh Flow, and the [Refresh Token] will always have the granted audience of the Authorization Flow.

An [Access Token] using the [JWT Profile for OAuth 2.0 Access Tokens] must have an audience. When a flow grants no
audience and no resource, the issuer is used as the audience of this token.

You may adjust the derivation of the [ID Token] audience by configuring a
[claims policy](../../configuration/identity-providers/openid-connect/provider.md#claims_policies) and changing the
[id_token_audience_mode](../../configuration/identity-providers/openid-connect/provider.md#id_token_audience_mode)
option.

For more information about the opaque [Access Token] default see
[Why isn't the Access Token a JSON Web Token? (Frequently Asked Questions)](./frequently-asked-questions.md#why-isnt-the-access-token-a-json-web-token).

## Signing and Content Encryption Algorithms

[OpenID Connect 1.0] and OAuth 2.0 support a wide variety of signature and encryption algorithms. Authelia supports
a subset of these.

### Response Object

Authelia's response objects can have the following signature and content encryption algorithms (i.e. the `alg`
parameter):

|     Algorithm      |    Key Type    | Hashing Algorithm |  Use  |            JWK Default Conditions            |                       Notes                        |
| :----------------: | :------------: | :---------------: | :---: | :------------------------------------------: | :------------------------------------------------: |
|       HS256        | Symmetric [^1] |      SHA-256      | `sig` |                     N/A                      |      Not supported for all response objects.       |
|       HS384        | Symmetric [^1] |      SHA-384      | `sig` |                     N/A                      |      Not supported for all response objects.       |
|       HS512        | Symmetric [^1] |      SHA-512      | `sig` |                     N/A                      |      Not supported for all response objects.       |
|       RS256        |      RSA       |      SHA-256      | `sig` | RSA Private Key without a specific algorithm | Requires an RSA Private Key with 2048 bits or more |
|       RS384        |      RSA       |      SHA-384      | `sig` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|       RS512        |      RSA       |      SHA-512      | `sig` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|       ES256        |  ECDSA P-256   |      SHA-256      | `sig` |    ECDSA Private Key with the P-256 curve    | Requires an ECDSA Private Key with a 256 bit curve |
|       ES384        |  ECDSA P-384   |      SHA-384      | `sig` |    ECDSA Private Key with the P-384 curve    | Requires an ECDSA Private Key with a 384 bit curve |
|       ES512        |  ECDSA P-521   |      SHA-512      | `sig` |    ECDSA Private Key with the P-521 curve    | Requires an ECDSA Private Key with a 521 bit curve |
|       PS256        |      RSA       |  SHA-256 (MGF1)   | `sig` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|       PS384        |      RSA       |  SHA-384 (MGF1)   | `sig` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|       PS512        |      RSA       |  SHA-512 (MGF1)   | `sig` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|      Ed25519       |      OKP       |      SHA-512      | `sig` |                     N/A                      |                        N/A                         |
|     EdDSA [^5]     |      OKP       |      SHA-512      | `sig` |                     N/A                      |               Deprecated by RFC 9864               |
|     ML-DSA-44      |      AKP       |     SHAKE256      | `sig` |                     N/A                      |                Preliminary support                 |
|     ML-DSA-65      |      AKP       |     SHAKE256      | `sig` |                     N/A                      |                Preliminary support                 |
|     ML-DSA-87      |      AKP       |     SHAKE256      | `sig` |                     N/A                      |                Preliminary support                 |
|    RSA1_5 [^2]     |      RSA       |        N/A        | `enc` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|      RSA-OAEP      |      RSA       |   SHA-1 (MGF1)    | `enc` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|    RSA-OAEP-256    |      RSA       |  SHA-256 (MGF1)   | `enc` |                     N/A                      | Requires an RSA Private Key with 2048 bits or more |
|       A128KW       | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
|       A192KW       | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
|       A256KW       | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
|        dir         | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
|      ECDH-ES       |     ECDSA      |        N/A        | `enc` |                     N/A                      |           Requires an ECDSA Private Key            |
|   ECDH-ES+A128KW   |     ECDSA      |        N/A        | `enc` |                     N/A                      |           Requires an ECDSA Private Key            |
|   ECDH-ES+A192KW   |     ECDSA      |        N/A        | `enc` |                     N/A                      |           Requires an ECDSA Private Key            |
|   ECDH-ES+A256KW   |     ECDSA      |        N/A        | `enc` |                     N/A                      |           Requires an ECDSA Private Key            |
|     A128GCMKW      | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
|     A192GCMKW      | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
|     A256GCMKW      | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
| PBES2-HS256+A128KW | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
| PBES2-HS384+A192KW | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |
| PBES2-HS512+A256KW | Symmetric [^1] |        N/A        | `enc` |                     N/A                      |              Uses the `client_secret`              |

_In addition to the algorithms listed above, the value `none` is often accepted to indicate no signing and/or encryption
should take place._

When the `dir` algorithm is used the content encryption key is derived from the `client_secret` using the hash the
content encryption algorithm requires as per
[OpenID Connect Core 1.0 Section 10.2](https://openid.net/specs/openid-connect-core-1_0.html#Encryption), i.e.
SHA-256 for `A128CBC-HS256`, `A128GCM`, `A192GCM`, and `A256GCM`, SHA-384 for `A192CBC-HS384`, and SHA-512 for
`A256CBC-HS512`.

### Request Object

Authelia accepts request objects with the following signature and content encryption algorithms (i.e. the `alg`
parameter):

|     Algorithm      |    Key Type    | Hashing Algorithm |  Use  | [Client Authentication Method] |
| :----------------: | :------------: | :---------------: | :---: | :----------------------------: |
|        none        |      None      |       None        |  N/A  |              N/A               |
|       HS256        | Symmetric [^1] |      SHA-256      | `sig` |      `client_secret_jwt`       |
|       HS384        | Symmetric [^1] |      SHA-384      | `sig` |      `client_secret_jwt`       |
|       HS512        | Symmetric [^1] |      SHA-512      | `sig` |      `client_secret_jwt`       |
|       RS256        |      RSA       |      SHA-256      | `sig` |       `private_key_jwt`        |
|       RS384        |      RSA       |      SHA-384      | `sig` |       `private_key_jwt`        |
|       RS512        |      RSA       |      SHA-512      | `sig` |       `private_key_jwt`        |
|       ES256        |  ECDSA P-256   |      SHA-256      | `sig` |       `private_key_jwt`        |
|       ES384        |  ECDSA P-384   |      SHA-384      | `sig` |       `private_key_jwt`        |
|       ES512        |  ECDSA P-521   |      SHA-512      | `sig` |       `private_key_jwt`        |
|       PS256        |      RSA       |  SHA-256 (MGF1)   | `sig` |       `private_key_jwt`        |
|       PS384        |      RSA       |  SHA-384 (MGF1)   | `sig` |       `private_key_jwt`        |
|       PS512        |      RSA       |  SHA-512 (MGF1)   | `sig` |       `private_key_jwt`        |
|      Ed25519       |      OKP       |      SHA-512      | `sig` |       `private_key_jwt`        |
|     EdDSA [^5]     |      OKP       |      SHA-512      | `sig` |       `private_key_jwt`        |
|     ML-DSA-44      |      AKP       |     SHAKE256      | `sig` |       `private_key_jwt`        |
|     ML-DSA-65      |      AKP       |     SHAKE256      | `sig` |       `private_key_jwt`        |
|     ML-DSA-87      |      AKP       |     SHAKE256      | `sig` |       `private_key_jwt`        |
|    RSA1_5 [^2]     |      RSA       |        N/A        | `enc` |       `private_key_jwt`        |
|      RSA-OAEP      |      RSA       |   SHA-1 (MGF1)    | `enc` |       `private_key_jwt`        |
|    RSA-OAEP-256    |      RSA       |  SHA-256 (MGF1)   | `enc` |       `private_key_jwt`        |
|       A128KW       | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
|       A192KW       | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
|       A256KW       | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
|        dir         | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
|      ECDH-ES       |     ECDSA      |        N/A        | `enc` |       `private_key_jwt`        |
|   ECDH-ES+A128KW   |     ECDSA      |        N/A        | `enc` |       `private_key_jwt`        |
|   ECDH-ES+A192KW   |     ECDSA      |        N/A        | `enc` |       `private_key_jwt`        |
|   ECDH-ES+A256KW   |     ECDSA      |        N/A        | `enc` |       `private_key_jwt`        |
|     A128GCMKW      | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
|     A192GCMKW      | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
|     A256GCMKW      | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
| PBES2-HS256+A128KW | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
| PBES2-HS384+A192KW | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |
| PBES2-HS512+A256KW | Symmetric [^1] |        N/A        | `enc` |      `client_secret_jwt`       |

A request object encrypted with a `PBES2` algorithm is only accepted when that algorithm is the
[request_object_encryption_alg](../../configuration/identity-providers/openid-connect/clients.md#request_object_encryption_alg)
registered for the client, and its `p2c` (PBKDF2 iteration count) header must be between 200,000 and 600,000
inclusive. Requests using another `p2c` value are rejected before any key is derived.

A signed request object must have a `typ` header value of `oauth-authz-req+jwt` or `JWT`. An unsigned request object,
which is only accepted from a client registered with a [request_object_signing_alg] of `none`, may omit the `typ`
header.

[Client Authentication Method]: #client-authentication-method
[request_object_signing_alg]: ../../configuration/identity-providers/openid-connect/clients.md#request_object_signing_alg

## Encryption Algorithms

Authelia accepts request objects and generates response objects with the following encryption algorithms (i.e. the `enc` parameter):

|   Algorithm   |           Notes           |
| :-----------: | :-----------------------: |
| A128CBC-HS256 | Default for all JWE types |
| A192CBC-HS384 |                           |
| A256CBC-HS512 |                           |
|    A128GCM    |                           |
|    A192GCM    |                           |
|    A256GCM    |                           |

## Parameters

The following section describes advanced parameters which can be used in various endpoints as well as their related
configuration options.

### Response Types

The following describes the supported response types. See the [OAuth 2.0 Multiple Response Type Encoding Practices] for
more technical information. The default response modes column indicates which response modes are allowed by default on
clients configured with this flow type value. The value field is both the required value for the `response_type`
parameter in the authorization request and the
[response_types](../../configuration/identity-providers/openid-connect/clients.md#response_types) client configuration
option.

|         Flow Type         |         Value         | Default [Response Modes](#response-modes) Values |
| :-----------------------: | :-------------------: | :----------------------------------------------: |
| [Authorization Code Flow] |        `code`         |               `form_post`, `query`               |
|      [Implicit Flow]      |   `id_token token`    |             `form_post`, `fragment`              |
|      [Implicit Flow]      |      `id_token`       |             `form_post`, `fragment`              |
|      [Implicit Flow]      |        `token`        |             `form_post`, `fragment`              |
|       [Hybrid Flow]       |     `code token`      |             `form_post`, `fragment`              |
|       [Hybrid Flow]       |    `code id_token`    |             `form_post`, `fragment`              |
|       [Hybrid Flow]       | `code id_token token` |             `form_post`, `fragment`              |

[Authorization Code Flow]: https://openid.net/specs/openid-connect-core-1_0.html#CodeFlowAuth
[Implicit Flow]: https://openid.net/specs/openid-connect-core-1_0.html#ImplicitFlowAuth
[Hybrid Flow]: https://openid.net/specs/openid-connect-core-1_0.html#HybridFlowAuth
[OAuth 2.0 Multiple Response Type Encoding Practices]: https://openid.net/specs/oauth-v2-multiple-response-types-1_0.html

### Response Modes

The following describes the supported response modes. See the [OAuth 2.0 Multiple Response Type Encoding Practices] for
more technical information. The default response modes of a client is based on the [Response Types](#response-types)
configuration. The value field is both the required value for the `response_mode` parameter in the authorization request
and the [response_modes](../../configuration/identity-providers/openid-connect/clients.md#response_modes) client
configuration option.

|         Name          | Supported |      Value      |
| :-------------------: | :-------: | :-------------: |
| [OAuth 2.0 Form Post] |    Yes    |   `form_post`   |
|     Query String      |    Yes    |     `query`     |
|       Fragment        |    Yes    |   `fragment`    |
|        [JARM]         |    Yes    |      `jwt`      |
|  [Form Post (JARM)]   |    Yes    | `form_post.jwt` |
| [Query String (JARM)] |    Yes    |   `query.jwt`   |
|   [Fragment (JARM)]   |    Yes    | `fragment.jwt`  |

[OAuth 2.0 Form Post]: https://openid.net/specs/oauth-v2-form-post-response-mode-1_0.html
[Form Post (JARM)]: https://openid.net/specs/openid-financial-api-jarm.html#response-mode-form_post.jwt
[Query String (JARM)]: https://openid.net/specs/openid-financial-api-jarm.html#response-mode-query.jwt
[Fragment (JARM)]: https://openid.net/specs/openid-financial-api-jarm.html#response-mode-fragment.jwt
[JARM]: https://openid.net/specs/openid-financial-api-jarm.html#response-mode-jwt

### Grant Types

The following describes the various [OAuth 2.0] and [OpenID Connect 1.0] grant types and their support level. The value
field is both the required value for the `grant_type` parameter in the access / token request and the
[grant_types](../../configuration/identity-providers/openid-connect/clients.md#grant_types) client configuration option.

|                                  Grant Type                                  | Supported |                       Value                       |                                                         Notes                                                         |
| :--------------------------------------------------------------------------: | :-------: | :-----------------------------------------------: | :-------------------------------------------------------------------------------------------------------------------: |
|                        [OAuth 2.0 Authorization Code]                        |    Yes    |               `authorization_code`                |                                                                                                                       |
|               [OAuth 2.0 Resource Owner Password Credentials]                |    No     |                    `password`                     |              This Grant Type has been deprecated as it's highly insecure and should not normally be used              |
|                        [OAuth 2.0 Client Credentials]                        |    Yes    |               `client_credentials`                | If this is the only grant type for a client then the `openid`, `offline`, and `offline_access` scopes are not allowed |
|                             [OAuth 2.0 Implicit]                             |    Yes    |                    `implicit`                     |                          This Grant Type has been deprecated and should not normally be used                          |
|                          [OAuth 2.0 Refresh Token]                           |    Yes    |                  `refresh_token`                  |       This Grant Type should only be used for clients which have the `offline_access` or `online_access` scope        |
|                           [OAuth 2.0 Device Code]                            |    Yes    |  `urn:ietf:params:oauth:grant-type:device_code`   |                                                                                                                       |
|                          [OAuth 2.0 Token Exchange]                          |    Yes    | `urn:ietf:params:oauth:grant-type:token-exchange` |                 Only tokens issued by Authelia are supported as the `subject_token` or `actor_token`                  |
|                 [SAML 2.0 Profile for Authorization Grants]                  |    No     |  `urn:ietf:params:oauth:grant-type:saml2-bearer`  |                                                        Planned                                                        |
|               [OAuth 2.0 JWT Profile for Authorization Grants]               |    Yes    |   `urn:ietf:params:oauth:grant-type:jwt-bearer`   |                  Only Identity Assertion JWT Authorization Grants from trusted issuers are supported                  |
|                 [Identity Assertion JWT Authorization Grant]                 |    Yes    |    `urn:ietf:params:oauth:grant-type:jwt-dpop`    |                       Only DPoP bound Identity Assertion JWT Authorization Grants are supported                       |
| [OpenID Connect Client-Initiated Backchannel Authentication Flow - Core 1.0] |    No     |        `urn:openid:params:grant-type:ciba`        |                                                        Planned                                                        |

[OAuth 2.0 Authorization Code]: https://datatracker.ietf.org/doc/html/rfc6749#section-1.3.1
[OAuth 2.0 Implicit]: https://datatracker.ietf.org/doc/html/rfc6749#section-1.3.2
[OAuth 2.0 Resource Owner Password Credentials]: https://datatracker.ietf.org/doc/html/rfc6749#section-1.3.3
[OAuth 2.0 Client Credentials]: https://datatracker.ietf.org/doc/html/rfc6749#section-1.3.4
[OAuth 2.0 Refresh Token]: https://datatracker.ietf.org/doc/html/rfc6749#section-1.5
[OAuth 2.0 Device Code]: https://datatracker.ietf.org/doc/html/rfc8628#section-3.4
[SAML 2.0 Profile for Authorization Grants]: https://datatracker.ietf.org/doc/html/rfc7522
[OAuth 2.0 JWT Profile for Authorization Grants]: https://datatracker.ietf.org/doc/html/rfc7523

### Client Authentication Method

The following describes the supported client authentication methods. See the [OpenID Connect 1.0 Client Authentication]
and [OAuth 2.0 Client Authentication](https://datatracker.ietf.org/doc/html/rfc6749#section-2.3) documentation for more
information. The value field is the valid values for the
[token_endpoint_auth_method](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method)
client configuration option.

|               Description                |             Value             | Credential Type | Supported Client Types | Default for Client Type |                      Assertion Type                      |
| :--------------------------------------: | :---------------------------: | :-------------: | :--------------------: | :---------------------: | :------------------------------------------------------: |
|    Secret via HTTP Basic Auth Scheme     |     `client_secret_basic`     |     Secret      |     `confidential`     |           N/A           |                           N/A                            |
|        Secret via HTTP POST Body         |     `client_secret_post`      |     Secret      |     `confidential`     |           N/A           |                           N/A                            |
|   [JSON Web Token] (signed by secret)    |      `client_secret_jwt`      |     Secret      |     `confidential`     |           N/A           | `urn:ietf:params:oauth:client-assertion-type:jwt-bearer` |
| [JSON Web Token] (signed by private key) |       `private_key_jwt`       |   Private Key   |     `confidential`     |           N/A           | `urn:ietf:params:oauth:client-assertion-type:jwt-bearer` |
|          [OAuth 2.0 Mutual-TLS]          |       `tls_client_auth`       |   Private Key   |     `confidential`     |           N/A           |                           N/A                            |
|   [OAuth 2.0 Mutual-TLS] (Self Signed)   | `self_signed_tls_client_auth` |   Private Key   |     `confidential`     |           N/A           |                           N/A                            |
|            No Authentication             |            `none`             |       N/A       |        `public`        |        `public`         |                           N/A                            |

[OpenID Connect 1.0 Client Authentication]: https://openid.net/specs/openid-connect-core-1_0.html#ClientAuthentication
[OAuth 2.0 Mutual-TLS]: https://datatracker.ietf.org/doc/html/rfc8705
[OAuth 2.0 - Client Types]: https://datatracker.ietf.org/doc/html/rfc8705#section-2.1

The `tls_client_auth` and `self_signed_tls_client_auth` methods, and certificate-bound Access Tokens, are described in
the [OAuth 2.0 Mutual-TLS Client Authentication and Binding](oauth-2.0-mutual-tls-client-authentication-and-binding.md)
integration guide, including the configuration of the TLS terminating proxy.

#### Client Assertion Audience

The client authentication methods which use the JWT Bearer Client Assertions such as `client_secret_jwt` and
`private_key_jwt` **require** that the JWT contains an audience (i.e. the `aud` claim) which exactly matches the
full URL for the [token endpoint](#endpoint-implementations) and it **must** be lowercase.

Per the [RFC7523 Section 3: JWT Format and Processing Requirements](https://datatracker.ietf.org/doc/html/rfc7523#section-3)
this claim must be compared using [RFC3987 Section 6.2.1: Simple String Comparison] and to assist with making this
predictable for implementers we ensure the comparison is done against the lowercase form of this URL.

## Authentication Method References

Authelia currently supports adding the `amr` [Claim] to the [ID Token] utilizing the [RFC8176] Authentication Method
Reference values.

The values this [Claim] has, are not strictly defined by the [OpenID Connect 1.0] specification. As such, some backends
may
expect a specification other than [RFC8176] for this purpose. If you have such an application and wish for us to support
it then you're encouraged to create a [feature request](https://www.authelia.com/l/fr).

A list of [RFC8176] Authentication Method Reference Values can be found in the
[reference guide](../../reference/guides/authentication-method-references.md).

[RFC8176]: https://datatracker.ietf.org/doc/html/rfc8176

## Introspection Signing Algorithm

The following table describes the response from the [Introspection] endpoint depending on the
[introspection_signing_alg](../../configuration/identity-providers/openid-connect/clients.md#introspection_signed_response_alg).

When responding with the Signed [JSON Web Token] the [JSON Web Token] `typ` header has the value of
`token-introspection+jwt`.

| Signing Algorithm |     Encoding     |                     Content Type                     |
| :---------------: | :--------------: | :--------------------------------------------------: |
|      `none`       |      [JSON]      |          `application/json; charset=utf-8`           |
|      `RS256`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `RS384`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `RS512`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `PS256`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `PS384`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `PS512`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `ES256`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `ES384`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|      `ES512`      | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|     `Ed25519`     | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|   `EdDSA` [^5]    | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|    `ML-DSA-44`    | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|    `ML-DSA-65`    | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |
|    `ML-DSA-87`    | [JSON Web Token] | `application/token-introspection+jwt; charset=utf-8` |

## User Information Signing Algorithm

The following table describes the response from the [UserInfo Endpoint] depending on the
[userinfo_signed_response_alg](../../configuration/identity-providers/openid-connect/clients.md#userinfo_signed_response_alg).

| Signing Algorithm |     Encoding     |           Content Type            |
| :---------------: | :--------------: | :-------------------------------: |
|      `none`       |      [JSON]      | `application/json; charset=utf-8` |
|      `RS256`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `RS384`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `RS512`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `PS256`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `PS384`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `PS512`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `ES256`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `ES384`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|      `ES512`      | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|     `Ed25519`     | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|   `EdDSA` [^5]    | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|    `ML-DSA-44`    | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|    `ML-DSA-65`    | [JSON Web Token] | `application/jwt; charset=utf-8`  |
|    `ML-DSA-87`    | [JSON Web Token] | `application/jwt; charset=utf-8`  |

## Endpoint Implementations

The following section documents the endpoints we implement and their respective paths. This information can
traditionally be discovered by Relying Parties that utilize [OpenID Connect Discovery 1.0], however this information may
be useful for clients which do not implement this.

The endpoints can be discovered easily by visiting the Discovery and Metadata endpoints. It is recommended regardless
of your version of Authelia that you utilize this version as it will always produce the correct endpoint URLs. The paths
for the Discovery/Metadata endpoints are part of IANA's well known registration but are also documented in a table
below.

These tables document the endpoints we currently support and their paths in the most recent version of Authelia. The
paths are appended to the end of the primary URL used to access Authelia. The tables use the url
https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}} as an
example of the Authelia root URL which is also the OpenID Connect 1.0 Issuer.

### Well Known Discovery Endpoints

These endpoints can be utilized to discover other endpoints and metadata about the Authelia OP.

|                 Endpoint                  |                                                                         Path                                                                          |
| :---------------------------------------: | :---------------------------------------------------------------------------------------------------------------------------------------------------: |
|      [OpenID Connect Discovery 1.0]       |    https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration    |
| [OAuth 2.0 Authorization Server Metadata] | https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/oauth-authorization-server |

### Discoverable Endpoints

These endpoints implement OpenID Connect 1.0 Provider specifications.

|            Endpoint             |                                                                         Path                                                                         |          Discovery Attribute          |
| :-----------------------------: | :--------------------------------------------------------------------------------------------------------------------------------------------------: | :-----------------------------------: |
|       [JSON Web Key Set]        |               https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/jwks.json               |               jwks_uri                |
|         [Authorization]         |        https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/authorization         |        authorization_endpoint         |
|     [Device Authorization]      |     https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/device-authorization     |     device_authorization_endpoint     |
| [Pushed Authorization Requests] | https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/pushed-authorization-request | pushed_authorization_request_endpoint |
|             [Token]             |            https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/token             |            token_endpoint             |
|           [UserInfo]            |           https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/userinfo           |           userinfo_endpoint           |
|         [Introspection]         |        https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/introspection         |        introspection_endpoint         |
|          [Revocation]           |          https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/revocation          |          revocation_endpoint          |
|          [End Session]          |         https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/end-session          |         end_session_endpoint          |
|         [Check Session]         |        https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/check-session         |         check_session_iframe          |

The [Check Session] endpoint only exists when
[session_management](../../configuration/identity-providers/openid-connect/provider.md#session_management) is enabled.

## Logout

Authelia implements [OpenID Connect RP-Initiated Logout 1.0], [OpenID Connect Back-Channel Logout 1.0],
[OpenID Connect Front-Channel Logout 1.0], and [OpenID Connect Session Management 1.0].

### End Session

A Relying Party logs the End-User out by redirecting them to the [End Session] endpoint using either the `GET` or `POST`
method with the following parameters:

|         Parameter          |                                                    Description                                                    |
| :------------------------: | :---------------------------------------------------------------------------------------------------------------: |
|      `id_token_hint`       |              An ID Token previously issued to the Relying Party, which may have expired. See below.               |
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

An `id_token_hint` is only trusted to identify the End-User and the session to end when it hasn't expired, or when it
has expired but the session it identifies is still current or is recent, i.e. a refresh token issued alongside it may
still be valid. An `id_token_hint` for a client which uses a client secret based `id_token_signed_response_alg` such as
`HS256` is never trusted, as the client could have produced it rather than Authelia. A hint which isn't trusted is
treated as if it wasn't provided.

The [End Session] endpoint doesn't use the session of the End-User, as the browser doesn't send the session cookie with
a cross-site `POST`, nor with any cross-site request when the session cookie has the
[same_site](../../configuration/session/introduction.md#same_site) option set to `strict`. It stores the validated
request and redirects the End-User to the logout page, which checks the request against their session when they confirm
the logout. Both the `GET` and `POST` methods, and every `same_site` value, are supported.

When the End-User is logged in, a request with an `id_token_hint` issued to another End-User, or identifying another
logged in session, is declined: the End-User is asked to confirm an ordinary logout of their own session, after which
they are not redirected to the `post_logout_redirect_uri`. When the End-User is not logged in, for example because their
session already expired, confirming the logout only redirects them to the `post_logout_redirect_uri` and doesn't end any
other session, as an ID Token alone does not prove the browser belongs to the End-User it was issued to.

### Session Termination

A refresh token is either offline or online. An offline refresh token is issued to a grant with the `offline_access` or
`offline` scope and remains valid after the End-User logs out until it expires or is revoked by the client. An online
refresh token is issued to a grant with the [online_access](openid-connect-1.0-claims.md#online_access) scope instead,
including to OAuth 2.0 grants which weren't granted the `openid` scope, and a grant can't have both. It lets the client
keep its access token fresh for the lifetime of the End-User's session. A refresh token obtained by refreshing a token issued for a session belongs
to the same session and is of the same kind as the grant, even when the `scope` parameter of the refresh request omits
the `offline_access`, `offline`, and `online_access` scopes.

When the End-User logs out of Authelia, either directly or via the [End Session] endpoint, the OpenID Connect sessions
they participated in are ended. Every client configured with a [backchannel_logout_uri] which was issued an ID Token
for the session is sent a Logout Token as described by [Back-Channel Logout](#back-channel-logout), and the online
refresh tokens issued for the session are revoked.

Once a session has ended, its online refresh tokens can't be used, and the authorization codes and device codes issued
for it can't be exchanged, including those of grants with the `offline_access` or `offline` scope. Access tokens and
ID Tokens which were already issued are not revoked and remain valid until they expire. The ended session is recorded
until every authorization code and device code which may have been issued for it has expired, and its online refresh
tokens are revoked again shortly after it ended and once more when the record expires, so a refresh token issued by a
request which was in progress when it ended is also revoked. A failed revocation is retried until it succeeds.

When the `id_token_hint` identifies an OpenID Connect session of the same End-User which outlived the Authelia session it
was issued for, that session is also ended, and the requesting client is sent a Logout Token for it when it's still
registered and configured with a [backchannel_logout_uri].

Sessions which end by expiring or through inactivity, rather than by the End-User logging out, are ended in the same
way once Authelia determines that the session no longer exists, which it checks every 5 minutes, including sending the
clients a Logout Token. The same applies to sessions which end in any other way, such as when they sign in again and
their previous session is replaced. When the End-User changes their own password their other sessions are ended straight
away instead.

As the session is determined to no longer exist when it's absent from the
[session provider](../../configuration/session/introduction.md#providers), a
[cache](../../configuration/cache/introduction.md) used as the session provider should not be configured to evict keys
or to discard them on restart, and every instance of Authelia must use the same stateless session provider, otherwise
End-Users may be signed out of their clients while they're still using them.

Tokens issued before upgrading to a version which supports this functionality are not linked to a session, so they
remain valid until they expire.

### Back-Channel Logout

A client participates in an OpenID Connect session once it has been issued an ID Token for it, i.e. once it has been
granted the `openid` scope during an authorization. When the session ends, every participating client configured with a
[backchannel_logout_uri] is sent its own Logout Token, which includes the `sid` claim of the ID Tokens it was issued. The
Logout Tokens are sent straight away when the End-User logs out, or changes their own password which ends their other
sessions, and within a few minutes when the session ends in any other way, see
[Session Termination](#session-termination).

The Logout Tokens are delivered in the background, so they never delay or prevent the logout. They're recorded in the
[storage](../../configuration/storage/introduction.md) in the same transaction that ends the session, so a client which
participated in the session is never missed once the session has been ended, and their delivery survives Authelia
restarting and is performed by any instance. If the session can't be ended during the logout because the storage is
unavailable, it's later ended as if it had expired and its clients are sent a Logout Token then. A delivery which fails
because the client can't be reached, is rate limiting, or responds with a server error is retried with an increasing
delay, from one minute up to one hour, for up to 24 hours, and each attempt is sent a newly generated Logout Token so
it's never expired when it's sent. A delivery which the client rejects with any other error is not retried. Failed
deliveries are logged and never prevent the other clients being notified. A single client is sent at most a quarter of
the deliveries which can be made at the same time, or one when that's less than one, so a client which doesn't respond
doesn't hold up the others unless only one delivery can be made at a time. The
[backchannel_logout](../../configuration/identity-providers/openid-connect/provider.md#backchannel_logout) options
configure the lifespan of the Logout Tokens and how many are delivered at the same time.

Only clients which Authelia can make a request to can be notified, which are usually web applications with a server side
component. A client such as a native or single page application which only runs on the End-User's device has no URI
Authelia can reach, so it can't be logged out by this mechanism. The
[special_use_address_guard](../../configuration/identity-providers/openid-connect/provider.md#special_use_address_guard)
applies to the deliveries, so a client reachable at a loopback or private address must be permitted by it.

### Front-Channel Logout

When the End-User signs out in their browser, either via the Authelia portal, by switching user, or via the
[End Session] endpoint, every participating client configured with a [frontchannel_logout_uri] is notified by the
End-User's browser. A client participates in a session once it has been issued an ID Token for it. The sign out page
loads the `frontchannel_logout_uri` of each of these clients in a hidden iframe, and redirects the End-User once every
iframe has loaded or after 5 seconds, whichever comes first. When [frontchannel_logout_session_required] is `true` the
`iss` and `sid` query parameters are added to the URI, where the `sid` is the same value as the `sid` claim of the ID
Tokens issued to that client.

The [frontchannel_logout_uri] must respond without redirecting to a different origin, as the browser blocks the iframe
at that redirect and the client isn't notified, see [frontchannel_logout_uri] for more information.

The End-User can also choose to sign out everywhere when they change their password in the settings. In addition to ending
their other sessions, this revokes all of their refresh tokens including those granted with the `offline_access` scope,
and then signs them out in their browser which performs the Front-Channel Logout for the session they're using.

Front-Channel Logout only occurs when the End-User signs out in the browser. Sessions which end by expiring, through
inactivity, or by being revoked have no browser to load the iframes, so their clients are only notified by
[Back-Channel Logout](#back-channel-logout).

Browsers which block third-party cookies may prevent a client from clearing its session within the iframe as the request
is made in a third-party context. The origin of every client configured with a [frontchannel_logout_uri] is also
included in the Content-Security-Policy of the sign out page, which is visible to anyone who requests it, as the page is
served before the session of the End-User is known. These origins are not secret, as each is the origin of one of the
client's redirect URIs, but for these reasons [Back-Channel Logout](#back-channel-logout) is recommended instead of
Front-Channel Logout where the client supports it, or alongside it otherwise.

As the `frontchannel_logout_uri` is loaded in an iframe on the sign out page, a custom
[csp_template](../../configuration/miscellaneous/server.md#csp_template) must use the
`${OIDC_CLIENT_FRONTCHANNEL_LOGOUT_URIS}` placeholder as the entire value of the `frame-src` directive for it to
function.

The provider discovery metadata advertises `frontchannel_logout_supported` and `frontchannel_logout_session_supported`.

### Session Management

When [session_management](../../configuration/identity-providers/openid-connect/provider.md#session_management) is
enabled a client can detect that the login state of the End-User changed without redirecting them. Authorization
responses to requests with the `openid` scope include the `session_state` parameter, unless the `redirect_uri` has no
host, such as the private-use redirect URI `com.example.app:/callback` of a native application, as it has no origin the
parameter can be calculated for. The client loads the [Check Session] endpoint in a hidden iframe and periodically sends
it a message containing the client identifier and the `session_state` separated by a space. The iframe responds with one
of the following values:

|   Value   |                                                      Meaning                                                       |
| :-------: | :----------------------------------------------------------------------------------------------------------------: |
| unchanged |                         The login state is the same as when the `session_state` was issued                         |
|  changed  | The login state changed, and the client should make an Authorization Request with the `prompt` parameter of `none` |
|   error   |                                      The login state could not be determined                                       |

A client must treat `error` as the login state being unknown. It must not make another Authorization Request or sign the
End-User out because of it, as the same response is likely to be received again which leads to a loop.

The Authorization Request with the `prompt` parameter of `none` must be made by redirecting the browser when the client is
on a different site to Authelia. The session cookie isn't sent when it's made in a hidden iframe on another site, so the
response is always the `login_required` error even when the End-User is signed in.

The iframe only responds about a client to the origins of the `redirect_uris` registered for that client.

The following limitations apply:

- A session which expires or is revoked reports `unchanged` until the browser next makes a request which reads the
  session, such as loading the Authelia portal, as the iframe only reads a cookie in the browser. Loading the iframe
  doesn't read the session. A request which carries the session cookie updates it unless reading the session fails, for
  example because the storage is unavailable. A request which doesn't carry the session cookie only updates it when the
  browser indicates with the `Sec-Fetch-Site` and `Sec-Fetch-Dest` headers that the request was made by the End-User or
  by Authelia itself and isn't for a frame, as the browser may otherwise have withheld the session cookie. Requests from
  other sites never carry the session cookie.
- The cookie read by the iframe expires with the session cookie when the End-User is signed in, or after 30 days when
  they're signed out. Once it has expired, or been removed, the iframe reports `error` until the browser next makes a
  request which updates it as described above, which issues it again.
- Browsers which block third-party cookies report `error` for every client which is on a different site to Authelia.
- A reverse proxy which adds its own framing headers, such as `X-Frame-Options`, to the responses of Authelia prevents
  the iframe from loading.

[Back-Channel Logout](#back-channel-logout) is recommended for clients which support it, as it doesn't depend on the
browser or its cookies. It doesn't notify clients of sessions which expire or are revoked either, as those sessions
don't send Logout Tokens.

The provider discovery metadata advertises the `check_session_iframe`.

## Security

The following information covers some security topics some users may wish to be familiar with. All of these elements
offer hardening to the flows in differing ways (i.e. some validate the authorization server and some validate the
client / Relying Party) which are not essential but recommended.

### Explicit JWT Typing

Where relevant Authelia enforces validation of the JWT type header (`typ`) against the appropriate explicit value. This
is done to prevent JWTs from being used in a way which is not intended. Specifically the following types are accepted by
default:

|             Use Case              |     JWT Type Header Value      |  Empty Permitted   |                                          Reference                                          |
| :-------------------------------: | :----------------------------: | :----------------: | :-----------------------------------------------------------------------------------------: |
|         Client Assertion          |  `client-authentication+jwt`   |         No         | [RFC7523bis](https://www.ietf.org/archive/id/draft-ietf-oauth-rfc7523bis-03.html#section-4) |
| JWT-Secured Authorization Request | `oauth-authz-req+jwt` or `JWT` | Only when unsigned |              [RFC9101](https://www.rfc-editor.org/rfc/rfc9101.html#section-4)               |

For JWT-Secured Authorization Requests the generic `JWT` type is also accepted, and the header may be absent entirely
when the client is registered with a [request_object_signing_alg] of `none`, as [OpenID Connect 1.0] does not require
the header on a Request Object and an unsigned object carries no signature to be confused with another JWT. Clients which
cannot send the header on a signed Request Object can be individually granted an exception via the
[request_object_jwt_validation_header_allow_empty_type] client option, which is insecure and logs a warning at startup.

For Client Assertions the explicit type is required by default. Clients which cannot send it, most notably those using
a JWT library which defaults to the generic `JWT` type, can be individually granted an exception via the
[client_assertion_jwt_validation_header_allow_types] and
[client_assertion_jwt_validation_header_allow_empty_type] client options. Both are insecure and log a warning at
startup.

### Pushed Authorization Requests Endpoint

The [Pushed Authorization Requests] endpoint is discussed in depth in [RFC9126] as well as in the
[OAuth 2.0 Pushed Authorization Requests](https://oauth.net/2/pushed-authorization-requests/) documentation.

Essentially it's a special endpoint that takes the same parameters as the [Authorization Endpoint] (including
[Proof Key for Code Exchange](#proof-key-for-code-exchange)) with a few caveats:

1. The same [Client Authentication] mechanism required by the [Token Endpoint] **MUST** be used.
2. The request **MUST** use the [HTTP POST method].
3. The request **MUST** use the `application/x-www-form-urlencoded` content type (i.e. the parameters **MUST** be in the
   body, not the URI).
4. The request **MUST** occur over the back-channel.

The response of this endpoint is [JSON] encoded with two key-value pairs:

- `request_uri`
- `expires_in`

The `expires_in` indicates how long the `request_uri` is valid for. The `request_uri` is used as a parameter to the
[Authorization Endpoint] instead of the standard parameters (as the `request_uri` parameter).

The advantages of this approach are as follows:

1. [Pushed Authorization Requests] cannot be created or influenced by any party other than the Relying Party (client).
2. Since you can force all [Authorization] requests to be initiated via [Pushed Authorization Requests] you drastically
   improve the authorization flows resistance to phishing attacks (this can be done globally or on a per-client basis).
3. Since the [Pushed Authorization Requests] endpoint requires all of the same [Client Authentication] mechanisms as the
   [Token Endpoint]:
   1. Clients using the confidential [Client Type] can't have [Pushed Authorization Requests] generated by parties who do not
      have the credentials.
   2. Clients using the public [Client Type] and utilizing [Proof Key for Code Exchange](#proof-key-for-code-exchange) never
      transmit the verifier over any front-channel making even the `plain` challenge method relatively secure.

### OAuth 2.0 Authorization Server Issuer Identification

The [RFC9207: OAuth 2.0 Authorization Server Issuer Identification] implementation allows Relying Parties to validate
the Authorization Response was returned by the expected issuer by ensuring the response includes the exact issuer in
the response. This is an additional check in addition to the `state` parameter.

This validation is not supported by many clients, but it should be utilized if it is supported.

### JWT Secured Authorization Response Mode (JARM)

The [JWT Secured Authorization Response Mode for OAuth 2.0 (JARM)] implementation similar to
[OAuth 2.0 Authorization Server Issuer Identification](#oauth-20-authorization-server-issuer-identification) allows a
Relying Party to ensure the Authorization Response was returned by the expected issuer and also ensures the response
was not tampered with or forged as it is cryptographically signed.

This response mode is not supported by many clients, but we recommend it is used if it's supported.

### Proof Key for Code Exchange

The [Proof Key for Code Exchange] mechanism is discussed in depth in [RFC7636] as well as in the
[OAuth 2.0 Proof Key for Code Exchange](https://oauth.net/2/pkce/) documentation.

Essentially a random opaque value (the `code_verifier`) is generated by the Relying Party and transformed into the
`code_challenge` by computing the SHA-256 digest over the ASCII representation of the `code_verifier` and then
Base64URL-encoding that digest (i.e. the `code_challenge` is never the raw or hexadecimal SHA-256 value). The original
value is saved by the Relying Party, and the transformed value is sent in the [Authorization] request in the
`code_challenge` parameter, which must be accompanied by the `code_challenge_method` parameter.

Every Relying Party capable of performing the `S256` transformation must use the `S256` method. The `plain` method,
which sends the `code_verifier` as the `code_challenge` without transforming it, should only be used by Relying Parties
which are unable to support `S256` for technical reasons, and only where the Authorization Server explicitly supports
the `plain` method.

When the Relying Party requests the token from the [Token Endpoint], they must include the `code_verifier` parameter
(in the body), but this time they send the value without it being hashed.

The advantages of this approach are as follows:

1. Provided the `S256` method was used, the party redeeming the authorization code must prove possession of the
   `code_verifier` bound to that code, which mitigates authorization code interception attacks.
2. This protection applies even when using the public [Client Type], which cannot authenticate at the
   [Token Endpoint]. It should be noted that this is proof of possession of the `code_verifier`, not authentication of
   the client itself.

## Support Chart

The following support chart is a list of various specifications in the OpenID Connect 1.0 and OAuth 2.0 space that we've
either implemented, have our eye on, or are refusing to implement.

|                                                        Name                                                        |    Support    |                                      Additional Documentation                                       |
| :----------------------------------------------------------------------------------------------------------------: | :-----------: | :-------------------------------------------------------------------------------------------------: |
|                                             [OpenID Connect Core 1.0]                                              |   Certified   |                                                 N/A                                                 |
|                                           [OpenID Connect Discovery 1.0]                                           |   Certified   |                                                 N/A                                                 |
|                                        [OAuth 2.0 Multiple Response Types]                                         |   Certified   |                                                 N/A                                                 |
|                                        [OAuth 2.0 Form Post Response Mode]                                         |   Certified   |                                                 N/A                                                 |
|                                  [OpenID Connect Dynamic Client Registration 1.0]                                  |     None      |                                                 N/A                                                 |
|                                      [OpenID Connect RP-Initiated Logout 1.0]                                      |   Complete    |                                                 N/A                                                 |
|                                [OpenID Connect Relying Party Metadata Choices 1.0]                                 |     None      |                                                 N/A                                                 |
|                                      [OpenID Connect Session Management 1.0]                                       |   Complete    |                                                 N/A                                                 |
|                                     [OpenID Connect Front-Channel Logout 1.0]                                      |   Complete    |                                                 N/A                                                 |
|                                      [OpenID Connect Back-Channel Logout 1.0]                                      |   Complete    |                                                 N/A                                                 |
|                                       [OpenID Connect 1.0 User Registration]                                       |     None      |                                                 N/A                                                 |
|                [OpenID Connect Client-Initiated Backchannel Authentication Flow - Core 1.0] (CIBA)                 |     None      |                                                 N/A                                                 |
|                                    [OpenID Shared Signals Framework 1.0] (SSF)                                     |     None      |                                                 N/A                                                 |
|                                     [CAEP Interoperability Profile 1.0] (SSF)                                      |     None      |                                                 N/A                                                 |
|                           [OpenID Continuous Access Evaluation Profile 1.0] (CAEP - SSF)                           |     None      |                                                 N/A                                                 |
|                                    [OpenID Connect for Identity Assurance 1.0]                                     |     None      |                                                 N/A                                                 |
|                                           [Proof Key for Code Exchange]                                            | Certified[^3] |            [RFC7636], [OAuth 2.0 Simplified](https://www.oauth.com/oauth2-servers/pkce/)            |
|                                                  [OAuth 2.0 Core]                                                  | Certified[^3] |                                              [RFC6749]                                              |
|                                            [OAuth 2.0 Token Revocation]                                            |   Complete    |                                              [RFC7009]                                              |
|                                          [OAuth 2.0 Token Introspection]                                           |   Complete    |                                              [RFC7662]                                              |
|                                   JWT Response for OAuth 2.0 Token Introspection                                   |   Complete    |                                              [RFC9701]                                              |
|                                             [OAuth 2.0 Token Exchange]                                             |    Partial    |                                              [RFC8693]                                              |
|                                    [Identity Assertion JWT Authorization Grant]                                    |   Complete    | [IETF Draft](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-identity-assertion-authz-grant) |
|                                      [OAuth 2.0 Dynamic Client Registration]                                       |     None      |                                              [RFC7591]                                              |
|                                 [OAuth 2.0 Dynamic Client Registration Management]                                 |     None      |                                              [RFC7592]                                              |
|                                   OAuth 2.0 Resource Owner Password Credentials                                    |   None[^4]    |        [RFC6749 Section 1.3.3](https://datatracker.ietf.org/doc/html/rfc6749#section-1.3.3)         |
|                                     [OAuth 2.0 Authorization Server Metadata]                                      |   Complete    |                                              [RFC8414]                                              |
|                                     [OAuth 2.0 Pushed Authorization Requests]                                      |   Complete    |                                              [RFC9126]                                              |
|                                [OAuth 2.0 Demonstrating Proof of Possession (DPoP)]                                |   Complete    |                                              [RFC9449]                                              |
|                  [OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens]                  |   Complete    |                                              [RFC8705]                                              |
|                                            [OAuth 2.0 for Native Apps]                                             |   Complete    |                                              [RFC8252]                                              |
|                           [OAuth 2.0 Device Flow / OAuth 2.0 Device Authorization Grant]                           |   Complete    |                                              [RFC8628]                                              |
|                                     [OAuth 2.0 JWT Profile for Access Tokens]                                      |   Complete    |                                              [RFC9068]                                              |
|                                      [OAuth 2.0 Rich Authorization Requests]                                       |     None      |                                              [RFC9396]                                              |
|                      OAuth 2.0 JWT Profile for Client Authentication and Authorization Grants                      |    Partial    |                                              [RFC7523]                                              |
|                                OAuth 2.0 Step-up Authentication Challenge Protocol                                 |     None      |                                              [RFC9470]                                              |
|                                          OAuth 2.0 for Browser-Based Apps                                          |   Complete    |       [IETF Draft](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-browser-based-apps)       |
|                                                 Transaction Tokens                                                 |    Partial    |     [IETF Draft](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-transaction-tokens-11)      |
|                                  SD-JWT-based Verifiable Credentials (SD-JWT VC)                                   |     None      |           [IETF Draft](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-sd-jwt-vc)            |
|                                       Selective Disclosure for JWTs (SD-JWT)                                       |     None      |    [IETF Draft](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-selective-disclosure-jwt)    |
|                                         Resource Indicators for OAuth 2.0                                          |   Complete    |                                              [RFC8707]                                              |
|                                             [OAuth 2.0 Bearer Tokens]                                              |   Complete    |                                              [RFC6750]                                              |
|                 [OAuth 2.0 Assertion Framework for Client Authentication and Authorization Grants]                 |   Complete    |                                              [RFC7521]                                              |
|                                            [OAuth 2.0 Private Key JWT]                                             |   Complete    |                                              [RFC7523]                                              |
|                                    OAuth 2.0 JWT-Secured Authorization Request                                     |   Complete    |                                              [RFC9101]                                              |
|                                OAuth 2.0 Authorization Server Issuer Identification                                |   Complete    |                                              [RFC9207]                                              |
|                                       OAuth 2.0 Protected Resource Metadata                                        |     None      |                                              [RFC9728]                                              |
|                                 OAuth 2.0 JWT Secured Authorization Response Mode                                  |   Complete    |                                          [OpenID 1.0 JARM]                                          |
|                                                [FAPI 1.0] Baseline                                                 | Complete[^8]  |                                   [OpenID 1.0 FAPI 1.0 Baseline]                                    |
|                                                [FAPI 1.0] Advanced                                                 | Complete[^9]  |                                   [OpenID 1.0 FAPI 1.0 Advanced]                                    |
|                                            [FAPI 2.0] Security Profile                                             | Complete[^6]  |                               [OpenID 1.0 FAPI 2.0 Security Profile]                                |
|                                             [FAPI 2.0] Message Signing                                             | Complete[^6]  |                                [OpenID 1.0 FAPI 2.0 Message Signing]                                |
|                                             [FAPI 2.0] Attacker Model                                              | Complete[^7]  |                                [OpenID 1.0 FAPI 2.0 Attacker Model]                                 |
|                                       Authentication Method Reference Values                                       |   Complete    |                                              [RFC8176]                                              |
| Security Assertion Markup Language (SAML) 2.0 Profile for OAuth 2.0 Client Authentication and Authorization Grants |     None      |                                              [RFC7522]                                              |
|                                                JSON Web Token (JWT)                                                |   Complete    |                                              [RFC7519]                                              |
|                                              JSON Web Signature (JWS)                                              |   Complete    |                                              [RFC7515]                                              |
|                                             JSON Web Encryption (JWE)                                              |   Complete    |                                              [RFC7516]                                              |
|                                                 JSON Web Key (JWK)                                                 |   Complete    |                                              [RFC7517]                                              |
|                                       JSON Web Token Best Current Practices                                        |   Complete    |                                              [RFC8725]                                              |
|                                  JSON Web Token Best Current Practices (Revised)                                   |   Complete    |           [RFC8725bis](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-rfc8725bis)           |

## Footnotes

[^1]:
    It should be noted the key type `Symmetric` nearly always uses a symmetric shared secret derived from the client
    secret, which means the client secret itself must be stored using a plaintext format.

[^2]:
    This algorithm is strongly discouraged due to concerns about its security and it is only supported for
    compatibility.

[^3]:
    This is [OpenID Certified™] by it being used within one or more conformance suites which have been
    [OpenID Certified™]. This specification may not have a direct certification process but reasonably should be
    assumed to be certified by the requirements of another certification process.

[^4]:
    The Resource Owner Password Grant is currently
    [heavily discouraged and deprecated](https://oauth.net/2/grant-types/password/) by the OAuth 2.0 specifications
    body, disallowed by
    [OAuth 2.0 Security Best Current Practice](https://datatracker.ietf.org/doc/html/rfc9700#name-resource-owner-password-cre),
    and being removed in [OAuth 2.1](https://oauth.net/2.1/) due to the poor security qualities it has. For these
    reasons Authelia has very intentionally decided not to implement this Grant Type.

[^5]:
    The `EdDSA` identifier from [RFC8037] does not identify which Edwards curve is in use and [RFC9864] Section 4.1.2
    has consequently deprecated it in the IANA registry in favor of the fully specified `Ed25519` identifier. Authelia
    accepts and advertises both identifiers for compatibility, and a key configured with either identifier satisfies a
    request for the other, however we recommend configuring `Ed25519`.

[^6]:
    The Security Profile and Message Signing test plans of the OpenID Foundation conformance suite pass in full against
    Authelia, both with `private_key_jwt` client authentication and DPoP sender-constrained tokens, and with
    `tls_client_auth` client authentication and certificate-bound tokens. See the
    [FAPI 2.0](security-profiles.md#fapi2) section of the [Security Profiles](security-profiles.md) guide for the
    configuration these plans are run against.

[^7]:
    The Attacker Model is not implemented directly. It defines the threats the Security Profile is designed to protect
    against, which Authelia meets by implementing the Security Profile.

[^8]:
    FAPI 1.0 Baseline is enforced by the provider and covered by unit tests, as the OpenID Foundation has not published
    a conformance suite test plan for it. See the [FAPI 1.0](security-profiles.md#fapi1) section of the
    [Security Profiles](security-profiles.md) guide.

[^9]:
    The FAPI 1.0 Advanced test plan of the OpenID Foundation conformance suite passes in full against the four variants
    the `OIDCConformanceFAPI` integration suite runs, covering client authentication type, authorization request method,
    and response mode, which are listed in the [FAPI 1.0](security-profiles.md#fapi1) section of the
    [Security Profiles](security-profiles.md) guide.

[ID Token]: https://openid.net/specs/openid-connect-core-1_0.html#IDToken
[Access Token]: https://datatracker.ietf.org/doc/html/rfc6749#section-1.4
[Refresh Token]: https://openid.net/specs/openid-connect-core-1_0.html#RefreshTokens
[Claims]: https://openid.net/specs/openid-connect-core-1_0.html#Claims
[Claim]: https://openid.net/specs/openid-connect-core-1_0.html#Claims
[OAuth 2.0]: https://oauth.net/2/
[OpenID Connect 1.0]: https://openid.net/connect/
[OpenID Connect Discovery 1.0]: https://openid.net/specs/openid-connect-discovery-1_0.html
[OAuth 2.0 Authorization Server Metadata]: https://datatracker.ietf.org/doc/html/rfc8414
[JSON]: https://datatracker.ietf.org/doc/html/rfc8259
[JSON Web Token]: https://datatracker.ietf.org/doc/html/rfc7519
[JSON Web Key Set]: https://datatracker.ietf.org/doc/html/rfc7517#section-5
[Offline Access]: https://openid.net/specs/openid-connect-core-1_0.html#OfflineAccess
[Authorization]: https://openid.net/specs/openid-connect-core-1_0.html#AuthorizationEndpoint
[Authorization Endpoint]: https://openid.net/specs/openid-connect-core-1_0.html#AuthorizationEndpoint
[Token]: https://openid.net/specs/openid-connect-core-1_0.html#TokenEndpoint
[Token Endpoint]: https://openid.net/specs/openid-connect-core-1_0.html#TokenEndpoint
[UserInfo]: https://openid.net/specs/openid-connect-core-1_0.html#UserInfo
[UserInfo Endpoint]: https://openid.net/specs/openid-connect-core-1_0.html#UserInfo
[Device Authorization]: https://datatracker.ietf.org/doc/html/rfc8628
[Pushed Authorization Requests]: https://datatracker.ietf.org/doc/html/rfc9126
[Introspection]: https://datatracker.ietf.org/doc/html/rfc7662
[Revocation]: https://datatracker.ietf.org/doc/html/rfc7009
[End Session]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html#RPLogout
[Check Session]: https://openid.net/specs/openid-connect-session-1_0.html#OPiframe
[post_logout_redirect_uris]: ../../configuration/identity-providers/openid-connect/clients.md#post_logout_redirect_uris
[backchannel_logout_uri]: ../../configuration/identity-providers/openid-connect/clients.md#backchannel_logout_uri
[frontchannel_logout_uri]: ../../configuration/identity-providers/openid-connect/clients.md#frontchannel_logout_uri
[frontchannel_logout_session_required]: ../../configuration/identity-providers/openid-connect/clients.md#frontchannel_logout_session_required
[Proof Key for Code Exchange]: https://www.rfc-editor.org/rfc/rfc7636.html
[Client Authentication]: https://datatracker.ietf.org/doc/html/rfc6749#section-2.3
[Client Type]: https://oauth.net/2/client-types/
[HTTP POST method]: https://developer.mozilla.org/en-US/docs/Web/HTTP/Methods/POST
[RFC4122]: https://datatracker.ietf.org/doc/html/rfc4122
[RFC7636]: https://datatracker.ietf.org/doc/html/rfc7636
[RFC9126]: https://datatracker.ietf.org/doc/html/rfc9126
[RFC7519]: https://datatracker.ietf.org/doc/html/rfc7519
[RFC9068]: https://datatracker.ietf.org/doc/html/rfc9068
[JWT Profile for OAuth 2.0 Access Tokens]: https://oauth.net/2/jwt-access-tokens/
[RFC3987 Section 6.2.1: Simple String Comparison]: https://datatracker.ietf.org/doc/html/rfc3986#section-6.2.1
[JWT Secured Authorization Response Mode for OAuth 2.0 (JARM)]: https://openid.net/specs/oauth-v2-jarm.html
[RFC9207: OAuth 2.0 Authorization Server Issuer Identification]: https://datatracker.ietf.org/doc/html/rfc9207
[OpenID Connect 1.0 User Registration]: https://openid.net/specs/openid-connect-prompt-create-1_0.html
[FAPI 1.0]: https://oauth.net/fapi/
[FAPI 2.0]: https://oauth.net/fapi/
[OpenID 1.0 FAPI 1.0 Baseline]: https://openid.net/specs/openid-financial-api-part-1-1_0.html
[OpenID 1.0 FAPI 1.0 Advanced]: https://openid.net/specs/openid-financial-api-part-2-1_0.html
[OpenID 1.0 FAPI 2.0 Security Profile]: https://openid.bitbucket.io/fapi/fapi-2_0-security-profile.html
[OpenID 1.0 FAPI 2.0 Message Signing]: https://openid.bitbucket.io/fapi/fapi-2_0-message-signing.html
[OpenID 1.0 FAPI 2.0 Attacker Model]: https://openid.bitbucket.io/fapi/fapi-2_0-attacker-model.html
[OpenID Connect Core 1.0]: https://openid.net/specs/openid-connect-core-1_0.html
[OpenID Connect Dynamic Client Registration 1.0]: https://openid.net/specs/openid-connect-registration-1_0.html
[OpenID Connect Relying Party Metadata Choices 1.0]: https://openid.net/specs/openid-connect-rp-metadata-choices-1_0-final.html
[OpenID Connect RP-Initiated Logout 1.0]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html
[OpenID Connect Session Management 1.0]: https://openid.net/specs/openid-connect-session-1_0.html
[OpenID Connect Front-Channel Logout 1.0]: https://openid.net/specs/openid-connect-frontchannel-1_0.html
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[OpenID Connect Client-Initiated Backchannel Authentication Flow - Core 1.0]: https://openid.net/specs/openid-client-initiated-backchannel-authentication-core-1_0.html
[OpenID Shared Signals Framework 1.0]: https://openid.net/specs/openid-sharedsignals-framework-1_0-ID3.html
[OpenID Continuous Access Evaluation Profile 1.0]: https://openid.net/specs/openid-caep-1_0-ID2.html
[OpenID Connect for Identity Assurance 1.0]: https://openid.net/specs/openid-connect-4-identity-assurance-1_0.html
[CAEP Interoperability Profile 1.0]: https://openid.net/specs/openid-caep-interoperability-profile-1_0-ID1.html
[OAuth 2.0 Multiple Response Types]: https://openid.net/specs/oauth-v2-multiple-response-types-1_0.html
[OAuth 2.0 Form Post Response Mode]: https://openid.net/specs/oauth-v2-form-post-response-mode-1_0.html
[OAuth 2.0 Core]: https://oauth.net/2/
[OAuth 2.0 Token Revocation]: https://oauth.net/2/token-revocation/
[OAuth 2.0 Token Introspection]: https://oauth.net/2/token-introspection/
[Identity Assertion JWT Authorization Grant]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-identity-assertion-authz-grant
[OAuth 2.0 Token Exchange]: https://oauth.net/2/token-exchange/
[OAuth 2.0 Dynamic Client Registration]: https://oauth.net/2/dynamic-client-registration/
[OAuth 2.0 Dynamic Client Registration Management]: https://oauth.net/2/dynamic-client-management/
[OAuth 2.0 Pushed Authorization Requests]: https://oauth.net/2/pushed-authorization-requests/
[OAuth 2.0 Demonstrating Proof of Possession (DPoP)]: https://oauth.net/2/dpop/
[OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens]: https://oauth.net/2/mtls/
[OAuth 2.0 JWT Profile for Access Tokens]: https://oauth.net/2/jwt-access-tokens/
[OAuth 2.0 for Native Apps]: https://oauth.net/2/native-apps/
[OAuth 2.0 Device Flow / OAuth 2.0 Device Authorization Grant]: https://oauth.net/2/device-flow/
[OAuth 2.0 Bearer Tokens]: https://oauth.net/2/bearer-tokens/
[OAuth 2.0 Assertion Framework for Client Authentication and Authorization Grants]: https://oauth.net/private-key-jwt/
[OAuth 2.0 Private Key JWT]: https://oauth.net/private-key-jwt/
[OAuth 2.0 Rich Authorization Requests]: https://oauth.net/2/rich-authorization-requests/
[OpenID 1.0 JARM]: https://openid.net/specs/oauth-v2-jarm.html
[RFC6749]: https://datatracker.ietf.org/doc/html/rfc6749
[RFC7009]: https://datatracker.ietf.org/doc/html/rfc7009
[RFC7662]: https://datatracker.ietf.org/doc/html/rfc7662
[RFC8252]: https://datatracker.ietf.org/doc/html/rfc8252
[RFC8628]: https://datatracker.ietf.org/doc/html/rfc8628
[RFC8693]: https://datatracker.ietf.org/doc/html/rfc8693
[RFC8414]: https://datatracker.ietf.org/doc/html/rfc8414
[RFC7591]: https://datatracker.ietf.org/doc/html/rfc7591
[RFC7592]: https://datatracker.ietf.org/doc/html/rfc7592
[RFC8705]: https://datatracker.ietf.org/doc/html/rfc8705
[request_object_signing_alg]: ../../configuration/identity-providers/openid-connect/clients.md#request_object_signing_alg
[request_object_jwt_validation_header_allow_empty_type]: ../../configuration/identity-providers/openid-connect/clients.md#request_object_jwt_validation_header_allow_empty_type
[client_assertion_jwt_validation_header_allow_types]: ../../configuration/identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_types
[client_assertion_jwt_validation_header_allow_empty_type]: ../../configuration/identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_empty_type
[RFC7515]: https://datatracker.ietf.org/doc/html/rfc7515
[RFC7516]: https://datatracker.ietf.org/doc/html/rfc7516
[RFC7517]: https://datatracker.ietf.org/doc/html/rfc7517
[RFC8725]: https://datatracker.ietf.org/doc/html/rfc8725
[RFC6750]: https://datatracker.ietf.org/doc/html/rfc6750
[RFC7521]: https://datatracker.ietf.org/doc/html/rfc7521
[RFC9101]: https://datatracker.ietf.org/doc/html/rfc9101
[RFC9701]: https://datatracker.ietf.org/doc/html/rfc9701
[RFC9207]: https://datatracker.ietf.org/doc/html/rfc9207
[RFC9449]: https://datatracker.ietf.org/doc/html/rfc9449
[RFC7523]: https://datatracker.ietf.org/doc/html/rfc7523
[RFC9396]: https://datatracker.ietf.org/doc/html/rfc9396
[RFC8707]: https://datatracker.ietf.org/doc/html/rfc8707
[RFC7522]: https://datatracker.ietf.org/doc/html/rfc7522
[RFC9470]: https://datatracker.ietf.org/doc/html/rfc9470
[RFC9728]: https://datatracker.ietf.org/doc/html/rfc9728
[RFC8037]: https://datatracker.ietf.org/doc/html/rfc8037
[RFC9864]: https://datatracker.ietf.org/doc/html/rfc9864
[Certified OpenID Providers & Profiles]: https://openid.net/certification/#OPENID-OP-P
[Certified OpenID Providers for Logout Profiles]: https://openid.net/certification/#OPENID-OP-LP
[OpenID Certified™]: https://openid.net/certification/
[OpenID Connect™ protocol]: https://openid.net/developers/how-connect-works/
