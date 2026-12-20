---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "EspoCRM"
description: "A guide on integrating EspoCRM with the Authelia OpenID Connect 1.0 Provider including example configurations and an overview of available options for SSO."
summary: ""
date: 2025-01-25T10:04:53+11:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Business'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.38.8'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.38.8'
    - name: 'EspoCRM'
      version: 'v9.0.1'
      url: 'https://github.com/espocrm/espocrm/releases/tag/9.0.1'
logo: ~
aliases:
  - '/integration/openid-connect/espocrm/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "EspoCRM | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring EspoCRM with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://espocrm.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://espocrm.{{< sitevar name="domain" nojs="example.com" >}}/oauth-callback.php`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `espocrm`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [EspoCRM] which will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'espocrm'
        client_name: 'EspoCRM'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://espocrm.{{< sitevar name="domain" nojs="example.com" >}}/oauth-callback.php'
        scopes:
          - 'openid'
          - 'email'
          - 'profile'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [EspoCRM] there is one method, using the [Web GUI](#web-gui).

#### Web GUI

To configure [EspoCRM] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following
instructions:

1. Visit [EspoCRM].
2. Login as an Administration user.
3. Visit Authentication.
4. Select OIDC as the method.
5. Configure the following options:
   - Client ID: `espocrm`.
   - Client Secret: `insecure_secret`
   - Authorization Redirect URI: `https://espocrm.{{< sitevar name="domain" nojs="example.com" >}}/oauth-callback.php`
   - Fallback Login: it's recommended this option is enabled to allow you to login with internal users.
   - Allow OIDC Login for admin users: it's recommended this option is enabled, it allows admins to login via
     [OpenID Connect 1.0].
   - Authorization Endpoint: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/authorization`
   - Token Endpoint: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/token`
   - JSON Web Key Set Endpoint: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/jwks.json`

## See Also

- [EspoCRM]
- [OpenID Connect (OIDC) Authentication Documentation](https://docs.espocrm.com/administration/oidc/)

[EspoCRM]: https://www.espocrm.com/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
