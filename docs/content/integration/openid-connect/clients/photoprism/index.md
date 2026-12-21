---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "PhotoPrism"
description: "A guide on integrating PhotoPrism with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2024-10-09T07:24:14+11:00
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
      version: 'v4.38.16'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.38.16'
    - name: 'PhotoPrism'
      version: 'v240915'
      url: 'https://github.com/photoprism/photoprism/releases/tag/240915-e1280b2fb'
logo: ~
aliases:
  - '/integration/openid-connect/photoprism/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "PhotoPrism | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring PhotoPrism with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://photoprism.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `photoprism`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [PhotoPrism] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'photoprism'
        client_name: 'photoprism'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://photoprism.{{< sitevar name="domain" nojs="example.com" >}}/api/v1/oidc/redirect'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'address'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [PhotoPrism] there is one method, using the [Environment Variables](#environment-variables).

#### Environment Variables

To configure [PhotoPrism] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

##### Standard

```shell {title=".env"}
PHOTOPRISM_OIDC_URI=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
PHOTOPRISM_OIDC_CLIENT=photoprism
PHOTOPRISM_OIDC_SECRET=insecure_secret
PHOTOPRISM_OIDC_PROVIDER=authelia
PHOTOPRISM_OIDC_REGISTER=true
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  photoprism:
    environment:
      PHOTOPRISM_OIDC_URI: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      PHOTOPRISM_OIDC_CLIENT: 'photoprism'
      PHOTOPRISM_OIDC_SECRET: 'insecure_secret'
      PHOTOPRISM_OIDC_PROVIDER: 'authelia'
      PHOTOPRISM_OIDC_REGISTER: 'true'
```

## See Also

- [PhotoPrism Single Sign-On via OpenID Connect](https://docs.photoprism.app/getting-started/advanced/openid-connect/)

[PhotoPrism]: https://photoprism.app/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
