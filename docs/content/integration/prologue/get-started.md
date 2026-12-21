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

{{< gs-when certificates="letsencrypt" >}}
{{< callout context="note" title="Let's Encrypt" icon="outline/info-circle" >}}
Let's Encrypt gets certificates your browsers already trust. It needs a public domain you control, with the names this
guide uses pointing at this machine in public DNS, and ports 80 and 443 reachable from the internet. Without those, pick
Self-Signed. Let's Encrypt has [rate limits](https://letsencrypt.org/docs/rate-limits/) on new certificates for the same
names, so try other choices with Self-Signed first. On Docker, when you start again in a new folder with the same proxy,
copy its certificates across: `data/traefik` for Traefik, `data/letsencrypt` for NGINX or Envoy. On bare-metal they stay
on the host.
{{< /callout >}}
{{< /gs-when >}}

{{< gs-when deployment="docker" >}}
A folder holding everything for one host, started with Docker Compose:
{{< /gs-when >}}

{{< gs-when deployment="bare-metal" >}}
Everything installed on one host from your system's packages and run as its services, set up from a folder of files
you can change and apply again:
{{< /gs-when >}}

{{< gs-when proxy="traefik" >}}
- **Traefik** as the proxy, serving `https` and asking _Authelia_ about every request to a protected site.
{{< /gs-when >}}

{{< gs-when proxy="caddy" >}}
- **Caddy** as the proxy, serving `https` and asking _Authelia_ about every request to a protected site.
{{< /gs-when >}}

{{< gs-when proxy="nginx" >}}
- **NGINX** as the proxy, serving `https` and asking _Authelia_ about every request to a protected site.
{{< /gs-when >}}

{{< gs-when proxy="envoy" >}}
- **Envoy** as the proxy, serving `https` and asking _Authelia_ about every request to a protected site.
{{< /gs-when >}}

{{< gs-when certificates="local" >}}
- **A self-signed certificate** made on this machine, which browsers warn about until you accept it.
{{< /gs-when >}}

{{< gs-when proxy="traefik,caddy" certificates="letsencrypt" >}}
- **Certificates from Let's Encrypt**, requested and renewed by the proxy itself.
{{< /gs-when >}}

{{< gs-when deployment="docker" proxy="nginx,envoy" certificates="letsencrypt" >}}
- **Certificates from Let's Encrypt**, requested by [certbot](https://certbot.eff.org/) when you start and renewed by a
  script you run on a schedule.
{{< /gs-when >}}

{{< gs-when install="debian,arch" proxy="nginx" certificates="letsencrypt" >}}
- **Certificates from Let's Encrypt**, requested by [certbot](https://certbot.eff.org/) when you start and renewed by
  its own timer.
{{< /gs-when >}}

{{< gs-when install="nixos" proxy="nginx" certificates="letsencrypt" >}}
- **Certificates from Let's Encrypt**, requested and renewed by NixOS's ACME module.
{{< /gs-when >}}

{{< gs-when install="freebsd" proxy="nginx" certificates="letsencrypt" >}}
- **Certificates from Let's Encrypt**, requested by [certbot](https://certbot.eff.org/) when you start and renewed by
  `periodic` every week.
{{< /gs-when >}}
- **Authelia** at <code>https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}</code>.
- **A protected example site** at <code>https://secure.{{< sitevar name="domain" nojs="example.com" >}}</code> you can log in to.

{{< gs-when storage="sqlite" >}}
- **SQLite** storage in a single file, which suits a single instance.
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

{{< gs-when deployment="docker" users="openldap" >}}
- **OpenLDAP** with the rfc2307bis schema holding your account, in an `admins` group.
{{< /gs-when >}}

{{< gs-when install="debian" users="openldap" >}}
- **OpenLDAP** (`slapd`) with the schema Debian and Ubuntu ship holding your account, in an `admins` group.
{{< /gs-when >}}

{{< gs-when ldapui="phpldapadmin" >}}
- **phpLDAPadmin** to manage the directory at <code>https://ldap.{{< sitevar name="domain" nojs="example.com" >}}</code>, behind
  _Authelia_. Log in to it as <code>cn=admin,{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}</code> with
  the password in `secrets/OPENLDAP_ADMIN_PASSWORD`.
{{< /gs-when >}}

