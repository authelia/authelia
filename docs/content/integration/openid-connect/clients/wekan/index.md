---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "WeKan"
description: "A guide on integrating WeKan with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2024-04-13T13:46:05+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Productivity and wikis'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.38.0'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.38.0'
    - name: 'WeKan'
      version: 'v7.42'
      url: 'https://github.com/wekan/wekan/releases/tag/v7.42'
logo: ~
aliases:
  - '/integration/openid-connect/wekan/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "WeKan | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring WeKan with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://wekan.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `wekan`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [WeKan] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'wekan'
        client_name: 'WeKan'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://wekan.{{< sitevar name="domain" nojs="example.com" >}}/_oauth/oidc'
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
        token_endpoint_auth_method: 'client_secret_post'
```

### Application

To configure [WeKan] there is one method, using the [Environment Variables](#environment-variables).

#### Environment Variables

To configure [WeKan] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

##### Standard

```shell {title=".env"}
OAUTH2_ENABLED=true
OAUTH2_LOGIN_STYLE=redirect
OAUTH2_CLIENT_ID=wekan
OAUTH2_SECRET=insecure_secret
OAUTH2_SERVER_URL=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
OAUTH2_AUTH_ENDPOINT=/api/oidc/authorization
OAUTH2_TOKEN_ENDPOINT=/api/oidc/token
OAUTH2_USERINFO_ENDPOINT=/api/oidc/userinfo
OAUTH2_ID_MAP=sub
OAUTH2_USERNAME_MAP=email
OAUTH2_FULLNAME_MAP=name
OAUTH2_EMAIL_MAP=email
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  wekan:
    environment:
      OAUTH2_ENABLED: 'true'
      OAUTH2_LOGIN_STYLE: 'redirect'
      OAUTH2_CLIENT_ID: 'wekan'
      OAUTH2_SECRET: 'insecure_secret'
      OAUTH2_SERVER_URL: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      OAUTH2_AUTH_ENDPOINT: '/api/oidc/authorization'
      OAUTH2_TOKEN_ENDPOINT: '/api/oidc/token'
      OAUTH2_USERINFO_ENDPOINT: '/api/oidc/userinfo'
      OAUTH2_ID_MAP: 'sub'
      OAUTH2_USERNAME_MAP: 'email'
      OAUTH2_FULLNAME_MAP: 'name'
      OAUTH2_EMAIL_MAP: 'email'
```

## See Also

- [WeKan OAuth2 Documentation](https://github.com/wekan/wekan/wiki/OAuth2)

[WeKan]: https://github.com/wekan/wekan
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
