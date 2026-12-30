---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Istio"
description: "A guide to integrating Authelia with the Istio Kubernetes Ingress which uses Envoy and the external authorization filter for authentication and authorization."
summary: "A guide to integrating Authelia with the Istio Kubernetes Ingress."
date: 2025-06-13T14:12:09+00:00
draft: false
images: []
menu:
integration:
parent: "kubernetes"
weight: 553
toc: true
aliases:
  - '/kubernetes/istio/'
  - '/integration/kubernetes/istio/'
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

Istio uses [Envoy] as an Ingress. This means it has a relatively comprehensive integration option.
Istio is supported with Authelia v4.37.0 and higher via the [Envoy] proxy [external authorization] filter.
The example uses the [Authz Endpoints](../../../configuration/miscellaneous/server-endpoints-authz.md) which require
Authelia v4.38.0 or higher.

The [Envoy Proxy documentation](../../proxies/envoy.md) may also be useful with this ingress even though it's not
specific to Kubernetes.

[external authorization]: https://www.envoyproxy.io/docs/envoy/latest/api-v3/extensions/filters/http/ext_authz/v3/ext_authz.proto.html#extensions-filters-http-ext-authz-v3-extauthz

## Get started

It's **_strongly recommended_** that users setting up _Authelia_ for the first time take a look at our
[Get started](../../prologue/get-started.md) guide. This takes you through various steps which are essential to
bootstrapping _Authelia_.

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Example

This example assumes that you have deployed an Authelia pod and you have configured it to be served on the URL
`https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` and there is a Kubernetes Service with the name `authelia` in the `default` namespace with
TCP port `80` configured to route to the Authelia pod's HTTP port and that your cluster is configured with the default
DNS domain name of `cluster.local`.

### Mesh Configuration

The Authelia extension provider is configured in the [MeshConfig] of the mesh. The following examples only show the
necessary portions of the configuration that you add as well as context. You will need to adapt them to your needs.

The `includeAdditionalHeadersInCheck` values send the trusted client address as the `X-Forwarded-For` header and the
scheme determined by [Envoy] as the `X-Forwarded-Proto` header in the authorization request. [Envoy] does not include
the `X-Forwarded-For` header in the authorization request unless it's configured, and Authelia uses the first address
in this header as the client address, so you should not add `x-forwarded-for` to `includeRequestHeadersInCheck` as the
first address can be set by the client.

#### Helm

If you installed Istio using Helm, add the following to the values of the `istiod` chart:

```yaml {title="values.yaml"}
meshConfig:
  extensionProviders:
    - name: 'authelia'
      envoyExtAuthzHttp:
        service: 'authelia.default.svc.cluster.local'
        port: 80
        pathPrefix: '/api/authz/ext-authz/'
        includeRequestHeadersInCheck:
          - 'accept'
          - 'sec-fetch-mode'
          - 'sec-fetch-dest'
          - 'x-requested-with'
          - 'cookie'
          - 'authorization'
          - 'proxy-authorization'
        headersToUpstreamOnAllow:
          - 'remote-*'
          - 'authelia-*'
        includeAdditionalHeadersInCheck:
          X-Forwarded-For: '%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%'
          X-Forwarded-Proto: '%REQ(X-FORWARDED-PROTO)%'
        headersToDownstreamOnDeny:
          - 'set-cookie'
        headersToDownstreamOnAllow:
          - 'set-cookie'
```

#### istioctl

If you installed Istio using `istioctl`, add the following to the IstioOperator manifest used with `istioctl install`:

```yaml {title="istio-operator.yaml"}
apiVersion: 'install.istio.io/v1alpha1'
kind: 'IstioOperator'
spec:
  meshConfig:
    extensionProviders:
      - name: 'authelia'
        envoyExtAuthzHttp:
          service: 'authelia.default.svc.cluster.local'
          port: 80
          pathPrefix: '/api/authz/ext-authz/'
          includeRequestHeadersInCheck:
            - 'accept'
            - 'sec-fetch-mode'
            - 'sec-fetch-dest'
            - 'x-requested-with'
            - 'cookie'
            - 'authorization'
            - 'proxy-authorization'
          headersToUpstreamOnAllow:
            - 'remote-*'
            - 'authelia-*'
          includeAdditionalHeadersInCheck:
            X-Forwarded-For: '%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%'
            X-Forwarded-Proto: '%REQ(X-FORWARDED-PROTO)%'
          headersToDownstreamOnDeny:
            - 'set-cookie'
          headersToDownstreamOnAllow:
            - 'set-cookie'
```

### Authorization Policy

The following [Authorization Policy] applies the above filter extension provider to requests for the
`app.{{< sitevar name="domain" nojs="example.com" >}}` domain which pass through the Istio ingress gateway. An
[Authorization Policy] applies to the workloads matched by its `selector` in the namespace it is created in, or in all
namespaces when it is created in the root namespace which is `istio-system` by default. This example assumes the
ingress gateway is deployed with the `app: istio-ingressgateway` label, and you will need to adjust the `selector` if
this is not the case.

