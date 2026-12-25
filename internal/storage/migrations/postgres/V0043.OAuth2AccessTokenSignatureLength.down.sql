DROP INDEX IF EXISTS oauth2_access_token_session_signature_idx;

DELETE FROM oauth2_access_token_session WHERE LENGTH(signature) > 768;
UPDATE oauth2_refresh_token_session SET access_signature = '' WHERE LENGTH(access_signature) > 768;

ALTER TABLE oauth2_access_token_session ALTER COLUMN signature TYPE VARCHAR(768);
ALTER TABLE oauth2_refresh_token_session ALTER COLUMN access_signature TYPE VARCHAR(768);

CREATE INDEX oauth2_access_token_session_signature_idx ON oauth2_access_token_session (signature);
