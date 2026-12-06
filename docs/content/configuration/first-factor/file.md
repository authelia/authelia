---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "File"
description: "Configuring the Authelia file-based first factor authentication provider including user database path, search options, password hashing, and watch settings."
summary: "Authelia supports a file based first factor user provider. This section describes configuring this."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 102300
toc: true
aliases:
  - '/docs/configuration/authentication/file.html'
  - '/docs/configuration/authentication/file.html%E2%80%8B'
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yml"}
authentication_backend:
  file:
    path: '/config/users.yml'
    watch: false
    search:
      email: false
      case_insensitive: false
    user_management:
      required_attributes: []
    extra_attributes:
      extra_example:
        multi_valued: false
        value_type: 'string'
    password:
      algorithm: 'argon2'
      argon2:
        variant: 'argon2id'
        iterations: 3
        memory: 65536
        parallelism: 4
        key_length: 32
        salt_length: 16
      scrypt:
        variant: 'scrypt'
        iterations: 16
        block_size: 8
        parallelism: 1
        key_length: 32
        salt_length: 16
      pbkdf2:
        variant: 'sha512'
        iterations: 310000
        salt_length: 16
      sha2crypt:
        variant: 'sha512'
        iterations: 50000
        salt_length: 16
      bcrypt:
        variant: 'standard'
        cost: 12
```

## Options

This section describes the individual configuration options.

### path

{{< confkey type="string" required="yes" >}}

The path to the file with the user details list. The format is determined by the extension of the file, the supported
file types are:

- [YAML File](../../reference/guides/passwords.md#yaml-format) (`.yml`, `.yaml`, or any other extension)
- [TOML File](../../reference/guides/passwords.md#toml-format) (`.toml`)
- [JSON File](../../reference/guides/passwords.md#json-format) (`.json`)

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Authelia writes this file back in the same format it reads it in, for example when a user resets their password. You
must therefore not change the extension of an existing file without also converting its contents.
{{< /callout >}}

### watch

{{< confkey type="boolean" default="false" required="no" >}}

Enables reloading the database by watching it for changes.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
Changes made to the file by the command line user management commands or other external means while the server is
running are picked up automatically by the running server when this option is enabled. Without it they are only picked
up when the administration features next list or change users (subject to a short reload cooldown when listing) or when
the server is restarted.
{{< /callout >}}

### search {#config-search}

Username searching functionality options.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
This functionality is experimental.
{{< /callout >}}

#### email

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Emails are always checked using case-insensitive lookup.
{{< /callout >}}

Allows users to login using their email address. If enabled two users must not have the same emails and their usernames
must not be an email.

#### case_insensitive

{{< confkey type="boolean" default="false" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
Emails are always checked using case-insensitive lookup.
{{< /callout >}}

Enabling this search option allows users to login with their username regardless of case. If enabled users must only
have lowercase usernames.

### extra_attributes

{{< confkey type="dictionary(object)" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
In addition to the extra attributes, you can configure custom attributes based on the values of existing attributes.
This is done via the [Definitions](../definitions/user-attributes.md) section.
{{< /callout >}}

The extra attributes to load from the directory server. These extra attributes can be used in other areas of _Authelia_
such as [OpenID Connect 1.0](../identity-providers/openid-connect/provider.md). It's also recommended to check out the
[Attributes Reference Guide](../../reference/guides/attributes.md) for more information.

The key represents the backend attribute name. The database will be validated given the `multi_valued` and `value_type`
configuration.

In the example below, we load the directory server attribute `example_file_attribute` into the _Authelia_ attribute
`example_file_attribute`, treat it as a single valued attribute which has an underlying type of `integer`.

```yaml
authentication_backend:
  file:
    extra_attributes:
      example_file_attribute:
        multi_valued: false
        value_type: 'integer'
```

#### value_type

{{< confkey type="string" required="yes" >}}

This defines the underlying type the attribute must be. This is required if an extra attribute is configured. The valid
values are `string`, `integer`, or `boolean`.

#### multi_valued

{{< confkey type="boolean" required="no" >}}

This indicates the underlying type can have multiple values.

### user_management

These options configure how users are created when
[administration and user management](../miscellaneous/administration.md) are enabled. They are validated at startup
only when both are enabled.

#### required_attributes

{{< confkey type="list(string)" required="no" >}}

The attributes which must be provided when an administrator creates a user. The `username`, `password`, `display_name`
and `mail` attributes are always required; a user without a `display_name` is accepted when a `given_name` or
`family_name` is provided. This option adds to them.

The valid values are the user attribute names `username`, `password`, `display_name`, `given_name`, `family_name`,
`middle_name`, `nickname`, `gender`, `birthdate`, `website`, `profile`, `picture`, `zoneinfo`, `locale`, `phone_number`,
`phone_extension`, `mail`, `street_address`, `locality`, `region`, `postal_code` and `country`, and the name of an
[extra attribute](#extra_attributes) prefixed with `extra.`, i.e. `extra.example_file_attribute`. Any other value is a
startup error.

```yaml
authentication_backend:
  file:
    user_management:
      required_attributes:
        - 'given_name'
        - 'family_name'
        - 'extra.example_file_attribute'
