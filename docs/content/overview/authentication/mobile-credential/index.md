---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Mobile Credential"
description: "An overview of Authelia's Mobile Credential second factor method which lets users approve sign in requests in the Authelia mobile app by matching a number."
summary: "Authelia provides a mobile app second factor method where the user approves a sign in by entering the number shown in the browser."
date: 2026-11-12T06:00:14+11:00
draft: false
images: []
weight: 255
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The Mobile Credential is a second factor method similar to [Duo / Mobile Push](../push-notification/index.md) which is
provided by Authelia itself and does not rely on a third party service. The user approves a sign in request in the
Authelia mobile app by entering the number which is shown in the browser.

The method is enabled by default. See the [configuration documentation](../../../configuration/second-factor/mobile-credential.md)
for the options, including the attestation settings which are required before devices can be registered.

## Registration

1. In the settings, open the two-factor authentication section and add a device. This requires an
   [elevated session](../../../configuration/identity-validation/elevated-session.md).
2. The portal shows a QR code. Scan it with the app, which tells the app which server to talk to. There is no number
   to type.
3. Once the app has started the registration the portal hides the QR code and shows that a phone is registering.
4. Confirm on the phone as the app asks.
5. The portal shows the name and model of the device that registered, with a button to remove it, and the device
   appears in the list.

The QR code is single use, expires after a few minutes, and is only shown to a session which has passed the elevated
session check. It is what ties the phone to the browser, so treat it like a password while it is on screen: anyone who
captures it, for example from a photo or a shared screen, and scans it before you do can register their own phone to
your account. The portal shows which device registered so that a phone you do not recognize stands out; if you see
one, remove it straight away.

Each registration creates several keys. The app creates up to three approval keys, which sign approvals, and a device
transport key which signs every request the app makes. Each approval key is checked a different way every time it is
used: the device key with biometrics, the device reauthentication key with biometrics or the device passcode, and the
device presence key with a tap. The app creates each one the phone supports. All of them are held in the Secure Enclave
or Android Keystore, and Authelia stores only their public keys.

Authelia creates two keys of its own. The first, a registration key, is created with the QR code, which carries its
thumbprint. It signs only the first response to the app, and the app accepts that response only if it is signed by the
key the QR code names. As the QR code reaches the phone through the browser rather than the phone's own connection, an
attacker in that connection can not substitute their own key. Authelia deletes the registration key as soon as the app
starts the registration, or when the QR code expires or is cancelled.

