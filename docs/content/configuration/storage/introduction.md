---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Storage"
description: "An introduction to configuring the Authelia storage backend including the encryption key, available database providers, and shared configuration options."
summary: "Configuring the SQL Storage."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 107100
toc: true
aliases:
  - /docs/configuration/storage/
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

**Authelia** supports multiple storage backends. The backend is used to store user preferences, 2FA device handles and
secrets, authentication logs, etc...

The available storage backends are listed in the table of contents below.

## Configuration

{{< config-alert-example >}}

```yaml {title="configuration.yaml"}
storage:
  encryption_key: 'a_very_important_secret'
  local: {}
  mysql: {}
  postgres: {}
```

## Options

This section describes the individual configuration options.

### encryption_key

{{< confkey type="string" required="yes" secret="yes" >}}

The encryption key used to encrypt data in the database.

While the minimum length is 20 characters, it's **strongly recommended** this is a
[Random Alphanumeric String](../../reference/guides/generating-secure-values.md#generating-a-random-alphanumeric-string)
with 64 or more characters.

The key is used to perform application level column specific encryption and decryption of data on sensitive values
within the database.

See [security measures](../../overview/security/measures.md#protection-against-storage-exfiltration-and-manipulation)
for more information.

### postgres

See [PostgreSQL](postgres.md).

### local

See [SQLite](sqlite.md).

### mysql

See [MySQL](mysql.md).
