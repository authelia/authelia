// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

// PostgreSQLProvider is a PostgreSQL provider.
type PostgreSQLProvider struct {
	SQLProvider
}

// NewPostgreSQLProvider a PostgreSQL provider.
func NewPostgreSQLProvider(config *schema.Configuration, caCertPool *x509.CertPool) (provider *PostgreSQLProvider, err error) {
	var p SQLProvider

	if p, err = NewSQLProvider(config, providerPostgres, "pgx", dsnPostgreSQL(config.Storage.PostgreSQL, caCertPool)); err != nil {
		return nil, err
	}

	provider = &PostgreSQLProvider{
		SQLProvider: p,
	}

	// All providers have differing SELECT existing table statements.
	provider.sqlSelectExistingTables = queryPostgreSelectExistingTables

	// PostgreSQL doesn't have a UPSERT statement but has an ON CONFLICT operation instead.
	provider.sqlUpsertDuoDevice = fmt.Sprintf(queryFmtUpsertDuoDevicePostgreSQL, tableDuoDevices)
	provider.sqlUpsertTOTPConfig = fmt.Sprintf(queryFmtUpsertTOTPConfigurationPostgreSQL, tableTOTPConfigurations)
	provider.sqlUpsertPreferred2FAMethod = fmt.Sprintf(queryFmtUpsertPreferred2FAMethodPostgreSQL, tableUserPreferences)
	provider.sqlUpsertEncryptionValue = fmt.Sprintf(queryFmtUpsertEncryptionValuePostgreSQL, tableEncryption)
	provider.sqlInsertOAuth2BlacklistedJTI = fmt.Sprintf(queryFmtInsertOAuth2BlacklistedJTIPostgreSQL, tableOAuth2BlacklistedJTI)
	provider.sqlInsertOAuth2BlacklistedIssuerJTI = fmt.Sprintf(queryFmtInsertOAuth2BlacklistedIssuerJTIPostgreSQL, tableOAuth2BlacklistedIssuerJTI)
	provider.sqlInsertOAuth2RequestReplay = fmt.Sprintf(queryFmtInsertOAuth2RequestReplayPostgreSQL, tableOAuth2RequestReplay)
	provider.sqlInsertOAuth2ConsentPreConfiguration = fmt.Sprintf(queryFmtInsertOAuth2ConsentPreConfigurationPostgreSQL, tableOAuth2ConsentPreConfiguration)
	provider.sqlUpsertCachedData = fmt.Sprintf(queryFmtUpsertCachedDataPostgreSQL, tableCachedData)
	provider.sqlUpsertSession = fmt.Sprintf(queryFmtUpsertSessionPostgreSQL, tableSession)
	provider.sqlUpsertNewUserMetadata = fmt.Sprintf(queryFmtUpsertNewUserMetadataPostgreSQL, tableUserMetadata)
	provider.sqlUpsertUserMetadataSignInByUsername = fmt.Sprintf(queryFmtUpsertUserMetadataSignInByUsernamePostgreSQL, tableUserMetadata)
	provider.sqlUpsertUserMetadataPasswordChangedByUsername = fmt.Sprintf(queryFmtUpsertUserMetadataPasswordChangedByUsernamePostgreSQL, tableUserMetadata)
	provider.sqlUpsertUserMetadataDetailsDigestByUsername = fmt.Sprintf(queryFmtUpsertUserMetadataDetailsDigestByUsernamePostgreSQL, tableUserMetadata)
	provider.sqlSelectOAuth2RefreshTokenSessionState = fmt.Sprintf(queryFmtSelectOAuth2RefreshTokenSessionStateForUpdate, tableOAuth2RefreshTokenSession)
	provider.sqlLockRecoveryCodesByUsername = fmt.Sprintf(queryFmtLockRecoveryCodesByUsernamePostgreSQL, tableRecoveryCodesLock)
	provider.sqlInsertMobileCredentialRequestNonce = fmt.Sprintf(queryFmtInsertMobileCredentialRequestNoncePostgreSQL, tableMobileCredentialRequestNonces)

	// PostgreSQL requires rebinding of any query that contains a '?' placeholder to use the '$#' notation placeholders.
	provider.sqlFmtRenameTable = provider.db.Rebind(provider.sqlFmtRenameTable)

	provider.sqlSelectPreferred2FAMethod = provider.db.Rebind(provider.sqlSelectPreferred2FAMethod)
	provider.sqlSelectUserInfo = provider.db.Rebind(provider.sqlSelectUserInfo)

	provider.sqlInsertUserOpaqueIdentifier = provider.db.Rebind(provider.sqlInsertUserOpaqueIdentifier)
	provider.sqlSelectUserOpaqueIdentifier = provider.db.Rebind(provider.sqlSelectUserOpaqueIdentifier)
	provider.sqlSelectUserOpaqueIdentifierBySignature = provider.db.Rebind(provider.sqlSelectUserOpaqueIdentifierBySignature)

	provider.sqlInsertIdentityVerification = provider.db.Rebind(provider.sqlInsertIdentityVerification)
	provider.sqlConsumeIdentityVerification = provider.db.Rebind(provider.sqlConsumeIdentityVerification)
	provider.sqlRevokeIdentityVerification = provider.db.Rebind(provider.sqlRevokeIdentityVerification)
	provider.sqlSelectIdentityVerification = provider.db.Rebind(provider.sqlSelectIdentityVerification)
	provider.sqlDeleteIdentityVerificationsByUsername = provider.db.Rebind(provider.sqlDeleteIdentityVerificationsByUsername)

	provider.sqlInsertOneTimeCode = provider.db.Rebind(provider.sqlInsertOneTimeCode)
	provider.sqlConsumeOneTimeCode = provider.db.Rebind(provider.sqlConsumeOneTimeCode)
	provider.sqlRevokeOneTimeCode = provider.db.Rebind(provider.sqlRevokeOneTimeCode)
	provider.sqlRevokeOneTimeCodeByID = provider.db.Rebind(provider.sqlRevokeOneTimeCodeByID)
	provider.sqlSelectOneTimeCode = provider.db.Rebind(provider.sqlSelectOneTimeCode)
	provider.sqlSelectOneTimeCodeBySignature = provider.db.Rebind(provider.sqlSelectOneTimeCodeBySignature)
	provider.sqlSelectOneTimeCodeByID = provider.db.Rebind(provider.sqlSelectOneTimeCodeByID)
	provider.sqlSelectOneTimeCodeByPublicID = provider.db.Rebind(provider.sqlSelectOneTimeCodeByPublicID)

	provider.sqlInsertRecoveryCode = provider.db.Rebind(provider.sqlInsertRecoveryCode)
	provider.sqlSelectRecoveryCodeBySignatureAndUsername = provider.db.Rebind(provider.sqlSelectRecoveryCodeBySignatureAndUsername)
	provider.sqlSelectRecoveryCodesByUsername = provider.db.Rebind(provider.sqlSelectRecoveryCodesByUsername)
	provider.sqlConsumeRecoveryCode = provider.db.Rebind(provider.sqlConsumeRecoveryCode)
	provider.sqlRevokeRecoveryCodesByUsername = provider.db.Rebind(provider.sqlRevokeRecoveryCodesByUsername)
	provider.sqlCountUnusedRecoveryCodesByUsername = provider.db.Rebind(provider.sqlCountUnusedRecoveryCodesByUsername)

	provider.sqlSelectTOTPConfig = provider.db.Rebind(provider.sqlSelectTOTPConfig)
	provider.sqlUpdateTOTPConfigRecordSignIn = provider.db.Rebind(provider.sqlUpdateTOTPConfigRecordSignIn)
	provider.sqlUpdateTOTPConfigRecordSignInByUsername = provider.db.Rebind(provider.sqlUpdateTOTPConfigRecordSignInByUsername)
	provider.sqlDeleteTOTPConfig = provider.db.Rebind(provider.sqlDeleteTOTPConfig)
	provider.sqlSelectTOTPConfigs = provider.db.Rebind(provider.sqlSelectTOTPConfigs)

	provider.sqlInsertTOTPHistory = provider.db.Rebind(provider.sqlInsertTOTPHistory)
	provider.sqlSelectTOTPHistory = provider.db.Rebind(provider.sqlSelectTOTPHistory)

	provider.sqlInsertWebAuthnUser = provider.db.Rebind(provider.sqlInsertWebAuthnUser)
	provider.sqlSelectWebAuthnUser = provider.db.Rebind(provider.sqlSelectWebAuthnUser)
	provider.sqlSelectWebAuthnUserByUserID = provider.db.Rebind(provider.sqlSelectWebAuthnUserByUserID)

	provider.sqlInsertWebAuthnCredential = provider.db.Rebind(provider.sqlInsertWebAuthnCredential)
	provider.sqlSelectWebAuthnCredentials = provider.db.Rebind(provider.sqlSelectWebAuthnCredentials)
	provider.sqlSelectWebAuthnCredentialsByUsername = provider.db.Rebind(provider.sqlSelectWebAuthnCredentialsByUsername)
	provider.sqlSelectWebAuthnCredentialsByRPIDByUsername = provider.db.Rebind(provider.sqlSelectWebAuthnCredentialsByRPIDByUsername)
	provider.sqlSelectWebAuthnCredentialByID = provider.db.Rebind(provider.sqlSelectWebAuthnCredentialByID)
	provider.sqlUpdateWebAuthnCredentialDescriptionByUsernameAndID = provider.db.Rebind(provider.sqlUpdateWebAuthnCredentialDescriptionByUsernameAndID)
	provider.sqlUpdateWebAuthnCredentialRecordSignIn = provider.db.Rebind(provider.sqlUpdateWebAuthnCredentialRecordSignIn)
	provider.sqlDeleteWebAuthnCredential = provider.db.Rebind(provider.sqlDeleteWebAuthnCredential)
	provider.sqlDeleteWebAuthnCredentialByUsername = provider.db.Rebind(provider.sqlDeleteWebAuthnCredentialByUsername)
	provider.sqlDeleteWebAuthnCredentialByUsernameAndDisplayName = provider.db.Rebind(provider.sqlDeleteWebAuthnCredentialByUsernameAndDisplayName)

	provider.sqlSelectDuoDevice = provider.db.Rebind(provider.sqlSelectDuoDevice)
	provider.sqlDeleteDuoDevice = provider.db.Rebind(provider.sqlDeleteDuoDevice)

	provider.sqlInsertMobileCredential = provider.db.Rebind(provider.sqlInsertMobileCredential)
	provider.sqlSelectMobileCredentialByDeviceID = provider.db.Rebind(provider.sqlSelectMobileCredentialByDeviceID)
	provider.sqlSelectMobileCredentialByID = provider.db.Rebind(provider.sqlSelectMobileCredentialByID)
	provider.sqlSelectMobileCredentialsByUsername = provider.db.Rebind(provider.sqlSelectMobileCredentialsByUsername)
	provider.sqlUpdateMobileCredentialPullIDs = provider.db.Rebind(provider.sqlUpdateMobileCredentialPullIDs)
	provider.sqlUpdateMobileCredentialName = provider.db.Rebind(provider.sqlUpdateMobileCredentialName)
	provider.sqlUpdateMobileCredentialNonceMode = provider.db.Rebind(provider.sqlUpdateMobileCredentialNonceMode)
	provider.sqlUpdateMobileCredentialLastUsed = provider.db.Rebind(provider.sqlUpdateMobileCredentialLastUsed)
	provider.sqlDeleteMobileCredential = provider.db.Rebind(provider.sqlDeleteMobileCredential)
	provider.sqlDeleteMobileCredentialRequestNoncesByDeviceID = provider.db.Rebind(provider.sqlDeleteMobileCredentialRequestNoncesByDeviceID)
	provider.sqlClearMobileCredentialChallengeBindings = provider.db.Rebind(provider.sqlClearMobileCredentialChallengeBindings)
	provider.sqlInsertMobileCredentialRegistration = provider.db.Rebind(provider.sqlInsertMobileCredentialRegistration)
	provider.sqlSelectMobileCredentialRegistrationByCode = provider.db.Rebind(provider.sqlSelectMobileCredentialRegistrationByCode)
	provider.sqlSelectMobileCredentialRegistrationByConfirmationID = provider.db.Rebind(provider.sqlSelectMobileCredentialRegistrationByConfirmationID)
	provider.sqlSelectMobileCredentialRegistrationByPortalBinding = provider.db.Rebind(provider.sqlSelectMobileCredentialRegistrationByPortalBinding)
	provider.sqlUpdateMobileCredentialRegistration = provider.db.Rebind(provider.sqlUpdateMobileCredentialRegistration)
	provider.sqlCancelMobileCredentialRegistrations = provider.db.Rebind(provider.sqlCancelMobileCredentialRegistrations)
	provider.sqlInsertMobileCredentialChallenge = provider.db.Rebind(provider.sqlInsertMobileCredentialChallenge)
	provider.sqlSelectMobileCredentialChallengeByConfirmationID = provider.db.Rebind(provider.sqlSelectMobileCredentialChallengeByConfirmationID)
	provider.sqlSelectMobileCredentialChallengeByPortalBinding = provider.db.Rebind(provider.sqlSelectMobileCredentialChallengeByPortalBinding)
	provider.sqlSelectMobileCredentialChallengePending = provider.db.Rebind(provider.sqlSelectMobileCredentialChallengePending)
	provider.sqlConsumeMobileCredentialChallenge = provider.db.Rebind(provider.sqlConsumeMobileCredentialChallenge)
	provider.sqlUpdateMobileCredentialChallengeDecision = provider.db.Rebind(provider.sqlUpdateMobileCredentialChallengeDecision)
	provider.sqlUpdateMobileCredentialChallenge = provider.db.Rebind(provider.sqlUpdateMobileCredentialChallenge)
	provider.sqlVoidMobileCredentialChallengesByPortalBinding = provider.db.Rebind(provider.sqlVoidMobileCredentialChallengesByPortalBinding)
	provider.sqlDeleteMobileCredentialRequestNoncesExpired = provider.db.Rebind(provider.sqlDeleteMobileCredentialRequestNoncesExpired)
	provider.sqlDeleteMobileCredentialRegistrationsStale = provider.db.Rebind(provider.sqlDeleteMobileCredentialRegistrationsStale)
	provider.sqlClearMobileCredentialRegistrationServerPrivateKeys = provider.db.Rebind(provider.sqlClearMobileCredentialRegistrationServerPrivateKeys)
	provider.sqlClearMobileCredentialRegistrationRegistrationPrivateKeys = provider.db.Rebind(provider.sqlClearMobileCredentialRegistrationRegistrationPrivateKeys)
	provider.sqlDeleteMobileCredentialChallengesStale = provider.db.Rebind(provider.sqlDeleteMobileCredentialChallengesStale)

	provider.sqlInsertAuthenticationAttempt = provider.db.Rebind(provider.sqlInsertAuthenticationAttempt)
	provider.sqlSelectAuthenticationLogsRegulationRecordsByUsername = provider.db.Rebind(provider.sqlSelectAuthenticationLogsRegulationRecordsByUsername)
	provider.sqlSelectAuthenticationLogsRegulationRecordsByRemoteIP = provider.db.Rebind(provider.sqlSelectAuthenticationLogsRegulationRecordsByRemoteIP)
	provider.sqlSelectAuthenticationLogsStats = provider.db.Rebind(provider.sqlSelectAuthenticationLogsStats)
	provider.sqlSelectAuthenticationLogsOldestTime = provider.db.Rebind(provider.sqlSelectAuthenticationLogsOldestTime)
	provider.sqlSelectAuthenticationLogsNewestTime = provider.db.Rebind(provider.sqlSelectAuthenticationLogsNewestTime)
	provider.sqlSelectTotalMinMaxAuthenticationLogs = provider.db.Rebind(provider.sqlSelectTotalMinMaxAuthenticationLogs)
	provider.sqlDeleteAuthenticationLogsBatch = provider.db.Rebind(provider.sqlDeleteAuthenticationLogsBatch)

	provider.sqlInsertBannedUser = provider.db.Rebind(provider.sqlInsertBannedUser)
	provider.sqlSelectBannedUser = provider.db.Rebind(provider.sqlSelectBannedUser)
	provider.sqlSelectBannedUserByID = provider.db.Rebind(provider.sqlSelectBannedUserByID)
	provider.sqlSelectBannedUsers = provider.db.Rebind(provider.sqlSelectBannedUsers)
	provider.sqlSelectBannedUserLastTime = provider.db.Rebind(provider.sqlSelectBannedUserLastTime)
	provider.sqlRevokeBannedUser = provider.db.Rebind(provider.sqlRevokeBannedUser)

	provider.sqlInsertBannedIP = provider.db.Rebind(provider.sqlInsertBannedIP)
	provider.sqlSelectBannedIP = provider.db.Rebind(provider.sqlSelectBannedIP)
	provider.sqlSelectBannedIPByID = provider.db.Rebind(provider.sqlSelectBannedIPByID)
	provider.sqlSelectBannedIPs = provider.db.Rebind(provider.sqlSelectBannedIPs)
	provider.sqlSelectBannedIPLastTime = provider.db.Rebind(provider.sqlSelectBannedIPLastTime)
	provider.sqlRevokeBannedIP = provider.db.Rebind(provider.sqlRevokeBannedIP)

	provider.sqlInsertExternalIdentityLink = provider.db.Rebind(provider.sqlInsertExternalIdentityLink)
	provider.sqlSelectExternalIdentityLinkBySubject = provider.db.Rebind(provider.sqlSelectExternalIdentityLinkBySubject)
	provider.sqlSelectExternalIdentityLinksByUsername = provider.db.Rebind(provider.sqlSelectExternalIdentityLinksByUsername)
	provider.sqlSelectExternalIdentityLinkByID = provider.db.Rebind(provider.sqlSelectExternalIdentityLinkByID)
	provider.sqlUpdateExternalIdentityLinkSignIn = provider.db.Rebind(provider.sqlUpdateExternalIdentityLinkSignIn)
	provider.sqlDeleteExternalIdentityLinkByUsernameAndID = provider.db.Rebind(provider.sqlDeleteExternalIdentityLinkByUsernameAndID)

	provider.sqlSelectCachedData = provider.db.Rebind(provider.sqlSelectCachedData)
	provider.sqlDeleteCachedData = provider.db.Rebind(provider.sqlDeleteCachedData)

	provider.sqlSelectSession = provider.db.Rebind(provider.sqlSelectSession)
	provider.sqlSelectSessionByPublicID = provider.db.Rebind(provider.sqlSelectSessionByPublicID)
	provider.sqlSelectSessionSignatureByPublicID = provider.db.Rebind(provider.sqlSelectSessionSignatureByPublicID)
	provider.sqlSelectSessionLive = provider.db.Rebind(provider.sqlSelectSessionLive)
	provider.sqlSelectSessionSignaturesByUsername = provider.db.Rebind(provider.sqlSelectSessionSignaturesByUsername)
	provider.sqlUpdateSessionData = provider.db.Rebind(provider.sqlUpdateSessionData)
	provider.sqlUpdateSessionDataIfUnchanged = provider.db.Rebind(provider.sqlUpdateSessionDataIfUnchanged)
	provider.sqlUpdateSessionExpiration = provider.db.Rebind(provider.sqlUpdateSessionExpiration)
	provider.sqlUpdateSessionSignature = provider.db.Rebind(provider.sqlUpdateSessionSignature)
	provider.sqlUpdateSessionDestroyed = provider.db.Rebind(provider.sqlUpdateSessionDestroyed)
	provider.sqlDeleteSessionExpired = provider.db.Rebind(provider.sqlDeleteSessionExpired)

	provider.sqlInsertMigration = provider.db.Rebind(provider.sqlInsertMigration)
	provider.sqlSelectMigrations = provider.db.Rebind(provider.sqlSelectMigrations)
	provider.sqlSelectLatestMigration = provider.db.Rebind(provider.sqlSelectLatestMigration)

	provider.sqlInsertEncryptionValue = provider.db.Rebind(provider.sqlInsertEncryptionValue)
	provider.sqlSelectEncryptionValue = provider.db.Rebind(provider.sqlSelectEncryptionValue)

	provider.sqlSelectOAuth2ConsentPreConfigurations = provider.db.Rebind(provider.sqlSelectOAuth2ConsentPreConfigurations)

	provider.sqlInsertOAuth2ConsentSession = provider.db.Rebind(provider.sqlInsertOAuth2ConsentSession)
	provider.sqlUpdateOAuth2ConsentSessionResponseByID = provider.db.Rebind(provider.sqlUpdateOAuth2ConsentSessionResponseByID)
	provider.sqlUpdateOAuth2ConsentSessionResponseByChallengeID = provider.db.Rebind(provider.sqlUpdateOAuth2ConsentSessionResponseByChallengeID)

	provider.sqlCountStaleOAuth2ConsentSessions = provider.db.Rebind(provider.sqlCountStaleOAuth2ConsentSessions)
	provider.sqlDeleteStaleOAuth2ConsentSessions = provider.db.Rebind(provider.sqlDeleteStaleOAuth2ConsentSessions)
	provider.sqlDeleteExpiredOAuth2ConsentSessions = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2ConsentSessions)
	provider.sqlDeleteExpiredOAuth2DeviceCodeSessions = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2DeviceCodeSessions)
	provider.sqlDeleteExpiredOAuth2PushedAuthorizationSessions = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2PushedAuthorizationSessions)
	provider.sqlUpdateOAuth2ConsentSessionGranted = provider.db.Rebind(provider.sqlUpdateOAuth2ConsentSessionGranted)
	provider.sqlUpdateOAuth2ConsentSessionBinding = provider.db.Rebind(provider.sqlUpdateOAuth2ConsentSessionBinding)
	provider.sqlUpdateOAuth2ConsentSessionSubjectClear = provider.db.Rebind(provider.sqlUpdateOAuth2ConsentSessionSubjectClear)
	provider.sqlSelectOAuth2ConsentSessionByChallengeID = provider.db.Rebind(provider.sqlSelectOAuth2ConsentSessionByChallengeID)
	provider.sqlSelectOAuth2ConsentSessionLatestGranted = provider.db.Rebind(provider.sqlSelectOAuth2ConsentSessionLatestGranted)

	provider.sqlInsertOAuth2AccessTokenSession = provider.db.Rebind(provider.sqlInsertOAuth2AccessTokenSession)
	provider.sqlRevokeOAuth2AccessTokenSession = provider.db.Rebind(provider.sqlRevokeOAuth2AccessTokenSession)
	provider.sqlRevokeOAuth2AccessTokenSessionByRequestID = provider.db.Rebind(provider.sqlRevokeOAuth2AccessTokenSessionByRequestID)
	provider.sqlDeactivateOAuth2AccessTokenSession = provider.db.Rebind(provider.sqlDeactivateOAuth2AccessTokenSession)
	provider.sqlDeactivateOAuth2AccessTokenSessionByRequestID = provider.db.Rebind(provider.sqlDeactivateOAuth2AccessTokenSessionByRequestID)
	provider.sqlSelectOAuth2AccessTokenSession = provider.db.Rebind(provider.sqlSelectOAuth2AccessTokenSession)

	provider.sqlInsertOAuth2AuthorizeCodeSession = provider.db.Rebind(provider.sqlInsertOAuth2AuthorizeCodeSession)
	provider.sqlRevokeOAuth2AuthorizeCodeSession = provider.db.Rebind(provider.sqlRevokeOAuth2AuthorizeCodeSession)
	provider.sqlRevokeOAuth2AuthorizeCodeSessionByRequestID = provider.db.Rebind(provider.sqlRevokeOAuth2AuthorizeCodeSessionByRequestID)
	provider.sqlDeactivateOAuth2AuthorizeCodeSession = provider.db.Rebind(provider.sqlDeactivateOAuth2AuthorizeCodeSession)
	provider.sqlDeactivateOAuth2AuthorizeCodeSessionByRequestID = provider.db.Rebind(provider.sqlDeactivateOAuth2AuthorizeCodeSessionByRequestID)
	provider.sqlSelectOAuth2AuthorizeCodeSession = provider.db.Rebind(provider.sqlSelectOAuth2AuthorizeCodeSession)

	provider.sqlInsertOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlInsertOAuth2DeviceCodeSession)
	provider.sqlSelectOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlSelectOAuth2DeviceCodeSession)
	provider.sqlUpdateOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlUpdateOAuth2DeviceCodeSession)
	provider.sqlUpdateOAuth2DeviceCodeSessionData = provider.db.Rebind(provider.sqlUpdateOAuth2DeviceCodeSessionData)
	provider.sqlUpdateOAuth2DeviceCodeSessionPolling = provider.db.Rebind(provider.sqlUpdateOAuth2DeviceCodeSessionPolling)
	provider.sqlDecideOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlDecideOAuth2DeviceCodeSession)
	provider.sqlClaimOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlClaimOAuth2DeviceCodeSession)
	provider.sqlDenyOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlDenyOAuth2DeviceCodeSession)
	provider.sqlDeactivateOAuth2DeviceCodeSession = provider.db.Rebind(provider.sqlDeactivateOAuth2DeviceCodeSession)
	provider.sqlSelectOAuth2DeviceCodeSessionByUserCode = provider.db.Rebind(provider.sqlSelectOAuth2DeviceCodeSessionByUserCode)
	provider.sqlSelectOAuth2DeviceCodeSessionByChallengeID = provider.db.Rebind(provider.sqlSelectOAuth2DeviceCodeSessionByChallengeID)

	provider.sqlInsertOAuth2OpenIDConnectSession = provider.db.Rebind(provider.sqlInsertOAuth2OpenIDConnectSession)
	provider.sqlRevokeOAuth2OpenIDConnectSession = provider.db.Rebind(provider.sqlRevokeOAuth2OpenIDConnectSession)
	provider.sqlRevokeOAuth2OpenIDConnectSessionByRequestID = provider.db.Rebind(provider.sqlRevokeOAuth2OpenIDConnectSessionByRequestID)
	provider.sqlDeactivateOAuth2OpenIDConnectSession = provider.db.Rebind(provider.sqlDeactivateOAuth2OpenIDConnectSession)
	provider.sqlDeactivateOAuth2OpenIDConnectSessionByRequestID = provider.db.Rebind(provider.sqlDeactivateOAuth2OpenIDConnectSessionByRequestID)
	provider.sqlSelectOAuth2OpenIDConnectSession = provider.db.Rebind(provider.sqlSelectOAuth2OpenIDConnectSession)

	provider.sqlInsertOAuth2PARContext = provider.db.Rebind(provider.sqlInsertOAuth2PARContext)
	provider.sqlUpdateOAuth2PARContext = provider.db.Rebind(provider.sqlUpdateOAuth2PARContext)
	provider.sqlRevokeOAuth2PARContext = provider.db.Rebind(provider.sqlRevokeOAuth2PARContext)
	provider.sqlSelectOAuth2PARContext = provider.db.Rebind(provider.sqlSelectOAuth2PARContext)

	provider.sqlInsertOAuth2PKCERequestSession = provider.db.Rebind(provider.sqlInsertOAuth2PKCERequestSession)
	provider.sqlRevokeOAuth2PKCERequestSession = provider.db.Rebind(provider.sqlRevokeOAuth2PKCERequestSession)
	provider.sqlRevokeOAuth2PKCERequestSessionByRequestID = provider.db.Rebind(provider.sqlRevokeOAuth2PKCERequestSessionByRequestID)
	provider.sqlDeactivateOAuth2PKCERequestSession = provider.db.Rebind(provider.sqlDeactivateOAuth2PKCERequestSession)
	provider.sqlDeactivateOAuth2PKCERequestSessionByRequestID = provider.db.Rebind(provider.sqlDeactivateOAuth2PKCERequestSessionByRequestID)
	provider.sqlSelectOAuth2PKCERequestSession = provider.db.Rebind(provider.sqlSelectOAuth2PKCERequestSession)

	provider.sqlInsertOAuth2RefreshTokenSession = provider.db.Rebind(provider.sqlInsertOAuth2RefreshTokenSession)
	provider.sqlRevokeOAuth2RefreshTokenSession = provider.db.Rebind(provider.sqlRevokeOAuth2RefreshTokenSession)
	provider.sqlRevokeOAuth2RefreshTokenSessionByRequestID = provider.db.Rebind(provider.sqlRevokeOAuth2RefreshTokenSessionByRequestID)
	provider.sqlDeactivateOAuth2RefreshTokenSession = provider.db.Rebind(provider.sqlDeactivateOAuth2RefreshTokenSession)
	provider.sqlDeactivateOAuth2RefreshTokenSessionByRequestID = provider.db.Rebind(provider.sqlDeactivateOAuth2RefreshTokenSessionByRequestID)
	provider.sqlSelectOAuth2RefreshTokenSession = provider.db.Rebind(provider.sqlSelectOAuth2RefreshTokenSession)
	provider.sqlSelectOAuth2RefreshTokenSessionTX = provider.db.Rebind(provider.sqlSelectOAuth2RefreshTokenSessionTX)
	provider.sqlSelectOAuth2RefreshTokenSessionState = provider.db.Rebind(provider.sqlSelectOAuth2RefreshTokenSessionState)
	provider.sqlUpdateOAuth2RefreshTokenSessionGraceDeadline = provider.db.Rebind(provider.sqlUpdateOAuth2RefreshTokenSessionGraceDeadline)
	provider.sqlUpdateOAuth2RefreshTokenSessionRequest = provider.db.Rebind(provider.sqlUpdateOAuth2RefreshTokenSessionRequest)

	provider.sqlSelectOAuth2BlacklistedJTI = provider.db.Rebind(provider.sqlSelectOAuth2BlacklistedJTI)
	provider.sqlSelectOAuth2BlacklistedIssuerJTI = provider.db.Rebind(provider.sqlSelectOAuth2BlacklistedIssuerJTI)

	provider.sqlSelectUserMetadataByUsername = provider.db.Rebind(provider.sqlSelectUserMetadataByUsername)
	provider.sqlSelectUserMetadataDetailsDigestByUsername = provider.db.Rebind(provider.sqlSelectUserMetadataDetailsDigestByUsername)
	provider.sqlSelectAllUserInfoAndMetadata = provider.db.Rebind(provider.sqlSelectAllUserInfoAndMetadata)
	provider.sqlSelectUserInfoAndMetadataByUsername = provider.db.Rebind(provider.sqlSelectUserInfoAndMetadataByUsername)
	provider.sqlDeleteUserMetadataByUsername = provider.db.Rebind(provider.sqlDeleteUserMetadataByUsername)
	provider.sqlDeleteUserPreferencesByUsername = provider.db.Rebind(provider.sqlDeleteUserPreferencesByUsername)
	provider.sqlDeleteWebAuthnUsersByUsername = provider.db.Rebind(provider.sqlDeleteWebAuthnUsersByUsername)
	provider.sqlRevokeOAuth2ConsentPreConfigurationsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2ConsentPreConfigurationsByUsername)
	provider.sqlExpireOAuth2ConsentSessionsByUsername = provider.db.Rebind(provider.sqlExpireOAuth2ConsentSessionsByUsername)
	provider.sqlRevokeOAuth2AccessTokenSessionsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2AccessTokenSessionsByUsername)
	provider.sqlRevokeOAuth2AuthorizeCodeSessionsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2AuthorizeCodeSessionsByUsername)
	provider.sqlRevokeOAuth2DeviceCodeSessionsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2DeviceCodeSessionsByUsername)
	provider.sqlRevokeOAuth2OpenIDConnectSessionsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2OpenIDConnectSessionsByUsername)
	provider.sqlRevokeOAuth2PKCERequestSessionsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2PKCERequestSessionsByUsername)
	provider.sqlRevokeOAuth2RefreshTokenSessionsByUsername = provider.db.Rebind(provider.sqlRevokeOAuth2RefreshTokenSessionsByUsername)

	provider.sqlDeleteExpiredOAuth2BlacklistedJTIs = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2BlacklistedJTIs)
	provider.sqlDeleteExpiredOAuth2BlacklistedIssuerJTIs = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2BlacklistedIssuerJTIs)
	provider.sqlDeleteExpiredOAuth2RequestReplays = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2RequestReplays)

	provider.sqlUpsertOAuth2DPoPProof = provider.db.Rebind(provider.sqlUpsertOAuth2DPoPProof)
	provider.sqlDeleteExpiredOAuth2DPoPProofs = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2DPoPProofs)

	provider.sqlInsertOAuth2DPoPNonce = provider.db.Rebind(provider.sqlInsertOAuth2DPoPNonce)
	provider.sqlSelectOAuth2DPoPNonce = provider.db.Rebind(provider.sqlSelectOAuth2DPoPNonce)
	provider.sqlDeleteExpiredOAuth2DPoPNonces = provider.db.Rebind(provider.sqlDeleteExpiredOAuth2DPoPNonces)

	provider.sqlInsertOAuth2SessionID = provider.db.Rebind(provider.sqlInsertOAuth2SessionID)
	provider.sqlSelectOAuth2SessionIDBySector = provider.db.Rebind(provider.sqlSelectOAuth2SessionIDBySector)
	provider.sqlSelectOAuth2SessionIDBySessionID = provider.db.Rebind(provider.sqlSelectOAuth2SessionIDBySessionID)
	provider.sqlSelectOAuth2SessionIDsOldest = provider.db.Rebind(provider.sqlSelectOAuth2SessionIDsOldest)
	provider.sqlOAuth2Logout = newSQLOAuth2LogoutQueries(provider.name, provider.db.Rebind)

	provider.schema = config.Storage.PostgreSQL.Schema

	return provider, nil
}

