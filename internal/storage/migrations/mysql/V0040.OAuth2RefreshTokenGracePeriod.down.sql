DROP PROCEDURE IF EXISTS PROC_V0040_ADD_GRACE_DEADLINE;
DROP PROCEDURE IF EXISTS PROC_V0040_CREATE_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_GRACE_DEADLINE;

CREATE PROCEDURE PROC_V0040_DROP_INDEX(IN tableName VARCHAR(64), IN indexName VARCHAR(64))
BEGIN
    IF EXISTS(
        SELECT * FROM information_schema.STATISTICS
        WHERE
            TABLE_SCHEMA = DATABASE() AND
            TABLE_NAME   = tableName  AND
            INDEX_NAME   = indexName)
    THEN
        SET @query = CONCAT('DROP INDEX ', indexName, ' ON ', tableName, ';');
        PREPARE stmt FROM @query;
        EXECUTE stmt;
        DEALLOCATE PREPARE stmt;
    END IF;
END;

CREATE PROCEDURE PROC_V0040_DROP_GRACE_DEADLINE()
BEGIN
    IF EXISTS(
        SELECT * FROM information_schema.COLUMNS
        WHERE
            TABLE_SCHEMA = DATABASE()                     AND
            TABLE_NAME   = 'oauth2_refresh_token_session' AND
            COLUMN_NAME  = 'grace_deadline')
    THEN
        UPDATE oauth2_refresh_token_session SET active = FALSE WHERE grace_deadline IS NOT NULL;

        ALTER TABLE oauth2_refresh_token_session DROP COLUMN grace_deadline;
    END IF;
END;

CALL PROC_V0040_DROP_INDEX('oauth2_access_token_session', 'oauth2_access_token_session_signature_idx');
CALL PROC_V0040_DROP_INDEX('oauth2_refresh_token_session', 'oauth2_refresh_token_session_signature_idx');
CALL PROC_V0040_DROP_INDEX('oauth2_authorization_code_session', 'oauth2_authorization_code_session_signature_idx');
CALL PROC_V0040_DROP_INDEX('oauth2_openid_connect_session', 'oauth2_openid_connect_session_signature_idx');
CALL PROC_V0040_DROP_INDEX('oauth2_pkce_request_session', 'oauth2_pkce_request_session_signature_idx');

CALL PROC_V0040_DROP_GRACE_DEADLINE();

DROP PROCEDURE IF EXISTS PROC_V0040_ADD_GRACE_DEADLINE;
DROP PROCEDURE IF EXISTS PROC_V0040_CREATE_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_GRACE_DEADLINE;
