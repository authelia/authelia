---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Get started"
description: "Pick how you want to run Authelia and this guide gives you every file and command for a working deployment you can copy and run."
summary: "An adaptive guide that builds a working Authelia deployment for the choices you make: proxy, storage, users and sessions."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 120
toc: true
aliases:
  - '/docs'
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Pick how you want to run _Authelia_ and this guide adapts: every file and command below is written for your choices and
your values, so you can copy each one and run it in order. Your picks are kept in this browser, and the address bar
updates so you can share or bookmark a setup.

{{< gs-picker >}}

## What you'll end up with

A folder holding everything for one host, started with Docker Compose:

- **Traefik** as the proxy, serving `https` with a locally generated certificate and asking _Authelia_ about every
  request to a protected site.
- **Authelia** at <code>https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}</code>.
- **A protected example site** at <code>https://secure.{{< sitevar name="domain" nojs="example.com" >}}</code> you can log in to.

{{< gs-when storage="sqlite" >}}
- **SQLite** storage in a file next to the configuration, which suits a single instance.
{{< /gs-when >}}

{{< gs-when storage="postgres" >}}
- **PostgreSQL** for storage.
{{< /gs-when >}}

{{< gs-when storage="mysql" >}}
- **MySQL** for storage.
{{< /gs-when >}}

{{< gs-when users="file" >}}
- **A users file** holding your account, which _Authelia_ reloads when it changes.
{{< /gs-when >}}

{{< gs-when users="lldap" >}}
- **LLDAP** holding your account, with its web interface at
  <code>https://lldap.{{< sitevar name="domain" nojs="example.com" >}}</code>.
{{< /gs-when >}}

{{< gs-when users="openldap" >}}
- **OpenLDAP** with the rfc2307bis schema holding your account, in an `admins` group.
{{< /gs-when >}}

{{< gs-when ldapui="phpldapadmin" >}}
- **phpLDAPadmin** to manage the directory at <code>https://ldap.{{< sitevar name="domain" nojs="example.com" >}}</code>, behind
  _Authelia_. Log in to it as <code>cn=admin,{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}</code> with
  the password in `secrets/OPENLDAP_ADMIN_PASSWORD`.
{{< /gs-when >}}

{{< gs-when ldapui="lam" >}}
- **LDAP Account Manager** to manage the directory at <code>https://ldap.{{< sitevar name="domain" nojs="example.com" >}}</code>,
  behind _Authelia_. Log in to it as `admin` with the password in `secrets/OPENLDAP_ADMIN_PASSWORD`; the password for
  its own settings is in `secrets/lam.env`.
{{< /gs-when >}}

{{< gs-when sessions="internal" >}}
- **Sessions** kept by _Authelia_ itself, which suits a single instance.
{{< /gs-when >}}

{{< gs-when sessions="redis" >}}
- **Redis** for sessions, so they survive restarts and can be shared by more than one instance.
{{< /gs-when >}}

## Steps

### Prerequisites

You need a Linux host (or a virtual machine) with [Docker Engine](https://docs.docker.com/engine/install/) and the
Docker Compose plugin, `bash`, and ports `80` and `443` free on it. Run everything as a user who can use Docker.

_Authelia_ is only ever served over `https`, even for testing; this guide makes a certificate for you. Read the
[Proxy Integration Important Notes](../proxies/introduction.md#important-notes) before adapting it to a different
proxy.

### Create the folders, secrets and certificate

Make an empty folder, change into it, save the following as `setup.sh`, and run `bash setup.sh`. It creates the
folders, generates every secret into `secrets/` using the _Authelia_ image, and makes a certificate for your domain. It
asks once for the password you'll log in with. It stops at the first problem, and it's safe to run again: anything that
already exists is kept, so start from an empty folder if you change your domain or choices.

{{< gs-file name="setup" >}}

### Write the files

Save each of the following at the path in its title, relative to the folder.

{{< gs-file name="compose" >}}

{{< gs-file name="traefik" >}}

{{< gs-file name="lldap-user" >}}

{{< gs-file name="lldap-authelia" >}}

{{< gs-file name="configuration" >}}

### Start it

Save the following as `start.sh` and run `bash start.sh`. It adds your hostnames to `/etc/hosts` so this machine can
reach them (it asks for your password through `sudo`), then starts everything. To reach them from another machine,
point the same names at this host in its hosts file or your DNS.

{{< gs-file name="start" >}}

Run `docker compose ps` to check every service is running, and `docker compose logs authelia` if one isn't.

### Log in

Open <code>https://secure.{{< sitevar name="domain" nojs="example.com" >}}</code>. Your browser warns about the certificate
because it was made locally; accept it once for each hostname. You're sent to _Authelia_: log in as
<code>{{< gs-value name="username" >}}</code> with the password you chose, and you're returned to the example site.

Registering a second factor sends a one-time code by email. This guide writes those messages to
`authelia/notification.txt` instead of sending them, so read the code from that file:

```bash
cat authelia/notification.txt
```

## Moving to Production

This guide gets you running; before you rely on it:

1. Replace the local certificate: use a certificate your browsers trust, for example from Let's Encrypt.
2. Configure the [SMTP notifier](../../configuration/notifications/smtp.md) in place of the file notifier so codes and
   password resets reach your users by email.
3. Keep every secret in [secrets](../../configuration/methods/secrets.md) as this guide does, and back up the
   `secrets/` folder: the storage encryption key can't be recovered.
4. Spend time understanding [access control](../../configuration/security/access-control.md) and granularly configure it
   to your requirements.
5. Review the [Security Measures](../../overview/security/measures.md) and
   [Threat Model](../../overview/security/threat-model.md) documentation.
6. Ensure you have reviewed the [Forwarded Headers](../proxies/forwarded-headers/index.md) documentation to ensure your
   proxy is not allowing insecure headers to be passed to _Authelia_.
7. Review the other [Configuration Options](../../configuration/prologue/introduction.md), the
   [Deployment Documentation](../deployment/introduction.md) and the
   [Frequently Asked Questions](../../reference/guides/frequently-asked-questions.md).
