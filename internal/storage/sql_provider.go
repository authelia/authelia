// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rpadovani/sqlx-v2"
	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/utils"
)

// NewProvider dynamically initializes a storage.Provider given a *schema.Configuration and *[x509.CertPool].
func NewProvider(config *schema.Configuration, caCertPool *x509.CertPool) (provider Provider, err error) {
	switch {
	case config.Storage.PostgreSQL != nil:
		return NewPostgreSQLProvider(config, caCertPool)
	case config.Storage.MySQL != nil:
		return NewMySQLProvider(config, caCertPool)
	case config.Storage.Local != nil:
		return NewSQLiteProvider(config)
	default:
		return nil, nil
	}
}

// NewSQLProvider generates a generic SQLProvider to be used with other SQL provider NewUp's.
func NewSQLProvider(config *schema.Configuration, name, driverName, dataSourceName string) (provider SQLProvider, err error) {
	var (
		db         *sqlx.DB
		encryption []byte
	)

	if encryption, err = utils.DeriveCryptographicKey([]byte(config.Storage.EncryptionKey), hkdfKeyInfo, sha256.New); err != nil {
		return provider, fmt.Errorf("error occurred deriving encryption key: %w", err)
	}

	if db, err = sqlx.Open(driverName, dataSourceName); err != nil {
		return provider, fmt.Errorf("error opening database: %w", err)
	}

	provider = SQLProvider{
		db:         &SQLXWrapDB{db},
		name:       name,
		driverName: driverName,
		config:     config,
		keys: SQLProviderKeys{
			encryption: encryption,
		},
		aad: aadRow,

		log: logging.Logger(),

		sqlInsertAuthenticationAttempt:                         fmt.Sprintf(queryFmtInsertAuthenticationLogEntry, tableAuthenticationLogs),
		sqlSelectAuthenticationLogsRegulationRecordsByUsername: fmt.Sprintf(queryFmtSelectAuthenticationLogsRegulationRecordsByUsername, tableAuthenticationLogs),
		sqlSelectAuthenticationLogsRegulationRecordsByRemoteIP: fmt.Sprintf(queryFmtSelectAuthenticationLogsRegulationRecordsByRemoteIP, tableAuthenticationLogs),
		sqlSelectAuthenticationLogsStats:                       fmt.Sprintf(queryFmtSelectAuthenticationLogsStats, tableAuthenticationLogs),
		sqlSelectAuthenticationLogsOldestTime:                  fmt.Sprintf(queryFmtSelectAuthenticationLogsOldestTime, tableAuthenticationLogs),
		sqlSelectAuthenticationLogsNewestTime:                  fmt.Sprintf(queryFmtSelectAuthenticationLogsNewestTime, tableAuthenticationLogs),
		sqlSelectTotalMinMaxAuthenticationLogs:                 fmt.Sprintf(queryFmtSelectTotalMinMaxAuthenticationLogs, tableAuthenticationLogs),
		sqlDeleteAuthenticationLogsBatch:                       fmt.Sprintf(queryFmtDeleteAuthenticationLogsBatch, tableAuthenticationLogs, tableAuthenticationLogs),

		sqlInsertBannedUser:         fmt.Sprintf(queryFmtInsertBannedUser, tableBannedUser),
		sqlSelectBannedUser:         fmt.Sprintf(queryFmtSelectBannedUser, tableBannedUser),
		sqlSelectBannedUserByID:     fmt.Sprintf(queryFmtSelectBannedUserByID, tableBannedUser),
		sqlSelectBannedUsers:        fmt.Sprintf(queryFmtSelectBannedUsers, tableBannedUser),
		sqlSelectBannedUserLastTime: fmt.Sprintf(queryFmtSelectBannedUserLastExpires, tableBannedUser),
		sqlRevokeBannedUser:         fmt.Sprintf(queryFmtRevokeBannedEntry, tableBannedUser),

		sqlInsertBannedIP:         fmt.Sprintf(queryFmtInsertBannedIP, tableBannedIP),
		sqlSelectBannedIP:         fmt.Sprintf(queryFmtSelectBannedIP, tableBannedIP),
		sqlSelectBannedIPByID:     fmt.Sprintf(queryFmtSelectBannedIPByID, tableBannedIP),
		sqlSelectBannedIPs:        fmt.Sprintf(queryFmtSelectBannedIPs, tableBannedIP),
		sqlSelectBannedIPLastTime: fmt.Sprintf(queryFmtSelectBannedIPLastExpires, tableBannedIP),
		sqlRevokeBannedIP:         fmt.Sprintf(queryFmtRevokeBannedEntry, tableBannedIP),

		sqlUpsertCachedData: fmt.Sprintf(queryFmtUpsertCachedData, tableCachedData),
		sqlSelectCachedData: fmt.Sprintf(queryFmtSelectCachedData, tableCachedData),
		sqlDeleteCachedData: fmt.Sprintf(queryFmtDeleteCachedData, tableCachedData),

		sqlUpsertNewUserMetadata:                       fmt.Sprintf(queryFmtUpsertNewUserMetadata, tableUserMetadata),
		sqlSelectUserMetadataByUsername:                fmt.Sprintf(queryFmtSelectUserByUsername, tableUserMetadata),
		sqlSelectAllUserInfoAndMetadata:                fmt.Sprintf(queryFmtSelectAllUserInfoAndMetadata, tableUserMetadata, tableUserPreferences, tableTOTPConfigurations, tableWebAuthnCredentials, tableDuoDevices),
		sqlSelectUserInfoAndMetadataByUsername:         fmt.Sprintf(queryFmtSelectUserInfoAndMetadataByUsername, tableUserMetadata, tableUserPreferences, tableTOTPConfigurations, tableWebAuthnCredentials, tableDuoDevices),
		sqlUpsertUserMetadataSignInByUsername:          fmt.Sprintf(queryFmtUpsertUserMetadataSignInByUsername, tableUserMetadata),
		sqlDeleteUserMetadataByUsername:                fmt.Sprintf(queryFmtDeleteUserMetadataByUsername, tableUserMetadata),
		sqlUpsertUserMetadataPasswordChangedByUsername: fmt.Sprintf(queryFmtUpsertUserMetadataPasswordChangedByUsername, tableUserMetadata),
		sqlSelectUserMetadataDetailsDigestByUsername:   fmt.Sprintf(queryFmtSelectUserMetadataDetailsDigestByUsername, tableUserMetadata),
		sqlUpsertUserMetadataDetailsDigestByUsername:   fmt.Sprintf(queryFmtUpsertUserMetadataDetailsDigestByUsername, tableUserMetadata),

		sqlUpsertSession:                     fmt.Sprintf(queryFmtUpsertSession, tableSession),
		sqlSelectSession:                     fmt.Sprintf(queryFmtSelectSession, tableSession),
		sqlSelectSessionByPublicID:           fmt.Sprintf(queryFmtSelectSessionByPublicID, tableSession),
		sqlSelectSessionSignatureByPublicID:  fmt.Sprintf(queryFmtSelectSessionSignatureByPublicID, tableSession),
		sqlSelectSessionLive:                 fmt.Sprintf(queryFmtSelectSessionLive, tableSession),
		sqlSelectSessionSignaturesByUsername: fmt.Sprintf(queryFmtSelectSessionSignaturesByUsername, tableSession),
		sqlUpdateSessionData:                 fmt.Sprintf(queryFmtUpdateSessionData, tableSession),
		sqlUpdateSessionDataIfUnchanged:      fmt.Sprintf(queryFmtUpdateSessionDataIfUnchanged, tableSession),
		sqlUpdateSessionExpiration:           fmt.Sprintf(queryFmtUpdateSessionExpiration, tableSession),
		sqlUpdateSessionSignature:            fmt.Sprintf(queryFmtUpdateSessionSignature, tableSession),
		sqlUpdateSessionDestroyed:            fmt.Sprintf(queryFmtUpdateSessionDestroyed, tableSession),
		sqlDeleteSessionExpired:              fmt.Sprintf(queryFmtDeleteSessionExpired, tableSession),

		sqlInsertIdentityVerification:  fmt.Sprintf(queryFmtInsertIdentityVerification, tableIdentityVerification),
		sqlConsumeIdentityVerification: fmt.Sprintf(queryFmtConsumeIdentityVerification, tableIdentityVerification),
		sqlRevokeIdentityVerification:  fmt.Sprintf(queryFmtRevokeIdentityVerification, tableIdentityVerification),
		sqlSelectIdentityVerification:  fmt.Sprintf(queryFmtSelectIdentityVerification, tableIdentityVerification),

		sqlDeleteIdentityVerificationsByUsername: fmt.Sprintf(queryFmtDeleteIdentityVerificationsByUsername, tableIdentityVerification),

		sqlInsertOneTimeCode:            fmt.Sprintf(queryFmtInsertOTC, tableOneTimeCode),
		sqlConsumeOneTimeCode:           fmt.Sprintf(queryFmtConsumeOTC, tableOneTimeCode),
		sqlRevokeOneTimeCode:            fmt.Sprintf(queryFmtRevokeOTC, tableOneTimeCode),
		sqlRevokeOneTimeCodeByID:        fmt.Sprintf(queryFmtRevokeOTCByID, tableOneTimeCode),
		sqlSelectOneTimeCode:            fmt.Sprintf(queryFmtSelectOTCBySignatureAndUsername, tableOneTimeCode),
		sqlSelectOneTimeCodeBySignature: fmt.Sprintf(queryFmtSelectOTCBySignature, tableOneTimeCode),
		sqlSelectOneTimeCodeByID:        fmt.Sprintf(queryFmtSelectOTCByID, tableOneTimeCode),
		sqlSelectOneTimeCodeByPublicID:  fmt.Sprintf(queryFmtSelectOTCByPublicID, tableOneTimeCode),

		sqlInsertRecoveryCode:                       fmt.Sprintf(queryFmtInsertRecoveryCode, tableRecoveryCodes),
		sqlSelectRecoveryCodeBySignatureAndUsername: fmt.Sprintf(queryFmtSelectRecoveryCodeBySignatureAndUsername, tableRecoveryCodes),
		sqlSelectRecoveryCodesByUsername:            fmt.Sprintf(queryFmtSelectRecoveryCodesByUsername, tableRecoveryCodes),
		sqlConsumeRecoveryCode:                      fmt.Sprintf(queryFmtConsumeRecoveryCode, tableRecoveryCodes),
		sqlRevokeRecoveryCodesByUsername:            fmt.Sprintf(queryFmtRevokeRecoveryCodesByUsername, tableRecoveryCodes),
		sqlLockRecoveryCodesByUsername:              fmt.Sprintf(queryFmtLockRecoveryCodesByUsername, tableRecoveryCodesLock),
		sqlCountUnusedRecoveryCodesByUsername:       fmt.Sprintf(queryFmtCountUnusedRecoveryCodesByUsername, tableRecoveryCodes),
		sqlCountUsersWithRecoveryCodes:              fmt.Sprintf(queryFmtCountUsersWithRecoveryCodes, tableRecoveryCodes),
		sqlCountUsersWithLowRecoveryCodes:           fmt.Sprintf(queryFmtCountUsersWithLowRecoveryCodes, tableRecoveryCodes),
		sqlCountUsersWithDepletedRecoveryCodes:      fmt.Sprintf(queryFmtCountUsersWithDepletedRecoveryCodes, tableRecoveryCodes),

		sqlUpsertTOTPConfig:  fmt.Sprintf(queryFmtUpsertTOTPConfiguration, tableTOTPConfigurations),
		sqlDeleteTOTPConfig:  fmt.Sprintf(queryFmtDeleteTOTPConfiguration, tableTOTPConfigurations),
		sqlSelectTOTPConfig:  fmt.Sprintf(queryFmtSelectTOTPConfiguration, tableTOTPConfigurations),
		sqlSelectTOTPConfigs: fmt.Sprintf(queryFmtSelectTOTPConfigurations, tableTOTPConfigurations),

		sqlUpdateTOTPConfigRecordSignIn:           fmt.Sprintf(queryFmtUpdateTOTPConfigRecordSignIn, tableTOTPConfigurations),
		sqlUpdateTOTPConfigRecordSignInByUsername: fmt.Sprintf(queryFmtUpdateTOTPConfigRecordSignInByUsername, tableTOTPConfigurations),

		sqlInsertTOTPHistory: fmt.Sprintf(queryFmtInsertTOTPHistory, tableTOTPHistory),
		sqlSelectTOTPHistory: fmt.Sprintf(queryFmtSelectTOTPHistory, tableTOTPHistory),

		sqlInsertWebAuthnUser:            fmt.Sprintf(queryFmtInsertWebAuthnUser, tableWebAuthnUsers),
		sqlSelectWebAuthnUser:            fmt.Sprintf(queryFmtSelectWebAuthnUser, tableWebAuthnUsers),
		sqlSelectWebAuthnUserByUserID:    fmt.Sprintf(queryFmtSelectWebAuthnUserByUserID, tableWebAuthnUsers),
		sqlDeleteWebAuthnUsersByUsername: fmt.Sprintf(queryFmtDeleteWebAuthnUsersByUsername, tableWebAuthnUsers),

		sqlInsertWebAuthnCredential:                           fmt.Sprintf(queryFmtInsertWebAuthnCredential, tableWebAuthnCredentials),
		sqlSelectWebAuthnCredentials:                          fmt.Sprintf(queryFmtSelectWebAuthnCredentials, tableWebAuthnCredentials),
		sqlSelectWebAuthnCredentialsByUsername:                fmt.Sprintf(queryFmtSelectWebAuthnCredentialsByUsername, tableWebAuthnCredentials),
		sqlSelectWebAuthnCredentialsByRPIDByUsername:          fmt.Sprintf(queryFmtSelectWebAuthnCredentialsByRPIDByUsername, tableWebAuthnCredentials),
		sqlSelectWebAuthnCredentialByID:                       fmt.Sprintf(queryFmtSelectWebAuthnCredentialByID, tableWebAuthnCredentials),
		sqlUpdateWebAuthnCredentialDescriptionByUsernameAndID: fmt.Sprintf(queryFmtUpdateUpdateWebAuthnCredentialDescriptionByUsernameAndID, tableWebAuthnCredentials),
		sqlUpdateWebAuthnCredentialRecordSignIn:               fmt.Sprintf(queryFmtUpdateWebAuthnCredentialRecordSignIn, tableWebAuthnCredentials),
		sqlDeleteWebAuthnCredential:                           fmt.Sprintf(queryFmtDeleteWebAuthnCredential, tableWebAuthnCredentials),
		sqlDeleteWebAuthnCredentialByUsername:                 fmt.Sprintf(queryFmtDeleteWebAuthnCredentialByUsername, tableWebAuthnCredentials),
		sqlDeleteWebAuthnCredentialByUsernameAndDisplayName:   fmt.Sprintf(queryFmtDeleteWebAuthnCredentialByUsernameAndDescription, tableWebAuthnCredentials),

		sqlUpsertDuoDevice: fmt.Sprintf(queryFmtUpsertDuoDevice, tableDuoDevices),
		sqlDeleteDuoDevice: fmt.Sprintf(queryFmtDeleteDuoDevice, tableDuoDevices),
		sqlSelectDuoDevice: fmt.Sprintf(queryFmtSelectDuoDevice, tableDuoDevices),

		sqlInsertMobileCredential:                                   fmt.Sprintf(queryFmtInsertMobileCredential, tableMobileCredentials),
		sqlSelectMobileCredentialByDeviceID:                         fmt.Sprintf(queryFmtSelectMobileCredentialByDeviceID, tableMobileCredentials),
		sqlSelectMobileCredentialByID:                               fmt.Sprintf(queryFmtSelectMobileCredentialByID, tableMobileCredentials),
		sqlSelectMobileCredentialsByUsername:                        fmt.Sprintf(queryFmtSelectMobileCredentialsByUsername, tableMobileCredentials),
		sqlUpdateMobileCredentialPullIDs:                            fmt.Sprintf(queryFmtUpdateMobileCredentialPullIDs, tableMobileCredentials),
		sqlUpdateMobileCredentialName:                               fmt.Sprintf(queryFmtUpdateMobileCredentialName, tableMobileCredentials),
		sqlUpdateMobileCredentialNonceMode:                          fmt.Sprintf(queryFmtUpdateMobileCredentialNonceMode, tableMobileCredentials),
		sqlUpdateMobileCredentialLastUsed:                           fmt.Sprintf(queryFmtUpdateMobileCredentialLastUsed, tableMobileCredentials),
		sqlDeleteMobileCredential:                                   fmt.Sprintf(queryFmtDeleteMobileCredential, tableMobileCredentials),
		sqlDeleteMobileCredentialRequestNoncesByDeviceID:            fmt.Sprintf(queryFmtDeleteMobileCredentialRequestNoncesByDeviceID, tableMobileCredentialRequestNonces),
		sqlClearMobileCredentialChallengeBindings:                   fmt.Sprintf(queryFmtClearMobileCredentialChallengeBindingsByDeviceID, tableMobileCredentialChallenges),
		sqlInsertMobileCredentialRegistration:                       fmt.Sprintf(queryFmtInsertMobileCredentialRegistration, tableMobileCredentialRegistrations),
		sqlSelectMobileCredentialRegistrationByCode:                 fmt.Sprintf(queryFmtSelectMobileCredentialRegistrationByCode, tableMobileCredentialRegistrations),
		sqlSelectMobileCredentialRegistrationByConfirmationID:       fmt.Sprintf(queryFmtSelectMobileCredentialRegistrationByConfirmationID, tableMobileCredentialRegistrations),
		sqlSelectMobileCredentialRegistrationByPortalBinding:        fmt.Sprintf(queryFmtSelectMobileCredentialRegistrationByPortalBinding, tableMobileCredentialRegistrations),
		sqlUpdateMobileCredentialRegistration:                       fmt.Sprintf(queryFmtUpdateMobileCredentialRegistration, tableMobileCredentialRegistrations),
		sqlCancelMobileCredentialRegistrations:                      fmt.Sprintf(queryFmtCancelMobileCredentialRegistrations, tableMobileCredentialRegistrations),
		sqlInsertMobileCredentialChallenge:                          fmt.Sprintf(queryFmtInsertMobileCredentialChallenge, tableMobileCredentialChallenges),
		sqlSelectMobileCredentialChallengeByConfirmationID:          fmt.Sprintf(queryFmtSelectMobileCredentialChallengeByConfirmationID, tableMobileCredentialChallenges),
		sqlSelectMobileCredentialChallengeByPortalBinding:           fmt.Sprintf(queryFmtSelectMobileCredentialChallengeByPortalBinding, tableMobileCredentialChallenges),
		sqlSelectMobileCredentialChallengePending:                   fmt.Sprintf(queryFmtSelectMobileCredentialChallengePending, tableMobileCredentialChallenges),
		sqlConsumeMobileCredentialChallenge:                         fmt.Sprintf(queryFmtConsumeMobileCredentialChallenge, tableMobileCredentialChallenges),
		sqlUpdateMobileCredentialChallengeDecision:                  fmt.Sprintf(queryFmtUpdateMobileCredentialChallengeDecision, tableMobileCredentialChallenges),
		sqlUpdateMobileCredentialChallenge:                          fmt.Sprintf(queryFmtUpdateMobileCredentialChallenge, tableMobileCredentialChallenges),
		sqlVoidMobileCredentialChallengesByPortalBinding:            fmt.Sprintf(queryFmtVoidMobileCredentialChallengesByPortalBinding, tableMobileCredentialChallenges),
		sqlInsertMobileCredentialRequestNonce:                       fmt.Sprintf(queryFmtInsertMobileCredentialRequestNonce, tableMobileCredentialRequestNonces),
		sqlDeleteMobileCredentialRequestNoncesExpired:               fmt.Sprintf(queryFmtDeleteMobileCredentialRequestNoncesExpired, tableMobileCredentialRequestNonces),
		sqlDeleteMobileCredentialRegistrationsStale:                 fmt.Sprintf(queryFmtDeleteMobileCredentialRegistrationsStale, tableMobileCredentialRegistrations),
		sqlClearMobileCredentialRegistrationServerPrivateKeys:       fmt.Sprintf(queryFmtClearMobileCredentialRegistrationServerPrivateKeysExpired, tableMobileCredentialRegistrations),
		sqlClearMobileCredentialRegistrationRegistrationPrivateKeys: fmt.Sprintf(queryFmtClearMobileCredentialRegistrationRegistrationPrivateKeysExpired, tableMobileCredentialRegistrations),
		sqlDeleteMobileCredentialChallengesStale:                    fmt.Sprintf(queryFmtDeleteMobileCredentialChallengesStale, tableMobileCredentialChallenges),

		sqlUpsertPreferred2FAMethod:        fmt.Sprintf(queryFmtUpsertPreferred2FAMethod, tableUserPreferences),
		sqlSelectPreferred2FAMethod:        fmt.Sprintf(queryFmtSelectPreferred2FAMethod, tableUserPreferences),
		sqlDeleteUserPreferencesByUsername: fmt.Sprintf(queryFmtDeleteUserPreferencesByUsername, tableUserPreferences),
		sqlSelectUserInfo:                  fmt.Sprintf(queryFmtSelectUserInfoByUsername, tableUserPreferences, tableTOTPConfigurations, tableWebAuthnCredentials, tableDuoDevices, tableMobileCredentials),

		sqlInsertUserOpaqueIdentifier:            fmt.Sprintf(queryFmtInsertUserOpaqueIdentifier, tableUserOpaqueIdentifier),
		sqlSelectUserOpaqueIdentifier:            fmt.Sprintf(queryFmtSelectUserOpaqueIdentifier, tableUserOpaqueIdentifier),
		sqlSelectUserOpaqueIdentifiers:           fmt.Sprintf(queryFmtSelectUserOpaqueIdentifiers, tableUserOpaqueIdentifier),
		sqlSelectUserOpaqueIdentifierBySignature: fmt.Sprintf(queryFmtSelectUserOpaqueIdentifierBySignature, tableUserOpaqueIdentifier),

		sqlInsertExternalIdentityLink:                fmt.Sprintf(queryFmtInsertExternalIdentityLink, tableUserExternalIdentityLinks),
		sqlSelectExternalIdentityLinkBySubject:       fmt.Sprintf(queryFmtSelectExternalIdentityLinkBySubject, tableUserExternalIdentityLinks),
		sqlSelectExternalIdentityLinksByUsername:     fmt.Sprintf(queryFmtSelectExternalIdentityLinksByUsername, tableUserExternalIdentityLinks),
		sqlSelectExternalIdentityLinkByID:            fmt.Sprintf(queryFmtSelectExternalIdentityLinkByID, tableUserExternalIdentityLinks),
		sqlUpdateExternalIdentityLinkSignIn:          fmt.Sprintf(queryFmtUpdateExternalIdentityLinkSignIn, tableUserExternalIdentityLinks),
		sqlDeleteExternalIdentityLinkByUsernameAndID: fmt.Sprintf(queryFmtDeleteExternalIdentityLinkByUsernameAndID, tableUserExternalIdentityLinks),

		sqlInsertOAuth2BlacklistedJTI:               fmt.Sprintf(queryFmtInsertOAuth2BlacklistedJTI, tableOAuth2BlacklistedJTI),
		sqlInsertOAuth2BlacklistedIssuerJTI:         fmt.Sprintf(queryFmtInsertOAuth2BlacklistedIssuerJTI, tableOAuth2BlacklistedIssuerJTI),
		sqlSelectOAuth2BlacklistedIssuerJTI:         fmt.Sprintf(queryFmtSelectOAuth2BlacklistedIssuerJTI, tableOAuth2BlacklistedIssuerJTI),
		sqlDeleteExpiredOAuth2BlacklistedIssuerJTIs: fmt.Sprintf(queryFmtDeleteExpiredOAuth2BlacklistedIssuerJTIs, tableOAuth2BlacklistedIssuerJTI),
		sqlInsertOAuth2RequestReplay:                fmt.Sprintf(queryFmtInsertOAuth2RequestReplay, tableOAuth2RequestReplay),

		sqlDeleteExpiredOAuth2BlacklistedJTIs: fmt.Sprintf(queryFmtDeleteExpiredOAuth2BlacklistedJTIs, tableOAuth2BlacklistedJTI),
		sqlDeleteExpiredOAuth2RequestReplays:  fmt.Sprintf(queryFmtDeleteExpiredOAuth2RequestReplays, tableOAuth2RequestReplay),

		sqlUpdateOAuth2RefreshTokenSessionRequest: fmt.Sprintf(queryFmtUpdateOAuth2RefreshTokenSessionRequest, tableOAuth2RefreshTokenSession),
		sqlDecideOAuth2DeviceCodeSession:          fmt.Sprintf(queryFmtDecideOAuth2DeviceCodeSession, tableOAuth2DeviceCodeSession),
		sqlClaimOAuth2DeviceCodeSession:           fmt.Sprintf(queryFmtClaimOAuth2DeviceCodeSession, tableOAuth2DeviceCodeSession),
		sqlDenyOAuth2DeviceCodeSession:            fmt.Sprintf(queryFmtDenyOAuth2DeviceCodeSession, tableOAuth2DeviceCodeSession),
		sqlSelectOAuth2BlacklistedJTI:             fmt.Sprintf(queryFmtSelectOAuth2BlacklistedJTI, tableOAuth2BlacklistedJTI),

		sqlUpsertOAuth2DPoPProof:         fmt.Sprintf(queryFmtUpsertOAuth2DPoPProof, tableOAuth2DPoPProof),
		sqlDeleteExpiredOAuth2DPoPProofs: fmt.Sprintf(queryFmtDeleteExpiredOAuth2DPoPProofs, tableOAuth2DPoPProof),

		sqlInsertOAuth2DPoPNonce:            fmt.Sprintf(queryFmtInsertOAuth2DPoPNonce, tableOAuth2DPoPNonce),
		sqlSelectOAuth2DPoPNonce:            fmt.Sprintf(queryFmtSelectOAuth2DPoPNonce, tableOAuth2DPoPNonce),
		sqlDeleteExpiredOAuth2DPoPNonces:    fmt.Sprintf(queryFmtDeleteExpiredOAuth2DPoPNonces, tableOAuth2DPoPNonce),
		sqlInsertOAuth2SessionID:            fmt.Sprintf(queryFmtInsertOAuth2SessionID, tableOAuth2SessionID),
		sqlSelectOAuth2SessionIDBySector:    fmt.Sprintf(queryFmtSelectOAuth2SessionIDBySector, tableOAuth2SessionID),
		sqlSelectOAuth2SessionIDBySessionID: fmt.Sprintf(queryFmtSelectOAuth2SessionIDBySessionID, tableOAuth2SessionID),
		sqlSelectOAuth2SessionIDsOldest:     fmt.Sprintf(queryFmtSelectOAuth2SessionIDsOldest, tableOAuth2SessionID),
		sqlSelectOAuth2SessionIDLatest:      fmt.Sprintf(queryFmtSelectOAuth2SessionIDLatest, tableOAuth2SessionID),

		sqlInsertOAuth2PARContext: fmt.Sprintf(queryFmtInsertOAuth2PARContext, tableOAuth2PARContext),
		sqlUpdateOAuth2PARContext: fmt.Sprintf(queryFmtUpdateOAuth2PARContext, tableOAuth2PARContext),
		sqlSelectOAuth2PARContext: fmt.Sprintf(queryFmtSelectOAuth2PARContext, tableOAuth2PARContext),
		sqlRevokeOAuth2PARContext: fmt.Sprintf(queryFmtRevokeOAuth2Session, tableOAuth2PARContext),

		sqlInsertOAuth2ConsentPreConfiguration:            fmt.Sprintf(queryFmtInsertOAuth2ConsentPreConfiguration, tableOAuth2ConsentPreConfiguration),
		sqlSelectOAuth2ConsentPreConfigurations:           fmt.Sprintf(queryFmtSelectOAuth2ConsentPreConfigurations, tableOAuth2ConsentPreConfiguration),
		sqlRevokeOAuth2ConsentPreConfigurationsByUsername: fmt.Sprintf(queryFmtRevokeOAuth2ConsentPreConfigurationsByUsername, tableOAuth2ConsentPreConfiguration, tableUserOpaqueIdentifier),

		sqlInsertOAuth2ConsentSession:                      fmt.Sprintf(queryFmtInsertOAuth2ConsentSession, tableOAuth2ConsentSession),
		sqlExpireOAuth2ConsentSessionsByUsername:           fmt.Sprintf(queryFmtExpireOAuth2ConsentSessionsByUsername, tableOAuth2ConsentSession, tableUserOpaqueIdentifier),
		sqlUpdateOAuth2ConsentSessionResponseByID:          fmt.Sprintf(queryFmtUpdateOAuth2ConsentSessionResponseByID, tableOAuth2ConsentSession),
		sqlUpdateOAuth2ConsentSessionResponseByChallengeID: fmt.Sprintf(queryFmtUpdateOAuth2ConsentSessionResponseByChallengeID, tableOAuth2ConsentSession),
		sqlUpdateOAuth2ConsentSessionGranted:               fmt.Sprintf(queryFmtUpdateOAuth2ConsentSessionGranted, tableOAuth2ConsentSession),
		sqlUpdateOAuth2ConsentSessionBinding:               fmt.Sprintf(queryFmtUpdateOAuth2ConsentSessionBinding, tableOAuth2ConsentSession),
		sqlUpdateOAuth2ConsentSessionSubjectClear:          fmt.Sprintf(queryFmtUpdateOAuth2ConsentSessionSubjectClear, tableOAuth2ConsentSession),
		sqlSelectOAuth2ConsentSessionByChallengeID:         fmt.Sprintf(queryFmtSelectOAuth2ConsentSessionByChallengeID, tableOAuth2ConsentSession),
		sqlSelectOAuth2ConsentSessionLatestGranted:         fmt.Sprintf(queryFmtSelectOAuth2ConsentSessionLatestGranted, tableOAuth2ConsentSession),

		sqlCountStaleOAuth2ConsentSessions:                fmt.Sprintf(queryFmtCountStaleOAuth2ConsentSessions, tableOAuth2ConsentSession, tableOAuth2AccessTokenSession, tableOAuth2RefreshTokenSession),
		sqlDeleteExpiredOAuth2DeviceCodeSessions:          fmt.Sprintf(queryFmtDeleteExpiredOAuth2DeviceCodeSessions, tableOAuth2DeviceCodeSession),
		sqlDeleteExpiredOAuth2PushedAuthorizationSessions: fmt.Sprintf(queryFmtDeleteExpiredOAuth2PushedAuthorizationSessions, tableOAuth2PARContext),
		sqlDeleteExpiredOAuth2ConsentSessions:             fmt.Sprintf(queryFmtDeleteExpiredOAuth2ConsentSessions, tableOAuth2ConsentSession),
		sqlDeleteStaleOAuth2ConsentSessions:               fmt.Sprintf(queryFmtDeleteStaleOAuth2ConsentSessions, tableOAuth2ConsentSession, tableOAuth2AccessTokenSession, tableOAuth2RefreshTokenSession),

		sqlInsertOAuth2AccessTokenSession:                fmt.Sprintf(queryFmtInsertOAuth2Session, tableOAuth2AccessTokenSession),
		sqlSelectOAuth2AccessTokenSession:                fmt.Sprintf(queryFmtSelectOAuth2Session, tableOAuth2AccessTokenSession),
		sqlRevokeOAuth2AccessTokenSession:                fmt.Sprintf(queryFmtRevokeOAuth2Session, tableOAuth2AccessTokenSession),
		sqlRevokeOAuth2AccessTokenSessionByRequestID:     fmt.Sprintf(queryFmtRevokeOAuth2SessionByRequestID, tableOAuth2AccessTokenSession),
		sqlDeactivateOAuth2AccessTokenSession:            fmt.Sprintf(queryFmtDeactivateOAuth2Session, tableOAuth2AccessTokenSession),
		sqlDeactivateOAuth2AccessTokenSessionByRequestID: fmt.Sprintf(queryFmtDeactivateOAuth2SessionByRequestID, tableOAuth2AccessTokenSession),
		sqlRevokeOAuth2AccessTokenSessionsByUsername:     fmt.Sprintf(queryFmtRevokeOAuth2SessionsByUsername, tableOAuth2AccessTokenSession, tableUserOpaqueIdentifier),

		sqlInsertOAuth2AuthorizeCodeSession:                fmt.Sprintf(queryFmtInsertOAuth2Session, tableOAuth2AuthorizeCodeSession),
		sqlSelectOAuth2AuthorizeCodeSession:                fmt.Sprintf(queryFmtSelectOAuth2Session, tableOAuth2AuthorizeCodeSession),
		sqlRevokeOAuth2AuthorizeCodeSession:                fmt.Sprintf(queryFmtRevokeOAuth2Session, tableOAuth2AuthorizeCodeSession),
		sqlRevokeOAuth2AuthorizeCodeSessionByRequestID:     fmt.Sprintf(queryFmtRevokeOAuth2SessionByRequestID, tableOAuth2AuthorizeCodeSession),
		sqlDeactivateOAuth2AuthorizeCodeSession:            fmt.Sprintf(queryFmtDeactivateOAuth2Session, tableOAuth2AuthorizeCodeSession),
		sqlDeactivateOAuth2AuthorizeCodeSessionByRequestID: fmt.Sprintf(queryFmtDeactivateOAuth2SessionByRequestID, tableOAuth2AuthorizeCodeSession),
		sqlRevokeOAuth2AuthorizeCodeSessionsByUsername:     fmt.Sprintf(queryFmtRevokeOAuth2SessionsByUsername, tableOAuth2AuthorizeCodeSession, tableUserOpaqueIdentifier),

		sqlInsertOAuth2DeviceCodeSession:              fmt.Sprintf(queryFmtInsertOAuth2DeviceCodeSession, tableOAuth2DeviceCodeSession),
		sqlSelectOAuth2DeviceCodeSession:              fmt.Sprintf(queryFmtSelectOAuth2DeviceCodeSession, tableOAuth2DeviceCodeSession),
		sqlUpdateOAuth2DeviceCodeSession:              fmt.Sprintf(queryFmtUpdateOAuth2DeviceCodeSession, tableOAuth2DeviceCodeSession),
		sqlUpdateOAuth2DeviceCodeSessionData:          fmt.Sprintf(queryFmtUpdateOAuth2DeviceCodeSessionData, tableOAuth2DeviceCodeSession),
		sqlUpdateOAuth2DeviceCodeSessionPolling:       fmt.Sprintf(queryFmtUpdateOAuth2DeviceCodeSessionPolling, tableOAuth2DeviceCodeSession),
		sqlDeactivateOAuth2DeviceCodeSession:          fmt.Sprintf(queryFmtDeactivateOAuth2Session, tableOAuth2DeviceCodeSession),
		sqlSelectOAuth2DeviceCodeSessionByUserCode:    fmt.Sprintf(queryFmtSelectOAuth2DeviceCodeSessionByUserCode, tableOAuth2DeviceCodeSession),
		sqlSelectOAuth2DeviceCodeSessionByChallengeID: fmt.Sprintf(queryFmtSelectOAuth2DeviceCodeSessionByChallengeID, tableOAuth2DeviceCodeSession),
		sqlRevokeOAuth2DeviceCodeSessionsByUsername:   fmt.Sprintf(queryFmtRevokeOAuth2SessionsByUsername, tableOAuth2DeviceCodeSession, tableUserOpaqueIdentifier),

		sqlInsertOAuth2OpenIDConnectSession:                fmt.Sprintf(queryFmtInsertOAuth2Session, tableOAuth2OpenIDConnectSession),
		sqlSelectOAuth2OpenIDConnectSession:                fmt.Sprintf(queryFmtSelectOAuth2Session, tableOAuth2OpenIDConnectSession),
		sqlRevokeOAuth2OpenIDConnectSession:                fmt.Sprintf(queryFmtRevokeOAuth2Session, tableOAuth2OpenIDConnectSession),
		sqlRevokeOAuth2OpenIDConnectSessionByRequestID:     fmt.Sprintf(queryFmtRevokeOAuth2SessionByRequestID, tableOAuth2OpenIDConnectSession),
		sqlDeactivateOAuth2OpenIDConnectSession:            fmt.Sprintf(queryFmtDeactivateOAuth2Session, tableOAuth2OpenIDConnectSession),
		sqlDeactivateOAuth2OpenIDConnectSessionByRequestID: fmt.Sprintf(queryFmtDeactivateOAuth2SessionByRequestID, tableOAuth2OpenIDConnectSession),
		sqlRevokeOAuth2OpenIDConnectSessionsByUsername:     fmt.Sprintf(queryFmtRevokeOAuth2SessionsByUsername, tableOAuth2OpenIDConnectSession, tableUserOpaqueIdentifier),

		sqlInsertOAuth2PKCERequestSession:                fmt.Sprintf(queryFmtInsertOAuth2Session, tableOAuth2PKCERequestSession),
		sqlSelectOAuth2PKCERequestSession:                fmt.Sprintf(queryFmtSelectOAuth2Session, tableOAuth2PKCERequestSession),
		sqlRevokeOAuth2PKCERequestSession:                fmt.Sprintf(queryFmtRevokeOAuth2Session, tableOAuth2PKCERequestSession),
		sqlRevokeOAuth2PKCERequestSessionByRequestID:     fmt.Sprintf(queryFmtRevokeOAuth2SessionByRequestID, tableOAuth2PKCERequestSession),
		sqlDeactivateOAuth2PKCERequestSession:            fmt.Sprintf(queryFmtDeactivateOAuth2Session, tableOAuth2PKCERequestSession),
		sqlDeactivateOAuth2PKCERequestSessionByRequestID: fmt.Sprintf(queryFmtDeactivateOAuth2SessionByRequestID, tableOAuth2PKCERequestSession),
		sqlRevokeOAuth2PKCERequestSessionsByUsername:     fmt.Sprintf(queryFmtRevokeOAuth2SessionsByUsername, tableOAuth2PKCERequestSession, tableUserOpaqueIdentifier),

		sqlInsertOAuth2RefreshTokenSession:                fmt.Sprintf(queryFmtInsertOAuth2RefreshTokenSession, tableOAuth2RefreshTokenSession),
		sqlSelectOAuth2RefreshTokenSessionState:           fmt.Sprintf(queryFmtSelectOAuth2RefreshTokenSessionState, tableOAuth2RefreshTokenSession),
		sqlSelectOAuth2RefreshTokenSession:                fmt.Sprintf(queryFmtSelectOAuth2RefreshTokenSession, tableOAuth2RefreshTokenSession),
		sqlSelectOAuth2RefreshTokenSessionTX:              fmt.Sprintf(queryFmtSelectOAuth2RefreshTokenSession, tableOAuth2RefreshTokenSession),
		sqlUpdateOAuth2RefreshTokenSessionGraceDeadline:   fmt.Sprintf(queryFmtUpdateOAuth2RefreshTokenSessionGraceDeadline, tableOAuth2RefreshTokenSession),
		sqlRevokeOAuth2RefreshTokenSession:                fmt.Sprintf(queryFmtRevokeOAuth2Session, tableOAuth2RefreshTokenSession),
		sqlRevokeOAuth2RefreshTokenSessionByRequestID:     fmt.Sprintf(queryFmtRevokeOAuth2SessionByRequestID, tableOAuth2RefreshTokenSession),
		sqlDeactivateOAuth2RefreshTokenSession:            fmt.Sprintf(queryFmtDeactivateOAuth2Session, tableOAuth2RefreshTokenSession),
		sqlDeactivateOAuth2RefreshTokenSessionByRequestID: fmt.Sprintf(queryFmtDeactivateOAuth2SessionByRequestID, tableOAuth2RefreshTokenSession),
		sqlRevokeOAuth2RefreshTokenSessionsByUsername:     fmt.Sprintf(queryFmtRevokeOAuth2SessionsByUsername, tableOAuth2RefreshTokenSession, tableUserOpaqueIdentifier),

		sqlInsertMigration:       fmt.Sprintf(queryFmtInsertMigration, tableMigrations),
		sqlSelectMigrations:      fmt.Sprintf(queryFmtSelectMigrations, tableMigrations),
		sqlSelectLatestMigration: fmt.Sprintf(queryFmtSelectLatestMigration, tableMigrations),

		sqlInsertEncryptionValue: fmt.Sprintf(queryFmtInsertEncryptionValue, tableEncryption),
		sqlUpsertEncryptionValue: fmt.Sprintf(queryFmtUpsertEncryptionValue, tableEncryption),
		sqlSelectEncryptionValue: fmt.Sprintf(queryFmtSelectEncryptionValue, tableEncryption),

		sqlFmtRenameTable: queryFmtRenameTable,

		sqlOAuth2Logout: newSQLOAuth2LogoutQueries(name, func(query string) string { return query }),
	}

	return provider, nil
}

