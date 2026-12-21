---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Blinko"
description: "A guide on integrating Blinko with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and available options."
summary: ""
date: 2026-11-12T00:00:00+00:00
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
    - name: 'Blinko'
      version: 'v1.8.9'
      url: 'https://github.com/blinkospace/blinko/releases/tag/1.8.9'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Blinko | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Blinko with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://blinko.{{< sitevar name="domain" nojs="example.com" >}}/`
  - The `Provider ID` determines the redirect URI in the format of
    `https://blinko.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/callback/authelia`.
    This means if you change the `Provider ID`, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `blinko`
- **Client Secret:** `insecure_secret`
- **Provider ID:** `authelia`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Blinko] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'blinko'
        client_name: 'Blinko'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://blinko.{{< sitevar name="domain" nojs="example.com" >}}/api/auth/callback/authelia'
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
        token_endpoint_auth_method: 'client_secret_post'
```

### Application

To configure [Blinko] there is one method, using the [Web GUI](#web-gui).

#### Web GUI

To configure [Blinko] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following instructions:

1. Login to [Blinko] as an administrator.
2. Navigate to `Settings`.
3. Navigate to `SSO Settings`.
4. Click `Add Provider`.
5. Select `Custom Provider`.
6. Configure the following options:
   - Provider ID: `authelia`
   - Provider Name: `Authelia`
   - WellKnown URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration`
   - Scope: `openid profile email`
   - Client ID: `blinko`
   - Client Secret: `insecure_secret`
7. Ensure the displayed `Redirect URL` matches the Authelia `redirect_uris` option.
8. Click `Save`.

## See Also

- [Blinko SSO Settings Documentation](https://docs.blinko.space/en/settings/sso)
- [Blinko Link Account Documentation](https://docs.blinko.space/en/settings/link-account)

[Blinko]: https://github.com/blinkospace/blinko
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
