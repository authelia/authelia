---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "FileBrowser Quantum"
description: "A guide on integrating FileBrowser Quantum with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and options."
summary: ""
date: 2025-07-14T23:37:32+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Files and storage'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'FileBrowser Quantum'
      version: 'v0.7.18-beta'
      url: 'https://github.com/gtsteffaniak/filebrowser/releases/tag/v0.7.18-beta'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "FileBrowser Quantum | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring FileBrowser Quantum with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://filebrowser.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `filebrowser`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [FileBrowser Quantum] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'filebrowser'
        client_name: 'FileBrowser Quantum'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://filebrowser.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/oidc/callback'
        scopes:
          - 'openid'
          - 'profile'
          - 'groups'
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

To configure [FileBrowser Quantum] there is one method, using the [Configuration File](#configuration-file).

#### Configuration File

```yaml
auth:
  methods:
    password:
      # Set to false if you only want to allow OIDC.
      enabled: true
    oidc:
      enabled: true
      clientId: 'filebrowser'
      clientSecret: 'insecure_secret'
      issuerUrl: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      scopes: 'email openid profile groups'
      userIdentifier: 'preferred_username'
      disableVerifyTLS: false
      logoutRedirectUrl: ''
      createUser: true
      adminGroup: 'admin'
      groupsClaim: 'groups'
```

## See Also

- [FileBrowser Quantum Configuration (Auth Examples) Documentation](https://github.com/gtsteffaniak/filebrowser/wiki/Configuration-And-Examples#auth-config-examples)

[FileBrowser Quantum]: https://github.com/gtsteffaniak/filebrowser
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
