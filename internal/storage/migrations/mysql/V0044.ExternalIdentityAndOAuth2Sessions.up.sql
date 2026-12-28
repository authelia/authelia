CREATE TABLE IF NOT EXISTS external_identity_session (
    id                   BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    session_issuer       CHAR(64)    NOT NULL,
    public_id            CHAR(36)    NOT NULL,
    protocol             VARCHAR(32) COLLATE utf8mb4_bin NOT NULL,
    provider             VARCHAR(32) COLLATE utf8mb4_bin NOT NULL,
    client_id            TEXT NOT NULL,
    issuer               TEXT NOT NULL,
    subject              TEXT NOT NULL,
    sid                  TEXT NOT NULL,
    session_state        TEXT NOT NULL,
    id_token             MEDIUMBLOB NOT NULL,
    subject_signature    VARCHAR(64) NOT NULL,
    session_id_signature VARCHAR(64) NOT NULL DEFAULT '',
    created_at           TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT external_identity_session_pkey PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE UNIQUE INDEX external_identity_session_public_id_key       ON external_identity_session (session_issuer, public_id);
CREATE INDEX external_identity_session_subject_signature_idx      ON external_identity_session (subject_signature);
CREATE INDEX external_identity_session_session_id_signature_idx   ON external_identity_session (session_id_signature);

CREATE TABLE IF NOT EXISTS external_identity_logout (
    id                   BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    subject_signature    VARCHAR(64) NOT NULL DEFAULT '',
    session_id_signature VARCHAR(64) NOT NULL DEFAULT '',
    received_at          TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at           TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT external_identity_logout_pkey PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE INDEX external_identity_logout_subject_signature_idx    ON external_identity_logout (subject_signature);
CREATE INDEX external_identity_logout_session_id_signature_idx ON external_identity_logout (session_id_signature);
CREATE INDEX external_identity_logout_expires_at_idx           ON external_identity_logout (expires_at);

CREATE TABLE IF NOT EXISTS external_identity_end_session (
    id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    state_signature CHAR(64)    NOT NULL,
    target_url      TEXT NOT NULL,
    created_at      TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at      TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT external_identity_end_session_pkey PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE UNIQUE INDEX external_identity_end_session_state_signature_key ON external_identity_end_session (state_signature);
CREATE INDEX external_identity_end_session_expires_at_idx             ON external_identity_end_session (expires_at);

CREATE INDEX oauth2_consent_session_responded_at_expires_at_idx ON oauth2_consent_session (responded_at, expires_at);
CREATE INDEX oauth2_device_code_session_active_revoked_requested_at_idx ON oauth2_device_code_session (active, revoked, requested_at);
CREATE INDEX oauth2_par_context_revoked_requested_at_idx ON oauth2_par_context (revoked, requested_at);