The policy should be applied to the ingress gateway. If it's applied to the sidecar of an application instead, the
client address Authelia receives is the address of the ingress gateway rather than the address of the client.

```yaml {title="authorization-policy.yaml"}
apiVersion: 'security.istio.io/v1'
kind: 'AuthorizationPolicy'
metadata:
  name: 'example'
  namespace: 'istio-system'
spec:
  selector:
    matchLabels:
      app: 'istio-ingressgateway'
  action: 'CUSTOM'
  provider:
    name:  'authelia'
  rules:
    - to:
        - operation:
            hosts:
              - 'app.{{< sitevar name="domain" nojs="example.com" >}}'
```

### Envoy Filter

Authelia does not return the `Remote-User`, `Remote-Groups`, `Remote-Name`, and `Remote-Email` headers for anonymous
users, such as when the policy is `bypass`, so the values sent by a client reach the backend and it may trust them. The
following [EnvoyFilter] removes these headers from every request to the ingress gateway before the request is authorized.
The `INSERT_FIRST` operation is important, as a filter which runs after the authorization request also removes the
headers returned by Authelia. For the same reason you should not remove these headers with a `VirtualService`.

```yaml {title="envoy-filter.yaml"}
apiVersion: 'networking.istio.io/v1alpha3'
kind: 'EnvoyFilter'
metadata:
  name: 'authelia-client-headers'
  namespace: 'istio-system'
spec:
  workloadSelector:
    labels:
      app: 'istio-ingressgateway'
  configPatches:
    - applyTo: 'HTTP_FILTER'
      match:
        context: 'GATEWAY'
        listener:
          filterChain:
            filter:
              name: 'envoy.filters.network.http_connection_manager'
      patch:
        operation: 'INSERT_FIRST'
        value:
          name: 'envoy.filters.http.header_mutation'
          typed_config:
            '@type': 'type.googleapis.com/envoy.extensions.filters.http.header_mutation.v3.HeaderMutation'
            mutations:
              request_mutations:
                - remove: 'remote-user'
                - remove: 'remote-groups'
                - remove: 'remote-name'
                - remove: 'remote-email'
```

