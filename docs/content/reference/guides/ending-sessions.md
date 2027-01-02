---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Ending Sessions"
description: "A reference guide on what ends an Authelia session, including which browsers, devices, and applications are signed out by each action and which keep their access."
summary: "This section contains reference documentation for how Authelia sessions are ended."
date: 2026-12-27T00:00:00+11:00
draft: false
images: []
weight: 220
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

This guide describes what happens when a user signs out of Authelia, and everything else which can end a session. It's
written for users and administrators. See the
[OpenID Connect 1.0 Sessions](../../integration/openid-connect/openid-connect-1.0-sessions.md) guide for the technical
details of how applications are notified.

## What Can End

Three separate things can end, and most actions only end some of them:

1. **The browser you're using.** Each browser which signs in to Authelia has its own session.
2. **Your other browsers and devices.** Each has a session of its own, so signing out in one leaves the others signed in.
3. **Applications with offline access.** These are applications you permitted to keep working while you're not signed in,
   for example one which synchronizes files or email in the background. Only an application which uses OpenID Connect 1.0
   or OAuth 2.0 can have offline access, and Authelia asks for your permission before granting it.

Signing out doesn't end offline access, as working while you're signed out is its purpose. To end it as well, choose to
**sign out everywhere**. Every action below which ends offline access also makes Authelia forget the consent you chose to
have remembered, so each application has to ask for your permission again. This doesn't happen when offline access only
expires, or when an application gives it up itself. See [ADR4](../architecture-decision-log/4.md) for the reasons behind
this.

## What Each Action Ends

### Actions You Take

