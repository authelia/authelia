---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "LDAP"
description: "Configuring the Authelia LDAP first factor authentication provider including server connection, TLS settings, user and group search filters, and attributes."
summary: "Authelia supports an LDAP server based first factor user provider. This section describes configuring this."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 102200
toc: true
aliases:
  - /c/ldap
  - /docs/configuration/authentication/ldap.html
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

## Variables

Some of the values within this page can automatically be replaced with documentation variables.

{{< sitevar-preferences >}}

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
authentication_backend:
  ldap:
    address: 'ldap://127.0.0.1'
    implementation: 'custom'
    timeout: '5s'
    start_tls: false
    tls:
      server_name: 'ldap.{{< sitevar name="domain" nojs="example.com" >}}'
      skip_verify: false
      minimum_version: 'TLS1.2'
      maximum_version: 'TLS1.3'
      certificate_chain: |
        -----BEGIN CERTIFICATE-----
        ...
        -----END CERTIFICATE-----
        -----BEGIN CERTIFICATE-----
        ...
        -----END CERTIFICATE-----
      private_key: |
        -----BEGIN PRIVATE KEY-----
        ...
        -----END PRIVATE KEY-----
    pooling:
      enable: false
      count: 5
      retries: 2
      timeout: '10 seconds'
    base_dn: '{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}'
    additional_users_dn: 'OU=users'
    users_filter: '(&({username_attribute}={input})(objectClass=person))'
    additional_groups_dn: 'OU=groups'
    groups_filter: '(&(member={dn})(objectClass=groupOfNames))'
    group_search_mode: 'filter'
    permit_referrals: false
    permit_unauthenticated_bind: false
    permit_feature_detection_failure: false
    user: 'CN=admin,{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}'
    password: 'password'
    attributes:
      distinguished_name: 'distinguishedName'
      username: 'uid'
      display_name: 'displayName'
      family_name: 'sn'
      given_name: 'givenName'
      middle_name: 'middleName'
      nickname: ''
      gender: ''
      birthdate: ''
      website: 'wWWHomePage'
      profile: ''
      picture: ''
      zoneinfo: ''
      locale: ''
      phone_number: 'telephoneNumber'
      phone_extension: ''
      street_address: 'streetAddress'
      locality: 'l'
      region: 'st'
      postal_code: 'postalCode'
      country: 'c'
      mail: 'mail'
      member_of: 'memberOf'
      group_name: 'cn'
      extra:
        extra_example:
          name: ''
          multi_valued: false
          value_type: 'string'
    user_management:
      created_users_dn: ''
      created_groups_dn: ''
      created_users_rdn_attribute: ''
      created_users_rdn_format: ''
      required_attributes: []
      user_object_classes:
        - 'top'
        - 'person'
        - 'organizationalPerson'
        - 'inetOrgPerson'
      group_object_classes:
        - 'top'
        - 'groupOfNames'
