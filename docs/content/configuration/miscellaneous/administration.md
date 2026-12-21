---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Administration"
description: "Administration Configuration."
summary: "This describes a section of the configuration for enabling administrator user and group management features."
date: 2026-09-13T13:25:26-07:00
draft: false
images: []
weight: 199500
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{< callout context="danger" title="Experimental Feature" icon="outline/alert-octagon" >}}
The administration features, including the user management interface, are experimental. The features, their appearance,
and the options on this page may change in any release, including changes which would normally be considered breaking.
See the [Versioning Policy](../../policies/versioning.md#experimental-features) for more information.

The following breaking change is planned. We intend to allow the user portal and the admin portal to be served
separately. When this is implemented:

- The listeners will not serve the admin portal by default. Administrators will have to explicitly configure which ones
  do.
- The [enabled](#enabled) option will be removed.

Please check the
[roadmap](../../roadmap/active/dashboard-control-panel-and-cli-for-admins.md#design-element-segregation) before you
enable these features and before each upgrade.
{{< /callout >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
administration:
  enabled: false
  admin_group: 'authelia-admin'
  enable_user_management: false
  elevated_session:
    code_lifespan: '5 minutes'
    elevation_lifespan: '30 minutes'
    characters: 8
    require_second_factor: true
    require_reauthentication: 'second_factor'
    reauthentication_lifespan: '30 minutes'
```

## Options

This section describes the individual configuration options.

### enabled

{{< confkey type="boolean" default="false" required="no" >}}

Enables the [experimental](../../policies/versioning.md#experimental-features) administration interface features.

This option will be removed when the user portal and the admin portal can be served separately. See the
[roadmap](../../roadmap/active/dashboard-control-panel-and-cli-for-admins.md#design-element-segregation) for more
information.

### admin_group

{{< confkey type="string" default="authelia-admin" required="no" >}}

The group that will allow a user to access Authelia administration features. The value must be a valid group name, which
may only contain letters, numbers, periods, underscores, hyphens, and inner spaces.

### enable_user_management

{{< confkey type="boolean" default="false" required="no" >}}

Enables the user management interface for users with the [admin_group](#admin_group) group. It only has an effect when
[enabled](#enabled) is also `true`.

The group management part of the interface (the `group_management` flag in the user information response) additionally
depends on the [authentication backend](../first-factor/introduction.md) supporting standalone groups. The file backend
does not: its groups are an attribute of each user, so the group administration pages are not available and group
membership is edited on the user instead. The LDAP backend supports group management.

### elevated_session

Administrators must obtain an elevated session before they can use the administration features. These options
configure that process. They are separate from the [identity_validation](../identity-validation/elevated-session.md)
elevated session options: none of the options in that section, `skip_second_factor` included, affect the administrator
elevation. The rate limits applied are the same as those for the
[identity validation elevated session](../identity-validation/elevated-session.md).

Three requirements all apply to an administrator elevation:

1. The emailed One-Time Code, always. There is no way to elevate with a code alone, or without one.
2. A recent authentication, always, of the kind configured by [require_reauthentication](#require_reauthentication).
3. A two factor session, unless [require_second_factor](#require_second_factor) is set to `false`, in which case an
   administrator elevates at one factor.

The reauthentication requirement is checked on every administration request, not just when the elevation is created.

Administrators can change the password of any user even when
[password_change.disable](../first-factor/introduction.md#password_change) is configured for the authentication
backend, and can send any user a password reset email even when the
[password_reset.disable](../first-factor/introduction.md#password_reset) option is set or a `custom_url` is configured,
in which case the user completes the reset on Authelia's own page. An administrator can do neither for their own
account from the administration interface, and instead uses the ordinary password change or reset which follow the
user facing settings. If both of those are disabled, another administrator or the command line must make the change.
Administrators can also sign out any other user without changing their password, which ends all of their sessions
including their OpenID Connect 1.0 sessions, and can choose to sign them out everywhere in the same way as described
below. The user can sign in again unless their password is also changed or their account is disabled. See the
[Ending Sessions](../../reference/guides/ending-sessions.md) guide for what each action ends.

Changing the password of a user ends all of their sessions including their OpenID Connect 1.0 sessions, and an
administrator can also choose to sign the user out everywhere, which additionally revokes all of their access tokens and
refresh tokens including those granted with the `offline_access` scope.

#### code_lifespan

{{< confkey type="duration" default="5 minutes" required="no" >}}

The lifespan of the randomly generated One-Time Code emailed to the administrator, after which it is considered
invalid.

#### elevation_lifespan

{{< confkey type="duration" default="30 minutes" required="no" >}}

The lifespan of the administrator elevation after the One-Time Code has been validated, after which the administrator
must elevate again.

#### characters

{{< confkey type="integer" default="8" required="no" >}}

The number of characters the random One-Time Code has. The value must be between 6 and 12; any other value, including
0, is a startup error.

#### require_second_factor

{{< confkey type="boolean" default="true" required="no" >}}

Requires the administrator to have a two factor session to obtain and use an administrator elevated session. Setting
this to `false` removes that requirement: an administrator can elevate with a one factor session, and the emailed
One-Time Code and the [require_reauthentication](#require_reauthentication) requirement are the only protections.

When this option is `true` and administration is enabled, the configuration is refused at startup unless at least one
second factor method (TOTP, WebAuthn, or Duo) is enabled.

#### require_reauthentication

{{< confkey type="string" default="derived" required="no" >}}

Requires the administrator to have recently authenticated using the specified method, within the
[reauthentication_lifespan](#reauthentication_lifespan), before an elevated session can be obtained or used. An
authentication made at sign-in counts while it is inside the lifespan.

|      Value      |                                                     Description                                                      |
| :-------------: | :------------------------------------------------------------------------------------------------------------------: |
|   `password`    |      A first factor authentication inside the lifespan: a password or passkey sign-in, or a password re-entry.       |
| `second_factor` | A second factor authentication inside the lifespan. An administrator with no second factor method uses the password. |
|      `any`      |                                                 Either of the above.                                                 |

The value `disabled` is not accepted for this block and is a startup error, so the administration interface is never
protected by the emailed code alone.

The default is derived: `second_factor` when [require_second_factor](#require_second_factor) is `true` and a second
factor method is enabled, and `password` otherwise.

The `second_factor` or `any` value is the one to use for deployments where administrators sign in only through an
external identity provider or a passkey and have no usable backend password.

#### reauthentication_lifespan

{{< confkey type="duration" default="the value of elevation_lifespan" required="no" >}}

The duration after an authentication during which it satisfies the
[require_reauthentication](#require_reauthentication) requirement. It must be at least the
[elevation_lifespan](#elevation_lifespan) and defaults to it when not configured, so the default follows a configured
`elevation_lifespan`. A value lower than the `elevation_lifespan` is a startup error. This means an authentication made
while elevating lasts for that elevation, and the lifespan can be raised further but not lowered below the elevation
lifespan.

This differs from the `reauthentication_lifespan` option of the
[identity_validation elevated session](../identity-validation/elevated-session.md), which has a fixed default and no
minimum.

## Startup Warnings

The following configuration problems are logged as warnings at startup rather than preventing Authelia from starting:

- `enable_user_management` is `true` while `enabled` is not, so user management is not available:

  ```text
  administration: option 'enable_user_management' is enabled but option 'enabled' is not enabled so user management is not available
  ```

- `admin_group` is not a valid group name, so no user can be a member of it and administration is unavailable:

  ```text
  administration: option 'admin_group' has the value '%s' which is not a valid group name so no user can be a member of it and administration will be unavailable: a group name may only contain letters, numbers, periods, underscores, hyphens, and inner spaces
  ```

  where `%s` is the configured value.
