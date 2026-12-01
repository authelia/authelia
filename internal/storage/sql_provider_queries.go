// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

const (
	queryFmtSelectMigrations = `
		SELECT id, applied, version_before, version_after, application_version
		FROM %s;`

	queryFmtSelectLatestMigration = `
		SELECT id, applied, version_before, version_after, application_version
		FROM %s
		ORDER BY id DESC
		LIMIT 1;`

	queryFmtInsertMigration = `
		INSERT INTO %s (applied, version_before, version_after, application_version)
		VALUES (?, ?, ?, ?);`
)

const (
	queryMySQLSelectExistingTables = `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_type = 'BASE TABLE' AND table_schema = database();`

	queryPostgreSelectExistingTables = `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_type = 'BASE TABLE' AND table_schema = $1;`

	querySQLiteSelectExistingTables = `
		SELECT name
		FROM sqlite_master
		WHERE type = 'table';`
)

const (
	queryFmtSelectUserInfoByUsername = `
		SELECT
			second_factor_method,
		   (SELECT EXISTS (SELECT id FROM %s WHERE username = ?)) AS has_totp,
		   (SELECT EXISTS (SELECT id FROM %s WHERE username = ?)) AS has_webauthn,
		   (SELECT EXISTS (SELECT id FROM %s WHERE username = ?)) AS has_duo,
		   (SELECT EXISTS (SELECT id FROM %s WHERE username = ?)) AS has_mobile_app
		FROM %s
		WHERE username = ?;`

	queryFmtSelectPreferred2FAMethod = `
		SELECT second_factor_method
		FROM %s
		WHERE username = ?;`

	queryFmtUpsertPreferred2FAMethod = `
		REPLACE INTO %s (username, second_factor_method)
		VALUES (?, ?);`

	queryFmtDeleteUserPreferencesByUsername = `
		DELETE
		FROM %s
		WHERE username = ?;`

	queryFmtUpsertPreferred2FAMethodPostgreSQL = `
		INSERT INTO %s (username, second_factor_method)
		VALUES ($1, $2)
			ON CONFLICT (username)
			DO UPDATE SET second_factor_method = $2;`
)

const (
	queryFmtSelectIdentityVerification = `
		SELECT id, jti, iat, issued_ip, exp, username, action, consumed, consumed_ip, revoked, revoked_ip
		FROM %s
		WHERE jti = ?;`

	queryFmtInsertIdentityVerification = `
		INSERT INTO %s (jti, iat, issued_ip, exp, username, action)
		VALUES (?, ?, ?, ?, ?, ?);`

	queryFmtConsumeIdentityVerification = `
		UPDATE %s
		SET consumed = ?, consumed_ip = ?
		WHERE jti = ? AND consumed IS NULL AND consumed_ip IS NULL;`

	queryFmtRevokeIdentityVerification = `
		UPDATE %s
		SET revoked = ?, revoked_ip = ?
		WHERE jti = ? AND revoked IS NULL AND revoked_ip IS NULL;`

	queryFmtDeleteIdentityVerificationsByUsername = `
		DELETE FROM %s
		WHERE username = ? AND consumed IS NULL;`
)

const (
	queryFmtSelectOTCBySignatureAndUsername = `
		SELECT id, public_id, signature, issued, issued_ip, expires, username, intent, consumed, consumed_ip, revoked, revoked_ip, code
		FROM %s
		WHERE signature = ? AND username = ?;`

	queryFmtSelectOTCBySignature = `
		SELECT id, public_id, signature, issued, issued_ip, expires, username, intent, consumed, consumed_ip, revoked, revoked_ip, code
		FROM %s
		WHERE signature = ?;`

	queryFmtSelectOTCByID = `
		SELECT id, public_id, signature, issued, issued_ip, expires, username, intent, consumed, consumed_ip, revoked, revoked_ip, code
		FROM %s
		WHERE id = ?;`

	queryFmtSelectOTCByPublicID = `
		SELECT id, public_id, signature, issued, issued_ip, expires, username, intent, consumed, consumed_ip, revoked, revoked_ip, code
		FROM %s
		WHERE public_id = ?;`

	queryFmtInsertOTC = `
		INSERT INTO %s (public_id, signature, issued, issued_ip, expires, username, intent, code)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtConsumeOTC = `
		UPDATE %s
		SET consumed = ?, consumed_ip = ?
		WHERE signature = ? AND consumed IS NULL AND revoked IS NULL;`

	queryFmtRevokeOTC = `
		UPDATE %s
		SET revoked = ?, revoked_ip = ?
		WHERE public_id = ? AND consumed IS NULL AND revoked IS NULL;`

	queryFmtRevokeOTCByID = `
		UPDATE %s
		SET revoked = ?, revoked_ip = ?
		WHERE id = ? AND revoked IS NULL;`

	queryFmtSelectOTCEncryptedData = `
		SELECT id, signature, code
		FROM %s;`

	queryFmtUpdateOTCEncryptedData = `
		UPDATE %s
		SET code = ?
		WHERE id = ?;`
)

const (
	queryFmtSelectRecoveryCodeBySignatureAndUsername = `
		SELECT id, username, signature, created_at, consumed_at, consumed_ip, revoked_at, revoked_ip
		FROM %s
		WHERE signature = ? AND username = ?;`

	queryFmtSelectRecoveryCodesByUsername = `
		SELECT id, username, signature, created_at, consumed_at, consumed_ip, revoked_at, revoked_ip
		FROM %s
		WHERE username = ?
		ORDER BY created_at, id;`

	queryFmtInsertRecoveryCode = `
		INSERT INTO %s (username, signature, created_at)
		VALUES (?, ?, ?);`

	queryFmtConsumeRecoveryCode = `
		UPDATE %s
		SET consumed_at = ?, consumed_ip = ?
		WHERE id = ? AND consumed_at IS NULL AND revoked_at IS NULL;`

	queryFmtRevokeRecoveryCodesByUsername = `
		UPDATE %s
		SET revoked_at = ?, revoked_ip = ?
		WHERE username = ? AND consumed_at IS NULL AND revoked_at IS NULL;`

	queryFmtLockRecoveryCodesByUsername = `
		INSERT INTO %s (username)
		VALUES (?)
			ON DUPLICATE KEY UPDATE username = VALUES(username);`

	queryFmtLockRecoveryCodesByUsernameSQLite = `
		INSERT INTO %s (username)
		VALUES (?)
			ON CONFLICT (username)
			DO UPDATE SET username = excluded.username;`

	queryFmtLockRecoveryCodesByUsernamePostgreSQL = `
		INSERT INTO %s (username)
		VALUES ($1)
			ON CONFLICT (username)
			DO UPDATE SET username = EXCLUDED.username;`

	queryFmtCountUnusedRecoveryCodesByUsername = `
		SELECT COUNT(*)
		FROM %s
		WHERE username = ? AND consumed_at IS NULL AND revoked_at IS NULL;`

	queryFmtCountUsersWithRecoveryCodes = `
		SELECT COUNT(DISTINCT username)
		FROM %s
		WHERE consumed_at IS NULL AND revoked_at IS NULL;`

	queryFmtCountUsersWithLowRecoveryCodes = `
		SELECT COUNT(*)
		FROM (
			SELECT username, COUNT(*) AS unused
			FROM %s
			WHERE consumed_at IS NULL AND revoked_at IS NULL
			GROUP BY username
			HAVING COUNT(*) BETWEEN 1 AND 2
		) AS low_users;`

	queryFmtCountUsersWithDepletedRecoveryCodes = `
		SELECT COUNT(*)
		FROM (
			SELECT username
			FROM %s
			GROUP BY username
			HAVING SUM(CASE WHEN consumed_at IS NULL AND revoked_at IS NULL THEN 1 ELSE 0 END) = 0
				AND SUM(CASE WHEN consumed_at IS NOT NULL OR revoked_at IS NOT NULL THEN 1 ELSE 0 END) >= 1
		) AS depleted_users;`
)

const (
	queryFmtSelectTOTPConfiguration = `
		SELECT id, created_at, last_used_at, username, issuer, algorithm, digits, period, secret
		FROM %s
		WHERE username = ?;`

	queryFmtSelectTOTPConfigurations = `
		SELECT id, created_at, last_used_at, username, issuer, algorithm, digits, period, secret
		FROM %s
		LIMIT ?
		OFFSET ?;`

	queryFmtUpsertTOTPConfiguration = `
		REPLACE INTO %s (created_at, last_used_at, username, issuer, algorithm, digits, period, secret)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtUpsertTOTPConfigurationPostgreSQL = `
		INSERT INTO %s (created_at, last_used_at, username, issuer, algorithm, digits, period, secret)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (username)
			DO UPDATE SET created_at = $1, last_used_at = $2, issuer = $4, algorithm = $5, digits = $6, period = $7, secret = $8;`

	queryFmtUpdateTOTPConfigRecordSignIn = `
		UPDATE %s
		SET last_used_at = ?
		WHERE id = ?;`

	queryFmtUpdateTOTPConfigRecordSignInByUsername = `
		UPDATE %s
		SET last_used_at = ?
		WHERE username = ?;`

	queryFmtDeleteTOTPConfiguration = `
		DELETE FROM %s
		WHERE username = ?;`

	queryFmtSelectTOTPConfigurationsEncryptedData = `
		SELECT id, username, secret
		FROM %s;`

	queryFmtUpdateTOTPConfigurationEncryptedData = `
		UPDATE %s
		SET secret = ?
		WHERE id = ?;`
)

