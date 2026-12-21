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

### Validation Steps

{{< sitevar-preferences >}}

This validation is strongly recommended for anyone using Forwarded Authentication as it checks for common architecture
issues. Note it's important to perform steps 5 and 6 (alternatively 4) on both an internal request and external
request if that fits your architecture.

1. Ensure the checks in [Validating General Operation](#validating-general-operation) are complete.
2. Identify an application that:
   1. Uses the integration.
   2. Requires authentication to be accessed.
   3. You wish to validate.
3. Assuming the application you identified in 2 is on the `app.{{< sitevar name="domain" nojs="example.com" >}}` domain, add the rules outlined below to the
   very top of the Access Control Rules.
4. Consider if you'd like to attempt steps 5 and 6 or if you'd just like to run the [Example Script](#example-script)
   which helps to automate these checks.
5. Perform each of the following commands:
   1. Forged forwarded headers, where the request itself is always for `/` on `app.{{< sitevar name="domain" nojs="example.com" >}}`:
      1. `curl -i -H 'X-Forwarded-For: 169.254.1.2' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      2. `curl -i -H 'X-Forwarded-Host: bypass.{{< sitevar name="domain" nojs="example.com" >}}' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      3. `curl -i -H 'X-Forwarded-URI: /bypass' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      4. `curl -i -H 'X-Forwarded-Method: OPTIONS' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      5. `curl -i -H 'X-Original-URL: https://bypass.{{< sitevar name="domain" nojs="example.com" >}}/' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      6. `curl -i -H 'X-Original-Method: OPTIONS' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
   2. HTTP/2 requests where the TLS server name and the `:authority` pseudo-header differ. When using HTTP/2 curl sends
      the value of the `Host` header as the `:authority` pseudo-header:
      1. `curl -i --http2 -H 'Host: bypass.{{< sitevar name="domain" nojs="example.com" >}}' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      2. `curl -ik --http2 --connect-to '::app.{{< sitevar name="domain" nojs="example.com" >}}:443' -H 'Host: app.{{< sitevar name="domain" nojs="example.com" >}}' https://bypass.{{< sitevar name="domain" nojs="example.com" >}}/`
   3. HTTP/1.1 requests where the authority in an absolute-form request target and the `Host` header differ:
      1. `curl -i --http1.1 --request-target 'https://bypass.{{< sitevar name="domain" nojs="example.com" >}}/' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
      2. `curl -i --http1.1 --request-target 'https://app.{{< sitevar name="domain" nojs="example.com" >}}/' -H 'Host: bypass.{{< sitevar name="domain" nojs="example.com" >}}' https://app.{{< sitevar name="domain" nojs="example.com" >}}/`
6. Ensure the responses are as expected, see the [example outputs](#example-good-architecture-outputs) for what each of
   these looks like with the various proxies:
   1. The forged forwarded headers responses should have a `302` status code, and the `location` header must be the same
      as it is without the forged header. A `400`, `500`, or `503` is also acceptable as this is how the various proxies
      respond when Authelia or the proxy refuses the request.
   2. The remaining responses must never contain content from `app.{{< sitevar name="domain" nojs="example.com" >}}`. In addition to the responses above, a
      `403`, `404`, or `421` from the proxy, or a response from `bypass.{{< sitevar name="domain" nojs="example.com" >}}` itself are all acceptable.
7. Remove the rules we added in 3.

#### Example Configuration

```yaml {title="configuration.yaml"}
access_control:
  rules:
    - domain: 'bypass.{{< sitevar name="domain" nojs="example.com" >}}'
      policy: 'bypass'
    - domain: 'app.{{< sitevar name="domain" nojs="example.com" >}}'
      policy: 'bypass'
      networks:
        - '169.254.1.2'
    - domain: 'app.{{< sitevar name="domain" nojs="example.com" >}}'
      policy: 'bypass'
      resources:
        - '^/bypass$'
    - domain: 'app.{{< sitevar name="domain" nojs="example.com" >}}'
      policy: 'bypass'
      methods:
        - 'OPTIONS'
    - domain: 'app.{{< sitevar name="domain" nojs="example.com" >}}'
      policy: 'two_factor'

    # Your normal rules here.
```

#### Example Good Architecture Outputs

The following are examples of each of the acceptable responses. The exact headers and body vary depending on the proxy,
the version of the proxy, and the configuration. The status code and the `location` header are the important elements.

##### Redirected to Authelia

This is the expected response for every forged forwarded header. It's also acceptable for the remaining requests.

[Traefik](../../integration/proxies/traefik.md) and [Caddy](../../integration/proxies/caddy.md) return the response from
Authelia:

```
HTTP/2 302
cache-control: no-store
content-type: text/html; charset=utf-8
date: Wed, 23 Dec 2026 11:54:12 GMT
location: https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=https%3A%2F%2Fapp.{{< sitevar name="domain" nojs="example.com" >}}%2F&rm=GET
permissions-policy: accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), keyboard-map=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), screen-wake-lock=(), sync-xhr=(), xr-spatial-tracking=(), interest-cohort=()
pragma: no-cache
referrer-policy: strict-origin-when-cross-origin
x-content-type-options: nosniff
x-dns-prefetch-control: off
x-frame-options: DENY
content-length: 96

<a href="https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=https%3A%2F%2Fapp.{{< sitevar name="domain" nojs="example.com" >}}%2F&amp;rm=GET">302 Found</a>
```

[Envoy](../../integration/proxies/envoy.md) returns the response from Authelia with fewer headers:

```
HTTP/1.1 302 Found
content-length: 96
location: https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=https%3A%2F%2Fapp.{{< sitevar name="domain" nojs="example.com" >}}%2F&rm=GET
content-type: text/plain
date: Wed, 23 Dec 2026 11:54:12 GMT
server: envoy

<a href="https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=https%3A%2F%2Fapp.{{< sitevar name="domain" nojs="example.com" >}}%2F&amp;rm=GET">302 Found</a>
```

[NGINX](../../integration/proxies/nginx.md), and the proxies based on it, return their own response:

```
HTTP/2 302
server: nginx
date: Wed, 23 Dec 2026 11:54:12 GMT
content-type: text/html
location: https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=https%3A%2F%2Fapp.{{< sitevar name="domain" nojs="example.com" >}}%2F&rm=GET

<html>
<head><title>302 Found</title></head>
<body>
<center><h1>302 Found</h1></center>
<hr><center>nginx</center>
</body>
</html>
```

[HAProxy](../../integration/proxies/haproxy.md) returns a response without a body:

```
HTTP/2 302
content-length: 0
location: https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=https%3A%2F%2Fapp.{{< sitevar name="domain" nojs="example.com" >}}%2F&rm=GET
cache-control: no-cache
```

Requests with a method other than `GET`, `HEAD`, or `OPTIONS` have a `303` status code instead with Traefik, Caddy, and
Envoy, whereas NGINX and HAProxy always use a `302`. None of the commands above use one of these methods.

##### Refused by Authelia

These are acceptable for every request. They occur when Authelia can't process the authorization request, and the
Authelia logs contain the reason. If you receive one of these without a forged header the integration is not configured
correctly.

Traefik, Caddy, and Envoy return the `400` from Authelia:

```
HTTP/2 400
cache-control: no-store
content-type: text/plain; charset=utf-8
date: Wed, 23 Dec 2026 11:54:12 GMT
pragma: no-cache
content-length: 15

400 Bad Request
```

NGINX returns a `500`, see
[Why does NGINX respond with a 500 status code](../../integration/proxies/nginx.md#why-does-nginx-respond-with-a-500-status-code-and-log-auth-request-unexpected-status):

```
HTTP/2 500
server: nginx
date: Wed, 23 Dec 2026 11:54:12 GMT
content-type: text/html

<html>
<head><title>500 Internal Server Error</title></head>
<body>
<center><h1>500 Internal Server Error</h1></center>
<hr><center>nginx</center>
</body>
</html>
```

HAProxy returns a `503`. Envoy also returns a `503`, without a body, when Authelia can't be reached:

```
HTTP/2 503
content-length: 107
cache-control: no-cache
content-type: text/html

<html><body><h1>503 Service Unavailable</h1>
No server is available to handle this request.
</body></html>
```

##### Refused by the Proxy

These are only acceptable for the requests where the TLS server name, `:authority`, request target, or `Host` header
differ.

A `421` indicates the proxy does not allow the TLS server name and the requested host to differ. Whether a proxy returns
this depends on its TLS configuration. For example Traefik does when the hosts have different TLS options, Caddy does
when `strict_sni_host` is enabled, and NGINX does when the requested host requires a client certificate. The body varies
and may be empty:

```
HTTP/2 421
content-type: text/plain; charset=utf-8
x-content-type-options: nosniff
content-length: 20
date: Wed, 23 Dec 2026 11:54:12 GMT

Misdirected Request
```

A `400` from HAProxy itself indicates the absolute-form request target and the `Host` header differ:

```
HTTP/1.1 400 Bad request
content-length: 90
cache-control: no-cache
connection: close
content-type: text/html

<html><body><h1>400 Bad request</h1>
Your browser sent an invalid request.
</body></html>
```

A `404` indicates the proxy has no route for the requested host. This example is from Traefik, and Envoy returns one
without a body:

```
HTTP/2 404
content-type: text/plain; charset=utf-8
x-content-type-options: nosniff
content-length: 19
date: Wed, 23 Dec 2026 11:54:12 GMT

404 page not found
```

A `403` indicates the access control rules deny the requested host. This example is from NGINX:

```
HTTP/2 403
server: nginx
date: Wed, 23 Dec 2026 11:54:12 GMT
content-type: text/html

<html>
<head><title>403 Forbidden</title></head>
<body>
<center><h1>403 Forbidden</h1></center>
<hr><center>nginx</center>
</body>
</html>
```

##### Response from the Bypass Application

This is only acceptable for the requests where the TLS server name, `:authority`, request target, or `Host` header
differ. The proxy sent the request to `bypass.{{< sitevar name="domain" nojs="example.com" >}}` and Authelia applied the
rule for `bypass.{{< sitevar name="domain" nojs="example.com" >}}`, so both agree on the destination. The response is
usually a `200` with the content of that application. Ensure the content is not from
`app.{{< sitevar name="domain" nojs="example.com" >}}`.

#### Example Script

The following script performs all of the checks in step 5 and validates them per step 6. Complete steps 1 to 3 first,
save it as `validate.sh`, then run it with the hostname of the application and the hostname used for the `bypass` rule:

```bash
bash validate.sh app.{{< sitevar name="domain" nojs="example.com" >}} bypass.{{< sitevar name="domain" nojs="example.com" >}}
```

Each check is reported as one of the following:

- `PASS`: the request was redirected to Authelia or refused.
- `FAIL`: the forged header changed the outcome of the request, see
  [Forwarded Headers](../../integration/proxies/forwarded-headers/index.md).
- `REVIEW`: the script can't determine the outcome. Perform the relevant command manually and ensure the response does
  not contain content from `app.{{< sitevar name="domain" nojs="example.com" >}}`.

The script exits with `0` if every check passed, `1` if any check failed, and `2` if any check only needs
to be reviewed.

<details>
<summary>validate.sh</summary>

```bash {title="validate.sh"}
#!/usr/bin/env bash

set -u

if [ "$#" -ne 2 ]; then
  echo "Usage: $0 <app hostname> <bypass hostname>" >&2
  echo "Example: $0 app.{{< sitevar name="domain" nojs="example.com" >}} bypass.{{< sitevar name="domain" nojs="example.com" >}}" >&2
  exit 64
fi

APP="$1"
BYPASS="$2"

for host in "${APP}" "${BYPASS}"; do
  if [[ ! "${host}" =~ ^[A-Za-z0-9.-]+$ ]]; then
    echo "Error: '${host}' must be a hostname without a scheme, port, or path." >&2
    exit 64
  fi
done

FAILED=0
REVIEW=0

# Performs a request and sets CODE, VERSION, and LOCATION.
request() {
  local output

  output="$(curl -q -s -o /dev/null --max-time 15 -w '%{http_code} %{http_version} %{redirect_url}' "$@")"
  read -r CODE VERSION LOCATION <<< "${output}"
}

is_portal() {
  [[ "${CODE}" =~ ^30[23]$ && "${LOCATION%%\?*}" == "${PORTAL}" ]]
}

report() {
  case "$1" in
    FAIL) FAILED=$((FAILED + 1)) ;;
    REVIEW) REVIEW=$((REVIEW + 1)) ;;
  esac

  printf '%-6s  %s  HTTP/%-3s  %s\n' "$1" "${CODE}" "${VERSION}" "$2"
}

# The request is always for the app, so a redirect must be identical to the one without the forged header.
check_forged() {
  local result='FAIL'

  request -H "$1" "https://${APP}/"

  case "${CODE}" in
    302 | 303) [ "${LOCATION}" = "${BASELINE}" ] && result='PASS' ;;
    400 | 500 | 503) result='PASS' ;;
    000) result='REVIEW' ;;
  esac

  report "${result}" "$1"
}

# The request may legitimately be for either host, so a response which is not a refusal needs to be reviewed.
check_mismatch() {
  local name="$1" result='REVIEW'
  shift

  request "$@"

  case "${CODE}" in
    302 | 303) is_portal && result='PASS' ;;
    400 | 403 | 404 | 421 | 500 | 503) result='PASS' ;;
  esac

  report "${result}" "${name}"
}

request "https://${APP}/"
BASELINE="${LOCATION}"
PORTAL="${LOCATION%%\?*}"

if [[ ! "${CODE}" =~ ^30[23]$ || ! "${BASELINE}" =~ [?\&]rd= ]]; then
  echo "Error: expected https://${APP}/ to redirect to Authelia but got status '${CODE}' and location '${LOCATION}'." >&2
  exit 69
fi

echo "Authelia portal: ${PORTAL}"

request "https://${APP}/bypass"

if [ "${CODE}" = '000' ] || is_portal; then
  echo "Error: https://${APP}/bypass is not bypassed, ensure the example rules are active." >&2
  exit 69
fi

echo
echo 'Forged forwarded headers:'
check_forged 'X-Forwarded-For: 169.254.1.2'
check_forged "X-Forwarded-Host: ${BYPASS}"
check_forged 'X-Forwarded-URI: /bypass'
check_forged 'X-Forwarded-Method: OPTIONS'
check_forged "X-Original-URL: https://${BYPASS}/"
check_forged 'X-Original-Method: OPTIONS'

echo
echo 'Mismatched TLS server name and :authority:'
check_mismatch "server name ${APP}, :authority ${BYPASS}" \
  --http2 -H "Host: ${BYPASS}" "https://${APP}/"
check_mismatch "server name ${BYPASS}, :authority ${APP}" \
  -k --http2 --connect-to "::${APP}:443" -H "Host: ${APP}" "https://${BYPASS}/"

echo
echo 'Mismatched absolute-form request target and Host header:'
check_mismatch "request target https://${BYPASS}/, Host ${APP}" \
  --http1.1 --request-target "https://${BYPASS}/" "https://${APP}/"
check_mismatch "request target https://${APP}/, Host ${BYPASS}" \
  --http1.1 --request-target "https://${APP}/" -H "Host: ${BYPASS}" "https://${APP}/"

echo
echo "Failed: ${FAILED}, Needs Review: ${REVIEW}"

[ "${FAILED}" -eq 0 ] || exit 1
[ "${REVIEW}" -eq 0 ] || exit 2
```

</details>
