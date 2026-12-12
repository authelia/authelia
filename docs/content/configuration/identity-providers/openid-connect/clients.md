---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "OpenID Connect 1.0 Clients"
description: "Configuring the Authelia OpenID Connect 1.0 registered clients including client identifiers, secrets, grant types, scopes, and redirect URI configuration."
summary: "Authelia can operate as an OpenID Connect 1.0 Provider. This section describes how to configure the registered clients."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 110220
toc: true
aliases:
  - /c/oidc/registered-clients
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

This section covers specifics regarding configuring the providers registered clients for [OpenID Connect 1.0]. For the
provider specific configuration and information not related to clients see the [OpenID Connect 1.0 Provider](provider.md)
documentation.

More information about OpenID Connect 1.0 can be found in the [roadmap](../../../roadmap/active/openid-connect.md) and
in the [integration](../../../integration/openid-connect/introduction.md) documentation.

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'unique-client-identifier'
        client_name: 'My Application'
        logo_uri: 'https://{{< sitevar name="domain" nojs="example.com" >}}/logo.png'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        sector_identifier_uri: 'https://{{< sitevar name="domain" nojs="example.com" >}}/sector.json'
        public: false
        application_type: 'web'
        redirect_uris:
          - 'https://oidc.{{< sitevar name="domain" nojs="example.com" >}}:8080/oauth2/callback'
        request_uris:
          - 'https://oidc.{{< sitevar name="domain" nojs="example.com" >}}:8080/oidc/request-object.jwk'
        backchannel_logout_uri: 'https://oidc.{{< sitevar name="domain" nojs="example.com" >}}:8080/oauth2/logout/backchannel'
        backchannel_logout_session_required: false
        frontchannel_logout_uri: 'https://oidc.{{< sitevar name="domain" nojs="example.com" >}}:8080/oauth2/logout/frontchannel'
        frontchannel_logout_session_required: false
        audience:
          - 'https://app.{{< sitevar name="domain" nojs="example.com" >}}'
        resource:
          - 'https://api.{{< sitevar name="domain" nojs="example.com" >}}'
        introspection_audience: []
        scopes:
          - 'openid'
          - 'groups'
          - 'email'
          - 'profile'
        grant_types:
          - 'refresh_token'
          - 'authorization_code'
        response_types:
          - 'code'
        response_modes:
          - 'form_post'
          - 'query'
          - 'fragment'
        authorization_policy: 'two_factor'
        lifespan: ''
        claims_policy: ''
        requested_audience_mode: 'explicit'
        requested_resource_mode: 'explicit'
        audience_strategy: ''
        resource_strategy: ''
        consent_mode: 'explicit'
        pre_configured_consent_duration: '1 week'
        require_pushed_authorization_requests: false
        require_signed_request_object: false
        require_pkce: false
        pkce_challenge_method: 'S256'
        allow_online_refresh_tokens: false
        disable_refresh_token_rotation: false
        device_code_verification_uri_complete: false
        authorization_signed_response_key_id: ''
        authorization_signed_response_alg: 'RS256'
        authorization_encrypted_response_key_id: ''
        authorization_encrypted_response_alg: 'none'
        authorization_encrypted_response_enc: 'A128CBC-HS256'
        id_token_signed_response_key_id: ''
        id_token_signed_response_alg: 'RS256'
        id_token_encrypted_response_key_id: ''
        id_token_encrypted_response_alg: 'none'
        id_token_encrypted_response_enc: 'A128CBC-HS256'
        access_token_signed_response_key_id: ''
        access_token_signed_response_alg: 'none'
        access_token_encrypted_response_key_id: ''
        access_token_encrypted_response_alg: 'none'
        access_token_encrypted_response_enc: 'A128CBC-HS256'
        userinfo_signed_response_key_id: ''
        userinfo_signed_response_alg: 'none'
        userinfo_encrypted_response_key_id: ''
        userinfo_encrypted_response_alg: 'none'
        userinfo_encrypted_response_enc: 'A128CBC-HS256'
        introspection_signed_response_key_id: ''
        introspection_signed_response_alg: 'none'
        introspection_encrypted_response_key_id: ''
        introspection_encrypted_response_alg: 'none'
        introspection_encrypted_response_enc: 'A128CBC-HS256'
        request_object_signing_alg: 'RS256'
        request_object_encryption_alg: ''
        request_object_encryption_enc: ''
        token_endpoint_auth_method: 'client_secret_basic'
        token_endpoint_auth_signing_alg: 'RS256'
        revocation_endpoint_auth_method: 'client_secret_basic'
        revocation_endpoint_auth_signing_alg: 'RS256'
        introspection_endpoint_auth_method: 'client_secret_basic'
        introspection_endpoint_auth_signing_alg: 'RS256'
        jwks_uri: ''
        jwks:
          - key_id: 'example'
            algorithm: 'RS256'
            use: 'sig'
            key: |
              -----BEGIN RSA PUBLIC KEY-----
              ...
              -----END RSA PUBLIC KEY-----
            certificate_chain: |
              -----BEGIN CERTIFICATE-----
              ...
              -----END CERTIFICATE-----
              -----BEGIN CERTIFICATE-----
              ...
              -----END CERTIFICATE-----
```

## Options

### client_id

{{< confkey type="string" required="yes" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
We generally recommend using a semi-long random alphanumeric string for this value. See below for
specific limitations.
{{< /callout >}}

The Client ID for this client. It must exactly match the Client ID configured in the application consuming this client.

Valid Client ID's have the following characteristics:

- Less than or equal to 100 characters.
- Only contains [RFC3986 Unreserved Characters](https://datatracker.ietf.org/doc/html/rfc3986#section-2.3).
- Completely unique from other configured clients.

### client_name

{{< confkey type="string" default="*same as id*" required="no" >}}

A friendly name for this client shown in the UI. This defaults to the same as the ID.

### logo_uri

{{< confkey type="string" required="no" >}}

URL of an image displayed alongside the [client_name](#client_name) on the consent screen. Defined by
[OpenID Connect Dynamic Client Registration 1.0](https://openid.net/specs/openid-connect-registration-1_0.html#ClientMetadata)
and [RFC 7591](https://datatracker.ietf.org/doc/html/rfc7591#section-2). Must be an absolute HTTPS URL pointing to a
valid image file. The URL must be reachable from both the End-User's network and the Authelia server: the image is
fetched directly by the End-User's browser when rendering the consent screen, and Authelia fetches it during
configuration validation to verify it is an image. If Authelia cannot fetch the URL or the response is not an image, a
warning is logged but startup is not prevented.

When omitted, no logo is rendered and the consent screen layout is unchanged.

The host of the URL is automatically appended to the `img-src` directive of the
[Content-Security-Policy](../../miscellaneous/server.md#headers) header served with the consent page for the active
flow. The host is only appended for the in-flight client; other clients' logo hosts are not exposed. Operators using a
custom `csp_template` can opt in to the same behavior by including the `${OIDC_CLIENT_LOGO_URIS}` placeholder in their `img-src`
directive; otherwise the operator is responsible for allow-listing logo hosts in their own policy.

### client_secret

{{< confkey type="string" required="situational" >}}

The shared secret between Authelia and the application consuming this client. This secret must match the secret
configured in the application.

This secret must be generated by the administrator and can be done by following the
[How Do I Generate a Client Identifier or Client Secret](../../../integration/openid-connect/frequently-asked-questions.md#how-do-i-generate-a-client-identifier-or-client-secret) FAQ.

This must be provided when the client is a confidential client type provided with the exception if you've configured a
[token_endpoint_auth_method](#token_endpoint_auth_method) that uses a credential type that isn't a secret (i.e. a key), and
must be blank when using the public client type. To set the client type to public see the [public](#public)
configuration option.

### sector_identifier_uri

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Because adjusting this option will inevitably change the `sub` claim of all tokens generated for
the specified client, changing this should cause the relying party to detect all future authorizations as completely new
users.
{{< /callout >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
This **must** either not be configured at all i.e. commented or completely absent from the
configuration, or it must be an absolute HTTPS URL which contains a valid sector identifier JSON document. Configuration
of this option with the `https://` scheme per the requirements will cause Authelia to validate this JSON document.
{{< /callout >}}

A valid `sector_identifier_uri` will:

