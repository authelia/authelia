DROP INDEX IF EXISTS oauth2_access_token_session_signature_idx;

ALTER TABLE oauth2_access_token_session ALTER COLUMN signature TYPE TEXT;
ALTER TABLE oauth2_refresh_token_session ALTER COLUMN access_signature TYPE TEXT;

CREATE INDEX oauth2_access_token_session_signature_idx ON oauth2_access_token_session USING HASH (signature);
