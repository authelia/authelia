---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0 Provider"
description: "The Authelia roadmap item for the OpenID Connect 1.0 Provider role which is now OpenID Certified and continues to evolve with additional specification support."
summary: "The OpenID Connect 1.0 Provider role is a very useful but complex feature to enhance interoperability of Authelia with other products."
date: 2025-03-23T19:03:40+11:00
draft: false
images: []
weight: 320
toc: true
aliases:
  - /r/openid-connect
  - /docs/roadmap/oidc.html
  - /roadmap/active/openid-connect
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

We have decided to implement [OAuth 2.0] and [OpenID Connect 1.0] as a beta feature. While it's relatively stable there
may inevitably be the occasional breaking change as we carefully implement each aspect of the relevant specifications.
It's suggested to use a bit more caution with this feature than most features, we do however greatly appreciate your
feedback. [OpenID Connect 1.0] and it's related endpoints are not enabled by default unless you explicitly configure the
[OpenID Connect 1.0 Provider Configuration] and [OpenID Connect 1.0 Registered Clients] sections.

As [OpenID Connect 1.0] is fairly complex (the [OpenID Connect 1.0] Provider role especially so) it's intentional that
it is both a beta and that the implemented features are part of a thoughtful roadmap. Items that are not immediately
obvious as required (i.e. bug fixes or spec features), will likely be discussed in team meetings or on GitHub issues
before being added to the list. We want to implement this feature in a very thoughtful way in order to avoid security
issues.

## OpenID Certified™

Authelia is [OpenID Certified™] to conform to the [OpenID Connect™ protocol].

{{< figure src="/images/oid-certification.jpg" width="240" class="center" >}}