{{< gs-when deployment="docker" ldapui="lam" >}}
- **LDAP Account Manager** to manage the directory at <code>https://ldap.{{< sitevar name="domain" nojs="example.com" >}}</code>,
  behind _Authelia_. Log in to it as `admin` with the password in `secrets/OPENLDAP_ADMIN_PASSWORD`; the password for
  its own settings is in `secrets/lam.env`.
{{< /gs-when >}}

{{< gs-when install="debian" ldapui="lam" >}}
- **LDAP Account Manager** to manage the directory at <code>https://ldap.{{< sitevar name="domain" nojs="example.com" >}}</code>,
  behind _Authelia_. Log in to it as `admin` with the password in `/var/lib/authelia/secrets/OPENLDAP_ADMIN_PASSWORD`;
  the password for its own settings is in `/var/lib/authelia/secrets/LAM_PASSWORD`.
{{< /gs-when >}}

{{< gs-when sessions="internal" >}}
- **Sessions** kept by _Authelia_ itself, which suits a single instance.
{{< /gs-when >}}

{{< gs-when sessions="redis" >}}
- **Redis** for sessions, so they survive restarts and can be shared by more than one instance.
{{< /gs-when >}}

{{< gs-when oidc="on" >}}
- **OpenID Connect 1.0**, with _Authelia_ configured for the client you pick so it can sign in to the application.
{{< /gs-when >}}

## Steps

### Prerequisites

