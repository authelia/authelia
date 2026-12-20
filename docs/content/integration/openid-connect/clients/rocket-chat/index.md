---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Rocket.Chat"
description: "A guide on integrating Rocket.Chat with the Authelia OpenID Connect 1.0 Provider including configuration examples, tested versions, and available option info."
summary: ""
date: 2024-09-28T23:18:03+10:00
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
      version: 'v4.38.12'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.38.12'
    - name: 'Rocket.Chat'
      version: 'v6.11.1'
      url: 'https://github.com/RocketChat/Rocket.Chat/releases/tag/6.11.1'
logo: ~
aliases:
  - '/integration/openid-connect/rocket-chat/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Rocket.Chat | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Rocket.Chat with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://rocket-chat.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `rocket-chat`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Rocket.Chat] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'rocket-chat'
        client_name: 'Rocket.Chat'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: false
        pkce_challenge_method: ''
        redirect_uris:
          - 'https://rocket-chat.{{< sitevar name="domain" nojs="example.com" >}}/_oauth/authelia'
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

To configure [Rocket.Chat] there is one method, using the [Web GUI](#web-gui).

#### Web GUI

To configure [Rocket.Chat] to utilize Authelia as an [OpenID Connect 1.0] Provider, use the following instructions:

1. Visit the [Rocket.Chat] `Administration` page.
2. Click `OAuth`.
3. Click `Add`.
4. Enter `authelia` as the unique name.
5. Click `Enable`.
6. Configure the following options:
   - URL: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}`
   - Token Path: `/api/oidc/token`
   - Token sent via: `Payload`
   - Identity Token Sent Via: `Same as "Token Sent Via"`
   - Identity Path: `/api/oidc/userinfo`
   - Authorize Path: `/api/oidc/authorization`
   - Scope: `openid profile email groups`
   - Param Name for Access Token: `access_token`
   - Id: `rocket-chat`
   - Secret: `insecure_secret`
   - Login Style: `Redirect`
   - Button Text: `Login with Authelia`
   - Key Field: `Username`
   - Username field: `preferred_username`
   - Email field: `email`
   - Name field: `name`
   - Roles/Groups field name: `groups`
   - Roles/Groups field for channel mapping: `groups`
   - Merge users: On
   - Show Button on Login Page: On

### Group Mapping

[Rocket.Chat] has a means of mapping identity provider groups or roles to rooms. For this option to take effect you
must enable the `Map Roles/Groups to channels` option and fill in the `OAuth Group Channel Map` field with a JSON
object. The key for this object is the Authelia group name, and the value is a JSON array of [Rocket.Chat] room names.

The following example shows matching the Authelia group `admins` to the rooms `administration` and `moderators`, and
the `users` group to the `community` room.

```json
{
  "admins": ["administration", "moderators"],
  "users": ["community"]
}
```

## See Also

- [Rocket.Chat OpenID Connect Documentation](https://docs.rocket.chat/docs/openid-connect)

[Rocket.Chat]: https://www.rocket.chat
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
