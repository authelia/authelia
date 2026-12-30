---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Mobile App"
description: "The Authelia roadmap item for the Authelia mobile app for iOS and Android, which lets users approve sign ins with a key held in the secure hardware of their phone."
summary: "The Authelia mobile app lets users approve sign ins from their phone without relying on a third party service."
date: 2026-12-30T19:00:00+11:00
draft: false
images: []
weight: 332
toc: true
aliases:
  - /r/mobile-app
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

We're developing our own app for iOS and Android which users can use as a second factor. After a user enters their
username and password they approve the sign in on their phone, using a key which never leaves the secure hardware of the
phone. The app will be free for everyone.

The app communicates directly with Authelia, so approving a sign in doesn't rely on a third party service. It will
complement [Duo](../../../overview/authentication/push-notification/index.md) rather than replace it, as the app checks
for requests while it's open and doesn't receive push notifications.

{{< screenshots >}}
{{< figure src="accounts.png" dark="accounts-dark.png" width="260" caption="The accounts registered on the phone" alt="The Authelia mobile app listing the accounts registered with two Authelia servers" >}}
{{< figure src="number.png" dark="number-dark.png" width="260" caption="Approving a sign in with a number" alt="A sign in request in the Authelia mobile app showing the site, IP address, and browser with an entry for the number shown in the browser" >}}
{{< figure src="pictures.png" dark="pictures-dark.png" width="260" caption="Approving a sign in with pictures" alt="A sign in request in the Authelia mobile app with twelve pictures of which the user picks the three shown in the browser" >}}
{{< /screenshots >}}

_These screenshots are from a development version of the app and may change before it's released._

## Stages

This section represents the stages involved in implementation of this feature. The stages are either in order of
implementation due to there being an underlying requirement to implement them in this order, or in their likely order
due to how important or difficult to implement they are.

### Registration

{{< roadmap-status stage="in-progress" >}}

Users register their phone by scanning a QR code in their settings, with nothing to type. The QR code can only be used
once, expires after a few minutes, and is only shown after the user verifies their identity.

The phone creates its own keys in the Secure Enclave or Android Keystore, and Authelia only stores the public keys.
There's no shared secret like there is with a
[One-Time Password](../../../overview/authentication/one-time-password/index.md).

#### Verification in Both Directions

Authelia and the phone verify each other. The phone signs every request it makes, and Authelia creates a key for each
registration which it uses to sign its responses. The QR code identifies the key which signs the first response, so
someone who can intercept the connection of the phone can't substitute their own, and the app refuses to act on any
response which isn't signed by the expected key.

#### Multiple Registrations

Users can register several phones, which they can rename and remove in their settings. A single app can also hold several
accounts from one or more Authelia servers, and every registration has its own keys.

### Approving a Sign In

{{< roadmap-status stage="in-progress" >}}

The app shows the site the user is signing in to, the IP address and browser the request came from, and when it was
requested. The user can deny the request, or approve it by matching what the browser shows:

- A number, which is 2 digits by default. Administrators can require up to 8 characters.
- Three pictures, which the user picks out of twelve.

Matching prevents a user from approving a request they didn't start by accident, and a wrong answer voids the request.
Administrators can also allow users to approve a request without matching anything, though we don't recommend it.

### Approval Checks

{{< roadmap-status stage="in-progress" >}}

Users choose how the phone checks it's them before each approval: biometrics only, biometrics or the screen lock, or just
a tap. Administrators can require a minimum.

Each choice uses a different key and the check is performed by the secure hardware of the phone, so Authelia verifies
which key signed the approval rather than trusting the app.

The app itself can also be locked with biometrics or the screen lock.

{{< screenshots >}}
{{< figure src="settings.png" dark="settings-dark.png" width="260" caption="Choosing how approvals are checked" alt="The Authelia mobile app settings with the app lock, approval check, and sign in confirmation options" >}}
{{< /screenshots >}}

### Attestation

{{< roadmap-status stage="in-progress" >}}

Apple App Attest and Android Key Attestation prove during registration that the keys were created by a genuine copy of
the app on a genuine device. This is required by default.

### Post-Quantum Keys

{{< roadmap-status stage="in-progress" >}}

Users can choose to use [post-quantum](../../../overview/security/post-quantum-cryptography.md) ML-DSA keys for new
registrations. Both the phone and Authelia then use them to sign everything they exchange after the registration has
started. This needs a phone which can create these keys in its secure hardware, which requires at least iOS 26 or Android
17. Other phones use ECDSA with the P-256 curve.

This doesn't apply to the attestation, which uses the algorithms chosen by Apple and Google.

### Release

{{< roadmap-status >}}

Publish the app for iOS and Android, along with the version of Authelia which supports it.
