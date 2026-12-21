---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Duo / Mobile Push"
description: "Configuring the Authelia Duo mobile push notification second factor method including the API hostname, integration key, secret key, and self-enrollment."
summary: ""
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 103200
toc: true
aliases:
  - /docs/configuration/duo-push-notifications.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Authelia supports mobile push notifications relying on [Duo].

Follow the instructions in the dedicated [documentation](../../overview/authentication/push-notification/index.md) for
instructions on how to set up push notifications in Authelia.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
The configuration options in the following sections are noted as required. They are however only required when
you have this section defined. i.e. if you don't wish to use the [Duo](https://duo.com/) push notifications, you can just not define this
section of the configuration.
{{< /callout >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
duo_api:
  disable: false
  hostname: 'api-123456789.{{< sitevar name="domain" nojs="example.com" >}}'
  integration_key: 'ABCDEF'
  secret_key: '1234567890abcdefghifjkl'
  enable_self_enrollment: false
  experimental_disable_ca_pinning: false
```

## Options

This section describes the individual configuration options.

### Disable

{{< confkey type="boolean" default="false" required="no" >}}

Disables Duo. If the hostname, integration_key, and secret_key are all empty strings or undefined this is automatically
true.

### hostname

{{< confkey type="string" required="yes" >}}

The [Duo] API hostname. This is provided in the [Duo] dashboard.

### integration_key

{{< confkey type="string" required="yes" >}}

The non-secret [Duo] integration key. Similar to a client identifier. This is provided in the [Duo] dashboard.

### secret_key

{{< confkey type="string" required="yes" secret="yes" >}}

The secret [Duo] key used to verify your application is valid. This is provided in the [Duo] dashboard.

### enable_self_enrollment

{{< confkey type="boolean" default="false" required="no" >}}

Enables [Duo] device self-enrollment from within the Authelia portal.

### experimental_disable_ca_pinning

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Stability and Security Notice" icon="outline/alert-octagon" >}}
This option is not recommended and is not considered supported:

1. It is experimental and may be removed at any time without notice.
2. It is insecure. It removes an active and intentional protection implemented by [Duo]: the [Duo] client only trusts
   the CA certificates [Duo] pins, rather than every CA in the system trust store. This pinning is what prevented the
   eMudhra Intermediate CA Certificates Compromise from affecting the [Duo] client.
3. It may in the future be considered as not satisfying the `two_factor` policy. There is no way to sufficiently
   determine the validation steps a third-party provider implements; for example a provider could simply ask for the
   user's password again.
{{< /callout >}}

Disables the [Duo] CA certificate pinning so the [hostname](#hostname) is verified against the system trust store
instead. This allows the use of a third-party implementation of the [Duo] Auth API. TLS certificate verification is
still performed.

This option can't be enabled when the [hostname](#hostname) is a [Duo] hostname (`duosecurity.com`, `duofederal.com`,
or any subdomain of either); doing so is a configuration error.

[Duo]: https://duo.com/
