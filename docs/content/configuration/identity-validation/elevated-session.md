---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Elevated Session"
description: "Configuring the Authelia elevated session identity validation including one-time code lifespan, elevation duration, characters, and second factor options."
summary: "Authelia uses multiple methods to verify the identity of users to prevent a malicious user from performing actions on behalf of them. This section describes the Elevated Session method."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 105200
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The Elevated Session Identity Validation implementation ensures that users cannot perform actions which may adjust the
security characteristics of their account without first ensuring the user is adequately identified. The settings below
therefore can affect the level of security Authelia provides to your users so they should be carefully considered.

Elevated Sessions are initiated by generating a One-Time Code, this One-Time Code is then exchanged for a special status
stored in the session which allows the privileged actions. The elevation itself is anchored to the users Remote IP and
only lasts for a finite amount of time. Users at this time may not revoke the elevated session manually, but may revoke
the One-Time Code so that it cannot be used to create a new elevated session.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
None of the options on this page apply to the administrator elevation. Administrators who use the
[administration](../miscellaneous/administration.md) features have their own elevated session which is configured with
the `administration.elevated_session` options, documented on the [administration](../miscellaneous/administration.md)
page.

The administrator elevation always requires reauthentication, which is configured by the
`administration.elevated_session` options `require_reauthentication` and `reauthentication_lifespan`. A wrong password
entered while reauthenticating counts as a failed authentication attempt for [regulation](../security/regulation.md),
like any other password check. The administrator `reauthentication_lifespan` must not be lower than the administrator
`elevation_lifespan` and defaults to it. The options of this page are not affected by that, their defaults and
validation are unchanged.
{{< /callout >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yml"}
identity_validation:
  elevated_session:
    code_lifespan: '5 minutes'
    elevation_lifespan: '10 minutes'
    characters: 8
    require_second_factor: false
    skip_second_factor: false
    experimental_insecure_disable_remote_ip_check: false
```

## Options

This section describes the individual configuration options.

### code_lifespan

{{< confkey type="string,integer" syntax="duration" default="5 minutes" required="no" >}}

The lifespan of the randomly generated One-Time Code after which it's considered invalid

### elevation_lifespan

{{< confkey type="string,integer" syntax="duration" default="10 minutes" required="no" >}}

The lifespan of the elevation after initially validating the One-Time Code before it expires.

### characters

{{< confkey type="integer" default="8" required="no" >}}

The number of characters the random One-Time Code has. The value must be between 6 and 12 and any other value, including
0, is a startup error. We recommend keeping it at 8 or higher.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
This is stricter than earlier releases, where 0 meant the default of 8 and values up to 20 were accepted. A
configuration which sets 0, a value from 1 to 5, or a value from 13 to 20 no longer starts.
{{< /callout >}}

### require_second_factor

{{< confkey type="boolean" default="false" required="no" >}}

Makes second factor authentication a prerequisite for the elevated session process. Users who have only performed
first factor authentication must perform second factor authentication before they can establish an elevated session.
The One-Time Code process is still required in addition to second factor authentication unless
[skip_second_factor](#skip_second_factor) is also enabled.

This option only affects users who have at least one second factor method configured; users without any configured
second factor method perform the One-Time Code process as normal.

Enabling this option also makes the second factor methods available for registration in the user settings even when
no [access control](../security/access-control.md) rule uses the `two_factor` policy. Without that, an instance which
elevates sessions with a second factor would give users no way to register the method it asks them for.

This option also decides if access to the mailbox of a user is enough to sign them out of their other sessions. Without
it, somebody with access to the mailbox can reset the password of the user, and use it along with the One-Time Code sent
to the same mailbox. We recommend enabling it when users can [reset their password](../first-factor/introduction.md#password_reset)
themselves:

- When the user must perform second factor authentication to use an elevated session, a password reset leaves their other
  sessions signed in. The user can sign them out from the security settings, which needs an elevated session.
- Otherwise a password reset signs the user out of their other sessions.

### skip_second_factor

{{< confkey type="boolean" default="false" required="no" >}}

Treats sessions which have performed second factor authentication as elevated, skipping the One-Time Code process
entirely. In addition, users who have only performed first factor authentication but have a second factor method
configured are offered the choice to either perform the One-Time Code process or perform second factor authentication
instead.

As with [require_second_factor](#require_second_factor), enabling this option makes the second factor methods
available for registration in the user settings even when no access control rule uses the `two_factor` policy.

This option has no counterpart for the administrator elevation, which never skips the One-Time Code process on the
basis of second factor authentication alone.

This option can be combined with the [require_second_factor](#require_second_factor) option to make second factor
authentication both necessary and sufficient for elevation: users with a configured second factor method must perform
second factor authentication and are then never asked for a One-Time Code, while users without one perform the
One-Time Code process as normal.

The following table summarizes which process users must complete to perform a protected action depending on these two
options:

|          Configuration          |         User With a Second Factor Method         | User Without a Second Factor Method |
| :-----------------------------: | :----------------------------------------------: | :---------------------------------: |
|      both options disabled      |                  One-Time Code                   |            One-Time Code            |
|  `skip_second_factor` enabled   | One-Time Code _or_ Second Factor Authentication  |            One-Time Code            |
| `require_second_factor` enabled | Second Factor Authentication _and_ One-Time Code |            One-Time Code            |
|      both options enabled       |           Second Factor Authentication           |            One-Time Code            |

### experimental_insecure_disable_remote_ip_check

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Stability and Security Notice" icon="outline/alert-octagon" >}}
This option is not recommended and is not considered supported:

1. It is experimental and may be removed at any time without notice.
2. It is insecure. It removes a defense in depth measure which limits what an attacker who obtains the session cookie
   can do with the elevation. It should only be enabled if your users regularly fail the check because their Remote IP
   changes during the elevated session.
{{< /callout >}}

By default the elevation is anchored to the Remote IP of the request which validated the One-Time Code. Any later
request which uses the elevation from a different Remote IP destroys the elevation and is forbidden. This limits what an
attacker who obtains the session cookie during the elevation can do from another network.

Some clients legitimately change their Remote IP between requests during a single elevated session. Examples include
dual-stack clients which open some connections over IPv4 and others over IPv6, and privacy relays such as iCloud
Private Relay which may use a different egress address for each connection. These users can't complete the credential
management flows.

Enabling this option ignores the Remote IP check, and logs the mismatch at the `info` level instead. The elevation
remains bound to the session, still requires the One-Time Code, and still expires after the
[elevation_lifespan](#elevation_lifespan). Consider reducing the [elevation_lifespan](#elevation_lifespan) if you enable
this option.

When [skip_second_factor](#skip_second_factor) is enabled, users who have performed second factor authentication don't
use an elevation at all. Neither the Remote IP check nor the [elevation_lifespan](#elevation_lifespan) applies to these
users, so this option has no effect on them, and reducing the [elevation_lifespan](#elevation_lifespan) doesn't limit
them.
