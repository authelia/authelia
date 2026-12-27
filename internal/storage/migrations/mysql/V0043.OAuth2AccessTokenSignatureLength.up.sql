ALTER TABLE oauth2_access_token_session MODIFY signature TEXT NOT NULL;
ALTER TABLE oauth2_refresh_token_session MODIFY access_signature TEXT NOT NULL;