const (
	queryFmtInsertTOTPHistory = `
		INSERT INTO %s (username, step)
		VALUES (?, ?);`

	queryFmtSelectTOTPHistory = `
		SELECT COUNT(id)
		FROM %s
		WHERE username = ? AND step = ?;`
)

//nolint:gosec // The following queries are not hard coded credentials.
const (
	queryFmtSelectWebAuthnCredentials = `
		SELECT id, created_at, last_used_at, rpid, username, description, kid, aaguid, attestation_type, attestation_format, attachment, transport, sign_count, clone_warning, legacy, discoverable, present, verified, backup_eligible, backup_state, public_key, attestation
		FROM %s
		LIMIT ?
		OFFSET ?;`

	queryFmtSelectWebAuthnCredentialsByUsername = `
		SELECT id, created_at, last_used_at, rpid, username, description, kid, aaguid, attestation_type, attestation_format, attachment, transport, sign_count, clone_warning, legacy, discoverable, present, verified, backup_eligible, backup_state, public_key, attestation
		FROM %s
		WHERE username = ? AND (? = FALSE OR discoverable = TRUE);`

	queryFmtSelectWebAuthnCredentialsByRPIDByUsername = `
		SELECT id, created_at, last_used_at, rpid, username, description, kid, aaguid, attestation_type, attestation_format, attachment, transport, sign_count, clone_warning, legacy, discoverable, present, verified, backup_eligible, backup_state, public_key, attestation
		FROM %s
		WHERE rpid = ? AND username = ? AND (? = FALSE OR discoverable = TRUE);`

	queryFmtSelectWebAuthnCredentialByID = `
		SELECT id, created_at, last_used_at, rpid, username, description, kid, aaguid, attestation_type, attestation_format, attachment, transport, sign_count, clone_warning, legacy, discoverable, present, verified, backup_eligible, backup_state, public_key, attestation
		FROM %s
		WHERE id = ?;`

	queryFmtUpdateUpdateWebAuthnCredentialDescriptionByUsernameAndID = `
		UPDATE %s
		SET description = ?
		WHERE username = ? AND id = ?;`

	queryFmtUpdateWebAuthnCredentialRecordSignIn = `
		UPDATE %s
		SET
			rpid = ?, last_used_at = ?, attestation_type = ?, sign_count = ?, discoverable = ?, present = ?, verified = ?, backup_eligible = ?, backup_state = ?,
			public_key = ?, attestation = ?,
			clone_warning = CASE clone_warning WHEN TRUE THEN TRUE ELSE ? END
		WHERE id = ?;`

	queryFmtInsertWebAuthnCredential = `
		INSERT INTO %s (created_at, last_used_at, rpid, username, description, kid, aaguid, attestation_type, attestation_format, attachment, transport, sign_count, clone_warning, legacy, discoverable, present, verified, backup_eligible, backup_state, public_key, attestation)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtDeleteWebAuthnCredential = `
		DELETE FROM %s
		WHERE kid = ?;`

	queryFmtDeleteWebAuthnCredentialByUsername = `
		DELETE FROM %s
		WHERE username = ?;`

	queryFmtDeleteWebAuthnCredentialByUsernameAndDescription = `
		DELETE FROM %s
		WHERE username = ? AND description = ?;`

	queryFmtSelectWebAuthnCredentialsEncryptedData = `
		SELECT id, rpid, kid, public_key, attestation
		FROM %s;`

	queryFmtUpdateWebAuthnCredentialsEncryptedData = `
		UPDATE %s
		SET public_key = ?, attestation = ?
		WHERE id = ?;`
)

const (
	queryFmtInsertWebAuthnUser = `
		INSERT INTO %s (rpid, username, userid)
		VALUES (?, ?, ?);`

	queryFmtSelectWebAuthnUser = `
		SELECT id, rpid, username, userid
		FROM %s
		WHERE rpid = ? AND username = ?;`

	queryFmtSelectWebAuthnUserByUserID = `
		SELECT id, rpid, username, userid
		FROM %s
		WHERE rpid = ? AND userid = ?;`

	queryFmtDeleteWebAuthnUsersByUsername = `
		DELETE
		FROM %s
		WHERE username = ?;`
)

const (
	queryFmtSelectExternalIdentityLinkBySubject = `
		SELECT id, created_at, last_used_at, type, provider, issuer, subject, username, remote_username, email, signature
		FROM %s
		WHERE type = ? AND issuer = ? AND subject = ?;`

	queryFmtSelectExternalIdentityLinksByUsername = `
		SELECT id, created_at, last_used_at, type, provider, issuer, subject, username, remote_username, email, signature
		FROM %s
		WHERE username = ?
		ORDER BY created_at, id;`

	queryFmtSelectExternalIdentityLinkByID = `
		SELECT id, created_at, last_used_at, type, provider, issuer, subject, username, remote_username, email, signature
		FROM %s
		WHERE id = ?;`

	queryFmtSelectExternalIdentityLinks = `
		SELECT id, created_at, last_used_at, type, provider, issuer, subject, username, remote_username, email, signature
		FROM %s;`

	queryFmtInsertExternalIdentityLink = `
		INSERT INTO %s (created_at, last_used_at, type, provider, issuer, subject, username, remote_username, email, signature)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtUpdateExternalIdentityLinkSignature = `
		UPDATE %s
		SET signature = ?
		WHERE id = ?;`

	queryFmtDeleteExternalIdentityLinkByID = `
		DELETE FROM %s
		WHERE id = ?;`

	queryFmtUpdateExternalIdentityLinkSignIn = `
		UPDATE %s
		SET last_used_at = ?
		WHERE id = ?;`

	queryFmtDeleteExternalIdentityLinkByUsernameAndID = `
		DELETE FROM %s
		WHERE username = ? AND id = ?;`
)

