---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Nextcloud"
description: "A guide on integrating Nextcloud with the Authelia OpenID Connect 1.0 Provider with configuration examples and an outline of the available options for SSO."
summary: ""
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 620
toc: true
client:
  category: 'Files and storage'
  popular: true
  flows: ['Authorization Code', 'PKCE']
  tested_versions:
    - name: 'Authelia'
      version: 'v4.39.9'
      url: 'https://github.com/authelia/authelia/releases/tag/v4.39.9'
    - name: 'Nextcloud'
      version: 'v31.0.5'
      url: 'https://github.com/nextcloud/server/releases/tag/v31.0.5'
      group: 'OpenID Connect Login app'
    - name: 'oidc_login'
      version: 'v3.2.2'
      url: 'https://github.com/pulsejet/nextcloud-oidc-login/releases/tag/v3.2.2'
      group: 'OpenID Connect Login app'
    - name: 'Nextcloud'
      version: 'v31.0.8'
      url: 'https://github.com/nextcloud/server/releases/tag/v31.0.8'
      group: 'OpenID Connect user backend app'
    - name: 'user_oidc'
      version: 'v8.0.0'
      url: 'https://apps.nextcloud.com/apps/user_oidc/releases?platform=31#31'
      group: 'OpenID Connect user backend app'
logo: ~
aliases:
  - '/integration/openid-connect/nextcloud/'
support:
  level: community
  versions: true
  integration: true
seo:
  title: "Nextcloud | OpenID Connect 1.0 | Integration"
  description: "Step-by-step guide to configuring Nextcloud with OpenID Connect 1.0 for secure SSO. Enhance your login flow using Authelia’s modern identity management."
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

{{% oidc-common %}}

## Assumptions

This example makes the following assumptions:

<div class="au-facts">

- **Application Root URL:** `https://nextcloud.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Authelia Root URL:** `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/`
- **Client ID:** `nextcloud`
- **Client Secret:** `insecure_secret`

</div>

Some of the values presented in this guide can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
It has been reported that some of the [Nextcloud](https://nextcloud.com/) plugins do not properly encode the client secret.
As such, it's important to only use alphanumeric characters as well as the other
[RFC3986 Unreserved Characters](https://datatracker.ietf.org/doc/html/rfc3986#section-2.3). We recommend following the
client secret generation guidance above.
{{< /callout >}}

## Available Options

The following two tested options exist for Nextcloud:

1. [OpenID Connect Login App](#openid-connect-login-app)
2. [OpenID Connect user backend App](#openid-connect-user-backend-app)

## OpenID Connect Login App

The following example uses the [Nextcloud OpenID Connect Login app] which is assumed to be installed, as well as have [pretty urls](https://docs.nextcloud.com/server/latest/admin_manual/installation/source_installation.html#pretty-urls) enabled when following this section of the guide.

### Configuration

#### Authelia

{{< callout context="tip" title="Did you know?" icon="outline/rocket" >}}
The `is_nextcloud_admin` user attribute renders the string value `"yes"` if the user is in the `nextcloud-admins` group within
Authelia, otherwise it renders `"no"`. You can adjust this to your preference to assign the admin role to the
appropriate user groups. The expression must return a **string** (not a boolean) because Nextcloud's
oidc_login app expects a `?string` type for the `is_admin` attribute.
{{< /callout >}}

The following YAML configuration is an example **Authelia**
[client configuration] for use with [Nextcloud]
which will operate with the application example:

```yaml {title="configuration.yaml"}
definitions:
  user_attributes:
    is_nextcloud_admin:
      ## Expression to evaluate admin privilege for Nextcloud.
      expression: '"nextcloud-admins" in groups ? "yes" : "no"'

identity_providers:
  oidc:
    claims_policies:
      nextcloud_userinfo:
        custom_claims:
          is_nextcloud_admin:
            attribute: 'is_nextcloud_admin'

    scopes:
      nextcloud_userinfo:
        claims:
          - 'is_nextcloud_admin'

    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'nextcloud'
        client_name: 'NextCloud'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        claims_policy: 'nextcloud_userinfo'
        redirect_uris:
          - 'https://nextcloud.{{< sitevar name="domain" nojs="example.com" >}}/apps/oidc_login/oidc'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'groups'
          - 'nextcloud_userinfo'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_basic'
