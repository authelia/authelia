---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Leantime"
description: "A guide on integrating Leantime with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2025-06-29T00:59:33+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Productivity and wikis'
  popular: false
  flows: ['Authorization Code', 'PKCE']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Leantime'
      version: 'v3.5.8'
      url: 'https://github.com/Leantime/leantime/releases/tag/v3.5.8'
logo: ~
aliases:
  - '/integration/openid-connect/leantime/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Leantime | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Leantime with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://leantime.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `leantime`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Leantime] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'leantime'
        client_name: 'Leantime'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://leantime.{{< sitevar name="domain" nojs="example.com" >}}/oidc/callback'
        scopes:
          - 'openid'
          - 'groups'
          - 'email'
          - 'profile'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_post'
```

#### Configuration Escape Hatch

{{% oidc-escape-hatch-claims-hydration client_id="leantime" claims="email" %}}

### Application

To configure [leantime] there is one method, using the [Environment Variables](#environment-variables).

#### Environment Variables

To configure [leantime] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment
variables:

##### Standard

```shell {title=".env"}
LEAN_OIDC_ENABLE=true
LEAN_OIDC_CLIENT_ID=leantime
LEAN_OIDC_CLIENT_SECRET=insecure_secret
LEAN_OIDC_PROVIDER_URL=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
LEAN_OIDC_CREATE_USER=true
LEAN_OIDC_DEFAULT_ROLE=20
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  leantime:
    environment:
      LEAN_OIDC_ENABLE: 'true'
      LEAN_OIDC_CLIENT_ID: 'leantime'
      LEAN_OIDC_CLIENT_SECRET: 'insecure_secret'
      LEAN_OIDC_PROVIDER_URL: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      LEAN_OIDC_CREATE_USER: 'true'
      LEAN_OIDC_DEFAULT_ROLE: '20'
```

## See Also

- [Leantime OpenID Connect Documentation](https://docs.leantime.io/installation/configuration?id=openid-conenct-oidc-configuration)

[Leantime]: https://leantime.io/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