{{< callout context="caution" title="Important: Custom Response Headers" icon="outline/alert-triangle" >}}
The examples only remove the default `Remote-User`, `Remote-Groups`, `Remote-Name`, and `Remote-Email` headers sent by
the client. If you configure any other header using the
[headers](../../../configuration/miscellaneous/server-endpoints-authz.md#headers) option of the authz endpoint, you must
also remove that header before the authorization request, otherwise the value sent by a client can reach the backend and
it may trust it.

With Istio add a `remove` entry for each header to the `request_mutations` of the [EnvoyFilter](https://istio.io/latest/docs/reference/config/networking/envoy-filter/). The
`headersToUpstreamOnAllow` in the examples forward every header from Authelia which starts with `remote-` or
`authelia-`, and you must add any other header to it so that the value from Authelia is forwarded to the backend.
{{< /callout >}}

Use the same namespace and labels as the [Authorization Policy](#authorization-policy). Istio recommends checking each
[EnvoyFilter] when upgrading. You can do this by sending a request with a `Remote-User` header to a domain with the
`bypass` policy and confirming the backend does not receive it.

### Gateway API

The [Authorization Policy](#authorization-policy) and [Envoy Filter](#envoy-filter) examples above select the ingress
gateway using the `app: istio-ingressgateway` label. When you use the [Gateway API] Istio automatically deploys a
separate ingress gateway for each [Gateway], in the namespace of the [Gateway] and without this label, so those examples
do not apply to it. Use the following manifests instead, which refer to the [Gateway] using `targetRefs` and require
Istio v1.22 or higher. The [Mesh Configuration](#mesh-configuration) is the same.

These examples assume the following:

1. The [Gateway API] CRDs are installed.
2. The [Gateway] is named `gateway` and is deployed to the `istio-ingress` namespace.
3. There is a TLS Secret named `example-tls` in the `istio-ingress` namespace which is valid for the
   `*.{{< sitevar name="domain" nojs="example.com" >}}` domain.
4. There is a Kubernetes Service with the name `app` in the `default` namespace with TCP port `80` configured to route to
   the application.

The Service Istio deploys for the [Gateway] must preserve the address of the client. See
[External Traffic Policy](../introduction.md#external-traffic-policy) for more information.

#### Gateway and HTTP Route

The Authelia portal also needs its own [HTTPRoute], which can use the same [Gateway].

```yaml {title="gateway.yaml"}
---
apiVersion: 'gateway.networking.k8s.io/v1'
kind: 'Gateway'
metadata:
  name: 'gateway'
  namespace: 'istio-ingress'
spec:
  gatewayClassName: 'istio'
  listeners:
    - name: 'https'
      hostname: '*.{{< sitevar name="domain" nojs="example.com" >}}'
      port: 443
      protocol: 'HTTPS'
      tls:
        mode: 'Terminate'
        certificateRefs:
          - name: 'example-tls'
      allowedRoutes:
        namespaces:
          from: 'All'
---
apiVersion: 'gateway.networking.k8s.io/v1'
kind: 'HTTPRoute'
metadata:
  name: 'app'
  namespace: 'default'
spec:
  parentRefs:
    - name: 'gateway'
      namespace: 'istio-ingress'
      sectionName: 'https'
  hostnames:
    - 'app.{{< sitevar name="domain" nojs="example.com" >}}'
  rules:
    - matches:
        - path:
            type: 'PathPrefix'
            value: '/'
      backendRefs:
        - name: 'app'
          port: 80
```

#### Gateway Authorization Policy

The [Authorization Policy] must be in the same namespace as the [Gateway]. The `hosts` should only include the domains
you wish to protect, and should not include the domain of the Authelia portal.

```yaml {title="gateway-authorization-policy.yaml"}
---
apiVersion: 'security.istio.io/v1'
kind: 'AuthorizationPolicy'
metadata:
  name: 'example'
  namespace: 'istio-ingress'
spec:
  targetRefs:
    - group: 'gateway.networking.k8s.io'
      kind: 'Gateway'
      name: 'gateway'
  action: 'CUSTOM'
  provider:
    name: 'authelia'
  rules:
    - to:
        - operation:
            hosts:
              - 'app.{{< sitevar name="domain" nojs="example.com" >}}'
```

#### Gateway Envoy Filter

This removes the same headers sent by the client as the [Envoy Filter](#envoy-filter) example for the same reasons, and
must also be in the same namespace as the [Gateway]. You should not remove these headers with a `RequestHeaderModifier`
filter in the [HTTPRoute], as this also removes the headers returned by Authelia.

```yaml {title="gateway-envoy-filter.yaml"}
---
apiVersion: 'networking.istio.io/v1alpha3'
kind: 'EnvoyFilter'
metadata:
  name: 'authelia-client-headers'
  namespace: 'istio-ingress'
spec:
  targetRefs:
    - group: 'gateway.networking.k8s.io'
      kind: 'Gateway'
      name: 'gateway'
  configPatches:
    - applyTo: 'HTTP_FILTER'
      match:
        context: 'GATEWAY'
        listener:
          filterChain:
            filter:
              name: 'envoy.filters.network.http_connection_manager'
      patch:
        operation: 'INSERT_FIRST'
        value:
          name: 'envoy.filters.http.header_mutation'
          typed_config:
            '@type': 'type.googleapis.com/envoy.extensions.filters.http.header_mutation.v3.HeaderMutation'
            mutations:
              request_mutations:
                - remove: 'remote-user'
                - remove: 'remote-groups'
                - remove: 'remote-name'
                - remove: 'remote-email'
```

## FAQ

### The Istio ingress gateway is behind another proxy which terminates TLS, how do I configure that?

By default the Istio ingress gateway does not trust the `X-Forwarded-For` and `X-Forwarded-Proto` headers sent to it. If
another proxy such as a cloud load balancer terminates TLS and sends requests to the ingress gateway over plain HTTP,
the `X-Forwarded-Proto` header is replaced with `http` and the client address is the address of that proxy. Authelia
then rejects the requests with a `400 Bad Request` status code and logs an error stating the Target URL has an insecure
scheme `http`.

To resolve this set `numTrustedProxies` to the number of trusted proxies in front of the ingress gateway, each of which
must append to the `X-Forwarded-For` header, as described in the Istio [Network Topologies] documentation. For example,
using the [MeshConfig]:

```yaml {title="values.yaml"}
meshConfig:
  defaultConfig:
    gatewayTopology:
      numTrustedProxies: 1
```

You must restart the ingress gateway pods after changing this option. This option trusts these headers based on the
number of hops rather than the address of the proxy, so the ingress gateway should only be reachable via the trusted
proxies.

## See Also

- Istio [External Authentication](https://istio.io/latest/docs/tasks/security/authorization/authz-custom/) Documentation
- Istio [Authorization Policy] Documentation
- Istio [Kubernetes Gateway API](https://istio.io/latest/docs/tasks/traffic-management/ingress/gateway-api/) Documentation
- Istio [IstioOperator Options](https://istio.io/latest/docs/reference/config/istio.operator.v1alpha1/) Documentation
- Istio [Helm Installation](https://istio.io/latest/docs/setup/install/helm/) Documentation
- Istio [MeshConfig Extension Provider EnvoyExtAuthz HTTP Provider](https://istio.io/latest/docs/reference/config/istio.mesh.v1alpha1/#MeshConfig-ExtensionProvider-EnvoyExternalAuthorizationHttpProvider) Documentation

[Authorization Policy]: https://istio.io/latest/docs/reference/config/security/authorization-policy/
[EnvoyFilter]: https://istio.io/latest/docs/reference/config/networking/envoy-filter/
[Gateway API]: https://gateway-api.sigs.k8s.io/
[Gateway]: https://gateway-api.sigs.k8s.io/api-types/gateway/
[HTTPRoute]: https://gateway-api.sigs.k8s.io/api-types/httproute/
[MeshConfig]: https://istio.io/latest/docs/reference/config/istio.mesh.v1alpha1/
[Network Topologies]: https://istio.io/latest/docs/ops/configuration/traffic-management/network-topologies/
[Envoy]: https://www.envoyproxy.io/
