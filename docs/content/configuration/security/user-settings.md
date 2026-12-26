---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "User Settings"
description: "Configuring access to the Authelia user settings, including requiring second factor authentication for users who have a second factor method."
summary: "Configuring access to the User Settings."
date: 2026-11-01T12:00:00+11:00
draft: false
images: []
weight: 104500
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The user settings are the part of the portal where users manage their password and second factor methods. By default
any session which has performed first factor authentication can open them. Actions which adjust the security
characteristics of an account separately require an [elevated session](../identity-validation/elevated-session.md).

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yml"}
user_settings:
  require_second_factor: false
```

## Options

This section describes the individual configuration options.

### require_second_factor

{{< confkey type="boolean" default="false" required="no" >}}

Requires users who have a second factor method configured to perform second factor authentication before they can
access the user settings. Until then the portal doesn't link to the user settings and redirects away from them, and the
API endpoints which list or manage credentials, recovery codes or linked accounts, or change the password are refused.
A user held at sign in for a [required password change](../first-factor/introduction.md#required_attribute) is the
exception, and can still change their password, as that change is the only way to complete the sign in.

This option only affects users who have at least one second factor method configured. Users without one can access the
user settings as normal, which is how they register their first method.

Enabling this option also makes the second factor methods available for registration in the user settings even when
no [access control](access-control.md) rule uses the `two_factor` policy.

This option doesn't change the [elevated session](../identity-validation/elevated-session.md) requirements. It also
doesn't hide what the second factor step of the login process needs, such as which methods the user has configured.