// SQLProvider is a storage provider persisting data in a SQL database.
type SQLProvider struct {
	db SQLXDB

	name       string
	driverName string
	schema     string
	config     *schema.Configuration

	keys SQLProviderKeys
	aad  EncryptionAAD

	log *logrus.Logger

	// Table: authentication_logs.
	sqlInsertAuthenticationAttempt                         string
	sqlSelectAuthenticationLogsRegulationRecordsByUsername string
	sqlSelectAuthenticationLogsRegulationRecordsByRemoteIP string
	sqlSelectAuthenticationLogsStats                       string
	sqlSelectAuthenticationLogsOldestTime                  string
	sqlSelectAuthenticationLogsNewestTime                  string
	sqlSelectTotalMinMaxAuthenticationLogs                 string
	sqlDeleteAuthenticationLogsBatch                       string
	// Table: banned_user.
	sqlInsertBannedUser         string
	sqlSelectBannedUser         string
	sqlSelectBannedUserByID     string
	sqlSelectBannedUsers        string
	sqlSelectBannedUserLastTime string
	sqlRevokeBannedUser         string

	// Table: banned_ip.
	sqlInsertBannedIP         string
	sqlSelectBannedIP         string
	sqlSelectBannedIPByID     string
	sqlSelectBannedIPs        string
	sqlSelectBannedIPLastTime string
	sqlRevokeBannedIP         string

	// Table: cached_data.
	sqlUpsertCachedData string
	sqlSelectCachedData string
	sqlDeleteCachedData string

	// Table: user_metadata.
	sqlUpsertNewUserMetadata                       string
	sqlSelectUserMetadataByUsername                string
	sqlSelectAllUserInfoAndMetadata                string
	sqlSelectUserInfoAndMetadataByUsername         string
	sqlDeleteUserMetadataByUsername                string
	sqlUpsertUserMetadataPasswordChangedByUsername string
	sqlUpsertUserMetadataSignInByUsername          string
	sqlSelectUserMetadataDetailsDigestByUsername   string
	sqlUpsertUserMetadataDetailsDigestByUsername   string

	// Table: session.
	sqlUpsertSession                     string
	sqlSelectSession                     string
	sqlSelectSessionByPublicID           string
	sqlSelectSessionSignatureByPublicID  string
	sqlSelectSessionLive                 string
	sqlSelectSessionSignaturesByUsername string
	sqlUpdateSessionData                 string
	sqlUpdateSessionDataIfUnchanged      string
	sqlUpdateSessionExpiration           string
	sqlUpdateSessionSignature            string
	sqlUpdateSessionDestroyed            string
	sqlDeleteSessionExpired              string

	// Table: identity_verification.
	sqlInsertIdentityVerification  string
	sqlConsumeIdentityVerification string
	sqlRevokeIdentityVerification  string
	sqlSelectIdentityVerification  string

	sqlDeleteIdentityVerificationsByUsername string

	// Table: one_time_code.
	sqlInsertOneTimeCode            string
	sqlConsumeOneTimeCode           string
	sqlRevokeOneTimeCode            string
	sqlRevokeOneTimeCodeByID        string
	sqlSelectOneTimeCode            string
	sqlSelectOneTimeCodeBySignature string
	sqlSelectOneTimeCodeByID        string
	sqlSelectOneTimeCodeByPublicID  string

	// Table: recovery_codes.
	sqlInsertRecoveryCode                       string
	sqlSelectRecoveryCodeBySignatureAndUsername string
	sqlSelectRecoveryCodesByUsername            string
	sqlConsumeRecoveryCode                      string
	sqlRevokeRecoveryCodesByUsername            string
	sqlLockRecoveryCodesByUsername              string
	sqlCountUnusedRecoveryCodesByUsername       string
	sqlCountUsersWithRecoveryCodes              string
	sqlCountUsersWithLowRecoveryCodes           string
	sqlCountUsersWithDepletedRecoveryCodes      string

	// Table: totp_configurations.
	sqlUpsertTOTPConfig  string
	sqlDeleteTOTPConfig  string
	sqlSelectTOTPConfig  string
	sqlSelectTOTPConfigs string

	sqlUpdateTOTPConfigRecordSignIn           string
	sqlUpdateTOTPConfigRecordSignInByUsername string

	// Table: totp_history.
	sqlInsertTOTPHistory string
	sqlSelectTOTPHistory string

	// Table: webauthn_users.
	sqlInsertWebAuthnUser            string
	sqlSelectWebAuthnUser            string
	sqlSelectWebAuthnUserByUserID    string
	sqlDeleteWebAuthnUsersByUsername string

	// Table: webauthn_credentials.
	sqlInsertWebAuthnCredential                  string
	sqlSelectWebAuthnCredentials                 string
	sqlSelectWebAuthnCredentialsByUsername       string
	sqlSelectWebAuthnCredentialsByRPIDByUsername string
	sqlSelectWebAuthnCredentialByID              string

	sqlUpdateWebAuthnCredentialDescriptionByUsernameAndID string
	sqlUpdateWebAuthnCredentialRecordSignIn               string

	sqlDeleteWebAuthnCredential                         string
	sqlDeleteWebAuthnCredentialByUsername               string
	sqlDeleteWebAuthnCredentialByUsernameAndDisplayName string

	// Table: duo_devices.
	sqlUpsertDuoDevice string
	sqlDeleteDuoDevice string
	sqlSelectDuoDevice string

	// Tables: mobile_credential_*.
	sqlInsertMobileCredential                                   string
	sqlSelectMobileCredentialByDeviceID                         string
	sqlSelectMobileCredentialByID                               string
	sqlSelectMobileCredentialsByUsername                        string
	sqlUpdateMobileCredentialPullIDs                            string
	sqlUpdateMobileCredentialName                               string
	sqlUpdateMobileCredentialNonceMode                          string
	sqlUpdateMobileCredentialLastUsed                           string
	sqlDeleteMobileCredential                                   string
	sqlDeleteMobileCredentialRequestNoncesByDeviceID            string
	sqlClearMobileCredentialChallengeBindings                   string
	sqlInsertMobileCredentialRegistration                       string
	sqlSelectMobileCredentialRegistrationByCode                 string
	sqlSelectMobileCredentialRegistrationByConfirmationID       string
	sqlSelectMobileCredentialRegistrationByPortalBinding        string
	sqlUpdateMobileCredentialRegistration                       string
	sqlCancelMobileCredentialRegistrations                      string
	sqlInsertMobileCredentialChallenge                          string
	sqlSelectMobileCredentialChallengeByConfirmationID          string
	sqlSelectMobileCredentialChallengeByPortalBinding           string
	sqlSelectMobileCredentialChallengePending                   string
	sqlConsumeMobileCredentialChallenge                         string
	sqlUpdateMobileCredentialChallengeDecision                  string
	sqlUpdateMobileCredentialChallenge                          string
	sqlVoidMobileCredentialChallengesByPortalBinding            string
	sqlInsertMobileCredentialRequestNonce                       string
	sqlDeleteMobileCredentialRequestNoncesExpired               string
	sqlDeleteMobileCredentialRegistrationsStale                 string
	sqlClearMobileCredentialRegistrationServerPrivateKeys       string
	sqlClearMobileCredentialRegistrationRegistrationPrivateKeys string
	sqlDeleteMobileCredentialChallengesStale                    string

	// Table: user_preferences.
	sqlUpsertPreferred2FAMethod        string
	sqlSelectPreferred2FAMethod        string
	sqlSelectUserInfo                  string
	sqlDeleteUserPreferencesByUsername string

	// Table: user_opaque_identifier.
	sqlInsertUserOpaqueIdentifier            string
	sqlSelectUserOpaqueIdentifier            string
	sqlSelectUserOpaqueIdentifiers           string
	sqlSelectUserOpaqueIdentifierBySignature string

	// Table: user_external_identity_links.
	sqlInsertExternalIdentityLink                string
	sqlSelectExternalIdentityLinkBySubject       string
	sqlSelectExternalIdentityLinksByUsername     string
	sqlSelectExternalIdentityLinkByID            string
	sqlUpdateExternalIdentityLinkSignIn          string
	sqlDeleteExternalIdentityLinkByUsernameAndID string

	// Table: migrations.
	sqlInsertMigration       string
	sqlSelectMigrations      string
	sqlSelectLatestMigration string

	// Table: encryption.
	sqlInsertEncryptionValue string
	sqlUpsertEncryptionValue string
	sqlSelectEncryptionValue string

	// Table: oauth2_consent_preconfiguration.
	sqlInsertOAuth2ConsentPreConfiguration            string
	sqlSelectOAuth2ConsentPreConfigurations           string
	sqlRevokeOAuth2ConsentPreConfigurationsByUsername string

	// Table: oauth2_consent_session.
	sqlInsertOAuth2ConsentSession                      string
	sqlExpireOAuth2ConsentSessionsByUsername           string
	sqlUpdateOAuth2ConsentSessionResponseByID          string
	sqlUpdateOAuth2ConsentSessionResponseByChallengeID string
	sqlUpdateOAuth2ConsentSessionGranted               string
	sqlUpdateOAuth2ConsentSessionBinding               string
	sqlUpdateOAuth2ConsentSessionSubjectClear          string
	sqlSelectOAuth2ConsentSessionByChallengeID         string
	sqlSelectOAuth2ConsentSessionLatestGranted         string

	sqlCountStaleOAuth2ConsentSessions                string
	sqlDeleteStaleOAuth2ConsentSessions               string
	sqlDeleteExpiredOAuth2ConsentSessions             string
	sqlDeleteExpiredOAuth2DeviceCodeSessions          string
	sqlDeleteExpiredOAuth2PushedAuthorizationSessions string

	// Table: oauth2_authorization_code_session.
	sqlInsertOAuth2AuthorizeCodeSession                string
	sqlSelectOAuth2AuthorizeCodeSession                string
	sqlRevokeOAuth2AuthorizeCodeSession                string
	sqlRevokeOAuth2AuthorizeCodeSessionByRequestID     string
	sqlDeactivateOAuth2AuthorizeCodeSession            string
	sqlDeactivateOAuth2AuthorizeCodeSessionByRequestID string
	sqlRevokeOAuth2AuthorizeCodeSessionsByUsername     string

	// Table: oauth2_device_code_session.
	sqlInsertOAuth2DeviceCodeSession              string
	sqlSelectOAuth2DeviceCodeSession              string
	sqlUpdateOAuth2DeviceCodeSession              string
	sqlUpdateOAuth2DeviceCodeSessionData          string
	sqlUpdateOAuth2DeviceCodeSessionPolling       string
	sqlDeactivateOAuth2DeviceCodeSession          string
	sqlSelectOAuth2DeviceCodeSessionByUserCode    string
	sqlSelectOAuth2DeviceCodeSessionByChallengeID string
	sqlRevokeOAuth2DeviceCodeSessionsByUsername   string

	// Table: oauth2_access_token_session.
	sqlInsertOAuth2AccessTokenSession                string
	sqlSelectOAuth2AccessTokenSession                string
	sqlRevokeOAuth2AccessTokenSession                string
	sqlRevokeOAuth2AccessTokenSessionByRequestID     string
	sqlDeactivateOAuth2AccessTokenSession            string
	sqlDeactivateOAuth2AccessTokenSessionByRequestID string
	sqlRevokeOAuth2AccessTokenSessionsByUsername     string

	// Table: oauth2_openid_connect_session.
	sqlInsertOAuth2OpenIDConnectSession                string
	sqlSelectOAuth2OpenIDConnectSession                string
	sqlRevokeOAuth2OpenIDConnectSession                string
	sqlRevokeOAuth2OpenIDConnectSessionByRequestID     string
	sqlDeactivateOAuth2OpenIDConnectSession            string
	sqlDeactivateOAuth2OpenIDConnectSessionByRequestID string
	sqlRevokeOAuth2OpenIDConnectSessionsByUsername     string

	// Table: oauth2_par_context.
	sqlInsertOAuth2PARContext string
	sqlUpdateOAuth2PARContext string
	sqlSelectOAuth2PARContext string
	sqlRevokeOAuth2PARContext string

	// Table: oauth2_pkce_request_session.
	sqlInsertOAuth2PKCERequestSession                string
	sqlSelectOAuth2PKCERequestSession                string
	sqlRevokeOAuth2PKCERequestSession                string
	sqlRevokeOAuth2PKCERequestSessionByRequestID     string
	sqlDeactivateOAuth2PKCERequestSession            string
	sqlDeactivateOAuth2PKCERequestSessionByRequestID string
	sqlRevokeOAuth2PKCERequestSessionsByUsername     string

	// Table: oauth2_refresh_token_session.
	sqlInsertOAuth2RefreshTokenSession                string
	sqlSelectOAuth2RefreshTokenSessionState           string
	sqlSelectOAuth2RefreshTokenSession                string
	sqlSelectOAuth2RefreshTokenSessionTX              string
	sqlUpdateOAuth2RefreshTokenSessionGraceDeadline   string
	sqlRevokeOAuth2RefreshTokenSession                string
	sqlRevokeOAuth2RefreshTokenSessionByRequestID     string
	sqlDeactivateOAuth2RefreshTokenSession            string
	sqlDeactivateOAuth2RefreshTokenSessionByRequestID string
	sqlRevokeOAuth2RefreshTokenSessionsByUsername     string

	sqlInsertOAuth2BlacklistedJTI string

	sqlInsertOAuth2BlacklistedIssuerJTI         string
	sqlSelectOAuth2BlacklistedIssuerJTI         string
	sqlDeleteExpiredOAuth2BlacklistedIssuerJTIs string
	sqlInsertOAuth2RequestReplay                string

	sqlDeleteExpiredOAuth2BlacklistedJTIs string
	sqlDeleteExpiredOAuth2RequestReplays  string

	sqlUpdateOAuth2RefreshTokenSessionRequest string
	sqlDecideOAuth2DeviceCodeSession          string
	sqlClaimOAuth2DeviceCodeSession           string
	sqlDenyOAuth2DeviceCodeSession            string
	sqlSelectOAuth2BlacklistedJTI             string

	// Table: oauth2_dpop_proof.
	sqlUpsertOAuth2DPoPProof         string
	sqlDeleteExpiredOAuth2DPoPProofs string

	// Table: oauth2_dpop_nonce.
	sqlInsertOAuth2DPoPNonce         string
	sqlSelectOAuth2DPoPNonce         string
	sqlDeleteExpiredOAuth2DPoPNonces string
	// Table: oauth2_session_id.
	sqlInsertOAuth2SessionID            string
	sqlSelectOAuth2SessionIDBySector    string
	sqlSelectOAuth2SessionIDBySessionID string
	sqlSelectOAuth2SessionIDsOldest     string
	sqlSelectOAuth2SessionIDLatest      string

	// Tables: oauth2_*_session, oauth2_par_context, and oauth2_session_id for logout.
	sqlOAuth2Logout sqlOAuth2LogoutQueries

	// Utility.
	sqlSelectExistingTables string
	sqlFmtRenameTable       string
}

