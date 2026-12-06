---
title: "authelia users"
description: "Reference for the authelia users command."
lead: ""
date: 2026-11-23T22:53:30+11:00
draft: false
images: []
weight: 905
toc: true
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

## authelia users

Manage users

### Synopsis

Manage users.

This subcommand interacts with the configured authentication backend (file or ldap) to list, view, add and delete
users and groups. It requires a configuration file to be explicitly provided with --config or X_AUTHELIA_CONFIG, and
it works whether or not user management is enabled in the administration configuration. The storage flags are also
accepted and override the storage configuration.

When the file authentication backend is used, changes made with these commands are only visible to a running Authelia
instance when authentication_backend.file.watch is true, otherwise the instance must be restarted.
The instance must also be restarted when authentication_backend.file.path is a symbolic link to a file in another
directory, as the watch only observes the directory which contains the configured path.


```
authelia users [flags]
```

### Examples

```
authelia users --help
```

### Options

```
      --encryption-key string      the storage encryption key to use
  -h, --help                       help for users
      --mysql.address string       the MySQL server address (default "tcp://127.0.0.1:3306")
      --mysql.database string      the MySQL database name (default "authelia")
      --mysql.password string      the MySQL password
      --mysql.username string      the MySQL username (default "authelia")
      --postgres.address string    the PostgreSQL server address (default "tcp://127.0.0.1:5432")
      --postgres.database string   the PostgreSQL database name (default "authelia")
      --postgres.password string   the PostgreSQL password
      --postgres.schema string     the PostgreSQL schema name (default "public")
      --postgres.username string   the PostgreSQL username (default "authelia")
      --sqlite.path string         the SQLite database path
```

### Options inherited from parent commands

```
  -c, --config strings                                   configuration files or directories to load, for more information run 'authelia -h authelia config' (default [configuration.yml])
      --config.filters strings                           list of filters to apply to all configuration files, for more information run 'authelia -h authelia filters'
      --config.filters.template.delimiter.left string    sets the left delimiter for the 'template' filter
      --config.filters.template.delimiter.right string   sets the right delimiter for the 'template' filter
      --config.filters.values strings                    file paths of values files (.yml, .yaml, .json, .toml) to utilize with configuration file filters; files are loaded in order with later files deep-merged on top, for more information run 'authelia -h authelia filters'
```

### SEE ALSO

* [authelia](authelia.md)	 - authelia untagged-unknown-dirty (master, unknown)
* [authelia users add](authelia_users_add.md)	 - Add a user
* [authelia users delete](authelia_users_delete.md)	 - Delete a user
* [authelia users get](authelia_users_get.md)	 - Get details for a user
* [authelia users groups](authelia_users_groups.md)	 - Manage user groups
* [authelia users list](authelia_users_list.md)	 - Get details for all users
* [authelia users schema](authelia_users_schema.md)	 - View user schema

