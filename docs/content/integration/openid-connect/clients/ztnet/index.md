---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "ZTNET"
description: "A guide on integrating ZTNET with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options."
summary: ""
date: 2026-10-03T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Networking and VPN'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'ZTNET'
      version: 'v0.8.4'
      url: 'https://github.com/sinamics/ztnet/releases/tag/v0.8.4'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "ZTNET | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring ZTNET with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: ""
  noindex: false
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://ztnet.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://ztnet.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/callback/oauth`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `ztnet`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [ZTNET] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'ztnet'
        client_name: 'ZTNET'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://ztnet.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/callback/oauth'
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

ZTNET authenticates to the token endpoint using the `client_secret_post` method, which is not the Authelia default
(`client_secret_basic`). The `token_endpoint_auth_method` option must therefore be explicitly set to
`client_secret_post`, otherwise the token exchange fails with an `invalid_client` error.

#### Restricting Access to a Group

Access to ZTNET can optionally be limited to members of a specific group by using a custom
[authorization policy](https://www.authelia.com/configuration/identity-providers/openid-connect/provider/#authorization_policies)
and referencing it from the client configuration:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    authorization_policies:
      ztnet:
        default_policy: 'deny'
        rules:
          - policy: 'two_factor'
            subject: 'group:ztnet_users'
    clients:
      - client_id: 'ztnet'
        authorization_policy: 'ztnet'
        ## The remainder of the client configuration is unchanged.
```

### Application

To configure [ZTNET] there is one method, using the [Environment Variables](#environment-variables).

#### Environment Variables

To configure [ZTNET] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment variables:

```shell {title=".env"}
OAUTH_ID=ztnet
OAUTH_SECRET=insecure_secret
OAUTH_WELLKNOWN=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration
OAUTH_ALLOW_NEW_USERS=true
NEXTAUTH_URL=https://ztnet.{{< sitevar name="domain" nojs="example.com" >}}
```

Notes:

- `OAUTH_SECRET` is the plaintext secret, not the digest used in the Authelia configuration.
- `OAUTH_ALLOW_NEW_USERS` is required for users to be created on their first login via OpenID Connect.
- `NEXTAUTH_URL` must be the external URL of ZTNET. This is especially important behind a reverse proxy, as the
  redirect URI sent to Authelia is derived from it and must exactly match the registered `redirect_uris` value.
- Optionally, `OAUTH_EXCLUSIVE_LOGIN=true` disables the local email and password login. It is recommended to only set
  this after the first administrator account exists and OpenID Connect login has been confirmed to work.

## See Also

- [ZTNET OAuth Authentication Documentation](https://ztnet.network/authentication/oauth)

[ZTNET]: https://ztnet.network/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