For more information read the
[Integration Documentation](../../integration/openid-connect/introduction.md#openid-certified).

## Stages

This section represents the stages involved in implementation of this feature. The stages are either in order of
implementation due to there being an underlying requirement to implement them in this order, or in a rough order due to
how important or difficult to implement they are.

### Beta 1

{{< roadmap-status stage="complete" version="v4.29.0" >}}

Feature List:

- [User Consent](https://openid.net/specs/openid-connect-core-1_0.html#Consent)
- [Authorization Code Flow](https://openid.net/specs/openid-connect-core-1_0.html#CodeFlowSteps)
- [OpenID Connect Discovery 1.0](https://openid.net/specs/openid-connect-discovery-1_0.html)
- [RS256 Signature Strategy](https://datatracker.ietf.org/doc/html/rfc7518#section-3.1)
- Per Client Scope/Grant Type/Response Type Restriction
- Per Client Authorization Policy (1FA/2FA)
- Per Client List of Valid Redirection URI's
- [Confidential Client Type](https://datatracker.ietf.org/doc/html/rfc6749#section-2.1)

### Beta 2

{{< roadmap-status stage="complete" version="v4.30.0" >}}

Feature List:

- [Userinfo Endpoint](https://openid.net/specs/openid-connect-core-1_0.html#UserInfo)
- Parameter Entropy
- Token/Code Lifespan
- Client Debug Messages
- Client Audience
- [Public Client Type](https://datatracker.ietf.org/doc/html/rfc6749#section-2.1)

### Beta 3

{{< roadmap-status stage="complete" version="v4.34.0" >}}

Feature List:

- [RFC7636: Proof Key for Code Exchange (PKCE)] for Authorization Code Flow
- Claims:
  - `preferred_username` - sending the username in this claim instead of the `sub` claim.

### Beta 4

{{< roadmap-status stage="complete" version="v4.35.0" >}}

Feature List:

- Persistent Storage
  - Tokens
  - Auditable Information
  - Subject to User Mapping
- Opaque [RFC4122] UUID v4's for subject identifiers
- Support for Pairwise and Plain subject identifier types as per [OpenID Connect Core 1.0 (Subject Identifier Types)]
  - Utilize the pairwise example method 3 as per [OpenID Connect Core 1.0 (Pairwise Identifier Algorithm)]
- Claims:
  - `sub` - replace username with opaque random [RFC4122] UUID v4
  - `amr` - authentication method references as per [RFC8176]
  - `azp` - authorized party as per [OpenID Connect Core 1.0 (ID Token)]
  - `client_id` - the Client ID as per [RFC8693 Section 4.3]
- [Cross Origin Resource Sharing] (CORS):
  - Automatically allow all cross-origin requests to the discovery endpoints
  - Automatically allow all cross-origin requests to the JSON Web Keys endpoint
  - Optionally allow cross-origin requests to the other endpoints individually

### Beta 5

{{< roadmap-status stage="complete" version="v4.37.0" >}}

Feature List:

- [JWK's backed by X509 Certificate Chains](https://datatracker.ietf.org/doc/html/rfc7517#section-4.7)
- Hashed Client Secrets
- Per-Client [Consent](https://openid.net/specs/openid-connect-core-1_0.html#Consent) Mode:
  - Explicit:
    - The default
    - Always asks for end-user consent
  - Implicit:
    - Not expressly standards compliant
    - Never asks for end-user consent
    - Not compatible with the `consent` prompt type
  - Pre-Configured:
    - Allows users to save consent sessions for a duration configured by the administrator
    - Operates nearly identically to the explicit consent mode

### Beta 6

{{< roadmap-status stage="complete" version="v4.38.0" >}}

- [RFC9068: JSON Web Token (JWT) Profile for OAuth 2.0 Access Tokens]
- [RFC9126: OAuth 2.0 Pushed Authorization Requests]
- [RFC9207: OAuth 2.0 Authorization Server Issuer Identification]
- [RFC6750: OAuth 2.0 Bearer Token Usage]
- [JWT Secured Authorization Response Mode for OAuth 2.0 (JARM)]
- [JWT Response for OAuth Token Inspection]
- [RFC7523: JSON Web Token (JWT) Profile for OAuth 2.0 Client Authentication and Authorization Grants]:
  - Client Auth Method `client_secret_jwt`
  - Client Auth Method `private_key_jwt`
- Per-Client [RFC7636: Proof Key for Code Exchange (PKCE)] Policy
- Per-Client Token Lifespans
- [OAuth 2.0 Client Credentials Grant](https://datatracker.ietf.org/doc/html/rfc6749#section-4.4)
- Multiple Issuer JWKs:
  - `RS256`, `RS384`, `RS512`
  - `PS256`, `PS384`, `PS512`
  - `ES256`, `ES384`, `ES512`
- [Client RBAC: Users and Groups](#client-rbac-users-and-groups):
  - Policies can be mapped to individual clients and reused
  - Match criteria is only subjects as this is the only effective thing that is deterministic during the life of an
    authorization

### Beta 7

{{< roadmap-status stage="complete" version="v4.39.0" >}}

{{< callout context="danger" title="Important Notes" icon="outline/alert-octagon" >}}
This version will contain one or more breaking changes per our
[Versioning Policy](../../policies/versioning.md#experimental-features).
{{< /callout >}}

Breaking Changes:

- Default ID Token Claims (related to Claims Handling)
- Removal of Legacy Endpoints

Feature List:

- Prompt Handling
- Display Handling
- Claims Handling
  - Only include the required claims within the minted [ID Token]
  - Allow clients to use the claims parameter to request the claims which are included in the minted [ID Token]
  - Allow a user definable claims policy to allow access to custom claims and scopes
- Attribute Mapping
  - Custom Claims
  - Claims Policies
  - Expression Based Claims
- Custom Scopes
- [RFC8628: OAuth 2.0 Device Authorization Grant]
- [JSON Web Encryption](https://datatracker.ietf.org/doc/html/rfc7516)
- [Client RBAC: Networks](#client-rbac-networks)

See [OpenID Connect Core 1.0 (Mandatory to Implement Features for All OpenID Providers)].

### Beta 8

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

{{< callout context="danger" title="Important Notes" icon="outline/alert-octagon" >}}
This version will contain one or more breaking changes per our
[Versioning Policy](../../policies/versioning.md#experimental-features).
{{< /callout >}}

Breaking Changes:

- Removal of plaintext passwords except in cases that explicitly require them (HMAC-based client auth methods)
- Client Configuration:
  - Removal of the `pushed_authorization_request_endpoint_auth_method` and
    `pushed_authorization_request_endpoint_auth_signing_alg` options, the Pushed Authorization Request Endpoint now uses
    the [token_endpoint_auth_method] and [token_endpoint_auth_signing_alg] options
  - The [request_object_signing_alg] option requires the matching keys or plaintext client secret to be configured
  - The signing algorithm options must match the algorithm of the key when the relevant key ID option is configured,
    where previously the algorithm was ignored
- Redirect URIs:
  - Loopback redirect URIs with the `http` scheme require the `native` [application_type], which is only the default for
    public clients
  - Loopback redirect URIs must exactly match the registered port unless the client is a `native` application
  - Redirect URIs must not include authorization response parameters such as `code`, `state`, or `iss` in the query
  - Redirect URIs and post logout redirect URIs which are not permitted by the [Redirect URIs] guide are a configuration
    error, including the `http` scheme with a host which is not a loopback address, and a private-use URI scheme for a
    `web` application
- [RFC7636: Proof Key for Code Exchange (PKCE)] is required for `native` applications by default, including confidential
  clients
- Client Assertions:
  - The `typ` header must be `client-authentication+jwt` unless [other types are allowed]
  - The `aud` claim must only contain the issuer unless the [legacy audience is enabled]
- The `resource` parameter is validated against the [resource] option instead of the [audience] option, and must match
  exactly by default
- Clients can only introspect the tokens issued to them unless the [introspection_audience] option is configured
- Disabled by default:
  - [Access Tokens in the URI query]
  - The [RSA1_5 key management algorithm]
  - The [verification_uri_complete] value in the Device Authorization Response
- Removal of [Cross Origin Resource Sharing] (CORS) support from the Authorization Endpoint
- Refresh tokens can be used for at most 90 days after the authorization by default
- Unsigned request objects are refused unless the [request_object_signing_alg] option is configured as `none`

Feature List:

- [OAuth 2.0 Token Exchange](#oauth-20-token-exchange) including Transaction Tokens
- [Identity Assertion JWT Authorization Grant](#identity-assertion-jwt-authorization-grant)
- Sender-Constrained Tokens:
  - [OAuth 2.0 Demonstrating Proof of Possession](#oauth-20-demonstrating-proof-of-possession)
  - [OAuth 2.0 Mutual-TLS](#oauth-20-mutual-tls)
- FAPI Security Profiles:
  - [FAPI 1.0](#openid-connect-10-fapi-10)
  - [FAPI 2.0 Security Profile](#openid-connect-10-fapi-20-security-profile)
  - [FAPI 2.0 Message Signing](#openid-connect-10-fapi-20-message-signing)
- [OpenID Connect Session Management 1.0](#openid-connect-session-management-10)
- [OpenID Connect Back-Channel Logout 1.0](#openid-connect-back-channel-logout-10)
- [OpenID Connect Front-Channel Logout 1.0](#openid-connect-front-channel-logout-10)
- [OpenID Connect RP-Initiated Logout 1.0](#openid-connect-rp-initiated-logout-10)
- [Ending Sessions and Offline Access](#ending-sessions-and-offline-access)
- Refresh Tokens:
  - Grace period for a client which retries a refresh
  - Maximum duration since the authorization
- Option to require signed request objects globally or per client
- Client logo on the consent page
- Rate limit for the authorization endpoints

See also the [OpenID Connect 1.0 Relying Party](openid-connect-1.0-relying-party.md) which is part of the same release.

### Beta 9

{{< roadmap-status stage="in-progress" version="v4.41.0" >}}

{{< callout context="danger" title="Important Notes" icon="outline/alert-octagon" >}}
This version will contain one or more breaking changes per our
[Versioning Policy](../../policies/versioning.md#experimental-features).
{{< /callout >}}

Breaking Changes:

- Rework of Consent Policy

Feature List:

- In-Storage Configuration:
  - [JSON Web Key Rotation](https://openid.net/specs/openid-connect-messages-1_0-20.html#rotate.sig.keys)
  - [Multi-Issuer Configuration](#multi-issuer-configuration) (require one per Issuer URL)
  - [Dynamic Client Registration](#openid-connect-dynamic-client-registration-10):
    - Specification Based with Special Opaque Tokens (authelia_dcrt_*) as per
      [OpenID Connect Dynamic Client Registration 1.0], [RFC7591: OAuth 2.0 Dynamic Client Registration Protocol], and
      [RFC7592: OAuth 2.0 Dynamic Client Registration Management Protocol]
    - Via the CLI
    - Import from YAML:
      - Manual method
      - Bootstrap method:
        - Defaults to one time only
        - Can optionally override the database configuration
    - Salt (random) and/or Peppered (storage encryption) Client Credentials
- Subject Sectoring:
  - Pairwise Pseudonymous Identifier (PPID)
  - Sector Identifier validation.
- [OAuth 2.0 Rich Authorization Requests](#oauth-20-rich-authorization-requests)
- [OAuth 2.0 Client ID Metadata Document](#oauth-20-client-id-metadata-document)

Potential Feature List:

- Injecting Bearer JSON Web Tokens into Requests (backend authentication)
- [RFC9728: OAuth 2.0 Protected Resource Metadata], so a client such as an AI agent can discover which authorization server
  protects a resource
- [RFC9470: OAuth 2.0 Step Up Authentication Challenge Protocol], so a resource can require a stronger or more recent
  authentication
- [OpenID Shared Signals Framework 1.0] including the [OpenID Continuous Access Evaluation Profile 1.0] (CAEP), so
  applications are told about security events such as a session being revoked

### Beta 10

{{< roadmap-status >}}

Feature List:

- [OpenID Connect Client-Initiated Backchannel Authentication Flow 1.0 (CIBA)](#openid-connect-client-initiated-backchannel-authentication-flow-10-ciba)

Potential Feature List:

- Injecting Bearer JSON Web Tokens into Requests (backend authentication)

### General Availability

{{< roadmap-status >}}

This stage will signify official stability guarantees surrounding this implemented feature.

### Miscellaneous

This stage lists features which individually do not fit into a specific stage and may or may not be implemented.

#### Multi-Issuer Configuration

{{< callout context="danger" title="Important Notes" icon="outline/alert-octagon" >}}
This will be a planned breaking-change as per our
[Versioning Policy](../../policies/versioning.md#experimental-features).
{{< /callout >}}

The initial design of our [OpenID Connect 1.0] implementation was before
[Multi-Domain Protection](multi-domain-protection.md) was considered. It's important for the future of Authelia that we
carefully consider the implications of this and force users to configure a issuer per domain they wish to serve
[OpenID Connect 1.0] from and each of these are completely separate logical units.

#### OAuth 2.0 Authorization Server Metadata

{{< roadmap-status stage="complete" version="v4.34.0" >}}

For more information see the [RFC8414: OAuth 2.0 Authorization Server Metadata] specification.

#### OAuth 2.0 Demonstrating Proof of Possession

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

Tokens can be bound to a key held by the client, so a token which is stolen can't be used without that key.

For more information see the [RFC9449: OAuth 2.0 Demonstrating Proof of Possession (DPoP)] specification.

See also [Beta 8](#beta-8).

#### OAuth 2.0 Mutual-TLS

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

Clients can authenticate using a TLS certificate, and access tokens can be bound to the certificate of the client. See
the [integration guide](../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md) for
more information.

For more information see the
[RFC8705: OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens] specification.

See also [Beta 8](#beta-8).

#### OAuth 2.0 Token Exchange

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

Support for exchanging a `subject_token` (optionally with an `actor_token`) for a new token is implemented, but only
for tokens previously issued by Authelia itself: the `access_token`, `refresh_token`, and `id_token` subject and actor
token types are supported. Accepting an externally issued JWT (the `jwt`, `saml1`, and `saml2` subject token types)
as a `subject_token` or `actor_token` remains future work.

The `txn_token` token type is also supported, which issues Transaction Tokens with a configured trust domain and
optionally permits their replacement.

For more information see the [RFC8693: OAuth 2.0 Token Exchange] and
[Transaction Tokens](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-transaction-tokens-11) specifications.

See also [Beta 8](#beta-8).

#### Identity Assertion JWT Authorization Grant

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

Both roles of the Identity Assertion JWT Authorization Grant (ID-JAG) are implemented: issuing a grant for a configured
Resource Authorization Server via token exchange with the `urn:ietf:params:oauth:token-type:id-jag` requested token
type, and redeeming a grant from a configured trusted issuer via the `urn:ietf:params:oauth:grant-type:jwt-bearer` and
`urn:ietf:params:oauth:grant-type:jwt-dpop` grant types. Generic RFC7523 assertions which are not ID-JAGs, and the
`acr_values` of the draft, are not supported.

For more information see the [Identity Assertion JWT Authorization Grant] specification.

See also [Beta 8](#beta-8).

#### OAuth 2.0 Rich Authorization Requests

{{< roadmap-status version="v4.41.0" >}}

Clients can use the `authorization_details` parameter to request fine-grained access, such as a single action on a
single resource, which can't be expressed using a scope.

For more information see the [RFC9396: OAuth 2.0 Rich Authorization Requests] specification.

See also [Beta 9](#beta-9).

#### OAuth 2.0 Client ID Metadata Document

{{< roadmap-status version="v4.41.0" >}}

Clients can use an HTTPS URL as their client identifier, which is where their metadata is published. This allows a
client to be used without registering it first, which is useful for clients such as AI agents which can't be known in advance.

For more information see the [OAuth 2.0 Client ID Metadata Document] specification.

See also [Beta 9](#beta-9).

#### OAuth 2.0 Dynamic Client Registration Protocol

{{< roadmap-status version="v4.41.0" >}}

For more information see the [OAuth 2.0] website for the [RFC7591: OAuth 2.0 Dynamic Client Registration Protocol]
specification; and see both
[OAuth 2.0 Client Registration Management Protocol](#oauth-20-dynamic-client-registration-management-protocol) and
[OpenID Connect Dynamic Client Registration 1.0](#openid-connect-dynamic-client-registration-10).

See also [Beta 9](#beta-9).

#### OAuth 2.0 Dynamic Client Registration Management Protocol

{{< roadmap-status version="v4.41.0" >}}

For more information see the [OAuth 2.0] website for the
[RFC7592: OAuth 2.0 Dynamic Client Registration Management Protocol] specification; and see both
[OAuth 2.0 Client Registration Protocol](#oauth-20-dynamic-client-registration-protocol) and
[OpenID Connect Dynamic Client Registration 1.0](#openid-connect-dynamic-client-registration-10).

See also [Beta 9](#beta-9).

#### OpenID Connect Dynamic Client Registration 1.0

{{< roadmap-status version="v4.41.0" >}}

For more information see the [OpenID Connect 1.0] website for the [OpenID Connect Dynamic Client Registration 1.0]
specification; and see both
[OAuth 2.0 Client Registration Protocol](#oauth-20-dynamic-client-registration-protocol) and
[OAuth 2.0 Client Registration Management Protocol](#oauth-20-dynamic-client-registration-management-protocol).

See also [Beta 9](#beta-9).

#### OpenID Connect Session Management 1.0

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

For more information see the [OpenID Connect 1.0] website for the [OpenID Connect Session Management 1.0] specification.

The `check_session_iframe` endpoint and provider discovery metadata, and the `session_state` authorization response
parameter are implemented. They are not enabled by default as browsers which block third-party cookies prevent the
mechanism from functioning for clients on a different site to Authelia.

See also [Beta 8](#beta-8).

#### OpenID Connect Back-Channel Logout 1.0

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

For more information see the [OpenID Connect 1.0] website for the [OpenID Connect Back-Channel Logout 1.0]
specification.

The provider discovery metadata, the `backchannel_logout_uri` and `backchannel_logout_session_required` client
metadata, and the delivery of signed Logout Tokens including the `sid` claim to every client which participated in a
session and has a `backchannel_logout_uri` configured when the session ends are implemented. This includes sessions which
end by expiring or through inactivity, for which the clients are notified within a few minutes. See the
[OpenID Connect 1.0 Sessions](../../integration/openid-connect/openid-connect-1.0-sessions.md#back-channel-logout) guide
for more information.

See also [Beta 8](#beta-8).

#### OpenID Connect Front-Channel Logout 1.0

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

For more information see the [OpenID Connect 1.0] website for the [OpenID Connect Front-Channel Logout 1.0]
specification.

The provider discovery metadata, the `frontchannel_logout_uri` and `frontchannel_logout_session_required` client
metadata, and the notification of every participating client with a `frontchannel_logout_uri` configured via hidden
iframes when the End-User signs out in the browser are implemented. Sessions which end by expiring, through inactivity,
or by being revoked have no browser to load the iframes and are not notified by this mechanism, see
[OpenID Connect Back-Channel Logout 1.0](#openid-connect-back-channel-logout-10).

See also [Beta 8](#beta-8).

#### OpenID Connect RP-Initiated Logout 1.0

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

See the [OpenID Connect 1.0] website for the [OpenID Connect RP-Initiated Logout 1.0] specification.

See also [Beta 8](#beta-8).

#### Ending Sessions and Offline Access

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

What was issued to a client ends consistently with the session of the user or their access:

- When a session ends for any reason the refresh tokens which belong to it are revoked. The refresh tokens of a client
  with offline access are retained, as working while the user is signed out is their purpose.
- Users can sign out their other sessions, or sign out everywhere which also ends offline access. Administrators can do
  the same for a user.
- Users who are disabled, removed, or deleted are signed out and lose offline access.

See also [Beta 8](#beta-8).

#### OpenID Connect Client-Initiated Backchannel Authentication Flow 1.0 (CIBA)

{{< roadmap-status >}}

See the [OpenID Connect 1.0] website for the [OpenID Connect Client-Initiated Backchannel Authentication Flow 1.0]
(CIBA) specification.

See also [Beta 10](#beta-10).

#### OpenID Connect 1.0 FAPI 1.0

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

The Baseline and Advanced profiles, which are the predecessors of the
[FAPI 2.0 Security Profile](#openid-connect-10-fapi-20-security-profile). See the
[Security Profiles](../../integration/openid-connect/security-profiles.md) guide for how to configure them.

See the [OpenID Connect 1.0] website for the [FAPI 1.0 Baseline] and [FAPI 1.0 Advanced] specifications.

See also [Beta 8](#beta-8).

#### OpenID Connect 1.0 FAPI 2.0 Security Profile

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

This profile is a suite of security focused features and settings which comply with several financial requirements in
various jurisdictions. While we're not expressly targeting these financial institutions the security profile itself
has many security-enhancing measures which everyone can benefit from.

See the [OpenID Connect 1.0] website for the [FAPI 2.0 Security Profile] specification, and the
[FAPI 2.0 Attacker Model].

See also [Beta 8](#beta-8).

#### OpenID Connect 1.0 FAPI 2.0 Message Signing

{{< roadmap-status stage="in-progress" version="v4.40.0" >}}

This profile extends the [FAPI 2.0 Security Profile](#openid-connect-10-fapi-20-security-profile) with signed
authorization requests, authorization responses, and introspection responses.

See the [OpenID Connect 1.0] website for the [FAPI 2.0 Message Signing] specification.

See also [Beta 8](#beta-8).

#### End-User Scope Grants

{{< roadmap-status >}}

Allow users to choose which scopes they grant. It may be better to just allow optional claims and to avoid implementing
this feature all together.

#### Client RBAC: Users and Groups

{{< roadmap-status stage="complete" version="v4.38.0" >}}

See also [Beta 6](#beta-6) and [Client RBAC: Networks](#client-rbac-networks).

Allow the creation of custom authorization policies for [OpenID Connect 1.0]. Allow the policies to contain either users
or groups and an effective authorization policy applied to them from either `one_factor`, `two_factor`, or `deny`.

Allow these policies to be configured on one or more clients.

#### Client RBAC: Networks

{{< roadmap-status stage="complete" version="v4.39.0" >}}

See also [Beta 7](#beta-7) and [Client RBAC: Users and Groups](#client-rbac-users-and-groups).

Allow enhancing the existing custom authorization policies to include networks.

#### Preferred Username Claim

{{< roadmap-status stage="complete" version="v4.33.2" >}}

The `preferred_username` claim was missing and was fixed.

[token_endpoint_auth_method]: ../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method
[token_endpoint_auth_signing_alg]: ../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_signing_alg
[request_object_signing_alg]: ../../configuration/identity-providers/openid-connect/clients.md#request_object_signing_alg
[Redirect URIs]: ../../integration/openid-connect/redirect-uris.md
[application_type]: ../../configuration/identity-providers/openid-connect/clients.md#application_type
[other types are allowed]: ../../configuration/identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_types
[legacy audience is enabled]: ../../configuration/identity-providers/openid-connect/provider.md#enable_client_assertion_legacy_audience
[resource]: ../../configuration/identity-providers/openid-connect/clients.md#resource
[audience]: ../../configuration/identity-providers/openid-connect/clients.md#audience
[introspection_audience]: ../../configuration/identity-providers/openid-connect/clients.md#introspection_audience
[Access Tokens in the URI query]: ../../configuration/identity-providers/openid-connect/provider.md#enable_access_token_uri_query_parameter
[RSA1_5 key management algorithm]: ../../configuration/identity-providers/openid-connect/provider.md#enable_rsa1_5_key_management
[verification_uri_complete]: ../../configuration/identity-providers/openid-connect/provider.md#enable_device_code_verification_uri_complete
[ID Token]: https://openid.net/specs/openid-connect-core-1_0.html#IDToken
[Cross Origin Resource Sharing]: https://developer.mozilla.org/en-US/docs/Web/HTTP/CORS
[RFC8176]: https://datatracker.ietf.org/doc/html/rfc8176
[RFC8693 Section 4.3]: https://datatracker.ietf.org/doc/html/rfc8693/#section-4.3
[RFC4122]: https://datatracker.ietf.org/doc/html/rfc4122
[OpenID Connect 1.0 Provider Configuration]: ../../configuration/identity-providers/openid-connect/provider.md
[OpenID Connect 1.0 Registered Clients]: ../../configuration/identity-providers/openid-connect/clients.md
[OAuth 2.0]: https://oauth.net/2/
[OpenID Connect 1.0]: https://openid.net/connect/
[OpenID Connect Dynamic Client Registration 1.0]: https://openid.net/specs/openid-connect-registration-1_0.html
[OpenID Connect Session Management 1.0]: https://openid.net/specs/openid-connect-session-1_0.html
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[OpenID Connect Front-Channel Logout 1.0]: https://openid.net/specs/openid-connect-frontchannel-1_0.html
[OpenID Connect RP-Initiated Logout 1.0]: https://openid.net/specs/openid-connect-rpinitiated-1_0.html
[OpenID Connect Client-Initiated Backchannel Authentication Flow 1.0]: https://openid.net/specs/openid-client-initiated-backchannel-authentication-core-1_0.html
[OpenID Connect Core 1.0 (ID Token)]: https://openid.net/specs/openid-connect-core-1_0.html#IDToken
[OpenID Connect Core 1.0 (Subject Identifier Types)]: https://openid.net/specs/openid-connect-core-1_0.html#SubjectIDTypes
[OpenID Connect Core 1.0 (Pairwise Identifier Algorithm)]: https://openid.net/specs/openid-connect-core-1_0.html#PairwiseAlg
[OpenID Connect Core 1.0 (Mandatory to Implement Features for All OpenID Providers)]: https://openid.net/specs/openid-connect-core-1_0.html#ServerMTI
[FAPI 2.0 Security Profile]: https://openid.net/specs/fapi-2_0-security-02.html
[FAPI 2.0 Attacker Model]: https://openid.net/specs/fapi-attacker-model-2_0-final.html
[RFC7636: Proof Key for Code Exchange (PKCE)]: https://datatracker.ietf.org/doc/html/rfc7636
[RFC7523: JSON Web Token (JWT) Profile for OAuth 2.0 Client Authentication and Authorization Grants]: https://datatracker.ietf.org/doc/html/rfc7523
[RFC9126: OAuth 2.0 Pushed Authorization Requests]: https://datatracker.ietf.org/doc/html/rfc9126
[RFC8414: OAuth 2.0 Authorization Server Metadata]: https://datatracker.ietf.org/doc/html/rfc8414
[RFC9207: OAuth 2.0 Authorization Server Issuer Identification]: https://datatracker.ietf.org/doc/html/rfc9207
[RFC6750: OAuth 2.0 Bearer Token Usage]: https://datatracker.ietf.org/doc/html/rfc6750
[RFC9068: JSON Web Token (JWT) Profile for OAuth 2.0 Access Tokens]: https://datatracker.ietf.org/doc/html/rfc9068
[RFC8628: OAuth 2.0 Device Authorization Grant]: https://datatracker.ietf.org/doc/html/rfc8628
[RFC7591: OAuth 2.0 Dynamic Client Registration Protocol]: https://datatracker.ietf.org/doc/html/rfc7591
[RFC7592: OAuth 2.0 Dynamic Client Registration Management Protocol]: https://datatracker.ietf.org/doc/html/rfc7592
[RFC8693: OAuth 2.0 Token Exchange]: https://datatracker.ietf.org/doc/html/rfc8693
[Identity Assertion JWT Authorization Grant]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-identity-assertion-authz-grant
[JWT Secured Authorization Response Mode for OAuth 2.0 (JARM)]: https://openid.net/specs/oauth-v2-jarm.html
[JWT Response for OAuth Token Inspection]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-jwt-introspection-response
[OpenID Certified™]: https://openid.net/certification/certified-openid-providers-profiles/
[OpenID Connect™ protocol]: https://openid.net/developers/how-connect-works/
[RFC8705: OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens]: https://datatracker.ietf.org/doc/html/rfc8705
[RFC9449: OAuth 2.0 Demonstrating Proof of Possession (DPoP)]: https://datatracker.ietf.org/doc/html/rfc9449
[FAPI 1.0 Baseline]: https://openid.net/specs/openid-financial-api-part-1-1_0.html
[FAPI 1.0 Advanced]: https://openid.net/specs/openid-financial-api-part-2-1_0.html
[FAPI 2.0 Message Signing]: https://openid.bitbucket.io/fapi/fapi-2_0-message-signing.html
[RFC9396: OAuth 2.0 Rich Authorization Requests]: https://datatracker.ietf.org/doc/html/rfc9396
[OAuth 2.0 Client ID Metadata Document]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-client-id-metadata-document
[RFC9728: OAuth 2.0 Protected Resource Metadata]: https://datatracker.ietf.org/doc/html/rfc9728
[RFC9470: OAuth 2.0 Step Up Authentication Challenge Protocol]: https://datatracker.ietf.org/doc/html/rfc9470
[OpenID Shared Signals Framework 1.0]: https://openid.net/specs/openid-sharedsignals-framework-1_0-ID3.html
[OpenID Continuous Access Evaluation Profile 1.0]: https://openid.net/specs/openid-caep-1_0-ID2.html
