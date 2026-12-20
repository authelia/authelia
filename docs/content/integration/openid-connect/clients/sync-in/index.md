---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Sync-in"
description: "A guide on integrating Sync-in with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and available options."
summary: ""
date: 2026-11-12T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Files and storage'
  popular: false
  flows: ['Authorization Code', 'PKCE']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Sync-in'
      version: 'v2.6.3'
      url: 'https://github.com/Sync-in/server/releases/tag/v2.6.3'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Sync-in | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Sync-in with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://sync-in.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://sync-in.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/oidc/callback`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `sync-in`
- **Client Secret:** `insecure_secret`
- **Groups:** the `sync-in-admins` group exists and members of this group are expected to be administrators in
  [Sync-in].

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Sync-in] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'sync-in'
        client_name: 'Sync-in'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://sync-in.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/oidc/callback'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'groups'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [Sync-in] there is one method, using the [Configuration File](#configuration-file).

#### Configuration File

To configure [Sync-in] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration:

```yaml {title="environment.yaml"}
auth:
  provider: 'oidc'
  oidc:
    issuerUrl: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
    clientId: 'sync-in'
    clientSecret: 'insecure_secret'
    redirectUri: 'https://sync-in.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/oidc/callback'
    options:
      autoCreateUser: true
      adminRoleOrGroup: 'sync-in-admins'
      buttonText: 'Authelia'
    security:
      scope: 'openid email profile groups'
      supportPKCE: true
      tokenEndpointAuthMethod: 'client_secret_basic'
      tokenSigningAlg: 'RS256'
```

## See Also

- [Sync-in OpenID Connect Documentation](https://github.com/Sync-in/server/blob/main/backend/src/authentication/providers/oidc/oidc.md)
- [Sync-in Example Configuration](https://github.com/Sync-in/server/blob/main/environment/environment.dist.yaml)

[Sync-in]: https://sync-in.com/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
