---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Psono"
description: "A guide on integrating Psono with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and available options."
summary: ""
date: 2026-11-12T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Security and secrets'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Psono'
      version: 'v7.5.9'
      url: 'https://gitlab.com/psono/psono-server/-/tags/v7.5.9'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Psono | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Psono with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://psono.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://psono.{{< sitevar name="domain" nojs="example.com" >}}/server/oidc/1/callback/`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `psono`
- **Client Secret:** `insecure_secret`
- **Provider ID:** `1`
  - This option determines the redirect URI in the format of
    `https://psono.{{< sitevar name="domain" nojs="example.com" >}}/server/oidc/1/callback/`.
    This means if you change this value, you need to update the redirect URI.

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Psono] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'psono'
        client_name: 'Psono'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://psono.{{< sitevar name="domain" nojs="example.com" >}}/server/oidc/1/callback/'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'groups'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_post'
```

### Application

To configure [Psono] there is one method, using the [Configuration File](#configuration-file).

#### Configuration File

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
[OpenID Connect 1.0] support is only available in the Enterprise Edition of [Psono].
{{< /callout >}}

To configure [Psono] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following instructions:

1. Add the following configuration to the server configuration file and restart the server:

   ```yaml {title="settings.yaml"}
   AUTHENTICATION_METHODS: ['OIDC']
   OIDC_CONFIGURATIONS:
     1:
       OIDC_RP_SIGN_ALGO: 'RS256'
       OIDC_RP_CLIENT_ID: 'psono'
       OIDC_RP_CLIENT_SECRET: 'insecure_secret'
       OIDC_OP_JWKS_ENDPOINT: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/jwks.json'
       OIDC_OP_AUTHORIZATION_ENDPOINT: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/authorization'
       OIDC_OP_TOKEN_ENDPOINT: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/token'
       OIDC_OP_USER_ENDPOINT: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/userinfo'
       AUTOPROVISION_PSONO_GROUP: False
       FORCE_MEMBERSHIP_OF_AUTOPROVISIONED_GROUPS: False
       AUTOPROVISION_PSONO_FOLDER: False
   ```

2. Add the following configuration to the web client configuration file:

   ```json {title="config.json"}
   {
     "authentication_methods": ["OIDC"],
     "oidc_provider": [{
       "title": "Authelia",
       "provider_id": 1,
       "button_name": "Login with Authelia"
     }]
   }
   ```

## See Also

- [Psono Keycloak as OIDC IDP for SSO Documentation](https://doc.psono.com/admin/configuration/oidc-keycloak.html)
- [Psono OIDC Group Mapping Documentation](https://doc.psono.com/admin/configuration/oidc-group-mapping.html)

[Psono]: https://psono.com
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
