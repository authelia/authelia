---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Recovery Codes"
description: "A reference guide on the Authelia multi-factor reccovery codes."
summary: "This section contains reference documentation for Authelia."
date: 2024-03-14T06:00:14+11:00
draft: false
images: []
weight: 220
toc: true
aliases:
  - /r/recovery-codes
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

## Behavior

Recovery Codes are generated manually by the user i.e. opt-in and each generation generates 10 new codes which replace
the existing ones. Recovery Codes are 32 alphanumeric characters from an unambiguous alphabet (no `0/O/I/L/1/5` so
30 case-insensitive characters all up). This means the random codes can be represented as 32 * log2(30) or 157 bits of
input entropy. Generating codes causes the user to be notified via the normal event notification method configured.

Authelia normalizes these codes in the backend by converting them all to uppercase, and removing all padding characters
such as whitespace, hyphen, and underscore characters. The padding characters included in the codes are therefore solely
for the purpose of readability.

The codes are only displayed to any party at the time of the generation and there is no way to recover them once they
are generated as the value stored is derived from the HMAC-SHA256 signature as hex of the input after normalization
using a key specific to this use case after prefixing it with the username;
i.e `signature = hex(HMAC-SHA256(hmac_key_rc, username || CODE32)) `. This means the database leak can't produce any
usable codes. The user prefix prevents moving the codes between users and this is done intentionally.

Providing the code is correct and there are no errors (i.e. success path) when the user enters the code it is marked in
the database as used with a timestamp and remote IP. This allows the user to see the number of codes left and leaves the
information in an auditable state which is critical during a security incident review. Entering the code is possible
after they perform initial authentication and it elevates their authentication level to the two factor equivalent. If
the code is invalid this is recorded as a failed attempt in the database with `Recovery` recorded in the `auth_type`
column. Brute Force attempts at the recovery code endpoint are mitigated utilizing a handler-specific rate-limit
middleware. As per the other multi-factor authentication types this type is intentionally not handled by the regulation
feature even though the attempts are logged using the `authentication logs` table.

## Operator runbook

### Backup and restore

The HMAC pepper for recovery codes lives in the `encryption` table as `hmac_key_rc`, alongside `hmac_key_otc` and
`hmac_key_otp`. A standard storage backup carries it. As long as the master `storage.encryption_key` on the restored
deployment matches the backup, recovery code signatures continue to validate.

If the master encryption key changes (for example, restoring a backup into a new deployment with a different key), all
HMAC peppers in the `encryption` table fail to decrypt at startup. Recovery codes, one-time codes, and any other
HMAC-keyed feature stop validating until you either:

1. Restore the original `storage.encryption_key` and bring the deployment back up; OR
2. Run `authelia storage encryption change-key` to change the master key correctly through the supported flow.

### Pepper rotation

`authelia storage encryption rotate hmac rc` rotates the HMAC pepper for recovery codes. The rotation
truncates the `recovery_codes` table because the existing signatures cannot be regenerated without the plaintext
codes. All instances will need a restart and all users will need to regenerate their recovery codes from the Settings
page after rotation. Use this command sparingly and communicate to your users in advance.

### Manual administration

The CLI offers per-user administration:

```shell
authelia storage user recovery-codes status   <username>   # counts and timestamps
authelia storage user recovery-codes list     <username>   # row-level audit (no plaintext)
authelia storage user recovery-codes generate <username>   # forces regenerate; prints codes once
authelia storage user recovery-codes delete   <username>   # soft-revoke all
```

The `generate` subcommand is the supported way to rescue a user who has lost both their primary 2FA device and
their recovery codes: the operator runs it, captures the printed codes, and delivers them to the user through a
trusted channel.

## Metrics

When telemetry is enabled (`telemetry.metrics.enabled: true`) the recovery codes feature exposes the following
Prometheus series:

- `authelia_recovery_codes_generated_total` (counter): cumulative codes generated since process start.
- `authelia_recovery_codes_users_with_codes` (gauge): users with at least one unused code.
- `authelia_recovery_codes_users_low` (gauge): users with 1 or 2 unused codes.
- `authelia_recovery_codes_users_depleted` (gauge): users with zero unused codes but at least one consumed or revoked
  code (i.e. they had codes generated and used or replaced them all).

Recovery code sign-in attempts are also recorded under the existing `authelia_authn_second_factor` counter with the
`type="recovery"` label.
