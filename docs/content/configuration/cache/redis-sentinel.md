---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Redis Sentinel"
description: "Redis Sentinel Cache Configuration"
summary: "Configuring the Redis Sentinel Cache."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 106300
toc: true
aliases: []
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

This is a cache provider. Not configuring a cache provider leaves Authelia
[stateful](../../overview/authorization/statelessness.md). It's important in highly available scenarios to configure
a cache and we highly recommend it in production environments.

This provider connects to a set of [redis] Sentinel nodes which monitor a master and promote a replica when the master
fails.

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
cache:
  redis_sentinel:
    master_name: 'mysentinel'
    sentinel_mode: 'failover'
    sentinel_username: 'sentinel_user'
    sentinel_password: 'sentinel_password'
    addresses:
      - 'tcp://sentinel1:26379'
      - 'tcp://sentinel2:26379'
      - 'tcp://sentinel3:26379'
    route_by_latency: false
    route_randomly: false
    replica_only: false
    use_disconnected_replicas: false
    database: 0
    username: 'authelia'
    password: 'authelia'
    dial_timeout: '5 seconds'
    read_timeout: '3 seconds'
    write_timeout: '3 seconds'
    connection_lifetime: '0'
    idle_timeout: '30 minutes'
    pool_timeout: '4 seconds'
    minimum_retry_backoff: '8 milliseconds'
    maximum_retry_backoff: '512 milliseconds'
    maximum_retries: 3
    pool_size: 0
    pool_minimum_idle_connections: 0
    pool_maximum_idle_connections: 10
    pool_maximum_connections: 0
    dialer_retries: 5
    dialer_retry_timeout: '100 milliseconds'
    maximum_concurrent_dials: 0
    connection_lifetime_jitter: '0'
    context_timeout_enabled: false
    pool_fifo: false
    read_buffer_size: 32768
    write_buffer_size: 32768
    failing_timeout: '15 seconds'
    tls:
      server_name: 'myredis.{{< sitevar name="domain" nojs="example.com" >}}'
      skip_verify: false
      minimum_version: 'TLS1.2'
      maximum_version: 'TLS1.3'
      certificate_chain: |
        -----BEGIN CERTIFICATE-----
        ...
        -----END CERTIFICATE-----
        -----BEGIN CERTIFICATE-----
        ...
        -----END CERTIFICATE-----
      private_key: |
        -----BEGIN PRIVATE KEY-----
        ...
        -----END PRIVATE KEY-----
```

## Options

This section describes the individual configuration options.

### master_name

{{< confkey type="string" required="yes" >}}

The name of the Sentinel master, i.e. the value configured against the `sentinel monitor` directive of your Sentinel
nodes.

### sentinel_mode

{{< confkey type="string" default="failover" required="no" >}}

Determines the kind of client used to talk to the Sentinel nodes. Must be one of `failover` or `cluster`.

The `failover` mode routes every command to the current master. The `cluster` mode distributes read-only commands across
the master and its replicas, and is required by the [route_by_latency](#route_by_latency) and
[route_randomly](#route_randomly) options. Session lookups are always sent to the master in `cluster` mode, as a replica
which lags behind the master could report a session which was just saved as missing or out of date.

### sentinel_username

{{< confkey type="string" required="no" >}}

The username used to authenticate with the Sentinel nodes themselves. This is distinct from
[username](#username) which authenticates with the [redis] master and replicas.

### sentinel_password

{{< confkey type="string" required="no" secret="yes" >}}

The password used to authenticate with the Sentinel nodes themselves. This is distinct from
[password](#password) which authenticates with the [redis] master and replicas.

It's **strongly recommended** this is a
[Random Alphanumeric String](../../reference/guides/generating-secure-values.md#generating-a-random-alphanumeric-string) with 64 or more
characters and the user password is changed to this value.

### addresses

{{< confkey type="list(string)" syntax="address" required="yes" >}}

Configures the addresses of the Sentinel nodes. Each address is a connector and the scheme must either be the `unix`
scheme or one of the `tcp` schemes. Unlike some other addresses in Authelia a port must be explicitly included when
using a `tcp` scheme as no port is assumed on your behalf. The standard Sentinel port is `26379`.

**Examples:**

```yaml {title="configuration.yaml"}
cache:
  redis_sentinel:
    addresses:
      - 'tcp://127.0.0.1:26379'
      - 'tcp://[fd00:1111:2222:3333::1]:26379'
      - 'unix:///var/run/redis-sentinel.sock'
