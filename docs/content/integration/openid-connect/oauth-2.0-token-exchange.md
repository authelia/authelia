---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OAuth 2.0 Token Exchange"
description: "A guide on utilizing the Authelia OAuth 2.0 Token Exchange grant for delegation, impersonation, AI agents, and Transaction Tokens."
summary: "An introduction into utilizing the Authelia OAuth 2.0 Token Exchange grant."
date: 2026-12-11T00:00:00+11:00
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

The [RFC8693: OAuth 2.0 Token Exchange] grant allows a client to trade a token for a different token. This is how an
AI agent or a service acting on behalf of a user obtains tokens for other resource servers. This guide describes how
Authelia evaluates a token exchange and how to configure clients for the common patterns. The individual options are
documented in the [provider](../../configuration/identity-providers/openid-connect/provider.md#token_exchange) and
[clients](../../configuration/identity-providers/openid-connect/clients.md) configuration reference.

Only tokens issued by Authelia itself are accepted as the `subject_token` or `actor_token`. The defaults of every
option are the most restrictive.

## Enabling Token Exchange

A client performs a token exchange when it has the `urn:ietf:params:oauth:grant-type:token-exchange` value in its
[grant_types]. A client configured with that grant type must be a confidential client, i.e. it must not have [public]
enabled. [RFC8693] leaves client authentication to the discretion of the authorization server; Authelia requires clients
to authenticate at the token endpoint for this grant type, so a public client is rejected at configuration load.

The token types which can be exchanged at all are controlled globally by the provider [token_types] option, and each
client is further restricted by its own [subject_token_types_supported], [actor_token_types_supported], and
[request_token_types_supported] options.

## Token Types

The following token types are supported:

- `urn:ietf:params:oauth:token-type:access_token`
- `urn:ietf:params:oauth:token-type:refresh_token`
- `urn:ietf:params:oauth:token-type:id_token`
- `urn:ietf:params:oauth:token-type:txn_token`, see [Transaction Tokens](#transaction-tokens)

The `jwt`, `saml1`, and `saml2` token types defined by [RFC8693] are not supported.

When a client has the token exchange grant type and doesn't configure [subject_token_types_supported], it defaults to
whichever of the access token and refresh token types are enabled by the provider [token_types] option. The ID Token
type is opt-in and must be explicitly listed. When a client doesn't configure [request_token_types_supported], it
defaults to a list containing only the provider [default_requested_token_type], which is also the type issued when a
request omits the `requested_token_type` parameter.

### Access and Refresh Tokens

The `access_token` and `refresh_token` types are resolved by their signature against the tokens Authelia issued and
stored. They have no `iss` claim to compare, so the [subject_token_issuers_supported] and
[actor_token_issuers_supported] options have no effect on them.

### ID Tokens

An Authelia ID Token always carries the `azp` claim identifying the client it was issued to, and an ID Token presented
as the `subject_token` is only accepted when its `azp` is the client performing the exchange. An ID Token can therefore
only ever be exchanged by the client it was issued to, even when its audience includes other clients, and a cross-client
exchange of an ID Token is not possible.

An ID Token presented as the `subject_token` must be a genuine ID Token, i.e. it must carry the `auth_time` claim; the
signed UserInfo response and other JWTs issued by Authelia are refused, with the client only seeing the generic
`Unable to parse the id_token` error. The specific reason is only available in the debug logs.

The `iss` claim of an ID Token is checked against [subject_token_issuers_supported] or [actor_token_issuers_supported]
when configured, and otherwise must match the issuer of the provider.

An ID Token is a statement about an authentication rather than an authorization, so the targets of an exchange of an ID
Token are only limited by the registration of the client, and nothing links the issued token to a grant for revocation.
An ID Token is only issued from a `subject_token` which is itself an ID Token or a refresh token.

## Own-Token and Cross-Client Exchange

An exchange is an **own-token** exchange when the `subject_token` was issued to the client performing the exchange, and
a **cross-client** exchange otherwise.

### Own-Token Exchange

Each token type has to be explicitly permitted for an own-token exchange:

| Subject Token Type |                Option                |
| :----------------: | :----------------------------------: |
|   `access_token`   | [own_access_token_exchange_allowed]  |
|  `refresh_token`   | [own_refresh_token_exchange_allowed] |
|     `id_token`     |   [own_id_token_exchange_allowed]    |

Exchanging an own access token is not recommended, as each exchange leaves another live token for the same grant with
nothing linking it for revocation. The audiences and resources which can be requested are restricted to those already
granted to the token being exchanged, unless [own_access_token_exchange_targets_restricted] is disabled, which is
discouraged. The exchange of an own refresh token may only request the audiences and resources the refresh token was
granted.

An own-token exchange is not subject to the [impersonation](#impersonation-and-delegation) and [consent](#consent)
checks, as the user already consented to the client for those scopes.

### Cross-Client Exchange

A cross-client exchange requires all of the following:

1. The client the token was issued to lists the requesting client in its [subject_token_clients_supported] option. That
   client doesn't perform the exchange, so it doesn't need the token exchange grant type and may be a [public] client.
2. The audience of the token includes the requesting client. Each client referenced by
   [subject_token_clients_supported] must therefore be one the owning client can be granted by its [audience] or
   [resource] options, matched with its [audience_strategy] and [resource_strategy]. The token must also actually be
   issued for that audience: with the default [requested_audience_mode] of `explicit` the application has to request it
   when the token is issued.
3. The [consent_mode] of the requesting client permits it, see [Consent](#consent).
4. Either an `actor_token` is presented, or the requesting client has [impersonation_allowed] enabled, see
   [Impersonation and Delegation](#impersonation-and-delegation).

The configuration requirements are enforced at configuration load, so a misconfiguration prevents Authelia from
starting rather than failing at the token endpoint.

Refresh tokens and ID Tokens can only be exchanged by the client they were issued to. A token obtained with the client
credentials grant can likewise only be exchanged by the client it was issued to, which requires
[own_access_token_exchange_allowed]; a cross-client exchange of such a token is rejected with `invalid_grant`.

#### Cross-Client Example

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'app'
        public: true
        audience:
          - 'app-b'
          - 'app-c'
        grant_types:
          - 'authorization_code'
        subject_token_clients_supported:
          - 'app-b'
          - client_id: 'app-c'
            requested_token_types:
              - 'urn:ietf:params:oauth:token-type:access_token'
      - client_id: 'app-b'
        consent_mode: 'implicit'
        impersonation_allowed: true
        grant_types:
          - 'urn:ietf:params:oauth:grant-type:token-exchange'
      - client_id: 'app-c'
        consent_mode: 'implicit'
        impersonation_allowed: true
        grant_types:
          - 'urn:ietf:params:oauth:grant-type:token-exchange'
```

In the above example, `app-b` may exchange tokens issued to the `app` client for any token type it's otherwise
permitted to request, and `app-c` may exchange tokens issued to the `app` client but only for an access token. The
`app` client lists both clients in its [audience] so the tokens issued to it can include them.

## Impersonation and Delegation

Without an `actor_token` an exchange is impersonation, and with an `actor_token` it is delegation. Both are described
in [RFC8693 Section 1.1](https://datatracker.ietf.org/doc/html/rfc8693#section-1.1).

### Impersonation

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Impersonation gives the client all of the rights of the subject at every resource server that trusts the issued token,
and the issued token does not identify the client as the actor.
{{< /callout >}}

A cross-client exchange without an `actor_token` requires the requesting client to have [impersonation_allowed]
enabled, otherwise it is rejected with `invalid_request` and the client must use delegation. An own-token exchange is
exempt from this requirement.

### Delegation

With an `actor_token` the issued token carries the `act` claim identifying the actor. The maximum depth of nested
`act` claims is configured by the provider [max_actor_chain_depth] option.

The token types a client may present as the `actor_token` are restricted by [actor_token_types_supported]. A Transaction
Token is never accepted as an `actor_token`. An ID Token is accepted as the `actor_token` whenever
[actor_token_types_supported] permits it; [own_id_token_exchange_allowed] does not apply to the `actor_token`.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
An empty [actor_token_types_supported](../../configuration/identity-providers/openid-connect/clients.md#actor_token_types_supported) list is **unrestricted**, not disabled. Unlike [subject_token_types_supported](../../configuration/identity-providers/openid-connect/clients.md#subject_token_types_supported) and
[request_token_types_supported](../../configuration/identity-providers/openid-connect/clients.md#request_token_types_supported) it is not expanded to an explicit default, so leaving it empty permits every token type
enabled by the provider [token_types](../../configuration/identity-providers/openid-connect/provider.md#token_types) option, other than the Transaction Token type, to be presented as an
`actor_token`. Configure it explicitly to restrict which token types the client may present. With an empty list the
delegation itself is still gated by the `may_act` check and the allow list of the client the subject token was issued
to.
{{< /callout >}}

Tokens issued to another client may only be presented as the `actor_token` when that client lists the requesting client
in its [actor_token_clients_supported] option. This list is independent of [subject_token_clients_supported]: a client
being permitted to present another client's tokens as a `subject_token` does not permit it to present them as an
`actor_token`.

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'agent'
        audience:
          - 'api'
        grant_types:
          - 'client_credentials'
        actor_token_clients_supported:
          - 'api'
      - client_id: 'api'
        grant_types:
          - 'urn:ietf:params:oauth:grant-type:token-exchange'
```

### May Act

The [RFC8693 Section 4.4](https://datatracker.ietf.org/doc/html/rfc8693#section-4.4) `may_act` claim on the subject
token is what authorizes a specific actor to act on behalf of a specific subject. By default delegation requires the
subject token to carry a `may_act` claim naming the actor. The comparison is an exact match of the configured claim
members against the claims of the `actor_token`, so a configured `subject` must be the `sub` claim of the actor token as
Authelia issued it (i.e. the opaque subject identifier of the actor, not a username).

Authelia only issues the `may_act` claim on tokens issued to clients which configure the [token_exchange_may_act]
option. See [Static May Act](#static-may-act).

#### Delegation Without May Act

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Enabling [actor_token_without_may_act_allowed](../../configuration/identity-providers/openid-connect/clients.md#actor_token_without_may_act_allowed) disables an [RFC8693](https://datatracker.ietf.org/doc/html/rfc8693) Section 4.4 safety check. It should only be
enabled when an out-of-band mechanism authorizes the actor to act on behalf of the subject.
{{< /callout >}}

A subject token which does not carry a `may_act` claim can only be used in a delegation flow when the requesting client
has [actor_token_without_may_act_allowed] enabled. Without it every exchange presenting an `actor_token` for such a
subject token is rejected with `invalid_request`.

When this option is the mechanism which permits delegation it rests entirely on:

1. The [subject_token_clients_supported] allow list of the client the subject token was issued to, which authorizes the
   exchange at the client level only.
2. Any out-of-band authorization the operator arranges themselves.

Neither of those establishes that a _specific_ actor is permitted to act on behalf of a _specific_ subject, which is
precisely what the `may_act` claim exists to express. Enable this option only when you have independently established
that authorization; any client permitted to exchange a subject token can otherwise present itself as the actor for
every subject whose token it can obtain. Prefer [token_exchange_may_act].

Enabling [actor_token_without_may_act_allowed] while [actor_token_types_supported] is empty is a configuration error,
because that combination would permit every supported token type to be presented as an `actor_token` with the
`may_act` check disabled.

### Static May Act

Configuring [token_exchange_may_act] on a client issues a `may_act` claim for a single actor on every user token issued
to that client, including its ID Tokens. Only one actor can be configured as the `may_act` claim is a single JSON
object.

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'app'
        token_exchange_may_act:
          client_id: 'agent'
```

The consequences of enabling this option are:

- The token can only be exchanged when a matching `actor_token` is presented. This includes an own-token exchange, and
  [impersonation_allowed] cannot override it.
- The claim is issued on tokens obtained by the authorization code, implicit, hybrid, and device code flows. It is never
  issued on tokens from the client credentials grant.
- The claim is carried forward unchanged when a refresh token is used, so changing the option only affects
  authorizations granted afterwards; existing grants keep the claim they were issued.
- The claim is not copied into exchanged tokens, which carry the `act` claim instead.

## Consent

A cross-client exchange is evaluated against the [consent_mode] of the client performing the exchange. An own-token
exchange skips this check as the user already consented to the client for those scopes.

|   consent_mode   |                                                                                           Behavior                                                                                           |
| :--------------: | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------: |
|    `implicit`    |                                         The [subject_token_clients_supported] entry of the client which owns the token is the administrator consent.                                         |
| `pre-configured` | Additionally requires a live pre-configured consent for the requesting client and the subject covering every requested scope, audience, and resource, otherwise `invalid_grant` is returned. |
|    `explicit`    |                                                Rejected with `invalid_grant` as explicit consent cannot be obtained during a token exchange.                                                 |

The `auto` mode, which is the default, is resolved when the configuration is loaded: it resolves to `explicit` unless
[pre_configured_consent_duration] is set, in which case it resolves to `pre-configured`. A cross-client exchange is
therefore denied by default until the [consent_mode] of the client performing the exchange is configured.

## Authorization Policy

The [authorization_policy] of the client performing the exchange is evaluated against the user the `subject_token`
belongs to, for both own-token and cross-client exchange. It is never evaluated against the actor, as the `may_act`
claim is the mechanism which authorizes an actor. An exchange is rejected with `invalid_grant` if the policy denies the
user, or if the authentication level of the subject token is lower than the level the policy requires. The IP address
used for network rules is that of the exchange request. Exchanges of client credentials tokens have no user and skip
this check.

## Refresh Tokens

A client with [token_exchange_refresh_token_allowed] enabled may be issued a refresh token by an exchange. A refresh
token is only ever issued when the `subject_token` is a refresh token issued to this client, and in one of two ways:

1. Explicitly, when the request sets `requested_token_type` to `urn:ietf:params:oauth:token-type:refresh_token`. The
   refresh token is returned in the `access_token` parameter of the response with a `token_type` of `N_A`, and the type
   must be listed in [request_token_types_supported]. If the option is not enabled such a request is rejected.
2. Implicitly, alongside the access token issued by an exchange requesting an access token. The refresh token is
   returned in the `refresh_token` parameter of the response. If the option is not enabled the access token is still
   issued, just without a refresh token.

Either way issuing a refresh token also requires:

- The `refresh_token` value in the [grant_types] of the client. The existing validation which warns when a client with
  the `refresh_token` grant type lacks the `offline_access` scope or the related response type requirements applies in
  the same way as any other client that is issued refresh tokens.
- A refresh token as the `subject_token`, which requires [own_refresh_token_exchange_allowed].
- The `offline_access` (or `offline`) scope granted to the exchange, so it must be included in the `scope` parameter of
  the request. When the scope is not granted the explicit request is rejected with `invalid_scope` and the implicit
  refresh token is not issued.

Issuing a refresh token by exchange rotates the `subject_token` in the same way as the refresh token grant, so the
refresh token presented as the `subject_token` can no longer be used, and the access token issued alongside it is
revoked, unless rotation is disabled by [disable_refresh_token_rotation]. The client must keep the newly issued refresh
token and discard the one it presented. An issued refresh token never outlives the `subject_token`.

## The AI Agent Pattern

An AI client which acts on behalf of a user should hold its own tokens and obtain narrower tokens as required. See the
[AI Agents](ai-agents.md) guide for the other ways to give an agent access and how to stop it. The recommended approaches
are:

1. Exchange the refresh token issued to the client itself. This requires [own_refresh_token_exchange_allowed], the
   `refresh_token` grant type, and the `urn:ietf:params:oauth:token-type:refresh_token` type in
   [subject_token_types_supported] (which is a default).
2. Enable [own_access_token_exchange_allowed] to exchange the access token already issued to the client. The targets
   remain restricted to those already granted unless [own_access_token_exchange_targets_restricted] is disabled.

To also have the exchange issue a new refresh token see [Refresh Tokens](#refresh-tokens).

### AI Agent Example

This example uses the first approach. The agent may be granted access to two APIs, and exchanges its refresh token for an
access token which can only be used with one of them:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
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
          - 'https://files.{{< sitevar name="domain" nojs="example.com" >}}'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
          - 'urn:ietf:params:oauth:grant-type:token-exchange'
        own_refresh_token_exchange_allowed: true
```

The agent first sends the user through the Authorization Code Flow. The request must include the `offline_access` scope to
obtain a refresh token, and the `audience` parameter with every API the agent may later need, as an exchange can't add an
audience the user didn't grant:

```text
GET /api/oidc/authorization
    ?response_type=code
    &client_id=agent
    &redirect_uri=https://agent.example.com/callback
    &scope=openid offline_access
    &audience=https://api.example.com https://files.example.com
    &state=<random value>
    &code_challenge=<PKCE challenge>
    &code_challenge_method=S256
```

When the agent needs to call one of the APIs, it exchanges the refresh token for an access token for only that API:

```text
POST /api/oidc/token HTTP/1.1
Authorization: Basic <base64 of agent:<client secret>>
Content-Type: application/x-www-form-urlencoded

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
&subject_token=<refresh token>
&subject_token_type=urn:ietf:params:oauth:token-type:refresh_token
&requested_token_type=urn:ietf:params:oauth:token-type:access_token
&audience=https://api.example.com
```

The new access token is in the `access_token` parameter of the response. It has no scopes unless the exchange request
includes them in the `scope` parameter, so add it if the API checks scopes. The refresh token isn't replaced unless
[token_exchange_refresh_token_allowed] is enabled, so the agent can exchange it again for each API it needs. The values in
these requests are shown without URL encoding so they're easier to read.

## Transaction Tokens

Authelia can issue Transaction Tokens as per the [Transaction Tokens] draft. These are short lived tokens which
represent a single call chain within a trust domain. They are enabled by adding the
`urn:ietf:params:oauth:token-type:txn_token` value to the provider [token_types] option and configuring the provider
[transaction_tokens] section, in particular its [trust_domain], which is the `aud` claim of every Transaction Token.

### Issuance

A client which lists `urn:ietf:params:oauth:token-type:txn_token` in [request_token_types_supported] may request
Transaction Tokens, and must include the [trust_domain] in its [audience]. The request must:

- Send `requested_token_type` explicitly as `urn:ietf:params:oauth:token-type:txn_token`.
- Send `audience` as exactly the [trust_domain].

The initial issuance from a token which was issued to another client requires [impersonation_allowed] (or an
`actor_token`).

The `sub` of an initially issued Transaction Token is the pairwise subject of the requesting client (i.e. it is derived
for the sector of the requesting client), so the clients representing the workloads of one trust domain should share a
[sector_identifier_uri].

The scopes of a Transaction Token are limited to those of its `subject_token`. An ID Token carries no scopes, so a
Transaction Token issued for an ID Token, which requires [own_id_token_exchange_allowed], is limited to the scopes of
the most recent consent the user granted the client. The request is rejected when no such consent exists, for example
once it has been removed by the cleanup of stale consent sessions.

When [copy_request_parameters] is enabled the `request_context` and `request_details` parameters of the request are
copied into the `rctx` and `tctx` claims of the Transaction Token. Only enable it when every workload permitted to
request Transaction Tokens is trusted for the values it sends, as downstream workloads rely on them.

### Replacement

A Transaction Token is never accepted as an `actor_token`, and is only accepted as a `subject_token` for a client which
enables [token_exchange_txn_token_replacement], which requires the provider [replacement] option to be enabled. Such a
client lists the Transaction Token type in both [subject_token_types_supported] and [request_token_types_supported], as
a replaced Transaction Token can only be exchanged for a Transaction Token. An `actor_token` must not be presented with
a replacement.

A replacement keeps the `sub` of the presented Transaction Token rather than deriving the pairwise subject of the
replacing client, and the chain of replacements is limited by the provider [max_chain_length] option.

A replaced Transaction Token carries no authentication methods references, so a replacement is always evaluated as a
single factor authentication. The [authorization_policy] of a client which enables replacement must therefore not
require `two_factor` for the users it replaces Transaction Tokens for, and its [consent_mode] must be `implicit` or
`pre-configured`, otherwise the configuration is rejected at startup. A warning is logged at startup when replacement
is enabled and the default level of the client's authorization policy is `two_factor`; the rules of a custom policy
are not evaluated for this warning.

## Errors

- A denial because the owner of the token does not permit the exchange, or because a required `may_act` claim is
  missing, is returned as `invalid_request` rather than `invalid_grant`.
- With the pairwise subject identifier type the `sub` of an exchanged token is re-derived for the
  [sector_identifier_uri] of the requesting client. The `sub` of the `act` claim is the actor's identifier as it was
  issued, which may belong to another sector.
- See the [UserInfo endpoint behavior](openid-connect-1.0-claims.md#userinfo-endpoint-behavior) for the behavior when
  the user of a session cannot be resolved.

## Audit Log

Every token exchange request from a client which authenticated successfully is logged. A successful exchange is logged
at the `info` level with the message `Token Exchange completed`, and an exchange denied by the provider or by Authelia
is logged at the `warn` level with the message `Token Exchange denied` including the error and hint. Requests which fail
client authentication do not produce an entry.

The following fields are included when available: `oauth2_access_request_id`, `client_id`, `subject`, `username`,
`subject_token_type`, `subject_token_client_id`, `actor_token_type`, `actor`, `impersonation`, `requested_token_type`,
`issued_token_type`, `granted_scope`, `granted_audience`, `granted_resource`, and `remote_ip`. The values of tokens are
never logged. The `impersonation` field is `true` only for a cross-client exchange without an `actor_token`; it is
`false` for delegation and for every own-token exchange.

[RFC8693: OAuth 2.0 Token Exchange]: https://datatracker.ietf.org/doc/html/rfc8693
[RFC8693]: https://datatracker.ietf.org/doc/html/rfc8693
[Transaction Tokens]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-transaction-tokens-11
[token_types]: ../../configuration/identity-providers/openid-connect/provider.md#token_types
[default_requested_token_type]: ../../configuration/identity-providers/openid-connect/provider.md#default_requested_token_type
[max_actor_chain_depth]: ../../configuration/identity-providers/openid-connect/provider.md#max_actor_chain_depth
[transaction_tokens]: ../../configuration/identity-providers/openid-connect/provider.md#transaction_tokens
[trust_domain]: ../../configuration/identity-providers/openid-connect/provider.md#trust_domain
[copy_request_parameters]: ../../configuration/identity-providers/openid-connect/provider.md#copy_request_parameters
[replacement]: ../../configuration/identity-providers/openid-connect/provider.md#replacement
[max_chain_length]: ../../configuration/identity-providers/openid-connect/provider.md#max_chain_length
[public]: ../../configuration/identity-providers/openid-connect/clients.md#public
[audience]: ../../configuration/identity-providers/openid-connect/clients.md#audience
[resource]: ../../configuration/identity-providers/openid-connect/clients.md#resource
[audience_strategy]: ../../configuration/identity-providers/openid-connect/clients.md#audience_strategy
[resource_strategy]: ../../configuration/identity-providers/openid-connect/clients.md#resource_strategy
[requested_audience_mode]: ../../configuration/identity-providers/openid-connect/clients.md#requested_audience_mode
[grant_types]: ../../configuration/identity-providers/openid-connect/clients.md#grant_types
[consent_mode]: ../../configuration/identity-providers/openid-connect/clients.md#consent_mode
[pre_configured_consent_duration]: ../../configuration/identity-providers/openid-connect/clients.md#pre_configured_consent_duration
[authorization_policy]: ../../configuration/identity-providers/openid-connect/clients.md#authorization_policy
[sector_identifier_uri]: ../../configuration/identity-providers/openid-connect/clients.md#sector_identifier_uri
[disable_refresh_token_rotation]: ../../configuration/identity-providers/openid-connect/clients.md#disable_refresh_token_rotation
[subject_token_types_supported]: ../../configuration/identity-providers/openid-connect/clients.md#subject_token_types_supported
[subject_token_issuers_supported]: ../../configuration/identity-providers/openid-connect/clients.md#subject_token_issuers_supported
[actor_token_types_supported]: ../../configuration/identity-providers/openid-connect/clients.md#actor_token_types_supported
[actor_token_issuers_supported]: ../../configuration/identity-providers/openid-connect/clients.md#actor_token_issuers_supported
[actor_token_without_may_act_allowed]: ../../configuration/identity-providers/openid-connect/clients.md#actor_token_without_may_act_allowed
[request_token_types_supported]: ../../configuration/identity-providers/openid-connect/clients.md#request_token_types_supported
[subject_token_clients_supported]: ../../configuration/identity-providers/openid-connect/clients.md#subject_token_clients_supported
[actor_token_clients_supported]: ../../configuration/identity-providers/openid-connect/clients.md#actor_token_clients_supported
[token_exchange_refresh_token_allowed]: ../../configuration/identity-providers/openid-connect/clients.md#token_exchange_refresh_token_allowed
[token_exchange_txn_token_replacement]: ../../configuration/identity-providers/openid-connect/clients.md#token_exchange_txn_token_replacement
[own_access_token_exchange_allowed]: ../../configuration/identity-providers/openid-connect/clients.md#own_access_token_exchange_allowed
[own_access_token_exchange_targets_restricted]: ../../configuration/identity-providers/openid-connect/clients.md#own_access_token_exchange_targets_restricted
[own_refresh_token_exchange_allowed]: ../../configuration/identity-providers/openid-connect/clients.md#own_refresh_token_exchange_allowed
[own_id_token_exchange_allowed]: ../../configuration/identity-providers/openid-connect/clients.md#own_id_token_exchange_allowed
[impersonation_allowed]: ../../configuration/identity-providers/openid-connect/clients.md#impersonation_allowed
[token_exchange_may_act]: ../../configuration/identity-providers/openid-connect/clients.md#token_exchange_may_act
