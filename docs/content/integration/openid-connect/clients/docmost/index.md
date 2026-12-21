---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Docmost"
description: "A guide on integrating Docmost with the Authelia OpenID Connect 1.0 Provider including example configurations and an overview of available options for SSO."
summary: ""
date: 2025-04-26T18:35:57+10:00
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
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Docmost'
      version: 'v0.22.2'
      url: 'https://github.com/docmost/docmost/releases/tag/v0.22.2'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Docmost | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Docmost with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://docmost.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `docmost`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Docmost] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'docmost'
        client_name: 'Docmost'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://docmost.{{< sitevar name="domain" nojs="example.com" >}}'  # Placeholder. See step 6 below.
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

To configure [Docmost] there is one method, using the [Web GUI](#web-gui).

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Single Sign-On is not available in the [Docmost] Community edition and requires a paid edition license. See the
[Docmost Pricing](https://docmost.com/pricing) for details.
{{< /callout >}}

#### Web GUI

To configure [Docmost] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following instructions:

1. Login to [Docmost].
2. Navigate to Settings.
3. Navigate to Security & SSO.
4. Select `Create SSO`.
5. Select `OpenID (OIDC)` from the dropdown menu.
6. Copy the `Callback URL` and replace the configured `redirect_uris` value in the Authelia configuration.
7. Configure the following options:
   - Display name: `Authelia`
   - Issuer URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}`
   - Client ID: `docmost`
   - Client Secret: `insecure_secret`
   - Allow signup: Disabled
   - Enabled: Enabled
8. Press `Save` at the bottom.

## See Also

- [Docmost OIDC Authentication Documentation](https://docmost.com/docs/user-guide/authentication/oidc)

[Docmost]: https://docmost.com/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
