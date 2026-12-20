---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "MeshCentral"
description: "A guide on integrating MeshCentral with the Authelia OpenID Connect 1.0 Provider with example configuration for single sign-on (SSO) and available options."
summary: ""
date: 2025-04-26T18:35:57+10:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Infrastructure'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'MeshCentral'
      version: 'v1.1.44'
      url: 'https://github.com/Ylianst/MeshCentral/releases/tag/1.1.44'
logo: ~
aliases:
  - '/integration/openid-connect/meshcentral/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "MeshCentral | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring MeshCentral with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://meshcentral.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `meshcentral`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [MeshCentral] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'meshcentral'
        client_name: 'MeshCentral'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        redirect_uris:
          - 'https://meshcentral.{{< sitevar name="domain" nojs="example.com" >}}/auth-oidc-callback'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [MeshCentral] there is one method, using the [Configuration File](#configuration-file).

#### Configuration File

```json {title="config.json"}
{
  "domains": {
    "": {
      "title": "Example",
      "title2": "{{< sitevar name="domain" nojs="example.com" >}}",
      "authStrategies": {
        "oidc": {
          "issuer": "https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}",
          "clientid": "meshcentral",
          "clientsecret": "insecure_secret",
          "newAccounts": true
        }
      }
    }
  }
}
```

## See Also

- [MeshCentral Generic OpenID Connect Setup Guide](https://ylianst.github.io/MeshCentral/meshcentral/#generic-openid-connect-setup)

[MeshCentral]: https://meshcentral.com/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
