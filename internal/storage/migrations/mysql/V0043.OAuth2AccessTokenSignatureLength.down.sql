DELETE FROM oauth2_access_token_session WHERE CHAR_LENGTH(signature) > 768;
UPDATE oauth2_refresh_token_session SET access_signature = '' WHERE CHAR_LENGTH(access_signature) > 768;

ALTER TABLE oauth2_access_token_session MODIFY signature VARCHAR(768) NOT NULL;
ALTER TABLE oauth2_refresh_token_session MODIFY access_signature VARCHAR(768) NOT NULL DEFAULT '';
