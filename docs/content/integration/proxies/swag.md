---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "SWAG"
description: "An integration guide for Authelia and the SWAG reverse proxy which is an NGINX-based container with bundled configurations for easy and streamlined proxy setup."
summary: "A guide on integrating Authelia with SWAG."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 351
toc: true
aliases:
  - /i/swag
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

[SWAG] is a reverse proxy supported by **Authelia**. It's an [NGINX] proxy container with bundled configurations to make
your life easier.

{{< callout context="caution" title="Important" icon="outline/alert-triangle" >}}
When using these guides, it's important to recognize that we cannot provide a guide for every possible
method of deploying a proxy. These guides show a suggested setup only, and you need to understand the proxy
configuration and customize it to your needs. To-that-end, we include links to the official proxy documentation
throughout this documentation and in the [See Also](#see-also) section.
{{< /callout >}}

## Introduction

As [SWAG] is a [NGINX] proxy with curated configurations, integration of **Authelia** with [SWAG] is very easy and you
only need to enabled two includes.

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
All paths in this guide are the locations inside the container. You will have to either edit the files within
the container or adapt the path to the path you have mounted the relevant container path to.
{{< /callout >}}

## Get started

It's **_strongly recommended_** that users setting up _Authelia_ for the first time take a look at our
[Get started](../prologue/get-started.md) guide. This takes you through various steps which are essential to
bootstrapping _Authelia_.

## Requirements

[SWAG] supports the required [NGINX](nginx.md#requirements) requirements for **Authelia** out-of-the-box.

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

To configure trusted proxies for [SWAG] see the [NGINX] section on [Trusted Proxies](nginx.md#trusted-proxies-and-integration-security).
Adapting this to [SWAG] is beyond the scope of this documentation.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
If the OpenID Connect 1.0 Provider [Mutual-TLS](../openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md) functionality is used, the client certificate headers must be
removed or overwritten on every route which reaches Authelia, including the authz subrequest, and not only on the
Mutual-TLS host. See the [SWAG](../openid-connect/oauth-2.0-mutual-tls-client-authentication-and-binding.md#swag) section of the Mutual-TLS integration guide.
The configuration bundled with [SWAG](https://docs.linuxserver.io/general/swag) doesn't remove the `SSL-Client-Cert` header used by the `nginx`
implementation.
{{< /callout >}}

## Assumptions and Adaptation

This guide makes a few assumptions. These assumptions may require adaptation in more advanced and complex scenarios. We
can not reasonably have examples for every advanced configuration option that exists. Some of these values can
automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

The following are the assumptions we make:

- You have followed the [Get Started](../prologue/get-started.md) guide and configured
- Deployment Scenario:
  - Single Host
  - Authelia is deployed as a Container with the container name `{{< sitevar name="host" nojs="authelia" >}}` on port `{{< sitevar name="port" nojs="9091" >}}`
  - Proxy is deployed as a Container on a network shared with Authelia
- The above assumption means that Authelia should be accessible to the proxy on `{{< sitevar name="tls" nojs="http" >}}://{{< sitevar name="host" nojs="authelia" >}}:{{< sitevar name="port" nojs="9091" >}}` and as such:
  - You will have to adapt all instances of the above URL to be `https://` if Authelia configuration has a TLS key and
    certificate defined
  - You will have to adapt all instances of `{{< sitevar name="host" nojs="authelia" >}}` in the URL if:
    - You're using a different container name
    - You deployed the proxy to a different location
  - You will have to adapt all instances of `{{< sitevar name="port" nojs="9091" >}}` in the URL if:
    - You have adjusted the default port in the configuration
  - You will have to adapt the entire URL if:
    - Authelia is on a different host to the proxy
- All services are part of the `{{< sitevar name="domain" nojs="example.com" >}}` domain:
  - This domain and the subdomains will have to be adapted in all examples to match your specific domains unless you're
    just testing or you want to use that specific domain

## Docker Compose

The following docker compose example has various applications suitable for setting up an example environment.

It uses the [SWAG] image from [linuxserver.io] which includes ACME and the
[reverse-proxy-confs](https://github.com/linuxserver/reverse-proxy-confs) configuration examples in the
`/config/nginx/proxy-confs` directory.

```yaml {title="compose.yaml"}
---
networks:
  net:
    driver: 'bridge'

services:
  swag:
    container_name: 'swag'
    image: 'lscr.io/linuxserver/swag'
    restart: 'unless-stopped'
    networks:
      net:
        aliases:
          - '{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}'
    ports:
      - '80:80'
      - '443:443'
    volumes:
      - '${PWD}/data/swag:/config'
    environment:
      PUID: '1000'
      PGID: '1000'
      TZ: 'Australia/Melbourne'
      URL: '{{< sitevar name="domain" nojs="example.com" >}}'
      SUBDOMAINS: 'www,whoami,{{< sitevar name="subdomain-authelia" nojs="auth" >}},organizr'
      VALIDATION: 'http'
      STAGING: 'true'
    cap_add:
      - 'NET_ADMIN'
  authelia:
    container_name: '{{< sitevar name="host" nojs="authelia" >}}'
    image: 'authelia/authelia'
    restart: 'unless-stopped'
    networks:
      net: {}
    volumes:
      - '${PWD}/data/authelia/config:/config'
    environment:
      TZ: 'Australia/Melbourne'
  organizr:
    container_name: 'organizr'
    image: 'organizr/organizr'
    restart: 'unless-stopped'
    networks:
      net: {}
    volumes:
      - '${PWD}/data/organizr/config:/config'
    environment:
      PUID: '1000'
      PGID: '1000'
      TZ: 'Australia/Melbourne'
  whoami:
    container_name: 'whoami'
    image: 'docker.io/traefik/whoami'
    restart: 'unless-stopped'
    networks:
      net: {}
    environment:
      TZ: 'Australia/Melbourne'
...
```

## Configuration Options

There are two configuration options for [SWAG]. The recommended option is
[Using the Default Configuration](#option-1-using-the-default-configuration).

### Option 1: Using the Default Configuration

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The configuration bundled with [SWAG](https://docs.linuxserver.io/general/swag) uses the `$http_host` variable to construct the `X-Original-URL` header and the
redirection URL. This variable is empty when clients use HTTP/3, which prevents Authelia from determining the URL of the
request. If you enable HTTP/3 (i.e. the `listen 443 quic;` directives) you should use
[Option 2](#option-2-using-the-authelia-supplementary-configuration-snippets), which requires [NGINX](https://www.nginx.com/) 1.29.8 or newer,
until [SWAG](https://docs.linuxserver.io/general/swag) includes a fix for this.
{{< /callout >}}

#### Configure Authelia Site Configuration

1. In the `/config/nginx/proxy-confs/` directory copy `authelia.subdomain.conf.sample` to `authelia.subdomain.conf`.
2. Edit `authelia.subdomain.conf` and adjust `server_name authelia.*;` to be `server_name {{< sitevar name="subdomain-authelia" nojs="auth" >}}.*;`.

#### Configure Organizr Site Configuration

We're using Organizr as an example application.

1. In the `/config/nginx/proxy-confs/` directory copy `organizr.subdomain.conf.sample` to `organizr.subdomain.conf`.
2. Edit `organizr.subdomain.conf` and remove the leading `#` (i.e. uncomment) the
   `#include /config/nginx/authelia-server.conf;` line and the `#include /config/nginx/authelia-location.conf;` line.

#### Restart the Container

Once these changes have occurred you can restart [SWAG] and Organizr and Authelia should be configured correctly.

### Option 2: Using the Authelia Supplementary Configuration Snippets

See standard [NGINX](nginx.md) guide (which _can be used_ with [SWAG]) and run Authelia as its own subdomain.

The snippets use the `$is_request_port` and `$request_port` variables which require [NGINX] 1.29.8 or newer. At the
time of writing [SWAG] includes [NGINX] 1.30.4 which meets this requirement.

#### Prerequisite Steps

In the [SWAG] `/config` mount which is mounted to `${PWD}/data/swag` in our example:

1. Create a folder named `snippets/authelia`:
   - The `mkdir -p ${PWD}/data/swag/nginx/snippets/authelia` command should achieve this on Linux.
2. Create the `${PWD}/data/swag/nginx/snippets/authelia/location.conf` file which can be found [here](nginx.md#authelia-locationconf).
3. Create the `${PWD}/data/swag/nginx/snippets/authelia/authrequest.conf` file which can be found [here](nginx.md#authelia-authrequestconf).
   - If you uncomment the Legacy Method lines, ensure you adjust the line `# error_page 401 =302 https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/?rd=$target_url;` replacing `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/` with your external Authelia URL. The default Modern Method requires no adjustment.

#### Protected Application

In the server configuration for the application you want to protect:

1. Edit the `/config/nginx/proxy-confs/` file for the application you wish to protect.
2. Under the `#include /config/nginx/authelia-server.conf;` line which should be within the `server` block
   but not inside any `location` blocks add the following line: `include /config/nginx/snippets/authelia/location.conf;`.
3. Under the `#include /config/nginx/authelia-location.conf;` line which should be within the applications
   `location` block add the following line `include /config/nginx/snippets/authelia/authrequest.conf;`.

#### Example

```nginx
server {
    listen 443 ssl;
    listen [::]:443 ssl;

    server_name whoami.*;

    include /config/nginx/ssl.conf;

    client_max_body_size 0;

    # Authelia: Step 1.
    #include /config/nginx/authelia-server.conf;
    include /config/nginx/snippets/authelia/location.conf;

    location / {
        # Authelia: Step 2.
        #include /config/nginx/authelia-location.conf;
        include /config/nginx/snippets/authelia/authrequest.conf;

        include /config/nginx/proxy.conf;
        include /config/nginx/resolver.conf;
        set $upstream_app whoami;
        set $upstream_port 80;
        set $upstream_proto http;
        proxy_pass $upstream_proto://$upstream_app:$upstream_port;
    }
}
```

## See Also

- [Authelia NGINX Integration Documentation](nginx.md)
- [LinuxServer.io Setting Up Authelia With SWAG Documentation / Blog Post](https://www.linuxserver.io/blog/2020-08-26-setting-up-authelia)
- [NGINX ngx_http_auth_request_module Module Documentation](https://nginx.org/en/docs/http/ngx_http_auth_request_module.html)
- [Forwarded Headers]

[SWAG]: https://docs.linuxserver.io/general/swag
[NGINX]: https://www.nginx.com/
[Forwarded Headers]: forwarded-headers
[linuxserver.io]: https://www.linuxserver.io/