// SQLProviderKeys are the cryptography keys used by a SQLProvider.
type SQLProviderKeys struct {
	encryption       []byte
	otcHMAC          []byte
	otpHMAC          []byte
	recoveryCodeHMAC []byte

	externalIdentityLinkHMAC []byte
}

func (p *SQLProvider) conn(ctx context.Context) (conn SQLXConnection) {
	if tx, ok := ctx.Value(ctxKeyTransaction).(SQLXTx); ok && tx != nil {
		return tx
	}

	if c, ok := ctx.Value(ctxKeyConnection).(SQLXConnection); ok && c != nil {
		return c
	}

	return p.db
}

// StartupCheck implements the provider startup check interface.
func (p *SQLProvider) StartupCheck() (err error) {
	// TODO: Decide if this is needed, or if it should be configurable.
	for i := 0; i < 19; i++ {
		if i != 0 {
			time.Sleep(time.Millisecond * 500)
		}

		if err = p.db.Ping(); err == nil {
			break
		}
	}

	if err != nil {
		return fmt.Errorf("error pinging database: %w", err)
	}

	p.log.Infof("Storage schema is being checked for updates")

	ctx := context.Background()

	var result EncryptionValidationResult

	if result, err = p.SchemaEncryptionCheckKey(ctx, false); err != nil && !errors.Is(err, ErrSchemaEncryptionVersionUnsupported) {
		return err
	}

	if !result.Success() {
		return ErrSchemaEncryptionInvalidKey
	}

	switch err = p.SchemaMigrate(ctx, true, SchemaLatest); {
	case err == nil:
		break
	case errors.Is(err, ErrSchemaAlreadyUpToDate):
		p.log.Infof("Storage schema is already up to date")
	default:
		return fmt.Errorf("error during schema migrate: %w", err)
	}

	if p.keys.otcHMAC, err = p.getHMACOneTimeCode(ctx); err != nil {
		return fmt.Errorf("failed to initialize the hmac one-time code signature key during startup: %w", err)
	}

	if p.keys.otpHMAC, err = p.getHMACOneTimePassword(ctx); err != nil {
		return fmt.Errorf("failed to initialize the hmac one-time password signature key during startup: %w", err)
	}

	if p.keys.recoveryCodeHMAC, err = p.getHMACRecoveryCode(ctx); err != nil {
		return fmt.Errorf("failed to initialize the hmac recovery code signature key during startup: %w", err)
	}

	if p.keys.externalIdentityLinkHMAC, err = p.getHMACExternalIdentityLink(ctx); err != nil {
		return fmt.Errorf("failed to initialize the hmac external identity link signature key during startup: %w", err)
	}

	return nil
}

// BeginTX begins a transaction with the storage provider when applicable.
func (p *SQLProvider) BeginTX(ctx context.Context) (c context.Context, err error) {
	var tx SQLXTx

	if tx, err = p.db.BeginTxx(ctx, nil); err != nil {
		return nil, err
	}

	return context.WithValue(ctx, ctxKeyTransaction, tx), nil
}