```

#### Name rules

The names of users and groups created by administration or the command line must follow these rules. This backend does
not support creating a group on its own, a group comes into being when a user is assigned to it:

- A username is 1 to 100 characters of letters, numbers, periods, underscores and hyphens, or it is an email address.
- A group name is 1 to 100 characters of letters, numbers, periods, underscores and hyphens; spaces are permitted only
  between other characters.
- The names `.` and `..` are refused for new users and new groups. Existing users and groups with these names can still
  be looked up and deleted.
- A display name is 1 to 100 characters of letters, marks, numbers, punctuation, symbols or spaces, and is not only
  spaces.

## Password Options

A [reference guide](../../reference/guides/passwords.md) exists specifically for choosing password hashing values. This
section contains far more information than is practical to include in this configuration document. See the
[Passwords Reference Guide](../../reference/guides/passwords.md) for more information.

This guide contains examples such as the [User / Password File](../../reference/guides/passwords.md#user--password-file).

### algorithm

{{< confkey type="string" default="argon2" required="no" >}}

Controls the hashing algorithm used for hashing new passwords. Value must be one of:

- `argon2` for the [Argon2](#argon2) algorithm
- `scrypt` for the [Scrypt](#scrypt) algorithm
- `pbkdf2` for the [PBKDF2](#pbkdf2) algorithm
- `sha2crypt` for the [SHA2Crypt](#sha2crypt) algorithm
- `bcrypt` for the [Bcrypt](#bcrypt) algorithm

### argon2

The [Argon2] algorithm implementation. This is one of the only algorithms that was designed purely with password hashing
in mind and is subsequently one of the best algorithms to date for security.

#### variant

{{< confkey type="string" default="argon2id" required="no" >}}

Controls the variant when hashing passwords using [Argon2]. Recommended `argon2id`.
Permitted values `argon2id`, `argon2i`, `argon2d`.

#### iterations

{{< confkey type="integer" default="3" required="no" >}}

Controls the number of iterations when hashing passwords using [Argon2].

#### memory

{{< confkey type="integer" default="65536" required="no" >}}

Controls the amount of memory in kibibytes when hashing passwords using [Argon2].

#### parallelism

{{< confkey type="integer" default="4" required="no" >}}

Controls the parallelism factor when hashing passwords using [Argon2].

#### key_length

{{< confkey type="integer" default="32" required="no" >}}

Controls the output key length when hashing passwords using [Argon2].

#### salt_length

{{< confkey type="integer" default="16" required="no" >}}

Controls the output salt length when hashing passwords using [Argon2].

### scrypt

The [Scrypt] algorithm implementation.

#### variant

{{< confkey type="string" default="scrypt" required="no" >}}

Controls the variant when hashing passwords using [Scrypt]. Permitted values `scrypt`, `yescrypt`.

#### iterations

{{< confkey type="integer" default="16" required="no" >}}

Controls the number of iterations when hashing passwords using [Scrypt].

#### block_size

{{< confkey type="integer" default="8" required="no" >}}

Controls the block size when hashing passwords using [Scrypt].

#### parallelism

{{< confkey type="integer" default="1" required="no" >}}

Controls the parallelism factor when hashing passwords using [Scrypt].

#### key_length

{{< confkey type="integer" default="32" required="no" >}}

Controls the output key length when hashing passwords using [Scrypt].

#### salt_length

{{< confkey type="integer" default="16" required="no" >}}

Controls the output salt length when hashing passwords using [Scrypt].

### pbkdf2

The [PBKDF2] algorithm implementation.

#### variant

{{< confkey type="string" default="sha512" required="no" >}}

Controls the variant when hashing passwords using [PBKDF2].

The below table has the supported variants, information on NIST FIPS 140 compliance status. Compliant means it's been
formally tested by a NIST accredited laboratory, Approved means it should theoretically become Compliant when formally
tested by a NIST accredited laboratory.

{{% hashing-pbkdf2-variants %}}

#### iterations

{{< confkey type="integer" required="no" >}}

Controls the number of iterations when hashing passwords using [PBKDF2].

The default value is based on the variant as described in the below table. These values are slightly higher than the
FIPS 140 recommendations for future proofing.

{{% hashing-pbkdf2-iterations %}}

#### salt_length

{{< confkey type="integer" default="16" required="no" >}}

Controls the output salt length when hashing passwords using [PBKDF2].

### sha2crypt

The [SHA2 Crypt] algorithm implementation.

#### variant

{{< confkey type="string" default="sha512" required="no" >}}

Controls the variant when hashing passwords using [SHA2 Crypt]. Recommended `sha512`.
Permitted values `sha256`, `sha512`.

#### iterations

{{< confkey type="integer" default="50000" required="no" >}}

Controls the number of iterations when hashing passwords using [SHA2 Crypt].

#### salt_length

{{< confkey type="integer" default="16" required="no" >}}

Controls the output salt length when hashing passwords using [SHA2 Crypt].

### bcrypt

The [Bcrypt] algorithm implementation.

#### variant

{{< confkey type="string" default="standard" required="no" >}}

Controls the variant when hashing passwords using [Bcrypt]. Recommended `standard`.
Permitted values `standard`, `sha256`.

{{< callout context="caution" title="Important Note" icon="outline/alert-triangle" >}}
The `sha256` variant is a special variant designed by
[Passlib](https://passlib.readthedocs.io/en/stable/lib/passlib.hash.bcrypt_sha256.html). This variant passes the
password through a SHA256 HMAC before passing it to the [Bcrypt](https://en.wikipedia.org/wiki/Bcrypt) algorithm, effectively bypassing the 72 byte password
truncation that [Bcrypt](https://en.wikipedia.org/wiki/Bcrypt) does. It is not supported by many other systems.
{{< /callout >}}

#### cost

{{< confkey type="integer" default="12" required="no" >}}

Controls the hashing cost when hashing passwords using [Bcrypt].

[Argon2]: https://datatracker.ietf.org/doc/html/rfc9106
[Scrypt]: https://en.wikipedia.org/wiki/Scrypt
[PBKDF2]: https://datatracker.ietf.org/doc/html/rfc2898
[SHA2 Crypt]: https://www.akkadia.org/drepper/SHA-crypt.txt
[Bcrypt]: https://en.wikipedia.org/wiki/Bcrypt
