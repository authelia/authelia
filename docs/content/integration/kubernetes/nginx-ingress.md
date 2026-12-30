---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "NGINX Ingress"
description: "A guide to integrating Authelia with the NGINX Kubernetes Ingress controller including ingress annotations, configuration examples, variables, and custom paths."
summary: "A guide to integrating Authelia with the NGINX Kubernetes Ingress."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 555
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

There are two nginx ingress controllers for Kubernetes. The Kubernetes official one [ingress-nginx], and the F5 nginx
official one [nginx-ingress-controller]. We only have integration documentation for [ingress-nginx] and there are no
plans to support the F5 [nginx-ingress-controller].

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The [ingress-nginx](https://kubernetes.github.io/ingress-nginx/) project was
[retired](https://www.kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/) in March 2026 and no longer receives
releases, bug fixes, or security updates. This guide remains available for existing deployments. We recommend new
deployments use another option such as [Traefik](traefik-ingress.md), [Envoy Gateway](envoy/gateway.md), or
[Istio](envoy/istio.md), and that existing deployments migrate to one.
{{< /callout >}}

The [nginx Proxy documentation](../proxies/nginx.md) may also be useful with this ingress even though it's not
specific to Kubernetes.

## Get started

It's **_strongly recommended_** that users setting up _Authelia_ for the first time take a look at our
[Get started](../prologue/get-started.md) guide. This takes you through various steps which are essential to
bootstrapping _Authelia_.

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## NGINX Ingress Controller (ingress-nginx)

If you use NGINX Ingress Controller ([ingress-nginx]) you can protect an ingress with the following annotations. The
example assumes that the public domain Authelia is served on is `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` and there is a
Kubernetes service with the name `authelia` in the `default` namespace with TCP port `80` configured to route to the
Authelia HTTP port and that your cluster is configured with the default
DNS domain name of `cluster.local`.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The following annotations should be applied to an Ingress you wish to protect. They **SHOULD NOT**
be applied to the Authelia Ingress itself.
{{< /callout >}}

### Ingress Annotations

```yaml {title="ingress.yaml"}
annotations:
  nginx.ingress.kubernetes.io/auth-method: 'GET'
  nginx.ingress.kubernetes.io/auth-url: 'http://authelia.default.svc.cluster.local/api/authz/auth-request'
  nginx.ingress.kubernetes.io/auth-signin: 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}?rm=$request_method'
  nginx.ingress.kubernetes.io/auth-response-headers: 'Remote-User,Remote-Name,Remote-Groups,Remote-Email'
```

[ingress-nginx]: https://kubernetes.github.io/ingress-nginx/
[nginx-ingress-controller]: https://docs.nginx.com/nginx-ingress-controller/