```

### route_by_latency

{{< confkey type="boolean" default="false" required="no" >}}

Routes read-only commands to the master or replica with the lowest latency. This option requires
[sentinel_mode](#sentinel_mode) to be `cluster` and Authelia fails to start if it's enabled in `failover` mode.

### route_randomly

{{< confkey type="boolean" default="false" required="no" >}}

Routes read-only commands to a randomly selected master or replica. This option requires
[sentinel_mode](#sentinel_mode) to be `cluster` and Authelia fails to start if it's enabled in `failover` mode.

### replica_only

{{< confkey type="boolean" default="false" required="no" >}}

Routes every command to a read-only replica rather than the master. This is only useful in specialized deployments as
Authelia writes to the cache, and it should be left disabled in ordinary use.

### use_disconnected_replicas

{{< confkey type="boolean" default="false" required="no" >}}

Allows commands to be routed to replicas which Sentinel reports as disconnected from the master when no connected
replica is available. This only applies when a replica is being selected at random.

### database

{{< confkey type="integer" default="0" required="no" >}}

The index number of the [redis] database, the same value as specified with the redis SELECT command. Must be 0 or
greater, and less than the number of databases the [redis] server is configured with.

### username

{{< confkey type="string" required="no" >}}

The username for [redis authentication](https://redis.io/commands/auth) against the master and replicas. Only supported
in [redis] 6.0+, and [redis] currently offers backwards compatibility with password-only auth. You probably do not need
to set this unless you went through the process of setting up [redis ACLs](https://redis.io/topics/acl).

### password

{{< confkey type="string" required="no" secret="yes" >}}

The password for [redis authentication](https://redis.io/commands/auth) against the master and replicas.

It's **strongly recommended** this is a
[Random Alphanumeric String](../../reference/guides/generating-secure-values.md#generating-a-random-alphanumeric-string) with 64 or more
characters and the user password is changed to this value.

### dial_timeout

{{< confkey type="string,integer" syntax="duration" default="5 seconds" required="no" >}}

The maximum amount of time to wait while establishing a new connection before giving up. A value of 0 or less is
replaced with the default.

### read_timeout

{{< confkey type="string,integer" syntax="duration" default="3 seconds" required="no" >}}

The maximum amount of time to wait for a socket read before the command fails. A value of 0 or less is replaced with the
default, so reads always have a deadline.

### write_timeout

{{< confkey type="string,integer" syntax="duration" default="3 seconds" required="no" >}}

The maximum amount of time to wait for a socket write before the command fails. A value of 0 or less is replaced with
the default, so writes always have a deadline.

### connection_lifetime

{{< confkey type="string,integer" syntax="duration" default="0" required="no" >}}

The maximum lifetime of a connection, after which it's closed and replaced with a new one. This is useful for
periodically rebalancing connections after a failover. When set to 0 connections are never closed because of their age.

### idle_timeout

{{< confkey type="string,integer" syntax="duration" default="30 minutes" required="no" >}}

The maximum amount of time a connection may sit idle in the pool before it's closed. This should be lower than the
timeout configured on the [redis] servers themselves so idle connections are reaped by Authelia rather than dropped by
the server.

### pool_timeout

{{< confkey type="string,integer" syntax="duration" default="read_timeout + 1 second" required="no" >}}

The maximum amount of time to wait for a free connection when every connection in the pool is busy, after which the
command fails.

### minimum_retry_backoff

{{< confkey type="string,integer" syntax="duration" default="8 milliseconds" required="no" >}}

The lower bound of the backoff period between retries of a failed command. See [maximum_retries](#maximum_retries).

### maximum_retry_backoff

{{< confkey type="string,integer" syntax="duration" default="512 milliseconds" required="no" >}}

The upper bound of the backoff period between retries of a failed command. See [maximum_retries](#maximum_retries).

### maximum_retries

{{< confkey type="integer" default="3" required="no" >}}

The maximum number of times a failed command is retried before the error is returned. A value of 0 or less is replaced
with the default, so retries can't be disabled entirely.

### pool_size

{{< confkey type="integer" default="0" required="no" >}}

The base number of socket connections held open per node. Additional connections are opened in excess of this value when
every connection is busy; use [pool_maximum_connections](#pool_maximum_connections) to place a hard limit on the pool.
When set to 0 the client default is used, which is 10 connections for every available CPU when
[sentinel_mode](#sentinel_mode) is `failover` and 5 connections for every available CPU when it's `cluster`.

### pool_minimum_idle_connections

{{< confkey type="integer" default="0" required="no" >}}

The minimum number of idle connections kept open in the pool. This is useful when establishing a new connection is slow
and you want to avoid paying that cost on the request path.

### pool_maximum_idle_connections

{{< confkey type="integer" default="10" required="no" >}}

The maximum number of idle connections retained in the pool. Idle connections in excess of this value are closed rather
than returned to the pool, in addition to those closed on the basis of [idle_timeout](#idle_timeout). A value of 0 or
less is replaced with the default.

### pool_maximum_connections

{{< confkey type="integer" default="0" required="no" >}}

The hard limit on the number of connections allocated by the pool at any given time. A value of 0 or less means there
is no limit. When this value is lower than [pool_size](#pool_size), commands fail with a connection pool exhausted error
once the limit is reached instead of waiting for a connection to be released.

### dialer_retries

{{< confkey type="integer" default="5" required="no" >}}

The maximum number of attempts made when dialing a new connection fails. A value of 0 or less is replaced with the
default.

### dialer_retry_timeout

{{< confkey type="string,integer" syntax="duration" default="100 milliseconds" required="no" >}}

The backoff period between attempts to dial a new connection. See [dialer_retries](#dialer_retries).

### maximum_concurrent_dials

{{< confkey type="integer" default="pool_size" required="no" >}}

The maximum number of connections which may be established concurrently. When set to 0 or less this defaults to
[pool_size](#pool_size), and any value above [pool_size](#pool_size) is capped at [pool_size](#pool_size).

### connection_lifetime_jitter

{{< confkey type="string,integer" syntax="duration" default="0" required="no" >}}

The maximum random duration added to or subtracted from the lifetime of each connection, which prevents every connection
in the pool expiring at the same moment. This has no effect unless [connection_lifetime](#connection_lifetime) is
configured.

The maximum value is the value of [connection_lifetime](#connection_lifetime), and Authelia fails to start if a greater
value is configured.

### context_timeout_enabled

{{< confkey type="boolean" default="false" required="no" >}}

Enables the client honoring the deadlines and cancellations of the context a command is executed with, in addition to
the configured read and write timeouts.

### pool_fifo

{{< confkey type="boolean" default="false" required="no" >}}

Uses a FIFO connection pool rather than a LIFO connection pool. FIFO has slightly higher overhead than LIFO but closes
idle connections faster, which reduces the size of the pool.

### read_buffer_size

{{< confkey type="integer" default="32768" required="no" >}}

The size in bytes of the read buffer allocated for each connection. A value of 0 or less is replaced with the default.
Smaller buffers reduce memory usage for large pools at the cost of throughput.

### write_buffer_size

{{< confkey type="integer" default="32768" required="no" >}}

The size in bytes of the write buffer allocated for each connection. A value of 0 or less is replaced with the default.
Smaller buffers reduce memory usage for large pools at the cost of throughput.

### failing_timeout

{{< confkey type="string,integer" syntax="duration" default="15 seconds" required="no" >}}

The duration a node is avoided for after it has been marked as failing. The client only supports whole seconds so this
value is truncated to a whole number of seconds, and a non-zero value below one second is raised to one second so a
deliberate value is never silently discarded.

### tls

{{< confkey type="structure" structure="tls" required="no" >}}

If defined enables connecting over a TLS socket and additionally controls the TLS connection
verification parameters for the [redis] servers.

By default Authelia uses the system certificate trust for TLS certificate verification of TLS connections and the
[certificates_directory](../miscellaneous/introduction.md#certificates_directory) global option can be used to augment
this.

## Migrating from session.redis

The `session.redis` section was deprecated and is automatically mapped to this section when
`session.redis.high_availability.sentinel_name` was configured. The following options were renamed as part of that move:

| Deprecated Option                            | Replacement Option              |
| :------------------------------------------- | :------------------------------ |
| `high_availability.sentinel_name`            | `master_name`                   |
| `high_availability.sentinel_username`        | `sentinel_username`             |
| `high_availability.sentinel_password`        | `sentinel_password`             |
| `high_availability.route_by_latency`         | `route_by_latency`              |
| `high_availability.route_randomly`           | `route_randomly`                |
| `high_availability.nodes`, `host` and `port` | `addresses`                     |
| `timeout`                                    | `dial_timeout`                  |
| `max_retries`                                | `maximum_retries`               |
| `database_index`                             | `database`                      |
| `maximum_active_connections`                 | `pool_size`                     |
| `minimum_idle_connections`                   | `pool_minimum_idle_connections` |

In addition [session.storage](../session/introduction.md) is set to `cache` when it has not been explicitly configured,
and [idle_timeout](#idle_timeout) is set to `5 minutes`. The `session.redis` section intended to close connections which
had been idle for 5 minutes, but due to a bug closed them almost immediately, so the intended value is used.
Configuring both `session.redis` and any `cache` provider at the same time is not supported and raises an error.

[redis]: https://redis.io
