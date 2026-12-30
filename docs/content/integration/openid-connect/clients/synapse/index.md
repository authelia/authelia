---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Synapse"
description: "A guide on integrating Synapse with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Chat and social'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Synapse'
      version: 'v1.145.0'
      url: 'https://github.com/element-hq/synapse/releases/tag/v1.145.0'
logo: ~
aliases:
  - '/integration/openid-connect/synapse/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Synapse | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Synapse with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common bugs="claims-hydration" %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://synapse.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `synapse`
- **Client Secret:** `insecure_secret`
- **Groups:** the `synapse-users` group exists and only members of this group are expected to be able to use Synapse.

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Synapse] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'synapse'
        client_name: 'Synapse'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://synapse.{{< sitevar name="domain" nojs="example.com" >}}/_synapse/client/oidc/callback'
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
        token_endpoint_auth_method: 'client_secret_basic'
```

### Application

To configure [Synapse] there is one method, using the [Configuration File](#configuration-file).

#### Configuration File

{{< callout context="tip" title="Did you know?" icon="outline/rocket" >}}
Generally the configuration file is named `homeserver.yaml`.
{{< /callout >}}

To configure [Synapse] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following configuration:

```yaml {title="homeserver.yaml"}
oidc_providers:
  - idp_id: authelia
    idp_name: 'Authelia'
    idp_icon: 'mxc://authelia.com/cKlrTPsGvlpKxAYeHWJsdVHI'
    discover: true
    issuer: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
    client_id: 'synapse'
    client_secret: 'insecure_secret'
    scopes:
     - 'openid'
     - 'profile'
     - 'email'
     - 'groups'
    allow_existing_users: true
    user_mapping_provider:
      config:
        subject_template: '{{ user.sub }}'
        localpart_template: '{{ user.preferred_username }}'
        display_name_template: '{{ user.name }}'
        email_template: '{{ user.email }}'
    attribute_requirements:
     - attribute: 'groups'
       value: 'synapse-users'
```

#### Configuration Escape Hatch

{{% oidc-escape-hatch-claims-hydration example="disable" %}}

```yaml
oidc_providers:
  - user_profile_method: 'userinfo_endpoint'
```

## See Also

- [Synapse OpenID Connect Authentication Documentation](https://element-hq.github.io/synapse/latest/openid.html)

[Synapse]: https://github.com/element-hq/synapse
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
