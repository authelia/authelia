---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Immich"
description: "A guide on integrating Immich with the Authelia OpenID Connect 1.0 Provider including example configurations and an overview of available options for SSO."
summary: ""
date: 2024-04-16T06:05:17+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Media'
  popular: true
  flows: ['Authorization Code', 'PKCE']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.0'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.0'
    - name: 'Immich'
      version: 'v3.1.0'
      url: 'https://github.com/immich-app/immich/releases/tag/v3.1.0'
logo: ~
aliases:
  - '/integration/openid-connect/immich/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Immich | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Immich with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://immich.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `immich`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Immich] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'immich'
        client_name: 'immich'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'native'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://immich.{{< sitevar name="domain" nojs="example.com" >}}/auth/login'
          - 'https://immich.{{< sitevar name="domain" nojs="example.com" >}}/user-settings'
          - 'app.immich:///oauth-callback'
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

To configure [Immich] there are two methods, using the [Web GUI](#web-gui) or using a [configuration file](#configuration-file).

#### Web GUI

To configure [Immich] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following instructions:

1. Login to [Immich].
2. Navigate to OAuth Settings.
3. Configure the following options:
   - Issuer URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}`.
   - Client ID: `immich`.
   - Client Secret: `insecure_secret`.
   - Scope: `openid profile email`.
   - Token Endpoint Auth Method: `client_secret_basic`.
   - Button Text: `Login with Authelia`.
   - Auto Register: Enable if desired.
4. Press `Save` at the bottom

#### Configuration File

[Immich] supports configuration via a configuration file. Refer to the [Immich documentation](https://docs.immich.app/install/config-file/) to learn more about all the available configuration options. To configure [Immich] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration file:

```yaml {title="immich-config.json"}
{
  "oauth": {
    "autoRegister": true,
    "buttonText": "Login with Authelia",
    "clientId": "immich",
    "clientSecret": "insecure_secret",
    "enabled": true,
    "issuerUrl": "https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/",
    "scope": "openid email profile",
    "tokenEndpointAuthMethod": "client_secret_basic"
  }
}
```

## See Also

- [Immich OAuth Authentication Guide](https://immich.app/docs/administration/oauth)
- [Immich Configuration File Guide](https://docs.immich.app/install/config-file/)

[Immich]: https://immich.app/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
