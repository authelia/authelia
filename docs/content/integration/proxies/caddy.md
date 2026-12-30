---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Caddy"
description: "An integration guide for Authelia and the Caddy reverse proxy including ForwardAuth middleware configuration examples, deployment tips, and important caveats."
summary: "A guide on integrating Authelia with the Caddy reverse proxy."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 320
toc: true
aliases:
  - /i/caddy
  - /docs/deployment/supported-proxies/caddy.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

[Caddy] is a reverse proxy supported by **Authelia**.

**Authelia** offers integration support for the official forward auth integration method Caddy provides, we don't
officially support any plugin that supports this though we don't specifically prevent such plugins working and there may
be plugins that work fine provided they support the forward authentication specification correctly.

{{< callout context="caution" title="Important" icon="outline/alert-triangle" >}}
When using these guides, it's important to recognize that we cannot provide a guide for every possible
method of deploying a proxy. These guides show a suggested setup only, and you need to understand the proxy
configuration and customize it to your needs. To-that-end, we include links to the official proxy documentation
throughout this documentation and in the [See Also](#see-also) section.
{{< /callout >}}

## Get started

It's **_strongly recommended_** that users setting up _Authelia_ for the first time take a look at our
[Get started](../prologue/get-started.md) guide. This takes you through various steps which are essential to
bootstrapping _Authelia_.

## Requirements

You need the following to run **Authelia** with [Caddy]:

- [Caddy] [v2.11.4](https://github.com/caddyserver/caddy/releases/tag/v2.11.4) or greater

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Earlier versions of [Caddy](https://caddyserver.com) contain vulnerabilities which allow a client to supply the identity
headers such as `Remote-User` to the backend, see [CVE-2026-30851](https://nvd.nist.gov/vuln/detail/CVE-2026-30851) and
[CVE-2026-52845](https://nvd.nist.gov/vuln/detail/CVE-2026-52845). The examples also explicitly remove these headers
before the authorization request.
{{< /callout >}}

## Trusted Proxies and Integration Security

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
In addition to this section which is important to read, you should read the
[Validating Forwarded Authentication](../../reference/guides/validating-forwarded-authentication.md) reference guide
and perform the validation steps as part of your regular security validation routine when using this integration.
{{< /callout >}}

{{< callout context="caution" title="Important: Forwarded Headers" icon="outline/alert-triangle" >}}
You should read the [Forwarded Headers](forwarded-headers) section and this section as part of any proxy configuration.
Especially if you have never read it before.
{{< /callout >}}

{{< callout context="caution" title="Important: Non-Production Example" icon="outline/alert-triangle" >}}
The included example is **NOT** meant for production use. It's used expressly as an example to showcase
how you can configure multiple IP ranges. You should customize this example to fit your specific architecture and needs.
You should only include the specific IP address ranges of the trusted proxies within your architecture and should not
trust entire subnets unless that subnet only has trusted proxies and no other services.
{{< /callout >}}

[Caddy] by default doesn't trust any other proxies and removes potentially fabricated headers that are likely to lead
to security issues, and it is difficult to configure this incorrectly. This is an important security feature that is
common with proxies with good security practices.

You should read the [Caddy Trusted Proxies Documentation] as part of configuring this. It's important to ensure you take
the time to configure this carefully and correctly.

In the example, we have a commented [trusted_proxies] option within the global options block, which must be the first
block in the file. It shows an example of adding the following networks
to the trusted proxy list in [Caddy]:

- 10.0.0.0/8
- 172.16.0.0/12
- 192.168.0.0/16
- fc00::/7

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
If the OpenID Connect 1.0 Provider [Mutual-TLS](../openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md) functionality is used, the client certificate headers must be
removed or overwritten on every route which reaches Authelia, including the authz subrequest, and not only on the
Mutual-TLS host. See the [Caddy](../openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#caddy) section of the Mutual-TLS integration guide.
{{< /callout >}}

## Assumptions and Adaptation

This guide makes a few assumptions. These assumptions may require adaptation in more advanced and complex scenarios. We
can not reasonably have examples for every advanced configuration option that exists. Some of these values can
automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

The following are the assumptions we make:

- Deployment Scenario:
  - Single Host
  - Authelia is deployed as a Container with the container name `{{< sitevar name="host" nojs="authelia" >}}` on port `{{< sitevar name="port" nojs="9091" >}}`
  - Proxy is deployed as a Container on a network shared with Authelia
- The above assumption means that Authelia should be accessible to the proxy on `{{< sitevar name="tls" nojs="http" >}}://{{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}}` and as such:
  - You will have to adapt all instances of the above URL to be `https://` if Authelia configuration has a TLS key and
    certificate defined
  - You will have to adapt all instances of `{{< sitevar name="host" nojs="authelia" >}}` in the URL if:
    - you're using a different container name
    - you deployed the proxy to a different location
  - You will have to adapt all instances of `{{< sitevar name="port" nojs="9091" >}}` in the URL if:
    - you have adjusted the default port in the configuration
  - You will have to adapt the entire URL if:
    - Authelia is on a different host to the proxy
- All services are part of the `{{< sitevar name="domain" nojs="example.com" >}}` domain:
  - This domain and the subdomains will have to be adapted in all examples to match your specific domains unless you're
    just testing or you want to use that specific domain

## Implementation

[Caddy] utilizes the [ForwardAuth](../../reference/guides/proxy-authorization.md#forwardauth) Authz implementation. The
associated [Metadata](../../reference/guides/proxy-authorization.md#forwardauth-metadata) should be considered required.

The examples below assume you are using the default
[Authz Endpoints Configuration](../../configuration/miscellaneous/server-endpoints-authz.md) or one similar to the
following minimal configuration:

```yaml {title="configuration.yaml"}
server:
  endpoints:
    authz:
      forward-auth:
        implementation: 'ForwardAuth'
```

The examples below also assume you are using a
[Session Configuration](../../configuration/session/introduction.md) which includes the `domain`, `authelia_url`, and
`default_redirection_url` as a subkey of the `session.cookies` key as a list item, similar to the following example:

```yaml {title="configuration.yaml"}
session:
  cookies:
    - domain: '{{< sitevar name="domain" nojs="example.com" >}}'
      authelia_url: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
      default_redirection_url: 'https://www.{{< sitevar name="domain" nojs="example.com" >}}'
```

## Configuration

Below you will find commented examples of the following configuration:

- Authelia Portal
- Protected Endpoint (Nextcloud)

{{< callout context="caution" title="Important: Custom Response Headers" icon="outline/alert-triangle" >}}
The examples only remove the default `Remote-User`, `Remote-Groups`, `Remote-Name`, and `Remote-Email` headers sent by
the client. If you configure any other header using the
[headers](../../configuration/miscellaneous/server-endpoints-authz.md#headers) option of the authz endpoint, you must
also remove that header before the authorization request, otherwise the value sent by a client can reach the backend and
it may trust it.

With [Caddy](https://caddyserver.com) add a `request_header` line which removes each header, and add the header to the
`copy_headers` line so that the value from Authelia is forwarded to the backend.
{{< /callout >}}

### Basic examples

This example is the preferred example for integration with [Caddy]. There is an [advanced example](#advanced-examples)
but we _**strongly urge**_ anyone who needs to use this for a particular reason to either reach out to us or Caddy for
support to ensure the basic example covers your use case in a secure way.

#### Subdomain

```caddyfile
## Uncomment & adjust the following global options block to configure specific ranges which should be considered as trustworthy.
## It is important to read the following document before enabling this section:
##     https://www.authelia.com/integration/proxies/caddy/#trusted-proxies-and-integration-security
# {
#         servers {
#                 trusted_proxies static 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 fc00::/7
#         }
# }

# Authelia Portal.
{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}} {
        reverse_proxy {{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}}
}

# Protected Endpoint.
nextcloud.{{< sitevar name="domain" nojs="example.com" >}} {
        ## The route block ensures the directives run in the order they are written.
        route {
                ## Remove the identity headers sent by the client. This must be before the authorization request, as
                ## Authelia does not return these headers for anonymous users, such as when the policy is bypass.
                request_header -Remote-User
                request_header -Remote-Groups
                request_header -Remote-Email
                request_header -Remote-Name

                forward_auth {{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}} {
                        uri /api/authz/forward-auth
                        ## The following commented line is for configuring the Authelia URL in the proxy. We strongly suggest
                        ## this is configured in the Session Cookies section of the Authelia configuration.
                        # uri /api/authz/forward-auth?authelia_url=https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/
                        copy_headers Remote-User Remote-Groups Remote-Email Remote-Name
                }

                reverse_proxy nextcloud:80
        }
}
```

#### Subpath

{{< callout context="caution" title="Important" icon="outline/alert-triangle" >}}
In order to use a subpath, you must also update your Authelia
[server address configuration](../../configuration/miscellaneous/server.md#address) to listen on the new endpoint.
{{< /callout >}}

{{< details "Caddyfile" >}}

```caddyfile
## Uncomment & adjust the following global options block to configure specific ranges which should be considered as trustworthy.
## It is important to read the following document before enabling this section:
##     https://www.authelia.com/integration/proxies/caddy/#trusted-proxies-and-integration-security
# {
#         servers {
#                 trusted_proxies static 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 fc00::/7
#         }
# }

{{</* sitevar name="domain" nojs="example.com" */>}} {
        # Authelia Portal.
        @authelia path /authelia /authelia/*
        handle @authelia {
                reverse_proxy {{</* sitevar name="host" nojs="authelia" */>}}:{{</* sitevar name="port" nojs="9091" */>}}
        }

        # Protected Endpoint.
        @nextcloud path /nextcloud /nextcloud/*
        handle @nextcloud {
                ## The route block ensures the directives run in the order they are written.
                route {
                        ## Remove the identity headers sent by the client. This must be before the authorization request, as
                        ## Authelia does not return these headers for anonymous users, such as when the policy is bypass.
                        request_header -Remote-User
                        request_header -Remote-Groups
                        request_header -Remote-Email
                        request_header -Remote-Name

                        forward_auth {{</* sitevar name="host" nojs="authelia" */>}}:{{</* sitevar name="port" nojs="9091" */>}} {
                                uri /api/authz/forward-auth?authelia_url=https://{{</* sitevar name="domain" nojs="example.com" */>}}/authelia/
                                copy_headers Remote-User Remote-Groups Remote-Email Remote-Name
                        }

                        reverse_proxy nextcloud:80
                }
        }
}
```

{{< /details >}}

### Advanced examples

#### Removing the Authelia Session Header

Some users may wish to prevent the Authelia authorization cookie from reaching the backend. The session cookie itself
is host only and is never sent to the backend. It's theoretically possible to remove the authorization cookie from the
Cookie header. While this is untested, it's likely the following example, which includes a [header_up] directive will
remove that value from the Cookie header provided the configured name for the cookie is `authelia_session`, which
results in an authorization cookie named `__Secure-authelia_session_authz`:

```Caddyfile
nextcloud.{{< sitevar name="domain" nojs="example.com" >}} {
        ## The route block ensures the directives run in the order they are written.
        route {
                ## Remove the identity headers sent by the client. This must be before the authorization request, as
                ## Authelia does not return these headers for anonymous users, such as when the policy is bypass.
                request_header -Remote-User
                request_header -Remote-Groups
                request_header -Remote-Email
                request_header -Remote-Name

                forward_auth {{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}} {
                        uri /api/authz/forward-auth
                        copy_headers Remote-User Remote-Groups Remote-Email Remote-Name
                }

                reverse_proxy nextcloud:80 {
                        header_up Cookie "__Secure-authelia_session_authz=[^;]+" "__Secure-authelia_session_authz=_"
                }
        }
}
```

#### Explicit Forward Auth

The advanced example allows for more flexible customization, however the [basic example](#basic-examples) should be
preferred in _most_ situations. If you are unsure of what you're doing please don't use this method.

{{< callout context="caution" title="Important" icon="outline/alert-triangle" >}}
Making a mistake when configuring the advanced example could lead to authentication bypass or errors.
{{< /callout >}}

{{< details "Caddyfile" >}}

```caddyfile
## Uncomment & adjust the following global options block to configure specific ranges which should be considered as trustworthy.
## It is important to read the following document before enabling this section:
##     https://www.authelia.com/integration/proxies/caddy/#trusted-proxies-and-integration-security
# {
#         servers {
#                 trusted_proxies static 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 fc00::/7
#         }
# }

# Authelia Portal.
{{</* sitevar name="subdomain-authelia" nojs="auth" */>}}.{{</* sitevar name="domain" nojs="example.com" */>}} {
        reverse_proxy {{</* sitevar name="host" nojs="authelia" */>}}:{{</* sitevar name="port" nojs="9091" */>}}
}

# Protected Endpoint.
nextcloud.{{</* sitevar name="domain" nojs="example.com" */>}} {
        ## Remove the identity headers sent by the client. This must be before the authorization request, as
        ## Authelia does not return these headers for anonymous users, such as when the policy is bypass.
        request_header -Remote-User
        request_header -Remote-Groups
        request_header -Remote-Email
        request_header -Remote-Name

        reverse_proxy {{</* sitevar name="host" nojs="authelia" */>}}:{{</* sitevar name="port" nojs="9091" */>}} {
                method GET
                rewrite "/api/authz/forward-auth?authelia_url=https://{{</* sitevar name="subdomain-authelia" nojs="auth" */>}}.{{</* sitevar name="domain" nojs="example.com" */>}}/"

                header_up X-Forwarded-Method {method}
                header_up X-Forwarded-URI {uri}

                ## If the auth request:
                ##   1. Responds with a status code IN the 200-299 range.
                ## Then:
                ##   1. Proxy the request to the backend.
                ##   2. Copy the relevant headers which are present in the auth response and provide them to the backend.
                @good status 2xx
                handle_response @good {
                        @user not vars {http.reverse_proxy.header.Remote-User} ""
                        request_header @user Remote-User {http.reverse_proxy.header.Remote-User}

                        @groups not vars {http.reverse_proxy.header.Remote-Groups} ""
                        request_header @groups Remote-Groups {http.reverse_proxy.header.Remote-Groups}

                        @email not vars {http.reverse_proxy.header.Remote-Email} ""
                        request_header @email Remote-Email {http.reverse_proxy.header.Remote-Email}

                        @name not vars {http.reverse_proxy.header.Remote-Name} ""
                        request_header @name Remote-Name {http.reverse_proxy.header.Remote-Name}
                }
        }

        reverse_proxy nextcloud:80
}
```

{{< /details >}}

## See Also

- [Caddy General Documentation](https://caddyserver.com/docs/)
- [Caddy Forward Auth Documentation]
- [Caddy Trusted Proxies Documentation]
- [Caddy Trusted Proxies Documentation (Global)]
- [Caddy Snippet] Documentation
- [Forwarded Headers]

[Caddy]: https://caddyserver.com
[Caddy Snippet]: https://caddyserver.com/docs/caddyfile/concepts#snippets
[Caddy Forward Auth Documentation]: https://caddyserver.com/docs/caddyfile/directives/forward_auth
[Caddy Trusted Proxies Documentation]: https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#trusted_proxies
[Caddy Trusted Proxies Documentation (Global)]: https://caddyserver.com/docs/caddyfile/options#trusted-proxies
[Forwarded Headers]: forwarded-headers
[trusted_proxies]: https://caddyserver.com/docs/caddyfile/options#trusted-proxies
[header_up]: https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#header_up
[forward_auth]: https://caddyserver.com/docs/caddyfile/directives/forward_auth