// Commit performs a storage provider commit when applicable.
func (p *SQLProvider) Commit(ctx context.Context) (err error) {
	tx, ok := ctx.Value(ctxKeyTransaction).(SQLXTx)

	if !ok {
		return errors.New("could not retrieve tx")
	}

	return tx.Commit()
}

// Rollback performs a storage provider rollback when applicable.
func (p *SQLProvider) Rollback(ctx context.Context) (err error) {
	tx, ok := ctx.Value(ctxKeyTransaction).(SQLXTx)

	if !ok {
		return errors.New("could not retrieve tx")
	}

	return tx.Rollback()
}

// Close the underlying storage provider.
func (p *SQLProvider) Close() (err error) {
	return p.db.Close()
}

// CreateNewUserMetadata adds a new user's metadata record to the storage provider along with the user's creation date,
// replacing any existing record for the user so the last sign in and last password change dates are cleared.
func (p *SQLProvider) CreateNewUserMetadata(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertNewUserMetadata, username, time.Now()); err != nil {
		return fmt.Errorf("error creating new user Metadata for user '%s': %w", username, err)
	}

	return nil
}

// LoadUserMetadataByUsername load the user Metadata for a specific user.
func (p *SQLProvider) LoadUserMetadataByUsername(ctx context.Context, username string) (userMetadata model.UserInfo, err error) {
	var lastLoggedIn, lastPasswordChange, userCreatedAt sql.NullTime

	err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectUserMetadataByUsername, username).Scan(
		&userMetadata.Username,
		&lastLoggedIn,
		&lastPasswordChange,
		&userCreatedAt,
	)

	switch {
	case err == nil:
		if lastLoggedIn.Valid {
			userMetadata.LastLoggedIn = &lastLoggedIn.Time
		}

		if lastPasswordChange.Valid {
			userMetadata.LastPasswordChange = &lastPasswordChange.Time
		}

		if userCreatedAt.Valid {
			userMetadata.UserCreatedAt = &userCreatedAt.Time
		}

		return userMetadata, nil
	case errors.Is(err, sql.ErrNoRows):
		return model.UserInfo{}, sql.ErrNoRows
	default:
		return model.UserInfo{}, fmt.Errorf("error retrieving user Metadata for user '%s': %w", username, err)
	}
}

// UpdateUserSignInDateByUsername saves the provided time as the last time a user logged in successfully, creating
// the user metadata record if it does not exist.
func (p *SQLProvider) UpdateUserSignInDateByUsername(ctx context.Context, username string, signedInAt time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertUserMetadataSignInByUsername, username, signedInAt); err != nil {
		return fmt.Errorf("error updating latest sign in time for user '%s': %w", username, err)
	}

	return nil
}

// LoadUserDetailsDigest loads the digest of the details of a specific user and the time the details last changed,
// returning nil if neither has been saved.
func (p *SQLProvider) LoadUserDetailsDigest(ctx context.Context, username string) (digest *model.UserDetailsDigest, err error) {
	var (
		value   sql.NullString
		updated sql.NullTime
	)

	err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectUserMetadataDetailsDigestByUsername, username).Scan(&value, &updated)

	switch {
	case err == nil:
		if !value.Valid || !updated.Valid {
			return nil, nil
		}

		return &model.UserDetailsDigest{Digest: value.String, UpdatedAt: updated.Time}, nil
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	default:
		return nil, fmt.Errorf("error retrieving the user details digest for user '%s': %w", username, err)
	}
}

// SaveUserDetailsDigest saves the digest of the details of a specific user and the time the details last changed,
// creating the user metadata record if it does not exist.
func (p *SQLProvider) SaveUserDetailsDigest(ctx context.Context, username string, digest model.UserDetailsDigest) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertUserMetadataDetailsDigestByUsername, username, digest.Digest, digest.UpdatedAt); err != nil {
		return fmt.Errorf("error saving the user details digest for user '%s': %w", username, err)
	}

	return nil
}

// DeleteUserByUsername deletes a specific user from the storage provider.
func (p *SQLProvider) DeleteUserByUsername(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteUserMetadataByUsername, username); err != nil {
		return fmt.Errorf("error deleting user Metadata for user '%s': %w", username, err)
	}

	return nil
}

// DeleteUserPreferencesByUsername deletes the preferences of a specific user from the storage provider.
func (p *SQLProvider) DeleteUserPreferencesByUsername(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteUserPreferencesByUsername, username); err != nil {
		return fmt.Errorf("error deleting preferences for user '%s': %w", username, err)
	}

	return nil
}

// DeleteWebAuthnUsersByUsername deletes the WebAuthn user handles of a specific user for every relying party from the
// storage provider.
func (p *SQLProvider) DeleteWebAuthnUsersByUsername(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteWebAuthnUsersByUsername, username); err != nil {
		return fmt.Errorf("error deleting WebAuthn user handles for user '%s': %w", username, err)
	}

	return nil
}

// RevokeOAuth2SessionsByUsername deactivates and revokes every OAuth 2.0 session, revokes every OAuth 2.0 consent
// pre-configuration, and expires every OAuth 2.0 consent session of every opaque identifier of a specific user in a
// single transaction. The opaque identifiers themselves are retained. The refresh token sessions and then the access
// token sessions are revoked first, so a refresh token rotation that is in flight is blocked by or invalidated by the
// revocation, and they are revoked again last, so tokens a rotation committed while the other statements ran are
// revoked as well.
func (p *SQLProvider) RevokeOAuth2SessionsByUsername(ctx context.Context, username string) (err error) {
	var tx SQLXTx

	if tx, err = p.db.BeginTxx(ctx, nil); err != nil {
		return fmt.Errorf("error beginning transaction to revoke oauth2 sessions for user '%s': %w", username, err)
	}

	now := time.Now()

	queries := []struct {
		name  string
		query string
		args  []any
	}{
		{"refresh token sessions", p.sqlRevokeOAuth2RefreshTokenSessionsByUsername, []any{username}},
		{"access token sessions", p.sqlRevokeOAuth2AccessTokenSessionsByUsername, []any{username}},
		{"authorize code sessions", p.sqlRevokeOAuth2AuthorizeCodeSessionsByUsername, []any{username}},
		{"device code sessions", p.sqlRevokeOAuth2DeviceCodeSessionsByUsername, []any{username}},
		{"openid connect sessions", p.sqlRevokeOAuth2OpenIDConnectSessionsByUsername, []any{username}},
		{"pkce request sessions", p.sqlRevokeOAuth2PKCERequestSessionsByUsername, []any{username}},
		{"consent pre-configurations", p.sqlRevokeOAuth2ConsentPreConfigurationsByUsername, []any{username}},
		{"consent sessions", p.sqlExpireOAuth2ConsentSessionsByUsername, []any{now, now, username}},
		{"refresh token sessions", p.sqlRevokeOAuth2RefreshTokenSessionsByUsername, []any{username}},
		{"access token sessions", p.sqlRevokeOAuth2AccessTokenSessionsByUsername, []any{username}},
	}

	for _, q := range queries {
		if _, err = tx.ExecContext(ctx, q.query, q.args...); err != nil {
			err = fmt.Errorf("error revoking oauth2 %s for user '%s': %w", q.name, username, err)

			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				return fmt.Errorf("%w: error rolling back transaction: %w", err, rollbackErr)
			}

			return err
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("error committing transaction to revoke oauth2 sessions for user '%s': %w", username, err)
	}

	return nil
}

// UpdatePasswordChangedDateByUsername saves the provided time as the last time a user changed their password,
// creating the user metadata record if it does not exist.
func (p *SQLProvider) UpdatePasswordChangedDateByUsername(ctx context.Context, username string, changedAt time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertUserMetadataPasswordChangedByUsername, username, changedAt); err != nil {
		return fmt.Errorf("error updating latest password change time for user '%s': %w", username, err)
	}

	return nil
}

// SavePreferred2FAMethod save the preferred method for 2FA for a username to the storage provider.
func (p *SQLProvider) SavePreferred2FAMethod(ctx context.Context, username string, method string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertPreferred2FAMethod, username, method); err != nil {
		return fmt.Errorf("error upserting preferred two factor method for user '%s': %w", username, err)
	}

	return nil
}

// LoadPreferred2FAMethod load the preferred method for 2FA for a username from the storage provider.
func (p *SQLProvider) LoadPreferred2FAMethod(ctx context.Context, username string) (method string, err error) {
	err = p.conn(ctx).GetContext(ctx, &method, p.sqlSelectPreferred2FAMethod, username)

	switch {
	case err == nil:
		return method, nil
	case errors.Is(err, sql.ErrNoRows):
		return "", sql.ErrNoRows
	default:
		return "", fmt.Errorf("error selecting preferred two factor method for user '%s': %w", username, err)
	}
}

// LoadUserInfo loads the model.UserInfo from the storage provider.
func (p *SQLProvider) LoadUserInfo(ctx context.Context, username string) (info model.UserInfo, err error) {
	err = p.conn(ctx).GetContext(ctx, &info, p.sqlSelectUserInfo, username, username, username, username, username)

	switch {
	case err == nil, errors.Is(err, sql.ErrNoRows):
		return info, nil
	default:
		return model.UserInfo{}, fmt.Errorf("error selecting user info for user '%s': %w", username, err)
	}
}

// LoadAllUserInfoAndMetadata loads the model.UserInfo from the storage provider for all users.
func (p *SQLProvider) LoadAllUserInfoAndMetadata(ctx context.Context) (info []model.UserInfo, err error) {
	rows, err := p.conn(ctx).QueryContext(ctx, p.sqlSelectAllUserInfoAndMetadata)
	if err != nil {
		return nil, fmt.Errorf("error selecting user info and Metadata for all users: %w", err)
	}

	defer rows.Close()

	var users []model.UserInfo

	for rows.Next() {
		var user model.UserInfo

		err := rows.Scan(
			&user.Username,
			&user.Method,
			&user.LastLoggedIn,
			&user.LastPasswordChange,
			&user.UserCreatedAt,
			&user.HasTOTP,
			&user.HasWebAuthn,
			&user.HasDuo,
		)
		if err != nil {
			return nil, fmt.Errorf("error scanning all user info and metadata: %w", err)
		}

		users = append(users, user)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user info and metadata: %w", err)
	}

	return users, nil
}

// LoadUserInfoAndMetadataByUsername loads the model.UserInfo from the storage provider for a specific user, returning
// [sql.ErrNoRows] when the user has no stored data.
func (p *SQLProvider) LoadUserInfoAndMetadataByUsername(ctx context.Context, username string) (info model.UserInfo, err error) {
	err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectUserInfoAndMetadataByUsername, username).Scan(
		&info.Username,
		&info.Method,
		&info.LastLoggedIn,
		&info.LastPasswordChange,
		&info.UserCreatedAt,
		&info.HasTOTP,
		&info.HasWebAuthn,
		&info.HasDuo,
	)

	switch {
	case err == nil:
		return info, nil
	case errors.Is(err, sql.ErrNoRows):
		return model.UserInfo{}, sql.ErrNoRows
	default:
		return model.UserInfo{}, fmt.Errorf("error selecting user info and metadata for user '%s': %w", username, err)
	}
}

// SaveUserOpaqueIdentifier saves a new opaque user identifier to the storage provider.
func (p *SQLProvider) SaveUserOpaqueIdentifier(ctx context.Context, subject model.UserOpaqueIdentifier) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertUserOpaqueIdentifier, subject.Service, subject.SectorID, subject.Username, subject.Identifier); err != nil {
		return fmt.Errorf("error inserting user opaque id for user '%s' with opaque id '%s': %w", subject.Username, subject.Identifier, err)
	}

	return nil
}

// LoadUserOpaqueIdentifier selects an opaque user identifier from the storage provider.
func (p *SQLProvider) LoadUserOpaqueIdentifier(ctx context.Context, identifier uuid.UUID) (subject *model.UserOpaqueIdentifier, err error) {
	subject = &model.UserOpaqueIdentifier{}

	if err = p.conn(ctx).GetContext(ctx, subject, p.sqlSelectUserOpaqueIdentifier, identifier); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, nil
		default:
			return nil, fmt.Errorf("error selecting user opaque id with value '%s': %w", identifier, err)
		}
	}

	return subject, nil
}

// LoadUserOpaqueIdentifiers selects an opaque user identifiers from the storage provider.
func (p *SQLProvider) LoadUserOpaqueIdentifiers(ctx context.Context) (identifiers []model.UserOpaqueIdentifier, err error) {
	var rows *sqlx.Rows

	if rows, err = p.conn(ctx).QueryxContext(ctx, p.sqlSelectUserOpaqueIdentifiers); err != nil {
		return nil, fmt.Errorf("error selecting user opaque identifiers: %w", err)
	}

	var opaqueID *model.UserOpaqueIdentifier

	for rows.Next() {
		opaqueID = &model.UserOpaqueIdentifier{}

		if err = rows.StructScan(opaqueID); err != nil {
			return nil, fmt.Errorf("error selecting user opaque identifiers: error scanning row: %w", err)
		}

		identifiers = append(identifiers, *opaqueID)
	}

	return identifiers, nil
}

// LoadUserOpaqueIdentifierBySignature selects an opaque user identifier from the storage provider given a service name, sector id, and username.
func (p *SQLProvider) LoadUserOpaqueIdentifierBySignature(ctx context.Context, service, sectorID, username string) (subject *model.UserOpaqueIdentifier, err error) {
	subject = &model.UserOpaqueIdentifier{}

	if err = p.conn(ctx).GetContext(ctx, subject, p.sqlSelectUserOpaqueIdentifierBySignature, service, sectorID, username); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, nil
		default:
			return nil, fmt.Errorf("error selecting user opaque with service '%s' and sector '%s' for username '%s': %w", service, sectorID, username, err)
		}
	}

	return subject, nil
}

// SaveExternalIdentityLink saves an external identity link to the storage provider. The link is signed as it is saved,
// so any signature it carries is replaced.
func (p *SQLProvider) SaveExternalIdentityLink(ctx context.Context, link model.ExternalIdentityLink) (err error) {
	link.Signature = p.externalIdentityLinkHMACSignature(&link)

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertExternalIdentityLink,
		link.CreatedAt, link.LastUsedAt, link.Type, link.Provider, link.Issuer, link.Subject, link.Username, link.RemoteUsername, link.Email, link.Signature); err != nil {
		return fmt.Errorf("error inserting external identity link for user '%s': %w", link.Username, err)
	}

	return nil
}

// LoadExternalIdentityLinkBySubject loads an external identity link by the provider type, issuer, and subject. The link is
// only returned when all three match and its signature is valid.
func (p *SQLProvider) LoadExternalIdentityLinkBySubject(ctx context.Context, providerType, issuer, subject string) (link *model.ExternalIdentityLink, err error) {
	link = &model.ExternalIdentityLink{}

	if err = p.conn(ctx).GetContext(ctx, link, p.sqlSelectExternalIdentityLinkBySubject, providerType, issuer, subject); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoExternalIdentityLink
		}

		return nil, fmt.Errorf("error selecting external identity link with type '%s' and issuer '%s': %w", providerType, issuer, err)
	}

	if err = p.verifyExternalIdentityLink(link); err != nil {
		return nil, err
	}

	link.SignatureValid = true

	return link, nil
}

// LoadExternalIdentityLinksByUsername loads all external identity links for a user. Every link is returned, including a
// link whose signature is not valid, as a link the user is unable to see is a link they are unable to remove, and one
// link per provider per user is permitted so it would prevent them from linking that provider again. The SignatureValid
// value of each link reports whether it was verified.
func (p *SQLProvider) LoadExternalIdentityLinksByUsername(ctx context.Context, username string) (links []model.ExternalIdentityLink, err error) {
	if err = p.conn(ctx).SelectContext(ctx, &links, p.sqlSelectExternalIdentityLinksByUsername, username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoExternalIdentityLink
		}

		return nil, fmt.Errorf("error selecting external identity links for user '%s': %w", username, err)
	}

	for i := range links {
		links[i].SignatureValid = verifyExternalIdentityLinkSignature(p.keys.externalIdentityLinkHMAC, &links[i])
	}

	return links, nil
}

// LoadExternalIdentityLinkByID loads an external identity link by its id. The link is only returned when its signature
// is valid.
func (p *SQLProvider) LoadExternalIdentityLinkByID(ctx context.Context, id int) (link *model.ExternalIdentityLink, err error) {
	link = &model.ExternalIdentityLink{}

	if err = p.conn(ctx).GetContext(ctx, link, p.sqlSelectExternalIdentityLinkByID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoExternalIdentityLink
		}

		return nil, fmt.Errorf("error selecting external identity link with id '%d': %w", id, err)
	}

	if err = p.verifyExternalIdentityLink(link); err != nil {
		return nil, err
	}

	link.SignatureValid = true

	return link, nil
}

// UpdateExternalIdentityLinkSignIn updates the last used timestamp of an external identity link.
func (p *SQLProvider) UpdateExternalIdentityLinkSignIn(ctx context.Context, id int, lastUsedAt time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateExternalIdentityLinkSignIn, lastUsedAt, id); err != nil {
		return fmt.Errorf("error updating external identity link with id '%d': %w", id, err)
	}

	return nil
}

// DeleteExternalIdentityLink deletes an external identity link owned by the given user.
func (p *SQLProvider) DeleteExternalIdentityLink(ctx context.Context, username string, id int) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExternalIdentityLinkByUsernameAndID, username, id); err != nil {
		return fmt.Errorf("error deleting external identity link with id '%d' for user '%s': %w", id, username, err)
	}

	return nil
}

// SaveTOTPConfiguration save a TOTP configuration of a given user in the storage provider.
func (p *SQLProvider) SaveTOTPConfiguration(ctx context.Context, config model.TOTPConfiguration) (err error) {
	if config.Secret, err = utils.Encrypt(config.Secret, p.aad.Get(tableTOTPConfigurations, columnSecret, config.Username), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting TOTP configuration secret for user '%s': %w", config.Username, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertTOTPConfig,
		config.CreatedAt, config.LastUsedAt,
		config.Username, config.Issuer,
		config.Algorithm, config.Digits, config.Period, config.Secret); err != nil {
		return fmt.Errorf("error upserting TOTP configuration for user '%s': %w", config.Username, err)
	}

	return nil
}

// UpdateTOTPConfigurationSignIn updates a registered TOTP configuration in the storage provider with the relevant sign in information.
func (p *SQLProvider) UpdateTOTPConfigurationSignIn(ctx context.Context, id int, lastUsedAt sql.NullTime) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateTOTPConfigRecordSignIn, lastUsedAt, id); err != nil {
		return fmt.Errorf("error updating TOTP configuration id %d: %w", id, err)
	}

	return nil
}

// DeleteTOTPConfiguration delete a TOTP configuration from the storage provider given a username.
func (p *SQLProvider) DeleteTOTPConfiguration(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteTOTPConfig, username); err != nil {
		return fmt.Errorf("error deleting TOTP configuration for user '%s': %w", username, err)
	}

	return nil
}

// LoadTOTPConfiguration load a TOTP configuration given a username from the storage provider.
func (p *SQLProvider) LoadTOTPConfiguration(ctx context.Context, username string) (config *model.TOTPConfiguration, err error) {
	config = &model.TOTPConfiguration{}

	if err = p.conn(ctx).GetContext(ctx, config, p.sqlSelectTOTPConfig, username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoTOTPConfiguration
		}

		return nil, fmt.Errorf("error selecting TOTP configuration for user '%s': %w", username, err)
	}

	if config.Secret, err = utils.Decrypt(config.Secret, p.aad.Get(tableTOTPConfigurations, columnSecret, config.Username), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting TOTP secret for user '%s': %w", username, err)
	}

	return config, nil
}

