---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenMetadata"
description: "A guide on integrating OpenMetadata with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and available options."
summary: ""
date: 2026-11-12T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Data and AI'
  popular: false
  flows: ['Authorization Code', 'PKCE', 'Refresh Token']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'OpenMetadata'
      version: 'v2.0.7'
      url: 'https://github.com/open-metadata/OpenMetadata/releases/tag/2.0.7-release'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "OpenMetadata | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring OpenMetadata with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/callback`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `openmetadata`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [OpenMetadata] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'openmetadata'
        client_name: 'OpenMetadata'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/callback'
        scopes:
          - 'openid'
          - 'offline_access'
          - 'profile'
          - 'email'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
          - 'refresh_token'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_post'
```

#### Configuration Escape Hatch

{{% oidc-escape-hatch-claims-hydration client_id="openmetadata" claims="email,preferred_username,name" %}}

### Application

To configure [OpenMetadata] there is one method, using [Environment Variables](#environment-variables).

#### Environment Variables

To configure [OpenMetadata] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment
variables:

##### Standard

```shell {title=".env"}
AUTHORIZER_CLASS_NAME=org.openmetadata.service.security.DefaultAuthorizer
AUTHORIZER_REQUEST_FILTER=org.openmetadata.service.security.JwtFilter
AUTHORIZER_ADMIN_PRINCIPALS=[admin]
AUTHORIZER_PRINCIPAL_DOMAIN={{< sitevar name="domain" nojs="example.com" >}}
AUTHENTICATION_PROVIDER=custom-oidc
CUSTOM_OIDC_AUTHENTICATION_PROVIDER_NAME=Authelia
AUTHENTICATION_CLIENT_TYPE=confidential
AUTHENTICATION_AUTHORITY=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
AUTHENTICATION_CLIENT_ID=openmetadata
AUTHENTICATION_PUBLIC_KEYS=[https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/jwks.json,https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/api/v1/system/config/jwks]
OIDC_TYPE=custom
OIDC_CLIENT_ID=openmetadata
OIDC_CLIENT_SECRET=insecure_secret
OIDC_SCOPE=openid offline_access profile email
OIDC_DISCOVERY_URI=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration
OIDC_CLIENT_AUTH_METHOD=client_secret_post
OIDC_DISABLE_PKCE=false
OIDC_CALLBACK=https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/callback
OIDC_SERVER_URL=https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  openmetadata-server:
    environment:
      AUTHORIZER_CLASS_NAME: 'org.openmetadata.service.security.DefaultAuthorizer'
      AUTHORIZER_REQUEST_FILTER: 'org.openmetadata.service.security.JwtFilter'
      AUTHORIZER_ADMIN_PRINCIPALS: '[admin]'
      AUTHORIZER_PRINCIPAL_DOMAIN: '{{< sitevar name="domain" nojs="example.com" >}}'
      AUTHENTICATION_PROVIDER: 'custom-oidc'
      CUSTOM_OIDC_AUTHENTICATION_PROVIDER_NAME: 'Authelia'
      AUTHENTICATION_CLIENT_TYPE: 'confidential'
      AUTHENTICATION_AUTHORITY: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      AUTHENTICATION_CLIENT_ID: 'openmetadata'
      AUTHENTICATION_PUBLIC_KEYS: '[https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/jwks.json,https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/api/v1/system/config/jwks]'
      OIDC_TYPE: 'custom'
      OIDC_CLIENT_ID: 'openmetadata'
      OIDC_CLIENT_SECRET: 'insecure_secret'
      OIDC_SCOPE: 'openid offline_access profile email'
      OIDC_DISCOVERY_URI: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration'
      OIDC_CLIENT_AUTH_METHOD: 'client_secret_post'
      OIDC_DISABLE_PKCE: 'false'
      OIDC_CALLBACK: 'https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}/callback'
      OIDC_SERVER_URL: 'https://openmetadata.{{< sitevar name="domain" nojs="example.com" >}}'
```

## See Also

- [OpenMetadata Custom OIDC SSO Documentation](https://docs.open-metadata.org/latest/deployment/security/custom-oidc)
- [OpenMetadata Custom OIDC SSO for Docker Documentation](https://docs.open-metadata.org/latest/deployment/security/custom-oidc/docker)

[OpenMetadata]: https://open-metadata.org/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
