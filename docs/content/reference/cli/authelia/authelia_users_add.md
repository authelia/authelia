---
title: "authelia users add"
description: "Reference for the authelia users add command."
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

## authelia users add

Add a user

### Synopsis

Add a user.

Without --file the user details are collected interactively. With --file the user is read as JSON from the given path,
or from stdin when the path is '-'. The JSON keys are case-sensitive and unknown keys are rejected. The -f shorthand
belongs to --file; it is not a shorthand for --format.

When the file authentication backend is used, a running Authelia instance only sees the new user when
authentication_backend.file.watch is true, otherwise the instance must be restarted.
The instance must also be restarted when authentication_backend.file.path is a symbolic link to a file in another
directory, as the watch only observes the directory which contains the configured path.


```
authelia users add [flags]
```

### Examples

```
authelia users add
authelia users add --file user.json
authelia users add --file - < user.json
```

### Options

```
  -f, --file string   path to a JSON file describing the user, use '-' for stdin
  -h, --help          help for add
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

