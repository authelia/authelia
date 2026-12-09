DROP INDEX oauth2_blacklisted_jti_expires_at_idx ON oauth2_blacklisted_jti;

ALTER TABLE oauth2_consent_preconfiguration DROP COLUMN dpop_jkt;

DROP TABLE IF EXISTS oauth2_dpop_proof;
DROP TABLE IF EXISTS oauth2_dpop_nonce;
