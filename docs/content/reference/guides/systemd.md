---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Systemd"
description: "A reference guide on Authelia systemd unit configuration including instructions for overriding the default unit settings, file path definitions, and options."
summary: "This section contains reference documentation for Authelia's systemd units."
date: 2025-03-16T21:03:35+11:00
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

The units are an opinionated starting point to configure Authelia in a systemd environment. The process of tuning them
to operate exactly how you'd like them to operate is part of your system administration tasks.

# Filesystem layout

The units are sandboxed with `ProtectSystem=strict`, which mounts the entire filesystem read-only aside from the
directories listed below. The configuration directory is owned by `root` and readable by the `authelia` group so that a
compromised process cannot rewrite its own configuration or the secrets stored alongside it.

| Path                   | Ownership           | Mode   | Purpose                                                   |
| :--------------------- | :------------------ | :----- | :-------------------------------------------------------- |
| `/etc/authelia`        | `root:authelia`     | `0750` | Configuration and secrets. Read-only to the service.      |
| `/etc/authelia/conf.d` | `root:authelia`     | `0750` | Additional configuration files. Read-only to the service. |
| `/var/lib/authelia`    | `authelia:authelia` | `0700` | Writable state: SQLite database, users database, etc.     |
| `/var/log/authelia`    | `authelia:authelia` | `0750` | Log files.                                                |
| `/run/authelia`        | `authelia:authelia` | `0750` | Runtime state such as a unix socket listener.             |

The `/var/lib/authelia`, `/var/log/authelia`, and `/run/authelia` directories are managed by systemd via the
`StateDirectory=`, `LogsDirectory=`, and `RuntimeDirectory=` options respectively, which create them with the ownership
and mode above every time the unit starts. The packages also create `/var/lib/authelia` and `/var/log/authelia` via
tmpfiles.d at install time so files such as the users database can be placed there before the first start. The
`/run/authelia` directory is removed when the unit stops.

The `/etc/authelia` and `/etc/authelia/conf.d` directories are not managed by systemd. The packages create them via
tmpfiles.d at install time. Every other installation method must create them with the ownership and mode above before
the first start, as the `authelia.service` unit fails to start if the `/etc/authelia/conf.d` directory does not exist.
For example:

```shell
install -d -m 0750 -o root -g authelia /etc/authelia /etc/authelia/conf.d
```

The `authelia@.service` template unit uses per-instance paths instead, where `<instance>` is the instance name:
`/etc/authelia/configuration.<instance>.yml`, `/etc/authelia/conf.<instance>.d`, `/var/lib/authelia/<instance>`,
`/var/log/authelia/<instance>`, and `/run/authelia.<instance>`. The `/etc/authelia/conf.<instance>.d` directory is
created when the instance starts if it does not already exist. The runtime directory is a sibling of `/run/authelia`
rather than nested inside it because systemd recursively removes a unit's runtime directory when it stops, which would
otherwise remove the runtime directories of running instances whenever `authelia.service` stops or restarts.

Anything that Authelia must _write_ belongs under `/var/lib/authelia`. This notably includes the
[file](../../configuration/first-factor/file.md) authentication backend's users database, which is rewritten whenever a
user changes their password, as well as the SQLite [storage](../../configuration/storage/sqlite.md) database and the
[file notifier](../../configuration/notifications/file.md).

# Service Manager Notifications

The units we distribute use `Type=notify`. Authelia notifies the service manager directly using the `sd_notify`
protocol which means:

- The unit is only considered started once every listener is bound and every service has been launched, so units
  ordered `After=authelia.service` do not start early. Note that `After=` only affects ordering when both units are part
  of the same transaction and does not itself start `authelia.service`, so dependent units should also declare
  `Wants=authelia.service` or `Requires=authelia.service`.
