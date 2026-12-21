---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "LibreChat"
description: "A guide on integrating LibreChat with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2024-09-18T18:02:11+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Data and AI'
  popular: false
  flows: ['Authorization Code', 'Refresh Token']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.38.10'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.38.10'
    - name: 'LibreChat'
      version: 'v0.7.5'
      url: 'https://www.librechat.ai/changelog/v0.7.5'
logo: ~
aliases:
  - '/integration/openid-connect/librechat/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "LibreChat | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring LibreChat with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://librechat.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Application Session Secret:** `insecure_session_secret`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `librechat`
- **Client Secret:** `insecure_secret`

</div>

_**Note:** The application session secret should be randomly generated in a similar fashion to the client secret, but should
not be the same value as the client secret. Users should refer to LibreChat support for more information._

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [LibreChat] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'librechat'
        client_name: 'LibreChat'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://librechat.{{< sitevar name="domain" nojs="example.com" >}}/oauth/openid/callback'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'offline_access'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [LibreChat] there is one method, using [Environment Variables](#environment-variables).

#### Environment Variables

To configure [LibreChat] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

##### Standard

```shell {title=".env"}
ALLOW_SOCIAL_LOGIN=true
OPENID_BUTTON_LABEL=Log in with Authelia
OPENID_ISSUER=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration
OPENID_CLIENT_ID=librechat
OPENID_CLIENT_SECRET=insecure_secret
OPENID_SESSION_SECRET=insecure_session_secret
OPENID_CALLBACK_URL=/oauth/openid/callback
OPENID_SCOPE=openid profile email offline_access
OPENID_IMAGE_URL=https://www.authelia.com/images/branding/logo-cropped.png
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  librechat:
    environment:
      ALLOW_SOCIAL_LOGIN: 'true'
      OPENID_BUTTON_LABEL: 'Log in with Authelia'
      OPENID_ISSUER: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration'
      OPENID_CLIENT_ID: 'librechat'
      OPENID_CLIENT_SECRET: 'insecure_secret'
      OPENID_SESSION_SECRET: 'insecure_session_secret'
      OPENID_CALLBACK_URL: '/oauth/openid/callback'
      OPENID_SCOPE: 'openid profile email offline_access'
      OPENID_IMAGE_URL: 'https://www.authelia.com/images/branding/logo-cropped.png'
```

[LibreChat]: https://www.librechat.ai/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
