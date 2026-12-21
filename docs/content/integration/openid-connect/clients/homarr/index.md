---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Homarr"
description: "A guide on integrating Homarr with the Authelia OpenID Connect 1.0 Provider including example configurations and an overview of available options for SSO."
summary: ""
date: 2024-04-09T15:00:29+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Home and personal'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.18'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.18'
    - name: 'Homarr'
      version: '1.59.0'
      url: 'https://github.com/homarr-labs/homarr/releases/tag/v1.59.0'
logo: ~
aliases:
  - '/integration/openid-connect/homarr/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Homarr | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Homarr with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://homarr.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `homarr`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Homarr] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'homarr'
        client_name: 'Homarr'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://homarr.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/callback/oidc'
        scopes:
          - 'openid'
          - 'profile'
          - 'groups'
          - 'email'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [Homarr] there is one method, using the [Environment Variables](#environment-variables).

#### Environment Variables

To configure [Homarr] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

##### Configuration Escape Hatch

{{% oidc-escape-hatch-claims-hydration example="disable" %}}

```shell {title=".env"}
AUTH_OIDC_FORCE_USERINFO=true
```

##### Standard

```shell {title=".env"}
AUTH_PROVIDERS=oidc
AUTH_OIDC_ISSUER=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
AUTH_OIDC_CLIENT_ID=homarr
AUTH_OIDC_CLIENT_SECRET=insecure_secret
AUTH_OIDC_CLIENT_NAME=Authelia
AUTH_OIDC_SCOPE_OVERWRITE=openid email profile groups
AUTH_OIDC_GROUPS_ATTRIBUTE=groups
AUTH_LOGOUT_REDIRECT_URL=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/logout
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  homarr:
    environment:
      AUTH_PROVIDERS: 'oidc'
      AUTH_OIDC_ISSUER: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      AUTH_OIDC_CLIENT_ID: 'homarr'
      AUTH_OIDC_CLIENT_SECRET: 'insecure_secret'
      AUTH_OIDC_CLIENT_NAME: 'Authelia'
      AUTH_OIDC_SCOPE_OVERWRITE: 'openid email profile groups'
      AUTH_OIDC_GROUPS_ATTRIBUTE: 'groups'
      AUTH_LOGOUT_REDIRECT_URL: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/logout'
```

### Groups

To assign users to Homarr groups, refer to the [Homarr] SSO Documentation on their [permission system](https://homarr.dev/docs/advanced/single-sign-on/#permission-system).

## See Also

- [Homarr SSO Documentation](https://homarr.dev/docs/advanced/single-sign-on/)

[Homarr]: https://homarr.dev
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
