---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "AI Agents"
description: "A guide on giving AI agents access to APIs, applications behind your proxy, and MCP servers with Authelia, and on ending that access."
summary: "An introduction into giving AI agents their own limited access with Authelia."
date: 2026-12-28T00:00:00+11:00
draft: false
images: []
weight: 611
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

An AI agent which acts for a user shouldn't be given the user's password or session. With Authelia the agent is a
registered client with its own tokens, the user consents to what it can reach, and its access can be ended without
affecting anything else.

This guide covers registering an agent, giving it access to APIs and to applications behind your proxy, connecting it to
MCP servers, and stopping it.

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Choosing an Approach

First decide who the agent acts as:

|                  |                For a user                 |            As itself            |
| :--------------: | :---------------------------------------: | :-----------------------------: |
|     Example      |    An assistant which reads your files    |   A nightly report or backup    |
|      Grant       | Authorization Code Flow with user consent |       Client Credentials        |
|  Access decided  |     By what the user is allowed to do     | By rules written for the client |
| Works unattended |   Yes, with the `offline_access` scope    |               Yes               |

Prefer acting for a user when there is one, as the agent can then never do more than that user can.

Then decide what the agent needs to reach:

|                   Target                    |                            Use                             |
| :-----------------------------------------: | :--------------------------------------------------------: |
|    An API which accepts OAuth 2.0 tokens    |             [Token Exchange](#access-to-apis)              |
|      An application behind your proxy       | [Bearer tokens](#access-to-applications-behind-your-proxy) |
|                An MCP server                |                    [MCP](#mcp-servers)                     |
| A service with its own authorization server |      An [Identity Assertion JWT Authorization Grant]       |

An agent which needs both APIs and applications behind your proxy must be registered as two clients. A client which is
permitted to use bearer tokens with your proxy can't have any other scope or use Token Exchange, which prevents a token
meant for an API from opening every application.

## Access to APIs

The agent asks the user for access once, and holds a refresh token. Each time it needs an API it exchanges the refresh
token for a short-lived access token which only works with that API. If that access token leaks, only that API is
exposed, and only until the token expires.

See the [AI Agent Example](oauth-2.0-token-exchange.md#ai-agent-example) in the Token Exchange guide for a complete
client configuration and the requests the agent makes.

## Access to Applications Behind Your Proxy

An agent can also use applications protected by Authelia at your proxy, including applications which don't support
OAuth 2.0 themselves. The agent sends its access token in the `Authorization` header, and Authelia applies your existing
[access control] rules to the user who granted it. If the user can't open an application, neither can the agent.

This has to be enabled explicitly. Allow the `Bearer` scheme on the authorization endpoint your proxy uses:

```yaml {title="configuration.yaml"}
server:
  endpoints:
    authz:
      forward-auth:
        implementation: 'ForwardAuth'
        authn_strategies:
          - name: 'HeaderAuthorization'
            schemes:
              - 'Bearer'
          - name: 'CookieSession'
```

Then register the agent, listing only the applications it needs. This example gives the agent access to everything at one
application:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'agent-apps'
        client_name: 'AI Agent (Applications)'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        redirect_uris:
          - 'https://agent.{{< sitevar name="domain" nojs="example.com" >}}/callback'
        scopes:
          - 'offline_access'
          - 'authelia.bearer.authz'
        resource:
          - 'https://notes.{{< sitevar name="domain" nojs="example.com" >}}/'
        resource_strategy: 'prefix'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        response_types:
          - 'code'
        response_modes:
          - 'form_post'
        consent_mode: 'explicit'
        require_pushed_authorization_requests: true
        require_pkce: true
        pkce_challenge_method: 'S256'
        token_endpoint_auth_method: 'client_secret_basic'
```

The agent must request the application with the `resource` parameter, otherwise the token doesn't open anything.

A token granted by a user has the authentication level the user had when they consented. An agent acting as itself is
always treated as `one_factor`, and is matched by a rule with the subject `oauth2:client:<client_id>`. The client has to be
registered first, see the
[Client Credentials example](oauth-2.0-bearer-token-usage.md#confidential-client-example-client-credentials-flow):

```yaml {title="configuration.yaml"}
access_control:
  rules:
    - domain: 'reports.{{< sitevar name="domain" nojs="example.com" >}}'
      policy: 'one_factor'
      subject: 'oauth2:client:report-agent'
```

See the [OAuth 2.0 Bearer Token Usage](oauth-2.0-bearer-token-usage.md) guide for the other proxy implementations, an
example of a client acting as itself, and every restriction which applies to these clients.

## MCP Servers

The [Model Context Protocol] (MCP) lets an agent use tools provided by a server. Its [authorization specification] applies
to MCP servers reached over HTTP, and is built on OAuth 2.0. Authelia can be the authorization server for an MCP server
you run.

### What Works Today

|             What MCP needs              |                       Authelia                       |
| :-------------------------------------: | :--------------------------------------------------: |
|         Authorization Code Flow         |                         Yes                          |
|             PKCE with S256              |                         Yes                          |
|     Authorization server discovery      | Yes, with both OAuth 2.0 and OpenID Connect metadata |
|    Tokens limited to one MCP server     |        Yes, with the [resource] client option        |
|      Clients registered in advance      |                         Yes                          |
|   Clients identified by a URL (CIMD)    |               No, planned for v4.41.0                |
| Clients which register themselves (DCR) |               No, planned for v4.41.0                |

This means that each MCP client has to be registered in the Authelia configuration, and the MCP client must let you enter
a client ID. An MCP client which only supports registering itself can't be used yet.

The MCP specification recommends Client ID Metadata Documents (CIMD), and deprecated Dynamic Client Registration (DCR) in
its `2026-07-28` version. See the [roadmap](../../roadmap/active/openid-connect-1.0-provider.md#beta-9) for the progress of
both.

### What the MCP Server Must Do

Authelia issues the tokens, but the MCP server decides whether to accept them. It must:

1. Publish [Protected Resource Metadata] which lists Authelia in `authorization_servers`. This is how an MCP client finds
   Authelia, and Authelia can't publish it on behalf of the MCP server.
2. Check that the audience of each token is its own URL, and reject every other token.
3. Never pass the token it received on to another service.

An MCP server which can't do this can still be protected by your proxy as described in
[Access to Applications Behind Your Proxy](#access-to-applications-behind-your-proxy). However, an MCP client can't discover
how to sign in this way, so it has to support being given an access token directly.

### MCP Example

This example registers an MCP client which runs on the user's computer, and the MCP server itself so that it can check
tokens using introspection:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'mcp-client'
        client_name: 'MCP Client'
        public: true
        application_type: 'native'
        redirect_uris:
          - 'http://127.0.0.1/callback'
        scopes:
          - 'offline_access'
        resource:
          - 'https://mcp.{{< sitevar name="domain" nojs="example.com" >}}/mcp'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        response_types:
          - 'code'
        require_pkce: true
        pkce_challenge_method: 'S256'
        token_endpoint_auth_method: 'none'
      - client_id: 'mcp-server'
        client_name: 'MCP Server'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        redirect_uris:
          - 'https://mcp.{{< sitevar name="domain" nojs="example.com" >}}/callback'
        introspection_audience:
          - 'https://mcp.{{< sitevar name="domain" nojs="example.com" >}}/mcp'
```

- The [resource] must exactly match the URL the MCP client uses for the MCP server, including the path.
- The redirect URI depends on the MCP client, so check its documentation. As this is a `native` client the port can be
  anything.
- If the MCP server asks for scopes, each of them must be included in the [scopes] of the MCP client.
- The MCP server only sees tokens issued for its own URL as active because of the [introspection_audience] option.

## Protecting Tokens

A normal access token can be used by anyone who has it. Binding tokens to a key which only the agent has means that a
stolen token is no use by itself:

- [DPoP](oauth-2.0-demonstrating-proof-of-possession.md) only needs support in the agent and the API, so it's usually the
  easier choice.
- [Mutual TLS](oauth-2.0-mutual-tls-client-authentication-and-binding.md) suits agents which already have certificates.

## Stopping an Agent

An agent with the `offline_access` scope is meant to keep working while the user is signed out, so **signing out of
Authelia doesn't stop it**. The following table shows what does:

|                   Action                    |                 Stops new tokens                 |               Existing access tokens               |
| :-----------------------------------------: | :----------------------------------------------: | :------------------------------------------------: |
|   The agent revokes any one of its tokens   |                Yes, for that user                |        Revoked, including exchanged tokens         |
|   Remove the client and restart Authelia    |               Yes, for every user                |    No longer accepted at your proxy, see below     |
|       The user [signs out everywhere]       | Yes, for that user and all of their applications |              Usable until they expire              |
|      An administrator deletes the user      | Yes, for that user and all of their applications |                      Revoked                       |
| Deny the user or client in [access control] |                        No                        | Blocked immediately for applications at your proxy |

An API which checks tokens itself, rather than asking Authelia using introspection, doesn't notice a token being revoked
and accepts it until it expires. The default [access token lifespan] is 1 hour, and a shorter [custom lifespan] can be
configured for the client of an agent.

By default an agent which keeps refreshing its tokens can keep its access forever. Configure
[refresh_token_maximum] to require the user to approve the agent again after a period of time.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Revoking any token of an agent ends everything the user granted it in that authorization, not only the token which was
revoked. An agent should let an exchanged token expire when it's finished with it, unless it's finished altogether.
{{< /callout >}}

Users can't currently stop a single agent from their settings. If the agent can't revoke its own token, the user can sign
out everywhere and then sign in again to the applications they want to keep.

## Seeing What an Agent Did

Every Token Exchange is recorded with the client, the user, and the audience it was for. See the
[Audit Log](oauth-2.0-token-exchange.md#audit-log) section of the Token Exchange guide.

## Checklist

- Register a separate client for every agent, so that one can be stopped without affecting the others.
- Only list the APIs and applications the agent needs.
- Leave [consent_mode] as `explicit` so the user always sees what they're granting.
- Bind tokens to a key where the agent supports it.
- Configure [refresh_token_maximum] and short access token lifespans.

[Identity Assertion JWT Authorization Grant]: ../../configuration/identity-providers/openid-connect/clients.md#identity-assertion-jwt-authorization-grant
[Model Context Protocol]: https://modelcontextprotocol.io/
[authorization specification]: https://modelcontextprotocol.io/specification/latest/basic/authorization
[Protected Resource Metadata]: https://datatracker.ietf.org/doc/html/rfc9728
[access control]: ../../configuration/security/access-control.md
[resource]: ../../configuration/identity-providers/openid-connect/clients.md#resource
[scopes]: ../../configuration/identity-providers/openid-connect/clients.md#scopes
[introspection_audience]: ../../configuration/identity-providers/openid-connect/clients.md#introspection_audience
[consent_mode]: ../../configuration/identity-providers/openid-connect/clients.md#consent_mode
[signs out everywhere]: openid-connect-1.0-sessions.md#sign-out-everywhere
[access token lifespan]: ../../configuration/identity-providers/openid-connect/provider.md#access_token
[custom lifespan]: ../../configuration/identity-providers/openid-connect/provider.md#custom
[refresh_token_maximum]: ../../configuration/identity-providers/openid-connect/provider.md#refresh_token_maximum