// SaveTOTPHistory saves a TOTP history item in the storage provider.
func (p *SQLProvider) SaveTOTPHistory(ctx context.Context, username string, step uint64) (err error) {
	signature := p.otpHMACSignature([]byte(strconv.FormatUint(step, 10)), []byte(username))

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertTOTPHistory, username, signature); err != nil {
		return fmt.Errorf("error inserting TOTP history for user '%s': %w", username, err)
	}

	return nil
}

// ExistsTOTPHistory checks if a TOTP history item exists in the storage provider.
func (p *SQLProvider) ExistsTOTPHistory(ctx context.Context, username string, step uint64) (exists bool, err error) {
	var count int

	signature := p.otpHMACSignature([]byte(strconv.FormatUint(step, 10)), []byte(username))

	if err = p.conn(ctx).GetContext(ctx, &count, p.sqlSelectTOTPHistory, username, signature); err != nil {
		return false, fmt.Errorf("error checking if TOTP history exists: %w", err)
	}

	return count != 0, nil
}

// LoadTOTPConfigurations load a set of TOTP configurations from the storage provider.
func (p *SQLProvider) LoadTOTPConfigurations(ctx context.Context, limit, page int) (configs []model.TOTPConfiguration, err error) {
	configs = make([]model.TOTPConfiguration, 0, limit)

	if err = p.conn(ctx).SelectContext(ctx, &configs, p.sqlSelectTOTPConfigs, limit, limit*page); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting TOTP configurations: %w", err)
	}

	for i, c := range configs {
		if configs[i].Secret, err = utils.Decrypt(c.Secret, p.aad.Get(tableTOTPConfigurations, columnSecret, c.Username), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting TOTP configuration for user '%s': %w", c.Username, err)
		}
	}

	return configs, nil
}

// SaveWebAuthnUser saves a registered WebAuthn user to the storage provider.
func (p *SQLProvider) SaveWebAuthnUser(ctx context.Context, user model.WebAuthnUser) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertWebAuthnUser, user.RPID, user.Username, user.UserID); err != nil {
		return fmt.Errorf("error inserting WebAuthn user '%s' with relying party id '%s': %w", user.Username, user.RPID, err)
	}

	return nil
}

// LoadWebAuthnUser loads a registered WebAuthn user from the storage provider.
func (p *SQLProvider) LoadWebAuthnUser(ctx context.Context, rpid, username string) (user *model.WebAuthnUser, err error) {
	user = &model.WebAuthnUser{}

	if err = p.conn(ctx).GetContext(ctx, user, p.sqlSelectWebAuthnUser, rpid, username); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, nil
		default:
			return nil, fmt.Errorf("error selecting WebAuthn user '%s' with relying party id '%s': %w", username, rpid, err)
		}
	}

	return user, nil
}

// LoadWebAuthnUserByUserID loads a registered WebAuthn user from the storage provider.
func (p *SQLProvider) LoadWebAuthnUserByUserID(ctx context.Context, rpid, userID string) (user *model.WebAuthnUser, err error) {
	user = &model.WebAuthnUser{}

	if err = p.conn(ctx).GetContext(ctx, user, p.sqlSelectWebAuthnUserByUserID, rpid, userID); err != nil {
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, nil
		default:
			return nil, fmt.Errorf("error selecting WebAuthn user with user id '%s' and relying party id '%s': %w", userID, rpid, err)
		}
	}

	return user, nil
}

// SaveWebAuthnCredential saves a registered WebAuthn credential to the storage provider.
func (p *SQLProvider) SaveWebAuthnCredential(ctx context.Context, credential model.WebAuthnCredential) (err error) {
	if credential.PublicKey, err = utils.Encrypt(credential.PublicKey, p.aad.GetIssuer(tableWebAuthnCredentials, "public_key", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting WebAuthn credential public key for user '%s' kid '%x': %w", credential.Username, credential.KID, err)
	}

	if len(credential.Attestation) != 0 {
		if credential.Attestation, err = utils.Encrypt(credential.Attestation, p.aad.GetIssuer(tableWebAuthnCredentials, "attestation", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
			return fmt.Errorf("error encrypting WebAuthn credential attestation for user '%s' kid '%x': %w", credential.Username, credential.KID, err)
		}
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertWebAuthnCredential,
		credential.CreatedAt, credential.LastUsedAt, credential.RPID, credential.Username, credential.Description,
		credential.KID, credential.AAGUID, credential.AttestationType, credential.AttestationFormat, credential.Attachment, credential.Transport,
		credential.SignCount, credential.CloneWarning, credential.Legacy, credential.Discoverable, credential.Present, credential.Verified,
		credential.BackupEligible, credential.BackupState, credential.PublicKey, credential.Attestation,
	); err != nil {
		return fmt.Errorf("error inserting WebAuthn credential for user '%s' kid '%x': %w", credential.Username, credential.KID, err)
	}

	return nil
}

// UpdateWebAuthnCredentialDescription updates a registered WebAuthn credential in the storage provider changing the
// description.
func (p *SQLProvider) UpdateWebAuthnCredentialDescription(ctx context.Context, username string, credentialID int, description string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateWebAuthnCredentialDescriptionByUsernameAndID, description, username, credentialID); err != nil {
		return fmt.Errorf("error updating WebAuthn credential description to '%s' for credential id '%d': %w", description, credentialID, err)
	}

	return nil
}

// UpdateWebAuthnCredentialSignIn updates a registered WebAuthn credential in the storage provider changing the
// information that should be changed in the event of a successful sign in. The public key and attestation are
// re-encrypted because the Additional Authenticated Data is bound to values this update can change.
func (p *SQLProvider) UpdateWebAuthnCredentialSignIn(ctx context.Context, credential model.WebAuthnCredential) (err error) {
	if credential.PublicKey, err = utils.Encrypt(credential.PublicKey, p.aad.GetIssuer(tableWebAuthnCredentials, "public_key", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting WebAuthn credential public key for id '%x': %w", credential.ID, err)
	}

	if len(credential.Attestation) != 0 {
		if credential.Attestation, err = utils.Encrypt(credential.Attestation, p.aad.GetIssuer(tableWebAuthnCredentials, "attestation", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
			return fmt.Errorf("error encrypting WebAuthn credential attestation for id '%x': %w", credential.ID, err)
		}
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateWebAuthnCredentialRecordSignIn,
		credential.RPID, credential.LastUsedAt, credential.AttestationType, credential.SignCount, credential.Discoverable, credential.Present, credential.Verified,
		credential.BackupEligible, credential.BackupState, credential.PublicKey, credential.Attestation, credential.CloneWarning, credential.ID,
	); err != nil {
		return fmt.Errorf("error updating WebAuthn credentials authentication metadata for id '%x': %w", credential.ID, err)
	}

	return nil
}

// DeleteWebAuthnCredential deletes a registered WebAuthn credential from the storage provider.
func (p *SQLProvider) DeleteWebAuthnCredential(ctx context.Context, kid string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteWebAuthnCredential, kid); err != nil {
		return fmt.Errorf("error deleting WebAuthn credential with kid '%s': %w", kid, err)
	}

	return nil
}

// DeleteWebAuthnCredentialByUsername deletes registered WebAuthn credential from the storage provider by username or
// username and description.
func (p *SQLProvider) DeleteWebAuthnCredentialByUsername(ctx context.Context, username, displayname string) (err error) {
	if len(username) == 0 {
		return fmt.Errorf("error deleting WebAuthn credential with username '%s' and displayname '%s': username must not be empty", username, displayname)
	}

	if len(displayname) == 0 {
		if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteWebAuthnCredentialByUsername, username); err != nil {
			return fmt.Errorf("error deleting WebAuthn credential for username '%s': %w", username, err)
		}
	} else {
		if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteWebAuthnCredentialByUsernameAndDisplayName, username, displayname); err != nil {
			return fmt.Errorf("error deleting WebAuthn credential with username '%s' and displayname '%s': %w", username, displayname, err)
		}
	}

	return nil
}

// LoadWebAuthnCredentials loads WebAuthn credential registrations from the storage provider.
func (p *SQLProvider) LoadWebAuthnCredentials(ctx context.Context, limit, page int) (credentials []model.WebAuthnCredential, err error) {
	credentials = make([]model.WebAuthnCredential, 0, limit)

	if err = p.conn(ctx).SelectContext(ctx, &credentials, p.sqlSelectWebAuthnCredentials, limit, limit*page); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting WebAuthn credentials: %w", err)
	}

	for i, credential := range credentials {
		if credentials[i].PublicKey, err = utils.Decrypt(credential.PublicKey, p.aad.GetIssuer(tableWebAuthnCredentials, "public_key", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting WebAuthn credential public key of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
		}

		if len(credential.Attestation) != 0 {
			if credentials[i].Attestation, err = utils.Decrypt(credential.Attestation, p.aad.GetIssuer(tableWebAuthnCredentials, "attestation", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
				return nil, fmt.Errorf("error decrypting WebAuthn credential attestation of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
			}
		}
	}

	return credentials, nil
}

// LoadWebAuthnCredentialByID loads a WebAuthn credential registration from the storage provider for a given id.
func (p *SQLProvider) LoadWebAuthnCredentialByID(ctx context.Context, id int) (credential *model.WebAuthnCredential, err error) {
	credential = &model.WebAuthnCredential{}

	if err = p.conn(ctx).GetContext(ctx, credential, p.sqlSelectWebAuthnCredentialByID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}

		return nil, fmt.Errorf("error selecting WebAuthn credential with id '%d': %w", id, err)
	}

	if credential.PublicKey, err = utils.Decrypt(credential.PublicKey, p.aad.GetIssuer(tableWebAuthnCredentials, "public_key", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting WebAuthn credential public key of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
	}

	if len(credential.Attestation) != 0 {
		if credential.Attestation, err = utils.Decrypt(credential.Attestation, p.aad.GetIssuer(tableWebAuthnCredentials, "attestation", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting WebAuthn credential attestation of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
		}
	}

	return credential, nil
}

// LoadWebAuthnCredentialsByUsername loads all WebAuthn credential registrations from the storage provider for a
// given username.
func (p *SQLProvider) LoadWebAuthnCredentialsByUsername(ctx context.Context, rpid, username string) (credentials []model.WebAuthnCredential, err error) {
	switch len(rpid) {
	case 0:
		err = p.conn(ctx).SelectContext(ctx, &credentials, p.sqlSelectWebAuthnCredentialsByUsername, username, false)
	default:
		err = p.conn(ctx).SelectContext(ctx, &credentials, p.sqlSelectWebAuthnCredentialsByRPIDByUsername, rpid, username, false)
	}

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return credentials, ErrNoWebAuthnCredential
		}

		return nil, fmt.Errorf("error selecting WebAuthn credentials for user '%s': %w", username, err)
	}

	for i, credential := range credentials {
		if credentials[i].PublicKey, err = utils.Decrypt(credential.PublicKey, p.aad.GetIssuer(tableWebAuthnCredentials, "public_key", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting WebAuthn credential public key of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
		}

		if len(credential.Attestation) != 0 {
			if credentials[i].Attestation, err = utils.Decrypt(credential.Attestation, p.aad.GetIssuer(tableWebAuthnCredentials, "attestation", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
				return nil, fmt.Errorf("error decrypting WebAuthn credential attestation of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
			}
		}
	}

	return credentials, nil
}

// LoadWebAuthnPasskeyCredentialsByUsername loads all discoverable WebAuthn credential registrations from the storage provider for a given relying party id and username.
func (p *SQLProvider) LoadWebAuthnPasskeyCredentialsByUsername(ctx context.Context, rpid, username string) (credentials []model.WebAuthnCredential, err error) {
	switch len(rpid) {
	case 0:
		err = p.conn(ctx).SelectContext(ctx, &credentials, p.sqlSelectWebAuthnCredentialsByUsername, username, true)
	default:
		err = p.conn(ctx).SelectContext(ctx, &credentials, p.sqlSelectWebAuthnCredentialsByRPIDByUsername, rpid, username, true)
	}

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return credentials, ErrNoWebAuthnCredential
		}

		return nil, fmt.Errorf("error selecting passkey WebAuthn credentials for user '%s': %w", username, err)
	}

	for i, credential := range credentials {
		if credentials[i].PublicKey, err = utils.Decrypt(credential.PublicKey, p.aad.GetIssuer(tableWebAuthnCredentials, "public_key", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting passkey WebAuthn credential public key of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
		}

		if len(credential.Attestation) != 0 {
			if credentials[i].Attestation, err = utils.Decrypt(credential.Attestation, p.aad.GetIssuer(tableWebAuthnCredentials, "attestation", credential.KID.String(), credential.RPID), p.keys.encryption); err != nil {
				return nil, fmt.Errorf("error decrypting passkey WebAuthn credential attestation of credential with id '%d' for user '%s': %w", credential.ID, credential.Username, err)
			}
		}
	}

	return credentials, nil
}

// SavePreferredDuoDevice saves a Duo device to the storage provider.
func (p *SQLProvider) SavePreferredDuoDevice(ctx context.Context, device model.DuoDevice) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertDuoDevice, device.Username, device.Device, device.Method); err != nil {
		return fmt.Errorf("error upserting preferred duo device for user '%s': %w", device.Username, err)
	}

	return nil
}

// DeletePreferredDuoDevice deletes a Duo device from the storage provider for a given username.
func (p *SQLProvider) DeletePreferredDuoDevice(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteDuoDevice, username); err != nil {
		return fmt.Errorf("error deleting preferred duo device for user '%s': %w", username, err)
	}

	return nil
}

// LoadPreferredDuoDevice loads a Duo device from the storage provider for a given username.
func (p *SQLProvider) LoadPreferredDuoDevice(ctx context.Context, username string) (device *model.DuoDevice, err error) {
	device = &model.DuoDevice{}

	if err = p.conn(ctx).QueryRowxContext(ctx, p.sqlSelectDuoDevice, username).StructScan(device); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNoDuoDevice
		}

		return nil, fmt.Errorf("error selecting preferred duo device for user '%s': %w", username, err)
	}

	return device, nil
}

// SaveIdentityVerification save an identity verification record to the storage provider.
func (p *SQLProvider) SaveIdentityVerification(ctx context.Context, verification model.IdentityVerification) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertIdentityVerification,
		verification.JTI, verification.IssuedAt, verification.IssuedIP, verification.ExpiresAt,
		verification.Username, verification.Action); err != nil {
		return fmt.Errorf("error inserting identity verification for user '%s' with uuid '%s': %w", verification.Username, verification.JTI, err)
	}

	return nil
}

// ConsumeIdentityVerification marks an identity verification record in the storage provider as consumed.
func (p *SQLProvider) ConsumeIdentityVerification(ctx context.Context, jti string, ip model.NullIP) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlConsumeIdentityVerification, time.Now(), ip, jti); err != nil {
		return fmt.Errorf("error consuming identity verification with jti '%s': %w", jti, err)
	}

	return checkSingleUpdateResult(result)
}

// RevokeIdentityVerification marks an identity verification record in the storage provider as revoked.
func (p *SQLProvider) RevokeIdentityVerification(ctx context.Context, jti string, ip model.NullIP) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlRevokeIdentityVerification, time.Now(), ip, jti); err != nil {
		return fmt.Errorf("error revoking identity verification with jti '%s': %w", jti, err)
	}

	return checkSingleUpdateResult(result)
}

// DeleteIdentityVerificationsByUsername deletes every identity verification record of a specific user which has not
// been consumed from the storage provider.
func (p *SQLProvider) DeleteIdentityVerificationsByUsername(ctx context.Context, username string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteIdentityVerificationsByUsername, username); err != nil {
		return fmt.Errorf("error deleting pending identity verifications for user '%s': %w", username, err)
	}

	return nil
}

// FindIdentityVerification checks if an identity verification record is in the storage provider and active.
func (p *SQLProvider) FindIdentityVerification(ctx context.Context, jti string) (found bool, err error) {
	verification := model.IdentityVerification{}
	if err = p.conn(ctx).GetContext(ctx, &verification, p.sqlSelectIdentityVerification, jti); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}

		return false, fmt.Errorf("error selecting identity verification exists: %w", err)
	}

	switch {
	case verification.RevokedAt.Valid:
		return false, fmt.Errorf("the token has been revoked")
	case verification.ConsumedAt.Valid:
		return false, fmt.Errorf("the token has already been consumed")
	case verification.ExpiresAt.Before(time.Now()):
		return false, fmt.Errorf("the token expired %s ago", time.Since(verification.ExpiresAt))
	default:
		return true, nil
	}
}

// LoadIdentityVerification loads an Identity Verification but does not do any validation.
// For easy validation you should use FindIdentityVerification which ensures the JWT is still valid.
func (p *SQLProvider) LoadIdentityVerification(ctx context.Context, jti string) (verification *model.IdentityVerification, err error) {
	verification = &model.IdentityVerification{}

	if err = p.conn(ctx).GetContext(ctx, verification, p.sqlSelectIdentityVerification, jti); err != nil {
		return nil, fmt.Errorf("error selecting identity verification: %w", err)
	}

	return verification, nil
}

// SaveOneTimeCode saves a One-Time Code to the storage provider after generating the signature which is returned
// along with any error.
func (p *SQLProvider) SaveOneTimeCode(ctx context.Context, code model.OneTimeCode) (signature string, err error) {
	code.Signature = p.otcHMACSignature([]byte(code.Username), code.IssuedIP.IP, []byte(code.Intent), code.Code)

	if code.Code, err = utils.Encrypt(code.Code, p.aad.Get(tableOneTimeCode, columnCode, code.Signature), p.keys.encryption); err != nil {
		return "", fmt.Errorf("error encrypting the one-time code value for user '%s' with signature '%s': %w", code.Username, code.Signature, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOneTimeCode,
		code.PublicID, code.Signature, code.IssuedAt, code.IssuedIP, code.ExpiresAt,
		code.Username, code.Intent, code.Code); err != nil {
		return "", fmt.Errorf("error inserting one-time code for user '%s' with signature '%s': %w", code.Username, code.Signature, err)
	}

	return code.Signature, nil
}

// ConsumeOneTimeCode consumes a one-time code using the signature.
func (p *SQLProvider) ConsumeOneTimeCode(ctx context.Context, code *model.OneTimeCode) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlConsumeOneTimeCode, code.ConsumedAt, code.ConsumedIP, code.Signature); err != nil {
		return fmt.Errorf("error consuming one-time code: %w", err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error consuming one-time code: %w", err)
	}

	return nil
}

// RevokeOneTimeCode revokes a one-time code in the storage provider using the public ID.
func (p *SQLProvider) RevokeOneTimeCode(ctx context.Context, publicID uuid.UUID, ip model.IP) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlRevokeOneTimeCode, time.Now(), ip, publicID); err != nil {
		return fmt.Errorf("error revoking one-time code: %w", err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error revoking one-time code: %w", err)
	}

	return nil
}

// RevokeOneTimeCodeByID revokes a one-time code in the storage provider using the id regardless of whether it has been
// consumed. Revoking a one-time code which has already been revoked or doesn't exist is not an error.
func (p *SQLProvider) RevokeOneTimeCodeByID(ctx context.Context, id int, ip model.IP) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlRevokeOneTimeCodeByID, time.Now(), ip, id); err != nil {
		return fmt.Errorf("error revoking one-time code with id '%d': %w", id, err)
	}

	return nil
}