- The unit is placed into the deactivating state as soon as a shutdown begins.
- `systemctl reload authelia.service` sends `SIGHUP` which performs a
  [configuration reload](../../configuration/methods/files.md#configuration-reload). The unit is placed into the
  reloading state until the reload is complete, including reloads triggered automatically by file changes. Use
  `SIGUSR1` to only reopen the [log file](../../configuration/miscellaneous/logging.md#file_path).
- The watchdog configured via `WatchdogSec=` is kept alive at half the configured interval. Combined with
  `Restart=on-failure` this means a process which stops responding is restarted.

None of this requires any configuration in Authelia. The service manager sets the `NOTIFY_SOCKET` environment variable
to provide the socket used for readiness and status notifications, and separately sets the `WATCHDOG_USEC` environment
variable to the watchdog timeout when `WatchdogSec=` is configured. Setting `WatchdogSec=0` disables watchdog
supervision. Notifications are only sent when these variables are present, so running Authelia outside of a service
manager is unaffected.

See [Process restarts and the watchdog](#process-restarts-and-the-watchdog) to adjut this.

# Access to Database Sockets

If you're using database sockets and those sockets don't allow access by most users, after installation add the
`authelia` user to the associated group for that database engine.

Examples:

```shell
usermod -a -G redis authelia
usermod -a -G postgres authelia
```

# Additional configuration files

In addition to `/etc/authelia/configuration.yml`, the units load every configuration file in the
`/etc/authelia/conf.d` directory, which allows splitting the configuration into multiple files or adding configuration
alongside the packaged file without modifying it. Files are loaded after `/etc/authelia/configuration.yml` in
lexicographic order by filename, so values in later files take precedence. Subdirectories are ignored. See
[Configuration Paths](../../configuration/methods/files.md#configuration-paths) for more information, including the
restriction that every file in the directory is considered part of the configuration.

Files in this directory should be owned by `root`, readable by the `authelia` group, and not writable by it:

```shell
install -m 0640 -o root -g authelia oidc.yml /etc/authelia/conf.d/oidc.yml
```

# Reloading logs

Authelia reopens its log file when it receives `SIGUSR1`. Use
`systemctl kill --signal=SIGUSR1 --kill-whom=main authelia.service` from a logrotate `postrotate` script. Do not use
`systemctl reload authelia.service` for this purpose as it performs a full configuration reload.

# Reloading configuration

The units implement `ExecReload=` as a `SIGHUP`, which causes Authelia to perform a
[configuration reload](../../configuration/methods/files.md#configuration-reload). Use
`systemctl reload authelia.service` to reload the configuration.

# Drop-ins

The units are designed for a standard and somewhat opinionated setup of Authelia. Several drop-ins may be necessary
to customize the experience to your needs. This is a system administration responsibility.

## Process restarts and the watchdog

If you do not want the process restarted automatically, or you do not want the watchdog, you can override the relevant
options with a drop-in file. For the `authelia.service` unit:

```shell
systemctl edit authelia.service
```

For the `authelia@.service` template unit, the following applies the drop-in to every instance:

```shell
systemctl edit authelia@.service
```

Example disabling both:

```ini
[Service]
Restart=no
WatchdogSec=0
```

## Writable Directories

If you keep writable state outside these directories you must grant the unit access to it with a drop-in:

```shell
systemctl edit authelia.service
```

Example adding the path `/srv/authelia`:

```ini
[Service]
ReadWritePaths=/srv/authelia
```

## Listening on a privileged port

The units drop all capabilities. If you configure Authelia to listen on a port below 1024 you need to grant it back with
a drop-in. The drop-in must also disable `PrivateUsers=`, as otherwise the capability only applies within the private
user namespace of the service and not to the host network namespace, so binding the port still fails:

```shell
systemctl edit authelia.service
```

```ini
[Service]
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
PrivateUsers=no
```

# Overriding tmpfiles.d

The default tmpfiles.d permissions may be overly restrictive for some users. To override them add a file to the
`/etc/tmpfiles.d` directory. Files are processed in lexicographic order by filename regardless of the directory they
reside in, and a file in `/etc/tmpfiles.d` with the same name as one in `/usr/lib/tmpfiles.d` replaces it entirely.

The packages install:

- `/usr/lib/tmpfiles.d/10-authelia.conf` from [authelia.tmpfiles.conf](https://raw.githubusercontent.com/authelia/authelia/refs/heads/master/authelia.tmpfiles.conf)
- `/usr/lib/tmpfiles.d/20-authelia-config.conf` from [authelia.tmpfiles.config.conf](https://raw.githubusercontent.com/authelia/authelia/refs/heads/master/authelia.tmpfiles.config.conf)
