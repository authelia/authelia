---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "ROM Manager (RomM)"
description: "A guide on integrating ROM Manager with the Authelia OpenID Connect 1.0 Provider including configuration examples, tested versions, and available option info."
summary: ""
date: 2025-06-01T12:55:40+00:00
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
      version: 'v4.38.17'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.38.17'
    - name: 'ROM Manager (RomM)'
      version: 'v3.9.0'
      url: 'https://github.com/rommapp/romm/releases/tag/3.9.0'
logo: ~
aliases:
  - '/integration/openid-connect/romm/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "ROM Manager (RomM) | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring ROM Manager (RomM) with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://romm.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `romm`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [ROM Manager] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'romm'
        client_name: 'ROM Manager'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://romm.{{< sitevar name="domain" nojs="example.com" >}}/api/oauth/openid'
        scopes:
          - 'openid'
          - 'profile'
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

{{% oidc-escape-hatch-claims-hydration client_id="romm" claims="email,email_verified,alt_emails,preferred_username,name" %}}

### Application

To configure [ROM Manager] there is one method, using the [Environment Variables](#environment-variables).

#### Environment Variables

To configure [ROM Manager] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration:

##### Standard

```shell {title=".env"}
OIDC_ENABLED=true
OIDC_PROVIDER=authelia
OIDC_CLIENT_ID=romm
OIDC_CLIENT_SECRET=insecure_secret
OIDC_REDIRECT_URI=https://romm.{{< sitevar name="domain" nojs="example.com" >}}/api/oauth/openid
OIDC_SERVER_APPLICATION_URL=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  romm:
    environment:
      OIDC_ENABLED: 'true'
      OIDC_PROVIDER: 'authelia'
      OIDC_CLIENT_ID: 'romm'
      OIDC_CLIENT_SECRET: 'insecure_secret'
      OIDC_REDIRECT_URI: 'https://romm.{{< sitevar name="domain" nojs="example.com" >}}/api/oauth/openid'
      OIDC_SERVER_APPLICATION_URL: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
```

## See Also

- [ROM Manager OIDC Setup With Authelia Documentation](https://docs.romm.app/latest/OIDC-Guides/OIDC-Setup-With-Authelia/)

[ROM Manager]: https://romm.app/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
