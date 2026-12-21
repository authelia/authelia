---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OAuth 2.0 Mutual-TLS Client Authentication and Binding"
description: "A guide on utilizing Authelia OAuth 2.0 Mutual-TLS client authentication and certificate-bound tokens, including the configuration of the TLS terminating proxy."
summary: "An introduction into utilizing the Authelia OAuth 2.0 Mutual-TLS client authentication methods and certificate-bound tokens."
date: 2026-12-13T00:00:00+11:00
draft: false
images: []
weight: 613
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The [RFC8705: OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens] specification allows a
client to authenticate with a TLS client certificate and allows tokens to be bound to that certificate, so a stolen token
can't be used without the private key of the certificate. This guide describes how Authelia obtains the client
certificate, how to choose between a TLS terminating proxy and Authelia's own TLS listener, and how to configure each
supported proxy. The individual options are documented in the
[provider](../../configuration/identity-providers/openid-connect/provider.md#mtls),
[clients](../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method), and
[server](../../configuration/miscellaneous/server.md#client_authentication) configuration reference.

## Overview

[RFC8705] defines two independent features, both of which are enabled by the provider [mtls] [enabled] option.

### Client Authentication

Two client authentication methods are defined by
[RFC8705 Section 2](https://datatracker.ietf.org/doc/html/rfc8705#section-2), and either can be configured as the
[token_endpoint_auth_method] of a client:

- `tls_client_auth`: the client certificate is issued by a certificate authority which Authelia trusts, and the client
  is identified by a subject distinguished name or subject alternative name of the certificate. See
  [PKI Client Authentication](#pki-client-authentication).
- `self_signed_tls_client_auth`: the client registers the certificate itself, usually a self-signed one, as part of its
  JSON Web Keys. See [Self-Signed Client Authentication](#self-signed-client-authentication).

In both cases the client proves possession of the private key during the TLS handshake, and the certificate is then
matched against the registration of the client. Neither method uses a client secret.

### Certificate-Bound Access Tokens

[RFC8705 Section 3](https://datatracker.ietf.org/doc/html/rfc8705#section-3) defines Access Tokens which are bound to the
SHA-256 thumbprint of the client certificate, conveyed in the `x5t#S256` member of the `cnf` claim. A resource server
only accepts a bound token when the request presenting it is made over a TLS connection which authenticated the same
certificate. The client certificate used for binding doesn't need to be the one used for client authentication, so a
client which authenticates with another method such as `private_key_jwt` can still receive certificate-bound tokens.
See [Certificate-Bound Tokens](#certificate-bound-tokens).

## Trust Model

{{< callout context="danger" title="Security Notice" icon="outline/alert-octagon" >}}
Authelia can only verify that a client holds the private key of a certificate when the TLS handshake with that client is
performed by Authelia itself. When a reverse proxy terminates TLS the proxy performs the handshake and forwards the
certificate in an HTTP header, and certificates are public, so a certificate header sent by anyone other than that proxy
is a forged credential.
{{< /callout >}}

Authelia therefore always removes the following client certificate headers, from both the headers and the trailers, from
every request whose TCP peer is not a trusted proxy. This happens regardless of whether the [trusted_proxies] option or
the provider [mtls] options are enabled:

- `Client-Cert`
- `Client-Cert-Chain`
- `SSL-Client-Cert`
- `SSL-Client-Verify`
- `SSL-Client-Subject-DN`
- `SSL-Client-Issuer-DN`
- `X-Forwarded-Client-Cert`
- `X-Forwarded-Tls-Client-Cert`
- `X-Forwarded-Tls-Client-Cert-Info`
- `X-Client-Cert-Chain`

The only exception is the leaf and chain headers read by the configured [implementation], which are retained byte for
byte on requests whose TCP peer is in the [trusted_proxies] [networks]. A peer connected via a `unix` socket is always
trusted as a proxy. The other headers sent by that proxy which Authelia never reads, and the headers of every other
implementation, are removed even from a trusted proxy. When the [trusted_proxies] option is disabled, the provider
[mtls] [enabled] option is disabled, or no [implementation] is configured, none of these headers are retained from
anyone.

Authelia can't check that the proxy overwrote a certificate header supplied by the client. Every proxy between the client
and Authelia must therefore overwrite or remove the headers on every request, including requests with no client
certificate. This applies to every route, frontend, or site of the proxy which can reach Authelia, including the authz
subrequest, and not only to the dedicated Mutual-TLS host: a request sent to any other host still arrives from the
trusted proxy, so a forged header which the proxy forwards unchanged is accepted as the client's certificate. See
[Proxy Configuration](#proxy-configuration) for the directives used by each proxy.

Any host inside a trusted network is able to present the public certificate of any client, so only list the addresses
of the proxies in the [networks] option and not shared subnets.

Authelia doesn't merge or rewrite a retained header. A leaf header which arrives on more than one field line, for
example because a proxy appended its value to one supplied by the client, is rejected. The chain header of the
`rfc9440` and `haproxy` implementations may span more than one field line.

## Choosing a Mode

Authelia obtains the client certificate in one of two modes, selected by the provider [implementation] option.

### Proxy Mode

A TLS terminating reverse proxy requests the client certificate and forwards it to Authelia in a header. This is the
mode most deployments use. It's selected by configuring the [implementation] option, which always requires the
[trusted_proxies] option to be enabled, and requires at least one of the [networks] to be configured unless Authelia
listens on a `unix` socket. While an implementation is configured the certificate of the TLS connection to Authelia itself is
ignored, as it belongs to the proxy.

The header names are determined by the implementation and can't be configured:

|   Value   |          Leaf Header          |                Chain Header                |                         Sent but Never Read                          |
| :-------: | :---------------------------: | :----------------------------------------: | :------------------------------------------------------------------: |
| `rfc9440` |         `Client-Cert`         |            `Client-Cert-Chain`             |                                 N/A                                  |
|  `nginx`  |       `SSL-Client-Cert`       |                    N/A                     | `SSL-Client-Verify`, `SSL-Client-Subject-DN`, `SSL-Client-Issuer-DN` |
|  `envoy`  |   `X-Forwarded-Client-Cert`   |   The `Chain` element of the leaf header   |                                 N/A                                  |
|  `caddy`  |         `Client-Cert`         |                    N/A                     |                                 N/A                                  |
| `traefik` | `X-Forwarded-Tls-Client-Cert` | Additional certificates in the leaf header |                  `X-Forwarded-Tls-Client-Cert-Info`                  |
| `haproxy` |         `Client-Cert`         |           `X-Client-Cert-Chain`            |                                 N/A                                  |

The `rfc9440` value suits any proxy which emits both [RFC9440] fields, such as Envoy with its contrib `client_cert`
filter. The headers which are sent but never read are always removed, even from a trusted proxy.

The following encodings are accepted in the leaf header:

- An [RFC9440] Byte Sequence, i.e. `:<base64 DER>:`, as emitted by the `rfc9440` proxies and configured for HAProxy and
  Caddy in this guide. An empty Byte Sequence (`::`) is treated as no certificate.
- URL-escaped PEM, as emitted by the NGINX `$ssl_client_escaped_cert` variable.
- Base64 DER, optionally comma separated, and optionally URL-escaped. The Traefik `passTLSClientCert` middleware emits
  URL-escaped base64 DER.
- The Envoy `X-Forwarded-Client-Cert` text or JSON format. The first element is used, which is the one the edge proxy
  set, and its certificate must match its `Hash`.

### Connection Mode

The [implementation] option is empty and Authelia reads the certificate from its own TLS listener. This is only suitable
when clients connect to Authelia directly, or through a proxy which passes TLS through without terminating it. This
requires Authelia to [serve TLS](../../configuration/miscellaneous/server.md#tls) with the [client_authentication]
option configured as one of the following values:

- `verify_if_given`: a client certificate is optional, but if one is presented it must be signed by one of the
  [client_certificates]. The listener rejects any other certificate during the TLS handshake, which includes the
  self-signed certificates of the `self_signed_tls_client_auth` method. The `tls_client_auth` method is available
  without the [trust_anchors] option in this configuration, as the listener has already verified the chain.
- `request`: a client certificate is requested but isn't required or verified by the listener. This is required for
  clients using the `self_signed_tls_client_auth` method in this mode. The `tls_client_auth` method requires the
  [trust_anchors] option with this value.

The default `require` value is refused when the [mtls] option is enabled without an [implementation], as the certificate
on the connection is then normally that of a proxy and not that of the client.

Certificate-bound Access Tokens presented to the [authz endpoints] are always rejected in connection mode, as the
connection to these endpoints is the proxy's. See [Resource Servers and Authz](#resource-servers-and-authz).

## Endpoint Aliases

It's strongly recommended to serve the Mutual-TLS endpoints on a dedicated hostname, configured via the
[endpoint_aliases] option, and to configure the proxy to request a client certificate only for that hostname. Proxies
choose the client certificate policy by the Server Name Indication of the TLS handshake, so a browser visiting the
regular Authelia hostname is never asked to present a certificate. The aliases are advertised to clients in the
`mtls_endpoint_aliases` discovery metadata value as described by
[RFC8705 Section 5](https://datatracker.ietf.org/doc/html/rfc8705#section-5).

The behavior of an alias host is as follows:

- The alias host resolves to its configured issuer and serves the whole [OpenID Connect 1.0] surface, including the
  authorization and consent endpoints.
- A request arriving on an alias host is treated as a request for the issuer, i.e. the `iss` claim and the audience of a
  client assertion must match the issuer and not the alias.
- An alias host which is outside every session cookie domain has no session, which means it can't be used for any flow
  which requires the user to be authenticated. Clients only use the aliased endpoints for back channel requests such as
  the token, revocation, introspection, and pushed authorization request endpoints.
- A request is only treated as an alias request when its host matches the host of the alias URL exactly, including any
  port. Default ports aren't normalized, so a URL of `https://mtls.{{< sitevar name="domain" nojs="example.com" >}}`
  doesn't match a request whose host is `mtls.{{< sitevar name="domain" nojs="example.com" >}}:443`, and the reverse is
  also true. The host compared is the one the proxy forwards, so configure the URL with the host and port exactly as
  the proxy sends them.

## Client Authentication Methods

### PKI Client Authentication

A client using the `tls_client_auth` method is authenticated when both of the following are true:

1. The certificate chains to one of the [trust_anchors], using the certificates forwarded by the proxy and the
   [intermediates] option to build the chain. Chains forwarded by the proxy are treated as unverified hints and only the
   [trust_anchors] are trusted. The certificate must permit the `clientAuth` extended key usage. In
   [connection mode](#connection-mode) with `verify_if_given` the chain is verified by Authelia's TLS listener against
   the [client_certificates] instead.
2. The certificate matches the one subject option configured for the client. Exactly one of the
   [tls_client_auth_subject_dn], [tls_client_auth_san_dns], [tls_client_auth_san_uri], [tls_client_auth_san_ip], or
   [tls_client_auth_san_email] options must be configured.

The `nginx` and `caddy` implementations forward only the leaf certificate, so the [intermediates] option must contain
every intermediate certificate between the client certificates and the [trust_anchors] when using these
implementations. The `rfc9440`, `haproxy`, `envoy`, and `traefik` implementations can forward the chain the client
presented.

Without the [trust_anchors] option, and without the `verify_if_given` connection mode, the `tls_client_auth` method is
unavailable: a warning is logged and any client configured to use it fails validation. The
`self_signed_tls_client_auth` method and certificate binding continue to function.

### Self-Signed Client Authentication

A client using the `self_signed_tls_client_auth` method is authenticated when the certificate presented is identical to
the first certificate of the `certificate_chain` (the `x5c` parameter) of one of its registered keys. The keys are
configured using the [jwks] or [jwks_uri] option, and at least one key registered with [jwks] must have a
`certificate_chain`. No certificate authority is involved, so the [trust_anchors] option isn't used.

In [connection mode](#connection-mode) this method requires the [client_authentication] option to be configured as
`request`, as `verify_if_given` rejects self-signed certificates during the TLS handshake.

## Certificate-Bound Tokens

Tokens are bound to the client certificate when the provider [enforced] option is enabled, or for a client with the
[tls_client_certificate_bound_access_tokens] option enabled. When binding is required a request which presents no
client certificate is rejected. The provider [enforced] option can't be enabled at the same time as the `enforced`
option of [dpop](../../configuration/identity-providers/openid-connect/provider.md#dpop), as a request can only satisfy
one of them.

An Access Token issued by the authorization endpoint can't be bound to a client certificate, so when binding is required
the client can't be configured with any of the response types which issue one, i.e. `token`, `id_token token`,
`code token`, and `code id_token token`.

### Refresh Token Binding

A grant which is bound to a certificate requires a certificate on every refresh. For a public client the certificate must
be the one the grant is bound to, as described by
[RFC8705 Section 4](https://datatracker.ietf.org/doc/html/rfc8705#section-4).

The grant of a confidential client is by default re-bound to the certificate presented with the refresh request, which
permits the client to rotate its certificate. When the provider [strict_refresh_token_binding] option is enabled the
Refresh Tokens of confidential clients can also only be redeemed with the certificate they are bound to, so a Refresh
Token which was stolen alongside the client credentials can't be redeemed without the original certificate.

A grant which was bound to a certificate while the [mtls] option was enabled can't be redeemed after it's disabled, and
the client must perform a new authorization.

## Resource Servers and Authz

A resource server which accepts certificate-bound Access Tokens must compare the `x5t#S256` member of the `cnf` claim,
from the token itself or from the [Token Introspection] response, with the thumbprint of the certificate of the TLS
connection which presented the token.

Certificate-bound Access Tokens presented to the [authz endpoints] are checked against the
certificate forwarded by the proxy in the header of the configured [implementation]. The proxy must therefore forward
the certificate to the authz subrequest, which means a protected hostname which accepts certificate-bound Access Tokens
must request the client certificate as described for the Mutual-TLS host in the
[Proxy Configuration](#proxy-configuration). In
[connection mode](#connection-mode) these tokens are always rejected at the authz endpoints, as the connection is the
proxy's. When the provider [enforced] option is enabled an Access Token which isn't bound to a certificate is also
rejected at the authz endpoints.

## Examples

### Proxy Mode Example

The following example configures [NGINX](#nginx) as the TLS terminating proxy at `10.0.0.5`, a dedicated Mutual-TLS
hostname, and a client using the `tls_client_auth` method which receives certificate-bound Access Tokens. The
[intermediates] option is required as NGINX forwards only the leaf certificate.

```yaml {title="configuration.yaml"}
server:
  headers:
    trusted_proxies:
      enable: true
      networks:
        - '10.0.0.5/32'
identity_providers:
  oidc:
    mtls:
      enabled: true
      implementation: 'nginx'
      trust_anchors: |
        -----BEGIN CERTIFICATE-----
        ...
        -----END CERTIFICATE-----
      intermediates: |
        -----BEGIN CERTIFICATE-----
        ...
        -----END CERTIFICATE-----
      endpoint_aliases:
        - issuer: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
          url: 'https://mtls.{{< sitevar name="domain" nojs="example.com" >}}'
    clients:
      - client_id: 'mtls-client'
        client_name: 'Mutual-TLS Client'
        grant_types:
          - 'client_credentials'
        token_endpoint_auth_method: 'tls_client_auth'
        tls_client_auth_subject_dn: 'CN=mtls-client,O=Example'
        tls_client_certificate_bound_access_tokens: true
```

The NGINX `server` block of `mtls.{{< sitevar name="domain" nojs="example.com" >}}` adds the
`ssl_verify_client optional_no_ca;` directive and otherwise matches the Authelia portal `server` block of the
[NGINX](../proxies/nginx.md) integration guide, which forwards the certificate via the
[proxy.conf](../proxies/nginx.md#proxyconf) snippet.

### Connection Mode Example

The following example has Authelia terminate TLS itself and verify client certificates which are presented, for clients
connecting to Authelia directly.

```yaml {title="configuration.yaml"}
server:
  tls:
    certificate: '/config/tls/server.crt'
    key: '/config/tls/server.key'
    client_authentication: 'verify_if_given'
    client_certificates:
      - '/config/tls/client-ca.crt'
identity_providers:
  oidc:
    mtls:
      enabled: true
    clients:
      - client_id: 'mtls-client'
        client_name: 'Mutual-TLS Client'
        grant_types:
          - 'client_credentials'
        token_endpoint_auth_method: 'tls_client_auth'
        tls_client_auth_san_dns: 'mtls-client.{{< sitevar name="domain" nojs="example.com" >}}'
```

To use the `self_signed_tls_client_auth` method in this mode, configure the [client_authentication] option as `request`
and the [trust_anchors] option for any `tls_client_auth` clients.

## Proxy Configuration

Each proxy below must forward the certificate on the Mutual-TLS host, and must overwrite or remove the certificate
headers on every other route which reaches Authelia, including the authz subrequest of every protected application. The
examples assume the proxy integration guide of the same proxy has been followed, and show only what to add to it. The
snippets have not been tested with every version of each proxy, so consult the documentation of the proxy.

### RFC9440

The `rfc9440` implementation reads the [RFC9440] `Client-Cert` and `Client-Cert-Chain` headers, and suits any proxy
which emits both fields as Byte Sequences. Envoy with the contrib `client_cert` filter is such a proxy, and the filter
removes incoming copies of both headers on every connection. For any other proxy ensure both headers are overwritten or
removed on every route which reaches Authelia.

### NGINX

The `nginx` implementation reads the `SSL-Client-Cert` header, which contains the URL-escaped PEM certificate. NGINX
forwards only the leaf certificate, so the [intermediates] option is required for the `tls_client_auth` method.
ingress-nginx sends this header when the `nginx.ingress.kubernetes.io/auth-tls-pass-certificate-to-upstream` annotation
is `"true"`. However ingress-nginx isn't covered by this guide: its external authentication subrequest passes the request
headers through, so a client supplied `SSL-Client-Cert` header on an ingress which doesn't set it can reach Authelia from
the trusted ingress controller and be accepted as the client's certificate. Before using the `nginx` implementation
with ingress-nginx, verify that every ingress which reaches Authelia, including through the external authentication
subrequest, overwrites or removes this header.

In NGINX the `proxy_set_header` directive replaces any value supplied by the client, and an empty value removes the
header, so it must be set on every proxied request. The `proxy_set_header` directives of the `http` or `server` level
aren't inherited by a `location` block which sets any `proxy_set_header` directive of its own, which includes the
`location` blocks of the [authelia-location.conf](../proxies/nginx.md#authelia-locationconf) snippets, so the directive
must be present in each of them. The [proxy.conf](../proxies/nginx.md#proxyconf),
[authelia-location.conf](../proxies/nginx.md#authelia-locationconf), and
[authelia-location-basic.conf](../proxies/nginx.md#authelia-location-basicconf) snippets of the
[NGINX](../proxies/nginx.md) integration guide include the following directive for this reason. The variable is empty,
which removes the header, on any `server` block which doesn't request a client certificate.

```nginx
proxy_set_header SSL-Client-Cert $ssl_client_escaped_cert;
```

Add any `location` block which proxies to Authelia and doesn't include one of these snippets, as well as any snippet of
your own, to the list of places this directive is required.

The `server` block of the Mutual-TLS host requests the client certificate with the following directive. The
[proxy.conf](../proxies/nginx.md#proxyconf) snippet already sets the header, so the `proxy_set_header` directive is only
required in a `location` block which doesn't include that snippet. Setting it in addition to the snippet in the same
block sends the header twice, which Authelia rejects.

```nginx
ssl_verify_client optional_no_ca;
```

#### SWAG

The configuration bundled with [SWAG](../proxies/swag.md) doesn't set the `SSL-Client-Cert` header, so a value
supplied by the client is forwarded to Authelia unchanged. This includes the authz subrequest `location` block of its
`authelia-server.conf` file and the `location` blocks of its `authelia.subdomain.conf` site, all of which include its
`/config/nginx/proxy.conf` file. When using Mutual-TLS add the `proxy_set_header` directive above to that
`/config/nginx/proxy.conf` file, or to every `location` block which reaches Authelia. A directive at the `server` level
isn't inherited by these `location` blocks, as `proxy.conf` sets directives of its own. The Authelia snippets used by
[Option 2](../proxies/swag.md#option-2-using-the-authelia-supplementary-configuration-snippets) of the SWAG guide
already include the directive.

#### NGINX Proxy Manager

The `location` blocks which [NGINX Proxy Manager](../proxies/nginx-proxy-manager/index.md) generates itself, i.e. those
of a proxy host configured only via the `Details` tab and those of the `Custom Locations` tab, don't set the
`SSL-Client-Cert` header. When using Mutual-TLS configure every proxy host which reaches Authelia using the `Advanced`
tab and the snippets as described in the NGINX Proxy Manager guide, so every `location` block includes
[proxy.conf](../proxies/nginx.md#proxyconf) or [authelia-location.conf](../proxies/nginx.md#authelia-locationconf). The
`ssl_verify_client optional_no_ca;` directive of the Mutual-TLS host is added to the `Advanced` tab of that proxy host,
outside of any `location` block.

### HAProxy

The `haproxy` implementation reads the `Client-Cert` header, an [RFC9440] Byte Sequence, and the `X-Client-Cert-Chain`
header, the base64 of the concatenated DER chain.

In HAProxy the headers must first be deleted with `del-header` and then set conditionally with `set-header`, so a value
supplied by the client never survives. Delete both headers at the top of every frontend which routes to Authelia,
before the `lua.auth-intercept` rule which performs the auth request, as the auth request copies the headers of the
original request. Add the following to the `fe_http` frontend of the [HAProxy](../proxies/haproxy.md) integration guide
examples and to every other frontend which doesn't request a client certificate:

```haproxy
http-request del-header Client-Cert
http-request del-header X-Client-Cert-Chain
```

The following sets the headers on the frontend of the Mutual-TLS host. The `set-header` rules must come before the
`lua.auth-intercept` rule of the frontend, otherwise the authz subrequest carries no certificate:

```haproxy
bind :443 ssl crt site.pem verify optional ca-verify-file dummy-ca.pem no-ca-names crt-ignore-err all ca-ignore-err all
http-request del-header Client-Cert
http-request del-header X-Client-Cert-Chain
http-request set-header Client-Cert ":%[ssl_c_der,base64]:" if { ssl_c_used }
http-request set-header X-Client-Cert-Chain "%[ssl_c_chain_der,base64]" if { ssl_c_used }
# The lua.auth-intercept rule, if any, comes after the rules above.
```

### Caddy

The `caddy` implementation reads the `Client-Cert` header, an [RFC9440] Byte Sequence. Caddy forwards only the leaf
certificate, so the [intermediates] option is required for the `tls_client_auth` method.

In Caddy `header_up` sets the header on every request. When there is no client certificate the value is `::` from
v2.11.9, which Authelia treats as no certificate. The following sets the header on the site of the Mutual-TLS host:

```caddyfile
tls {
    client_auth {
        mode request
    }
}
reverse_proxy authelia:9091 {
    header_up Client-Cert ":{http.request.tls.client.certificate_der_base64}:"
}
```

Add `header_up -Client-Cert` to every `reverse_proxy` and `forward_auth` directive which targets Authelia on every other
site, including those of the [Caddy](../proxies/caddy.md) integration guide examples. A site level
`request_header -Client-Cert` isn't sufficient on its own, as the default directive order runs `forward_auth` before
`request_header`, so the auth request would still carry the header unless both are placed in a `route` block in that
order.

```caddyfile
(remove-client-certificate) {
    header_up -Client-Cert
}

{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}} {
    reverse_proxy {{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}} {
        import remove-client-certificate
    }
}

app.{{< sitevar name="domain" nojs="example.com" >}} {
    forward_auth {{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}} {
        uri /api/authz/forward-auth
        copy_headers Remote-User Remote-Groups Remote-Name Remote-Email
        import remove-client-certificate
    }
    reverse_proxy app:80
}
```

### Traefik

The `traefik` implementation reads the `X-Forwarded-Tls-Client-Cert` header. The `X-Forwarded-Tls-Client-Cert-Info`
header Traefik also sends is never read and is always removed.

The `passTLSClientCert` middleware only overwrites the header when a certificate is presented, so use
`RequireAnyClientCert` on the Mutual-TLS host and never trust forwarded headers on client facing entry points.

Traefik removes the `X-Forwarded-Tls-Client-Cert` and `X-Forwarded-Tls-Client-Cert-Info` headers on every router,
including the forwardAuth request, when the request doesn't come from an address in the `forwardedHeaders.trustedIPs`
option of the entry point. If the entry point has the `forwardedHeaders.insecure` option enabled, or trusts the
addresses of clients, add a `headers` middleware which removes the headers to every router which reaches Authelia and
isn't the Mutual-TLS router, including the routers of the [Traefik](../proxies/traefik.md) integration guide examples,
and place it before the forwardAuth middleware on the routers which use it.

The following configures the Mutual-TLS router with the `passTLSClientCert` middleware and the `mtls` TLS option, and a
middleware which removes the headers for the other routers:

```yaml
tls:
  options:
    mtls:
      clientAuth:
        clientAuthType: RequireAnyClientCert
http:
  middlewares:
    clientcert:
      passTLSClientCert:
        pem: true
    remove-clientcert:
      headers:
        customRequestHeaders:
          X-Forwarded-Tls-Client-Cert: ''
          X-Forwarded-Tls-Client-Cert-Info: ''
  routers:
    authelia-mtls:
      rule: 'Host(`mtls.{{< sitevar name="domain" nojs="example.com" >}}`)'
      entryPoints:
        - 'websecure'
      service: 'authelia'
      middlewares:
        - 'clientcert'
      tls:
        options: 'mtls'
    authelia:
      rule: 'Host(`{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}`)'
      entryPoints:
        - 'websecure'
      service: 'authelia'
      middlewares:
        - 'remove-clientcert'
      tls: {}
```

### Envoy

The `envoy` implementation reads the `X-Forwarded-Client-Cert` header, including the chain in its `Chain` element. Envoy
proxies which use the contrib `client_cert` filter should use the [RFC9440](#rfc9440) implementation instead.

In Envoy only the `SANITIZE_SET` value of `forward_client_cert_details` is safe on the Mutual-TLS listener. The
`FORWARD_ONLY`, `APPEND_FORWARD`, and `ALWAYS_FORWARD_ONLY` values keep what the client sent. Every other
`HttpConnectionManager` which routes to Authelia, including those of the [Envoy](../proxies/envoy.md) integration guide
examples, must leave `forward_client_cert_details` unset, which defaults to `SANITIZE` and removes the header, or set it
to `SANITIZE` or `SANITIZE_SET`. The header is removed before the `ext_authz` filter runs, so the authz request never
carries a forged value either.

The following configures the Mutual-TLS listener. It matches the listener used by the Envoy integration suite. The
`validation_context` is what makes Envoy request a client certificate during the handshake, and
`trust_chain_verification: ACCEPT_UNTRUSTED` accepts a certificate from any issuer, including the self-signed
certificates of the `self_signed_tls_client_auth` method, as Authelia validates the chain against the [trust_anchors].
The `require_client_certificate: false` value keeps the certificate optional, so a client without one receives an
error from Authelia rather than a failed handshake.

```yaml
# DownstreamTlsContext
require_client_certificate: false
common_tls_context:
  tls_certificates:
    - certificate_chain:
        filename: '/pki/public.chain.pem'
      private_key:
        filename: '/pki/private.pem'
  validation_context:
    trust_chain_verification: 'ACCEPT_UNTRUSTED'
# HttpConnectionManager
forward_client_cert_details: 'SANITIZE_SET'
set_current_client_cert_details:
  cert: true
  chain: true
```

## Troubleshooting

### Certificate Header Removed

When Authelia removes a client certificate header it logs the name of the header and the remote IP at the `debug`
[log level](../../configuration/miscellaneous/logging.md#level), for example
`Removed client certificate header 'SSL-Client-Cert' from request`. If the header of the configured [implementation] is
removed, the TCP peer of the request isn't in the [trusted_proxies] [networks], or the [trusted_proxies] option isn't
enabled. Check the remote IP logged against the [networks] option. If another header is removed from a trusted proxy,
it's either a header which Authelia never reads, or the [implementation] doesn't match the proxy.

### Invalid Client

An `invalid_client` error from the token, revocation, introspection, or pushed authorization request endpoint means
the client failed to authenticate. For the Mutual-TLS methods the usual causes are:

- No certificate reached Authelia, for example because the request wasn't sent to the Mutual-TLS host, the proxy didn't
  request a certificate, or the header was removed as described above.
- For `tls_client_auth`, the certificate doesn't chain to the [trust_anchors], usually because the [intermediates]
  option is missing an intermediate certificate for a proxy which forwards only the leaf, or the subject option of the
  client doesn't match the certificate.
- For `self_signed_tls_client_auth`, the certificate isn't the first certificate of the `certificate_chain` of any
  registered key of the client.

The specific reason is available in the debug logs.

### Other Errors

- An `invalid_request` error stating the client certificate could not be read means the header couldn't be decoded, or
  it was present more than once, usually because a proxy appended its value instead of replacing it.
- An `invalid_request` error stating a certificate is required but none was presented means binding is required, see
  [Certificate-Bound Tokens](#certificate-bound-tokens).
- An `invalid_grant` error stating the certificate doesn't match the certificate the grant is bound to means a refresh
  was attempted with a different certificate, see [Refresh Token Binding](#refresh-token-binding).
- A configuration error stating that the `implementation` option requires trusted proxies means the [trusted_proxies]
  option must be enabled with the [networks] of the proxy.

[RFC8705: OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens]: https://datatracker.ietf.org/doc/html/rfc8705
[RFC8705]: https://datatracker.ietf.org/doc/html/rfc8705
[RFC9440]: https://datatracker.ietf.org/doc/html/rfc9440
[OpenID Connect 1.0]: https://openid.net/connect/
[Token Introspection]: https://datatracker.ietf.org/doc/html/rfc7662
[authz endpoints]: ../../configuration/miscellaneous/server-endpoints-authz.md#schemes
[mtls]: ../../configuration/identity-providers/openid-connect/provider.md#mtls
[enabled]: ../../configuration/identity-providers/openid-connect/provider.md#enabled-2
[enforced]: ../../configuration/identity-providers/openid-connect/provider.md#enforced
[strict_refresh_token_binding]: ../../configuration/identity-providers/openid-connect/provider.md#strict_refresh_token_binding
[implementation]: ../../configuration/identity-providers/openid-connect/provider.md#implementation
[trust_anchors]: ../../configuration/identity-providers/openid-connect/provider.md#trust_anchors
[intermediates]: ../../configuration/identity-providers/openid-connect/provider.md#intermediates
[endpoint_aliases]: ../../configuration/identity-providers/openid-connect/provider.md#endpoint_aliases
[token_endpoint_auth_method]: ../../configuration/identity-providers/openid-connect/clients.md#token_endpoint_auth_method
[tls_client_auth_subject_dn]: ../../configuration/identity-providers/openid-connect/clients.md#tls_client_auth_subject_dn
[tls_client_auth_san_dns]: ../../configuration/identity-providers/openid-connect/clients.md#tls_client_auth_san_dns
[tls_client_auth_san_uri]: ../../configuration/identity-providers/openid-connect/clients.md#tls_client_auth_san_uri
[tls_client_auth_san_ip]: ../../configuration/identity-providers/openid-connect/clients.md#tls_client_auth_san_ip
[tls_client_auth_san_email]: ../../configuration/identity-providers/openid-connect/clients.md#tls_client_auth_san_email
[tls_client_certificate_bound_access_tokens]: ../../configuration/identity-providers/openid-connect/clients.md#tls_client_certificate_bound_access_tokens
[jwks]: ../../configuration/identity-providers/openid-connect/clients.md#jwks
[jwks_uri]: ../../configuration/identity-providers/openid-connect/clients.md#jwks_uri
[trusted_proxies]: ../../configuration/miscellaneous/server.md#trusted_proxies
[networks]: ../../configuration/miscellaneous/server.md#networks
[client_authentication]: ../../configuration/miscellaneous/server.md#client_authentication
[client_certificates]: ../../configuration/miscellaneous/server.md#client_certificates