|                     What you do                     |  This browser   |           Your other browsers and devices           |     Applications with offline access      |
| :-------------------------------------------------: | :-------------: | :-------------------------------------------------: | :---------------------------------------: |
|              Sign out, or switch user               |   Signed out    |                   Stay signed in                    |                Keep access                |
|   Confirm a sign out requested by an application    |   Signed out    |                   Stay signed in                    |                Keep access                |
|               Sign Out Other Sessions               | Stays signed in |                     Signed out                      |                Keep access                |
|               **Sign Out Everywhere**               |   Signed out    |                     Signed out                      |              **Lose access**              |
|                Change your password                 | Stays signed in |                     Signed out                      |                Keep access                |
|  **Change your password and sign out everywhere**   |   Signed out    |                     Signed out                      |              **Lose access**              |
| Reset your password, without a second factor method |    No change    |                     Signed out                      |              **Lose access**              |
|  Reset your password, with a second factor method   |    No change    | Stay signed in, see [below](#resetting-a-password)  | Keep access until you sign out everywhere |
|        Add or remove a second factor method         | Stays signed in | Stay signed in, and you're offered to sign them out |                Keep access                |
|          Remove a linked external account           | Stays signed in |   Signed out if they signed in with that account    |                Keep access                |

You can find Sign Out Other Sessions and Sign Out Everywhere by opening the settings and selecting Security.

If you see a warning about signing out your other sessions after removing a linked external account, some of them may still
be signed in. Use Sign Out Other Sessions to end them.

When Authelia is configured for more than one domain, each domain has its own session in the same browser. Signing out
only ends the session for the domain you sign out of, and counts the others as other sessions.

### Actions an Administrator Takes

|                 What the administrator does                  |                The user's browsers and devices                 | Applications with offline access |
| :----------------------------------------------------------: | :------------------------------------------------------------: | :------------------------------: |
|                           Sign Out                           |                           Signed out                           |           Keep access            |
|                   **Sign Out Everywhere**                    |                           Signed out                           |         **Lose access**          |
|                         Set Password                         |                           Signed out                           |           Keep access            |
|           **Set Password and Sign Out Everywhere**           |                           Signed out                           |         **Lose access**          |
|                     **Delete the user**                      |                           Signed out                           |         **Lose access**          |
| **Disable or remove the user in the authentication backend** | Signed out [within a few minutes](#disabled-and-removed-users) |         **Lose access**          |
|        Edit the user, or send a password reset email         |                         Stay signed in                         |           Keep access            |

A user who is only signed out can sign in again straight away. To prevent it, change their password as well or disable
them.

Deleting a user with the command line does the same, and applications are asked to sign the user out within a minute. The
exception is when the sessions are stored in the memory of Authelia, which is when
[storage](../../configuration/session/introduction.md#storage) is `cache` and no cache is configured. The command line
can't reach those, so it ends offline access straight away, and the user's browsers and devices are signed out in the same
way as a [disabled user](#disabled-and-removed-users).

### Ending Automatically

|                                 What happens                                  |   What is signed out    | Applications with offline access  |
| :---------------------------------------------------------------------------: | :---------------------: | :-------------------------------: |
|          The session reaches its [inactivity] or [expiration] limit           |      That browser       |            Keep access            |
|          The remote IP changes when [anchor_remote_ip] is configured          |      That browser       |            Keep access            |
|                  The user signs in again in the same browser                  | The session it replaces |            Keep access            |
|       The user signs out of the [external provider] they signed in with       | The sessions it reports |            Keep access            |
|              An application reaches its [refresh_token_maximum]               |         Nothing         | **That application loses access** |
| An application doesn't refresh its access within the [refresh_token] lifespan |         Nothing         | **That application loses access** |
|             A refresh token which was already used is used again              |         Nothing         | **That application loses access** |

A refresh token is what an application uses to keep its access. As each one can only be used once, one being used again
is a sign that it was stolen, see
[refresh_token_grace_period](../../configuration/identity-providers/openid-connect/provider.md#refresh_token_grace_period).

## Which Action To Choose

|                           Situation                            |                  What to do                  |
| :------------------------------------------------------------: | :------------------------------------------: |
|                Finished using a shared computer                |                   Sign out                   |
|            Left another browser or device signed in            |           Sign Out Other Sessions            |
| Lost a device, or somebody else may have access to the account | Change your password and sign out everywhere |
|  Lost a device, and only the applications on it are a concern  |             Sign Out Everywhere              |
|                Somebody leaves the organization                |          Disable or delete the user          |
|   An administrator suspects a user's account is compromised    |     Set Password and Sign Out Everywhere     |

It isn't possible to end the access of a single application from the settings. Sign out everywhere, then sign in again to
the applications you want to keep using.

## What Happens in Applications

|   How the application uses Authelia    |                                    What happens when the session ends                                     |
| :------------------------------------: | :-------------------------------------------------------------------------------------------------------: |
|            Through a proxy             |                  The next request to the application requires the user to sign in again                   |
|           OpenID Connect 1.0           | The application is asked to sign the user out when it supports this, and can no longer refresh its access |
| OpenID Connect 1.0 with offline access |   The application is asked to sign the user out when it supports this, and can still refresh its access   |

Applications often keep a session of their own which Authelia can't end. An application which isn't notified, or which
ignores the notification, may show you as signed in until its own session ends. Sign out of the application itself if
this matters, particularly on a shared computer.

An application may also continue to use the access token it already has until it expires, which is 1 hour after it was
issued by [default](../../configuration/identity-providers/openid-connect/provider.md#access_token). Signing out
everywhere revokes these as well, though an application which checks the token itself rather than asking Authelia may not
notice.

If you signed in using an external provider, signing out of Authelia only signs you out of that provider when the
administrator has configured it to. Signing out of the provider signs you out of Authelia and its applications only if the provider notifies Authelia. See
[Signing Out](../../configuration/first-factor/external-identity.md#signing-out).

## Specific Behavior

### Resetting a Password

A password reset only proves that somebody can read the email of the user, so what it ends depends on what else protects
the account:

- A user without a second factor method is signed out of their other browsers and devices, and their applications lose
  offline access.
- A user with a second factor method isn't signed out anywhere, and is offered to sign in and sign out everywhere. They're
  asked for their second factor before it takes effect.
- When Authelia can't determine if the user has a second factor method, the password is still changed but the user isn't
  signed out anywhere, and is warned about it.

For the same reason a user with a second factor method must use it to change their password, to Sign Out Other Sessions,
and to Sign Out Everywhere. A method the administrator has disabled doesn't count.

### Disabled and Removed Users

Authelia checks every 5 minutes whether users with an OpenID Connect 1.0 session or a refresh token still exist and are
enabled in the [authentication backend](../../configuration/first-factor/introduction.md):

- The first time a user isn't found all of their sessions are ended. Their applications can't refresh their
  access from the moment Authelia can no longer find the user.
- After 3 checks in a row, which takes about 15 minutes, their applications lose offline access permanently. Before then
  the applications regain it if the user is enabled again.

A failure to reach the authentication backend never counts as a user being disabled. When 3 or more users are missing and
none are found, Authelia suspects a problem with the configuration of the authentication backend. Those users are still
signed out, but their applications don't lose offline access permanently until a check finds at least one user.

A user without an OpenID Connect 1.0 session or a refresh token is instead signed out the next time they use their session
and their details are refreshed.

Both depend on the [refresh_interval](../../configuration/first-factor/introduction.md#refresh_interval), and neither
happens when it's `disable`.

### Sessions Which End by Themselves

When a session ends because it expired, was inactive, or was replaced, applications which use OpenID Connect 1.0 are
notified within about 5 minutes rather than straight away.

## Related Configuration

- [inactivity], [expiration], and [remember_me](../../configuration/session/introduction.md#remember_me) control how long
  a browser stays signed in.
- [refresh_token] and [refresh_token_maximum] control how long an application can have offline access. By default it must
  be authorized again after 90 days.
- [backchannel_logout_uri](../../configuration/identity-providers/openid-connect/clients.md#backchannel_logout_uri)
  allows an application to be notified when a session ends.

[external provider]: ../../configuration/first-factor/external-identity.md#signing-out
[inactivity]: ../../configuration/session/introduction.md#inactivity
[expiration]: ../../configuration/session/introduction.md#expiration
[anchor_remote_ip]: ../../configuration/session/introduction.md#anchor_remote_ip
[refresh_token]: ../../configuration/identity-providers/openid-connect/provider.md#refresh_token
[refresh_token_maximum]: ../../configuration/identity-providers/openid-connect/provider.md#refresh_token_maximum
