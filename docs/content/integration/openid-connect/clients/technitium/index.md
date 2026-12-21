---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Technitium DNS Server"
description: "Integrating Technitium DNS Server with the Authelia OpenID Connect 1.0 Provider."
summary: ""
date: 2026-06-19T00:00:00+00:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Networking and VPN'
  popular: false
  flows: ['Authorization Code']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.28'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.28'
    - name: 'Technitium DNS Server'
      version: 'v15.2.0'
      url: 'https://github.com/TechnitiumSoftware/DnsServer/releases/tag/v15.2.0'
logo: ~
aliases: []
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Technitium DNS Server | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Technitium DNS Server with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: ""
  noindex: false
---

{{% oidc-common %}}

### Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://dns.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `technitium`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Technitium] which will operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    claims_policies:
      technitium:
        id_token: ['groups']
        custom_claims:
          roles:
            attribute: 'groups'
    scopes:
      technitium_roles:
        claims:
          - 'roles'
    clients:
      - client_id: 'technitium'
        client_name: 'Technitium DNS Server'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        claims_policy: 'technitium'
        require_pkce: false
        redirect_uris:
          - 'https://dns.{{< sitevar name="domain" nojs="example.com" >}}/sso/callback'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'groups'
          - 'technitium_roles'
        grant_types:
          - 'authorization_code'
        response_types:
          - 'code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_post'
```

### Application

To configure Technitium DNS Server to use Authelia as an OpenID Connect 1.0 Provider:

1. Sign in to the Technitium web console with a **local administrator** account (keep one for break-glass).
2. Go to **Administration** → **Sessions** → **Single Sign-On (SSO)** and enable it.
3. Configure:
   - **Metadata Address:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration`
   - **Client ID:** `technitium`
   - **Client Secret:** `insecure_secret`
   - **Scopes:** `openid`, `profile`, `email`, `groups`, `technitium_roles`
4. **Group Map:** add a mapping:
   - Remote Group `dns-admins` → Local Group `Administrators`.
5. Enable **Allow New User Sign Up** and **Allow Sign Up Only For Mapped Users** (so only members of a mapped group are auto-provisioned).
6. **Save Config** (Technitium restarts its web service automatically).

The redirect URI Technitium uses is `https://<your-console-host>/sso/callback`; it is shown on the SSO settings page; ensure it matches the `redirect_uris` in the Authelia client.

{{< callout context="danger" title="Back-channel name resolution (common pitfall)" icon="outline/alert-triangle" >}}
Technitium DNS Server resolves **its own outbound requests** (the OIDC discovery, token, and JWKS back-channel) using **its own DNS engine**, _not_ the operating system's `/etc/hosts` or stub resolver. If your Authelia URL (`{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}`) is **internal-only** (split-horizon / no public record), Technitium will report **"Failed to reach SSO provider"** even though `curl` from the same host succeeds.

**Fix:** make the Authelia hostname resolvable **by Technitium itself**; e.g. add an internal authoritative record for `{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` on the Technitium server (or via its configured forwarder/conditional path), and confirm with `dig +short @127.0.0.1 {{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}` on the Technitium host returning the correct internal IP. Also ensure Technitium can reach the Authelia endpoint on TCP 443.
{{< /callout >}}

## See Also

- [Technitium DNS Server Documentation](https://technitium.com/dns/)
- [Authelia OpenID Connect 1.0 Provider Configuration](../../../../configuration/identity-providers/openid-connect/provider.md)

[Technitium]: https://technitium.com/dns/
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
[OpenID Connect 1.0 Provider]: ../../../../configuration/identity-providers/openid-connect/provider.md
