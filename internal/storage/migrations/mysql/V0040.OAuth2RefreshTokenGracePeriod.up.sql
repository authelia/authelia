DROP PROCEDURE IF EXISTS PROC_V0040_ADD_GRACE_DEADLINE;
DROP PROCEDURE IF EXISTS PROC_V0040_CREATE_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_GRACE_DEADLINE;

CREATE PROCEDURE PROC_V0040_ADD_GRACE_DEADLINE()
BEGIN
    IF NOT EXISTS(
        SELECT * FROM information_schema.COLUMNS
        WHERE
            TABLE_SCHEMA = DATABASE()                     AND
            TABLE_NAME   = 'oauth2_refresh_token_session' AND
            COLUMN_NAME  = 'grace_deadline')
    THEN
        ALTER TABLE oauth2_refresh_token_session ADD COLUMN grace_deadline TIMESTAMP(6) NULL DEFAULT NULL;
    END IF;
END;

CREATE PROCEDURE PROC_V0040_CREATE_INDEX(IN tableName VARCHAR(64), IN indexName VARCHAR(64), IN indexColumns VARCHAR(255))
BEGIN
    IF NOT EXISTS(
        SELECT * FROM information_schema.STATISTICS
        WHERE
            TABLE_SCHEMA = DATABASE() AND
            TABLE_NAME   = tableName  AND
            INDEX_NAME   = indexName)
    THEN
        SET @query = CONCAT('CREATE INDEX ', indexName, ' ON ', tableName, ' (', indexColumns, ');');
        PREPARE stmt FROM @query;
        EXECUTE stmt;
        DEALLOCATE PREPARE stmt;
    END IF;
END;

CALL PROC_V0040_ADD_GRACE_DEADLINE();

CALL PROC_V0040_CREATE_INDEX('oauth2_access_token_session', 'oauth2_access_token_session_signature_idx', 'signature(255)');
CALL PROC_V0040_CREATE_INDEX('oauth2_refresh_token_session', 'oauth2_refresh_token_session_signature_idx', 'signature');
CALL PROC_V0040_CREATE_INDEX('oauth2_authorization_code_session', 'oauth2_authorization_code_session_signature_idx', 'signature');
CALL PROC_V0040_CREATE_INDEX('oauth2_openid_connect_session', 'oauth2_openid_connect_session_signature_idx', 'signature');
CALL PROC_V0040_CREATE_INDEX('oauth2_pkce_request_session', 'oauth2_pkce_request_session_signature_idx', 'signature');

DROP PROCEDURE IF EXISTS PROC_V0040_ADD_GRACE_DEADLINE;
DROP PROCEDURE IF EXISTS PROC_V0040_CREATE_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_INDEX;
DROP PROCEDURE IF EXISTS PROC_V0040_DROP_GRACE_DEADLINE;
