---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Wallos"
description: "A guide on integrating Wallos with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2025-08-19T20:35:59+02:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Home and personal'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Wallos'
      version: 'v4.9.6'
      url: 'https://github.com/ellite/Wallos/releases/tag/v4.9.6'
logo: ~
aliases: []
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Wallos | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Wallos with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://wallos.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `wallos`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Wallos] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'wallos'
        client_name: 'Wallos'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://wallos.{{< sitevar name="domain" nojs="example.com" >}}/index.php'
        scopes:
          - 'openid'
          - 'email'
          - 'profile'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_post'
```

### Application

To configure [Wallos] there is one method, using the [Web GUI](#web-gui).

#### Web GUI

To configure [Wallos] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following instructions:

1. Login to [Wallos] using the admin account.
2. Navigate to the Admin panel.
3. Scroll down to Security Settings.
4. Enter `{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` in the local
   address allowlist text field (the only field in the section, with the placeholder `e.g., 192.168.1.5:8123, homeassistant.local`)
   and click `Save`.
5. Scroll up to OIDC Settings.
6. Click `Enable OIDC/OAuth`.
7. Configure the following options:
   - Provider Name: `Authelia`.
   - Client ID: `wallos`.
   - Client Secret: `insecure_secret`.
   - Auth URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/authorization`.
   - Token URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/token`.
   - User Info URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/oidc/userinfo`.
   - Redirect URL: `https://wallos.{{< sitevar name="domain" nojs="example.com" >}}/index.php`.
   - (Optional) Logout URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/logout`.
   - (Default) User Identifier Field: `sub`.
   - (Default) Scopes: `openid email profile`.
8. Press `Save` at the bottom.

## See Also

- [Wallos OIDC Documentation](https://github.com/ellite/Wallos?tab=readme-ov-file#oidc)

[Wallos]: https://www.wallosapp.com
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