```

#### Application

To configure [Nextcloud] and the [Nextcloud OpenID Connect Login app] there is one method, using the
[Configuration File](#configuration-file).

#### Configuration File

{{< callout context="tip" title="Did you know?" icon="outline/rocket" >}}
Generally the configuration file is named `config.php`.
{{< /callout >}}

To configure [Nextcloud] and the [Nextcloud OpenID Connect Login app] to utilize Authelia as an [OpenID Connect 1.0]
Provider use the following configuration:

```php {title="config.php"}
$CONFIG = array (
    'allow_user_to_change_display_name' => false,
    'lost_password_link' => 'disabled',
    'oidc_login_provider_url' => 'https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}',
    'oidc_login_client_id' => 'nextcloud',
    'oidc_login_client_secret' => 'insecure_secret',
    'oidc_login_auto_redirect' => false,
    'oidc_login_end_session_redirect' => false,
    'oidc_login_button_text' => 'Log in with Authelia',
    'oidc_login_hide_password_form' => false,
    'oidc_login_use_id_token' => false,
    'oidc_login_attributes' => array (
        'id' => 'preferred_username',
        'name' => 'name',
        'mail' => 'email',
        'groups' => 'groups',
        'is_admin' => 'is_nextcloud_admin',
    ),
    'oidc_login_default_group' => 'oidc',
    'oidc_login_use_external_storage' => false,
    'oidc_login_scope' => 'openid profile email groups nextcloud_userinfo',
    'oidc_login_proxy_ldap' => false,
    'oidc_login_disable_registration' => true,
    'oidc_login_redir_fallback' => false,
    'oidc_login_tls_verify' => true,
    'oidc_create_groups' => false,
    'oidc_login_webdav_enabled' => false,
    'oidc_login_password_authentication' => false,
    'oidc_login_public_key_caching_time' => 86400,
    'oidc_login_min_time_between_jwks_requests' => 10,
    'oidc_login_well_known_caching_time' => 86400,
    'oidc_login_update_avatar' => false,
    'oidc_login_code_challenge_method' => 'S256'
);
```

## OpenID Connect user backend App

The following example uses the [Nextcloud OpenID Connect user backend app] which is assumed to be installed, as well as have [pretty urls](https://docs.nextcloud.com/server/latest/admin_manual/installation/source_installation.html#pretty-urls) enabled when following this section of the guide.

### Configuration

#### Authelia

The following YAML configuration is an example **Authelia** [client configuration] for use with [Nextcloud] which will
operate with the application example:

```yaml {title="configuration.yaml"}
identity_providers:
  oidc:
    ## The other portions of the mandatory OpenID Connect 1.0 configuration go here.
    ## See: https://www.authelia.com/c/oidc
    clients:
      - client_id: 'nextcloud'
        client_name: 'NextCloud'
        client_secret: '$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng'  # The digest of 'insecure_secret'.
        public: false
        application_type: 'web'
        authorization_policy: 'two_factor'
        require_pkce: true
        pkce_challenge_method: 'S256'
        redirect_uris:
          - 'https://nextcloud.{{< sitevar name="domain" nojs="example.com" >}}/apps/user_oidc/code'
        scopes:
          - 'openid'
          - 'profile'
          - 'email'
          - 'groups'
        response_types:
          - 'code'
        grant_types:
          - 'authorization_code'
        access_token_signed_response_alg: 'none'
        userinfo_signed_response_alg: 'none'
        token_endpoint_auth_method: 'client_secret_post'
```

#### Application

To configure [Nextcloud] and the [Nextcloud OpenID Connect user backend app] there are two methods, using the
[Web GUI](#web-gui) or using the [CLI](#cli).

##### Web GUI

To configure [Nextcloud] and the [Nextcloud OpenID Connect user backend app] to utilize Authelia as an
[OpenID Connect 1.0] Provider, use the following instructions:

1. Edit the `OpenID Connect` configuration in the [Nextcloud] Administration settings:
   - Identifier: `Authelia`
   - Client ID: `nextcloud`
   - Client secret: `insecure_secret`
   - Discovery endpoint: `https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration`
   - Scope: openid email profile

2. Add the following to the [Nextcloud] `config.php` configuration:

```php
'user_oidc' => [
  'default_token_endpoint_auth_method' => 'client_secret_post',
  'enrich_login_id_token_with_userinfo' => true,
]
```

##### CLI

To configure [Nextcloud] and the [Nextcloud OpenID Connect user backend app] to utilize Authelia as an
[OpenID Connect 1.0] Provider, use the following instructions:

1. Run `occ user_oidc:provider Authelia --clientid="nextcloud" --clientsecret="insecure_secret" --discoveryuri="https://{{< sitevar name="subdomain-authelia" nojs="auth" >}}.{{< sitevar name="domain" nojs="example.com" >}}/.well-known/openid-configuration`

2. Add the following to the [Nextcloud] `config.php` configuration:

```php
'user_oidc' => [
  'default_token_endpoint_auth_method' => 'client_secret_post',
  'enrich_login_id_token_with_userinfo' => true,
]
```

## See Also

- [Nextcloud OpenID Connect Login app]
  - [Documentation](https://github.com/pulsejet/nextcloud-oidc-login)
- [Nextcloud OpenID Connect user backend app]
  - [Documentation](https://github.com/nextcloud/user_oidc)

[Nextcloud]: https://nextcloud.com/
[Nextcloud OpenID Connect Login app]: https://apps.nextcloud.com/apps/oidc_login
[Nextcloud OpenID Connect user backend app]: https://apps.nextcloud.com/apps/user_oidc
[OpenID Connect 1.0]: ../../introduction.md
[client configuration]: ../../../../configuration/identity-providers/openid-connect/clients.md