{{< gs-when deployment="docker" >}}
You need a Linux host (or a virtual machine) with [Docker Engine](https://docs.docker.com/engine/install/) and the
Docker Compose plugin, `bash`, and ports `80` and `443` free on it. Run everything as a user who can use Docker.
{{< /gs-when >}}

{{< gs-when install="debian" >}}
You need a Debian 13 or Ubuntu 24.04 host (or newer), or a virtual machine, with `sudo` and ports `80` and `443` free
on it. Start from a fresh host: the scripts install packages with `apt` from _Authelia_'s APT repository and the
proxy's own (NGINX from nginx.org, as this guide needs NGINX 1.29.8 or newer), and replace the proxy's default site.
{{< /gs-when >}}

{{< gs-when install="arch" >}}
You need an Arch Linux host, or a virtual machine, with `sudo` and ports `80` and `443` free on it. Start from a fresh
host: `setup.sh` upgrades the system with `pacman -Syu`, installs packages from the official repositories (NGINX as
`nginx-mainline`, as this guide needs NGINX 1.29.8 or newer), and replaces the proxy's main configuration. _Authelia_
and LLDAP come from the AUR, so run the scripts with `sudo` from your own account rather than as `root`: `makepkg`
builds the packages as you. The AUR package can lag behind a release, and this guide needs _Authelia_ 4.40.0 or newer.
{{< /gs-when >}}

{{< gs-when install="nixos" >}}
You need a NixOS 26.05 host (or newer), or a virtual machine, configured from `/etc/nixos/configuration.nix` with a
`nixos` channel, with `sudo` and ports `80` and `443` free on it. Everything is installed and run by NixOS itself:
the scripts add a module, `authelia.nix`, to your system configuration and switch to it. That means a NixOS release
with NGINX 1.29.8 or newer as `nginxMainline`, and the _Authelia_ package can lag behind a release: this guide needs
_Authelia_ 4.40.0 or newer.
{{< /gs-when >}}

{{< gs-when install="freebsd" >}}
You need a FreeBSD 14 host (or newer), or a jail or virtual machine, with ports `80` and `443` free on it, and a shell
as `root` (for example through `su -`). Start from a fresh host: the scripts install packages with `pkg`, enable their
services with `sysrc`, and replace NGINX's main configuration. _Authelia_ runs as `root`, as the port's service script
starts it. The package can lag behind a release, and this guide needs _Authelia_ 4.40.0 or newer.
{{< /gs-when >}}

_Authelia_ is only ever served over `https`, even for testing; this guide sets up the certificate for you. Read the
[Proxy Integration Important Notes](../proxies/introduction.md#important-notes) before adapting it to a different
proxy.

### Create the folders and secrets

{{< gs-when deployment="docker" >}}
Make an empty folder, change into it, save the following as `setup.sh`, and run `bash setup.sh`. It creates the
folders and generates every secret into `secrets/` using the _Authelia_ image. It asks once for the password you'll log
in with. It stops at the first problem, and it's safe to run again: anything that
already exists is kept, so start from an empty folder if you change your domain or choices.
{{< /gs-when >}}

{{< gs-when deployment="docker" certificates="local" >}}
It also makes a self-signed certificate for your domain in `certs/`.
{{< /gs-when >}}

{{< gs-when install="debian,arch" >}}
Make an empty folder, change into it, save the following as `setup.sh`, and run `sudo bash setup.sh`. It installs
_Authelia_ and everything else you picked, and generates every secret into `/var/lib/authelia/secrets`. It asks once
for the password you'll log in with. It stops at the first problem, and it's safe to run again: anything that already
exists is kept.
{{< /gs-when >}}

{{< gs-when install="freebsd" >}}
Make an empty folder, change into it, save the following as `setup.sh`, and run `sh setup.sh` as `root`. It installs
_Authelia_ and everything else you picked, and generates every secret into `/var/db/authelia/secrets`. It asks once
for the password you'll log in with. It stops at the first problem, and it's safe to run again: anything that already
exists is kept.
{{< /gs-when >}}

{{< gs-when install="nixos" >}}
Make an empty folder, change into it, save the following as `setup.sh`, and run `sudo bash setup.sh`. It fetches
_Authelia_ from your channel to generate every secret into `/etc/authelia/secrets`, readable only by `root`: NixOS
hands each one to the service that needs it when it starts. It asks once for the password you'll log in with. It
stops at the first problem, and it's safe to run again: anything that already exists is kept.
{{< /gs-when >}}

{{< gs-when deployment="bare-metal" certificates="local" >}}
It also makes a self-signed certificate for your domain in `/etc/ssl/authelia`.
{{< /gs-when >}}

{{< gs-file name="setup" >}}

### Write the files

Save each of the following at the path in its title, relative to the folder.

{{< gs-file name="compose" >}}

{{< gs-file name="traefik" >}}

{{< gs-file name="caddy" >}}

{{< gs-file name="nginx-site" >}}

{{< gs-file name="nginx-ssl" >}}

{{< gs-file name="nginx-proxy" >}}

{{< gs-file name="nginx-authelia-location" >}}

{{< gs-file name="nginx-authelia-authrequest" >}}

{{< gs-file name="envoy" >}}

{{< gs-file name="lldap-user" >}}

{{< gs-file name="lldap-authelia" >}}

{{< gs-file name="lldap-config" >}}

{{< gs-file name="lldap-systemd" >}}

{{< gs-file name="lldap-bootstrap" >}}

{{< gs-file name="lldap-env" >}}

{{< gs-file name="systemd" >}}

{{< gs-file name="authelia-env" >}}

{{< gs-file name="nixos" >}}

{{< gs-file name="configuration" >}}

### Start it

{{< gs-when deployment="docker" >}}
Save the following as `start.sh` and run `bash start.sh`.
{{< /gs-when >}}

{{< gs-when deployment="docker" certificates="local" >}}
It adds your hostnames to `/etc/hosts` so this machine can reach them (it asks for your password through `sudo`), then
starts everything. To reach them from another machine, point the same names at this host in its hosts file or your DNS.
{{< /gs-when >}}

{{< gs-when install="debian,arch" >}}
Save the following as `start.sh` and run `sudo bash start.sh`. It copies the files above into place for _Authelia_ and
the proxy, then enables and restarts their services. Run it again whenever you change one of the files.
{{< /gs-when >}}

{{< gs-when install="freebsd" >}}
Save the following as `start.sh` and run `sh start.sh` as `root`. It copies the files above into place for _Authelia_
and the proxy, then restarts their services. Run it again whenever you change one of the files.
{{< /gs-when >}}

{{< gs-when install="debian,arch,freebsd" certificates="local" >}}
It also adds your hostnames to `/etc/hosts` so this machine can reach them. To reach them from another machine, point
the same names at this host in its hosts file or your DNS.
{{< /gs-when >}}

{{< gs-when install="nixos" >}}
First add the module to the `imports` in `/etc/nixos/configuration.nix`, next to your hardware configuration:

```nix
imports = [ ./hardware-configuration.nix ./authelia ];
```

Then save the following as `start.sh` and run `sudo bash start.sh`. It copies the files above into
`/etc/nixos/authelia` and runs `nixos-rebuild switch`, which installs and starts everything. Run it again whenever you
change one of the files.
{{< /gs-when >}}

{{< gs-when install="nixos" certificates="local" >}}
The module also adds your hostnames to `/etc/hosts` so this machine can reach them. To reach them from another machine,
point the same names at this host in its hosts file or your DNS.
{{< /gs-when >}}

{{< gs-when proxy="traefik,caddy" certificates="letsencrypt" >}}
It starts everything, and the proxy asks Let's Encrypt for a certificate for each name the first time it's needed,
which takes a few seconds.
{{< /gs-when >}}

{{< gs-when deployment="docker" proxy="nginx,envoy" certificates="letsencrypt" >}}
The first time, it runs certbot to get a certificate for every name before starting everything, using port 80 while it
does; after that it keeps the certificate it has.
{{< /gs-when >}}

{{< gs-when install="debian,arch,freebsd" proxy="nginx" certificates="letsencrypt" >}}
The first time, it runs certbot to get a certificate for every name before starting everything, using port 80 while it
does; after that it keeps the certificate it has.
{{< /gs-when >}}

{{< gs-when install="nixos" proxy="nginx" certificates="letsencrypt" >}}
NGINX starts with a temporary certificate while NixOS asks Let's Encrypt for one for every name, using port 80, and
reloads NGINX when it arrives, which takes a minute or so.
{{< /gs-when >}}

{{< gs-file name="start" >}}

{{< gs-when deployment="docker" >}}
Run `docker compose ps` to check every service is running, and `docker compose logs authelia` if one isn't.
{{< /gs-when >}}

{{< gs-when install="debian,arch" >}}
Run `systemctl status authelia` to check it's running, and `journalctl -u authelia` to see why if it isn't.
{{< /gs-when >}}

{{< gs-when install="freebsd" >}}
Run `service authelia status` to check it's running, and read `/var/log/authelia.log` to see why if it isn't.
{{< /gs-when >}}

{{< gs-when install="nixos" >}}
Run `systemctl status authelia-main` to check it's running, and `journalctl -u authelia-main` to see why if it isn't.
{{< /gs-when >}}

### Log in

Open <code>https://secure.{{< sitevar name="domain" nojs="example.com" >}}</code>.

{{< gs-when certificates="local" >}}
Your browser warns about the certificate because it was made locally; accept it once for each hostname.
{{< /gs-when >}}

You're sent to _Authelia_: log in as
<code>{{< gs-value name="username" >}}</code> with the password you chose, and you're returned to the example site.

{{< gs-when deployment="docker" >}}
Registering a second factor sends a one-time code by email. This guide writes those messages to
`authelia/notification.txt` instead of sending them, so read the code from that file:

```bash
cat authelia/notification.txt
```
{{< /gs-when >}}

{{< gs-when install="debian,arch" >}}
Registering a second factor sends a one-time code by email. This guide writes those messages to
`/var/lib/authelia/notification.txt` instead of sending them, so read the code from that file:

```bash
sudo cat /var/lib/authelia/notification.txt
```
{{< /gs-when >}}

{{< gs-when install="freebsd" >}}
Registering a second factor sends a one-time code by email. This guide writes those messages to
`/var/db/authelia/notification.txt` instead of sending them, so read the code from that file as `root`:

```bash
cat /var/db/authelia/notification.txt
```
{{< /gs-when >}}

{{< gs-when install="nixos" >}}
Registering a second factor sends a one-time code by email. This guide writes those messages to
`/var/lib/authelia-main/notification.txt` instead of sending them, so read the code from that file:

```bash
sudo cat /var/lib/authelia-main/notification.txt
```
{{< /gs-when >}}

{{< gs-when oidc="on" >}}

### OpenID Connect

_Authelia_ is now an OpenID Connect 1.0 provider for <strong data-gs-client-name>Grafana</strong>, with the issuer
<code>https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}</code>.
The `identity_providers` section of `configuration.yaml` above is the _Authelia_ side from the client guide, with your
domain, a signing key and a client secret made by `setup.sh`.

The client ID is <code>{{< gs-value name="oidc-client-id" >}}</code>: use it wherever the client guide uses
<code data-gs-client-default-id>grafana</code>, if they differ.

<p data-gs-client-type="confidential">The application needs the client secret, which you can read with
<code>cat secrets/OIDC_CLIENT_SECRET</code>.</p>

<p data-gs-client-policy="two_factor">This client requires two-factor authentication, so the first time you sign in to
it you'll register an authenticator app, with the one-time code read from <code>authelia/notification.txt</code> as
above.</p>

Set up the application by following <a data-gs-client-link href="/integration/openid-connect/clients/">its client
guide</a> from its application section; skip the guide's _Authelia_ section, as the configuration above already has
it. The guide expects the application at the address in `redirect_uris`: change that in `configuration.yaml` if yours
is elsewhere.

{{< /gs-when >}}

{{< gs-when proxy="nginx,envoy" certificates="letsencrypt" >}}

### Renewal

{{< /gs-when >}}

{{< gs-when install="debian,arch" proxy="nginx" certificates="letsencrypt" >}}
Let's Encrypt certificates last 90 days. certbot's timer renews the certificate once it's due, with NGINX serving the
challenge from `/var/www/letsencrypt`, then reloads NGINX, so there's nothing to schedule. Run
`sudo certbot renew --dry-run` to check it works.
{{< /gs-when >}}

{{< gs-when install="freebsd" proxy="nginx" certificates="letsencrypt" >}}
Let's Encrypt certificates last 90 days. `periodic` runs certbot every week, which renews the certificate once it's
due, with NGINX serving the challenge from `/usr/local/www/letsencrypt`, then reloads NGINX, so there's nothing to
schedule. Run `certbot renew --dry-run` as `root` to check it works.
{{< /gs-when >}}

{{< gs-when install="nixos" proxy="nginx" certificates="letsencrypt" >}}
Let's Encrypt certificates last 90 days. NixOS's ACME timer renews the certificate once it's due, with NGINX serving
the challenge from `/var/www/letsencrypt`, then reloads NGINX, so there's nothing to schedule. Run
`systemctl list-timers 'acme-*'` to see when it next runs.
{{< /gs-when >}}

{{< gs-when deployment="docker" proxy="nginx,envoy" certificates="letsencrypt" >}}
Let's Encrypt certificates last 90 days. Save the following as `renew.sh`: it renews the certificate once it's due,
with the proxy passing the challenge on to certbot, then reloads the proxy.

{{< gs-file name="renew" >}}

Run it daily, for example with this line in your `crontab -e`, replacing the path with your folder:

```text
17 3 * * * bash /path/to/your/folder/renew.sh
```

{{< /gs-when >}}

{{< gs-when proxy="traefik,caddy" certificates="letsencrypt" >}}
The proxy renews certificates on its own before they expire, so there's nothing to schedule.
{{< /gs-when >}}

## Moving to Production

This guide gets you running; before you rely on it:

1. Configure the [SMTP notifier](../../configuration/notifications/smtp.md) in place of the file notifier so codes and
   password resets reach your users by email.
2. Keep every secret in [secrets](../../configuration/methods/secrets.md) as this guide does, and back up the
   `secrets/` folder: the storage encryption key can't be recovered.
3. Spend time understanding [access control](../../configuration/security/access-control.md) and granularly configure it
   to your requirements.
4. Review the [Security Measures](../../overview/security/measures.md) and
   [Threat Model](../../overview/security/threat-model.md) documentation.
5. Ensure you have reviewed the [Forwarded Headers](../proxies/forwarded-headers/index.md) documentation to ensure your
   proxy is not allowing insecure headers to be passed to _Authelia_.
6. Review the other [Configuration Options](../../configuration/prologue/introduction.md), the
   [Deployment Documentation](../deployment/introduction.md) and the
   [Frequently Asked Questions](../../reference/guides/frequently-asked-questions.md).

{{< gs-when certificates="local" >}}
7. Replace the local certificate: use a certificate your browsers trust, for example by picking Let's Encrypt above.
{{< /gs-when >}}
