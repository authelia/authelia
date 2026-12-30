---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "RDPGW"
description: "A guide on integrating RDPGW with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and available options."
summary: ""
date: 2026-11-12T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Access proxies'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'RDPGW'
      version: 'v3.0.0'
      url: 'https://github.com/bolkedebruin/rdpgw/releases/tag/v3.0.0'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "RDPGW | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring RDPGW with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://rdpgw.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://rdpgw.{{< sitevar name="domain" nojs="example.com" >}}/callback`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `rdpgw`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [RDPGW] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'rdpgw'
        client_name: 'RDPGW'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://rdpgw.{{< sitevar name="domain" nojs="example.com" >}}/callback'
        scopes: ['openid', 'email', 'profile']
        response_types: ['code']
        grant_types: ['authorization_code']
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

#### Configuration Escape Hatch

{{% oidc-escape-hatch-claims-hydration client_id="rdpgw" claims="preferred_username" %}}

### Application

To configure [RDPGW] there is one method, using the [Configuration File](#configuration-file).

#### Configuration File

To configure [RDPGW] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration:

```yaml {title="rdpgw.yaml"}
Server:
  Authentication:
    - openid
  GatewayAddress: 'https://rdpgw.{{< sitevar name="domain" nojs="example.com" >}}'
OpenId:
  ProviderUrl: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
  ClientId: 'rdpgw'
  ClientSecret: 'insecure_secret'
Caps:
  TokenAuth: true
```

## See Also

- [RDPGW OpenID Connect Authentication Documentation](https://github.com/bolkedebruin/rdpgw/blob/master/docs/openid-authentication.md)

[RDPGW]: https://github.com/bolkedebruin/rdpgw
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
