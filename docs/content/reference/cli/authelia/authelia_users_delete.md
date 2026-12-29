---
title: "authelia users delete"
description: "Reference for the authelia users delete command."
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

## authelia users delete

Delete a user

### Synopsis

Delete a user.

The command asks for confirmation before deleting the user unless the --force flag is provided.

All of the sessions of the user are ended including their OpenID Connect 1.0 sessions, and all of their access tokens
and refresh tokens are revoked. The session configuration must be the same as the running Authelia instance. When the
sessions are stored in the memory of the running Authelia instance they're ended by it instead, once it determines the
user no longer exists.

When the file authentication backend is used, a running Authelia instance only sees the change when
authentication_backend.file.watch is true, otherwise the instance must be restarted.
The instance must also be restarted when authentication_backend.file.path is a symbolic link, as the watch only
observes changes made to the file at the configured path.


```
authelia users delete <username> [flags]
```

### Examples

```
authelia users delete <username>
authelia users delete <username> --force
```

### Options

```
      --force   delete the user without confirmation
  -h, --help    help for delete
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