func dsnPostgreSQL(config *schema.StoragePostgreSQL, globalCACertPool *x509.CertPool) (dsn string) {
	dsnConfig, _ := pgx.ParseConfig("")

	dsnConfig.Host, dsnConfig.Port = dsnPostgreSQLHostPort(config.Address)
	dsnConfig.Database = config.Database
	dsnConfig.User = config.Username
	dsnConfig.Password = config.Password
	dsnConfig.TLSConfig = loadPostgreSQLTLSConfig(config, globalCACertPool)
	dsnConfig.ConnectTimeout = config.Timeout
	dsnConfig.RuntimeParams = map[string]string{
		"application_name": fmt.Sprintf(driverParameterFmtAppName, utils.Version()),
		"search_path":      config.Schema,
	}

	if len(config.Servers) != 0 {
		dsnPostgreSQLFallbacks(config, globalCACertPool, dsnConfig)
	}

	return stdlib.RegisterConnConfig(dsnConfig)
}

func dsnPostgreSQLHostPort(address *schema.AddressTCP) (host string, port uint16) {
	if !address.IsUnixDomainSocket() {
		return address.SocketHostname(), address.Port()
	}

	host, port = address.SocketHostname(), address.Port()

	if port == 0 {
		port = 5432
	}

	dir, base := filepath.Dir(host), filepath.Base(host)

	matches := rePostgreSQLUnixDomainSocket.FindStringSubmatch(base)

	if len(matches) != 2 {
		return host, port
	}

	if raw, err := strconv.ParseUint(matches[1], 10, 16); err == nil {
		host = dir
		port = uint16(raw)
	}

	return host, port
}