// LoadOneTimeCode loads a one-time code from the storage provider given a username, intent, and code.
func (p *SQLProvider) LoadOneTimeCode(ctx context.Context, username string, ip model.IP, intent, raw string) (code *model.OneTimeCode, err error) {
	code = &model.OneTimeCode{}

	signature := p.otcHMACSignature([]byte(username), ip.IP, []byte(intent), []byte(raw))

	if err = p.conn(ctx).GetContext(ctx, code, p.sqlSelectOneTimeCode, signature, username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting one-time code: %w", err)
	}

	if code.Code, err = utils.Decrypt(code.Code, p.aad.Get(tableOneTimeCode, columnCode, code.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting the one-time code value for user '%s' with signature '%s': %w", code.Username, code.Signature, err)
	}

	return code, nil
}

// LoadOneTimeCodeBySignature loads a one-time code from the storage provider given the signature.
// This method should NOT be used to validate a One-Time Code, LoadOneTimeCode should be used instead.
func (p *SQLProvider) LoadOneTimeCodeBySignature(ctx context.Context, signature string) (code *model.OneTimeCode, err error) {
	code = &model.OneTimeCode{}

	if err = p.conn(ctx).GetContext(ctx, code, p.sqlSelectOneTimeCodeBySignature, signature); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting one-time code: %w", err)
	}

	if code.Code, err = utils.Decrypt(code.Code, p.aad.Get(tableOneTimeCode, columnCode, code.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting the one-time code value for user '%s' with signature '%s': %w", code.Username, code.Signature, err)
	}

	return code, nil
}

// LoadOneTimeCodeByID loads a one-time code from the storage provider given the id.
// This does not decrypt the code. This method should NOT be used to validate a One-Time Code,
// LoadOneTimeCode should be used instead.
func (p *SQLProvider) LoadOneTimeCodeByID(ctx context.Context, id int) (code *model.OneTimeCode, err error) {
	code = &model.OneTimeCode{}

	if err = p.conn(ctx).GetContext(ctx, code, p.sqlSelectOneTimeCodeByID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting one-time code: %w", err)
	}

	return code, nil
}

// LoadOneTimeCodeByPublicID loads a one-time code from the storage provider given the public identifier.
// This does not decrypt the code. This method SHOULD ONLY be used to find the One-Time Code for the
// purpose of deletion.
func (p *SQLProvider) LoadOneTimeCodeByPublicID(ctx context.Context, id uuid.UUID) (code *model.OneTimeCode, err error) {
	code = &model.OneTimeCode{}

	if err = p.conn(ctx).GetContext(ctx, code, p.sqlSelectOneTimeCodeByPublicID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting one-time code: %w", err)
	}

	return code, nil
}

// SaveOAuth2ConsentPreConfiguration inserts an OAuth2.0 consent pre-configuration in the storage provider.
func (p *SQLProvider) SaveOAuth2ConsentPreConfiguration(ctx context.Context, config model.OAuth2ConsentPreConfig) (insertedID int64, err error) {
	switch p.name {
	case providerPostgres:
		err = p.conn(ctx).GetContext(ctx, &insertedID, p.sqlInsertOAuth2ConsentPreConfiguration,
			config.ClientID, config.Subject, config.CreatedAt, config.ExpiresAt,
			config.Revoked, config.Scopes, config.Audience, config.Resource,
			config.RequestedClaims, config.SignatureClaims, config.GrantedClaims, config.DPoPJWKThumbprint)
	default:
		var result sql.Result

		if result, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2ConsentPreConfiguration,
			config.ClientID, config.Subject, config.CreatedAt, config.ExpiresAt,
			config.Revoked, config.Scopes, config.Audience, config.Resource,
			config.RequestedClaims, config.SignatureClaims, config.GrantedClaims, config.DPoPJWKThumbprint); err == nil {
			insertedID, err = result.LastInsertId()
		}
	}

	if err != nil {
		return -1, fmt.Errorf("error inserting oauth2 consent pre-configuration for subject '%s' with client id '%s' and scopes '%s': %w", config.Subject.String(), config.ClientID, strings.Join(config.Scopes, " "), err)
	}

	return insertedID, nil
}

// LoadOAuth2ConsentPreConfigurations returns an OAuth2.0 consents pre-configurations from the storage provider given the consent signature.
func (p *SQLProvider) LoadOAuth2ConsentPreConfigurations(ctx context.Context, clientID string, subject uuid.UUID, now time.Time) (rows *ConsentPreConfigRows, err error) {
	var r *sqlx.Rows

	if r, err = p.conn(ctx).QueryxContext(ctx, p.sqlSelectOAuth2ConsentPreConfigurations, clientID, subject, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &ConsentPreConfigRows{}, nil
		}

		return &ConsentPreConfigRows{}, fmt.Errorf("error selecting oauth2 consent pre-configurations by signature with client id '%s' and subject '%s': %w", clientID, subject, err)
	}

	return &ConsentPreConfigRows{rows: r}, nil
}

// SaveOAuth2ConsentSession inserts an OAuth2.0 consent session to the storage provider.
func (p *SQLProvider) SaveOAuth2ConsentSession(ctx context.Context, consent *model.OAuth2ConsentSession) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2ConsentSession,
		consent.ChallengeID, consent.ClientID, consent.Subject, consent.Binding, consent.Authorized, consent.Granted,
		consent.RequestedAt, consent.ExpiresAt, consent.RespondedAt, consent.Form,
		consent.RequestedScopes, consent.GrantedScopes, consent.RequestedAudience, consent.GrantedAudience,
		consent.RequestedResource, consent.GrantedResource, consent.GrantedClaims, consent.PreConfiguration); err != nil {
		return fmt.Errorf("error inserting oauth2 consent session with challenge id '%s' for subject '%s': %w", consent.ChallengeID.String(), consent.Subject.UUID.String(), err)
	}

	return nil
}

// SaveOAuth2ConsentSessionResponse updates an OAuth2.0 consent session in the storage provider with the response.
func (p *SQLProvider) SaveOAuth2ConsentSessionResponse(ctx context.Context, consent *model.OAuth2ConsentSession, authorized bool) (err error) {
	if !consent.RespondedAt.Valid {
		consent.SetRespondedAt(time.Now(), 0)
	}

	var result sql.Result

	if consent.ID != 0 {
		if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2ConsentSessionResponseByID, consent.Subject, consent.RespondedAt, authorized, consent.GrantedScopes, consent.GrantedAudience, consent.GrantedResource, consent.GrantedClaims, consent.PreConfiguration, consent.ID); err != nil {
			return fmt.Errorf("error updating oauth2 consent session (authorized  '%t') with id '%d' and challenge id '%s' for subject '%s': %w", authorized, consent.ID, consent.ChallengeID, consent.Subject.UUID, err)
		}
	} else {
		if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2ConsentSessionResponseByChallengeID, consent.Subject, consent.RespondedAt, authorized, consent.GrantedScopes, consent.GrantedAudience, consent.GrantedResource, consent.GrantedClaims, consent.PreConfiguration, consent.ChallengeID); err != nil {
			return fmt.Errorf("error updating oauth2 consent session (authorized  '%t') with challenge id '%s' for subject '%s': %w", authorized, consent.ChallengeID, consent.Subject.UUID, err)
		}
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 consent session (authorized  '%t') with id '%d' and challenge id '%s' for subject '%s': %w", authorized, consent.ID, consent.ChallengeID, consent.Subject.UUID, err)
	}

	return nil
}

// SaveOAuth2ConsentSessionGranted updates an OAuth2.0 consent session in the storage provider recording that it
// has been granted by the authorization endpoint.
func (p *SQLProvider) SaveOAuth2ConsentSessionGranted(ctx context.Context, id int) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2ConsentSessionGranted, id); err != nil {
		return fmt.Errorf("error updating oauth2 consent session (granted) with id '%d': %w", id, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 consent session (granted) with id '%d': %w", id, err)
	}

	return nil
}

// SaveOAuth2ConsentSessionBinding binds an OAuth2.0 consent session in the storage provider to a user agent by saving
// its binding, but only when the consent session is unbound and is not yet responded to, so only one user agent can
// ever claim it.
func (p *SQLProvider) SaveOAuth2ConsentSessionBinding(ctx context.Context, consent *model.OAuth2ConsentSession) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2ConsentSessionBinding, consent.Binding, consent.ID); err != nil {
		return fmt.Errorf("error updating oauth2 consent session (binding) with id '%d' and challenge id '%s': %w", consent.ID, consent.ChallengeID, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 consent session (binding) with id '%d' and challenge id '%s': %w", consent.ID, consent.ChallengeID, err)
	}

	return nil
}

// ClearOAuth2ConsentSessionSubject removes the subject from an OAuth2.0 consent session in the storage provider given
// the challenge ID, provided the consent session belongs to the given subject and has not been responded to or granted.
// It reports whether a consent session was updated.
func (p *SQLProvider) ClearOAuth2ConsentSessionSubject(ctx context.Context, challengeID, subject uuid.UUID) (cleared bool, err error) {
	var (
		result sql.Result
		n      int64
	)

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2ConsentSessionSubjectClear, challengeID, subject); err != nil {
		return false, fmt.Errorf("error clearing the subject of oauth2 consent session with challenge id '%s': %w", challengeID, err)
	}

	if n, err = result.RowsAffected(); err != nil {
		return false, fmt.Errorf("error clearing the subject of oauth2 consent session with challenge id '%s': %w", challengeID, err)
	}

	return n == 1, nil
}

// LoadOAuth2ConsentSessionByChallengeID returns an OAuth2.0 consent session in the storage provider given the challenge ID.
func (p *SQLProvider) LoadOAuth2ConsentSessionByChallengeID(ctx context.Context, challengeID uuid.UUID) (consent *model.OAuth2ConsentSession, err error) {
	consent = &model.OAuth2ConsentSession{}

	if err = p.conn(ctx).GetContext(ctx, consent, p.sqlSelectOAuth2ConsentSessionByChallengeID, challengeID); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 consent session with challenge id '%s': %w", challengeID, err)
	}

	return consent, nil
}

// LoadOAuth2ConsentSessionLatestGranted returns the most recently responded OAuth2.0 consent session in the storage
// provider for the client and subject which was granted, i.e. which an authorization was issued for.
func (p *SQLProvider) LoadOAuth2ConsentSessionLatestGranted(ctx context.Context, clientID string, subject uuid.UUID) (consent *model.OAuth2ConsentSession, err error) {
	consent = &model.OAuth2ConsentSession{}

	if err = p.conn(ctx).GetContext(ctx, consent, p.sqlSelectOAuth2ConsentSessionLatestGranted, clientID, subject); err != nil {
		return nil, fmt.Errorf("error selecting latest granted oauth2 consent session for client with id '%s' and subject '%s': %w", clientID, subject, err)
	}

	return consent, nil
}

// SaveOAuth2Session saves an OAut2.0 session to the storage provider.
func (p *SQLProvider) SaveOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, session model.OAuth2Session) (err error) {
	var query string

	switch sessionType {
	case OAuth2SessionTypeAccessToken:
		query = p.sqlInsertOAuth2AccessTokenSession
	case OAuth2SessionTypeAuthorizeCode:
		query = p.sqlInsertOAuth2AuthorizeCodeSession
	case OAuth2SessionTypeOpenIDConnect:
		query = p.sqlInsertOAuth2OpenIDConnectSession
	case OAuth2SessionTypePKCEChallenge:
		query = p.sqlInsertOAuth2PKCERequestSession
	case OAuth2SessionTypeRefreshToken:
		query = p.sqlInsertOAuth2RefreshTokenSession
	default:
		return fmt.Errorf("error inserting oauth2 session for subject '%s' and request id '%s': unknown oauth2 session type '%s'", session.Subject.String, session.RequestID, sessionType)
	}

	if session.Session, err = utils.Encrypt(session.Session, p.aad.Get(sessionType.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 %s session data for subject '%s' and request id '%s' and challenge id '%s': %w", sessionType, session.Subject.String, session.RequestID, session.ChallengeID.UUID, err)
	}

	args := []any{
		session.ChallengeID, session.RequestID, session.ClientID, session.SessionID, session.Signature,
		session.Subject, session.RequestedAt, session.RequestedScopes, session.GrantedScopes,
		session.RequestedAudience, session.GrantedAudience,
		session.RequestedResource, session.GrantedResource,
		session.Active, session.Revoked, session.Form, session.Session,
	}

	// The refresh token session table alone records the signature of the access token issued with the refresh token, and
	// the refresh token mode recorded when the refresh token was issued.
	if sessionType == OAuth2SessionTypeRefreshToken {
		args = append(args, session.AccessSignature, session.RefreshTokenMode)
	}

	_, err = p.conn(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("error inserting oauth2 %s session with signature '%s' for subject '%s' and request id '%s' and challenge id '%s': %w", sessionType, session.Signature, session.Subject.String, session.RequestID, session.ChallengeID.UUID, err)
	}

	return nil
}

// UpdateOAuth2RefreshTokenSessionRequest replaces the request stored for the refresh token session with the given
// signature, leaving its state and the access token signature it is paired with unchanged. It returns
// ErrNoRowsAffected when no session exists for the signature.
func (p *SQLProvider) UpdateOAuth2RefreshTokenSessionRequest(ctx context.Context, session model.OAuth2Session) (err error) {
	if session.Session, err = utils.Encrypt(session.Session, p.aad.Get(OAuth2SessionTypeRefreshToken.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 refresh_token session data for subject '%s' and request id '%s': %w", session.Subject.String, session.RequestID, err)
	}

	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2RefreshTokenSessionRequest,
		session.RequestedScopes, session.GrantedScopes,
		session.RequestedAudience, session.GrantedAudience,
		session.RequestedResource, session.GrantedResource,
		session.Form, session.Session, session.RefreshTokenMode, session.Signature); err != nil {
		return fmt.Errorf("error updating oauth2 refresh_token session with signature '%s': %w", session.Signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 refresh_token session with signature '%s': %w", session.Signature, err)
	}

	return nil
}

// LoadOAuth2RefreshTokenSessionState loads the state of the refresh token session with the given signature which
// decides whether it may be rotated, along with the signature of the access token issued alongside it.
func (p *SQLProvider) LoadOAuth2RefreshTokenSessionState(ctx context.Context, signature string) (state *model.OAuth2RefreshTokenSessionState, err error) {
	state = &model.OAuth2RefreshTokenSessionState{}

	if err = p.conn(ctx).GetContext(ctx, state, p.sqlSelectOAuth2RefreshTokenSessionState, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 refresh token session state with signature '%s': %w", signature, err)
	}

	return state, nil
}

// UpdateOAuth2RefreshTokenSessionGraceDeadline records the time until which the active refresh token session with the
// given signature remains redeemable once rotated. It returns ErrNoRowsAffected when no active session without a
// recorded deadline exists for the signature, so the deadline is only ever recorded once.
func (p *SQLProvider) UpdateOAuth2RefreshTokenSessionGraceDeadline(ctx context.Context, signature string, deadline time.Time) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2RefreshTokenSessionGraceDeadline, deadline, signature); err != nil {
		return fmt.Errorf("error updating oauth2 refresh_token session grace deadline with signature '%s': %w", signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 refresh_token session grace deadline with signature '%s': %w", signature, err)
	}

	return nil
}

// RevokeOAuth2Session marks an OAuth2.0 session as revoked in the storage provider.
func (p *SQLProvider) RevokeOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, signature string) (err error) {
	var query string

	switch sessionType {
	case OAuth2SessionTypeAccessToken:
		query = p.sqlRevokeOAuth2AccessTokenSession
	case OAuth2SessionTypeAuthorizeCode:
		query = p.sqlRevokeOAuth2AuthorizeCodeSession
	case OAuth2SessionTypeOpenIDConnect:
		query = p.sqlRevokeOAuth2OpenIDConnectSession
	case OAuth2SessionTypePKCEChallenge:
		query = p.sqlRevokeOAuth2PKCERequestSession
	case OAuth2SessionTypeRefreshToken:
		query = p.sqlRevokeOAuth2RefreshTokenSession
	default:
		return fmt.Errorf("error revoking oauth2 session with signature '%s': unknown oauth2 session type '%s'", signature, sessionType)
	}

	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, query, signature); err != nil {
		return fmt.Errorf("error revoking oauth2 %s session with signature '%s': %w", sessionType, signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error revoking oauth2 %s session with signature '%s': %w", sessionType, signature, err)
	}

	return nil
}

// RevokeOAuth2SessionByRequestID marks every OAuth2.0 session of the given type for the request id as revoked in the
// storage provider. A grant may have any number of sessions of a type, including none, so the number of affected rows
// is not checked.
func (p *SQLProvider) RevokeOAuth2SessionByRequestID(ctx context.Context, sessionType OAuth2SessionType, requestID string) (err error) {
	var query string

	switch sessionType {
	case OAuth2SessionTypeAccessToken:
		query = p.sqlRevokeOAuth2AccessTokenSessionByRequestID
	case OAuth2SessionTypeAuthorizeCode:
		query = p.sqlRevokeOAuth2AuthorizeCodeSessionByRequestID
	case OAuth2SessionTypeOpenIDConnect:
		query = p.sqlRevokeOAuth2OpenIDConnectSessionByRequestID
	case OAuth2SessionTypePKCEChallenge:
		query = p.sqlRevokeOAuth2PKCERequestSessionByRequestID
	case OAuth2SessionTypeRefreshToken:
		query = p.sqlRevokeOAuth2RefreshTokenSessionByRequestID
	default:
		return fmt.Errorf("error revoking oauth2 session with request id '%s': unknown oauth2 session type '%s'", requestID, sessionType)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, query, requestID); err != nil {
		return fmt.Errorf("error revoking oauth2 %s session with request id '%s': %w", sessionType, requestID, err)
	}

	return nil
}

// DeactivateOAuth2Session marks an OAuth2.0 session as inactive in the storage provider.
func (p *SQLProvider) DeactivateOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, signature string) (err error) {
	var query string

	switch sessionType {
	case OAuth2SessionTypeAccessToken:
		query = p.sqlDeactivateOAuth2AccessTokenSession
	case OAuth2SessionTypeAuthorizeCode:
		query = p.sqlOAuth2Logout.deactivateAuthorizeCodeSession

		if err = p.lockOAuth2SessionIDsByCode(ctx, p.sqlOAuth2Logout.selectAuthorizeCodeSessionID, signature); err != nil {
			return fmt.Errorf("error deactivating oauth2 %s session with signature '%s': %w", sessionType, signature, err)
		}
	case OAuth2SessionTypeDeviceAuthorizeCode:
		query = p.sqlOAuth2Logout.deactivateDeviceCodeSession

		if err = p.lockOAuth2SessionIDsByCode(ctx, p.sqlOAuth2Logout.selectDeviceCodeSessionID, signature); err != nil {
			return fmt.Errorf("error deactivating oauth2 %s session with signature '%s': %w", sessionType, signature, err)
		}
	case OAuth2SessionTypeOpenIDConnect:
		query = p.sqlDeactivateOAuth2OpenIDConnectSession
	case OAuth2SessionTypePKCEChallenge:
		query = p.sqlDeactivateOAuth2PKCERequestSession
	case OAuth2SessionTypeRefreshToken:
		query = p.sqlDeactivateOAuth2RefreshTokenSession
	default:
		return fmt.Errorf("error deactivating oauth2 session with signature '%s': unknown oauth2 session type '%s'", signature, sessionType)
	}

	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, query, signature); err != nil {
		return fmt.Errorf("error deactivating oauth2 %s session with signature '%s': %w", sessionType, signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error deactivating oauth2 %s session with signature '%s': %w", sessionType, signature, err)
	}

	return nil
}

