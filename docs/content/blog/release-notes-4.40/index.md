---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "4.40: Release Notes"
description: "Authelia 4.40 release notes covering signing in with external accounts, AI agent access, user management, and the important changes for administrators."
summary: "Authelia 4.40 has been released and the following is a guide on what's new and what to check before you upgrade."
date: 2026-12-28T00:00:00+11:00
draft: true
weight: 50
categories: ["News", "Release Notes"]
tags: ["releases", "release-notes"]
contributors: ["James Elliott"]
pinned: false
homepage: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Authelia [4.40](https://github.com/authelia/authelia/releases/tag/v4.40.0) is released! Users can now sign in with accounts
they already have elsewhere, administrators can manage users from the portal, and AI agents can be given access of their own.

## Before You Upgrade

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
This section is important to read for all users who are upgrading, especially those who are automatically upgrading.
{{< /callout >}}

- **Every user is signed out by the upgrade** and has to sign in again.
- **The database schema is upgraded.** Make a backup first.
- **Some unusual URLs are now rejected**, which may affect an application behind your proxy.
- **The `SIGHUP` signal now reloads Authelia.** If you use it to rotate logs, change it to `SIGUSR1`.
- **OpenID Connect 1.0 has breaking changes.** Applications which use an `http` redirect URI or signed client assertions are the
  most likely to be affected.

The [4.40.0 upgrade guide](../../configuration/prologue/migration.md#4400) explains each of these and what to do about it.

## On This Page

- [Sign In With External Accounts](#sign-in-with-external-accounts)
- [OpenID Connect 1.0](#openid-connect-10)
- [AI Agents](#ai-agents)
- [User Management](#user-management)
- [Sessions](#sessions)
- [Recovery Codes](#recovery-codes)
- [Proxies and Access Control](#proxies-and-access-control)
- [Other Improvements](#other-improvements)

---

## Sign In With External Accounts

Users can sign in to Authelia with an account from any OpenID Connect 1.0 provider, or from Discord, GitHub, or Plex. This was
one of our most requested features.

Each user links their external account to their existing Authelia account once. Authelia never creates users this way, and never
matches accounts by email address, so an external account can't be used to take over somebody else's.

See the [External Identity](../../integration/external-identity/introduction.md) guides to get started, including guides for
[Google](../../integration/external-identity/google.md) and
[Microsoft Entra ID](../../integration/external-identity/microsoft-entra-id.md).

---

## OpenID Connect 1.0

This is the largest update to our OpenID Connect 1.0 Provider so far.

### Signing Out

Applications can now ask Authelia to sign the user out, and Authelia can tell applications when the user has signed out. We
support RP-Initiated, Back-Channel, and Front-Channel Logout as well as Session Management. See the
[sessions guide](../../integration/openid-connect/openid-connect-1.0-sessions.md) for which to use.

### Tokens Which Can't Be Stolen as Easily

Tokens can be bound to a key held by the application using
[DPoP](../../integration/openid-connect/oauth-2.0-demonstrating-proof-of-possession.md) or
[mutual TLS](../../integration/openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md), so a stolen token is
no use by itself.

### Security Profiles

The [FAPI 1.0 and FAPI 2.0](../../integration/openid-connect/security-profiles.md) security profiles, which are used by banks
and other high-risk services, can be applied to individual clients. We run the OpenID Foundation's conformance tests for these
ourselves and pass them. They have not been certified.

---

## AI Agents

An AI agent can now act for a user without being given their password. The agent has its own tokens, asks the user for consent,
and can be limited to only the APIs it needs using
[Token Exchange](../../integration/openid-connect/oauth-2.0-token-exchange.md). It can also use applications behind your proxy
under your existing access control rules.

The new [AI Agents guide](../../integration/openid-connect/ai-agents.md) covers this from start to finish, including what does
and doesn't work with MCP servers today, and how to stop an agent.

---

## User Management

Administrators can create, edit, and delete users from the portal or the
[command line](../../reference/cli/authelia/authelia_users.md), with both the file and LDAP backends. This is an experimental
feature and is disabled by default. See the [administration](../../configuration/miscellaneous/administration.md) options to
enable it.

If your directory marks a user as needing a new password, Authelia can now make them
[change it](../../configuration/first-factor/introduction.md#required_attribute) before they finish signing in.

---

## Sessions

Sessions have been rewritten:

- They're stored in your database when you don't use Redis, so restarting Authelia no longer signs everyone out.
- [Redis Cluster](../../configuration/cache/redis-cluster.md) is supported.
- The cookie used by the portal is no longer shared with your other applications, and requests which change something are
  protected against forgery.
- A session can be [tied to the IP address](../../configuration/session/introduction.md#anchor_remote_ip) it started from.

---

## Recovery Codes

Users who lose their phone or security key can sign in with one of ten single-use
[recovery codes](../../reference/guides/recovery-codes.md), which they generate in advance from their settings.

---

## Proxies and Access Control

- A user who isn't allowed to open an application sees an access denied page with the option to switch user, rather than an
  error from your proxy.
- Any user attribute can be [sent to your applications](../../configuration/miscellaneous/server-endpoints-authz.md#headers) as
  a header.
- URLs which applications may interpret differently are rejected, which can be adjusted with
  [URI parsers](../../configuration/definitions/uri-parsers.md).
- The [trusted_proxies](../../configuration/miscellaneous/server.md#trusted_proxies) option ignores proxy headers from anywhere
  other than your proxy.

---

## Other Improvements

- The configuration can be [reloaded](../../configuration/methods/files.md) without restarting Authelia.
- The configuration can be written in TOML or JSON as well as YAML.
- Passkeys are offered by the browser when the user selects the username field.
- Passkeys can be shared between domains using
  [related origins](../../configuration/second-factor/webauthn.md#relying_parties).
- Users are emailed the reason when the new password they chose during a password reset is rejected.
- Users are told how long to wait when they've made too many attempts.
- Email can be sent through a SOCKS5 proxy.
- Authelia retries the connection to an LDAP server which isn't available at startup.
