---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Microsoft Entra ID"
description: "Integrating Microsoft Entra ID as an OpenID Connect 1.0 external identity provider users can sign in to Authelia with."
summary: ""
date: 2026-12-28T00:00:00+11:00
draft: false
images: []
weight: 656
toc: true
seo:
  title: "Microsoft Entra ID | External Identity | Integration"
  description: "Step-by-step guide to letting users sign in to Authelia with their Microsoft Entra ID work or school account using OpenID Connect 1.0."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

[Microsoft Entra ID], previously known as Azure Active Directory, is an [OpenID Connect 1.0] Provider, so it is configured as
an `openid_connect` provider. This guide is for the work or school accounts of a single organization.

## Assumptions

This example makes the following assumptions:

- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Directory (tenant) ID:** `00000000-0000-0000-0000-000000000000`
- **Provider ID:** `entra`

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Microsoft Entra ID

To register Authelia with [Microsoft Entra ID] you need at least the _Application Developer_ role:

1. Sign in to the [Microsoft Entra admin center](https://entra.microsoft.com), and select _Entra ID_, _App registrations_,
   then _New registration_.
2. Enter a name users will recognize, such as `Authelia`, choose the _Single tenant only_ account type, and select _Register_.
3. Copy the _Application (client) ID_ and the _Directory (tenant) ID_ from the _Overview_ page.
4. Select _Authentication_ and add a _Web_ platform with the following Redirect URI. The options for the implicit and
   hybrid flows aren't needed:
   - `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/api/identity/entra/callback`
5. Select _Certificates & secrets_, _Client secrets_, then _New client secret_. Choose when it expires, select _Add_, and copy
   the _Value_ rather than the _Secret ID_. Microsoft only shows the value once.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A client secret expires after at most 24 months, and nobody can sign in with Microsoft once it has. Set a reminder to
replace it.
{{< /callout >}}

### Authelia

The following YAML configuration is an example **Authelia** [external identity configuration] for use with
[Microsoft Entra ID], where the `client_id` is the _Application (client) ID_, the `client_secret` is the _Value_ of the client
secret, and the `issuer` contains the _Directory (tenant) ID_:

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      entra:
        oauth2:
          type: 'openid_connect'
          name: 'Microsoft'
          issuer: 'https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000/v2.0'
          client_id: '11111111-1111-1111-1111-111111111111'
          client_secret: 'insecure_secret'
          allow_missing_issuer_parameter: true
          allow_undeclared_pkce: true
          scopes:
            - 'openid'
            - 'profile'
            - 'email'
          token_endpoint_auth_method: 'client_secret_basic'
```

The [issuer](../../configuration/first-factor/external-identity.md#issuer) must contain the ID of the tenant rather than its
domain name, and must end with `/v2.0`. The `common` and `organizations` addresses can't be used, as Microsoft then issues
tokens with a different issuer for each organization and Authelia requires an exact match.

The [allow_missing_issuer_parameter](../../configuration/first-factor/external-identity.md#allow_missing_issuer_parameter)
and [allow_undeclared_pkce](../../configuration/first-factor/external-identity.md#allow_undeclared_pkce) options are required
as Microsoft does not declare support for the `iss` parameter or Proof Key for Code Exchange at the time of writing.

## Linking Accounts

Each user links their Microsoft account from _Settings_ → _Linked Accounts_ once. See
[Linking Accounts](introduction.md#linking-accounts).

Only the issuer and the subject identify the account. The other values are only displayed, so a user can change their name or
email address without affecting the link.

| Value        | Claim                                                  |
| :----------- | :----------------------------------------------------- |
| Issuer       | `iss`, which must be the configured issuer             |
| Subject      | `sub`, which is unique to the user and the application |
| Username     | `preferred_username`                                   |
| Display Name | `name`                                                 |
| Email        | `email`, only when the user has one                    |

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Microsoft gives each application a different subject for the same user. If you delete the app registration and create a new
one every user has to link their account again. Replacing the client secret doesn't affect this.
{{< /callout >}}

## Authentication Level

A sign in with Microsoft satisfies the `one_factor` policy. At the time of writing Microsoft doesn't document the `amr` claim
for the ID Tokens it issues here, so don't rely on the
[trust](../../configuration/first-factor/external-identity.md#trust) option. A resource with the `two_factor` policy asks the
user for a second factor with Authelia.

If your organization requires multi-factor authentication for every sign in to this application, for example using a
Conditional Access policy, you can have Authelia accept it using the
[default](../../configuration/first-factor/external-identity.md#default) values:

```yaml {title="configuration.yaml"}
authentication_backend:
  identity_providers:
    clients:
      entra:
        oauth2:
          authentication_methods_reference:
            default:
              - 'pwd'
              - 'otp'
```

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Authelia can't check that Microsoft performed multi-factor authentication. With this configuration every sign in with
Microsoft satisfies the `two_factor` policy, including if the Conditional Access policy is changed or excludes a user.
{{< /callout >}}

See [Authentication Level](../../configuration/first-factor/external-identity.md#authentication-level) for how these values
interact with access control.

## See Also

- [External Identity configuration reference][external identity configuration]
- [Microsoft Register an Application Documentation](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-register-app)
- [Microsoft OpenID Connect Documentation](https://learn.microsoft.com/en-us/entra/identity-platform/v2-protocols-oidc)
- [Microsoft ID Token Claims Reference](https://learn.microsoft.com/en-us/entra/identity-platform/id-token-claims-reference)

[Microsoft Entra ID]: https://learn.microsoft.com/en-us/entra/identity/
[OpenID Connect 1.0]: https://openid.net/specs/openid-connect-core-1_0.html
[external identity configuration]: ../../configuration/first-factor/external-identity.md
