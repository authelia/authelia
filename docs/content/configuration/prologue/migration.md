---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Migration"
description: "Information regarding Authelia configuration key migrations between versions including automatic migration behavior, deprecation notices, and change history."
summary: "An introduction into configuring Authelia."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 100300
toc: true
aliases:
  - /docs/configuration/migration.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

This section discusses the change to the configuration over time. Since v4.36.0 the migration process is automatically
performed where possible in memory (the file is unchanged). The automatic process generates warnings and the automatic
migrations are disabled in major version bumps.

If you're running a version prior to v4.36.0 this it may require manual migration by the administrator. Typically this
only occurs when a configuration key is renamed or moved to a more appropriate location.

## Format

The migrations are formatted in a table with the old key and the new key. Periods indicate a different section which can
be represented in [YAML] as a dictionary i.e. it's indented.

In our table `server.host` with a value of `0.0.0.0` is represented in [YAML] like this:

```yaml {title="configuration.yaml"}
server:
  host: '0.0.0.0'
```

## Migrations

### 4.40.0

This version changes how sessions are stored and how requests are checked, so read this section before upgrading.

#### Before You Upgrade

1. Back up your database and your configuration. The database schema is upgraded when Authelia starts, and an older version
   can't use it until it's [downgraded](../storage/migrations.md).
2. Check your configuration with the new version using the
   [authelia config validate](../../reference/cli/authelia/authelia_config_validate.md) command.
3. Tell your users they will have to sign in again.

#### Changes Which Affect Everyone

- **Every user is signed out.** The session cookies have new names, and sessions are stored in a new format.
- **Sessions are no longer kept in memory.** Without Redis they're stored in your [database](../session/introduction.md#providers)
  instead, so they now survive a restart.
- **The portal must be reached at the [authelia_url].** Signing in at any other address for the same portal doesn't work.
- **Ambiguous URLs are rejected.** A request with a path such as `/a/..%2fb` or `/a;b` is refused as different applications
  may interpret it differently. If an application needs one of these, allow it using a [URI parser](../definitions/uri-parsers.md).
- **Background requests receive a `401` instead of a redirect.** This includes requests made by scripts, and pages loaded in
  an iframe.