func dsnPostgreSQLFallbacks(config *schema.StoragePostgreSQL, globalCACertPool *x509.CertPool, dsnConfig *pgx.ConnConfig) {
	dsnConfig.Fallbacks = make([]*pgconn.FallbackConfig, len(config.Servers))

	for i, server := range config.Servers {
		fallback := &pgconn.FallbackConfig{
			TLSConfig: loadPostgreSQLModernTLSConfig(server.TLS, globalCACertPool),
		}

		fallback.Host, fallback.Port = dsnPostgreSQLHostPort(server.Address)

		if fallback.Port == 0 && !server.Address.IsUnixDomainSocket() {
			fallback.Port = 5432
		}

		dsnConfig.Fallbacks[i] = fallback
	}
}

func loadPostgreSQLTLSConfig(config *schema.StoragePostgreSQL, globalCACertPool *x509.CertPool) (tlsConfig *tls.Config) {
	if config.TLS != nil {
		return loadPostgreSQLModernTLSConfig(config.TLS, globalCACertPool)
	} else if config.SSL != nil { //nolint:staticcheck
		return loadPostgreSQLLegacyTLSConfig(config, globalCACertPool)
	}

	return nil
}

func loadPostgreSQLModernTLSConfig(config *schema.TLS, globalCACertPool *x509.CertPool) (tlsConfig *tls.Config) {
	return utils.NewTLSConfig(config, globalCACertPool)
}