```

## Options

This section describes the individual configuration options.

### address

{{< confkey type="string" syntax="address" required="yes" >}}

The LDAP URL which consists of a scheme, hostname, and port. Format is `[<scheme>://]<hostname>[:<port>]`. The default
scheme is `ldapi` if the path is absolute otherwise it's `ldaps`, and the permitted schemes are `ldap`, `ldaps`, or
`ldapi` (a unix domain socket).

If the scheme is `ldapi` it must be followed by an absolute path to an existing unix domain socket that the
user/group the Authelia process is running as has the appropriate permissions to access. For example if the socket is
located at `/var/run/slapd.sock` the address should be `ldapi:///var/run/slapd.sock`.

**Examples:**

```yaml {title="configuration.yaml"}
authentication_backend:
  ldap:
    address: 'ldaps://dc1.{{< sitevar name="domain" nojs="example.com" >}}'
```

```yaml {title="configuration.yaml"}
authentication_backend:
  ldap:
    address: 'ldap://[fd00:1111:2222:3333::1]'
```

### implementation

{{< confkey type="string" default="custom" required="no" >}}

Configures the LDAP implementation used by Authelia.

See the [Implementation Guide](../../integration/ldap/introduction.md#implementation-guide) for information.

### timeout

{{< confkey type="string,integer" syntax="duration" default="5 seconds" required="no" >}}

The timeout for dialing an LDAP connection.

### start_tls

{{< confkey type="boolean" default="false" required="no" >}}

Enables use of the LDAP StartTLS process which is not commonly used. You should only configure this if you know you need
it. The initial connection will be over plain text, and _Authelia_ will try to upgrade it with the LDAP server. LDAPS
URL's are slightly more secure.

### tls

{{< confkey type="structure" structure="tls" required="no" >}}

If defined this option controls the TLS connection verification parameters for the LDAP server.

By default Authelia uses the system certificate trust for TLS certificate verification of TLS connections and the
[certificates_directory](../miscellaneous/introduction.md#certificates_directory) global option can be used to augment
this.

### pooling

The connection pooling configuration.

#### enable

{{< confkey type="boolean" default="false" required="no" >}}

Enables the connection pooling functionality.

#### count

{{< confkey type="integer" default="5" required="no" >}}

The number of open connections to be available in the pool at any given time.

#### retries

{{< confkey type="integer" default="2" required="no" >}}

The number of attempts to obtain a free connecting that are made within the timeout period. This effectively splits the
timeout into chunks.

#### timeout

{{< confkey type="string,integer" syntax="duration" default="20 seconds" required="no" >}}

The amount of time that we wait for a connection to become free in the pool before giving up and failing with an error.

### base_dn

{{< confkey type="string" required="situational" >}}

Sets the base distinguished name container for all LDAP queries. If your LDAP domain is
`{{< sitevar name="domain" nojs="example.com" >}}` this is usually
`{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}`, however you can fine tune this to be more specific
for example to only include objects inside the authelia OU:
`OU=authelia,{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}`. This is prefixed with the
[additional_users_dn](#additional_users_dn) for user searches and [additional_groups_dn](#additional_groups_dn) for
groups searches.

### additional_users_dn

{{< confkey type="string" required="no" >}}

Additional LDAP path to append to the [base_dn](#base_dn) when searching for users. Useful if you want to restrict
exactly which OU to get users from for either security or performance reasons. For example setting it to
`OU=users,OU=people` with a base_dn set to `{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}` will mean user searches will
occur in `OU=users,OU=people,{{< sitevar name="domain" format="dn" nojs="DC=example,DC=com" >}}`.

### users_filter

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [filter defaults](../../integration/ldap) of your implementation for
more information.
{{< /callout >}}

The LDAP filter to narrow down which users are valid. This is important to set correctly as to exclude disabled users.
The default value is dependent on the [implementation](#implementation), refer to the
[attribute defaults](../../integration/ldap) for more information.

The `activedirectory` [implementation](#implementation) additionally depends on
[password_change.disable](introduction.md#password-change-disable). Its default excludes users who must change their password at
their next sign in only when they have no way to perform that change; see
[Active Directory](introduction.md#active-directory) for why. As a result, while password change is enabled, setting
"User must change password at next logon" on a signed in user no longer ends their session at the next
[refresh_interval](introduction.md#refresh_interval) lookup.

### additional_groups_dn

{{< confkey type="string" required="no" >}}

Similar to [additional_users_dn](#additional_users_dn) but it applies to group searches.

### groups_filter

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [filter defaults](../../integration/ldap) of your implementation for
more information.
{{< /callout >}}

Similar to [users_filter](#users_filter) but it applies to group searches. In order to include groups the member is not
a direct member of, but is a member of another group that is a member of those (i.e. recursive groups), you may try
using the following filter which is currently only tested against Microsoft Active Directory:

`(&(member:1.2.840.113556.1.4.1941:={dn})(objectClass=group)(objectCategory=group))`

### group_search_mode

{{< confkey type="string" default="filter" required="no" >}}

The group search mode controls how user groups are discovered. The default of `filter` directly uses the filter to
determine the result. The `memberof` experimental mode does another special filtered search. See the
[Integration Documentation](../../integration/ldap/introduction.md#group-search-modes) for more information.

### permit_referrals

{{< confkey type="boolean" default="false" required="no" >}}

Permits following referrals. This is useful if you have read-only servers in your architecture and thus require
referrals to be followed when performing write operations.

### permit_unauthenticated_bind

{{< confkey type="boolean" default="false" required="no" >}}

_**WARNING:** This option is strongly discouraged. Please consider disabling unauthenticated binding to your LDAP
server and utilizing a service account._

Permits binding to the server without a password. For this option to be enabled both the [password](#password)
configuration option must be blank and the [password_reset disable](introduction.md#disable) option must be `true`.
This option can't be combined with [user management](#user_management), startup fails if both are enabled.

### user

{{< confkey type="string" required="yes" >}}

The distinguished name of the user paired with the password to bind with for lookup and password change operations.

### password

{{< confkey type="string" required="yes" secret="yes" secret="yes" >}}

The password paired with the [user](#user) used to bind to the LDAP server for lookup and password change operations.

It's **strongly recommended** this is a
[Random Alphanumeric String](../../reference/guides/generating-secure-values.md#generating-a-random-alphanumeric-string) with 64 or more
characters and the user password is changed to this value.

### attributes

The following options configure The directory server attribute mappings. It's also recommended to check out the
[Attributes Reference Guide](../../reference/guides/attributes.md) for more information.

#### distinguished_name

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically not required however it is required when using the group search mode
`memberof` replacement `{memberof:dn}`.
{{< /callout >}}

The directory server attribute which contains the distinguished name, primarily used to perform filtered searches. There
is a clear distinction between the actual distinguished name and a distinguished name attribute, all directories have
distinguished names for objects, but not all have an attribute representing this that can be searched on.

The only known support at this time is with Active Directory.

#### username

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [attribute defaults](../../integration/ldap) of your implementation for more information.
{{< /callout >}}

The directory server attribute that maps to the username in _Authelia_. This must contain the `{username_attribute}` [placeholder].

#### display_name

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [attribute defaults](../../integration/ldap) of your implementation for more information.
{{< /callout >}}

The directory server attribute to retrieve which is shown on the Web UI to the user when they log in.

#### family_name

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users family name.

#### given_name

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users given name.

#### middle_name

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users middle name.

#### nickname

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users nickname.

#### gender

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users gender.

#### birthdate

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users birthdate.

#### website

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users website URL.

#### profile

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users profile URL.

#### picture

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users picture URL.

#### zoneinfo

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users timezone value from the
[IANA Time Zone Database](https://www.iana.org/time-zones).

#### locale

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users locale in the
[RFC5646 BCP 47](https://www.rfc-editor.org/rfc/rfc5646.html) format.

#### phone_number

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users phone number.

#### phone_extension

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users phone extension.

#### street_address

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users street address.

#### locality

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users locality i.e. city.

#### region

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users region i.e. state or province.

#### postal_code

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users postal code.

#### country

{{< confkey type="string" required="no" >}}

The directory server attribute which contains the users country.

#### mail

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [attribute defaults](../../integration/ldap) of your implementation for more information.
{{< /callout >}}

The directory server attribute to retrieve which contains the users email addresses. This is important for the device
registration and password reset processes. The user must have an email address in order for Authelia to perform
identity verification when a user attempts to reset their password or register a second factor device.

#### member_of

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [attribute defaults](../../integration/ldap) of your implementation for more information.
{{< /callout >}}

The directory server attribute which contains the groups a user is a member of. This is currently only used for the
`memberof` group search mode.

#### group_name

{{< confkey type="string" required="situational" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
This option is technically required however the [implementation](#implementation) option can implicitly set a
default negating this requirement. Refer to the [attribute defaults](../../integration/ldap) of your implementation for more information.
{{< /callout >}}

The directory server attribute that is used by Authelia to determine the group name.

#### extra

{{< confkey type="dictionary(object)" required="no" >}}

{{< callout context="note" title="Note" icon="outline/info-circle" >}}
In addition to the extra attributes, you can configure custom attributes based on the values of existing attributes.
This is done via the [Definitions](../definitions/user-attributes.md) section.
{{< /callout >}}

The extra attributes to load from the directory server. These extra attributes can be used in other areas of Authelia
such as [OpenID Connect 1.0](../identity-providers/openid-connect/provider.md).

The key represents the backend attribute name, and by default is the name of the attribute within Authelia.

In the example below, we load the directory server attribute `exampleServerAttribute` into the Authelia attribute
`example_authelia_attribute`, treat it as a single valued attribute which has an underlying type of `integer`.

```yaml {title="configuration.yaml"}
authentication_backend:
  ldap:
    attributes:
      extra:
        exampleServerAttribute:
          name: 'example_authelia_attribute'
          multi_valued: false
          value_type: 'integer'
```

##### Restrictions

When [administration and user management](../miscellaneous/administration.md) are enabled the extra attributes are
restricted as follows, and a configuration which breaks any of these rules fails at startup:

- The key of an extra attribute is the directory server attribute and can't be one of `userPassword`, `unicodePwd` or
  `userAccountControl` regardless of case, as these attributes control the password or the state of an account.
- The key can't be equal, regardless of case, to the directory server attribute of any of the attribute mappings above
  such as `mail`, `cn`, `uid`, `sAMAccountName` or `givenName`, including the values which are set by the
  [implementation](#implementation). Each of these is already managed by the mapping.
- The name of the attribute within Authelia (the [name](#name) option, or the key when there is no name) can't be the
  name of a user management attribute such as `password`, `groups`, `mail`, `display_name` or `common_name`, unless the
  name is already reserved by Authelia in which case the existing reserved name error applies.

#### name

{{< confkey type="string" required="no" >}}

This option changes that attribute name used for internal references within Authelia.

#### value_type

{{< confkey type="string" required="yes" >}}

This defines the underlying type the attribute must be. This is required if an extra attribute is configured. The valid
values are `string`, `integer`, or `boolean`. When using the `integer` and `boolean` types, the directory attributes
must have parsable values.

#### multi_valued

{{< confkey type="boolean" required="no" >}}

This indicates the underlying type can have multiple values.

### user_management

These options configure how users and groups are created when the experimental
[administration and user management](../miscellaneous/administration.md) features are enabled. They are validated at
startup only when both are enabled, and it is an error to enable
[permit_unauthenticated_bind](#permit_unauthenticated_bind) at the same time as user management.

User management requires that the account used to bind to the directory server is permitted to perform the write
operations, and the [permit_referrals](#permit_referrals) option controls if referrals are followed when writing.

The `activedirectory` and `rfc2307bis` implementations have defaults for the options which apply to them; for the
`custom` implementation and the other implementations that do not have one, the object classes must be configured.

#### created_users_dn

{{< confkey type="string" required="no" >}}

The distinguished name which is prefixed, delimited by a comma, to the users base distinguished name (the
[additional_users_dn](#additional_users_dn) and [base_dn](#base_dn)) to determine where created users are placed. With
this set to `OU=created` and the users base distinguished name `OU=users,DC=example,DC=com` users are created in
`OU=created,OU=users,DC=example,DC=com`. The container must already exist.

#### created_groups_dn

{{< confkey type="string" required="no" >}}

The distinguished name which is prefixed, delimited by a comma, to the groups base distinguished name (the
[additional_groups_dn](#additional_groups_dn) and [base_dn](#base_dn)) to determine where created groups are placed. The
container must already exist.

#### created_users_rdn_attribute

{{< confkey type="string" required="situational" >}}

The attribute used as the relative distinguished name of created users. The default is `cn` for the `activedirectory`
implementation, and the [username](#username) attribute for all other implementations. It must be configured when
[created_users_rdn_format](#created_users_rdn_format) is configured.

The value must be a valid directory attribute name: either a name which starts with a letter and has only letters,
numbers and hyphens, or a numeric object identifier. Attribute names with options (i.e. `cn;lang-en`) and names with
underscores are not accepted.

With the `activedirectory` implementation and the default the entry is `CN=<username>,...` and the `cn` of the user is
the same as the username.

#### created_users_rdn_format

{{< confkey type="string" required="no" >}}

The template used to generate the value of the relative distinguished name of created users. When it is not configured
the value is the username. The value which results is escaped as a distinguished name value and surrounding spaces are
removed; a template which produces an empty value fails when creating the user.

The template uses the Go `text/template` syntax with the delimiters `[[` and `]]` rather than the usual braces, so that
braces in values are not confused with them. A user attribute is referenced as a field of the dot, for example
`[[.given_name]] [[.family_name]]` produces `John Smith`. The fields are the user attribute names listed in
[required_attributes](#required_attributes), excluding `password`. The template functions which are built into the
language, and the `if` action, are available; the `range`, `with` and `template` actions are not.

```yaml {title="configuration.yaml"}
authentication_backend:
  ldap:
    user_management:
      created_users_rdn_attribute: 'cn'
      created_users_rdn_format: '[[.given_name]] [[.family_name]]'
      required_attributes:
        - 'given_name'
```

The following rules are checked at startup:

- It must reference at least one field.
- Every field it references must be an attribute which is mapped to a directory server attribute in the
  [attributes](#attributes) section.
- Every field it references must also be a required attribute, either one that is always required (`username`,
  `password`, `family_name` and `mail`) or one that is listed in [required_attributes](#required_attributes), as a
  missing value would otherwise make the template fail. This also applies to a field which is only tested by an `if`
  action.
- It must not be configured without [created_users_rdn_attribute](#created_users_rdn_attribute).

#### required_attributes

{{< confkey type="list(string)" required="no" >}}

The attributes which must be provided when an administrator creates a user. The `username`, `password`, `family_name`
and `mail` attributes are always required. This option adds to them.

The valid values are the user attribute names `username`, `password`, `display_name`, `given_name`, `family_name`,
`middle_name`, `nickname`, `gender`, `birthdate`, `website`, `profile`, `picture`, `zoneinfo`, `locale`, `phone_number`,
`phone_extension`, `mail`, `street_address`, `locality`, `region`, `postal_code`, `country` and `common_name`, for each of
which the corresponding option in the [attributes](#attributes) section must be configured, or the name of an
[extra attribute](#extra) without any prefix. Any other value is a startup error.

#### user_object_classes

{{< confkey type="list(string)" required="situational" >}}

The object classes assigned to created users. The default for the `activedirectory` implementation is `top`, `person`,
`organizationalPerson`, and `user`, and for the `rfc2307bis` implementation it is `top`, `person`,
`organizationalPerson`, and `inetOrgPerson`. It is required for every other implementation, including `custom`.

#### group_object_classes

{{< confkey type="list(string)" required="situational" >}}

The object classes assigned to created groups. The default for the `activedirectory` implementation is `top` and `group`,
and for the `rfc2307bis` implementation it is `top` and `groupOfNames`. It is required for every other implementation,
including `custom`.

Groups can't be created when this list includes `posixGroup` for any implementation other than `activedirectory`, as
the `gidNumber` it requires can't be provided. The membership of existing `posixGroup` groups is still managed.

#### Name rules

The names of users and groups created by administration or the command line must follow these rules. Groups can be
created on their own with this backend, which supports group management:

- A username is 1 to 100 characters of letters, numbers, periods, underscores and hyphens, or it is an email address.
- A group name is 1 to 100 characters of letters, numbers, periods, underscores and hyphens; spaces are permitted only
  between other characters.
- The names `.` and `..` are refused for new users and new groups. Existing users and groups with these names can still
  be looked up and deleted.
- A display name is 1 to 100 characters of letters, marks, numbers, punctuation, symbols or spaces, and is not only
  spaces.

#### Uniqueness

Before a user is created or an email is changed, a search of the whole users base distinguished name checks that no
other entry has the same username or email. The search does not use the [users_filter](#users_filter), so disabled and
expired accounts count as taken. It is limited to entries which have the `person` or `posixAccount` object class or,
for the `activedirectory` implementation, are a user, so contacts and groups which have an email are ignored.

#### Group membership

Groups which use the `member` or `uniqueMember` attribute as the group member attribute must have at least one member.
This applies to the `groupOfNames` and `groupOfUniqueNames` object classes, and, when neither of those is in
[group_object_classes](#group_object_classes), to any other object class used with `member` or `uniqueMember` as the
`group_member` attribute, with the exception of the `activedirectory` implementation. This is decided from the
configuration and not from the directory schema.

To satisfy this, Authelia adds the distinguished name of the group itself as a placeholder member when it creates the
group. The placeholder is removed when the first real member is added, and it is put back when the last real member is
removed. The placeholder is never shown as a member of the group. Groups which use `posixGroup` with `memberUid`, and
groups in Active Directory, don't need and don't get a placeholder.

#### Listing users

When users are listed, Authelia searches for them using the [users_filter](#users_filter) with `{input}` replaced by
the wildcard `*`, in pages of 500 entries, and uses a single search of the [groups_filter](#groups_filter) for the groups
of all of the users where the filter is of a simple enough shape. Take the following into consideration:

- If the filter allows signing in with the email address, for example the default filters which contain
  `({mail_attribute}={input})`, an entry which has an email but not the username attribute will match, and an entry which
  can't be processed makes listing fail. Prefer a filter which requires the username attribute for these directories.
- A filter which uses `{input}` as the value of an extensible match, for example `(uid:caseIgnoreMatch:={input})`, will
  not list any users as the wildcard is treated as a literal value.
- A groups filter where a placeholder is used in a substring or extensible match, negated, or combined with another
  placeholder in an `&`, is not searched once. It is instead searched once for each user, which costs more requests on
  large directories. Nested group filters such as the Active Directory `1.2.840.113556.1.4.1941` rule list direct
  membership only.
- The matching of group members to users is performed case-insensitively by Authelia instead of using the matching
  rules of the directory server.

#### Active Directory

When creating a user the `activedirectory` implementation performs the following steps:

1. A search checks for an existing entry with the same username or email.
1. The user is added in a disabled state (`userAccountControl` of `514`) without a password.
1. The password is set using the `unicodePwd` attribute, which Active Directory only accepts over a protected
   connection, so use `ldaps://` or [start_tls](#start_tls).
1. The groups of the user are assigned.
1. The user is enabled by setting `userAccountControl` to `512`.

If the password, the groups or the enable step fail the user is deleted again. If that deletion also fails the
disabled entry is left behind, the error which is logged names it and the step which failed, and it must be removed
using the directory tools. Authelia can't list or delete the disabled entry, but it still counts as taken for the
uniqueness check, so creating a user with the same username or email is refused until it is removed.

The account the server binds with needs the following rights over the container where users are created: create user
objects, reset passwords, write the `userAccountControl` attribute, and delete user objects; it also needs to modify the
members of groups when managing group membership.

## Refresh Interval

It's recommended you either use the default [refresh interval](introduction.md#refresh_interval) or configure this to
a value low enough to refresh the user groups and status (deleted, disabled, etc) to adequately secure your environment.

## Important notes

Users must be uniquely identified by an attribute, this attribute must obviously contain a single value and be guaranteed
by the administrator to be unique. If multiple users have the same value, Authelia will simply fail authenticating the
user and display an error message in the logs.

In order to avoid such problems, we highly recommended you follow [RFC2307] by using `sAMAccountName` for Active
Directory and `uid` for other implementations as the attribute holding the unique identifier
for your users.

## See Also

- [LDAP Integration Guide](../../integration/ldap/introduction.md)

[username attribute]: #username
[TechNet wiki]: https://social.technet.microsoft.com/wiki/contents/articles/5392.active-directory-ldap-syntax-filters.aspx
[RFC2307]: https://datatracker.ietf.org/doc/html/rfc2307
[attribute defaults]: ../../integration/ldap
[placeholder]: ../../integration/ldap/introduction.md#users-filter-replacements
