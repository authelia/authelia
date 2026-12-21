---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Mail Archiver"
description: "A guide on integrating Mail Archiver with the Authelia OpenID Connect 1.0 Provider for single sign-on (SSO) with configuration examples and available options."
summary: ""
date: 2026-11-12T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Files and storage'
  popular: false
  flows: ['Authorization Code', 'PKCE']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Mail Archiver'
      version: '2611.2'
      url: 'https://github.com/s1t5/mail-archiver/releases/tag/2611.2'
logo: ~
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Mail Archiver | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Mail Archiver with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://mail-archiver.{{< sitevar name="domain" nojs="example.com" >}}/`
  - This option determines the redirect URI in the format of
    `https://mail-archiver.{{< sitevar name="domain" nojs="example.com" >}}/oidc-signin-completed`.
    This means if you change this value, you need to update the redirect URI.
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `mail-archiver`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Mail Archiver] which
will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'mail-archiver'
        client_name: 'Mail Archiver'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://mail-archiver.{{< sitevar name="domain" nojs="example.com" >}}/oidc-signin-completed'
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

### Application

To configure [Mail Archiver] there are two methods, using the [Configuration File](#configuration-file), or using
[Environment Variables](#environment-variables).

#### Configuration File

To configure [Mail Archiver] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration:

```json {title="appsettings.json"}
{
  "OAuth": {
    "Enabled": true,
    "Authority": "https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}",
    "ClientId": "mail-archiver",
    "ClientSecret": "insecure_secret",
    "DisplayName": "Authelia",
    "ClientScopes": [
      "openid",
      "profile",
      "email"
    ],
    "DisablePasswordLogin": false,
    "AutoRedirect": false,
    "AutoApproveUsers": false,
    "AdminEmails": [
      "john.doe@{{< sitevar name="domain" nojs="example.com" >}}"
    ]
  }
}
```

#### Environment Variables

To configure [Mail Archiver] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following environment
variables:

##### Standard

```shell {title=".env"}
OAuth__Enabled=true
OAuth__Authority=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}
OAuth__ClientId=mail-archiver
OAuth__ClientSecret=insecure_secret
OAuth__DisplayName=Authelia
OAuth__ClientScopes__0=openid
OAuth__ClientScopes__1=profile
OAuth__ClientScopes__2=email
OAuth__DisablePasswordLogin=false
OAuth__AutoRedirect=false
OAuth__AutoApproveUsers=false
OAuth__AdminEmails__0=john.doe@{{< sitevar name="domain" nojs="example.com" >}}
```

##### Docker Compose

```yaml {title="compose.yaml"}
services:
  mailarchive-app:
    environment:
      OAuth__Enabled: 'true'
      OAuth__Authority: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      OAuth__ClientId: 'mail-archiver'
      OAuth__ClientSecret: 'insecure_secret'
      OAuth__DisplayName: 'Authelia'
      OAuth__ClientScopes__0: 'openid'
      OAuth__ClientScopes__1: 'profile'
      OAuth__ClientScopes__2: 'email'
      OAuth__DisablePasswordLogin: 'false'
      OAuth__AutoRedirect: 'false'
      OAuth__AutoApproveUsers: 'false'
      OAuth__AdminEmails__0: 'john.doe@{{< sitevar name="domain" nojs="example.com" >}}'
```

## See Also

- [Mail Archiver OIDC Implementation Documentation](https://github.com/s1t5/mail-archiver/blob/main/doc/OIDC_Implementation.md)
- [Mail Archiver Setup Documentation](https://github.com/s1t5/mail-archiver/blob/main/doc/Setup.md)

[Mail Archiver]: https://github.com/s1t5/mail-archiver
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
