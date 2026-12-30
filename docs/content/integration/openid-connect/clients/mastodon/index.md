---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Mastodon"
description: "A guide on integrating Mastodon with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2026-09-22T19:22:00+03:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Chat and social'
  popular: false
  flows: ['Authorization Code', 'PKCE']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.20'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.20'
    - name: 'Mastodon'
      version: 'v4.6.8'
      url: 'https://github.com/mastodon/mastodon/releases/tag/v4.6.8'
logo: ~
aliases:
  - '/integration/openid-connect/mastodon/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Mastodon | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Mastodon with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://mastodon.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `mastodon`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Mastodon] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'mastodon'
        client_name: 'Mastodon'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://mastodon.{{< sitevar name="domain" nojs="example.com" >}}/auth/auth/openid_connect/callback'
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

### Application

To configure [Mastodon] there is one method, using [Environment Variables](#environment-variables).

#### Environment Variables

To configure [Mastodon] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

##### Standard

```shell {title=".env"}
OIDC_ENABLED=true
OIDC_DISPLAY_NAME=Authelia
OIDC_DISCOVERY=true
OIDC_USE_PKCE=true
OIDC_ISSUER=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
OIDC_SCOPE=openid,profile,email
OIDC_UID_FIELD=preferred_username
OIDC_CLIENT_ID=mastodon
OIDC_CLIENT_SECRET=insecure_secret
OIDC_REDIRECT_URI=https://mastodon.{{< sitevar name="domain" nojs="example.com" >}}/auth/auth/openid_connect/callback
OIDC_IDP_LOGOUT_REDIRECT_URI=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/logout
OIDC_SECURITY_ASSUME_EMAIL_IS_VERIFIED=true
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  mastodon:
    environment:
      OIDC_ENABLED: 'true'
      OIDC_DISPLAY_NAME: 'Authelia'
      OIDC_DISCOVERY: 'true'
      OIDC_USE_PKCE: 'true'
      OIDC_ISSUER: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      OIDC_SCOPE: 'openid,profile,email'
      OIDC_UID_FIELD: 'preferred_username'
      OIDC_CLIENT_ID: 'mastodon'
      OIDC_CLIENT_SECRET: 'insecure_secret'
      OIDC_REDIRECT_URI: 'https://mastodon.{{< sitevar name="domain" nojs="example.com" >}}/auth/auth/openid_connect/callback'
      OIDC_IDP_LOGOUT_REDIRECT_URI: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/logout'
      OIDC_SECURITY_ASSUME_EMAIL_IS_VERIFIED: 'true'
```

## See Also

- [OmniAuth OpenID Connect 1.0 Docs](https://github.com/omniauth/omniauth_openid_connect)

[Mastodon]: https://joinmastodon.org/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
