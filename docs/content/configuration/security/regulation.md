---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Regulation"
description: "Configuring the Authelia regulation system for brute-force protection including the maximum retries, find time window, ban duration, and regulation modes."
summary: "Configuring the Regulation system."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 104300
toc: true
aliases:
  - /docs/configuration/regulation.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

**Authelia** can temporarily ban accounts when there are too many authentication attempts on the username / password
endpoint. This helps prevent brute-force attacks.

## Limitations

The following limitations should be considered when relying on regulation:

- The [max_retries](#max_retries) option is not a strict limit. An attempt is recorded once it has been checked, so
  attempts made in parallel may all be checked before the ban takes effect. The number of these attempts is only limited
  by how many requests can be processed at the same time. The username and password form does not have a
  [rate limit](../miscellaneous/server-endpoint-rate-limits.md), so we recommend also limiting the rate of requests to
  the `/api/firstfactor` endpoint with your reverse proxy.
- Bans using the `ip` [mode](#modes) rely on the remote IP determined from the `X-Forwarded-For` header. By default this
  is the left most value, which a client can choose if your proxy appends to the header rather than overwriting it. This
  allows them to avoid a ban, or to have another IP banned. See
  [Forwarded Headers](../../integration/proxies/forwarded-headers/index.md) for how to ensure this isn't possible.

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
regulation:
  modes:
    - 'user'
    - 'ip'
  max_retries: 3
  find_time: '2m'
  ban_time: '5m'
```

## Options

This section describes the individual configuration options.

### modes

{{< confkey type="list(string)" default="['user']" required="no" >}}

The modes for regulation. The table below describes each option. The recommended mode is `ip`. It should be noted that,
regardless of the currently configured ban modes, if bans exist in the database, the user or IP will be denied access.
See the [authelia storage bans](../../reference/cli/authelia/authelia_storage_bans.md) command for information on
managing ban entries.

| Mode |                      Description                      |
| :--: | :---------------------------------------------------: |
| user | The user account is the subject of any automatic bans |
|  ip  |  The remote ip is the subject of any automatic bans   |

### max_retries

{{< confkey type="integer" default="3" required="no" >}}

The number of failed login attempts before a user may be banned. Setting this option to 0 disables regulation entirely.
See [Limitations](#limitations) for the effect of parallel attempts.

### find_time

{{< confkey type="string,integer" syntax="duration" default="2 minutes" required="no" >}}

The period of time analyzed for failed attempts. For
example if you set `max_retries` to 3 and `find_time` to `2m` this means the user must have 3 failed logins in
2 minutes.

### ban_time

{{< confkey type="string,integer" syntax="duration" default="5 minutes" required="no" >}}

The period of time the user is banned for after meeting the `max_retries` and `find_time` configuration. After this
duration the account will be able to login again.