- **Users who are denied see a page in the portal** rather than the error of your proxy, with the `ForwardAuth` and
  `ExtAuthz` implementations. Use
  [disable_access_denied_redirect](../miscellaneous/server-endpoints-authz.md#disable_access_denied_redirect) to keep the
  previous behavior.

#### Changes Which Affect Some Configurations

|                                               If you                                                |                                               Then                                               |
| :-------------------------------------------------------------------------------------------------: | :----------------------------------------------------------------------------------------------: |
|                               Rotate the log file by sending `SIGHUP`                               | Send `SIGUSR1` instead. The `SIGHUP` signal now [reloads](../methods/files.md) the configuration |
|                                  Use the `expand-env` file filter                                   | Use the [template filter](../methods/files.md#file-filters) instead, as `expand-env` was removed |
|         Configure a session cookie name starting with `__Host-`, `__Secure-`, or `__Http-`          |                            Remove the prefix, as Authelia now adds it                            |
| Configure [characters](../identity-validation/elevated-session.md#characters) for elevated sessions |             Use a value from 6 to 12, as Authelia doesn't start with any other value             |
|                    Use NGINX and want the access denied page or OAuth 2.0 tokens                    |         Update your snippets from the [NGINX guide](../../integration/proxies/nginx.md)          |
|                 Use something other than a browser to sign in, such as a PAM module                 |                           Update it, as it must now send a CSRF token                            |

#### Redis

The `session.redis` options moved to [cache.redis](../cache/redis.md) or [cache.redis_sentinel](../cache/redis-sentinel.md).
They're mapped automatically with a warning, so this doesn't have to be done immediately. See
[Migrating from session.redis](../cache/redis.md#migrating-from-sessionredis) for the new name of each option. The
[session secret](../session/introduction.md#secret) is required when sessions are stored in Redis.

#### OpenID Connect 1.0

The OpenID Connect 1.0 Provider is in beta, and this version has several breaking changes. Test each application after you
upgrade.

- **Redirect URIs:** a client with an `http` redirect URI must be a `native` [application_type], which is only the default for a
  public client. The port must match exactly unless the client is `native`. A redirect URI can't have a parameter such as `code`,
  `state`, or `iss` in the query.
- **PKCE** is required for `native` clients by default, including confidential clients.
- **Signed client assertions:** the `typ` header must be `client-authentication+jwt`, and the `aud` claim must only contain the
  issuer. Both can be relaxed using [client_assertion_jwt_validation_header_allow_types] and
  [enable_client_assertion_legacy_audience].
- **The `resource` parameter** is checked against the [resource] option rather than the [audience] option.
- **Introspection:** a client can only introspect the tokens issued to it, unless [introspection_audience] is configured.
- **Signing algorithms** must match the key when a key ID is also configured, and [request_object_signing_alg] requires the keys
  or plaintext client secret it needs.
- **Pushed Authorization Requests** use the [token_endpoint_auth_method] option. Remove the
  `pushed_authorization_request_endpoint_auth_method` and `pushed_authorization_request_endpoint_auth_signing_alg` options.
- **Disabled by default:** [access tokens in the query](../identity-providers/openid-connect/provider.md#enable_access_token_uri_query_parameter),
  the [RSA1_5 algorithm](../identity-providers/openid-connect/provider.md#enable_rsa1_5_key_management), and
  [verification_uri_complete](../identity-providers/openid-connect/provider.md#enable_device_code_verification_uri_complete).
- **CORS** is no longer supported by the Authorization Endpoint.

#### Going Back

Restoring the backup you made is the simplest way to return to the previous version. Otherwise downgrade the schema using the
new version before you start the old one, see [Storage Migrations](../storage/migrations.md). Users have to sign in again
either way.

### 4.38.0

No information currently exists for this version at this time with the exclusion of the
[blog article](../../blog/release-notes-4.38/index.md). We would welcome the contribution.

### 4.36.0

Automatic mapping was introduced in this version.

The following changes occurred in 4.30.0:

|                 Previous Key                  |                    New Key                    |
| :-------------------------------------------: | :-------------------------------------------: |
| authentication_backend.disable_reset_password | authentication_backend.password_reset.disable |

### 4.33.0

The options deprecated in version [4.30.0](#4300) have been fully removed as per our deprecation policy and warnings
logged for users.

### 4.30.0

The following changes occurred in 4.30.0:

| Previous Key  |        New Key         |
| :-----------: | :--------------------: |
|     host      |      server.host       |
|     port      |      server.port       |
|    tls_key    |     server.tls.key     |
|   tls_cert    | server.tls.certificate |
|   log_level   |       log.level        |
| log_file_path |     log.file_path      |
|  log_format   |       log.format       |

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
You can't define secrets for providers that you are not using. For example if you're using the
[filesystem notifier](../notifications/introduction.md) you must ensure that the `AUTHELIA_NOTIFIER_SMTP_PASSWORD_FILE`
environment variable or other environment variables set. This also applies to other providers like
[storage](../storage/introduction.md) and [authentication backend](../first-factor/introduction.md).
{{< /callout >}}

#### Kubernetes 4.30.0

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
If you're using Authelia with Kubernetes and are not using the provided
[helm chart](https://charts.authelia.com) you will be required to
[configure the enableServiceLinks](../../integration/kubernetes/introduction.md#enable-service-links) option.
{{< /callout >}}

### 4.25.0

The following changes occurred in 4.25.0:

|                  Previous Key                   |                     New Key                     |
| :---------------------------------------------: | :---------------------------------------------: |
|   authentication_backend.ldap.tls.skip_verify   |   authentication_backend.ldap.tls.skip_verify   |
| authentication_backend.ldap.minimum_tls_version | authentication_backend.ldap.tls.minimum_version |
|        notifier.smtp.disable_verify_cert        |          notifier.smtp.tls.skip_verify          |
|           notifier.smtp.trusted_cert            |             certificates_directory              |

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
The `certificates_directory` is not a direct replacement for the `notifier.smtp.trusted_cert`, instead
of being the path to a specific file it is a path to a directory containing certificates trusted by Authelia. This
affects other services like LDAP as well.
{{< /callout >}}

### 4.7.0

The following changes occurred in 4.7.0:

| Previous Key |  New Key  |
| :----------: | :-------: |
|  logs_level  | log_level |
|  logs_file   | log_file  |

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
The new keys also changed in [4.30.0](#4300) so you will need to update them to the new values if you
are using [4.30.0](#4300) or newer instead of the new keys listed here.
{{< /callout >}}

[YAML]: https://yaml.org/
[authelia_url]: ../session/introduction.md#authelia_url
[application_type]: ../identity-providers/openid-connect/clients.md#application_type
[client_assertion_jwt_validation_header_allow_types]: ../identity-providers/openid-connect/clients.md#client_assertion_jwt_validation_header_allow_types
[resource]: ../identity-providers/openid-connect/clients.md#resource
[audience]: ../identity-providers/openid-connect/clients.md#audience
[introspection_audience]: ../identity-providers/openid-connect/clients.md#introspection_audience
[request_object_signing_alg]: ../identity-providers/openid-connect/clients.md#request_object_signing_alg
[token_endpoint_auth_method]: ../identity-providers/openid-connect/clients.md#token_endpoint_auth_method
[enable_client_assertion_legacy_audience]: ../identity-providers/openid-connect/provider.md#enable_client_assertion_legacy_audience
