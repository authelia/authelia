CREATE TABLE IF NOT EXISTS mobile_credentials (
    id INTEGER NOT NULL PRIMARY KEY AUTO_INCREMENT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_used_at TIMESTAMP NULL DEFAULT NULL,
    device_id VARCHAR(256) NOT NULL,
    username VARCHAR(100) NOT NULL,
    base_url TEXT NOT NULL,
    name VARCHAR(64) NOT NULL,
    model VARCHAR(64) NOT NULL,
    platform VARCHAR(16) NOT NULL,
    device_key BLOB NULL DEFAULT NULL,
    device_reauthentication_key BLOB NULL DEFAULT NULL,
    device_presence_key BLOB NULL DEFAULT NULL,
    device_transport_key BLOB NOT NULL,
    server_private_key BLOB NOT NULL,
    server_key_id VARCHAR(64) NOT NULL,
    key_algorithm VARCHAR(16) NOT NULL,
    attestation_format VARCHAR(32) NOT NULL,
    attestation_identity VARCHAR(255) NULL DEFAULT NULL,
    attestation_detail VARCHAR(32) NULL DEFAULT NULL,
    attestation_key_id BLOB NULL DEFAULT NULL,
    pull_id_current VARBINARY(255) NOT NULL,
    pull_id_previous VARBINARY(255) NULL DEFAULT NULL,
    nonce_mode VARCHAR(16) NOT NULL DEFAULT 'number'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE UNIQUE INDEX mobile_credentials_device_id_key ON mobile_credentials (device_id);
CREATE UNIQUE INDEX mobile_credentials_server_key_id_key ON mobile_credentials (server_key_id);
CREATE INDEX mobile_credentials_username_idx ON mobile_credentials (username);

CREATE TABLE IF NOT EXISTS mobile_credential_registrations (
    id INTEGER NOT NULL PRIMARY KEY AUTO_INCREMENT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    code VARBINARY(255) NOT NULL,
    username VARCHAR(100) NOT NULL,
    portal_binding VARBINARY(255) NOT NULL,
    base_url TEXT NOT NULL,
    state VARCHAR(16) NOT NULL,
    begun_at TIMESTAMP NULL DEFAULT NULL,
    session_expires_at TIMESTAMP NULL DEFAULT NULL,
    confirmation_id VARBINARY(255) NULL DEFAULT NULL,
    challenge VARCHAR(64) NULL DEFAULT NULL,
    code_challenge VARCHAR(64) NULL DEFAULT NULL,
    device_platform VARCHAR(16) NULL DEFAULT NULL,
    device_model VARCHAR(64) NULL DEFAULT NULL,
    device_name VARCHAR(64) NULL DEFAULT NULL,
    device_id VARCHAR(256) NULL DEFAULT NULL,
    key_algorithm VARCHAR(16) NULL DEFAULT NULL,
    server_private_key BLOB NULL DEFAULT NULL,
    server_key_id VARCHAR(64) NULL DEFAULT NULL,
    registration_private_key BLOB NULL DEFAULT NULL,
    registration_key_id VARCHAR(64) NULL DEFAULT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE UNIQUE INDEX mobile_credential_registrations_code_key ON mobile_credential_registrations (code);
CREATE UNIQUE INDEX mobile_credential_registrations_confirmation_id_key ON mobile_credential_registrations (confirmation_id);
CREATE UNIQUE INDEX mobile_credential_registrations_server_key_id_key ON mobile_credential_registrations (server_key_id);
CREATE UNIQUE INDEX mobile_credential_registrations_registration_key_id_key ON mobile_credential_registrations (registration_key_id);
CREATE INDEX mobile_credential_registrations_portal_binding_idx ON mobile_credential_registrations (portal_binding);

CREATE TABLE IF NOT EXISTS mobile_credential_challenges (
    id INTEGER NOT NULL PRIMARY KEY AUTO_INCREMENT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    confirmation_id VARCHAR(256) NOT NULL,
    username VARCHAR(100) NOT NULL,
    portal_binding VARBINARY(255) NOT NULL,
    challenge VARCHAR(64) NOT NULL,
    number VARCHAR(8) NOT NULL,
    nonce_length SMALLINT NOT NULL,
    nonce_mode VARCHAR(16) NOT NULL DEFAULT 'number',
    pictures VARCHAR(64) NULL DEFAULT NULL,
    state VARCHAR(16) NOT NULL,
    bound_device_id VARCHAR(256) NULL DEFAULT NULL,
    bound_code_challenge VARCHAR(64) NULL DEFAULT NULL,
    bound_jti VARCHAR(256) NULL DEFAULT NULL,
    bound_approval_check_minimum VARCHAR(16) NULL DEFAULT NULL,
    decided_at TIMESTAMP NULL DEFAULT NULL,
    decided_device_id VARCHAR(256) NULL DEFAULT NULL,
    decided_approval_check VARCHAR(16) NULL DEFAULT NULL,
    portal_url TEXT NULL DEFAULT NULL,
    requested_url TEXT NULL DEFAULT NULL,
    remote_ip VARCHAR(64) NULL DEFAULT NULL,
    user_agent TEXT NULL DEFAULT NULL,
    consumed_at TIMESTAMP NULL DEFAULT NULL,
    CONSTRAINT mobile_credential_challenges_nonce_length_chk CHECK (nonce_length = 0 OR nonce_length BETWEEN 2 AND 8)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE UNIQUE INDEX mobile_credential_challenges_confirmation_id_key ON mobile_credential_challenges (confirmation_id);
CREATE INDEX mobile_credential_challenges_username_state_idx ON mobile_credential_challenges (username, state);
CREATE INDEX mobile_credential_challenges_portal_binding_idx ON mobile_credential_challenges (portal_binding);

CREATE TABLE IF NOT EXISTS mobile_credential_request_nonces (
    device_id VARCHAR(256) NOT NULL,
    nonce CHAR(22) NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    CONSTRAINT mobile_credential_request_nonces_pkey PRIMARY KEY (device_id, nonce)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE INDEX mobile_credential_request_nonces_expires_at_idx ON mobile_credential_request_nonces (expires_at);
