---
title: "authelia users groups"
description: "Reference for the authelia users groups command."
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

## authelia users groups

Manage user groups

### Synopsis

Manage user groups.

This subcommand lists, adds and deletes groups in the configured authentication backend. Groups cannot be added or
deleted when the file authentication backend is used; they are listed from the groups of the users.


```
authelia users groups [flags]
```

### Examples

```
authelia users groups --help
```

### Options

```
  -h, --help   help for groups
```

### Options inherited from parent commands

```
  -c, --config strings                                   configuration files or directories to load, for more information run 'authelia -h authelia config' (default [configuration.yml])
      --config.filters strings                           list of filters to apply to all configuration files, for more information run 'authelia -h authelia filters'
      --config.filters.template.delimiter.left string    sets the left delimiter for the 'template' filter
      --config.filters.template.delimiter.right string   sets the right delimiter for the 'template' filter
      --config.filters.values strings                    file paths of values files (.yml, .yaml, .json, .toml) to utilize with configuration file filters; files are loaded in order with later files deep-merged on top, for more information run 'authelia -h authelia filters'
      --encryption-key string                            the storage encryption key to use
      --mysql.address string                             the MySQL server address (default "tcp://127.0.0.1:3306")
      --mysql.database string                            the MySQL database name (default "authelia")
      --mysql.password string                            the MySQL password
      --mysql.username string                            the MySQL username (default "authelia")
      --postgres.address string                          the PostgreSQL server address (default "tcp://127.0.0.1:5432")
      --postgres.database string                         the PostgreSQL database name (default "authelia")
      --postgres.password string                         the PostgreSQL password
      --postgres.schema string                           the PostgreSQL schema name (default "public")
      --postgres.username string                         the PostgreSQL username (default "authelia")
      --sqlite.path string                               the SQLite database path
```

### SEE ALSO

* [authelia users](authelia_users.md)	 - Manage users
* [authelia users groups add](authelia_users_groups_add.md)	 - Add a group
* [authelia users groups delete](authelia_users_groups_delete.md)	 - Delete a group
* [authelia users groups list](authelia_users_groups_list.md)	 - List all user groups