// DeactivateOAuth2SessionByRequestID marks an OAuth2.0 session as inactive in the storage provider.
func (p *SQLProvider) DeactivateOAuth2SessionByRequestID(ctx context.Context, sessionType OAuth2SessionType, requestID string) (err error) {
	var query string

	switch sessionType {
	case OAuth2SessionTypeAccessToken:
		query = p.sqlDeactivateOAuth2AccessTokenSessionByRequestID
	case OAuth2SessionTypeAuthorizeCode:
		query = p.sqlDeactivateOAuth2AuthorizeCodeSessionByRequestID
	case OAuth2SessionTypeOpenIDConnect:
		query = p.sqlDeactivateOAuth2OpenIDConnectSessionByRequestID
	case OAuth2SessionTypePKCEChallenge:
		query = p.sqlDeactivateOAuth2PKCERequestSessionByRequestID
	case OAuth2SessionTypeRefreshToken:
		query = p.sqlDeactivateOAuth2RefreshTokenSessionByRequestID
	default:
		return fmt.Errorf("error deactivating oauth2 session with request id '%s': unknown oauth2 session type '%s'", requestID, sessionType)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, query, requestID); err != nil {
		return fmt.Errorf("error deactivating oauth2 %s session with request id '%s': %w", sessionType, requestID, err)
	}

	return nil
}

// LoadOAuth2Session saves an OAuth2.0 session from the storage provider.
func (p *SQLProvider) LoadOAuth2Session(ctx context.Context, sessionType OAuth2SessionType, signature string) (session *model.OAuth2Session, err error) {
	var query string

	switch sessionType {
	case OAuth2SessionTypeAccessToken:
		query = p.sqlSelectOAuth2AccessTokenSession
	case OAuth2SessionTypeAuthorizeCode:
		query = p.sqlSelectOAuth2AuthorizeCodeSession
	case OAuth2SessionTypeOpenIDConnect:
		query = p.sqlSelectOAuth2OpenIDConnectSession
	case OAuth2SessionTypePKCEChallenge:
		query = p.sqlSelectOAuth2PKCERequestSession
	case OAuth2SessionTypeRefreshToken:
		query = p.sqlSelectOAuth2RefreshTokenSession

		if _, ok := ctx.Value(ctxKeyTransaction).(SQLXTx); ok {
			query = p.sqlSelectOAuth2RefreshTokenSessionTX
		}
	default:
		return nil, fmt.Errorf("error selecting oauth2 session: unknown oauth2 session type '%s'", sessionType)
	}

	session = &model.OAuth2Session{}

	if err = p.conn(ctx).GetContext(ctx, session, query, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 %s session with signature '%s': %w", sessionType, signature, err)
	}

	if session.Session, err = utils.Decrypt(session.Session, p.aad.Get(sessionType.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting the oauth2 %s session data with signature '%s' for subject '%s' and request id '%s': %w", sessionType, signature, session.Subject.String, session.RequestID, err)
	}

	return session, nil
}

// SaveOAuth2DeviceCodeSession saves an OAuth2.0 Device Code session to the storage provider.
func (p *SQLProvider) SaveOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
	if session.Session, err = utils.Encrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 device code session data for session with signature '%s' for subject '%s' and request id '%s': %w", session.Subject.String, session.Signature, session.RequestID, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2DeviceCodeSession,
		session.ChallengeID, session.RequestID, session.ClientID, session.SessionID, session.Signature, session.UserCodeSignature,
		session.Status, session.Subject, session.RequestedAt, session.CheckedAt,
		session.RequestedScopes, session.GrantedScopes,
		session.RequestedAudience, session.GrantedAudience,
		session.RequestedResource, session.GrantedResource,
		session.Active, session.Revoked, session.Form, session.Session); err != nil {
		return fmt.Errorf("error inserting oauth2 device code session with signature '%s' and user code signature '%s' for subject '%s' and request id '%s': %w", session.Signature, session.UserCodeSignature, session.Subject.String, session.RequestID, err)
	}

	return nil
}

// UpdateOAuth2DeviceCodeSession updates an OAuth2.0 Device Code session in the storage provider.
func (p *SQLProvider) UpdateOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
	if session.Session, err = utils.Encrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 device code session data for session with signature '%s' for subject '%s' and request id '%s': %w", session.Subject.String, session.Signature, session.RequestID, err)
	}

	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2DeviceCodeSession,
		session.ChallengeID, session.RequestID, session.ClientID, session.SessionID, session.Status, session.Subject, session.RequestedAt,
		session.CheckedAt, session.RequestedScopes, session.RequestedAudience, session.RequestedResource,
		session.GrantedScopes, session.GrantedAudience, session.GrantedResource,
		session.Active, session.Revoked, session.Form, session.Session, session.Signature); err != nil {
		return fmt.Errorf("error updating oauth2 device code session with signature '%s': %w", session.Signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 device code session with signature '%s': %w", session.Signature, err)
	}

	return nil
}

// UpdateOAuth2DeviceCodeSessionData updates the session data of an OAuth2.0 Device Code session in the storage provider.
func (p *SQLProvider) UpdateOAuth2DeviceCodeSessionData(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
	if session.Session, err = utils.Encrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 device code session data for session with signature '%s' for subject '%s' and request id '%s': %w", session.Subject.String, session.Signature, session.RequestID, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2DeviceCodeSessionData,
		session.ChallengeID, session.ClientID, session.SessionID, session.Status, session.Subject,
		session.RequestedScopes, session.RequestedAudience, session.RequestedResource,
		session.GrantedScopes, session.GrantedAudience, session.GrantedResource,
		session.Form, session.Session, session.Signature); err != nil {
		return fmt.Errorf("error updating oauth2 device code session data with signature '%s': %w", session.Signature, err)
	}

	return nil
}

// UpdateOAuth2DeviceCodeSessionPolling updates only the polling state of an OAuth2.0 Device Code session in the storage
// provider, leaving the challenge id, status, subject, and session data untouched. It does nothing when no session
// exists for the signature.
func (p *SQLProvider) UpdateOAuth2DeviceCodeSessionPolling(ctx context.Context, signature string, checked time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2DeviceCodeSessionPolling, checked, signature); err != nil {
		return fmt.Errorf("error updating oauth2 device code session polling state with signature '%s': %w", signature, err)
	}

	return nil
}

// DecideOAuth2DeviceCodeSession updates the session data of an OAuth2.0 Device Code session in the storage provider
// only while the stored session is undecided, claimed by the consent session of the given session, active, and not
// revoked, i.e. it has the claimed status and the same challenge id. It returns ErrNoRowsAffected when no such session
// exists for the signature.
func (p *SQLProvider) DecideOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
	if session.Session, err = utils.Encrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 device code session data for session with signature '%s' for subject '%s' and request id '%s': %w", session.Subject.String, session.Signature, session.RequestID, err)
	}

	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlDecideOAuth2DeviceCodeSession,
		session.ChallengeID, session.ClientID, session.SessionID, session.Status, session.Subject,
		session.RequestedScopes, session.RequestedAudience, session.RequestedResource,
		session.GrantedScopes, session.GrantedAudience, session.GrantedResource,
		session.Form, session.Session, session.Signature,
		model.OAuth2DeviceCodeStatusClaimed, session.ChallengeID); err != nil {
		return fmt.Errorf("error deciding oauth2 device code session with signature '%s': %w", session.Signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error deciding oauth2 device code session with signature '%s': %w", session.Signature, err)
	}

	return nil
}

// DenyOAuth2DeviceCodeSession records the denial of an OAuth2.0 Device Code session in the storage provider only while it
// is claimed by the consent session with the given challenge id, active, and not revoked, checking and writing it in one
// atomic operation. It returns ErrNoRowsAffected when no such session exists for the signature.
func (p *SQLProvider) DenyOAuth2DeviceCodeSession(ctx context.Context, signature string, challengeID uuid.UUID) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlDenyOAuth2DeviceCodeSession,
		model.OAuth2DeviceCodeStatusDenied, signature, model.OAuth2DeviceCodeStatusClaimed, challengeID); err != nil {
		return fmt.Errorf("error denying oauth2 device code session with signature '%s': %w", signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error denying oauth2 device code session with signature '%s': %w", signature, err)
	}

	return nil
}

// ClaimOAuth2DeviceCodeSession records the consent session of an OAuth2.0 Device Code session and its new status in the
// storage provider only while the stored session is new, active, not revoked, and not yet claimed by a consent session,
// checking and writing it in one atomic operation so the user code can only be entered once. It returns
// ErrNoRowsAffected when no such session exists for the signature.
func (p *SQLProvider) ClaimOAuth2DeviceCodeSession(ctx context.Context, session *model.OAuth2DeviceCodeSession) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlClaimOAuth2DeviceCodeSession,
		session.ChallengeID, session.Status, session.Active, session.Signature, model.OAuth2DeviceCodeStatusNew); err != nil {
		return fmt.Errorf("error claiming oauth2 device code session with signature '%s': %w", session.Signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error claiming oauth2 device code session with signature '%s': %w", session.Signature, err)
	}

	return nil
}

// DeactivateOAuth2DeviceCodeSession deactivates an OAuth2.0 Device Code session in the storage provider given a signature.
func (p *SQLProvider) DeactivateOAuth2DeviceCodeSession(ctx context.Context, signature string) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlDeactivateOAuth2DeviceCodeSession, signature); err != nil {
		return fmt.Errorf("error deactivating oauth2 device code session with signature '%s': %w", signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error deactivating oauth2 device code session with signature '%s': %w", signature, err)
	}

	return nil
}

// LoadOAuth2DeviceCodeSession loads an OAuth2.0 Device Code session from the storage provider given a signature.
func (p *SQLProvider) LoadOAuth2DeviceCodeSession(ctx context.Context, signature string) (session *model.OAuth2DeviceCodeSession, err error) {
	session = &model.OAuth2DeviceCodeSession{}

	if err = p.conn(ctx).GetContext(ctx, session, p.sqlSelectOAuth2DeviceCodeSession, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 device code session with signature '%s': %w", signature, err)
	}

	if session.Session, err = utils.Decrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting the oauth2 device code session data with signature '%s' for subject '%s' and request id '%s': %w", signature, session.Subject.String, session.RequestID, err)
	}

	return session, nil
}

// LoadOAuth2DeviceCodeSessionByUserCode loads an OAuth2.0 Device Code session from the storage provider given a user code signature.
func (p *SQLProvider) LoadOAuth2DeviceCodeSessionByUserCode(ctx context.Context, signature string) (session *model.OAuth2DeviceCodeSession, err error) {
	session = &model.OAuth2DeviceCodeSession{}

	if err = p.conn(ctx).GetContext(ctx, session, p.sqlSelectOAuth2DeviceCodeSessionByUserCode, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 device code session with user code signature '%s': %w", signature, err)
	}

	if session.Session, err = utils.Decrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting the oauth2 device code session data with user code signature '%s' for subject '%s' and request id '%s': %w", signature, session.Subject.String, session.RequestID, err)
	}

	return session, nil
}

// LoadOAuth2DeviceCodeSessionByChallengeID loads an OAuth2.0 Device Code session from the storage provider given the
// challenge id of the consent session which claimed it.
func (p *SQLProvider) LoadOAuth2DeviceCodeSessionByChallengeID(ctx context.Context, challengeID uuid.UUID) (session *model.OAuth2DeviceCodeSession, err error) {
	session = &model.OAuth2DeviceCodeSession{}

	if err = p.conn(ctx).GetContext(ctx, session, p.sqlSelectOAuth2DeviceCodeSessionByChallengeID, challengeID); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 device code session with challenge id '%s': %w", challengeID, err)
	}

	if session.Session, err = utils.Decrypt(session.Session, p.aad.Get(OAuth2SessionTypeDeviceAuthorizeCode.AAD(), columnSessionData, session.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting the oauth2 device code session data with challenge id '%s' for subject '%s' and request id '%s': %w", challengeID, session.Subject.String, session.RequestID, err)
	}

	return session, nil
}

// SaveOAuth2PushedAuthorizationSession save an OAuth2.0 PAR session to the storage provider.
func (p *SQLProvider) SaveOAuth2PushedAuthorizationSession(ctx context.Context, par model.OAuth2PushedAuthorizationSession) (err error) {
	if par.Session, err = utils.Encrypt(par.Session, p.aad.Get(OAuth2SessionTypePAR.AAD(), columnSessionData, par.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 pushed authorization request session data for with signature '%s' and request id '%s': %w", par.Signature, par.RequestID, err)
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2PARContext,
		par.Signature, par.RequestID, par.ClientID, par.SessionID, par.RequestedAt, par.Scopes, par.Audience, par.Resource, par.HandledResponseTypes,
		par.ResponseMode, par.DefaultResponseMode, par.Revoked, par.Form, par.Session); err != nil {
		return fmt.Errorf("error inserting oauth2 pushed authorization request session data for with signature '%s' and request id '%s': %w", par.Signature, par.RequestID, err)
	}

	return nil
}

// LoadOAuth2PushedAuthorizationSession loads an OAuth2.0 PAR session from the storage provider.
func (p *SQLProvider) LoadOAuth2PushedAuthorizationSession(ctx context.Context, signature string) (par *model.OAuth2PushedAuthorizationSession, err error) {
	par = &model.OAuth2PushedAuthorizationSession{}

	if err = p.conn(ctx).GetContext(ctx, par, p.sqlSelectOAuth2PARContext, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 pushed authorization request session with signature '%s': %w", signature, err)
	}

	if par.Session, err = utils.Decrypt(par.Session, p.aad.Get(OAuth2SessionTypePAR.AAD(), columnSessionData, par.Signature), p.keys.encryption); err != nil {
		return nil, fmt.Errorf("error decrypting oauth2 oauth2 pushed authorization request session data with signature '%s' and request id '%s': %w", signature, par.RequestID, err)
	}

	return par, nil
}

// RevokeOAuth2PushedAuthorizationSession marks an OAuth2.0 PAR session as revoked in the storage provider.
func (p *SQLProvider) RevokeOAuth2PushedAuthorizationSession(ctx context.Context, signature string) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlRevokeOAuth2PARContext, signature); err != nil {
		return fmt.Errorf("error revoking oauth2 pushed authorization request session with signature '%s': %w", signature, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error revoking oauth2 pushed authorization request session with signature '%s': %w", signature, err)
	}

	return nil
}

// UpdateOAuth2PushedAuthorizationSession updates an existing OAuth2.0 PAR session in the storage provider.
func (p *SQLProvider) UpdateOAuth2PushedAuthorizationSession(ctx context.Context, par model.OAuth2PushedAuthorizationSession) (err error) {
	if par.ID == 0 {
		return fmt.Errorf("error updating oauth2 pushed authorization request session data with signature '%s' and request id '%s': the id was a zero value", par.Signature, par.RequestID)
	}

	if par.Session, err = utils.Encrypt(par.Session, p.aad.Get(OAuth2SessionTypePAR.AAD(), columnSessionData, par.Signature), p.keys.encryption); err != nil {
		return fmt.Errorf("error encrypting oauth2 pushed authorization request session data with id '%d' and signature '%s' and request id '%s': %w", par.ID, par.Signature, par.RequestID, err)
	}

	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpdateOAuth2PARContext,
		par.Signature, par.RequestID, par.ClientID, par.SessionID, par.RequestedAt, par.Scopes, par.Audience, par.Resource, par.HandledResponseTypes,
		par.ResponseMode, par.DefaultResponseMode, par.Revoked, par.Form, par.Session, par.ID); err != nil {
		return fmt.Errorf("error updating oauth2 pushed authorization request session data with id '%d' and signature '%s' and request id '%s': %w", par.ID, par.Signature, par.RequestID, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error updating oauth2 pushed authorization request session data with id '%d' and signature '%s' and request id '%s': %w", par.ID, par.Signature, par.RequestID, err)
	}

	return nil
}

// SaveOAuth2BlacklistedJTI atomically saves an OAuth2.0 blacklisted JTI to the storage provider. It returns
// ErrNoRowsAffected when the JTI is already known for the client and has not expired.
func (p *SQLProvider) SaveOAuth2BlacklistedJTI(ctx context.Context, blacklistedJTI model.OAuth2BlacklistedJTI) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2BlacklistedJTI, blacklistedJTI.ClientID, blacklistedJTI.Signature, blacklistedJTI.ExpiresAt.UTC(), time.Now().UTC()); err != nil {
		return fmt.Errorf("error inserting oauth2 blacklisted JTI with signature '%s' for client '%s': %w", blacklistedJTI.Signature, blacklistedJTI.ClientID, err)
	}

	if err = checkInsertResult(result); err != nil {
		return fmt.Errorf("error inserting oauth2 blacklisted JTI with signature '%s' for client '%s': %w", blacklistedJTI.Signature, blacklistedJTI.ClientID, err)
	}

	return nil
}

// LoadOAuth2BlacklistedJTI loads an OAuth2.0 blacklisted JTI from the storage provider.
func (p *SQLProvider) LoadOAuth2BlacklistedJTI(ctx context.Context, clientID, signature string) (blacklistedJTI *model.OAuth2BlacklistedJTI, err error) {
	blacklistedJTI = &model.OAuth2BlacklistedJTI{}

	if err = p.conn(ctx).GetContext(ctx, blacklistedJTI, p.sqlSelectOAuth2BlacklistedJTI, clientID, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 blacklisted JTI with signature '%s' for client '%s': %w", signature, clientID, err)
	}

	return blacklistedJTI, nil
}

// SaveOAuth2BlacklistedIssuerJTI atomically saves an OAuth2.0 blacklisted JTI for an issuer to the storage provider. It
// returns an error wrapping ErrNoRowsAffected when the JTI is already known for the issuer and has not expired, or when
// the JTI has itself expired, so an expired grant can never replace the record of its earlier use.
func (p *SQLProvider) SaveOAuth2BlacklistedIssuerJTI(ctx context.Context, blacklistedJTI model.OAuth2BlacklistedIssuerJTI) (err error) {
	var result sql.Result

	now := time.Now().UTC()

	if !blacklistedJTI.ExpiresAt.After(now) {
		return fmt.Errorf("error inserting oauth2 blacklisted JTI with signature '%s' for issuer '%s': the JTI has expired: %w", blacklistedJTI.Signature, blacklistedJTI.Issuer, ErrNoRowsAffected)
	}

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2BlacklistedIssuerJTI, blacklistedJTI.Issuer, blacklistedJTI.Signature, blacklistedJTI.ExpiresAt.UTC(), now); err != nil {
		return fmt.Errorf("error inserting oauth2 blacklisted JTI with signature '%s' for issuer '%s': %w", blacklistedJTI.Signature, blacklistedJTI.Issuer, err)
	}

	if err = checkInsertResult(result); err != nil {
		return fmt.Errorf("error inserting oauth2 blacklisted JTI with signature '%s' for issuer '%s': %w", blacklistedJTI.Signature, blacklistedJTI.Issuer, err)
	}

	return nil
}

// LoadOAuth2BlacklistedIssuerJTI loads an OAuth2.0 blacklisted JTI for an issuer from the storage provider.
func (p *SQLProvider) LoadOAuth2BlacklistedIssuerJTI(ctx context.Context, issuer, signature string) (blacklistedJTI *model.OAuth2BlacklistedIssuerJTI, err error) {
	blacklistedJTI = &model.OAuth2BlacklistedIssuerJTI{}

	if err = p.conn(ctx).GetContext(ctx, blacklistedJTI, p.sqlSelectOAuth2BlacklistedIssuerJTI, issuer, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 blacklisted JTI with signature '%s' for issuer '%s': %w", signature, issuer, err)
	}

	return blacklistedJTI, nil
}