//nolint:staticcheck // Used for legacy purposes.
func loadPostgreSQLLegacyTLSConfig(config *schema.StoragePostgreSQL, globalCACertPool *x509.CertPool) (tlsConfig *tls.Config) {
	var (
		ca    *x509.Certificate
		certs []tls.Certificate
	)

	ca, certs = loadPostgreSQLLegacyTLSConfigFiles(config)

	switch config.SSL.Mode {
	case "disable":
		return nil
	default:
		var caCertPool *x509.CertPool

		if globalCACertPool == nil {
			caCertPool = x509.NewCertPool()
		} else {
			caCertPool = globalCACertPool.Clone()
		}

		if ca != nil {
			caCertPool.AddCert(ca)
		}

		tlsConfig = &tls.Config{
			Certificates:       certs,
			RootCAs:            caCertPool,
			InsecureSkipVerify: true, //nolint:gosec
		}

		switch {
		case config.SSL.Mode == "require" && config.SSL.RootCertificate != "" || config.SSL.Mode == "verify-ca":
			tlsConfig.VerifyConnection = newPostgreSQLVerifyConnectionFunc(tlsConfig)
			tlsConfig.VerifyPeerCertificate = newPostgreSQLVerifyPeerCertificateFunc(tlsConfig)
		case config.SSL.Mode == "verify-full":
			tlsConfig.InsecureSkipVerify = false

			if config.Address != nil {
				tlsConfig.ServerName = config.Address.Hostname()
			}
		}
	}

	return tlsConfig
}