const (
	queryFmtUpsertDuoDevice = `
		REPLACE INTO %s (username, device, method)
		VALUES (?, ?, ?);`

	queryFmtUpsertDuoDevicePostgreSQL = `
		INSERT INTO %s (username, device, method)
		VALUES ($1, $2, $3)
			ON CONFLICT (username)
			DO UPDATE SET device = $2, method = $3;`

	queryFmtDeleteDuoDevice = `
		DELETE
		FROM %s
		WHERE username = ?;`

	queryFmtSelectDuoDevice = `
		SELECT id, username, device, method
		FROM %s
		WHERE username = ?
		ORDER BY id;`
)

const (
	queryFmtInsertAuthenticationLogEntry = `
		INSERT INTO %s (time, successful, banned, username, auth_type, remote_ip, request_uri, request_method)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtSelectAuthenticationLogsRegulationRecordsByUsername = `
		SELECT time, successful
		FROM %s
		WHERE time > ? AND username = ? AND auth_type = '1FA' AND banned = ?
		ORDER BY time DESC
		LIMIT ?;`

	queryFmtSelectAuthenticationLogsRegulationRecordsByRemoteIP = `
		SELECT time, successful
		FROM %s
		WHERE time > ? AND remote_ip = ? AND auth_type = '1FA' AND banned = ?
		ORDER BY time DESC
		LIMIT ?;`
)

const (
	queryFmtInsertBannedUser = `
		INSERT INTO %s (expires, username, source, reason)
		VALUES (?, ?, ?, ?);`

	queryFmtSelectBannedUser = `
		SELECT id, time, expires, expired, revoked, username, source, reason
		FROM %s
		WHERE username = ? AND revoked = FALSE AND (expires IS NULL OR expires > ?) AND expired IS NULL
		ORDER BY time DESC;`

	queryFmtSelectBannedUserByID = `
		SELECT id, time, expires, expired, revoked, username, source, reason
		FROM %s
		WHERE id = ?;`

	queryFmtSelectBannedUsers = `
		SELECT id, time, expires, expired, revoked, username, source, reason
		FROM %s
		WHERE revoked = ? AND (expires IS NULL OR expires > ?) AND expired IS NULL
		LIMIT ?
		OFFSET ?;`

	queryFmtSelectBannedUserLastExpires = `
		SELECT expires, expired, revoked
		FROM %s
		WHERE username = ?
		ORDER BY time DESC
		LIMIT 1;`
)

const (
	queryFmtInsertBannedIP = `
		INSERT INTO %s (expires, ip, source, reason)
		VALUES (?, ?, ?, ?);`

	queryFmtSelectBannedIP = `
		SELECT id, time, expires, expired, revoked, ip, source, reason
		FROM %s
		WHERE ip = ? AND revoked = ? AND (expires IS NULL OR expires > ?) AND expired IS NULL
		ORDER BY time DESC;`

	queryFmtSelectBannedIPByID = `
		SELECT id, time, expires, expired, revoked, ip, source, reason
		FROM %s
		WHERE id = ?;`

	queryFmtSelectBannedIPs = `
		SELECT id, time, expires, expired, revoked, ip, source, reason
		FROM %s
		WHERE revoked = FALSE AND (expires IS NULL OR expires > ?)
		LIMIT ?
		OFFSET ?;`

	queryFmtSelectBannedIPLastExpires = `
		SELECT expires, expired, revoked
		FROM %s
		WHERE ip = ?
		ORDER BY time DESC
		LIMIT 1;`
)

const (
	queryFmtRevokeBannedEntry = `
		UPDATE %s
		SET expired = ?, revoked = TRUE
		WHERE id = ?;`
)

const (
	queryFmtUpsertSession = `
		INSERT INTO %s (issuer, signature, public_id, username, expiration, data)
		VALUES (?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
			public_id = IF(signature = VALUES(signature) AND LENGTH(data) > 0, VALUES(public_id), public_id),
			username = IF(signature = VALUES(signature) AND LENGTH(data) > 0, VALUES(username), username),
			expiration = IF(signature = VALUES(signature) AND LENGTH(data) > 0, VALUES(expiration), expiration),
			data = IF(signature = VALUES(signature) AND LENGTH(data) > 0, VALUES(data), data);`

	queryFmtUpsertSessionSQLite = `
		INSERT INTO %[1]s (issuer, signature, public_id, username, expiration, data)
		VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (issuer, signature)
			DO UPDATE SET public_id = excluded.public_id, username = excluded.username, expiration = excluded.expiration, data = excluded.data
			WHERE LENGTH(%[1]s.data) > 0;`

	queryFmtUpsertSessionPostgreSQL = `
		INSERT INTO %[1]s (issuer, signature, public_id, username, expiration, data)
		VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (issuer, signature)
			DO UPDATE SET public_id = $3, username = $4, expiration = $5, data = $6
			WHERE LENGTH(%[1]s.data) > 0;`

	queryFmtSelectSession = `
		SELECT signature, expiration, data
		FROM %s
		WHERE issuer = ? AND signature = ? AND expiration > ? AND LENGTH(data) > 0;`

	queryFmtSelectSessionByPublicID = `
		SELECT signature, data
		FROM %s
		WHERE issuer = ? AND public_id = ? AND expiration > ? AND LENGTH(data) > 0;`

	queryFmtSelectSessionLive = `
		SELECT COUNT(*)
		FROM %s
		WHERE issuer = ? AND signature = ? AND LENGTH(data) > 0;`

	queryFmtSelectSessionSignatureByPublicID = `
		SELECT signature
		FROM %s
		WHERE issuer = ? AND public_id = ?;`

	queryFmtSelectSessionSignaturesByUsername = `
		SELECT signature
		FROM %s
		WHERE issuer = ? AND username = ? AND expiration > ? AND LENGTH(data) > 0;`

	queryFmtUpdateSessionData = `
		UPDATE %s
		SET expiration = ?, data = ?
		WHERE issuer = ? AND signature = ? AND LENGTH(data) > 0;`

	queryFmtUpdateSessionDataIfUnchanged = `
		UPDATE %s
		SET expiration = ?, data = ?
		WHERE issuer = ? AND signature = ? AND data = ? AND LENGTH(data) > 0;`

	queryFmtUpdateSessionExpiration = `
		UPDATE %s
		SET expiration = ?
		WHERE issuer = ? AND signature = ? AND expiration > ? AND expiration < ? AND LENGTH(data) > 0;`

	queryFmtUpdateSessionSignature = `
		UPDATE %s
		SET signature = ?, expiration = ?, data = ?
		WHERE issuer = ? AND signature = ? AND LENGTH(data) > 0;`

	queryFmtUpdateSessionDestroyed = `
		UPDATE %s
		SET username = '', data = ?
		WHERE issuer = ? AND signature = ?;`

	queryFmtDeleteSessionExpired = `
		DELETE FROM %s
		WHERE expiration <= ?;`
)

const (
	queryFmtUpsertCachedData = `
		REPLACE INTO %s (name, updated_at, encrypted, value)
		VALUES (?, ?, ?, ?);`

	queryFmtUpsertCachedDataPostgreSQL = `
		INSERT INTO %s (name, updated_at, encrypted, value)
		VALUES ($1, $2, $3, $4)
			ON CONFLICT (name)
			DO UPDATE SET updated_at = $2, encrypted = $3, value = $4;`

	queryFmtSelectCachedData = `
		SELECT id, created_at, updated_at, name, encrypted, value
		FROM %s
		WHERE name = ?;`

	queryFmtDeleteCachedData = `
		DELETE FROM %s
		WHERE name = ?;`

	queryFmtSelectCachedDataValueEncrypted = `
		SELECT id, name, value
		FROM %s
		WHERE encrypted = ?;`

	queryFmtUpdateCachedDataEncryptedData = `
		UPDATE %s
		SET value = ?
		WHERE id = ?;`
)

//nolint:gosec // The following queries are not hard coded credentials.
const (
	queryFmtUpsertNewUserMetadata = `
	INSERT INTO %s (username, user_created_at)
	VALUES (?, ?)
		ON DUPLICATE KEY UPDATE user_created_at = VALUES(user_created_at), last_logged_in = NULL, last_password_change = NULL;`

	queryFmtUpsertNewUserMetadataSQLite = `
	INSERT INTO %s (username, user_created_at)
	VALUES (?, ?)
		ON CONFLICT (username)
		DO UPDATE SET user_created_at = excluded.user_created_at, last_logged_in = NULL, last_password_change = NULL;`

	queryFmtUpsertNewUserMetadataPostgreSQL = `
	INSERT INTO %s (username, user_created_at)
	VALUES ($1, $2)
		ON CONFLICT (username)
		DO UPDATE SET user_created_at = $2, last_logged_in = NULL, last_password_change = NULL;`

	queryFmtSelectUserByUsername = `
	SELECT username, last_logged_in, last_password_change, user_created_at
	FROM %s
	WHERE username = ?;`

	queryFmtSelectUserInfoAndMetadata = `
	SELECT
		usernames.username AS username,
		COALESCE(preferences.second_factor_method, '') AS second_factor_method,
		metadata.last_logged_in AS last_logged_in,
		metadata.last_password_change AS last_password_change,
		metadata.user_created_at AS user_created_at,
		EXISTS (SELECT id FROM %[3]s WHERE username = usernames.username) AS has_totp,
		EXISTS (SELECT id FROM %[4]s WHERE username = usernames.username) AS has_webauthn,
		EXISTS (SELECT id FROM %[5]s WHERE username = usernames.username) AS has_duo
	FROM (
		SELECT username FROM %[1]s
		UNION
		SELECT username FROM %[2]s
		UNION
		SELECT username FROM %[3]s
		UNION
		SELECT username FROM %[4]s
		UNION
		SELECT username FROM %[5]s
	) usernames
	LEFT JOIN %[1]s metadata ON metadata.username = usernames.username
	LEFT JOIN %[2]s preferences ON preferences.username = usernames.username`

	queryFmtSelectAllUserInfoAndMetadata = queryFmtSelectUserInfoAndMetadata + `
	ORDER BY usernames.username;`

	queryFmtSelectUserInfoAndMetadataByUsername = queryFmtSelectUserInfoAndMetadata + `
	WHERE usernames.username = ?;`

	queryFmtUpsertUserMetadataSignInByUsername = `
	INSERT INTO %s (username, last_logged_in)
	VALUES (?, ?)
		ON DUPLICATE KEY UPDATE last_logged_in = VALUES(last_logged_in);`

	queryFmtUpsertUserMetadataSignInByUsernameSQLite = `
	INSERT INTO %s (username, last_logged_in)
	VALUES (?, ?)
		ON CONFLICT (username)
		DO UPDATE SET last_logged_in = excluded.last_logged_in;`

	queryFmtUpsertUserMetadataSignInByUsernamePostgreSQL = `
	INSERT INTO %s (username, last_logged_in)
	VALUES ($1, $2)
		ON CONFLICT (username)
		DO UPDATE SET last_logged_in = $2;`

	queryFmtDeleteUserMetadataByUsername = `
	DELETE FROM %s
	WHERE username = ?;`

	queryFmtUpsertUserMetadataPasswordChangedByUsername = `
	INSERT INTO %s (username, last_password_change)
	VALUES (?, ?)
		ON DUPLICATE KEY UPDATE last_password_change = VALUES(last_password_change);`

	queryFmtUpsertUserMetadataPasswordChangedByUsernameSQLite = `
	INSERT INTO %s (username, last_password_change)
	VALUES (?, ?)
		ON CONFLICT (username)
		DO UPDATE SET last_password_change = excluded.last_password_change;`

	queryFmtUpsertUserMetadataPasswordChangedByUsernamePostgreSQL = `
	INSERT INTO %s (username, last_password_change)
	VALUES ($1, $2)
		ON CONFLICT (username)
		DO UPDATE SET last_password_change = $2;`
)

const (
	queryFmtSelectEncryptionValue = `
		SELECT (value)
        FROM %s
        WHERE name = ?`

	queryFmtInsertEncryptionValue = `
		INSERT INTO %s (name, value)
		VALUES (?, ?);`

	queryFmtUpsertEncryptionValue = `
		REPLACE INTO %s (name, value)
		VALUES (?, ?);`

	queryFmtUpsertEncryptionValuePostgreSQL = `
		INSERT INTO %s (name, value)
		VALUES ($1, $2)
			ON CONFLICT (name)
			DO UPDATE SET value = $2;`

	queryFmtSelectEncryptionEncryptedData = `
		SELECT id, name, value
		FROM %s;`

	queryFmtUpdateEncryptionEncryptedData = `
		UPDATE %s
		SET value = ?
		WHERE id = ?;`
)

const (
	queryFmtSelectOAuth2ConsentPreConfigurations = `
		SELECT id, client_id, subject, created_at, expires_at, revoked, scopes, audience, resource, requested_claims, signature_claims, granted_claims
		FROM %s
		WHERE client_id = ? AND subject = ? AND
			  revoked = FALSE AND (expires_at IS NULL OR expires_at >= ?);`

	queryFmtRevokeOAuth2ConsentPreConfigurationsByUsername = `
		UPDATE %s
		SET revoked = TRUE
		WHERE revoked = FALSE AND subject IN (SELECT identifier FROM %s WHERE username = ?);`

	queryFmtInsertOAuth2ConsentPreConfiguration = `
		INSERT INTO %s (client_id, subject, created_at, expires_at, revoked, scopes, audience, resource, requested_claims, signature_claims, granted_claims)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtInsertOAuth2ConsentPreConfigurationPostgreSQL = `
		INSERT INTO %s (client_id, subject, created_at, expires_at, revoked, scopes, audience, resource, requested_claims, signature_claims, granted_claims)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id;`

	queryFmtSelectOAuth2ConsentSessionByChallengeID = `
		SELECT id, challenge_id, client_id, subject, binding, authorized, granted, requested_at, expires_at, responded_at,
		form_data, requested_scopes, granted_scopes, requested_audience, granted_audience, requested_resource, granted_resource, granted_claims, preconfiguration
		FROM %s
		WHERE challenge_id = ?;`

	queryFmtExpireOAuth2ConsentSessionsByUsername = `
		UPDATE %s
		SET expires_at = ?
		WHERE expires_at > ? AND subject IN (SELECT identifier FROM %s WHERE username = ?);`

	queryFmtInsertOAuth2ConsentSession = `
		INSERT INTO %s (challenge_id, client_id, subject, binding, authorized, granted, requested_at, expires_at, responded_at,
		form_data, requested_scopes, granted_scopes, requested_audience, granted_audience, requested_resource, granted_resource, granted_claims, preconfiguration)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtUpdateOAuth2ConsentSessionResponseByID = `
		UPDATE %s
		SET
			subject = ?,
			responded_at = ?,
			authorized = ?,
			granted_scopes = ?,
			granted_audience = ?,
			granted_resource = ?,
			granted_claims = ?,
			preconfiguration = ?
		WHERE id = ? AND responded_at IS NULL;`

	queryFmtUpdateOAuth2ConsentSessionResponseByChallengeID = `
		UPDATE %s
		SET
			subject = ?,
			responded_at = ?,
			authorized = ?,
			granted_scopes = ?,
			granted_audience = ?,
			granted_resource = ?,
			granted_claims = ?,
			preconfiguration = ?
		WHERE challenge_id = ? AND responded_at IS NULL;`

	queryFmtUpdateOAuth2ConsentSessionSubjectClear = `
		UPDATE %s
		SET subject = NULL
		WHERE challenge_id = ? AND subject = ? AND responded_at IS NULL AND granted = FALSE;`

	queryFmtUpdateOAuth2ConsentSessionGranted = `
		UPDATE %s
		SET granted = TRUE
		WHERE id = ? AND responded_at IS NOT NULL AND granted = FALSE;`

	queryFmtUpdateOAuth2ConsentSessionBinding = `
		UPDATE %s
		SET binding = ?
		WHERE id = ? AND binding = '' AND responded_at IS NULL;`

	// Queries for cleaning stale OAuth 2.0 consent sessions. A session is stale once it has expired and the user has
	// responded to it: the response is what makes it finished, and the expiry is what makes it safe to remove. Rows
	// which have never been responded to are left alone as a flow may still be in progress against them. The expiry is
	// only the deadline for the consent decision, so rows which an access token or refresh token that may still be valid
	// references are left alone too, otherwise the cascade would remove it. The expiry of a token is only stored in its
	// encrypted session data, so a token is treated as valid while it is active, has not been revoked, and was issued
	// after the given time.
	queryFmtCountStaleOAuth2ConsentSessions = `
		SELECT COUNT(*)
		FROM %[1]s
		WHERE expires_at IS NOT NULL AND expires_at < ? AND responded_at IS NOT NULL AND responded_at < ?
			AND NOT EXISTS (
				SELECT 1
				FROM %[2]s
				WHERE %[2]s.challenge_id = %[1]s.challenge_id AND %[2]s.active = TRUE AND %[2]s.revoked = FALSE
					AND %[2]s.requested_at > ?
			)
			AND NOT EXISTS (
				SELECT 1
				FROM %[3]s
				WHERE %[3]s.challenge_id = %[1]s.challenge_id AND %[3]s.active = TRUE AND %[3]s.revoked = FALSE
					AND %[3]s.requested_at > ?
			);`

	queryFmtDeleteStaleOAuth2ConsentSessions = `
		DELETE FROM %[1]s
		WHERE expires_at IS NOT NULL AND expires_at < ? AND responded_at IS NOT NULL AND responded_at < ?
			AND NOT EXISTS (
				SELECT 1
				FROM %[2]s
				WHERE %[2]s.challenge_id = %[1]s.challenge_id AND %[2]s.active = TRUE AND %[2]s.revoked = FALSE
					AND %[2]s.requested_at > ?
			)
			AND NOT EXISTS (
				SELECT 1
				FROM %[3]s
				WHERE %[3]s.challenge_id = %[1]s.challenge_id AND %[3]s.active = TRUE AND %[3]s.revoked = FALSE
					AND %[3]s.requested_at > ?
			);`

	queryFmtSelectOAuth2Session = `
		SELECT id, challenge_id, request_id, client_id, signature, subject, requested_at,
		requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data
		FROM %s
		WHERE signature = ? AND revoked = FALSE;`

	queryFmtSelectOAuth2SessionIncludingRevoked = `
		SELECT id, challenge_id, request_id, client_id, signature, subject, requested_at,
		requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data
		FROM %s
		WHERE signature = ?;`

	queryFmtInsertOAuth2Session = `
		INSERT INTO %s (challenge_id, request_id, client_id, signature, subject, requested_at,
		requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	//nolint:gosec // Not a Credential.
	queryFmtInsertOAuth2RefreshTokenSession = `
		INSERT INTO %s (challenge_id, request_id, client_id, signature, subject, requested_at,
		requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data, access_signature)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtSelectOAuth2RefreshTokenSessionAccessSignature = `
		SELECT access_signature
		FROM %s
		WHERE signature = ?;`

	queryFmtRevokeOAuth2Session = `
		UPDATE %s
		SET revoked = TRUE
		WHERE signature = ? AND revoked = FALSE;`

	queryFmtRevokeOAuth2SessionByRequestID = `
		UPDATE %s
		SET revoked = TRUE
		WHERE request_id = ? AND revoked = FALSE;`

	queryFmtRevokeOAuth2SessionsByUsername = `
		UPDATE %s
		SET active = FALSE, revoked = TRUE
		WHERE (active = TRUE OR revoked = FALSE) AND subject IN (SELECT identifier FROM %s WHERE username = ?);`

	queryFmtDeactivateOAuth2Session = `
		UPDATE %s
		SET active = FALSE
		WHERE signature = ? AND active = TRUE;`

	queryFmtDeactivateOAuth2SessionByRequestID = `
		UPDATE %s
		SET active = FALSE
		WHERE request_id = ? AND active = TRUE;`

	queryFmtSelectOAuth2DeviceCodeSession = `
		SELECT id, challenge_id, request_id, client_id, signature, user_code_signature, status, subject,
		requested_at, checked_at, requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data
		FROM %s
		WHERE signature = ? AND revoked = FALSE;`

	queryFmtSelectOAuth2DeviceCodeSessionByUserCode = `
		SELECT id, challenge_id, request_id, client_id, signature, user_code_signature, status, subject,
		requested_at, checked_at, requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data
		FROM %s
		WHERE user_code_signature = ? AND revoked = FALSE;`

	queryFmtSelectOAuth2DeviceCodeSessionByChallengeID = `
		SELECT id, challenge_id, request_id, client_id, signature, user_code_signature, status, subject,
		requested_at, checked_at, requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data
		FROM %s
		WHERE challenge_id = ? AND revoked = FALSE;`

	queryFmtInsertOAuth2DeviceCodeSession = `
		INSERT INTO %s (challenge_id, request_id, client_id, signature, user_code_signature, status, subject,
		requested_at, checked_at, requested_scopes, granted_scopes, requested_audience, granted_audience,
		requested_resource, granted_resource,
		active, revoked, form_data, session_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtUpdateOAuth2DeviceCodeSession = `
		UPDATE %s
		SET
			challenge_id = ?,
			request_id = ?,
			client_id = ?,
			status = ?,
			subject = ?,
			requested_at = ?,
			checked_at = ?,
			requested_scopes = ?,
			requested_audience = ?,
			requested_resource = ?,
			granted_scopes = ?,
			granted_audience = ?,
			granted_resource = ?,
			active = ?,
			revoked = ?,
			form_data = ?,
			session_data = ?
		WHERE signature = ? AND revoked = FALSE;`

	queryFmtUpdateOAuth2DeviceCodeSessionData = `
		UPDATE %s
		SET
			challenge_id = ?,
			client_id = ?,
			status = ?,
			subject = ?,
			requested_scopes = ?,
			requested_audience = ?,
			requested_resource = ?,
			granted_scopes = ?,
			granted_audience = ?,
			granted_resource = ?,
			form_data = ?,
			session_data = ?
		WHERE signature = ?;`

	queryFmtUpdateOAuth2DeviceCodeSessionPolling = `
		UPDATE %s
		SET checked_at = ?
		WHERE signature = ? AND revoked = FALSE;`

	queryFmtDecideOAuth2DeviceCodeSession = `
		UPDATE %s
		SET
			challenge_id = ?,
			client_id = ?,
			status = ?,
			subject = ?,
			requested_scopes = ?,
			requested_audience = ?,
			requested_resource = ?,
			granted_scopes = ?,
			granted_audience = ?,
			granted_resource = ?,
			form_data = ?,
			session_data = ?
		WHERE signature = ? AND status = ? AND challenge_id = ? AND active = TRUE AND revoked = FALSE;`

	queryFmtClaimOAuth2DeviceCodeSession = `
		UPDATE %s
		SET
			challenge_id = ?,
			status = ?,
			active = ?
		WHERE signature = ? AND status = ? AND challenge_id IS NULL AND active = TRUE AND revoked = FALSE;`

	queryFmtDenyOAuth2DeviceCodeSession = `
		UPDATE %s
		SET status = ?
		WHERE signature = ? AND status = ? AND challenge_id = ? AND active = TRUE AND revoked = FALSE;`

	queryFmtSelectOAuth2PARContext = `
		SELECT id, signature, request_id, client_id, requested_at, scopes, audience, resource,
		handled_response_types, response_mode, response_mode_default, revoked,
		form_data, session_data
		FROM %s
		WHERE signature = ?;`

	queryFmtInsertOAuth2PARContext = `
		INSERT INTO %s (signature, request_id, client_id, requested_at, scopes, audience, resource,
		handled_response_types, response_mode, response_mode_default, revoked,
		form_data, session_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtUpdateOAuth2PARContext = `
	UPDATE %s
	SET signature = ?, request_id = ?, client_id = ?, requested_at = ?, scopes = ?, audience = ?, resource = ?,
	    handled_response_types = ?, response_mode = ?, response_mode_default = ?, revoked = ?,
	    form_data = ?, session_data = ?
	WHERE id = ?;`

	queryFmtSelectOAuth2BlacklistedJTI = `
		SELECT id, client_id, signature, expires_at
		FROM %s
		WHERE client_id = ? AND signature = ?;`

	queryFmtInsertOAuth2BlacklistedJTI = `
		INSERT INTO %s (client_id, signature, expires_at)
		VALUES (?, ?, ?)
			ON DUPLICATE KEY UPDATE
			expires_at = IF(expires_at <= ?, VALUES(expires_at), expires_at);`

	queryFmtInsertOAuth2BlacklistedJTISQLite = `
		INSERT INTO %[1]s (client_id, signature, expires_at)
		VALUES (?, ?, ?)
			ON CONFLICT (client_id, signature)
			DO UPDATE SET expires_at = excluded.expires_at
			WHERE julianday(%[1]s.expires_at) <= julianday(?);`

	queryFmtInsertOAuth2BlacklistedJTIPostgreSQL = `
		INSERT INTO %[1]s (client_id, signature, expires_at)
		VALUES ($1, $2, $3)
			ON CONFLICT (client_id, signature)
			DO UPDATE SET expires_at = $3
			WHERE %[1]s.expires_at <= $4;`

	queryFmtInsertOAuth2RequestReplay = `
		INSERT INTO %s (type, client_id, signature, expires_at)
		VALUES (?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
			expires_at = IF(expires_at <= ?, VALUES(expires_at), expires_at);`

	queryFmtInsertOAuth2RequestReplaySQLite = `
		INSERT INTO %[1]s (type, client_id, signature, expires_at)
		VALUES (?, ?, ?, ?)
			ON CONFLICT (type, client_id, signature)
			DO UPDATE SET expires_at = excluded.expires_at
			WHERE julianday(%[1]s.expires_at) <= julianday(?);`

	queryFmtInsertOAuth2RequestReplayPostgreSQL = `
		INSERT INTO %[1]s (type, client_id, signature, expires_at)
		VALUES ($1, $2, $3, $4)
			ON CONFLICT (type, client_id, signature)
			DO UPDATE SET expires_at = $4
			WHERE %[1]s.expires_at <= $5;`

	//nolint:gosec // Not a Credential.
	queryFmtUpdateOAuth2RefreshTokenSessionRequest = `
		UPDATE %s
		SET
			requested_scopes = ?,
			granted_scopes = ?,
			requested_audience = ?,
			granted_audience = ?,
			requested_resource = ?,
			granted_resource = ?,
			form_data = ?,
			session_data = ?
		WHERE signature = ?;`

	queryFmtSelectOAuth2SessionEncryptedData = `
		SELECT id, signature, session_data
		FROM %s;`

	queryFmtUpdateOAuth2ConsentSessionEncryptedData = `
		UPDATE %s
		SET session_data = ?
		WHERE id = ?;`
)

const (
	queryFmtInsertUserOpaqueIdentifier = `
		INSERT INTO %s (service, sector_id, username, identifier)
		VALUES(?, ?, ?, ?);`

	queryFmtSelectUserOpaqueIdentifier = `
		SELECT id, service, sector_id, username, identifier
		FROM %s
		WHERE identifier = ?;`

	queryFmtSelectUserOpaqueIdentifierBySignature = `
		SELECT id, service, sector_id, username, identifier
		FROM %s
		WHERE service = ? AND sector_id = ? AND username = ?;`

	queryFmtSelectUserOpaqueIdentifiers = `
		SELECT id, service, sector_id, username, identifier
		FROM %s;`
)

//nolint:gosec // The following queries are not hard coded credentials.
const (
	queryFmtSelectAuthenticationLogsStats = `
		SELECT
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN successful = true THEN 1 ELSE 0 END), 0) AS success_count,
		COALESCE(SUM(CASE WHEN successful = false THEN 1 ELSE 0 END), 0) AS failure_count,
		COALESCE(SUM(CASE WHEN banned = true THEN 1 ELSE 0 END), 0) AS banned_count
		FROM %s;`

	queryFmtSelectAuthenticationLogsOldestTime = `
		SELECT time
		FROM %s
		ORDER BY time ASC
		LIMIT 1;`

	queryFmtSelectAuthenticationLogsNewestTime = `
		SELECT time
		FROM %s
		ORDER BY time DESC
		LIMIT 1;`

	queryFmtSelectTotalMinMaxAuthenticationLogs = `
		SELECT
		COUNT(*) AS total,
		COALESCE(MIN(id), 0) AS min,
		COALESCE(MAX(id), 0) AS max
		FROM %s
		WHERE time < ?;`

	// The nested derived table is required by MySQL which does not permit LIMIT directly within an IN subquery, nor
	// a subquery referencing the table being deleted from unless it is materialized.
	queryFmtDeleteAuthenticationLogsBatch = `
		DELETE FROM %s
		WHERE id IN (
			SELECT id FROM (
				SELECT id
				FROM %s
				WHERE time < ?
				ORDER BY id
				LIMIT ?
			) AS batch
		);`

	queryFmtInsertMobileCredential = `
		INSERT INTO %s (created_at, last_used_at, device_id, username, base_url, name, model, platform, device_key, device_reauthentication_key, device_presence_key, device_transport_key, server_private_key, server_key_id, attestation_format, attestation_identity, attestation_detail, attestation_key_id, pull_id_current, pull_id_previous, nonce_mode)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtSelectMobileCredentialByDeviceID = `
		SELECT id, created_at, last_used_at, device_id, username, base_url, name, model, platform, device_key, device_reauthentication_key, device_presence_key, device_transport_key, server_private_key, server_key_id, attestation_format, attestation_identity, attestation_detail, attestation_key_id, pull_id_current, pull_id_previous, nonce_mode
		FROM %s
		WHERE device_id = ?;`

	queryFmtSelectMobileCredentialByID = `
		SELECT id, created_at, last_used_at, device_id, username, base_url, name, model, platform, device_key, device_reauthentication_key, device_presence_key, device_transport_key, server_key_id, attestation_format, attestation_identity, attestation_detail, attestation_key_id, pull_id_current, pull_id_previous, nonce_mode
		FROM %s
		WHERE id = ?;`

	queryFmtSelectMobileCredentialsByUsername = `
		SELECT id, created_at, last_used_at, device_id, username, base_url, name, model, platform, device_key, device_reauthentication_key, device_presence_key, device_transport_key, server_key_id, attestation_format, attestation_identity, attestation_detail, attestation_key_id, pull_id_current, pull_id_previous, nonce_mode
		FROM %s
		WHERE username = ?
		ORDER BY id;`

	queryFmtUpdateMobileCredentialPullIDs = `
		UPDATE %s
		SET pull_id_current = ?, pull_id_previous = ?
		WHERE id = ? AND pull_id_current = ?;`

	queryFmtUpdateMobileCredentialName = `
		UPDATE %s
		SET name = ?
		WHERE username = ? AND id = ?;`

	queryFmtUpdateMobileCredentialNonceMode = `
		UPDATE %s
		SET nonce_mode = ?
		WHERE username = ? AND id = ?;`

	queryFmtUpdateMobileCredentialLastUsed = `
		UPDATE %s
		SET last_used_at = ?
		WHERE id = ?;`

	queryFmtDeleteMobileCredential = `
		DELETE FROM %s
		WHERE device_id = ?;`

	queryFmtDeleteMobileCredentialRequestNoncesByDeviceID = `
		DELETE FROM %s
		WHERE device_id = ?;`

	queryFmtClearMobileCredentialChallengeBindingsByDeviceID = `
		UPDATE %s
		SET bound_device_id = NULL, bound_code_challenge = NULL, bound_jti = NULL, bound_approval_check_minimum = NULL
		WHERE bound_device_id = ? AND state = 'pending';`

	queryFmtInsertMobileCredentialRegistration = `
		INSERT INTO %s (created_at, expires_at, code, username, portal_binding, base_url, state, begun_at, session_expires_at, confirmation_id, challenge, code_challenge, device_platform, device_model, device_name, device_id, server_private_key, server_key_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtSelectMobileCredentialRegistrationByCode = `
		SELECT id, created_at, expires_at, code, username, portal_binding, base_url, state, begun_at, session_expires_at, confirmation_id, challenge, code_challenge, device_platform, device_model, device_name, device_id, server_private_key, server_key_id
		FROM %s
		WHERE code = ?;`

	queryFmtSelectMobileCredentialRegistrationByConfirmationID = `
		SELECT id, created_at, expires_at, code, username, portal_binding, base_url, state, begun_at, session_expires_at, confirmation_id, challenge, code_challenge, device_platform, device_model, device_name, device_id, server_private_key, server_key_id
		FROM %s
		WHERE confirmation_id = ?;`

	queryFmtSelectMobileCredentialRegistrationByPortalBinding = `
		SELECT id, created_at, expires_at, code, username, portal_binding, base_url, state, begun_at, session_expires_at, confirmation_id, challenge, code_challenge, device_platform, device_model, device_name, device_id, server_private_key, server_key_id
		FROM %s
		WHERE portal_binding = ?
		ORDER BY id DESC
		LIMIT 1;`

	queryFmtUpdateMobileCredentialRegistration = `
		UPDATE %s
		SET expires_at = ?, portal_binding = ?, state = ?, begun_at = ?, session_expires_at = ?, confirmation_id = ?, challenge = ?, code_challenge = ?, device_platform = ?, device_model = ?, device_name = ?, device_id = ?, server_private_key = ?, server_key_id = ?
		WHERE id = ? AND state = ?;`

	queryFmtCancelMobileCredentialRegistrations = `
		UPDATE %s
		SET state = 'cancelled', server_private_key = NULL, server_key_id = NULL
		WHERE portal_binding = ? AND state IN ('issued', 'begun');`

	queryFmtInsertMobileCredentialChallenge = `
		INSERT INTO %s (created_at, expires_at, confirmation_id, username, portal_binding, challenge, number, nonce_length, nonce_mode, pictures, state, bound_device_id, bound_code_challenge, bound_jti, bound_approval_check_minimum, decided_at, decided_device_id, decided_approval_check, portal_url, requested_url, remote_ip, user_agent, consumed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`

	queryFmtSelectMobileCredentialChallengeByConfirmationID = `
		SELECT id, created_at, expires_at, confirmation_id, username, portal_binding, challenge, number, nonce_length, nonce_mode, pictures, state, bound_device_id, bound_code_challenge, bound_jti, bound_approval_check_minimum, decided_at, decided_device_id, decided_approval_check, portal_url, requested_url, remote_ip, user_agent, consumed_at
		FROM %s
		WHERE confirmation_id = ?;`

	queryFmtSelectMobileCredentialChallengeByPortalBinding = `
		SELECT id, created_at, expires_at, confirmation_id, username, portal_binding, challenge, number, nonce_length, nonce_mode, pictures, state, bound_device_id, bound_code_challenge, bound_jti, bound_approval_check_minimum, decided_at, decided_device_id, decided_approval_check, portal_url, requested_url, remote_ip, user_agent, consumed_at
		FROM %s
		WHERE portal_binding = ?
		ORDER BY id DESC
		LIMIT 1;`

	queryFmtSelectMobileCredentialChallengePending = `
		SELECT id, created_at, expires_at, confirmation_id, username, portal_binding, challenge, number, nonce_length, nonce_mode, pictures, state, bound_device_id, bound_code_challenge, bound_jti, bound_approval_check_minimum, decided_at, decided_device_id, decided_approval_check, portal_url, requested_url, remote_ip, user_agent, consumed_at
		FROM %s
		WHERE username = ? AND state = 'pending' AND expires_at >= ?
		ORDER BY id
		LIMIT 1;`

	queryFmtUpdateMobileCredentialChallenge = `
		UPDATE %s
		SET expires_at = ?, portal_binding = ?, state = ?, bound_device_id = ?, bound_code_challenge = ?, bound_jti = ?, bound_approval_check_minimum = ?, decided_at = ?, decided_device_id = ?, decided_approval_check = ?, portal_url = ?, requested_url = ?, remote_ip = ?, user_agent = ?, consumed_at = ?
		WHERE id = ? AND state = ?;`

	queryFmtUpdateMobileCredentialChallengeDecision = `
		UPDATE %s
		SET state = ?, decided_at = ?, decided_device_id = ?, decided_approval_check = ?
		WHERE id = ? AND state = 'pending' AND COALESCE(bound_device_id, '') = ? AND COALESCE(bound_code_challenge, '') = ? AND COALESCE(bound_jti, '') = ?;`

	queryFmtConsumeMobileCredentialChallenge = `
		UPDATE %s
		SET consumed_at = ?
		WHERE id = ? AND state = 'approved' AND consumed_at IS NULL AND expires_at >= ?;`

	queryFmtVoidMobileCredentialChallengesByPortalBinding = `
		UPDATE %s
		SET state = 'voided'
		WHERE portal_binding = ? AND state = 'pending';`

	queryFmtInsertMobileCredentialRequestNonce = `
		INSERT INTO %s (device_id, nonce, expires_at)
		VALUES (?, ?, ?)
			ON DUPLICATE KEY UPDATE device_id = device_id;`

	queryFmtInsertMobileCredentialRequestNonceSQLite = `
		INSERT OR IGNORE INTO %s (device_id, nonce, expires_at)
		VALUES (?, ?, ?);`

	queryFmtInsertMobileCredentialRequestNoncePostgreSQL = `
		INSERT INTO %s (device_id, nonce, expires_at)
		VALUES ($1, $2, $3)
			ON CONFLICT (device_id, nonce)
			DO NOTHING;`

	queryFmtDeleteMobileCredentialRequestNoncesExpired = `
		DELETE FROM %s
		WHERE expires_at < ?;`

	queryFmtClearMobileCredentialRegistrationServerPrivateKeysExpired = `
		UPDATE %s
		SET server_private_key = NULL, server_key_id = NULL
		WHERE server_private_key IS NOT NULL AND ((state = 'issued' AND expires_at < ?) OR (state = 'begun' AND session_expires_at < ?) OR state NOT IN ('issued', 'begun'));`

	queryFmtSelectMobileCredentialsEncryptedData = `
		SELECT id, device_id, server_private_key
		FROM %s;`

	queryFmtUpdateMobileCredentialEncryptedData = `
		UPDATE %s
		SET server_private_key = ?
		WHERE id = ?;`

	queryFmtSelectMobileCredentialRegistrationsEncryptedData = `
		SELECT id, code, server_private_key
		FROM %s
		WHERE server_private_key IS NOT NULL;`

	queryFmtUpdateMobileCredentialRegistrationEncryptedData = `
		UPDATE %s
		SET server_private_key = ?
		WHERE id = ?;`

	queryFmtDeleteMobileCredentialRegistrationsStale = `
		DELETE FROM %s
		WHERE expires_at < ? AND (session_expires_at IS NULL OR session_expires_at < ?);`

	queryFmtDeleteMobileCredentialChallengesStale = `
		DELETE FROM %s
		WHERE expires_at < ?;`
)