// SaveOAuth2RequestReplay atomically records a value of an authorization request which may only be used once by a
// client, such as a PKCE code challenge or an OpenID Connect nonce. It returns ErrNoRowsAffected when the value is
// already recorded for the client and has not expired.
func (p *SQLProvider) SaveOAuth2RequestReplay(ctx context.Context, replay model.OAuth2RequestReplay) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2RequestReplay, replay.Type, replay.ClientID, replay.Signature, replay.ExpiresAt.UTC(), time.Now().UTC()); err != nil {
		return fmt.Errorf("error inserting oauth2 request replay of type '%s' with signature '%s' for client '%s': %w", replay.Type, replay.Signature, replay.ClientID, err)
	}

	if err = checkInsertResult(result); err != nil {
		return fmt.Errorf("error inserting oauth2 request replay of type '%s' with signature '%s' for client '%s': %w", replay.Type, replay.Signature, replay.ClientID, err)
	}

	return nil
}

// DeleteExpiredOAuth2BlacklistedJTIs removes every OAuth2.0 blacklisted JTI which expired at or before now. A JTI is
// only blacklisted to reject the assertion presenting it a second time before the assertion expires.
func (p *SQLProvider) DeleteExpiredOAuth2BlacklistedJTIs(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2BlacklistedJTIs, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 blacklisted jtis: %w", err)
	}

	return nil
}

// DeleteExpiredOAuth2BlacklistedIssuerJTIs removes every OAuth2.0 blacklisted JTI of a trusted issuer which expired at
// or before now. A JTI is only blacklisted to reject the assertion presenting it a second time before it expires.
func (p *SQLProvider) DeleteExpiredOAuth2BlacklistedIssuerJTIs(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2BlacklistedIssuerJTIs, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 blacklisted issuer jtis: %w", err)
	}

	return nil
}

// DeleteExpiredOAuth2RequestReplays removes every OAuth2.0 request replay record which expired at or before now. A
// value is only recorded to reject it being used a second time before it expires.
func (p *SQLProvider) DeleteExpiredOAuth2RequestReplays(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2RequestReplays, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 request replays: %w", err)
	}

	return nil
}

// DeleteExpiredOAuth2ConsentSessions removes every OAuth2.0 consent session which expired at or before now without being
// responded to.
func (p *SQLProvider) DeleteExpiredOAuth2ConsentSessions(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2ConsentSessions, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 consent sessions: %w", err)
	}

	return nil
}

// DeleteExpiredOAuth2DeviceCodeSessions removes every OAuth2.0 device code session requested at or before the given time which was never
// redeemed for a token.
func (p *SQLProvider) DeleteExpiredOAuth2DeviceCodeSessions(ctx context.Context, requestedBefore time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2DeviceCodeSessions, requestedBefore.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 device code sessions: %w", err)
	}

	return nil
}

// DeleteExpiredOAuth2PushedAuthorizationSessions removes every OAuth2.0 pushed authorization request session requested at or before the
// given time which was never consumed.
func (p *SQLProvider) DeleteExpiredOAuth2PushedAuthorizationSessions(ctx context.Context, requestedBefore time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2PushedAuthorizationSessions, requestedBefore.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 pushed authorization request sessions: %w", err)
	}

	return nil
}

// CheckAndSetOAuth2DPoPProofUsed atomically determines if an OAuth2.0 DPoP proof replay record with the signature of
// the given proof is currently recorded as used and, when it isn't, records it as used until the proof expires. The
// check and the store occur within a single statement so that concurrent requests presenting the same proof cannot both
// observe it as unused.
func (p *SQLProvider) CheckAndSetOAuth2DPoPProofUsed(ctx context.Context, proof model.OAuth2DPoPProof, now time.Time) (used bool, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertOAuth2DPoPProof, proof.Signature, proof.ExpiresAt.UTC(), now.UTC()); err != nil {
		return false, fmt.Errorf("error inserting oauth2 dpop proof with signature '%s': %w", proof.Signature, err)
	}

	var rowsAffected int64

	if rowsAffected, err = result.RowsAffected(); err != nil {
		return false, fmt.Errorf("error inserting oauth2 dpop proof with signature '%s': error occurred determining the number of affected rows: %w", proof.Signature, err)
	}

	// Zero rows are affected only when the conflicting record is unexpired and therefore left unchanged. MySQL reports
	// this only while the CLIENT_FOUND_ROWS flag is off, as otherwise the matched row is counted even when unchanged.
	return rowsAffected == 0, nil
}

// DeleteExpiredOAuth2DPoPProofs removes every OAuth2.0 DPoP proof replay record which expired at or before now. The
// records only exist to reject a proof presented a second time within its own acceptance window, so once that window
// has passed the record has no remaining purpose and would otherwise accumulate for the lifetime of the deployment.
func (p *SQLProvider) DeleteExpiredOAuth2DPoPProofs(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2DPoPProofs, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 dpop proofs: %w", err)
	}

	return nil
}

// SaveOAuth2DPoPNonce saves an OAuth2.0 DPoP nonce to the storage provider.
func (p *SQLProvider) SaveOAuth2DPoPNonce(ctx context.Context, nonce model.OAuth2DPoPNonce) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertOAuth2DPoPNonce, nonce.Signature, nonce.ExpiresAt.UTC()); err != nil {
		return fmt.Errorf("error inserting oauth2 dpop nonce with signature '%s': %w", nonce.Signature, err)
	}

	return nil
}

// LoadOAuth2DPoPNonce loads an OAuth2.0 DPoP nonce from the storage provider.
func (p *SQLProvider) LoadOAuth2DPoPNonce(ctx context.Context, signature string) (nonce *model.OAuth2DPoPNonce, err error) {
	nonce = &model.OAuth2DPoPNonce{}

	if err = p.conn(ctx).GetContext(ctx, nonce, p.sqlSelectOAuth2DPoPNonce, signature); err != nil {
		return nil, fmt.Errorf("error selecting oauth2 dpop nonce with signature '%s': %w", signature, err)
	}

	return nonce, nil
}

// DeleteExpiredOAuth2DPoPNonces removes every OAuth2.0 DPoP nonce which expired at or before now. An expired nonce can
// no longer satisfy a nonce challenge so the row has no remaining purpose.
func (p *SQLProvider) DeleteExpiredOAuth2DPoPNonces(ctx context.Context, now time.Time) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteExpiredOAuth2DPoPNonces, now.UTC()); err != nil {
		return fmt.Errorf("error deleting expired oauth2 dpop nonces: %w", err)
	}

	return nil
}

// AppendAuthenticationLog saves an authentication attempt to the storage provider.
func (p *SQLProvider) AppendAuthenticationLog(ctx context.Context, attempt model.AuthenticationAttempt) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertAuthenticationAttempt,
		attempt.Time, attempt.Successful, attempt.Banned, attempt.Username,
		attempt.Type, attempt.RemoteIP, attempt.RequestURI, attempt.RequestMethod); err != nil {
		return fmt.Errorf("error inserting authentication attempt for user '%s': %w", attempt.Username, err)
	}

	return nil
}

// LoadRegulationRecordsByUser loads the regulation records from the storage provider for a given username.
func (p *SQLProvider) LoadRegulationRecordsByUser(ctx context.Context, username string, since time.Time, limit int) (records []model.RegulationRecord, err error) {
	exp := banExpiresExpired{}

	if err = p.conn(ctx).GetContext(ctx, &exp, p.sqlSelectBannedUserLastTime, username); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("error selecting last banned user time for username '%s': %w", username, err)
		}
	}

	if expiration := exp.Expiration(); expiration.After(since) {
		since = expiration
	}

	records = make([]model.RegulationRecord, 0, limit)

	if err = p.conn(ctx).SelectContext(ctx, &records, p.sqlSelectAuthenticationLogsRegulationRecordsByUsername, since, username, false, limit); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting regulation records for username '%s': %w", username, err)
	}

	return records, nil
}

// SaveBannedUser saves a banned user to the storage provider.
func (p *SQLProvider) SaveBannedUser(ctx context.Context, ban *model.BannedUser) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertBannedUser, ban.Expires, ban.Username, ban.Source, ban.Reason); err != nil {
		return fmt.Errorf("error inserting banned user with username '%s' and source '%s' and reason '%s': %w", ban.Username, ban.Source, ban.Reason.String, err)
	}

	return nil
}

// LoadBannedUser loads the bans from the storage provider for a given username.
func (p *SQLProvider) LoadBannedUser(ctx context.Context, username string) (bans []model.BannedUser, err error) {
	bans = []model.BannedUser{}

	if err = p.conn(ctx).SelectContext(ctx, &bans, p.sqlSelectBannedUser, username, time.Now()); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting banned user records for username '%s': %w", username, err)
	}

	return bans, nil
}

// LoadBannedUserByID loads a banned user from the storage provider given an id.
func (p *SQLProvider) LoadBannedUserByID(ctx context.Context, id int) (ban model.BannedUser, err error) {
	if err = p.conn(ctx).GetContext(ctx, &ban, p.sqlSelectBannedUserByID, id); err != nil {
		return model.BannedUser{}, fmt.Errorf("error selecting banned user with id '%d': %w", id, err)
	}

	return ban, nil
}

// LoadBannedUsers loads a page of banned users from the storage provider.
func (p *SQLProvider) LoadBannedUsers(ctx context.Context, limit, page int) (bans []model.BannedUser, err error) {
	bans = []model.BannedUser{}

	if err = p.conn(ctx).SelectContext(ctx, &bans, p.sqlSelectBannedUsers, false, time.Now(), limit, limit*page); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting banned user records: %w", err)
	}

	return bans, nil
}

// RevokeBannedUser revokes a banned user in the storage provider given an id.
func (p *SQLProvider) RevokeBannedUser(ctx context.Context, id int, expired time.Time) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlRevokeBannedUser, expired, id); err != nil {
		return fmt.Errorf("error revoking banned user with id '%d': %w", id, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error revoking banned user with id '%d': %w", id, err)
	}

	return nil
}

// LoadRegulationRecordsByIP loads the regulation records from the storage provider for a given IP.
func (p *SQLProvider) LoadRegulationRecordsByIP(ctx context.Context, ip model.IP, since time.Time, limit int) (records []model.RegulationRecord, err error) {
	exp := banExpiresExpired{}

	if err = p.conn(ctx).GetContext(ctx, &exp, p.sqlSelectBannedIPLastTime, ip); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("error selecting last banned time for ip '%s': %w", ip, err)
		}
	}

	if expiration := exp.Expiration(); expiration.After(since) {
		since = expiration
	}

	records = make([]model.RegulationRecord, 0, limit)

	if err = p.conn(ctx).SelectContext(ctx, &records, p.sqlSelectAuthenticationLogsRegulationRecordsByRemoteIP, since, ip, false, limit); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting regulation records for ip '%s': %w", ip, err)
	}

	return records, nil
}

// SaveBannedIP saves a banned IP to the storage provider.
func (p *SQLProvider) SaveBannedIP(ctx context.Context, ban *model.BannedIP) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlInsertBannedIP, ban.Expires, ban.IP, ban.Source, ban.Reason); err != nil {
		return fmt.Errorf("error inserting banned ip with ip '%s' and source '%s' and reason '%s': %w", ban.IP, ban.Source, ban.Reason.String, err)
	}

	return nil
}

// LoadBannedIP loads the bans from the storage provider for a given IP.
func (p *SQLProvider) LoadBannedIP(ctx context.Context, ip model.IP) (bans []model.BannedIP, err error) {
	bans = []model.BannedIP{}

	if err = p.conn(ctx).SelectContext(ctx, &bans, p.sqlSelectBannedIP, ip, false, time.Now()); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting banned ip records for ip '%s': %w", ip, err)
	}

	return bans, nil
}

// LoadBannedIPByID loads a banned IP from the storage provider given an id.
func (p *SQLProvider) LoadBannedIPByID(ctx context.Context, id int) (ban model.BannedIP, err error) {
	if err = p.conn(ctx).GetContext(ctx, &ban, p.sqlSelectBannedIPByID, id); err != nil {
		return model.BannedIP{}, fmt.Errorf("error selecting banned ip with id '%d': %w", id, err)
	}

	return ban, nil
}

// LoadBannedIPs loads a page of banned IPs from the storage provider.
func (p *SQLProvider) LoadBannedIPs(ctx context.Context, limit, page int) (bans []model.BannedIP, err error) {
	bans = []model.BannedIP{}

	if err = p.conn(ctx).SelectContext(ctx, &bans, p.sqlSelectBannedIPs, time.Now(), limit, limit*page); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting banned ip records: %w", err)
	}

	return bans, nil
}

// RevokeBannedIP revokes a banned IP in the storage provider given an id.
func (p *SQLProvider) RevokeBannedIP(ctx context.Context, id int, expired time.Time) (err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlRevokeBannedIP, expired, id); err != nil {
		return fmt.Errorf("error revoking banned ip with id '%d': %w", id, err)
	}

	if err = checkSingleUpdateResult(result); err != nil {
		return fmt.Errorf("error revoking banned ip with id '%d': %w", id, err)
	}

	return nil
}

// GetAuthenticationLogsStats returns statistics about the authentication_logs table.
func (p *SQLProvider) GetAuthenticationLogsStats(ctx context.Context) (stats *AuthLogStats, err error) {
	stats = &AuthLogStats{}

	if err = p.conn(ctx).GetContext(ctx, stats, p.sqlSelectAuthenticationLogsStats); err != nil {
		return nil, fmt.Errorf("error retrieving statistics for table 'authentication_logs': %w", err)
	}

	if stats.Oldest, err = p.getAuthenticationLogsTime(ctx, p.sqlSelectAuthenticationLogsOldestTime); err != nil {
		return nil, fmt.Errorf("error retrieving oldest record time for table 'authentication_logs': %w", err)
	}

	if stats.Newest, err = p.getAuthenticationLogsTime(ctx, p.sqlSelectAuthenticationLogsNewestTime); err != nil {
		return nil, fmt.Errorf("error retrieving newest record time for table 'authentication_logs': %w", err)
	}

	return stats, nil
}

func (p *SQLProvider) getAuthenticationLogsTime(ctx context.Context, query string) (value sql.NullTime, err error) {
	if err = p.conn(ctx).GetContext(ctx, &value, query); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return sql.NullTime{}, err
	}

	return value, nil
}

// GetAuthenticationLogsPrunePreview returns statistics about the authentication_logs records older than the cutoff duration.
func (p *SQLProvider) GetAuthenticationLogsPrunePreview(ctx context.Context, cutoffDuration time.Duration) (stats *DeleteAuthLogStats, err error) {
	stats = &DeleteAuthLogStats{}

	if err = p.conn(ctx).GetContext(ctx, stats, p.sqlSelectTotalMinMaxAuthenticationLogs, time.Now().Add(-cutoffDuration)); err != nil {
		return nil, fmt.Errorf("error retrieving preview for table 'authentication_logs': %w", err)
	}

	return stats, nil
}

// PruneAuthenticationLogs deletes authentication_logs records older than the cutoff duration in batches of at most
// batchSize records, stopping once a batch deletes fewer records than the batch size. On error the results reflect the
// batches which completed before the error occurred.
func (p *SQLProvider) PruneAuthenticationLogs(ctx context.Context, cutoffDuration time.Duration, batchSize int) (results *DeleteAuthLogResults, err error) {
	if batchSize <= 0 {
		return &DeleteAuthLogResults{}, fmt.Errorf("error pruning table 'authentication_logs': batch size must be greater than 0 but is %d", batchSize)
	}

	var (
		result   sql.Result
		affected int64
	)

	start, cutoff := time.Now(), time.Now().Add(-cutoffDuration)
	results = &DeleteAuthLogResults{}

	defer func() {
		results.TotalTime = time.Since(start)

		if results.TotalBatches > 0 {
			results.AverageTime = results.TotalTime / time.Duration(results.TotalBatches)
		}

		if seconds := results.TotalTime.Seconds(); seconds > 0 {
			results.RecordsPerSecond = int(float64(results.TotalDeleted) / seconds)
		}
	}()

	for {
		if result, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteAuthenticationLogsBatch, cutoff, batchSize); err != nil {
			return results, fmt.Errorf("error deleting batch %d from table 'authentication_logs': %w", results.TotalBatches+1, err)
		}

		if affected, err = result.RowsAffected(); err != nil {
			return results, fmt.Errorf("error retrieving rows affected by batch %d from table 'authentication_logs': %w", results.TotalBatches+1, err)
		}

		if affected > 0 {
			results.TotalBatches++
			results.TotalDeleted += affected
		}

		if affected < int64(batchSize) {
			return results, nil
		}
	}
}

// SaveCachedData saves cached data to the storage provider.
func (p *SQLProvider) SaveCachedData(ctx context.Context, data model.CachedData) (err error) {
	if data.Encrypted {
		if data.Value, err = utils.Encrypt(data.Value, p.aad.Get(tableCachedData, columnValue, data.Name), p.keys.encryption); err != nil {
			return fmt.Errorf("error encrypting cached data name '%s': %w", data.Name, err)
		}
	}

	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlUpsertCachedData, data.Name, time.Now(), data.Encrypted, data.Value); err != nil {
		return fmt.Errorf("error inserting cached data with name '%s': %w", data.Name, err)
	}

	return nil
}

// LoadCachedData loads cached data from the storage provider given a name.
func (p *SQLProvider) LoadCachedData(ctx context.Context, name string) (data *model.CachedData, err error) {
	data = &model.CachedData{}

	if err = p.conn(ctx).GetContext(ctx, data, p.sqlSelectCachedData, name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("error selecting cached data with name '%s': %w", name, err)
	}

	if data.Encrypted {
		if data.Value, err = utils.Decrypt(data.Value, p.aad.Get(tableCachedData, columnValue, data.Name), p.keys.encryption); err != nil {
			return nil, fmt.Errorf("error decrypting cached data with name '%s': %w", name, err)
		}
	}

	return data, nil
}

// DeleteCachedData deletes cached data from the storage provider given a name.
func (p *SQLProvider) DeleteCachedData(ctx context.Context, name string) (err error) {
	if _, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteCachedData, name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		return fmt.Errorf("error deleting cached data with name '%s': %w", name, err)
	}

	return nil
}

var (
	_ Provider = (*SQLProvider)(nil)
)

// CountStaleOAuth2ConsentSessions returns the number of consent sessions which have expired before the given time
// and which the user has already responded to, excluding those referenced by an active access token issued after
// accessIssuedAfter or an active refresh token issued after refreshIssuedAfter.
func (p *SQLProvider) CountStaleOAuth2ConsentSessions(ctx context.Context, before, accessIssuedAfter, refreshIssuedAfter time.Time) (count int, err error) {
	if err = p.conn(ctx).GetContext(ctx, &count, p.sqlCountStaleOAuth2ConsentSessions, before.UTC(), before.UTC(), accessIssuedAfter.UTC(), refreshIssuedAfter.UTC()); err != nil {
		return 0, fmt.Errorf("error counting stale oauth2 consent sessions: %w", err)
	}

	return count, nil
}

// DeleteStaleOAuth2ConsentSessions deletes the consent sessions which have expired before the given time, and which were
// either never responded to or were responded to before it, excluding those referenced by an active access token issued after
// accessIssuedAfter or an active refresh token issued after refreshIssuedAfter. The session tables which reference
// them cascade.
func (p *SQLProvider) DeleteStaleOAuth2ConsentSessions(ctx context.Context, before, accessIssuedAfter, refreshIssuedAfter time.Time) (deleted int, err error) {
	var result sql.Result

	if result, err = p.conn(ctx).ExecContext(ctx, p.sqlDeleteStaleOAuth2ConsentSessions, before.UTC(), before.UTC(), accessIssuedAfter.UTC(), refreshIssuedAfter.UTC()); err != nil {
		return 0, fmt.Errorf("error deleting stale oauth2 consent sessions: %w", err)
	}

	var affected int64

	if affected, err = result.RowsAffected(); err != nil {
		return 0, fmt.Errorf("error determining the number of stale oauth2 consent sessions deleted: %w", err)
	}

	return int(affected), nil
}