The second, a server key, is created when the app starts the registration, and is sent to the app in that first signed
response. It signs every later response the app acts on for that device, no other device shares it, and the app refuses
any response not signed by it. Authelia stores both private keys encrypted with the
[storage encryption key](../../../configuration/storage/introduction.md#encryption_key), deletes the server private key
if the registration does not complete, and deletes it with the device when the device is removed. Registering the
device again replaces it.

### Post-Quantum Keys

Every key of a registration, the phone's keys and the server key, uses the same algorithm. The app sends the algorithms
it supports in order of preference when it starts the registration, and Authelia uses the first one it supports:

- `ES256`: ECDSA with the P-256 curve.
- `ML-DSA-65` and `ML-DSA-87`: the post-quantum ML-DSA signature algorithm, which is designed to resist attacks by
  quantum computers.

The algorithm is fixed for the life of the registration. A phone which registered with `ES256` keeps using it, and the
way to move it to a post-quantum key is to remove the device and register it again with an app which prefers ML-DSA.

ML-DSA signatures are much larger than ECDSA ones, so the requests the app makes carry headers of up to about 7 KB. The
server [read buffer](../../../configuration/prologue/common.md#read) must be at least 8 KB, which the default is, and any
proxy in front of Authelia must allow header lines of at least 8 KB, and should allow 16 KB. See the
[proxy integration](../../../integration/proxies/introduction.md#header-size) documentation.

Where the platform supports it, the app also attests to the server that the keys were made by the genuine app on a
genuine device.

## Signing In

1. Enter the username and password and choose the app method.
2. The portal shows a number.
3. Open the app. It checks for a pending request when opened, when brought to the foreground, and when refreshed. There
   are no push notifications.
4. The app shows the details of the request: the site, the client IP address, and the browser. Enter the number shown in
   the browser and approve, or deny the request. The app checks it is the user as described in
   [Approval Checks](#approval-checks).
5. The browser notices the approval and continues to the original destination.

## Number Matching

The number has between 2 and 8 characters depending on the
[sign_in_nonce_length](../../../configuration/second-factor/mobile-credential.md#sign_in_nonce_length) option. By
default it is 2 digits. A number of 2 to 4 characters is digits only, and a number of 5 to 8 characters also uses
unambiguous upper case letters. The app accepts the number in any case and with spaces. The number makes the user look at the browser and enter what it shows, so they can
not approve a request they did not start by accident, as the number is only visible to the browser which made the
request.

Each challenge allows exactly one attempt. Entering the wrong number, a bad signature, or any other failure voids the
challenge and the user starts again from the browser.

Sign in can be configured to approve without a number, in which case the browser asks the user to approve the request
in the app. This is not recommended, as a user can then approve a request they did not start with a single tap.

Only the browser session which created a challenge can use its approval, and an approval can only be used once.

## Picture Matching

Instead of a number, a sign in can show 3 pictures in the browser, and the user picks those 3 out of the 12 pictures
the app shows. A wrong pick voids the challenge, as a wrong number does. Pictures can be turned off with the
[disable_pictures](../../../configuration/second-factor/mobile-credential.md#disable_pictures) option.

## Approve Only

If the administrator enables it with the
[enable_approve_only](../../../configuration/second-factor/mobile-credential.md#enable_approve_only) option, a user can
choose to sign in without matching anything: the browser asks them to approve the request in the app, and the app shows
the request details with buttons to approve or deny. This is not recommended, as a user can then approve a request they
did not start with a single tap.

## Choosing How to Sign In

Each device has a sign in mode: a number, pictures, or approve only. The app sends the user's preferred modes when the
device is registered and Authelia uses the first one it offers, or a number. The user can change the mode in the app or
in the device settings of the portal. A sign in uses pictures or approve only only when every one of the user's devices
has chosen the same mode, otherwise it uses a number.

## Approval Checks

The user chooses in the app how each approval is checked: with a tap, with biometrics or the device passcode, or with
biometrics only. Each choice uses its own approval key, whose check is enforced by the phone's secure hardware, and each
approval tells Authelia which key signed it.

An administrator can require a minimum with the
[enforce_reauthentication](../../../configuration/second-factor/mobile-credential.md#enforce_reauthentication) and
[enforce_biometrics](../../../configuration/second-factor/mobile-credential.md#enforce_biometrics) options. The app is
told the minimum when it registers and every time it checks for a request, and uses the stricter of the minimum and the
user's choice. Authelia refuses an approval below the minimum, and refuses to register a phone which can not meet it.
The minimum is only enforced when the attestation
[mode](../../../configuration/second-factor/mobile-credential.md#mode) is `required`, as only attestation proves how each
key is checked.

## Registration Only

An administrator can let users register the app without using it to sign in, with the
[disable_sign_in](../../../configuration/second-factor/mobile-credential.md#disable_sign_in) option. Users can still
register the app, see their devices in the settings, and remove them, but the app is not offered when signing in and the
app shows the account with sign in off. When sign in is switched on the app picks it up the next time it checks, and
each device keeps the sign in mode it registered with.

## Authentication Method References

Signing in with the app reports the `pop`, `mfa`, and `mca` values, plus `hwk` for an attested device or `swk` for one
which is not, plus `user` when the device is attested and the approval was checked with biometrics or the device
passcode. See
[Authentication Method References](../../../reference/guides/authentication-method-references.md).

## Device Management

The settings list the registered devices with the name, model, platform, when it was registered, and when it was last
used. Each device shows its attestation status: the verified app identity, or that the device is not attested (for
example when the [mode](../../../configuration/second-factor/mobile-credential.md#mode) is `preferred` or `none`).

An elevated session is required to rename or remove a device. A user can also remove a device from within the app.
Removing a device deletes its credential and immediately stops it from being able to approve any request. The app
removes the account from the phone even when it can not reach Authelia, and only counts the device as removed from
Authelia when Authelia's signed answer confirms it. Otherwise it asks the user to also remove the device in the
settings.

## Frequently Asked Questions

### Why can't I add a device?

With the default configuration the attestation mode is `required` and no trusted app identities are configured, so
registration is not available and the settings page says so. An administrator must configure the
[apple](../../../configuration/second-factor/mobile-credential.md#apple) or
[android](../../../configuration/second-factor/mobile-credential.md#android) identities, or change the
[mode](../../../configuration/second-factor/mobile-credential.md#mode).

### Why doesn't the app show my request?

The app only checks when it is opened, brought to the foreground, or refreshed. Open the app, and pull to refresh if the
request is not shown. A request expires after the [challenge_lifespan](../../../configuration/second-factor/mobile-credential.md#challenge_lifespan).
