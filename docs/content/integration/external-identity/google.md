---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Google"
description: "Integrating Google as an OpenID Connect 1.0 external identity provider users can sign in to Authelia with."
summary: ""
date: 2026-12-28T00:00:00+11:00
draft: false
images: []
weight: 655
toc: true
seo:
  title: "Google | External Identity | Integration"
  description: "Step-by-step guide to letting users sign in to Authelia with their Google or Google Workspace account using OpenID Connect 1.0."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

[Google] is an [OpenID Connect 1.0] Provider, so it is configured as an `openid_connect` provider. This works with personal
Google accounts and with Google Workspace accounts.

## Assumptions

This example makes the following assumptions:

- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Provider ID:** `google`

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Google only accepts a Redirect URI which uses `https` and a domain with a public top-level domain. A portal reached at an IP
address, or at a private name such as `auth.home.lan`, can't be used. The portal itself doesn't need to be reachable from
the internet, as it's the browser of the user which is redirected.
{{< /callout >}}

## Configuration

### Google

To register Authelia with [Google]:

1. Open the [Google Auth Platform](https://console.cloud.google.com/auth/overview), and select or create a project. If the
   project hasn't been set up before, follow the prompts to enter the name users will see and a contact email address.
2. Choose the audience:
   - **Internal:** only members of your Google Cloud organization can sign in. This is the best choice for Google Workspace.
   - **External:** anyone with a Google account can sign in to Google, though they still can't sign in to Authelia until
     their account is linked.
3. Select _Clients_, then _Create client_, and configure the following options:
   - **Application type:** Web application.
   - **Name:** a name you will recognize, such as `Authelia`.
   - **Authorized redirect URIs:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/identity/google/callback`
4. Select _Create_, and copy the _Client ID_ and the _Client secret_. Google only shows the whole secret once.

It can take from 5 minutes to a few hours before a new Redirect URI works.

### Authelia

The following YAML configuration is an example **Authelia** [external identity configuration] for use with [Google], where
the `client_id` and `client_secret` are the values copied from Google:

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      google:
        oauth2:
          type: 'openid_connect'
          name: 'Google'
          issuer: 'https://accounts.google.com'
          client_id: '123456789012-example.apps.googleusercontent.com'
          client_secret: 'insecure_secret'
          scopes:
            - 'openid'
            - 'profile'
            - 'email'
          authorization_parameters:
            prompt: 'select_account'
          token_endpoint_auth_method: 'client_secret_basic'
```

The `prompt` parameter must be configured as shown. Authelia asks for `login` by default, which [Google doesn't
support](https://dev.to/googleworkspace/google-oidc-and-prompt-login-4d5o).

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
With `select_account` the user chooses an account, but Google doesn't ask for their password when they're already signed in
to Google. Anyone using a browser which is signed in to Google can therefore sign in to Authelia as that user. Require
`two_factor` for anything sensitive.
{{< /callout >}}

### Restricting to a Google Workspace Domain

Choosing the _Internal_ audience is the simplest way to do this. To have Authelia check it as well, refuse accounts which
don't belong to your domain:

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      google:
        oauth2:
          authorization_parameters:
            prompt: 'select_account'
            hd: '{{< sitevar name="domain" nojs="example.com" >}}'
          claims_mapping:
            disabled: '!has(claims.id_token.hd) || claims.id_token.hd != "{{< sitevar name="domain" nojs="example.com" >}}"'
```

The `hd` parameter only changes which accounts Google offers, and the user can change it. The
[claims_mapping](../../configuration/first-factor/external-identity.md#claims_mapping) option is what enforces it.

## Linking Accounts

Each user links their Google account from _Settings_ → _Linked Accounts_ once. See
[Linking Accounts](introduction.md#linking-accounts).

Only the issuer and the subject identify the account. The other values are only displayed, so a user can change their email
address without affecting the link.

| Value        | Claim                                         |
| :----------- | :-------------------------------------------- |
| Issuer       | `iss`, which is `https://accounts.google.com` |
| Subject      | `sub`, which is unique and never reused       |
| Username     | Not shown, as Google doesn't provide one      |
| Display Name | `name`                                        |
| Email        | `email`                                       |

## Authentication Level

A sign in with Google satisfies the `one_factor` policy. Google doesn't say how the user authenticated unless it's
specifically requested, so the [trust](../../configuration/first-factor/external-identity.md#trust) option has no effect. A
resource with the `two_factor` policy asks the user for a second factor with Authelia.

To have a sign in with Google treated as a password sign in with Authelia, configure the
[default](../../configuration/first-factor/external-identity.md#default) values:

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      google:
        oauth2:
          authentication_methods_reference:
            default:
              - 'pwd'
              - 'kba'
```

See [Authentication Level](../../configuration/first-factor/external-identity.md#authentication-level) for how these values
interact with access control.

## See Also

- [External Identity configuration reference][external identity configuration]
- [Google OpenID Connect Documentation](https://developers.google.com/identity/openid-connect/openid-connect)
- [Google Manage OAuth Clients Documentation](https://support.google.com/cloud/answer/15549257)
- [Google Manage App Audience Documentation](https://support.google.com/cloud/answer/15549945)

[Google]: https://developers.google.com/identity
[OpenID Connect 1.0]: https://openid.net/specs/openid-connect-core-1_0.html
[external identity configuration]: ../../configuration/first-factor/external-identity.md
