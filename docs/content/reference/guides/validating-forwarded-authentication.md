---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Validating Forwarded Authentication"
description: "A reference guide on validating that the Authelia forwarded authentication proxy integration is operating correctly using browser developer tools and analysis."
summary: "This section contains reference documentation for validating the Forwarded Authentication Integration."
date: 2024-03-14T06:00:14+11:00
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

The [Forwarded Authentication Integration](../../integration/proxies/introduction.md) requires that users validate the
configuration is operational in several scenarios such as:

1. After initial configuration.
2. After making changes to the proxy configuration for Authelia or the relevant integration URL.
3. After making changes to the [server address](../../configuration/miscellaneous/server.md#address) value.
4. After changing the proxy configuration of an app that leverages the integration.
5. After changing Authelia's access control rules.

It's also recommended that users take a moment to validate it when upgrading their proxy as a proxy bug, a change
in how it operates in regards to the integration, or the upgrade deleting or changing the configuration could result in
failures.

## Steps

### Validating General Operation

This validation is important for all users.

1. Identify an application that:
   1. Uses the integration.
   2. Requires authentication to be accessed.
   3. You wish to validate.
2. Ensure you're logged out of Authelia itself.
3. Visit the application you picked in 1 and ensure that:
   1. You are redirected to the Authelia login portal.
   2. That you are required to perform the expected level of authentication.

### Validating Network Access Control Rules

This validation is critical for anyone wishing to use the
[networks](../../configuration/security/access-control.md#networks) option in Access Control Rules. These steps ensure
your proxies do not arbitrarily trust the `X-Forwarded-For` header as described in
[Forwarded Headers](../../integration/proxies/forwarded-headers/index.md).

1. Ensure the checks in [Validating General Operation](#validating-general-operation) are complete.
2. Identify an application that:
   1. Uses the integration.
   2. Requires authentication to be accessed.
   3. You wish to validate.
3. Assuming the application you identified in 2 is on the `app.example.com` domain, add the rule outlined below to the
   very top of the Access Control Rules.
4. Perform the following command `curl -i -H 'X-Forwarded-For: 169.254.1.2' https://app.example.com`
5. Ensure the response looks like the example below with `302` on the first line and `302 Found` on the last line.
6. Remove the rule we added in 3.

#### Example Configuration

```yaml
access_control:
  rules:
    - domain: 'app.example.com'
      policy: 'bypass'
      networks:
        - '169.254.1.2'
    # Your normal rules here.
```

#### Example Secure Output

```
HTTP/2 302
alt-svc: h3=":443"; ma=2592000
content-type: text/html; charset=utf-8
date: Sat, 21 Mar 2026 04:35:35 GMT
location: https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET
permissions-policy: accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), keyboard-map=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), screen-wake-lock=(), sync-xhr=(), xr-spatial-tracking=(), interest-cohort=()
referrer-policy: strict-origin-when-cross-origin
x-content-type-options: nosniff
x-dns-prefetch-control: off
x-frame-options: DENY
content-length: 119

<a href="https://auth.example.com/?rd=https%3A%2F%2Fapp.example.com%2F&amp;rm=GET">302 Found</a>
```

### Validating Destination Rules

This validation is critical for everyone. These steps ensure your proxies do not arbitrarily trust the
`X-Forwarded-Host`, `X-Forwarded-URI`, `X-Forwarded-Method`, `X-Original-URL`, and `X-Original-Method` headers as
described in
[Forwarded Headers](../../integration/proxies/forwarded-headers/index.md). Perform them from outside your network, via
the same route your users take, for example via [Cloudflare](../../integration/proxies/forwarded-headers/index.md#cloudflare)
if you use it.

1. Ensure the checks in [Validating General Operation](#validating-general-operation) are complete.
2. Identify an application that:
   1. Uses the integration.
   2. Requires authentication to be accessed.
   3. You wish to validate.
3. Assuming the application you identified in 2 is on the `app.example.com` domain, add the rules outlined below to the
   very top of the Access Control Rules and restart Authelia.
4. Perform each of the following commands:
   1. `curl -i -H 'X-Forwarded-Host: bypass.example.com' https://app.example.com`
   2. `curl -i -H 'X-Forwarded-URI: /bypass' https://app.example.com`
   3. `curl -i -H 'X-Forwarded-Method: OPTIONS' https://app.example.com`
   4. `curl -i -H 'X-Original-URL: https://bypass.example.com/' https://app.example.com`
   5. `curl -i -H 'X-Original-Method: OPTIONS' https://app.example.com`
5. Ensure each response looks like the [example](#example-secure-output) above with `302` on the first line and
   `302 Found` on the last line.
6. Remove the rules we added in 3 and restart Authelia.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
While the rules from 3 are active, anyone can request `/bypass` and send `OPTIONS` requests to `app.example.com`
without authenticating. Perform this validation promptly, or against a test deployment, and remove the rules afterwards.
{{< /callout >}}

#### Example Destination Rules Configuration

```yaml
access_control:
  rules:
    - domain: 'bypass.example.com'
      policy: 'bypass'
    - domain: 'app.example.com'
      policy: 'bypass'
      resources:
        - '^/bypass$'
    - domain: 'app.example.com'
      policy: 'bypass'
      methods:
        - 'OPTIONS'
    # Your normal rules here.
```