1. Have the scheme `https://`.
2. Be the absolute URI of a JSON document which:
   1. Is a JSON array of strings (URIs).
   2. Has every URI registered with this clients [redirect_uris](#redirect_uris) when compared using an exact string
      match as defined in [OAuth 2.0 Security Best Current Practice Section 2.1].
   3. May or may not have additional [redirect_uris](#redirect_uris) from other clients.

[OAuth 2.0 Security Best Current Practice Section 2.1]: https://datatracker.ietf.org/doc/html/draft-ietf-oauth-security-topics#section-2.1

Authelia utilizes UUID version 4 subject identifiers. By default the public [Subject Identifier Type] is utilized for
all clients. This means the subject identifiers will be the same for all clients. This configuration option enables
[Pairwise Identifier Algorithm] for this client, and configures the sector identifier utilized for both the storage and
the lookup of the subject identifier.

1. All clients who do not have this configured will generate the same subject identifier for a particular user
   regardless of which client obtains the ID token.
2. All clients which have the same sector identifier will:
   1. Have the same subject identifier for a particular user when compared to clients with the same sector identifier.
   2. Have a completely different subject identifier for a particular user when compared to:
      1. Any client with the public subject identifier type.
      2. Any client with a differing `sector_identifier_uri`.

In specific but limited scenarios this option is beneficial for privacy reasons. In particular this is useful when the
party utilizing the _Authelia_ [OpenID Connect 1.0] Authorization Server is foreign and not controlled by the user. It would
prevent the third party utilizing the subject identifier with another third party in order to track the user.

Keep in mind depending on the other claims they may still be able to perform this tracking and it is not a silver
bullet. There are very few benefits when utilizing this in a homelab or business where no third party is utilizing
the server.

### public

{{< confkey type="boolean" default="false" required="no" >}}

This enables the public client type for this client. This is for clients that are not capable of maintaining
confidentiality of credentials, you can read more about client types in [RFC6749 Section 2.1]. This is particularly
useful for SPA's and CLI tools. This option requires setting the [client secret](#client_secret) to a blank string.

As a private-use URI scheme or a loopback redirect URI does not prove the identity of a public client, as described in
[RFC8252 Section 8.6](https://datatracker.ietf.org/doc/html/rfc8252#section-8.6), an authorization request from a public
client with the `prompt` value `none` is only processed without user interaction when its redirect URI uses the
`https` scheme and a host which is not a loopback address or `localhost`. Otherwise the client receives the
`consent_required` error. Public clients are also unable to use the hybrid flow with a redirect URI which is not
considered secure.

For the same reason a public client is always required to provide explicit consent, regardless of the
[consent_mode](#consent_mode), unless the redirect URI of the authorization request uses the `https` scheme and a host
which is not a loopback address or `localhost`, and the consent can not be remembered. See
[RFC10017 Section 6.3.3.2](https://datatracker.ietf.org/doc/html/rfc10017#section-6.3.3.2).

### application_type

{{< confkey type="string" default="web" required="no" >}}

The kind of application the client is as defined by the `application_type` metadata of
[OpenID Connect Dynamic Client Registration 1.0](https://openid.net/specs/openid-connect-registration-1_0.html#ClientMetadata).
The value must be either `web` or `native`.

A `native` application is an application installed on the device of the user such as a desktop or mobile application.
Native applications which receive the authorization response on the loopback interface listen on a port which is
assigned by the operating system when the authorization request is made, so a registered loopback redirect URI matches
a requested redirect URI with the same scheme, host, and path on any port only when the client is a `native`
application as described by [RFC8252 Section 7.3](https://datatracker.ietf.org/doc/html/rfc8252#section-7.3). For
example the registered redirect URI `http://127.0.0.1/callback` matches the requested redirect URI
`http://127.0.0.1:51004/callback`. A `web` application, whether it is a [public](#public) or a confidential client, must
request a loopback redirect URI with exactly the registered port.

When this option is not configured it is `native` if the client is a [public](#public) client which does not use the
`implicit` [grant type](#grant_types) and has a [redirect URI](#redirect_uris) which is a loopback redirect URI using
the `http` scheme, uses a private-use URI scheme, or is `urn:ietf:wg:oauth:2.0:oob`. Otherwise it is `web`.

The following additional rules apply to `native` applications:

1. [PKCE](provider.md#enforce_pkce) is required unless the [enforce_pkce](provider.md#enforce_pkce) option is `never`,
   whether or not the client is a [public](#public) client, as described by
   [RFC8252 Section 8.1](https://datatracker.ietf.org/doc/html/rfc8252#section-8.1).
2. The `implicit` [grant type](#grant_types), and therefore any [response type](#response_types) which returns an
   `id_token` or `token` from the authorization endpoint, is not permitted as the implicit flow can not be protected by
   PKCE as described by [RFC8252 Section 8.2](https://datatracker.ietf.org/doc/html/rfc8252#section-8.2).
3. When this option is explicitly configured as `native` a warning is logged at startup for a loopback
   [redirect URI](#redirect_uris) which uses a name such as `localhost` instead of the `127.0.0.1` or `[::1]` loopback
   IP address as described by [RFC8252 Section 7.3](https://datatracker.ietf.org/doc/html/rfc8252#section-7.3), and for
   a private-use URI scheme which is not a domain name under the control of the application expressed in reverse order
   such as `com.example.app` as described by
   [RFC8252 Section 7.1](https://datatracker.ietf.org/doc/html/rfc8252#section-7.1).

A warning is logged at startup for a `web` application with a [redirect URI](#redirect_uris) which uses a private-use URI
scheme, as only native applications receive the authorization response this way.

### redirect_uris

{{< confkey type="list(string)" required="yes" >}}

A list of valid callback URIs this client will redirect to. All other callbacks will be considered unsafe. The URIs are
case-sensitive and they differ from application to application - the community has provided
[a list of URL´s for common applications](../../../integration/openid-connect/introduction.md).

Some restrictions that have been placed on clients and
their redirect URIs are as follows:

1. If a client attempts to authorize with Authelia and its redirect URI is not listed in the client configuration the
   attempt to authorize will fail and an error will be generated.
2. The redirect URIs are case-sensitive.
3. The URI must include a scheme. Any scheme other than `http` or `https` is a private-use URI scheme which is only
   expected for a `native` [application_type](#application_type).
4. The `http` scheme may only be used when the [application_type](#application_type) is `native` and the host is a
   loopback address such as `127.0.0.1` or `[::1]`, or is `localhost` or a name ending in `.localhost`, as required by
   [RFC9700 Section 2.6](https://datatracker.ietf.org/doc/html/rfc9700#section-2.6) and
   [RFC8252 Section 7.3](https://datatracker.ietf.org/doc/html/rfc8252#section-7.3). Authorization requests using any
   other `http` redirect URI will be rejected. A loopback `http` redirect URI on a client which is not `native` is a
   configuration error, and a warning is logged at startup for each other `http` redirect URI.
5. The port of a loopback redirect URI must match the registered port exactly unless the
   [application_type](#application_type) is `native`, in which case any port is permitted.
6. The query must not include a parameter of the authorization response such as `code`, `state`, or `iss`, as required
   by the [OAuth 2.1](https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1) draft, which is a configuration
   error.

### request_uris

{{< confkey type="list(string)" required="no" >}}

A list of URIs which can be used for the OpenID Connect 1.0 Request Object to pass Authorize Request parameters via a
JSON Web Token remote URI using the `request_uri` parameter.

These URIs must have the `https` scheme.

### post_logout_redirect_uris

{{< confkey type="list(string)" required="no" >}}

A list of valid callback URIs this client will redirect to after a relying-party initiated logout. All other callbacks
will be considered unsafe. The URIs are case-sensitive and they differ from application to application. All redirect
URIs are matched as per the requirements in the specification i.e. no patterns and it is an exact match.

The community has [provided configurations](../../../integration/openid-connect/introduction.md) for lots of common
applications which may include example values.

Some restrictions that have been placed on clients and their post logout redirect URIs are as follows:

1. If a client attempts to perform an end session request with Authelia and its redirect URI is not listed in the client
   configuration the attempt to perform the end session will fail and an error will be generated.
2. The URI must be absolute i.e. it must include a scheme.
3. The URI must not include a fragment component.
4. The URI must not use the `http` scheme when the client is a [public](#public) client, as the specification only
   permits it for confidential clients. The `https` scheme is recommended for all clients.
5. The URI must not use a scheme which evaluates content rather than directing the user to an application, i.e.
   `javascript`, `vbscript`, `data`, `blob`, or `file`. Private-use schemes which identify a callback into a native
   application such as `com.example.app:/logged-out` are permitted.

### backchannel_logout_uri

{{< confkey type="string" required="no" >}}

The URI Authelia sends a Logout Token to when the End-User signs out in the browser, as per
[OpenID Connect Back-Channel Logout 1.0] and described in [Back-Channel Logout](../../../integration/openid-connect/introduction.md#back-channel-logout). Clients without this option
configured are never notified.

Authelia makes this request itself rather than the browser making it, so unlike the
[redirect_uris](#redirect_uris) this URI must be reachable from Authelia. The `https` scheme is strongly recommended as
the Logout Token identifies the End-User.

Some restrictions that have been placed on this URI are as follows:

1. The URI must be absolute i.e. it must include a scheme and a host.
2. The URI must use the `https` or `http` scheme, and the `http` scheme is only permitted when [public](#public) is
   `false`.
3. The URI must not include a fragment component.
4. The URI may include a port, a path, and a query component, but the query component must be
   `application/x-www-form-urlencoded` formatted.

The Logout Token is signed with the same algorithm and key as the ID Tokens issued to this client, i.e. as configured by
[id_token_signed_response_alg](#id_token_signed_response_alg) and
[id_token_signed_response_key_id](#id_token_signed_response_key_id), and is encrypted when
[id_token_encrypted_response_alg](#id_token_encrypted_response_alg) is configured. When the URI uses the `https`
scheme the certificate presented by the client is validated against the system certificate authorities and those in the
[certificates_directory](../../miscellaneous/introduction.md#certificates_directory).

### backchannel_logout_session_required

{{< confkey type="boolean" default="false" required="no" >}}

Whether this client requires the `sid` claim, which identifies the specific End-User session which ended, to be included
in the Logout Tokens it is sent. Authelia includes the `sid` claim in both the ID Tokens and Logout Tokens it issues, and
only notifies clients of the end of a specific session, so every Logout Token includes the `sid` claim and this option
is accepted for compatibility with clients which register it.

### frontchannel_logout_uri

{{< confkey type="string" required="no" >}}

The URI Authelia loads in a hidden frame in the browser of the End-User when the End-User signs out in the browser,
as per [OpenID Connect Front-Channel Logout 1.0]. Clients without this option configured are never notified.

Unlike [backchannel_logout_uri](#backchannel_logout_uri) the request is made by the browser of the End-User, so the
client is able to clear its own session cookies, and the URI does not need to be reachable from Authelia.

Some restrictions that have been placed on this URI are as follows:

1. The URI must be absolute i.e. it must include a scheme and a host.
2. The URI must use the `https` scheme.
3. The URI must not include a fragment component.
4. The URI may include a port, a path, and a query component, but the query component must be
   `application/x-www-form-urlencoded` formatted and must not include an `iss` or `sid` parameter.
5. The URI must have the same scheme, host, and port as one of the [redirect_uris](#redirect_uris).
6. The host must be a domain name and not an IP address, as a `frame-src` directive can't allow an IP address.
   Internationalized domain names are added to the directive in their Punycode form.

The origin of the URL is automatically added to the `frame-src` directive of the
[Content-Security-Policy](../../miscellaneous/server.md#headers) header served with the sign-out page; on every other
page the directive remains `'none'`. Operators using a custom `csp_template` must use
`frame-src ${OIDC_CLIENT_FRONTCHANNEL_LOGOUT_URIS}` in their policy for front-channel logout to function, as the
placeholder expands to `'none'` when no origins are applicable.

### frontchannel_logout_session_required

{{< confkey type="boolean" default="false" required="no" >}}

Whether this client requires the `iss` and `sid` query parameters, which identify the issuer and the specific End-User
session which ended, to be added to the [frontchannel_logout_uri](#frontchannel_logout_uri) when it is loaded. This
option should be enabled for clients which need the `sid` value to determine which of their sessions to end.

### audience

{{< confkey type="list(string)" required="no" >}}

A whitelist of audiences this client is allowed to request and be granted.

The audience can be requested by the client specifically or can be implicitly granted. This behavior can be tuned using
the [requested_audience_mode](#requested_audience_mode).

This value should not generally affect the minted ID Tokens as the audience specifically applies to Access Tokens, and
ID Tokens are always meant to be minted with the client identifier being the audience. You can tune this behavior using
the [claims policy](#claims_policy).

The values of this option are only compared with the `audience` parameter. The values a client is allowed to request
using the `resource` parameter are configured using the [resource](#resource) option.

### resource

{{< confkey type="list(string)" required="no" >}}

A whitelist of [RFC8707](https://datatracker.ietf.org/doc/html/rfc8707) resource indicators this client is allowed to
request using the `resource` parameter and be granted. Each value must be an absolute URI, i.e. it must have a scheme,
and must not include a fragment as described in
[RFC8707 Section 2](https://datatracker.ietf.org/doc/html/rfc8707#section-2).

By default the requested resource must exactly match a value. When using the `prefix`
[resource_strategy](#resource_strategy) the requested resource only matches a value with the same scheme, host, and query, and a path equal to or beneath the path of the value on a segment boundary. For
example the value `https://api.{{< sitevar name="domain" nojs="example.com" >}}/v1`
allows the client to request `https://api.{{< sitevar name="domain" nojs="example.com" >}}/v1` and
`https://api.{{< sitevar name="domain" nojs="example.com" >}}/v1/users`, but not
`https://api.{{< sitevar name="domain" nojs="example.com" >}}/v10`. A requested resource which includes userinfo, a
fragment, a dot segment such as `..`, or an encoded slash in its path never matches, and a value which includes any of
these can not be requested.

The values of the [audience](#audience) option are not considered when a resource is requested, a resource which is
only configured as an audience is refused with the `invalid_target` error.

The resource can be requested by the client specifically or can be implicitly requested. This behavior can be tuned
using the [requested_resource_mode](#requested_resource_mode).

The way the requested resource is matched against these values can be tuned using the
[resource_strategy](#resource_strategy).

### introspection_audience

{{< confkey type="list(string)" required="no" >}}

A list of [audience](#audience) and [resource](#resource) values this client serves as a resource server, which
controls which tokens it is permitted to introspect at the
[RFC7662](https://datatracker.ietf.org/doc/html/rfc7662) introspection endpoint as described in
[RFC7662 Section 4](https://datatracker.ietf.org/doc/html/rfc7662#section-4).

When this option is not configured the client may only introspect the tokens issued to it. When it is configured the
client is treated as a resource server and may only introspect the tokens whose granted audience or granted resource
includes one of these values, which no longer includes the tokens issued to it unless they were also granted one of
these values. Values must match exactly. A token which the client is not permitted to introspect is reported as
inactive.

### scopes

{{< confkey type="list(string)" default="openid,groups,profile,email" required="no" >}}

A list of scopes to allow this client to consume. See
[scope definitions](../../../integration/openid-connect/openid-connect-1.0-claims.md#scope-definitions) for more information. The
documentation for the application you are trying to configure [OpenID Connect 1.0] for will likely have a list of scopes
or claims required which can be matched with the above guide.

The scope values should generally be one of those documented in the
[scope definitions](../../../integration/openid-connect/openid-connect-1.0-claims.md#scope-definitions) with the exception of when a client requires a specific scope we do not define. Users should
expect to see a warning in the logs if they configure a scope not in our definitions with the exception of a client
where the configured [grant_types](#grant_types) includes the `client_credentials` grant in which case arbitrary scopes are
expected,

### grant_types

{{< confkey type="list(string)" default="authorization_code" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
It is recommended that this isn't configured at this time unless you know what you're doing.
{{< /callout >}}

The list of grant types this client is permitted to use in order to obtain access to the token endpoint to obtain the
granted tokens.

See the [Grant Types](../../../integration/openid-connect/introduction.md#grant-types) section of the
[OpenID Connect 1.0 Integration Guide](../../../integration/openid-connect/introduction.md#grant-types) for more information.

The `implicit` grant type is required when the [response_types](#response_types) include any response type which
returns an `id_token` or `token` from the Authorization Endpoint, which includes every hybrid flow response type, and
the `authorization_code` grant type is also required for the hybrid flow response types. A configuration which does not
meet these requirements is rejected at startup.

### response_types

{{< confkey type="list(string)" default="code" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
It is recommended that only the `code` response type (i.e. the default) is used. The other response
types are not as secure as this response type.
{{< /callout >}}

A list of response types this client supports. If a response type not in this list is requested by a client then an
error will be returned to the client. The response type indicates the types of values that are returned to the client.

See the [Response Types](../../../integration/openid-connect/introduction.md#response-types) section of the
[OpenID Connect 1.0 Integration Guide](../../../integration/openid-connect/introduction.md#response-types) for more information.

A hybrid flow request whose response type includes `id_token` is refused unless the `openid` scope is granted.

### response_modes

{{< confkey type="list(string)" default="form_post,query" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
It is recommended that this isn't configured at this time unless you know what you're doing.
{{< /callout >}}

A list of response modes this client supports. If a response mode not in this list is requested by a client then an
error will be returned to the client. The response mode controls how the response type is returned to the client.

See the [Response Modes](../../../integration/openid-connect/introduction.md#response-modes) section of the
[OpenID Connect 1.0 Integration Guide](../../../integration/openid-connect/introduction.md#response-modes) for more
information.

The default values are based on the [response_types](#response_types) values. When the [response_types](#response_types)
values include the `code` type then the `query` response mode will be included. When any other type is included the
`fragment` response mode will be included. It's important to note at this time we do not support the `none` response
type, but when it is supported it will include the `query` response mode.

When this list excludes the default response mode of a requested response type, which is `query` for the `code` type and
`fragment` for every other type, the client must explicitly request one of the listed response modes using the
`response_mode` parameter, as an authorization request which omits it is refused with an `unsupported_response_mode`
error. A warning is logged at startup for each client configured this way.

The `query.jwt` response mode can only be used with a response type which includes `token` or `id_token` when the
[authorization_encrypted_response_alg](#authorization_encrypted_response_alg) is configured, as
[JARM Section 2.3.1](https://openid.net/specs/oauth-v2-jarm.html#section-2.3.1) forbids placing these tokens in the
query of the redirect URI unless the response is encrypted.

### authorization_policy

{{< confkey type="string" default="two_factor" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is aimed at providing authorization customization for this particular client. This option should not be
confused with the [Access Control Rules](../../security/access-control.md#rules) section and this option is distinctly
and intentionally different. The reasons for the differences are clearly explained in the
[OpenID Connect 1.0 FAQ](../../../integration/openid-connect/frequently-asked-questions.md#why-doesnt-the-access-control-configuration-work-with-openid-connect-10)
and [ADR1](../../../reference/architecture-decision-log/1.md). This policy specifically applies solely to Authorization Requests and
should not be used as a crutch for applications which do not implement the most basic
level of access control on their end.
{{< /callout >}}

The authorization policy for this client: either `one_factor`, `two_factor`, or one of the ones configured in the
provider [authorization_policies](./provider.md#authorization_policies) section.

The follow example shows a policy named `policy_name` which will `deny` access to users in the `services` group, with
a default policy of `two_factor` for everyone else. This policy is applied to the client with id
`client_with_policy_name`. You should refer to the [authorization_policies](./provider.md#authorization_policies)
section for more in depth information.

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    authorization_policies:
      policy_name:
        default_policy: 'two_factor'
        rules:
          - policy: 'deny'
            subject: 'group:services'
    clients:
      - client_id: 'client_with_policy_name'
        authorization_policy: 'policy_name'
```

### lifespan

{{< confkey type="string" default="" required="no" >}}

The name of the custom lifespan that this client uses. A custom lifespan is named and configured globally via the
[custom](provider.md#custom) section within [lifespans](provider.md#lifespans).

### claims_policy

{{< confkey type="string" default="" required="no" >}}

The name of the claims policy that this client uses. A claims policy is named and configured globally via the
[claims_policies](provider.md#claims_policies) for the OpenID Connect 1.0 Provider.

### requested_audience_mode

{{< confkey type="string" default="explicit" required="no" >}}

Controls the effective audience the client has requested. The following table describes the possible values and their
behavior. This value does not affect the issued ID Tokens as they are always issued with the client identifier being
the audience.

|  Value   |                                                           Description                                                           |
| :------: | :-----------------------------------------------------------------------------------------------------------------------------: |
| explicit |            Requires the client explicitly requests an audiences for an audience to be included in the issued tokens             |
| implicit | Assumes if the client is requesting all audiences it is permitted to request if the audience and resource parameters are absent |

When this is `implicit` the values of the [audience](#audience) option are granted as they are configured, so they must
not contain wildcard values ending with `/*` when the effective [audience_strategy](#audience_strategy) is `wildcard`.

### requested_resource_mode

{{< confkey type="string" default="explicit" required="no" >}}

Controls the effective [RFC8707](https://datatracker.ietf.org/doc/html/rfc8707) resources the client has requested.
The following table describes the possible values and their behavior. The resources the client is permitted to request
are configured using the [resource](#resource) option.

|  Value   |                                                           Description                                                           |
| :------: | :-----------------------------------------------------------------------------------------------------------------------------: |
| explicit |              Requires the client explicitly requests a resource for a resource to be included in the issued tokens              |
| implicit | Assumes if the client is requesting all resources it is permitted to request if the audience and resource parameters are absent |

This applies to requests made to the Authorization Endpoint, the Pushed Authorization Request Endpoint, the Device
Authorization Endpoint, and to the Token Endpoint when using the Client Credentials Flow.

When this is `implicit` the values of the [resource](#resource) option are granted as they are configured, so they must
not contain wildcard values ending with `/*` when the effective [resource_strategy](#resource_strategy) is `wildcard`.

### audience_strategy

{{< confkey type="string" required="no" >}}

The strategy used to match the values this client requests via the `audience` parameter against the
[audience](#audience) option. When not configured the provider
[audience_strategy](provider.md#audience_strategy) is used. See the provider option for the possible values and their
behavior.

### resource_strategy

{{< confkey type="string" required="no" >}}

The strategy used to match the resource indicators this client requests via the `resource` parameter, as well as the
URL of a request using [Bearer Authorization](../../../integration/openid-connect/oauth-2.0-bearer-token-usage.md),
against the [resource](#resource) option. When not configured the provider
[resource_strategy](provider.md#resource_strategy) is used. See the provider option for the possible values and their
behavior.

### consent_mode

{{< confkey type="string" default="auto" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The `implicit` consent mode is not technically part of the specification. It theoretically could be
misused in certain conditions specifically with the public client type or when the client credentials (i.e. client
secret) has been exposed to an attacker. For these reasons this mode is discouraged.
{{< /callout >}}

Configures the fallback consent mode. If explicit consent or a condition that requires explicit consent is present this
setting has no effect. Notably a [public](#public) client whose identity is not assured by the redirect URI always
requires explicit consent. The following table describes the different modes:

|     Value      |                                                                  Description                                                                   |
| :------------: | :--------------------------------------------------------------------------------------------------------------------------------------------: |
|      auto      | Automatically determined (default). Uses `explicit` unless [pre_configured_consent_duration] is specified in which case uses `pre-configured`. |
|    explicit    |                                   Requires the user provide unique explicit consent for every authorization.                                   |
|    implicit    |    Automatically assumes consent for every authorization, never asking the user if they wish to give consent. See the specific notes below.    |
| pre-configured |                            Allows the end-user to remember their consent for the [pre_configured_consent_duration].                            |

[pre_configured_consent_duration]: #pre_configured_consent_duration

See the [Frequently Asked Questions](../../../integration/openid-connect/frequently-asked-questions.md#why-does-authelia-ask-for-consent-when-ive-asked-for-my-consent-to-be-remembered-or-used-the-implicit-consent-policy)
for more information on specific behavior around why consent may be required despite this configuration option.

### pre_configured_consent_duration

{{< confkey type="string,integer" syntax="duration" default="1 week" required="no" >}}

Specifying this in the configuration without a consent [consent_mode] enables the `pre-configured` mode. If this is
specified as well as the [consent_mode] then it only has an effect if the [consent_mode] is `pre-configured` or `auto`.

The period of time dictates how long a users choice to remember the pre-configured consent lasts.

Pre-configured consents are only valid if the subject, client id are exactly the same and the requested scopes/audience
match exactly with the granted scopes/audience.

[consent_mode]: #consent_mode

### require_pushed_authorization_requests

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option as it requires a special but highly secure
authorization flow.
{{< /callout >}}

This configuration option enforces the use of a [Pushed Authorization Requests] flow for this registered client.
To enforce it for all clients see the global [pushed_authorizations enforce](provider.md#enforce) provider configuration
option.

### require_signed_request_object

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option as it requires the client to sign its authorization requests.
{{< /callout >}}

This configuration option requires all authorization requests for this registered client be provided as a signed
[Request Object](../../../integration/openid-connect/introduction.md#request-object) via either the `request` or
`request_uri` parameter as described in [JWT-Secured Authorization Request]. Unsigned Request Objects do not satisfy
this requirement, and as such the [request_object_signing_alg](#request_object_signing_alg) must not be `none` when this
option is enabled. The client must also be registered with the public key Authelia uses to verify the Request Object
signature, such as via the [jwks](#jwks) or [jwks_uri](#jwks_uri) options. The client retains the corresponding private
key to sign the Request Object and it must never be provided to Authelia.

This applies to requests made to the [Pushed Authorization Requests] endpoint in addition to the Authorization Endpoint.
To enforce it for all clients see the global [require_signed_request_object](provider.md#require_signed_request_object)
provider configuration option.

### require_pkce

{{< confkey type="boolean" default="false" required="no" >}}

This configuration option enforces the use of [PKCE] for this registered client. To enforce it for all clients see the
global [enforce_pkce](provider.md#enforce_pkce) provider configuration option.

### pkce_challenge_method

{{< confkey type="string" default="" required="no" >}}

This setting enforces the use of the specified [PKCE] challenge method for this individual client. This setting also
effectively enables the [require_pkce](#require_pkce) option for this client.

Valid values are an empty string, `plain`, or `S256`. It should be noted that `S256` is strongly recommended if the
relying party supports it.

### allow_online_refresh_tokens

{{< confkey type="boolean" default="false" required="no" >}}

Allows this client to be issued online refresh tokens, i.e. refresh tokens for grants without the `offline_access` or
`offline` scope, which are revoked when the End-User's session ends. See
[Session Termination](../../../integration/openid-connect/introduction.md#session-termination) for how online and
offline refresh tokens behave.

When this option is changed to `false` the online refresh tokens already issued to this client can no longer be used.
This option has no effect unless [grant_types](#grant_types) includes `refresh_token`, and a warning is logged at startup
when it doesn't.

### disable_refresh_token_rotation

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Disabling refresh token rotation means a refresh token can be used repeatedly until it expires, so the reuse of a stolen
refresh token can no longer be detected. It should only be disabled for confidential clients which can't handle the
rotation of the refresh token, such as clients which make concurrent refresh token requests.
{{< /callout >}}

By default every use of a refresh token issues a new refresh token and the presented one can't be used again, as
described by [RFC9700 Section 4.14.2](https://datatracker.ietf.org/doc/html/rfc9700#section-4.14.2). When the presented
refresh token is used again, every token issued from the same authorization grant is revoked. When this option is
`true` the refresh token grant keeps the presented refresh token and does not issue a new one.

This option has no effect for [public](#public) clients, as RFC9700 requires the refresh tokens of public clients to be
rotated unless they are sender-constrained, and a warning is logged at startup when it's configured for one.

### device_code_verification_uri_complete

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Enabling this option is generally discouraged as it makes it easier for an attacker to trick a user into approving a
device they do not control.
{{< /callout >}}

Includes the `verification_uri_complete` in the [RFC8628] Device Authorization Response for this client. This value
embeds the user code in the verification URI so the user does not have to enter it. This option has no effect when the
provider level [enable_device_code_verification_uri_complete](provider.md#enable_device_code_verification_uri_complete)
option is enabled, as it's then included for every client.

### authorization_signed_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as it implements the
[JARM](https://openid.net/specs/oauth-v2-jarm.html) specification where the whole authorization response becomes a
signed JWT and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value automatically configures the [authorization_signed_response_alg](#authorization_signed_response_alg)
value with the algorithm of the specified key.
{{< /callout >}}

The key id of the [JSON Web Key] used to sign
[Authorization Responses](https://openid.net/specs/oauth-v2-jarm.html#name-response-encoding) for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `kid` to this value.

### authorization_signed_response_alg

{{< confkey type="string" default="RS256" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as it implements the
[JARM](https://openid.net/specs/oauth-v2-jarm.html) specification where the whole authorization response becomes a
signed JWT and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
When the [authorization_signed_response_key_id](#authorization_signed_response_key_id) is
defined this value must either not be configured or be the algorithm of that key. Prior to v4.40.0 this value was
ignored in that situation.
{{< /callout >}}

The algorithm of the [JSON Web Key] used to sign
[Authorization Responses](https://openid.net/specs/oauth-v2-jarm.html#name-response-encoding) for this client.
To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `alg` to this value.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `sig`.

The deprecated `EdDSA` identifier is accepted as an alternative to `Ed25519` for compatibility with clients
implementing [RFC8037], and a [JSON Web Key] configured with either identifier satisfies a request for the other,
however `Ed25519` is recommended.

### authorization_encrypted_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as it implements the
[JARM](https://openid.net/specs/oauth-v2-jarm.html) specification where the whole authorization response becomes a
signed JWT and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[authorization_encrypted_response_alg](#authorization_encrypted_response_alg) is defined.
{{< /callout >}}

The key id of the [JSON Web Key] used to encrypt
[Authorization Responses](https://openid.net/specs/oauth-v2-jarm.html#name-response-encoding) for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `kid` to this value.

### authorization_encrypted_response_alg

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as it implements the
[JARM](https://openid.net/specs/oauth-v2-jarm.html) specification where the whole authorization response becomes a
signed JWT and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[authorization_encrypted_response_key_id](#authorization_encrypted_response_key_id) is defined.
{{< /callout >}}

The key algorithm of the [JSON Web Key] used to encrypt
[Authorization Responses](https://openid.net/specs/oauth-v2-jarm.html#name-response-encoding) for this client.

To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `alg` to this value.
2. The [authorization_signed_response_alg](#authorization_signed_response_alg) or
   [authorization_response_key_id](#authorization_signed_response_key_id) option must be configured.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `enc`.

### authorization_encrypted_response_enc

{{< confkey type="string" default="A128CBC-HS256" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as it implements the
[JARM](https://openid.net/specs/oauth-v2-jarm.html) specification where the whole authorization response becomes a
signed JWT and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

The content encryption algorithm used to encrypt the authorization responses.

See the encryption algorithms section of the
[integration guide](../../../integration/openid-connect/introduction.md#encryption-algorithms) for more information
including the algorithm column for supported values.

### id_token_signed_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value automatically configures the [id_token_signed_response_alg](#id_token_signed_response_alg)
value with the algorithm of the specified key.
{{< /callout >}}

The key id of the [JSON Web Key] used to sign ID Tokens for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `kid` to this value.

### id_token_signed_response_alg

{{< confkey type="string" default="RS256" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
When the [id_token_signed_response_key_id](#id_token_signed_response_key_id) is
defined this value must either not be configured or be the algorithm of that key. Prior to v4.40.0 this value was
ignored in that situation.
{{< /callout >}}

The algorithm of the [JSON Web Key] used to sign ID Tokens for this client.
To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `alg` to this value.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `sig`.

The deprecated `EdDSA` identifier is accepted as an alternative to `Ed25519` for compatibility with clients
implementing [RFC8037], and a [JSON Web Key] configured with either identifier satisfies a request for the other,
however `Ed25519` is recommended.

### id_token_encrypted_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option as the ID Token will be a nested within an
encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[id_token_encrypted_response_alg](#id_token_encrypted_response_alg) is defined.
{{< /callout >}}

The key id of the [JSON Web Key] used to encrypt ID Tokens for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `kid` to this value.

### id_token_encrypted_response_alg

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option as the ID Token will be a nested within an
encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[id_token_encrypted_response_key_id](#id_token_encrypted_response_key_id) is defined.
{{< /callout >}}

The key algorithm of the [JSON Web Key] used to encrypt ID Tokens for this client.

To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `alg` to this value.
2. The [id_token_signed_response_alg](#id_token_signed_response_alg) or
   [id_token_response_key_id](#id_token_signed_response_key_id) option must be configured.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `enc`.

### id_token_encrypted_response_enc

{{< confkey type="string" default="A128CBC-HS256" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option as the ID Token will be a nested within an
encrypted JWT.
{{< /callout >}}

The content encryption algorithm used to encrypt the authorization responses.

See the encryption algorithms section of the
[integration guide](../../../integration/openid-connect/introduction.md#encryption-algorithms) for more information
including the algorithm column for supported values.

### access_token_signed_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Using any value other than `none` for this option enables encoding Access Tokens as JWT's per
[RFC9068](https://datatracker.ietf.org/doc/html/rfc9068). It is critical to note that these Access Tokens should not be
treated as an ID Token and the semantics of validating these token types differ. The JWT Profile Access Token is
intended for resource servers to perform stateless validation of the Access Tokens and they should not be used to prove
identity. We therefore only recommend implementing these tokens in heavier use cases where the cost of validating the
Access Tokens against a database is too costly.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value automatically configures the [access_token_signed_response_alg](#access_token_signed_response_alg)
value with the algorithm of the specified key.
{{< /callout >}}

The key id of the [JSON Web Key] used to sign Access Tokens for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `kid` to this value.

### access_token_signed_response_alg

{{< confkey type="string" default="none" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Using any value other than `none` for this option enables encoding Access Tokens as JWT's per
[RFC9068](https://datatracker.ietf.org/doc/html/rfc9068). It is critical to note that these Access Tokens should not be
treated as an ID Token and the semantics of validating these token types differ. The JWT Profile Access Token is
intended for resource servers to perform stateless validation of the Access Tokens and they should not be used to prove
identity. We therefore only recommend implementing these tokens in heavier use cases where the cost of validating the
Access Tokens against a database is too costly.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
When the [access_token_signed_response_key_id](#access_token_signed_response_key_id) is
defined this value must either not be configured or be the algorithm of that key. Prior to v4.40.0 this value was
ignored in that situation.
{{< /callout >}}

The algorithm of the [JSON Web Key] used to sign Access Tokens for this client.
To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `alg` to this value.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `sig`.

The deprecated `EdDSA` identifier is accepted as an alternative to `Ed25519` for compatibility with clients
implementing [RFC8037], and a [JSON Web Key] configured with either identifier satisfies a request for the other,
however `Ed25519` is recommended.

### access_token_encrypted_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Using any value other than `none` for this option enables encoding Access Tokens as JWT's per
[RFC9068](https://datatracker.ietf.org/doc/html/rfc9068). It is critical to note that these Access Tokens should not be
treated as an ID Token and the semantics of validating these token types differ. The JWT Profile Access Token is
intended for resource servers to perform stateless validation of the Access Tokens and they should not be used to prove
identity. We therefore only recommend implementing these tokens in heavier use cases where the cost of validating the
Access Tokens against a database is too costly.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[access_token_encrypted_response_alg](#access_token_encrypted_response_alg) is defined.
{{< /callout >}}

The key id of the [JSON Web Key] used to encrypt Access Tokens for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `kid` to this value.

### access_token_encrypted_response_alg

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Using any value other than `none` for this option enables encoding Access Tokens as JWT's per
[RFC9068](https://datatracker.ietf.org/doc/html/rfc9068). It is critical to note that these Access Tokens should not be
treated as an ID Token and the semantics of validating these token types differ. The JWT Profile Access Token is
intended for resource servers to perform stateless validation of the Access Tokens and they should not be used to prove
identity. We therefore only recommend implementing these tokens in heavier use cases where the cost of validating the
Access Tokens against a database is too costly.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[access_token_encrypted_response_key_id](#access_token_encrypted_response_key_id) is defined.
{{< /callout >}}

The key algorithm of the [JSON Web Key] used to encrypt Access Tokens for this client.

To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `alg` to this value.
2. The [access_token_signed_response_alg](#access_token_signed_response_alg) or
   [access_token_response_key_id](#access_token_signed_response_key_id) option must be configured.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `enc`.

### access_token_encrypted_response_enc

{{< confkey type="string" default="A128CBC-HS256" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Using any value other than `none` for this option enables encoding Access Tokens as JWT's per
[RFC9068](https://datatracker.ietf.org/doc/html/rfc9068). It is critical to note that these Access Tokens should not be
treated as an ID Token and the semantics of validating these token types differ. The JWT Profile Access Token is
intended for resource servers to perform stateless validation of the Access Tokens and they should not be used to prove
identity. We therefore only recommend implementing these tokens in heavier use cases where the cost of validating the
Access Tokens against a database is too costly.
{{< /callout >}}

The content encryption algorithm used to encrypt the authorization responses.

See the encryption algorithms section of the
[integration guide](../../../integration/openid-connect/introduction.md#encryption-algorithms) for more information
including the algorithm column for supported values.

### userinfo_signed_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as the whole User Information
response rather than being a JSON document becomes a signed JWT and the signed JWT is optionally nested within an
encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value automatically configures the [userinfo_signed_response_alg](#userinfo_signed_response_alg)
value with the algorithm of the specified key.
{{< /callout >}}

The key id of the [JSON Web Key] used to sign User Information responses for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `kid` to this value.

### userinfo_signed_response_alg

{{< confkey type="string" default="none" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as the whole User Information
response rather than being a JSON document becomes a signed JWT and the signed JWT is optionally nested within an
encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
When the [userinfo_signed_response_key_id](#userinfo_signed_response_key_id) is
defined this value must either not be configured or be the algorithm of that key. Prior to v4.40.0 this value was
ignored in that situation.
{{< /callout >}}

The algorithm of the [JSON Web Key] used to sign User Information responses for this client.
To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `alg` to this value.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `sig`.

The deprecated `EdDSA` identifier is accepted as an alternative to `Ed25519` for compatibility with clients
implementing [RFC8037], and a [JSON Web Key] configured with either identifier satisfies a request for the other,
however `Ed25519` is recommended.

### userinfo_encrypted_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as the whole User Information
response rather than being a JSON document becomes a signed JWT and the signed JWT is optionally nested within an
encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[userinfo_encrypted_response_alg](#userinfo_encrypted_response_alg) is defined.
{{< /callout >}}

The key id of the [JSON Web Key] used to encrypt User Information responses for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `kid` to this value.

### userinfo_encrypted_response_alg

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as the whole User Information
response rather than being a JSON document becomes a signed JWT and the signed JWT is optionally nested within an
encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[userinfo_encrypted_response_key_id](#userinfo_encrypted_response_key_id) is defined.
{{< /callout >}}

The key algorithm of the [JSON Web Key] used to encrypt User Information responses for this client.

To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `alg` to this value.
2. The [userinfo_signed_response_alg](#userinfo_signed_response_alg) or
   [userinfo_response_key_id](#userinfo_signed_response_key_id) option must be configured.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `enc`.

### userinfo_encrypted_response_enc

{{< confkey type="string" default="A128CBC-HS256" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as the whole User Information
response rather than being a JSON document becomes a signed JWT and the signed JWT is optionally nested within an
encrypted JWT.
{{< /callout >}}

The content encryption algorithm used to encrypt the authorization responses.

See the encryption algorithms section of the
[integration guide](../../../integration/openid-connect/introduction.md#encryption-algorithms) for more information
including the algorithm column for supported values.

### introspection_signed_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as this enables encoding the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) as a JWT as per
[JWT Response for OAuth Token Introspection](https://www.ietf.org/archive/id/draft-ietf-oauth-jwt-introspection-response-12.html)
i.e. rather than being a JSON document the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) becomes a signed JWT in the
`application/token-introspection+jwt` format and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value automatically configures the [introspection_signed_response_alg](#introspection_signed_response_alg)
value with the algorithm of the specified key.
{{< /callout >}}

The key id of the [JSON Web Key] used to sign Introspection responses for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `kid` to this value.

### introspection_signed_response_alg

{{< confkey type="string" default="none" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as this enables encoding the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) as a JWT as per
[JWT Response for OAuth Token Introspection](https://www.ietf.org/archive/id/draft-ietf-oauth-jwt-introspection-response-12.html)
i.e. rather than being a JSON document the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) becomes a signed JWT in the
`application/token-introspection+jwt` format and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
When the [introspection_signed_response_key_id](#introspection_signed_response_key_id) is
defined this value must either not be configured or be the algorithm of that key. Prior to v4.40.0 this value was
ignored in that situation.
{{< /callout >}}

The algorithm of the [JSON Web Key] used to sign Introspection responses for this client.
To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `sig` and a
   matching `alg` to this value.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `sig`.

The deprecated `EdDSA` identifier is accepted as an alternative to `Ed25519` for compatibility with clients
implementing [RFC8037], and a [JSON Web Key] configured with either identifier satisfies a request for the other,
however `Ed25519` is recommended.

### introspection_encrypted_response_key_id

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as this enables encoding the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) as a JWT as per
[JWT Response for OAuth Token Introspection](https://www.ietf.org/archive/id/draft-ietf-oauth-jwt-introspection-response-12.html)
i.e. rather than being a JSON document the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) becomes a signed JWT in the
`application/token-introspection+jwt` format and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[introspection_encrypted_response_alg](#introspection_encrypted_response_alg) is defined.
{{< /callout >}}

The key id of the [JSON Web Key] used to encrypt Introspection responses for this client.

To be considered valid:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `kid` to this value.

### introspection_encrypted_response_alg

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as this enables encoding the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) as a JWT as per
[JWT Response for OAuth Token Introspection](https://www.ietf.org/archive/id/draft-ietf-oauth-jwt-introspection-response-12.html)
i.e. rather than being a JSON document the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) becomes a signed JWT in the
`application/token-introspection+jwt` format and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This value is completely ignored if the
[introspection_encrypted_response_key_id](#introspection_encrypted_response_key_id) is defined.
{{< /callout >}}

The key algorithm of the [JSON Web Key] used to encrypt Introspection responses for this client.

To be considered valid with exclusion of the value `none`:

1. The chosen value must have a [JSON Web Key] configured in the [jwks] section with the use value `enc` and a
   matching `alg` to this value.
2. The [introspection_signed_response_alg](#introspection_signed_response_alg) or
   [introspection_response_key_id](#introspection_signed_response_key_id) option must be configured.

See the response object section of the
[integration guide](../../../integration/openid-connect/introduction.md#response-object) for more information. The
supported values come from the algorithm column with a use of `enc`.

### introspection_encrypted_response_enc

{{< confkey type="string" default="A128CBC-HS256" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
A majority of clients will not support this option with any value other than `none` as this enables encoding the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) as a JWT as per
[JWT Response for OAuth Token Introspection](https://www.ietf.org/archive/id/draft-ietf-oauth-jwt-introspection-response-12.html)
i.e. rather than being a JSON document the
[Introspection Response](https://datatracker.ietf.org/doc/html/rfc7662#section-2.2) becomes a signed JWT in the
`application/token-introspection+jwt` format and the signed JWT is optionally nested within an encrypted JWT.
{{< /callout >}}

The content encryption algorithm used to encrypt the authorization responses.

See the encryption algorithms section of the
[integration guide](../../../integration/openid-connect/introduction.md#encryption-algorithms) for more information
including the algorithm column for supported values.

### request_object_signing_alg

{{< confkey type="string" required="no" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Prior to v4.40.0 this option was only validated when the [jwks](#jwks) option was configured. Configurations which
set this option without the keys or plaintext [client_secret](#client_secret) it requires now fail to start.
{{< /callout >}}

The JWT signing algorithm accepted for request objects. When not configured any supported algorithm is accepted,
including unsigned request objects unless signed request objects are required.

The `none` value permits unsigned request objects. The `HS256`, `HS384`, and `HS512` values require a plaintext
[client_secret](#client_secret). All other values require the [jwks_uri](#jwks_uri) or [jwks](#jwks) option, and when
the [jwks](#jwks) option is used it must contain a signing key with the same algorithm.

See the request object section of the
[integration guide](../../../integration/openid-connect/introduction.md#request-object) for more information including
the algorithm column for supported values.

### request_object_encryption_alg

{{< confkey type="string" required="no" >}}

The JWT content encryption algorithm accepted for request objects.

See the request object section of the
[integration guide](../../../integration/openid-connect/introduction.md#request-object) for more information including
the algorithm column for supported values.

### request_object_encryption_enc

{{< confkey type="string" required="no" >}}

The JWT encryption algorithm accepted for request objects.

See the request object section of the
[integration guide](../../../integration/openid-connect/introduction.md#request-object) for more information including
the algorithm column for supported values.

### token_endpoint_auth_method

{{< confkey type="string" default="client_secret_basic" required="no" >}}

The registered client authentication mechanism used by this client for the [Token Endpoint] and the Pushed
Authorization Request Endpoint. If no method is defined the confidential client type will default to
`client_secret_basic` as this is required by the specification. The public client type defaults to `none` as this is
required by the specification. Supported values are `client_secret_basic`, `client_secret_post`, `client_secret_jwt`,
`private_key_jwt`, and `none`.

See the [integration guide](../../../integration/openid-connect/introduction.md#client-authentication-method) for
more information.

### token_endpoint_auth_signing_alg

{{< confkey type="string" default="RS256" required="no" >}}

The JWT signing algorithm accepted when the [token_endpoint_auth_method](#token_endpoint_auth_method) is configured as
`client_secret_jwt` or `private_key_jwt`.

See the request object section of the [integration guide](../../../integration/openid-connect/introduction.md#request-object)
for more information including the algorithm column for supported values.

It's recommended that you specifically configure this when the following options are configured to specific values
otherwise we assume the default value:

|                   Configuration Option                    |        Value        | Default |
| :-------------------------------------------------------: | :-----------------: | :-----: |
| [token_endpoint_auth_method](#token_endpoint_auth_method) |  `private_key_jwt`  | `RS256` |
| [token_endpoint_auth_method](#token_endpoint_auth_method) | `client_secret_jwt` | `HS256` |

### revocation_endpoint_auth_method

{{< confkey type="string" default="client_secret_basic" required="no" >}}

The registered client authentication mechanism used by this client for the [Revocation Endpoint]. If no method is defined
the confidential client type will default to the [token_endpoint_auth_method](#token_endpoint_auth_method) when it's
configured as `private_key_jwt` or `none`, and to `client_secret_basic` otherwise; the
[revocation_endpoint_auth_signing_alg](#revocation_endpoint_auth_signing_alg) likewise defaults to the
[token_endpoint_auth_signing_alg](#token_endpoint_auth_signing_alg) in that case. The public client type defaults to
`none` as this is required by the specification. Supported values are `client_secret_basic`, `client_secret_post`,
`client_secret_jwt`, `private_key_jwt`, and `none`.

See the [integration guide](../../../integration/openid-connect/introduction.md#client-authentication-method) for
more information.

### revocation_endpoint_auth_signing_alg

{{< confkey type="string" default="RS256" required="no" >}}

The JWT signing algorithm accepted when the [revocation_endpoint_auth_method](#revocation_endpoint_auth_method) is
configured as `client_secret_jwt` or `private_key_jwt`.

See the request object section of the [integration guide](../../../integration/openid-connect/introduction.md#request-object)
for more information including the algorithm column for supported values.

It's recommended that you specifically configure this when the following options are configured to specific values
otherwise we assume the default value:

|                        Configuration Option                         |        Value        | Default |
| :-----------------------------------------------------------------: | :-----------------: | :-----: |
| [revocation_endpoint_auth_method](#revocation_endpoint_auth_method) |  `private_key_jwt`  | `RS256` |
| [revocation_endpoint_auth_method](#revocation_endpoint_auth_method) | `client_secret_jwt` | `HS256` |

### introspection_endpoint_auth_method

{{< confkey type="string" default="client_secret_basic" required="no" >}}

The registered client authentication mechanism used by this client for the [Introspection Endpoint]. If no method is
defined the confidential client type will default to the [token_endpoint_auth_method](#token_endpoint_auth_method) when
it's configured as `private_key_jwt` or `none`, and to `client_secret_basic` otherwise; the
[introspection_endpoint_auth_signing_alg](#introspection_endpoint_auth_signing_alg) likewise defaults to the
[token_endpoint_auth_signing_alg](#token_endpoint_auth_signing_alg) in that case. The public client type defaults to
`none` as this is required by the specification. Supported values are `client_secret_basic`, `client_secret_post`,
`client_secret_jwt`, `private_key_jwt`, and `none`.

See the [integration guide](../../../integration/openid-connect/introduction.md#client-authentication-method) for
more information.

### introspection_endpoint_auth_signing_alg

{{< confkey type="string" default="RS256" required="no" >}}

The JWT signing algorithm accepted when the [introspection_endpoint_auth_method](#introspection_endpoint_auth_method) is
configured as `client_secret_jwt` or `private_key_jwt`.

See the request object section of the [integration guide](../../../integration/openid-connect/introduction.md#request-object)
for more information including the algorithm column for supported values.

It's recommended that you specifically configure this when the following options are configured to specific values
otherwise we assume the default value:

|                           Configuration Option                            |        Value        | Default |
| :-----------------------------------------------------------------------: | :-----------------: | :-----: |
| [introspection_endpoint_auth_method](#introspection_endpoint_auth_method) |  `private_key_jwt`  | `RS256` |
| [introspection_endpoint_auth_method](#introspection_endpoint_auth_method) | `client_secret_jwt` | `HS256` |

### allow_multiple_auth_methods

{{< confkey type="boolean" default="false" required="no" >}}

[RFC6749: Section 2.3](https://datatracker.ietf.org/doc/html/rfc6749#section-2.3) clearly indicates that clients have no
option but to use a single authentication method in any single request. Authelia by default enforces this behavior, this
is an escape hatch to turn this policy off for a particular client.

Per the text:

{{< callout context="danger" title="RFC6749: Section 2.3" icon="outline/alert-octagon" >}}
The client MUST NOT use more than one authentication method in each request.
{{< /callout >}}

### client_assertion_jwt_validation_header_allow_empty_type

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Enabling this option is insecure and should only be used when a client cannot be configured to send the JWT `typ`
header. Explicit typing guards a client assertion against being confused with another JWT issued for a different
purpose.
{{< /callout >}}

Permits this client to send [Client Assertions] which omit the JWT `typ` header entirely. By default Authelia requires
the header to be present.

This is an escape hatch for clients which do not send the explicit type recommended by
[RFC7523bis: Section 4](https://www.ietf.org/archive/id/draft-ietf-oauth-rfc7523bis-03.html#section-4). While the draft
recommends rather than requires explicit typing, Authelia requires it by default.

### client_assertion_jwt_validation_header_allow_types

{{< confkey type="list(string)" required="no" >}}

{{< callout context="danger" title="Security Note" icon="outline/alert-octagon" >}}
Including the generic `JWT` type is insecure and should only be used when a client cannot be configured to send the
explicit `client-authentication+jwt` type. The generic type does not distinguish a client assertion from another JWT.
{{< /callout >}}

The JWT `typ` header values this client is permitted to send [Client Assertions] with. When unconfigured this defaults
to only the explicit `client-authentication+jwt` type described by
[RFC7523bis: Section 4](https://www.ietf.org/archive/id/draft-ietf-oauth-rfc7523bis-03.html#section-4).

This is an escape hatch for clients which send another value. Most notably many JWT libraries default to the generic
`JWT` type, which requires the following configuration:

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'example'
        client_assertion_jwt_validation_header_allow_types:
          - 'client-authentication+jwt'
          - 'JWT'
```

Note that configuring this option replaces the default rather than adding to it, so the explicit
`client-authentication+jwt` type must be listed if it should remain permitted. An empty list is treated as unconfigured
and uses the default.

### jwks_uri

{{< confkey type="string" required="situational" >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The URL given in this value MUST be resolvable by Authelia and MUST present a certificate signed by
a certificate trusted by your environment. It is beyond our intentions to support anything other than this.
{{< /callout >}}

The fully qualified, `https` scheme, and appropriately signed URI for the JWKs endpoint that implements
[RFC7517 Section 5](https://datatracker.ietf.org/doc/html/rfc7517#section-5).This is mutually exclusive with [jwks](#jwks), meaning they must not be configured at the same
time. It's recommended that you configure this option to account for key rotation instead of [jwks](#jwks).

This option or the [jwks](#jwks) option configures the trusted JSON Web Keys or JWKs for this registered client.
This section is situationally required. These are the public keys Authelia uses to validate the signed [JWT] assertions
from clients such as [Client Assertions] and Request Objects. The client retains the corresponding private keys, which
must never be shared with Authelia.

Required when the following options are configured:

- [token_endpoint_auth_signing_alg](#token_endpoint_auth_signing_alg)

Required when the following options are configured to specific values:

- [token_endpoint_auth_method](#token_endpoint_auth_method): `private_key_jwt`
- [request_object_signing_alg](#request_object_signing_alg): any value other than `none`, `HS256`, `HS384`, or `HS512`

The following is a contextual example (see below for information regarding each option):

```yaml {title="configuration.yml"}
identity_providers:
  oidc:
    clients:
      - client_id: 'example'
        jwks_uri: 'https://oidc.{{< sitevar name="domain" nojs="example.com" >}}:8080/oauth2/jwks.json'
        jwks:
          - key_id: 'example'
            algorithm: 'RS256'
            use: 'sig'
            key: |
              -----BEGIN RSA PUBLIC KEY-----
              ...
              -----END RSA PUBLIC KEY-----
            certificate_chain: |
              -----BEGIN CERTIFICATE-----
              ...
              -----END CERTIFICATE-----
              -----BEGIN CERTIFICATE-----
              ...
              -----END CERTIFICATE-----
```

### jwks

{{< confkey type="list(object)" required="situational" >}}

A list of manually configured JSON Web Keys. This is mutually exclusive with [jwks_uri](#jwks_uri), meaning they must
not be configured at the same time. It's recommended that you configure the [jwks_uri](#jwks_uri) option to account for
key rotation instead of this option.

This option or the [jwks_uri](#jwks_uri) option configures the trusted JSON Web Keys or JWKs for this registered client.
This section is situationally required. These are the public keys Authelia uses to validate the signed [JWT] assertions
from clients such as [Client Assertions] and Request Objects. The client retains the corresponding private keys, which
must never be shared with Authelia.

Required when the following options are configured:

- [token_endpoint_auth_signing_alg](#token_endpoint_auth_signing_alg)

Required when the following options are configured to specific values:

- [token_endpoint_auth_method](#token_endpoint_auth_method): `private_key_jwt`
- [request_object_signing_alg](#request_object_signing_alg): any value other than `none`, `HS256`, `HS384`, or `HS512`

#### key_id

{{< confkey type="string" required="yes" >}}

The Key ID used to match the request object's JWT header `kid` value against.

#### use

{{< confkey type="string" default="sig" required="no" >}}

The key usage. Defaults to `sig`. Keys with the `sig` usage are used to validate signed [JWT]'s from the client, and
keys with the `enc` usage are used to encrypt responses to the client. A key with the `enc` usage is never used to
validate a signature.

#### algorithm

{{< confkey type="string" default="RS256" required="situational" >}}

The algorithm for this key. This value typically optional as it can be automatically detected based on the type of key
in some situations. It is however strongly recommended this is set.

Keys with the `sig` [use](#use) must use a signing algorithm. Keys with the `enc` [use](#use) must use one of the
`RSA1_5`, `RSA-OAEP`, `RSA-OAEP-256`, `ECDH-ES`, `ECDH-ES+A128KW`, `ECDH-ES+A192KW`, or `ECDH-ES+A256KW` key
management algorithms, which default to `RSA-OAEP-256` for RSA keys and `ECDH-ES+A256KW` for ECDSA keys.

See the request object table in the [integration guide](../../../integration/openid-connect/introduction.md#request-object)
for more information. The `Algorithm` column lists supported values, the `Key` column references the required
[key](#key) type constraints that exist for the algorithm, and the `JWK Default Conditions` column briefly explains the
conditions under which it's the default algorithm.

#### key

{{< confkey type="string" required="yes" >}}

The public key portion of the JSON Web Key.

The public key the clients use to sign/encrypt the [OpenID Connect 1.0] asserted [JWT]'s. The key is generated by the
client application or the administrator of the client application.

The key _**MUST**_:

- Be a PEM block encoded in the DER base64 format ([RFC4648]).
- Be either:
  - An RSA public key:
    - Encoded in conformance to the [PKCS#8] or [PKCS#1] specifications.
    - Have a key size of at least 2048 bits and at most 4096 bits.
    - Have a public exponent which is odd and at least 3.
  - An ECDSA public key:
    - Encoded in conformance to the [PKCS#8] or [SECG1] specifications.
    - Use one of the following elliptical curves:
      - P-256.
      - P-384.
      - P-512.
  - An Ed25519 public key encoded in conformance to the [PKCS#8] specification.
  - An ML-DSA public key encoded in conformance to the [PKCS#8] specification.
- Be an RSA or ECDSA public key when the [use](#use) is `enc`.
- Be usable with the configured [algorithm](#algorithm), for example the `ES384` algorithm requires an ECDSA key using
  the P-384 curve.

[PKCS#8]: https://datatracker.ietf.org/doc/html/rfc5208
[PKCS#1]: https://datatracker.ietf.org/doc/html/rfc8017
[SECG1]: https://datatracker.ietf.org/doc/html/rfc5915

If the [certificate_chain](#certificate_chain) is provided the private key must include matching public
key data for the first certificate in the chain.

#### certificate_chain

{{< confkey type="string" required="no" >}}

The certificate chain/bundle to be used with the [key](#key) DER base64 ([RFC4648])
encoded PEM format used to sign/encrypt the [OpenID Connect 1.0] [JWT]'s.

## Integration

To integrate Authelia's [OpenID Connect 1.0] implementation with a relying party please see the
[integration docs](../../../integration/openid-connect/introduction.md).

[token lifespan]: https://docs.apigee.com/api-platform/antipatterns/oauth-long-expiration
[OpenID Connect 1.0]: https://openid.net/connect/
[Token Endpoint]: https://openid.net/specs/openid-connect-core-1_0.html#TokenEndpoint
[JWT]: https://datatracker.ietf.org/doc/html/rfc7519
[RFC6234]: https://datatracker.ietf.org/doc/html/rfc6234
[RFC4648]: https://datatracker.ietf.org/doc/html/rfc4648
[RFC7468]: https://datatracker.ietf.org/doc/html/rfc7468
[RFC8037]: https://datatracker.ietf.org/doc/html/rfc8037
[RFC6749 Section 2.1]: https://datatracker.ietf.org/doc/html/rfc6749#section-2.1
[PKCE]: https://datatracker.ietf.org/doc/html/rfc7636
[RFC8628]: https://datatracker.ietf.org/doc/html/rfc8628
[Authorization Code Flow]: https://openid.net/specs/openid-connect-core-1_0.html#CodeFlowAuth
[Subject Identifier Type]: https://openid.net/specs/openid-connect-core-1_0.html#SubjectIDTypes
[Pairwise Identifier Algorithm]: https://openid.net/specs/openid-connect-core-1_0.html#PairwiseAlg
[Pushed Authorization Requests]: https://datatracker.ietf.org/doc/html/rfc9126
[JWT-Secured Authorization Request]: https://datatracker.ietf.org/doc/html/rfc9101
[Client Assertions]: https://datatracker.ietf.org/doc/html/rfc7523#section-2.2
[jwks]: provider.md#jwks
[JSON Web Key]: provider.md#jwks
[OpenID Connect Back-Channel Logout 1.0]: https://openid.net/specs/openid-connect-backchannel-1_0.html
[OpenID Connect Front-Channel Logout 1.0]: https://openid.net/specs/openid-connect-frontchannel-1_0.html