//nolint:staticcheck // Used for legacy purposes.
func loadPostgreSQLLegacyTLSConfigFiles(config *schema.StoragePostgreSQL) (ca *x509.Certificate, certs []tls.Certificate) {
	var (
		err error
	)

	if config.SSL.RootCertificate != "" {
		var (
			data  []byte
			block *pem.Block
		)

		if data, err = os.ReadFile(config.SSL.RootCertificate); err != nil {
			return nil, nil
		}

		block, _ = pem.Decode(data)

		if ca, err = x509.ParseCertificate(block.Bytes); err != nil {
			return nil, nil
		}
	}

	if config.SSL.Certificate != "" && config.SSL.Key != "" {
		var (
			dataKey, dataCert []byte
		)

		if dataKey, err = os.ReadFile(config.SSL.Key); err != nil {
			return nil, nil
		}

		if dataCert, err = os.ReadFile(config.SSL.Certificate); err != nil {
			return nil, nil
		}

		var cert tls.Certificate

		if cert, err = tls.X509KeyPair(dataCert, dataKey); err != nil {
			return nil, nil
		}

		certs = []tls.Certificate{cert}
	}

	return ca, certs
}

func newPostgreSQLVerifyConnectionFunc(config *tls.Config) func(cs tls.ConnectionState) error {
	return func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errors.New("failed to parse certificate from server: no peer certificates")
		}

		opts := x509.VerifyOptions{
			Roots:         config.RootCAs,
			Intermediates: x509.NewCertPool(),
		}

		for _, cert := range state.PeerCertificates[1:] {
			opts.Intermediates.AddCert(cert)
		}

		_, err := state.PeerCertificates[0].Verify(opts)

		return err
	}
}

func newPostgreSQLVerifyPeerCertificateFunc(config *tls.Config) func(certificates [][]byte, _ [][]*x509.Certificate) (err error) {
	return func(certificates [][]byte, _ [][]*x509.Certificate) (err error) {
		certs := make([]*x509.Certificate, len(certificates))

		var cert *x509.Certificate

		for i, asn1Data := range certificates {
			if cert, err = x509.ParseCertificate(asn1Data); err != nil {
				return fmt.Errorf("failed to parse certificate from server: %w", err)
			}

			certs[i] = cert
		}

		opts := x509.VerifyOptions{
			Roots:         config.RootCAs,
			Intermediates: x509.NewCertPool(),
		}

		for _, cert = range certs[1:] {
			opts.Intermediates.AddCert(cert)
		}

		_, err = certs[0].Verify(opts)

		return err
	}
}
