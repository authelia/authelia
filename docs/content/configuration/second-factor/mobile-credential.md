---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Mobile Credential"
description: "Configuring the Authelia Mobile Credential second factor method including the display name, lifespans, number length, and device attestation."
summary: ""
date: 2026-11-12T06:00:14+11:00
draft: false
images: []
weight: 103250
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Authelia supports approving sign in requests with the Authelia mobile app. The user is shown a number in the browser
and enters it in the app after unlocking their device.

See the dedicated [documentation](../../overview/authentication/mobile-credential/index.md) for an overview of how the
method works.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This method is enabled by default, but with the default [attestation](#attestation) mode of `required` users can not
register a device until the [apple](#apple) or [android](#android) lists are configured. Authelia logs a warning at
startup when this is the case and the user settings page tells the user registration is not configured.
{{< /callout >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yml"}
mobile_app:
  disable: false
  display_name: 'Authelia'
  registration_token_lifespan: '5 minutes'
  challenge_lifespan: '2 minutes'
  registration_nonce_length: 2
  sign_in_nonce_length: 2
  disable_pictures: false
  enable_approve_only: false
  disable_sign_in: false
  enforce_reauthentication: false
  enforce_biometrics: false
  attestation:
    mode: 'required'
    apple:
      - team_id: 'ABCDE12345'
        bundle_id: 'com.example.app'
        environment: 'production'
    android:
      - package_name: 'com.example.app'
        signing_certificate_digests:
          - 'ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789'
```

## Options

This section describes the individual configuration options.

### disable

{{< confkey type="boolean" default="false" required="no" >}}

Disables the Mobile Credential method. When disabled the method is not offered, registration is hidden, and none of the
associated endpoints are available.

### display_name

{{< confkey type="string" default="Authelia" required="no" >}}

The name the app shows for this server. An empty value uses the default.

### registration_token_lifespan

{{< confkey type="string,integer" syntax="duration" default="5 minutes" required="no" >}}

How long a registration QR code remains valid, and how long a registration remains valid once the app has started it.
Must be positive.

### challenge_lifespan

{{< confkey type="string,integer" syntax="duration" default="2 minutes" required="no" >}}

How long a sign in challenge remains valid. Must be positive. A value over 5 minutes is accepted but logs a warning.

### registration_nonce_length

{{< confkey type="integer" default="2" required="no" >}}

The number of characters in the number the user enters in the app when registering a device. Must be between 2 and 8.
Registration always uses a number, as it is what ties the scanned QR code to the browser session which showed it, so
`0` is a validation error. The characters are determined by the length, as described for
[sign_in_nonce_length](#sign_in_nonce_length).

### sign_in_nonce_length

{{< confkey type="integer" default="2" required="no" >}}

The number of characters in the number the user enters in the app when signing in. Must be `0` or between 2 and 8.

The number exists so the user has to look at the browser and enter what it shows, which stops them approving a request
by accident. It is not a secret. A wrong number voids the challenge and the user starts again from the browser.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A value of `0` approves sign in requests without a number: the browser asks the user to approve in the app, and the app
shows the request details with buttons to approve or deny. Approving still requires biometrics, but a user can approve a
request they did not start with a single tap, for example when someone who knows their password triggers repeated
requests. Authelia logs a warning at startup when this is configured, and halves the
[per user rate limit](../miscellaneous/server-endpoint-rate-limits.md#second_factor_app_user) for creating sign in
requests. Registration is unaffected and always uses a number.
{{< /callout >}}

The characters are determined by the length, for both registration and sign in:

- A length of 2 to 4 is decimal digits.
- A length of 5 to 8 uses the upper case [Crockford base32](https://www.crockford.com/base32.html) alphabet of digits
  and letters, which omits `I`, `L`, `O`, and `U` so that no character can be mistaken for another.

The app accepts the number in any case and with spaces, as it converts it to upper case and removes all whitespace
before signing it.

Changing this option does not affect a challenge or registration which has already started.

### disable_pictures

{{< confkey type="boolean" default="false" required="no" >}}

Stops offering the pictures sign in mode. In this mode the browser shows 3 pictures instead of a number, and the user
picks those 3 out of 12 the app shows. A blind pick matches 1 time in 220, compared to 1 in 100 for the default 2 digit
number. Like the number, the pictures are not a secret: they make the user look at the browser.

The number mode is always offered. Pictures are also not offered when [sign_in_nonce_length](#sign_in_nonce_length) is
`0`. Each device chooses its mode in the app, and the user can change it in the device settings of the portal. A sign
in uses pictures only when every one of the user's devices has chosen them, otherwise it uses a number. While pictures
are not offered a device which chose them counts as using a number, and it uses pictures again when they are offered
again.

Changing this option does not affect a challenge which has already started.

### enable_approve_only

{{< confkey type="boolean" default="false" required="no" >}}

Offers the approve only sign in mode. In this mode the browser shows no number, and the user checks the request details
in the app and approves it with biometrics, without entering a number or picking pictures.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Approve only has the same trade-off as a [sign_in_nonce_length](#sign_in_nonce_length) of `0`, but only for the users
who choose it: a user can approve a request they did not start with a single tap. A user gets it only when every one of
their devices has chosen it, so one device can not weaken sign in for another. Authelia logs a warning at startup when
this is configured, and halves the
[per user rate limit](../miscellaneous/server-endpoint-rate-limits.md#second_factor_app_user) for creating sign in
requests while a user's requests are approve only.
{{< /callout >}}

Approve only is not offered when [sign_in_nonce_length](#sign_in_nonce_length) is `0`, as every sign in is then already
approved without a number. While approve only is not offered a device which chose it counts as using a number.

Changing this option does not affect a challenge which has already started.

### disable_sign_in

{{< confkey type="boolean" default="false" required="no" >}}

Makes the app registration only. Users can register the app, see their devices in the settings, and remove them from
the settings or the app, but the app is not offered as a second factor method, Authelia creates no sign in requests for
it, and the app shows the account with sign in off. This lets an administrator roll the app out before switching sign
in on. The [disable](#disable) option still turns the whole method off.

While sign in is off a request which was created before it was switched off is never delivered to the app and expires,
and the sign in mode of a device can not be changed. Each device keeps the mode it registered with, so switching sign
in back on needs no other change and takes effect the next time the app checks for a request.

Users whose preferred method is the app are moved to another method while sign in is off, and
[default_2fa_method](../miscellaneous/introduction.md#default_2fa_method) can not be `mobile_app`.

### enforce_reauthentication

{{< confkey type="boolean" default="false" required="no" >}}

Requires every approval to be checked with biometrics or the device passcode, so a tap on an unlocked phone never
approves a sign in. Each user otherwise chooses in the app how approvals are checked: with a tap, with biometrics or the
passcode, or with biometrics only. The app keeps a separate key for each of these, and Authelia checks which key signed
an approval rather than trusting the app, refusing an approval signed by a key below the minimum and a registration
with no key at or above it.

A change takes effect for each request from the next time the app checks for it, so an approval is always checked
against the minimum the app was told when it received the request.

This is only enforced when the attestation [mode](#mode) is `required`, as only attestation proves which key requires
biometrics or the passcode. A warning is logged when it is set with any other mode, and when neither this option nor
[enforce_biometrics](#enforce_biometrics) is set.

### enforce_biometrics

{{< confkey type="boolean" default="false" required="no" >}}

Requires every approval to be checked with a strong biometric, refusing approvals with a tap or the device passcode.
Implies [enforce_reauthentication](#enforce_reauthentication). A phone without biometrics set up can not be registered.
As with [enforce_reauthentication](#enforce_reauthentication) this is only enforced when the attestation [mode](#mode) is
`required`.

### attestation

Device attestation proves to Authelia that the key was created by a genuine copy of the app on a genuine device. It is
checked once, when the device is registered.

#### mode

{{< confkey type="string" default="required" required="no" >}}

The attestation policy. The following table describes how each mode treats the format the app presents at
registration. A rejected registration is voided and the user must start again.

| Mode        | `none` | `apple-appattest` / `android-key` | Any other format |
| ----------- | ------ | --------------------------------- | ---------------- |
| `required`  | Reject | Verify, reject on failure         | Reject           |
| `preferred` | Accept | Verify, reject on failure         | Reject           |
| `none`      | Accept | Reject                            | Reject           |

Notes:

- With `preferred` a device which sends no attestation, for example a simulator or unsupported hardware, is accepted and
  recorded as not attested. If it does present an attestation which fails to verify it is rejected.
- With `preferred` or `none` Authelia logs a warning at startup. Against an attacker `preferred` is no stronger than
  `none`, as a client which can not attest simply sends no attestation. Production deployments should use `required`,
  which is what stops another app from registering its own keys to a user's account.
- With `none` attestation is not verified at all. This is intended for testing and CI. Devices registered this way are
  shown as not attested in the user settings.
- With `required` at least one identity must be present in [apple](#apple) or [android](#android) for registration to be
  available. Until the official app identities are published this is the default state: validation does not fail, but
  Authelia logs a warning at startup, registration requests are refused, and the user settings page displays that
  registration of the app is not configured on the server. Configure an identity or change the mode to resolve this.

#### apple

{{< confkey type="list(object)" required="no" >}}

The trusted iOS app identities verified with Apple App Attest. A device must present an attestation from an app that
matches one of the entries. Attestations are verified against the pinned Apple App Attestation root certificate.

##### team_id

{{< confkey type="string" required="yes" >}}

The 10 character Apple developer team identifier. Must consist of the characters `A-Z` and `0-9`.

##### bundle_id

{{< confkey type="string" required="yes" >}}

The bundle identifier of the app.

##### environment

{{< confkey type="string" default="production" required="no" >}}

The App Attest environment. Valid values are `production` and `development`.

#### android

{{< confkey type="list(object)" required="no" >}}

The trusted Android app identities verified with Android Key Attestation. Certificate chains must lead to one of the
pinned Google attestation roots, which are trusted by public key, and must not be listed in the Google attestation
revocation list. Authelia caches the revocation list for 24 hours. If it can not be refreshed the last good copy is used
for up to 7 days after which attestation fails closed, i.e. Android devices can not be registered until the list can be
retrieved.

##### package_name

{{< confkey type="string" required="yes" >}}

The Android package name of the app.

##### signing_certificate_digests

{{< confkey type="list(string)" required="yes" >}}

The SHA-256 digests of the certificates the app is signed with. At least one is required. With Play App Signing this is
the digest of the Google app signing certificate. Each digest is accepted as 64 hexadecimal characters or as 32
colon separated pairs (the formats printed by the Play Console and `apksigner`) in either case, and is normalized to
lowercase without separators.

## Examples

### Testing and CI

This configuration disables attestation so a software device can be registered. It should not be used in production.

```yaml {title="configuration.yml"}
mobile_app:
  attestation:
    mode: 'none'
```

A suite can then drive the registration with the fake device from the app repository. The registration QR text and the
numbers are read from the portal, and every command requires `--insecure-software-keys`:

```bash
pnpm fake-device register-begin "$QR" --state dev.json --insecure-software-keys
pnpm fake-device register-confirm --state dev.json --nonce "$REGISTRATION_NUMBER" --insecure-software-keys
pnpm fake-device check --state dev.json --insecure-software-keys
pnpm fake-device approve --state dev.json --nonce "$LOGIN_NUMBER" --insecure-software-keys
pnpm fake-device check --state dev.json --insecure-software-keys
pnpm fake-device deny --state dev.json --insecure-software-keys
pnpm fake-device remove --state dev.json --insecure-software-keys
```

Against a listener without TLS add `--allow-http` to `register-begin` and use the `authelia-mobile+http://` form of the QR
text. For a private certificate authority set `NODE_EXTRA_CA_CERTS` to the CA bundle.

### Own signed build

```yaml {title="configuration.yml"}
mobile_app:
  attestation:
    mode: 'required'
    apple:
      - team_id: 'ABCDE12345'
        bundle_id: 'com.example.app'
        environment: 'production'
    android:
      - package_name: 'com.example.app'
        signing_certificate_digests:
          - 'AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89'
```

## Rate Limits

The endpoints used by the app are rate limited per client IP address. See
[Server Endpoint Rate Limits](../miscellaneous/server-endpoint-rate-limits.md) for the
[mobile_app_registration](../miscellaneous/server-endpoint-rate-limits.md#mobile_app_registration),
[mobile_app_check](../miscellaneous/server-endpoint-rate-limits.md#mobile_app_check),
[mobile_app_confirmation](../miscellaneous/server-endpoint-rate-limits.md#mobile_app_confirmation), and
[second_factor_app](../miscellaneous/server-endpoint-rate-limits.md#second_factor_app) limits.
