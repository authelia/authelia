---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Coder"
description: "A guide on integrating Coder with the Authelia OpenID Connect 1.0 Provider including example configurations and an overview of available options for SSO."
summary: ""
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Developer tools'
  popular: false
  flows: ['Authorization Code', 'Refresh Token']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Coder'
      version: 'v2.24.2'
      url: 'https://github.com/coder/coder/releases/tag/v2.24.2'
logo: ~
aliases: []
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Coder | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Coder with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://coder.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `coder`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Coder] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'coder'
        client_name: 'Coder'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://coder.{{< sitevar name="domain" nojs="example.com" >}}/api/v2/users/oidc/callback'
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
        token_endpoint_auth_method: 'client_secret_post'
```

### Application

To configure [Coder] there is one method, using [Environment Variables](#environment-variables).

#### Environment Variables

To configure [Coder] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

##### Standard

```shell {title=".env"}
CODER_OIDC_ISSUER_URL=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
CODER_OIDC_EMAIL_DOMAIN={{< sitevar name="domain" nojs="example.com" >}}
CODER_OIDC_CLIENT_ID=coder
CODER_OIDC_CLIENT_SECRET=insecure_secret
CODER_OIDC_SCOPES=openid,profile,email,offline_access
CODER_OIDC_EMAIL_FIELD=email
CODER_OIDC_IGNORE_EMAIL_VERIFIED=false
CODER_OIDC_USERNAME_FIELD=preferred_username
CODER_OIDC_SIGN_IN_TEXT=Sign in with Authelia
CODER_OIDC_ICON_URL=https://www.authelia.com/images/branding/logo-cropped.png
CODER_DISABLE_PASSWORD_AUTH=false
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  coder:
    environment:
      CODER_OIDC_ISSUER_URL: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      CODER_OIDC_EMAIL_DOMAIN: '{{< sitevar name="domain" nojs="example.com" >}}'
      CODER_OIDC_CLIENT_ID: 'coder'
      CODER_OIDC_CLIENT_SECRET: 'insecure_secret'
      CODER_OIDC_SCOPES: 'openid,profile,email,offline_access'
      CODER_OIDC_EMAIL_FIELD: 'email'
      CODER_OIDC_IGNORE_EMAIL_VERIFIED: 'false'
      CODER_OIDC_USERNAME_FIELD: 'preferred_username'
      CODER_OIDC_SIGN_IN_TEXT: 'Sign in with Authelia'
      CODER_OIDC_ICON_URL: 'https://www.authelia.com/images/branding/logo-cropped.png'
      CODER_DISABLE_PASSWORD_AUTH: 'false'
```

## See Also

- [Coder OIDC Authentication Documentation](https://coder.com/docs/admin/users/oidc-auth)

[Coder]: https://coder.com/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
