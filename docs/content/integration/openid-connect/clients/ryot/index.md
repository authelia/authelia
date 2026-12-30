---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Ryot (Roll Your Own Tracker)"
description: "A guide on integrating Ryot with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2025-07-26T19:41:59+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Media'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Ryot (Roll Your Own Tracker)'
      version: 'v8.9.0'
      url: 'https://github.com/IgnisDa/ryot/releases/tag/v8.9.0'
logo: ~
aliases:
  - '/integration/openid-connect/ryot/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Ryot (Roll Your Own Tracker) | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Ryot (Roll Your Own Tracker) with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://ryot.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://ryot.{{< sitevar name="domain" nojs="example.com" >}}/api/auth`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `ryot`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Ryot] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'ryot'
        client_name: 'Ryot'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        require_pkce: false
        pkce_challenge_method: ''
        authorization_policy: 'two_factor'
        redirect_uris:
          - 'https://ryot.{{< sitevar name="domain" nojs="example.com" >}}/api/auth'
        scopes:
          - 'openid'
          - 'email'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

#### Configuration Escape Hatch

{{% oidc-escape-hatch-claims-hydration client_id="ryot" claims="email" %}}

### Application

To configure [Ryot] there are two methods, using the [Configuration File](#configuration-file) or using the
[Environment Variables](#environment-variables).

#### Configuration File

To configure [Ryot] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration:

```yaml {title="config.yaml"}
frontend:
  url: 'https://ryot.{{< sitevar name="domain" nojs="example.com" >}}'
  oidc_button_label: 'Use Authelia'
server:
  oidc:
    client_id: 'ryot'
    client_secret: 'insecure_secret'
    issuer_url: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
```

#### Environment Variables

To configure [Ryot] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment
variables:

##### Standard

```shell {title=".env"}
FRONTEND_URL=https://ryot.{{< sitevar name="domain" nojs="example.com" >}}
SERVER_OIDC_CLIENT_ID=ryot
SERVER_OIDC_CLIENT_SECRET=insecure_secret
SERVER_OIDC_ISSUER_URL=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
FRONTEND_OIDC_BUTTON_LABEL=Use Authelia
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  ryot:
    environment:
      FRONTEND_URL: 'https://ryot.{{< sitevar name="domain" nojs="example.com" >}}'
      SERVER_OIDC_CLIENT_ID: 'ryot'
      SERVER_OIDC_CLIENT_SECRET: 'insecure_secret'
      SERVER_OIDC_ISSUER_URL: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      FRONTEND_OIDC_BUTTON_LABEL: 'Use Authelia'
```

## See Also

- [Ryot Authentication Guide Documentation](https://docs.ryot.io/guides/authentication.html)

[Ryot]: https://ryot.io/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
