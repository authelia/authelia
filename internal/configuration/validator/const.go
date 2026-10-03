// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"regexp"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"golang.org/x/net/idna"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/webauthn"
)

const (
	loopback = "127.0.0.1"

	placeholderCSPOIDCClientFrontChannelLogoutURIs = "${OIDC_CLIENT_FRONTCHANNEL_LOGOUT_URIS}"
)

const (
	oidcRefreshTokenGracePeriodMaximum            = time.Second * 10
	oidcPushedAuthorizationRequestLifespanMinimum = time.Second * 5
	oidcPushedAuthorizationRequestLifespanLimit   = time.Minute * 10
)

const (
	envExternalIdentityOpenIDConnectAllowDuplicateIssuer = "X_AUTHELIA_DEV_EXTID_OPENID_CONNECT_ALLOW_DUPLICATE_ISSUER"
)

// Policy constants.
const (
	policyBypass    = "bypass"
	policyOneFactor = "one_factor"
	policyTwoFactor = "two_factor"
	policyDeny      = "deny"
)

const (
	i18nAuthelia = "{{authelia}}"
)

const (
	durationZero = time.Duration(0)
)

const (
	maximumOIDCDPoPProofLifespan = time.Minute
	maximumOIDCDPoPClockSkew     = time.Minute
	maximumOIDCDPoPNonceLifespan = time.Hour

	maximumOIDCBackChannelLogoutLifespan = 2 * time.Minute
)

// Hashing constants.
const (
	hashLegacyArgon2id = "argon2id"
	hashLegacySHA512   = schema.SHA512Lower

	hashArgon2    = "argon2"
	hashSHA2Crypt = "sha2crypt"
	hashPBKDF2    = "pbkdf2"
	hashScrypt    = "scrypt"
	hashBcrypt    = "bcrypt"

	hashScryptVariantYesCrypt = "yescrypt"
)

// Scheme constants.
const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
	schemeData  = "data"
)

// General fmt consts.
const (
	errFmtMustBeOneOf = "'%s' must be one of %s but it's configured as '%s'"
)

// Notifier Error constants.
const (
	errFmtNotifierMultipleConfigured = "notifier: please ensure only one of the 'smtp' or 'filesystem' notifier is configured"
	errFmtNotifierNotConfigured      = "notifier: you must ensure either the 'smtp' or 'filesystem' notifier " +
		"is configured"
	errFmtNotifierDisabledWithProvider = "notifier: option 'disable' can't be enabled at the same time as the " +
		"'smtp' or 'filesystem' notifier is configured"
	errFmtNotifierDisabledWithoutWebhooks = "notifier: option 'disable' requires at least one webhook destination " +
		"to be configured via the 'webhooks' section"
	errFmtNotifierTemplatePathNotExist            = "notifier: option 'template_path' refers to location '%s' which does not exist"
	errFmtNotifierTemplatePathUnknownError        = "notifier: option 'template_path' refers to location '%s' which couldn't be opened: %w"
	errFmtNotifierFileSystemFileNameNotConfigured = "notifier: filesystem: option 'filename' is required"
	errFmtNotifierSMTPNotConfigured               = "notifier: smtp: option '%s' is required"
	errFmtNotifierSMTPTLSConfigInvalid            = "notifier: smtp: tls: %w"
	errFmtNotifierSMTPAddress                     = "notifier: smtp: option 'address' with value '%s' is invalid: %w"
	errFmtNotifierSMTPAddressLegacyAndModern      = "notifier: smtp: option 'host' and 'port' can't be configured at the same time as 'address'"

	errFmtNotifierStartTlsDisabled = "notifier: smtp: option 'disable_starttls' is enabled: " +
		"opportunistic STARTTLS is explicitly disabled which means all emails will be sent insecurely over plaintext " +
		"and this setting is only necessary for non-compliant SMTP servers which advertise they support STARTTLS " +
		"when they actually don't support STARTTLS"
)

const (
	errSuffixMustBeOneOf = "must be one of %s but it's configured as '%s'"
)

const (
	errFmtAuthBackendPasswordChangeRequiredAttributeUnknown    = "authentication_backend: password_change: option 'required_attribute' is configured as '%s' but that attribute is not defined"
	errFmtAuthBackendPasswordChangeRequiredAttributeNotBoolean = "authentication_backend: password_change: option 'required_attribute' is configured as '%s' but that attribute is not a single valued boolean extra attribute or a user attribute definition"
	errFmtAuthBackendPasswordChangeRequiredAttributeDisabled   = "authentication_backend: password_change: option 'required_attribute' can't be configured when option 'disable' is true"
	errFmtAuthBackendPasswordChangeClearAttributeUnknown       = "authentication_backend: password_change: option 'clear_attribute' is configured as '%s' but that attribute is not a configured extra attribute"
	errFmtAuthBackendPasswordChangeClearAttributeRequired      = "authentication_backend: password_change: option 'clear_attribute' can't be configured without option 'required_attribute'"
)

const (
	errFmtDefinitionsUserAttributesReservedOrDefined = "definitions: user_attributes: %s: attribute name '%s' is either reserved or already defined in the authentication backend"
	errFmtDefinitionsURIParsersName                  = "definitions: uri_parsers: %s: option '%s' must only include the values %s but has '%s'"
	errFmtDefinitionsURIParsersConflict              = "definitions: uri_parsers: %s: the value '%s' can't be in both the 'allow' and 'reject' options"
	errFmtDefinitionsURIParsersExclusive             = "definitions: uri_parsers: %s: the values '%s' and '%s' are mutually exclusive but both are configured"
)

// Authentication Backend Error constants.
const (
	errFmtAuthBackendNotConfigured = "authentication_backend: you must ensure either the 'file' or 'ldap' " +
		"authentication backend is configured"
	errFmtAuthBackendMultipleConfigured = "authentication_backend: please ensure only one of the 'file' or 'ldap' " +
		"backend is configured"
	errFmtAuthBackendRefreshInterval = "authentication_backend: option 'refresh_interval' is configured to '%s' but " +
		"it must be either in duration common syntax or one of 'disable', or 'always': %w"
	errFmtAuthBackendPasswordResetCustomURLScheme = "authentication_backend: password_reset: option 'custom_url' is" +
		" configured to '%s' which has the scheme '%s' but the scheme must be either 'http' or 'https'"
	errFmtAuthBackendRegistrationCustomURLScheme = "authentication_backend: registration: option 'custom_url' is" +
		" configured to '%s' which has the scheme '%s' but the scheme must be either 'http' or 'https'"

	errFmtIdentityProvidersClientsRequired            = "authentication_backend: identity_providers: option 'clients' is required but it's not configured"
	errFmtIdentityProvidersClientID                   = "authentication_backend: identity_providers: clients: client '%s': the key must match the pattern '%s'"
	errFmtIdentityProvidersClientOptionsNone          = "authentication_backend: identity_providers: clients: client '%s': one of the options 'oauth2' or 'plex' is required but neither is configured"
	errFmtIdentityProvidersClientOptionsMultiple      = "authentication_backend: identity_providers: clients: client '%s': only one of the options 'oauth2' or 'plex' may be configured but both are configured"
	errFmtIdentityProvidersClientTypeDuplicate        = "authentication_backend: identity_providers: clients: only one client may be for the provider '%s' but it's configured for the clients %s"
	errFmtIdentityProvidersClientIssuerDuplicate      = "authentication_backend: identity_providers: clients: option 'issuer' must be unique for 'openid_connect' clients but '%s' is configured for the clients %s"
	errFmtIdentityProvidersClientType                 = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'type' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientOptionRequired       = "authentication_backend: identity_providers: clients: client '%s': %s: option '%s' is required but it's not configured"
	errFmtIdentityProvidersClientOptionUnsupported    = "authentication_backend: identity_providers: clients: client '%s': oauth2: option '%s' is not supported by the '%s' provider type but it's configured"
	errFmtIdentityProvidersClientLogoURI              = "authentication_backend: identity_providers: clients: client '%s': %s: option 'logo_uri' must have the 'https' scheme or be a 'data' URI with an image media type but it's configured as '%s'"
	errFmtIdentityProvidersClientLogoURIParse         = "authentication_backend: identity_providers: clients: client '%s': %s: option 'logo_uri' must be a valid URL but it could not be parsed: %w"
	errFmtIdentityProvidersClientIssuerScheme         = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'issuer' must have the 'https' scheme but it's configured as '%s'"
	errFmtIdentityProvidersClientIssuerParse          = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'issuer' must be a valid URL but it could not be parsed: %w"
	errFmtIdentityProvidersClientIssuerHost           = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'issuer' must be an absolute URL with a host but it's configured as '%s'"
	errFmtIdentityProvidersClientIssuerQuery          = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'issuer' must not have a query or fragment but it's configured as '%s'"
	errFmtIdentityProvidersClientEndpointHost         = "authentication_backend: identity_providers: clients: client '%s': oauth2: endpoints: option '%s' must be an absolute URL with a host but it's configured as '%s'"
	errFmtIdentityProvidersClientAlg                  = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'id_token_signed_response_alg' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientUserInfoAlg          = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'userinfo_signed_response_alg' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientAuthMethod           = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'token_endpoint_auth_method' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientResponseMode         = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'response_mode' must be one of %s when the 'response_type' is '%s' but it's configured as '%s'"
	errFmtIdentityProvidersClientResponseType         = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'response_type' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientPKCE                 = "authentication_backend: identity_providers: clients: client '%s': oauth2: pkce: option 'challenge_method' must be 'S256' but it's configured as '%s'"
	errFmtIdentityProvidersClientEndpoint             = "authentication_backend: identity_providers: clients: client '%s': oauth2: endpoints: option '%s' is required when discovery is disabled but it's not configured"
	errFmtIdentityProvidersClientEndpointJWKS         = "authentication_backend: identity_providers: clients: client '%s': oauth2: endpoints: option 'jwks' is required when discovery is disabled and no 'jwks' are configured but it's not configured"
	errFmtIdentityProvidersClientEndpointPAR          = "authentication_backend: identity_providers: clients: client '%s': oauth2: endpoints: option 'pushed_authorization_request' is required when 'require_pushed_authorization_requests' is enabled and discovery is disabled but it's not configured"
	errFmtIdentityProvidersClientEndpointScheme       = "authentication_backend: identity_providers: clients: client '%s': oauth2: endpoints: option '%s' must have the 'https' scheme but it's configured as '%s'"
	errFmtIdentityProvidersClientEndpointParse        = "authentication_backend: identity_providers: clients: client '%s': oauth2: endpoints: option '%s' must be a valid URL but it could not be parsed: %w"
	errFmtIdentityProvidersClientSecretRequired       = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'client_secret' is required when the 'token_endpoint_auth_method' is '%s' but it's not configured"
	errFmtIdentityProvidersClientSigningKeyRequired   = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'token_endpoint_auth_signing_key' is required when the 'token_endpoint_auth_method' is 'private_key_jwt' but it's not configured"
	errFmtIdentityProvidersClientSigningKeyMethod     = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'token_endpoint_auth_signing_key' can only be configured when the 'token_endpoint_auth_method' is 'private_key_jwt' but it's configured as '%s'"
	errFmtIdentityProvidersClientSigningKeyAlg        = "authentication_backend: identity_providers: clients: client '%s': oauth2: %s: option 'algorithm' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientSigningKeyBits       = "authentication_backend: identity_providers: clients: client '%s': oauth2: %s: option 'key' must be an RSA key with at least 2048 bits but it has %d"
	errFmtIdentityProvidersClientSigningKeyInvalid    = "authentication_backend: identity_providers: clients: client '%s': oauth2: %s: option 'key' is invalid: %w"
	errFmtIdentityProvidersClientAuthSigningAlg       = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'token_endpoint_auth_signing_alg' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientAuthSigningAlgMethod = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'token_endpoint_auth_signing_alg' can only be configured when the 'token_endpoint_auth_method' is 'client_secret_jwt' but it's configured as '%s'"
	errFmtIdentityProvidersClientSecretLength         = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'client_secret' must have at least %d bytes when the 'token_endpoint_auth_signing_alg' is '%s' but it has %d"
	errFmtIdentityProvidersClientTLSRequired          = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'tls' is required when the 'token_endpoint_auth_method' is '%s' but it's not configured"
	errFmtIdentityProvidersClientTLSOption            = "authentication_backend: identity_providers: clients: client '%s': oauth2: tls: option '%s' is required when option '%s' is configured but it's not configured"
	errFmtIdentityProvidersClientTLSMismatch          = "authentication_backend: identity_providers: clients: client '%s': oauth2: tls: option 'certificate_chain' does not contain the public key of the option 'private_key'"
	errFmtIdentityProvidersClientAuthorizationAlg     = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'authorization_signed_response_alg' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientAuthorizationAlgMode = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'authorization_signed_response_alg' can only be configured when the 'response_mode' is one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientSecurityProfile      = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'security_profile' must be one of %s but it's configured as '%s'"
	errFmtIdentityProvidersClientProfileValue         = "authentication_backend: identity_providers: clients: client '%s': oauth2: option '%s' must be %s when the 'security_profile' is '%s' but it's configured as '%s'"
	errFmtIdentityProvidersClientProfileRequired      = "authentication_backend: identity_providers: clients: client '%s': oauth2: option '%s' is required when the 'security_profile' is '%s' but it's not configured"
	errFmtIdentityProvidersClientProfileBound         = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'dpop_signing_key' or 'tls' is required when the 'security_profile' is '%s' but neither is configured"
	errFmtIdentityProvidersClientProfileForbidden     = "authentication_backend: identity_providers: clients: client '%s': oauth2: option '%s' must not be configured when the 'security_profile' is '%s'"
	errFmtIdentityProvidersClientProfileIssuer        = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'allow_missing_issuer_parameter' must not be enabled when the 'security_profile' is '%s' unless the 'response_mode' is one of %s"
	errFmtIdentityProvidersClientClaimsMapping        = "authentication_backend: identity_providers: clients: client '%s': %s: claims_mapping: %w"
	errFmtIdentityProvidersClientPlexClaimsMappingAMR = "authentication_backend: identity_providers: clients: client '%s': plex: claims_mapping: the claim 'amr' can't be mapped as a sign in with Plex is always a password sign in"
	errFmtIdentityProvidersClientAMROverride          = "authentication_backend: identity_providers: clients: client '%s': oauth2: authentication_methods_reference: option 'default' is required when 'override' is enabled but it's not configured"
	errFmtIdentityProvidersClientAMRDefaultEmpty      = "authentication_backend: identity_providers: clients: client '%s': oauth2: authentication_methods_reference: option 'default' must not contain empty values"
	errFmtIdentityProvidersClientIssuerParameter      = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'allow_missing_issuer_parameter' must not be enabled when '%s' is enabled"
	errFmtIdentityProvidersClientUndeclaredPKCE       = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'allow_undeclared_pkce' must be enabled when discovery is disabled and the 'response_type' includes 'code' as the provider can't declare its support"
	errFmtIdentityProvidersClientNonce                = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'disable_nonce' must not be enabled when 'allow_undeclared_pkce' is enabled as nothing then protects the sign in from replay"
	errFmtIdentityProvidersClientNonceResponseType    = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'disable_nonce' must not be enabled when the 'response_type' is '%s' as it's required unless the 'response_type' is 'code'"
	errFmtIdentityProvidersClientScopeOfflineAccess   = "authentication_backend: identity_providers: clients: client '%s': oauth2: option 'scopes' should not have the value 'offline_access' as Authelia never uses the refresh token which it requests"
	errFmtIdentityProvidersClientParamName            = "authentication_backend: identity_providers: clients: client '%s': oauth2: authorization_parameters: parameter '%s' must match the pattern '%s'"
	errFmtIdentityProvidersClientParamReserved        = "authentication_backend: identity_providers: clients: client '%s': oauth2: authorization_parameters: parameter '%s' must not be configured as it's set by Authelia"

	errFmtFileAuthBackendPathNotConfigured              = "authentication_backend: file: option 'path' is required"
	errFmtFileAuthBackendExtraAttributeValueTypeMissing = "authentication_backend: file: extra_attributes: %s: option 'value_type' is required"
	errFmtFileAuthBackendExtraAttributeValueType        = "authentication_backend: file: extra_attributes: %s: option 'value_type' must be one of 'string', 'integer', or 'boolean' but it's configured as '%s'"
	errFmtFileAuthBackendExtraAttributeReserved         = "authentication_backend: file: extra_attributes: %s: attribute name '%s' is reserved"
	errFmtFileAuthBackendPasswordUnknownAlg             = "authentication_backend: file: password: option 'algorithm' " +
		errSuffixMustBeOneOf
	errFmtFileAuthBackendPassword               = "authentication_backend: file: password: %s: "
	errFmtFileAuthBackendPasswordInvalidVariant = errFmtFileAuthBackendPassword +
		"option 'variant' " + errSuffixMustBeOneOf
	errFmtFileAuthBackendPasswordOptionInvalid = errFmtFileAuthBackendPassword +
		"option '%s' is configured as '%d' but must be '%d' when '%s' is set to '%v'"
	errFmtFileAuthBackendPasswordOptionTooLarge = errFmtFileAuthBackendPassword +
		"option '%s' is configured as '%d' but must be less than or equal to '%d'"
	errFmtFileAuthBackendPasswordOptionTooSmall = errFmtFileAuthBackendPassword +
		"option '%s' is configured as '%d' but must be greater than or equal to '%d'"
	errFmtFileAuthBackendPasswordArgon2MemoryTooLow = "authentication_backend: file: password: argon2: " +
		"option 'memory' is configured as '%d' but must be greater than or equal to '%d' or '%d' (the value of 'parallelism) multiplied by '%d'"

	errFmtLDAPAuthBackendUnauthenticatedBindWithPassword       = "authentication_backend: ldap: option 'permit_unauthenticated_bind' can't be enabled when a password is specified"
	errFmtLDAPAuthBackendUnauthenticatedBindWithResetEnabled   = "authentication_backend: ldap: option 'permit_unauthenticated_bind' can't be enabled when password reset is enabled"
	errFmtLDAPAuthBackendUnauthenticatedBindWithUserManagement = "authentication_backend: ldap: option 'permit_unauthenticated_bind' can't be enabled when user management is enabled"

	errFmtLDAPAuthBackendMissingOption                  = "authentication_backend: ldap: option '%s' is required"
	errFmtLDAPAuthBackendExtraAttributeValueTypeMissing = "authentication_backend: ldap: attributes: extra: %s: option 'value_type' is required"
	errFmtLDAPAuthBackendExtraAttributeValueType        = "authentication_backend: ldap: attributes: extra: %s: option 'value_type' must be one of 'string', 'integer', or 'boolean' but it's configured as '%s'"
	errFmtLDAPAuthBackendExtraAttributeReserved         = "authentication_backend: ldap: attributes: extra: %s: attribute name '%s' is reserved"
	errFmtLDAPAuthBackendTLSConfigInvalid               = "authentication_backend: ldap: tls: %w"
	errFmtLDAPAuthBackendOption                         = "authentication_backend: ldap: option '%s' "
	errFmtLDAPAuthBackendOptionMustBeOneOf              = errFmtLDAPAuthBackendOption +
		errSuffixMustBeOneOf
	errFmtLDAPAuthBackendFilterReplacedPlaceholders = errFmtLDAPAuthBackendOption +
		"has an invalid placeholder: '%s' has been removed, please use '%s' instead"
	errFmtLDAPAuthBackendAddress                    = "authentication_backend: ldap: option 'address' with value '%s' is invalid: %w"
	errFmtLDAPAuthBackendFilterEnclosingParenthesis = errFmtLDAPAuthBackendOption +
		"must contain enclosing parenthesis: '%s' should probably be '(%s)'"
	errFmtLDAPAuthBackendFilterMissingPlaceholder = errFmtLDAPAuthBackendOption +
		"must contain the placeholder '{%s}' but it's absent"
	errFmtLDAPAuthBackendFilterMissingPlaceholderGroupSearchMode = errFmtLDAPAuthBackendOption +
		"must contain one of the %s placeholders when using a group_search_mode of '%s' but they're absent"
	errFmtLDAPAuthBackendFilterMissingAttribute = "authentication_backend: ldap: attributes: option '%s' " +
		"must be provided when using the %s placeholder but it's absent"

	errFmtLDAPAuthBackendUserManagementRequiredAttributeNotSupported   = "authentication_backend: ldap: user_management: option 'required_attributes' contains the attribute '%s' which is not a supported attribute: supported attributes are determined by the LDAP attribute mappings and extra attributes configured"
	errFmtLDAPAuthBackendUserManagementRDNAttributeInvalid             = "authentication_backend: ldap: user_management: option 'created_users_rdn_attribute' is invalid: '%s' is not a valid attribute name"
	errFmtLDAPAuthBackendUserManagementRDNTemplateInvalid              = "authentication_backend: ldap: user_management: option 'created_users_rdn_format' is invalid: %w"
	errFmtLDAPAuthBackendUserManagementRDNTemplateFieldUnsupported     = "authentication_backend: ldap: user_management: option 'created_users_rdn_format' references field '%s' which is not a supported attribute: ensure the attribute is mapped in the LDAP configuration"
	errFmtLDAPAuthBackendUserManagementRDNTemplateFieldNotRequired     = "authentication_backend: ldap: user_management: option 'created_users_rdn_format' references field '%s' which is not a required attribute: add it to the option 'required_attributes'"
	errFmtLDAPAuthBackendUserManagementRDNTemplateActionUnsupported    = "authentication_backend: ldap: user_management: option 'created_users_rdn_format' uses the '%s' action which is not supported: only fields, functions and the 'if' action are supported"
	errFmtLDAPAuthBackendUserManagementRDNTemplateNoFields             = "authentication_backend: ldap: user_management: option 'created_users_rdn_format' does not reference any field: every created user would have the same relative distinguished name"
	errFmtLDAPAuthBackendUserManagementRDNAttributeRequired            = "authentication_backend: ldap: user_management: option 'created_users_rdn_attribute' must be configured when the option 'created_users_rdn_format' is configured"
	errFmtLDAPAuthBackendUserManagementExtraAttributeProtected         = "authentication_backend: ldap: attributes: extra: attribute '%s' can't be used when user management is enabled: the attribute controls the password or the state of the account"
	errFmtLDAPAuthBackendUserManagementExtraAttributeName              = "authentication_backend: ldap: attributes: extra: %s: attribute name '%s' can't be used when user management is enabled: the name is a user management attribute"
	errFmtLDAPAuthBackendUserManagementExtraAttributeMapped            = "authentication_backend: ldap: attributes: extra: attribute '%s' can't be used when user management is enabled: the attribute is already mapped by the option '%s'"
	errFmtLDAPAuthBackendUserManagementExtraAttributeDuplicateName     = "authentication_backend: ldap: attributes: extra: %s: attribute name '%s' can't be used when user management is enabled: the name is already used by the attribute '%s'"
	errFmtFileAuthBackendUserManagementRequiredAttributeNotSupported   = "authentication_backend: file: user_management: option 'required_attributes' contains the attribute '%s' which is not a supported attribute: supported attributes are the user attributes and the configured extra attributes prefixed with 'extra.'"
	errFmtAuthBackendUserManagementUserObjectClassesRequiredForCustom  = "authentication_backend: ldap: user_management: option 'user_object_classes' must be specified for custom/unknown LDAP servers"
	errFmtAuthBackendUserManagementGroupObjectClassesRequiredForCustom = "authentication_backend: ldap: user_management: option 'group_object_classes' must be specified for custom/unknown LDAP servers"
)

// TOTP Error constants.
const (
	errFmtTOTPInvalidAlgorithm        = "totp: option 'algorithm' must be one of %s but it's configured as '%s'"
	errFmtTOTPInvalidAllowedAlgorithm = "totp: option 'allowed_algorithm' must be one of %s but one of the values is '%s'"
	errFmtTOTPInvalidPeriod           = "totp: option 'period' option must be 15 or more but it's configured as '%d'"
	errFmtTOTPInvalidAllowedPeriod    = "totp: option 'allowed_periods' option must be 15 or more but one of the values is '%d'"
	errFmtTOTPInvalidDigits           = "totp: option 'digits' must be 6 or 8 but it's configured as '%d'"
	errFmtTOTPInvalidAllowedDigit     = "totp: option 'allowed_digits' must only have the values 6 or 8 but one of the values is '%d'"
	errFmtTOTPInvalidSecretSize       = "totp: option 'secret_size' must be %d or higher but it's configured as '%d'" //nolint:gosec
	errFmtTOTPAppsInvalidScheme       = "totp: apps: %s: option 'url' is configured to '%s' which has the scheme '%s' but the scheme must be 'https'"
	errFmtTOTPAppsMissingHost         = "totp: apps: %s: option 'url' is configured to '%s' which does not have a host but it must be an absolute URL with a host"
)

// Storage Error constants.
const (
	errStrStorage                                  = "storage: configuration for a 'local', 'mysql' or 'postgres' database must be provided"
	errStrStorageMultiple                          = "storage: option 'local', 'mysql' and 'postgres' are mutually exclusive but %s have been configured"
	errStrStorageEncryptionKeyMustBeProvided       = "storage: option 'encryption_key' is required"
	errStrStorageEncryptionKeyTooShort             = "storage: option 'encryption_key' must be 20 characters or longer"
	errFmtStorageAddressValidate                   = "storage: %s: option 'address' with value '%s' is invalid: %w"
	errFmtStorageUserMustBeProvided                = "storage: %s: option 'username' is required"
	errFmtStorageOptionMustBeProvided              = "storage: %s: option '%s' is required"
	errFmtStorageOptionAddressConflictWithHostPort = "storage: %s: option 'host' and 'port' can't be configured at the same time as 'address'"
	errFmtStorageFailedToConvertHostPortToAddress  = "storage: %s: option 'address' failed to parse options 'host' and 'port' as address: %w"

	errFmtStorageTLSConfigInvalid                 = "storage: %s: tls: %w"
	errFmtStoragePostgreSQLInvalidSSLMode         = "storage: postgres: ssl: option 'mode' must be one of %s but it's configured as '%s'"
	errFmtStoragePostgreSQLInvalidSSLAndTLSConfig = "storage: postgres: can't define both 'tls' and 'ssl' configuration options"
	warnFmtStoragePostgreSQLInvalidSSLDeprecated  = "storage: postgres: ssl: the ssl configuration options are deprecated and we recommend the tls options instead"
)

// Telemetry Error constants.
const (
	errFmtTelemetryMetricsAddress = "telemetry: metrics: option 'address' with value '%s' is invalid: %w"
)

// OpenID Error constants.
const (
	errFmtOIDCProviderNoClientsConfigured = "identity_providers: oidc: option 'clients' must have one or " +
		"more clients configured"
	errFmtOIDCProviderLifespansRefreshTokenGracePeriodRange         = "identity_providers: oidc: lifespans: option 'refresh_token_grace_period' must be between 0s and %s but it's configured as '%s'"
	errFmtOIDCProviderLifespansCustomRefreshTokenGracePeriodMaximum = "identity_providers: oidc: lifespans: custom: %s: option 'refresh_token_grace_period' must be less than or equal to %s but it's configured as '%s'"
	errFmtOIDCProviderLifespansPushedAuthorizationRequestRange      = "identity_providers: oidc: lifespans: option 'pushed_authorization_request' must be at least %s and less than %s but it's configured as '%s'"
	errFmtOIDCProviderNoPrivateKey                                  = "identity_providers: oidc: option `jwks` is required"
	errFmtOIDCProviderEnforcePKCEInvalidValue                       = "identity_providers: oidc: option 'enforce_pkce' must be 'never', " +
		"'public_clients_only' or 'always', but it's configured as '%s'"
	errFmtOIDCProviderMTLSImplementation             = "identity_providers: oidc: mtls: option 'implementation' must be one of %s but it's configured as '%s'"
	errFmtOIDCProviderMTLSImplementationProxies      = "identity_providers: oidc: mtls: option 'implementation' requires the option 'server: headers: trusted_proxies: enable' to be enabled"
	errFmtOIDCProviderMTLSImplementationNetworks     = "identity_providers: oidc: mtls: option 'implementation' requires the option 'server: headers: trusted_proxies: networks' to be configured unless the server address is a unix domain socket"
	errFmtOIDCProviderMTLSConnectionMode             = "identity_providers: oidc: mtls: option 'enabled' without the option 'implementation' requires Authelia to serve TLS with the option 'server: tls: client_authentication' configured as 'verify_if_given' or 'request'"
	errFmtOIDCProviderMTLSOptionRequiresEnabled      = "identity_providers: oidc: mtls: option '%s' can't be enabled when option 'enabled' is disabled"
	errFmtOIDCProviderMTLSEnforcedDPoPEnforced       = "identity_providers: oidc: mtls: option 'enforced' can't be enabled when the option 'identity_providers: oidc: dpop: enforced' is enabled as a request can only satisfy one of them"
	errFmtOIDCProviderMTLSNoTrustAnchors             = "identity_providers: oidc: mtls: option 'trust_anchors' is not configured and the server TLS listener is not configured to verify client certificates, the '" + oidc.ClientAuthMethodTLSClientAuth + "' client authentication method is unavailable"
	errFmtOIDCProviderMTLSAliasRequiresEnabled       = "identity_providers: oidc: mtls: option 'endpoint_aliases' can't be configured when option 'enabled' is disabled"
	errFmtOIDCProviderMTLSAliasOption                = "identity_providers: oidc: mtls: endpoint_aliases: alias #%d: option '%s' must be an absolute URL with the 'https' scheme but it's configured as '%s'"
	errFmtOIDCProviderMTLSAliasIssuerUnknown         = "identity_providers: oidc: mtls: endpoint_aliases: alias #%d: option 'issuer' must be equal to the 'authelia_url' of a session cookie but it's configured as '%s'"
	errFmtOIDCProviderMTLSAliasURLHost               = "identity_providers: oidc: mtls: endpoint_aliases: alias #%d: option 'url' must not have the same host as the 'authelia_url' of a session cookie but it's configured as '%s'"
	errFmtOIDCProviderMTLSAliasURLPath               = "identity_providers: oidc: mtls: endpoint_aliases: alias #%d: option 'url' must not have a path but it's configured as '%s'"
	errFmtOIDCProviderMTLSAliasURLDuplicate          = "identity_providers: oidc: mtls: endpoint_aliases: alias #%d: option 'url' must be unique but '%s' is configured more than once"
	errFmtOIDCProviderDPoPDurationNotPositive        = "identity_providers: oidc: dpop: option '%s' must be a positive duration but it's configured as '%s'"
	errFmtOIDCProviderDPoPOptionRequiresEnabled      = "identity_providers: oidc: dpop: option '%s' can't be enabled when option 'enabled' is disabled"
	errFmtOIDCProviderDPoPAllowedAlgorithmsInvalid   = "identity_providers: oidc: dpop: option 'allowed_algorithms' must only contain values from %s but it contains '%s'"
	errFmtOIDCProviderBackChannelLogoutOption        = "identity_providers: oidc: backchannel_logout: option "
	errFmtOIDCProviderBackChannelLogoutLifespanShort = errFmtOIDCProviderBackChannelLogoutOption + "'lifespan' must be at least 1 second but it's configured as '%s'"
	errFmtOIDCProviderBackChannelLogoutLifespanLong  = errFmtOIDCProviderBackChannelLogoutOption + "'lifespan' is configured as '%s' which is longer than the recommended maximum of '2m' for a Logout Token"
	errFmtOIDCProviderBackChannelLogoutConcurrency   = errFmtOIDCProviderBackChannelLogoutOption + "'concurrency' must be at least 1 but it's configured as '%d'"
	errFmtOIDCProviderDPoPDurationExcessive          = "identity_providers: oidc: dpop: option '%s' is configured as '%s' which is greater than the recommended maximum of '%s'"
	errFmtOIDCProviderInsecureParameterEntropy       = "identity_providers: oidc: option 'minimum_parameter_entropy' is "
	errFmtOIDCProviderInsecureParameterEntropyUnsafe = errFmtOIDCProviderInsecureParameterEntropy +
		"configured to an unsafe and insecure value, it should at least be %d but it's configured to %d"
	errFmtOIDCProviderInsecureDisabledParameterEntropy = errFmtOIDCProviderInsecureParameterEntropy +
		"disabled which is considered unsafe and insecure"
	errFmtOIDCProviderPrivateKeysInvalid                 = "identity_providers: oidc: jwks: key #%d: option 'key' must be a valid private key but the provided data is malformed as it's missing the public key bits"
	errFmtOIDCProviderPrivateKeysMissing                 = "identity_providers: oidc: jwks: key #%d: option 'key' must be provided"
	errFmtOIDCProviderPrivateKeysWithKeyID               = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'key' must be provided"
	errFmtOIDCProviderPrivateKeysCalcThumbprint          = "identity_providers: oidc: jwks: key #%d: option 'key' failed to calculate thumbprint to configure key id value: %w"
	errFmtOIDCProviderPrivateKeysKeyIDLength             = "identity_providers: oidc: jwks: key #%d with key id '%s': option `key_id` must be 100 characters or less"
	errFmtOIDCProviderPrivateKeysAttributeNotUnique      = "identity_providers: oidc: jwks: key #%d with key id '%s': option '%s' must be unique"
	errFmtOIDCProviderPrivateKeysKeyIDNotValid           = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'key_id' must only contain RFC3986 unreserved characters and must only start and end with alphanumeric characters"
	errFmtOIDCProviderPrivateKeysProperties              = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'key' failed to get key properties: %w"
	errFmtOIDCProviderPrivateKeysInvalidOptionOneOf      = "identity_providers: oidc: jwks: key #%d with key id '%s': option '%s' must be one of %s but it's configured as '%s'"
	errFmtOIDCProviderPrivateKeysRSAKeyLessThan2048Bits  = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'key' is an RSA %d bit private key but it must at minimum be a RSA 2048 bit private key"
	errFmtOIDCProviderPrivateKeysNotUsable               = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'key' is not usable: %w"
	errFmtOIDCProviderPrivateKeysKeyNotSupported         = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'key' must be an RSA private key, ECDSA private key, Ed25519 private key, or ML-DSA private key but it's type is %T"
	errFmtOIDCProviderPrivateKeysKeyCertificateMismatch  = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'certificate_chain' does not appear to contain the public key for the private key provided by option 'key'"
	errFmtOIDCProviderPrivateKeysCertificateChainInvalid = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'certificate_chain' produced an error during validation of the chain: %w"
	errFmtOIDCProviderPrivateKeysNoRS256                 = "identity_providers: oidc: jwks: keys: must at least have one key supporting the '%s' algorithm but only has %s"
	errFmtOIDCProviderPrivateKeysRSA15NotEnabled         = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'algorithm' is configured as '%s' but the 'enable_rsa1_5_key_management' option is not enabled"
	errFmtOIDCProviderSigAlgDeprecated                   = "identity_providers: oidc: option '%s' is configured as '%s' which RFC 9864 has deprecated in the IANA registry as it does not identify the curve in use, it's recommended to configure it as '%s' instead"
	errFmtOIDCProviderPrivateKeysSigAlgDeprecated        = "identity_providers: oidc: jwks: key #%d with key id '%s': option 'algorithm' is configured as '%s' which RFC 9864 has deprecated in the IANA registry as it does not identify the curve in use, it's recommended to configure it as '%s' instead"
	errFmtOIDCProviderSigAlgKeyIDMismatch                = "identity_providers: oidc: option '%s' must be '%s' or not configured when option '%s' is configured as '%s' but it's configured as '%s'"
	errFmtOIDCProviderInvalidValue                       = "identity_providers: oidc: option " +
		errFmtMustBeOneOf

	errFmtOIDCCORSInvalidOrigin                    = "identity_providers: oidc: cors: option 'allowed_origins' contains an invalid value '%s' as it has a %s: origins must only be scheme, hostname, and an optional port"
	errFmtOIDCCORSInvalidOriginHost                = "identity_providers: oidc: cors: option 'allowed_origins' contains an invalid value '%s' as it has an invalid host: %v"
	errFmtOIDCCORSInvalidOriginWildcard            = "identity_providers: oidc: cors: option 'allowed_origins' contains the wildcard origin '*' with more than one origin but the wildcard origin must be defined by itself"
	errFmtOIDCCORSInvalidOriginWildcardWithClients = "identity_providers: oidc: cors: option 'allowed_origins' contains the wildcard origin '*' cannot be specified with option 'allowed_origins_from_client_redirect_uris' enabled"
	errFmtOIDCCORSAuthorizationEndpoint            = "identity_providers: oidc: cors: option 'endpoints' contains the value 'authorization' which is ignored as Cross-Origin Resource Sharing must not be supported by the Authorization Endpoint as per RFC9700 Section 2.6"
	errFmtOIDCCORSInvalidEndpoint                  = "identity_providers: oidc: cors: option 'endpoints' contains an invalid value '%s': must be one of %s"

	errFmtOIDCPolicyInvalidName          = "identity_providers: oidc: authorization_policies: authorization policies must have a name but one with a blank name exists"
	errFmtOIDCPolicyInvalidNameStandard  = "identity_providers: oidc: authorization_policies: policy '%s': option '%s' must not be one of %s but it's configured as '%s'"
	errFmtOIDCPolicyMissingOption        = "identity_providers: oidc: authorization_policies: policy '%s': option '%s' is required"
	errFmtOIDCPolicyRuleMissingOption    = "identity_providers: oidc: authorization_policies: policy '%s': rules: rule #%d: option 'subject' or 'networks' is required"
	errFmtOIDCPolicyRuleInvalidSubject   = "identity_providers: oidc: authorization_policies: policy '%s': rules: rule #%d: option 'subject' with value '%s' is invalid: must start with 'user:' or 'group:'"
	errFmtOIDCPolicyInvalidDefaultPolicy = "identity_providers: oidc: authorization_policies: policy '%s': option 'default_policy' must be one of %s but it's configured as '%s'"
	errFmtOIDCPolicyRuleInvalidPolicy    = "identity_providers: oidc: authorization_policies: policy '%s': rules: rule #%d: option 'policy' must be one of %s but it's configured as '%s'"

	errFmtOIDCClientsDuplicateID     = "identity_providers: oidc: clients: option 'id' must be unique for every client but one or more clients share the following 'id' values %s"
	errFmtOIDCClientsDefaultScopes   = "identity_providers: oidc: clients: option 'scopes' should only have the values a client requires but it's not configured for one or more clients so they're permitted the default values %s, these clients have the following 'id' values %s"
	errFmtOIDCClientsWithEmptyID     = "identity_providers: oidc: clients: option 'id' is required but was absent on the clients in positions %s"
	errFmtOIDCClientSigAlgDeprecated = "identity_providers: oidc: clients: client '%s': option '%s' is configured as '%s' which RFC 9864 has deprecated in the IANA registry as it does not identify the curve in use, it's recommended to configure it as '%s' instead"
	errFmtOIDCClientsDeprecated      = "identity_providers: oidc: clients: warnings for clients above indicate deprecated functionality and it's strongly suggested these issues are checked and fixed if they're legitimate issues or reported if they are not as in a future version these warnings will become errors"

	errFmtMustOnlyHaveValues                  = "'%s' must only have the values %s "
	errFmtMustBeConfiguredAs                  = "'%s' must be configured as %s "
	errFmtOIDCClientOption                    = "identity_providers: oidc: clients: client '%s': option "
	errFmtOIDCWhenScope                       = "when configured with scope '%s'"
	errFmtOIDCClientInvalidSecretIs           = errFmtOIDCClientOption + "'client_secret' is "
	errFmtOIDCClientInvalidSecret             = errFmtOIDCClientInvalidSecretIs + "required"
	errFmtOIDCClientInvalidSecretPlainText    = errFmtOIDCClientInvalidSecretIs + "plaintext but for clients not using any endpoint authentication method 'client_secret_jwt' it should be a hashed value as plaintext values are deprecated with the exception of 'client_secret_jwt' and will be removed in the near future"
	errFmtOIDCClientInvalidSecretNotPlainText = errFmtOIDCClientOption + "'client_secret' must be plaintext with option '%s' with a value of '%s'"

	errFmtOIDCClientPublicInvalidSecret = errFmtOIDCClientInvalidSecretIs +
		"required to be empty when option 'public' is true"
	errFmtOIDCClientPublicInvalidSecretClientAuthMethod = errFmtOIDCClientInvalidSecretIs +
		"required to be empty when option '%s' is configured as '%s'"
	errFmtOIDCClientMTLSOptionRequiresEnabled = errFmtOIDCClientOption + "'%s' can't be used when the 'identity_providers: oidc: mtls: enabled' option is disabled"
	errFmtOIDCClientMTLSSubjectCount          = errFmtOIDCClientOption + "'%s' requires exactly one of the options 'tls_client_auth_subject_dn', 'tls_client_auth_san_dns', 'tls_client_auth_san_uri', 'tls_client_auth_san_ip', or 'tls_client_auth_san_email' to be configured but %d are configured"
	errFmtOIDCClientMTLSSubjectDN             = errFmtOIDCClientOption + "'tls_client_auth_subject_dn' must be a valid RFC 4514 distinguished name which contains no empty value and only supported attribute types but it's configured as '%s'"
	errFmtOIDCClientMTLSSubjectIP             = errFmtOIDCClientOption + "'tls_client_auth_san_ip' must be a valid IP address but it's configured as '%s'"
	errFmtOIDCClientMTLSSubjectURI            = errFmtOIDCClientOption + "'tls_client_auth_san_uri' must be an absolute URI but it's configured as '%s'"
	errFmtOIDCClientMTLSSelfSignedNoKeys      = errFmtOIDCClientOption + "'jwks' or 'jwks_uri' must be configured when an endpoint authentication method is configured as '" + oidc.ClientAuthMethodSelfSignedTLSClientAuth + "'"
	errFmtOIDCClientMTLSSelfSignedNoCerts     = errFmtOIDCClientOption + "'jwks' must contain at least one key with a 'certificate_chain' when an endpoint authentication method is configured as '" + oidc.ClientAuthMethodSelfSignedTLSClientAuth + "'"
	errFmtOIDCClientMTLSResponseTypesToken    = errFmtOIDCClientOption + "'response_types' must not have the values %s when either the 'identity_providers: oidc: mtls: enforced' option or the client option 'tls_client_certificate_bound_access_tokens' is enabled as access tokens issued by the authorization endpoint can't be bound to a client certificate"
	errFmtOIDCClientMTLSUnavailable           = errFmtOIDCClientOption + "'%s' is configured as '" + oidc.ClientAuthMethodTLSClientAuth + "' which is unavailable as the option 'identity_providers: oidc: mtls: trust_anchors' is not configured and the server TLS listener is not configured to verify client certificates"
	errFmtOIDCClientDPoPOptionRequiresEnabled = errFmtOIDCClientOption + "'%s' can't be enabled when the 'identity_providers: oidc: dpop: enabled' option is disabled"
	errFmtOIDCClientDPoPResponseTypesToken    = errFmtOIDCClientOption + "'response_types' must not have the values %s when either the 'identity_providers: oidc: dpop: enforced' option or the client option 'dpop_bound_access_tokens' is enabled as access tokens issued by the authorization endpoint can't be bound to a DPoP key"
	errFmtOIDCClientScopeKeyBindingDisabled   = errFmtOIDCClientOption + "'scopes' has the value 'bound_key' which is ineffective when the 'identity_providers: oidc: dpop: key_binding' option is disabled"

	errFmtOIDCClientIDTooLong           = errFmtOIDCClientOption + "'id' must not be more than 100 characters but it has %d characters"
	errFmtOIDCClientIDInvalidCharacters = errFmtOIDCClientOption + "'id' must only contain RFC3986 unreserved characters"

	errFmtOIDCClientRedirectURIHas          = errFmtOIDCClientOption + "'redirect_uris' has "
	errFmtOIDCClientRedirectURICantBeParsed = errFmtOIDCClientRedirectURIHas +
		"an invalid value: redirect uri '%s' could not be parsed: %v"
	errFmtOIDCClientRedirectURIPublic = errFmtOIDCClientRedirectURIHas +
		"the redirect uri '%s' when option 'public' is false but this is invalid as this uri is not valid " +
		"for the openid connect confidential client type"
	errFmtOIDCClientRedirectURIAbsolute = errFmtOIDCClientRedirectURIHas +
		"an invalid value: redirect uri '%s' must have a scheme but it's absent"
	errFmtOIDCClientRedirectURILoopbackNotNative = errFmtOIDCClientRedirectURIHas +
		"the redirect uri '%s' which uses the 'http' scheme with a loopback address or a 'localhost' name but this is " +
		"only permitted when option 'application_type' is 'native' but it's configured as '%s', the 'https' scheme " +
		"should be used instead"
	errFmtOIDCClientRedirectURIAuthorizationResponseParameter = errFmtOIDCClientRedirectURIHas +
		"an invalid value: redirect uri '%s' must not include the authorization response parameter '%s' in the query"
	errFmtOIDCClientRedirectURIInsecure = errFmtOIDCClientRedirectURIHas +
		"the redirect uri '%s' which uses the 'http' scheme with a host which is not a loopback address or a " +
		"'localhost' name, authorization requests using this redirect uri will be rejected and the 'https' scheme " +
		"should be used instead"

	errFmtOIDCClientRedirectURINativeLoopback = errFmtOIDCClientRedirectURIHas +
		"the redirect uri '%s' which uses the 'http' scheme with the host '%s' but it should use the loopback ip " +
		"address '127.0.0.1' or '[::1]' when option 'application_type' is 'native' as the name may not resolve to " +
		"the loopback interface the application listens on"
	errFmtOIDCClientRedirectURINativePrivateUseScheme = errFmtOIDCClientRedirectURIHas +
		"the redirect uri '%s' which uses the private-use uri scheme '%s' but it should be a domain name under the " +
		"control of the application expressed in reverse order such as 'com.example.app' when option " +
		"'application_type' is 'native' so that it does not collide with the scheme of another application"
	errFmtOIDCClientRedirectURIWebPrivateUseScheme = errFmtOIDCClientRedirectURIHas +
		"the redirect uri '%s' which uses the private-use uri scheme '%s' but only native applications receive " +
		"authorization responses this way so option 'application_type' should be configured as 'native'"

	errFmtOIDCClientPostLogoutRedirectURIHas          = errFmtOIDCClientOption + "'post_logout_redirect_uris' has "
	errFmtOIDCClientPostLogoutRedirectURICantBeParsed = errFmtOIDCClientPostLogoutRedirectURIHas +
		"an invalid value: post logout redirect uri '%s' could not be parsed: %v"
	errFmtOIDCClientPostLogoutRedirectURIAbsolute = errFmtOIDCClientPostLogoutRedirectURIHas +
		"an invalid value: post logout redirect uri '%s' must have a scheme but it's absent"
	errFmtOIDCClientPostLogoutRedirectURIFragment = errFmtOIDCClientPostLogoutRedirectURIHas +
		"an invalid value: post logout redirect uri '%s' must not have a fragment component"
	errFmtOIDCClientPostLogoutRedirectURILogoutResponseParameter = errFmtOIDCClientPostLogoutRedirectURIHas +
		"an invalid value: post logout redirect uri '%s' must not include the logout response parameter '%s' in the query"
	errFmtOIDCClientPostLogoutRedirectURIScheme = errFmtOIDCClientPostLogoutRedirectURIHas +
		"an invalid value: post logout redirect uri '%s' must not use the '%s' scheme"
	errFmtOIDCClientPostLogoutRedirectURIPublicHTTP = errFmtOIDCClientPostLogoutRedirectURIHas +
		"an invalid value: post logout redirect uri '%s' must not use the 'http' scheme when option 'public' is true " +
		"as this scheme is only permitted for the openid connect confidential client type"

	errFmtOIDCClientBackChannelLogoutURIHas          = errFmtOIDCClientOption + "'backchannel_logout_uri' has "
	errFmtOIDCClientBackChannelLogoutSessionRequired = errFmtOIDCClientOption + "'backchannel_logout_session_required' has no effect without option 'backchannel_logout_uri'"
	errFmtOIDCClientBackChannelLogoutURICantBeParsed = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' could not be parsed: %v"
	errFmtOIDCClientBackChannelLogoutURIAbsolute = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' must have a scheme but it's absent"
	errFmtOIDCClientBackChannelLogoutURIFragment = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' must not have a fragment component"
	errFmtOIDCClientBackChannelLogoutURIScheme = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' must use the 'https' or 'http' scheme but it uses the '%s' scheme"
	errFmtOIDCClientBackChannelLogoutURIPublicHTTP = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' must not use the 'http' scheme when option 'public' is true " +
		"as this scheme is only permitted for the openid connect confidential client type"
	errFmtOIDCClientBackChannelLogoutURIHost = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' must have a host but it's absent"
	errFmtOIDCClientBackChannelLogoutURIQuery = errFmtOIDCClientBackChannelLogoutURIHas +
		"an invalid value: backchannel logout uri '%s' must have an 'application/x-www-form-urlencoded' formatted query component: %v"
	errFmtOIDCClientBackChannelLogoutURISpecialUseAddress = errFmtOIDCClientOption + "'backchannel_logout_uri' with value '%s' uses the special-use address '%s' " +
		"which the special-use address guard refuses unless option 'identity_providers.oidc.special_use_address_guard.allowed_networks' permits it"

	errFmtOIDCFrontChannelLogoutCSPTemplateWarn       = "identity_providers: oidc: clients: at least one client has the 'frontchannel_logout_uri' option configured but the 'server: headers: csp_template' option does not contain the placeholder '%s' so the browser will block the front-channel logout iframes, the 'frame-src' directive should be configured as 'frame-src %s'"
	errFmtOIDCClientFrontChannelLogoutURIHas          = errFmtOIDCClientOption + "'frontchannel_logout_uri' has "
	errFmtOIDCClientFrontChannelLogoutURICantBeParsed = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' could not be parsed: %v"
	errFmtOIDCClientFrontChannelLogoutURIAbsolute = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must have a scheme but it's absent"
	errFmtOIDCClientFrontChannelLogoutURIFragment = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must not have a fragment component"
	errFmtOIDCClientFrontChannelLogoutURIScheme = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must use the 'https' scheme but it uses the '%s' scheme"
	errFmtOIDCClientFrontChannelLogoutURIHost = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must have a host but it's absent"
	errFmtOIDCClientFrontChannelLogoutURIIPAddress = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must have a domain name host but it has the IP address '%s' which a Content Security Policy 'frame-src' directive can't allow"
	errFmtOIDCClientFrontChannelLogoutURIUserInfo = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must not have a username or password"
	errFmtOIDCClientFrontChannelLogoutURIHostInvalid = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must have a valid domain name host but '%s' is not valid: %v"
	errFmtOIDCClientFrontChannelLogoutURIQuery = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must have an 'application/x-www-form-urlencoded' formatted query component: %v"
	errFmtOIDCClientFrontChannelLogoutURIReservedParameters = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must not have an 'iss' or 'sid' query parameter"
	errFmtOIDCClientFrontChannelLogoutURIOrigin = errFmtOIDCClientFrontChannelLogoutURIHas +
		"an invalid value: frontchannel logout uri '%s' must have the same scheme, host, and port as one of the 'redirect_uris'"

	errFmtOIDCClientRequestURIHas          = errFmtOIDCClientOption + "'request_uris' has "
	errFmtOIDCClientRequestURICantBeParsed = errFmtOIDCClientRequestURIHas +
		"an invalid value: request uri '%s' could not be parsed: %v"
	errFmtOIDCClientRequestURINotAbsolute = errFmtOIDCClientRequestURIHas +
		"an invalid value: request uri '%s' must have a scheme but it's absent"
	errFmtOIDCClientRequestURIInvalidScheme = errFmtOIDCClientRequestURIHas +
		"an invalid scheme: scheme must be 'https' but request uri '%s' has a '%s' scheme"

	errFmtOIDCClientResourceHas          = errFmtOIDCClientOption + "'resource' has "
	errFmtOIDCClientResourceCantBeParsed = errFmtOIDCClientResourceHas +
		"an invalid value: resource '%s' could not be parsed: %v"
	errFmtOIDCClientResourceNotAbsolute = errFmtOIDCClientResourceHas +
		"an invalid value: resource '%s' must be an absolute uri with a scheme but it's absent"
	errFmtOIDCClientImplicitWildcard = errFmtOIDCClientOption +
		"'%s' must not contain wildcard values when option '%s' is 'implicit' and option '%s' is 'wildcard' as the values are granted literally but it has the wildcard values %s"
	errFmtOIDCClientResourceFragment = errFmtOIDCClientResourceHas +
		"an invalid value: resource '%s' must not include a fragment"

	errFmtOIDCClientInvalidConsentMode = "identity_providers: oidc: clients: client '%s': consent: option 'mode' must be one of " +
		"%s but it's configured as '%s'"
	errFmtOIDCClientInvalidEntries = errFmtOIDCClientOption + errFmtMustOnlyHaveValues +
		"but the values %s are present"
	errFmtOIDCClientTokenExchangeWithoutGrantType = errFmtOIDCClientOption + "'%s' can only be configured when the " +
		"'grant_types' option contains '" + oidc.GrantTypeTokenExchange + "'"
	errFmtOIDCClientTokenExchangeTokenTypeNotEnabled = errFmtOIDCClientOption + "'%s' must only contain token types " +
		"enabled by 'token_exchange: token_types' but it has %s"
	errFmtOIDCClientTokenExchangeActorTxnToken = errFmtOIDCClientOption + "'%s' must not contain the '%s' value as " +
		"Transaction Tokens are not accepted as an 'actor_token'"
	errFmtOIDCClientTokenExchangeIDJAGNotExchangeable = errFmtOIDCClientOption + "'%s' must not contain the '%s' value as " +
		"Identity Assertion JWT Authorization Grants cannot be exchanged"
	errFmtOIDCClientTokenExchangeSubjectTxnTokenWithoutReplacement = errFmtOIDCClientOption + "'%s' can only contain the " +
		"'%s' value when the '%s' option is enabled"
	errFmtOIDCClientTokenExchangeReplacementNotEnabled = errFmtOIDCClientOption + "'%s' can only be enabled when the " +
		"'token_exchange: transaction_tokens: replacement: enabled' option is enabled"
	errFmtOIDCClientTokenExchangeTxnTokenAudience = errFmtOIDCClientOption + "'audience' must include the " +
		"'transaction_tokens: trust_domain' value '%s' when the '%s' option contains '%s'"
	errFmtOIDCClientTokenExchangeSubjectTypesDefaultEmpty = errFmtOIDCClientOption + "'%s' must be configured explicitly " +
		"when 'token_exchange: token_types' does not include any of the default subject token types %s"
	errFmtOIDCClientTokenExchangeReplacementTwoFactor = errFmtOIDCClientOption + "'%s' is enabled but the " +
		"'authorization_policy' '%s' requires '" + policyTwoFactor + "' by default and replaced Transaction Tokens carry " +
		"no authentication methods references, so replacement requests will be rejected wherever the policy requires '" +
		policyTwoFactor + "'"
	errFmtOIDCClientTokenExchangeUnknownClient = errFmtOIDCClientOption + "'%s' must only reference registered " +
		"clients but the client '%s' does not exist"
	errFmtOIDCClientTokenExchangeDuplicateClient = errFmtOIDCClientOption + "'%s' must only reference each client " +
		"once but the client '%s' is referenced multiple times"
	errFmtOIDCClientTokenExchangeClientWithoutGrantType = errFmtOIDCClientOption + "'%s' must only reference clients " +
		"which have the '" + oidc.GrantTypeTokenExchange + "' value in their 'grant_types' option but the client " +
		"'%s' does not"
	errFmtOIDCClientTokenExchangeClientNotInAudience = errFmtOIDCClientOption + "'%s' must only reference clients " +
		"which can be granted by the 'audience' or 'resource' options but the client '%s' can not"
	errFmtOIDCClientTokenExchangeMayActWithAllActorTokens = errFmtOIDCClientOption + "'%s' can only be enabled when the " +
		"'%s' option is configured, as an empty value permits every supported token type to be presented as an " +
		"'actor_token' with the RFC8693 Section 4.4 'may_act' check disabled"
	errFmtOIDCClientTokenExchangeRefreshTokenNotAllowed = errFmtOIDCClientOption + "'%s' can only contain the '%s' " +
		"value when the '%s' option is enabled"
	errFmtOIDCClientTokenExchangeRefreshTokenWithoutGrantType = errFmtOIDCClientOption + "'%s' can only contain the " +
		"'%s' value when the 'grant_types' option contains '" + oidc.GrantTypeRefreshToken + "'"
	errFmtOIDCClientTokenExchangeOptionNoEffect = errFmtOIDCClientOption + "'%s' has no effect when option '%s' is " +
		"not enabled"
	errFmtOIDCClientTokenExchangeMayActEmpty = errFmtOIDCClientOption + "'%s' must have at least one of the " +
		"'client_id' or 'subject' options configured"
	errFmtOIDCClientTokenExchangeReplacementConsentMode = errFmtOIDCClientOption + "'%s' can only be enabled when the " +
		"'consent_mode' option is '%s' or '%s' but it's '%s'"
	errFmtOIDCClientTokenExchangeTokenTypeRequiresOther = errFmtOIDCClientOption + "'%s' can only contain the '%s' " +
		"value when the '%s' option contains %s"
	errFmtOIDCProviderTokenExchangeMaxActorChainDepth = "identity_providers: oidc: token_exchange: option " +
		"'max_actor_chain_depth' must be greater than or equal to 1 but it's configured as '%d'"
	errFmtOIDCProviderTokenExchangeInvalidTokenType = "identity_providers: oidc: token_exchange: option " +
		"'token_types' must only contain the values %s but it has the value '%s'"
	errFmtOIDCProviderTokenExchangeDuplicateTokenTypes = "identity_providers: oidc: token_exchange: option " +
		"'token_types' must have unique values but the values %s are duplicated"
	errFmtOIDCProviderTokenExchangeDefaultNotConfigured = "identity_providers: oidc: token_exchange: option " +
		"'default_requested_token_type' must be one of the configured 'token_types' %s but it's configured as '%s'"
	errFmtOIDCProviderTokenExchangeDefaultInvalid = "identity_providers: oidc: token_exchange: option " +
		"'default_requested_token_type' must not be '%s'"
	errFmtOIDCProviderTokenExchangeTxnTokensWithoutType = "identity_providers: oidc: token_exchange: option " +
		"'transaction_tokens' must not be configured when 'token_types' does not include '" + oidc.TokenTypeTxnToken + "'"
	errFmtOIDCProviderTokenExchangeTxnTokensTrustDomain = "identity_providers: oidc: token_exchange: option " +
		"'transaction_tokens: trust_domain' is required when 'token_types' includes '" + oidc.TokenTypeTxnToken + "'"
	errFmtOIDCProviderTokenExchangeIDJAGWithoutServers = "identity_providers: oidc: token_exchange: option " +
		"'token_types' includes '" + oidc.TokenTypeIDJAG + "' which requires the 'identity_assertion_authorization_grant' option 'resource_authorization_servers' to be configured"
	errFmtOIDCIDJAGServersWithoutTokenType = "identity_providers: oidc: identity_assertion_authorization_grant: option " +
		"'resource_authorization_servers' must not be configured when the 'token_exchange' option 'token_types' does not include '" + oidc.TokenTypeIDJAG + "'"
	errFmtOIDCProviderTokenExchangeTxnTokensLifespan = "identity_providers: oidc: token_exchange: option " +
		"'transaction_tokens: lifespan' must be a positive duration but it's configured as '%s'"
	errFmtOIDCProviderTokenExchangeTxnTokensChainLength = "identity_providers: oidc: token_exchange: option " +
		"'transaction_tokens: replacement: max_chain_length' must be greater than or equal to 1 but it's configured as '%d'"
	errFmtOIDCProviderTokenExchangeTxnTokensSigningAlg = "identity_providers: oidc: token_exchange: option " +
		"'transaction_tokens: signing_algorithm' must be one of the algorithms of the configured 'jwks' %s but it's configured as '%s'"
	errFmtOIDCIDJAGOption                                  = "identity_providers: oidc: identity_assertion_authorization_grant: option "
	errFmtOIDCIDJAGLifespanInvalid                         = errFmtOIDCIDJAGOption + "'lifespan' must be greater than 0 but it's configured as '%s'"
	errFmtOIDCIDJAGLifespanLong                            = errFmtOIDCIDJAGOption + "'lifespan' is configured as '%s' which is longer than the recommended maximum of '1h' for a grant"
	errFmtOIDCIDJAGAccessTokenAllowanceInvalid             = errFmtOIDCIDJAGOption + "'access_token_allowance' must be greater than or equal to 0 but it's configured as '%s'"
	errFmtOIDCIDJAGRASOption                               = "identity_providers: oidc: identity_assertion_authorization_grant: resource_authorization_servers: server #%d: option "
	errFmtOIDCIDJAGRASIssuerMissing                        = errFmtOIDCIDJAGRASOption + "'issuer' is required"
	errFmtOIDCIDJAGRASIssuerNotAbsoluteHTTPS               = errFmtOIDCIDJAGRASOption + "'issuer' must be an absolute URL with the 'https' scheme but it's configured as '%s'"
	errFmtOIDCIDJAGRASIssuerDuplicate                      = errFmtOIDCIDJAGRASOption + "'issuer' must be unique but the value '%s' is configured multiple times"
	errFmtOIDCIDJAGRASIssuerAutheliaIssuer                 = errFmtOIDCIDJAGRASOption + "'%s' must not be the same as the issuer of this provider but the value '%s' is"
	errFmtOIDCIDJAGRASAliasDuplicate                       = errFmtOIDCIDJAGRASOption + "'aliases' must be unique across the 'issuer' and 'aliases' options of all servers but the value '%s' is configured multiple times"
	errFmtOIDCIDJAGRASAliasEmpty                           = errFmtOIDCIDJAGRASOption + "'aliases' must not contain empty values"
	errFmtOIDCIDJAGRASSigningAlgInvalid                    = errFmtOIDCIDJAGRASOption + "'signing_algorithm' must be one of %s but it's configured as '%s'"
	errFmtOIDCIDJAGRASMaxAgeInvalid                        = errFmtOIDCIDJAGRASOption + "'max_age' must be greater than or equal to 0 but it's configured as '%s'"
	errFmtOIDCIDJAGRASSubjectClientIDMissing               = errFmtOIDCIDJAGRASOption + "'subject_client_id' is required"
	errFmtOIDCIDJAGRASSubjectClientIDUnknown               = errFmtOIDCIDJAGRASOption + "'subject_client_id' must reference a registered client but the client '%s' does not exist"
	errFmtOIDCIDJAGRASClaimsPolicyUnknown                  = errFmtOIDCIDJAGRASOption + "'claims_policy' must reference a configured claims policy but the claims policy '%s' does not exist"
	errFmtOIDCIDJAGTrustedIssuerOption                     = "identity_providers: oidc: identity_assertion_authorization_grant: trusted_issuers: issuer #%d: option "
	errFmtOIDCIDJAGTrustedIssuerIssuerMissing              = errFmtOIDCIDJAGTrustedIssuerOption + "'issuer' is required"
	errFmtOIDCIDJAGTrustedIssuerIssuerDuplicate            = errFmtOIDCIDJAGTrustedIssuerOption + "'issuer' must be unique but the value '%s' is configured multiple times"
	errFmtOIDCIDJAGTrustedIssuerIssuerAutheliaIssuer       = errFmtOIDCIDJAGTrustedIssuerOption + "'issuer' must not be the same as the issuer of this provider but the value '%s' is"
	errFmtOIDCIDJAGTrustedIssuerIssuerTooLong              = errFmtOIDCIDJAGTrustedIssuerOption + "'issuer' must not be longer than %d characters but it is %d characters long"
	errFmtOIDCIDJAGTrustedIssuerKeysBoth                   = errFmtOIDCIDJAGTrustedIssuerOption + "'jwks' and 'jwks_uri' are mutually exclusive but both are configured"
	errFmtOIDCIDJAGTrustedIssuerKeysNeither                = errFmtOIDCIDJAGTrustedIssuerOption + "one of 'jwks' or 'jwks_uri' is required"
	errFmtOIDCIDJAGTrustedIssuerKeysURIHost                = errFmtOIDCIDJAGTrustedIssuerOption + "'jwks_uri' must have a host"
	errFmtJWKSKeyIDDuplicate                               = "key #%d: option 'key_id' must be unique but the value '%s' is configured multiple times"
	errFmtOIDCIDJAGTrustedIssuerKeysURIScheme              = errFmtOIDCIDJAGTrustedIssuerOption + "'jwks_uri' must have the 'https' scheme but the scheme is '%s'"
	errFmtOIDCIDJAGTrustedIssuerSigningAlgsInvalid         = errFmtOIDCIDJAGTrustedIssuerOption + "'signing_algorithms' must only contain %s but it contains '%s'"
	errFmtOIDCIDJAGTrustedIssuerClientsEmpty               = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' must contain at least one client"
	errFmtOIDCIDJAGTrustedIssuerClientsUnknown             = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' must only reference registered clients but the client '%s' does not exist"
	errFmtOIDCIDJAGTrustedIssuerClientsPublic              = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' must only reference confidential clients but the client '%s' is public"
	errFmtOIDCIDJAGTrustedIssuerClientsAuthMethodNone      = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' must only reference clients which authenticate at the token endpoint but the client '%s' has a 'token_endpoint_auth_method' of 'none'"
	errFmtOIDCIDJAGTrustedIssuerClientsGrantType           = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' must only reference clients which have the 'grant_types' option containing '" + oidc.GrantTypeJWTBearer + "' or '" + oidc.GrantTypeJWTDPoP + "' but the client '%s' does not"
	errFmtOIDCIDJAGTrustedIssuerClientsConsentMode         = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' must only reference clients which have a 'consent_mode' of 'implicit' or 'pre-configured' but the client '%s' has a 'consent_mode' of '%s'"
	errFmtOIDCIDJAGTrustedIssuerClientsPolicyUnsatisfiable = errFmtOIDCIDJAGTrustedIssuerOption + "'clients' references the client '%s' which has an 'authorization_policy' of '%s' that never permits one factor authentication but 'authentication_methods_references' is not configured, so grants from this issuer will always be rejected for this client"
	errFmtOIDCIDJAGTrustedIssuerResourceInvalid            = errFmtOIDCIDJAGTrustedIssuerOption + "'resources' must only contain absolute URIs but the value '%s' is not"
	errFmtOIDCIDJAGTrustedIssuerUsernameClaimMissing       = errFmtOIDCIDJAGTrustedIssuerOption + "'username_claim' is required"
	errFmtOIDCIDJAGTrustedIssuerAMRInvalid                 = errFmtOIDCIDJAGTrustedIssuerOption + "'authentication_methods_references' is not a valid expression: %w"
	errFmtOIDCClientIDJAGGrantTypeNotTrusted               = errFmtOIDCClientOption + "'" + attrOIDCGrantTypes + "' contains '%s' which requires the client to be listed in the 'clients' option of at least one trusted issuer"
	errFmtOIDCClientIDJAGGrantTypeDPoPDisabled             = errFmtOIDCClientOption + "'" + attrOIDCGrantTypes + "' contains '" + oidc.GrantTypeJWTDPoP + "' which requires the 'dpop' option 'enabled' to be true"
	errFmtOIDCClientIDJAGWithoutGrantType                  = errFmtOIDCClientOption + "'%s' can only be configured when the " +
		"'grant_types' option contains '" + oidc.GrantTypeTokenExchange + "'"
	errFmtOIDCClientIDJAGWithoutTokenType = errFmtOIDCClientOption + "'%s' can only be configured when the " +
		"'request_token_types_supported' option contains '" + oidc.TokenTypeIDJAG + "'"
	errFmtOIDCClientIDJAGTokenTypeWithoutRelationships = errFmtOIDCClientOption + "'request_token_types_supported' " +
		"contains '" + oidc.TokenTypeIDJAG + "' which requires at least one '%s' entry"
	errFmtOIDCClientIDJAGTokenTypeWithoutSubjectTokenType = errFmtOIDCClientOption + "'subject_token_types_supported' " +
		"must contain '" + oidc.TokenTypeIDToken + "' or '" + oidc.TokenTypeRefreshToken + "' when the " +
		"'request_token_types_supported' option contains '" + oidc.TokenTypeIDJAG + "'"
	errFmtOIDCClientIDJAGRelationshipOption          = errFmtOIDCClientOption + "'%s': relationship #%d: option "
	errFmtOIDCClientIDJAGRelationshipIssuerMissing   = errFmtOIDCClientIDJAGRelationshipOption + "'issuer' is required"
	errFmtOIDCClientIDJAGRelationshipIssuerUnknown   = errFmtOIDCClientIDJAGRelationshipOption + "'issuer' must reference a configured resource authorization server but '%s' does not match one"
	errFmtOIDCClientIDJAGRelationshipIssuerDuplicate = errFmtOIDCClientIDJAGRelationshipOption + "'issuer' must be unique but the value '%s' is configured multiple times"
	errFmtOIDCClientIDJAGRelationshipClientIDMissing = errFmtOIDCClientIDJAGRelationshipOption + "'client_id' is required"
	errFmtOIDCClientIDJAGRelationshipResourceInvalid = errFmtOIDCClientIDJAGRelationshipOption + "'resources' must only contain absolute URIs without a fragment but the value '%s' is not"
	errFmtOIDCClientUnknownScopeEntries              = errFmtOIDCClientOption + "'%s' only expects the values " +
		"%s but the unknown values %s are present and should generally only be used if a particular client requires a scope outside of our standard scopes"
	errFmtOIDCClientInvalidEntriesScope = errFmtOIDCClientOption + errFmtMustOnlyHaveValues +
		errFmtOIDCWhenScope + " but the values %s are present"
	errFmtOIDCClientEmptyEntriesScope = errFmtOIDCClientOption + errFmtMustOnlyHaveValues +
		errFmtOIDCWhenScope + " but it's not configured"
	errFmtOIDCClientOptionRequiredEitherScope       = errFmtOIDCClientOption + "'%s' or option '%s' must be configured " + errFmtOIDCWhenScope + " but both are absent"
	errFmtOIDCClientOptionMustScope                 = errFmtOIDCClientOption + errFmtMustBeConfiguredAs + errFmtOIDCWhenScope + " but it's configured as '%s'"
	errFmtOIDCClientOptionMustScopeClientType       = errFmtOIDCClientOption + errFmtMustBeConfiguredAs + errFmtOIDCWhenScope + " and the '%s' client type but it's configured as '%s'"
	errFmtOIDCClientInvalidEntriesClientCredentials = errFmtOIDCClientOption + "'scopes' has the values " +
		"%s however when utilizing the 'client_credentials' value for the 'grant_types' the values %s are not allowed"
	errFmtOIDCClientInvalidEntryDuplicates           = errFmtOIDCClientOption + "'%s' must have unique values but the values %s are duplicated"
	errFmtOIDCClientClientAssertionInsecureEmptyType = errFmtOIDCClientOption +
		"'%s' is enabled which permits client assertions that omit the JWT 'typ' header, this is insecure as explicit " +
		"typing guards an assertion against being confused with another JWT and should only be used when the client " +
		"cannot be configured to send the 'typ' header"
	errFmtOIDCClientRequestObjectInsecureEmptyType = errFmtOIDCClientOption +
		"'%s' is enabled which permits signed request objects that omit the JWT 'typ' header, this is insecure as " +
		"explicit typing guards a request object against being confused with another JWT and should only be used when " +
		"the client cannot be configured to send the 'typ' header"
	errFmtOIDCClientClientAssertionInsecureTypes = errFmtOIDCClientOption +
		"'%s' includes the type %s which is insecure as it does not distinguish a client assertion from another JWT, " +
		"the explicit type '%s' should be preferred and another type should only be permitted when the client cannot " +
		"be configured to send it"
	errFmtOIDCClientEmptyEntry = errFmtOIDCClientOption +
		"'%s' must not have empty values but an empty value was present at index %d"
	errFmtOIDCClientInvalidValue = errFmtOIDCClientOption +
		errFmtMustBeOneOf
	errFmtOIDCClientRSA15NotEnabled = errFmtOIDCClientOption +
		"'%s' is configured as '%s' but the 'enable_rsa1_5_key_management' option is not enabled"
	errFmtOIDCClientInvalidLifespan = errFmtOIDCClientOption +
		"'lifespan' must not be configured when no custom lifespans are configured but it's configured as '%s'"
	errFmtOIDCClientInvalidEndpointAuthMethod = errFmtOIDCClientOption +
		"'%s' must be one of %s when configured as the confidential client type unless it only includes implicit flow response types such as %s but it's configured as '%s'"
	errFmtOIDCClientInvalidEndpointAuthMethodPublic = errFmtOIDCClientOption +
		"'%s' must be 'none' when configured as the public client type but it's configured as '%s'"
	errFmtOIDCClientInvalidEndpointAuthSigAlg = errFmtOIDCClientOption +
		"'%s' must be one of %s when option '%s' is configured to '%s'"
	errFmtOIDCClientInvalidEndpointAuthSigAlgReg = errFmtOIDCClientOption +
		"'%s' must be one of the registered public key algorithm values %s when option '%s' is configured to '%s'"
	errFmtOIDCClientInvalidEndpointAuthSigAlgMissingPrivateKeyJWT = errFmtOIDCClientOption +
		"'%s' is required when option '%s' is configured to 'private_key_jwt'"
	errFmtOIDCClientInvalidPublicKeysPrivateKeyJWT = errFmtOIDCClientOption +
		"'jwks_uri' or 'jwks' is required with '%s' set to 'private_key_jwt'"
	errFmtOIDCClientSigAlgKeyIDMismatch = errFmtOIDCClientOption +
		"'%s' must be '%s' or not configured when option '%s' is configured as '%s' but it's configured as '%s'"
	errFmtOIDCClientInvalidPublicKeysPrivateKeyJWTNoSigKeys = errFmtOIDCClientOption +
		"'jwks' must contain at least one valid key with a 'use' of 'sig' when option '%s' is set to 'private_key_jwt'"
	errFmtOIDCClientAccessTokenJWTNoAudience = errFmtOIDCClientOption +
		"'audience' should be configured when option 'access_token_signed_response_alg' is configured to '%s' as " +
		"RFC9068 requires the 'aud' claim in a JWT Profile Access Token and it is otherwise absent, which will " +
		"cause a resource server to reject the token; the audience must also be requested, either by the client " +
		"via the 'audience' parameter or by configuring option 'requested_audience_mode' to 'implicit'"
	errFmtOIDCClientInvalidSectorIdentifierAbsolute = errFmtOIDCClientOption +
		"'sector_identifier_uri' with value '%s': should be an absolute URI"
	errFmtOIDCClientInvalidSectorIdentifierScheme = errFmtOIDCClientOption +
		"'sector_identifier_uri' with value '%s': must have the 'https' scheme but has the '%s' scheme"
	errFmtOIDCClientInvalidSectorIdentifier = errFmtOIDCClientOption +
		"'sector_identifier_uri' with value '%s': must not have a %s but it has a %s with the value '%s'"
	errFmtOIDCClientInvalidSectorIdentifierPassword = errFmtOIDCClientOption +
		"'sector_identifier_uri' with value '%s': must not have a password"
	errFmtOIDCClientInvalidSectorIdentifierRedirect = errFmtOIDCClientOption +
		"'sector_identifier_uri' with value '%s': must be a json document that contains all of the 'redirect_uris' for the client but had an error validating it: %w"
	errFmtOIDCClientRefreshTokenRotationPublic = errFmtOIDCClientOption +
		"'disable_refresh_token_rotation' has no effect when option 'public' is true as the refresh tokens of public " +
		"clients are always rotated so that the reuse of a refresh token can be detected"
	errFmtOIDCClientApplicationTypeNativeImplicit = errFmtOIDCClientOption +
		"'grant_types' must not include 'implicit' when option 'application_type' is 'native' as the implicit flow " +
		"can not be protected by PKCE but it's included and the response types are %s"
	errFmtOIDCClientInvalidLogoURIAbsolute = errFmtOIDCClientOption +
		"'logo_uri' with value '%s': should be an absolute URI"
	errFmtOIDCClientInvalidLogoURIScheme = errFmtOIDCClientOption +
		"'logo_uri' with value '%s': must have the 'https' scheme but has the '%s' scheme"
	errFmtOIDCClientInvalidLogoURIHost = errFmtOIDCClientOption +
		"'logo_uri' with value '%s': must have a host"
	errFmtOIDCClientInvalidLogoURI = errFmtOIDCClientOption +
		"'logo_uri' with value '%s': must not have a %s but it has a %s with the value '%s'"
	errFmtOIDCClientLogoURIHostCSP = errFmtOIDCClientOption +
		"'logo_uri' with value '%s': has the host '%s' which can't be allowed by the Content-Security-Policy of the consent page as it's an IP address or isn't a valid domain name, so the logo won't be displayed"
	errFmtOIDCClientLogoURINotImage = errFmtOIDCClientOption +
		"'logo_uri' with value '%s': failed to validate that the resource is an image as required by the OpenID Connect Dynamic Client Registration 1.0 specification: %w"
	errFmtOIDCClientInvalidGrantTypeMatch = errFmtOIDCClientOption +
		"'grant_types' should only have grant type values which are valid with the configured 'response_types' for the client but '%s' expects a response type %s such as %s but the response types are %s"
	errFmtOIDCClientResponseModesMissingDefault = errFmtOIDCClientOption +
		"'response_modes' does not include '%s' which is the default response mode for the configured response types %s so authorization requests using these response types which omit the 'response_mode' parameter will be rejected"
	errFmtOIDCClientInvalidResponseTypeGrantTypeMissing = errFmtOIDCClientOption +
		"'grant_types' must include %s when option 'response_types' includes '%s'"
	errFmtOIDCClientInvalidGrantTypeRefresh = errFmtOIDCClientOption +
		"'grant_types' should only have the 'refresh_token' value if the client is also configured with the 'offline_access' or 'online_access' scope"
	errFmtOIDCClientInvalidGrantTypePublic = errFmtOIDCClientOption + "'grant_types' " +
		"should only have the '%s' value if it is of the confidential client type but it's of the public client type"
	errFmtOIDCClientInvalidGrantTypeAuthMethodNone = errFmtOIDCClientOption + "'grant_types' " +
		"should only have the '%s' value if the client authenticates at the token endpoint but option 'token_endpoint_auth_method' is configured as 'none'"

	errFmtOIDCClientInvalidRefreshTokenOptionWithoutCodeResponseType = errFmtOIDCClientOption +
		"'%s' should only have the values %s if the client is also configured with a 'response_type' such as %s which respond with authorization codes"

	errFmtOIDCClientPublicKeysBothURIAndValuesConfigured = "identity_providers: oidc: clients: client '%s': option 'jwks_uri' must not be defined at the same time as option 'jwks'"
	errFmtOIDCClientPublicKeysURIInvalidScheme           = "identity_providers: oidc: clients: client '%s': option 'jwks_uri' must have the 'https' scheme but the scheme is '%s'"
	errFmtJWKSKeyProperties                              = "key #%d with key id '%s': option 'key' failed to get key properties: %w"
	errFmtJWKSKeyInvalidOptionOneOf                      = "key #%d with key id '%s': option '%s' must be one of %s but it's configured as '%s'"
	errFmtJWKSKeyInvalidOptionMissingOneOf               = "key #%d: option '%s' must be provided"
	errFmtJWKSKeyWithIDInvalidOptionMissingOneOf         = "key #%d with key id '%s': option '%s' must be provided"
	errFmtJWKSKeyKeyMalformed                            = "key #%d: option 'key' option 'key' must be a valid private key but the provided data is malformed as it's missing the public key bits"
	errFmtJWKSKeyRSAKeyGreaterThanMaximumBits            = "key #%d with key id '%s': option 'key' is an RSA %d bit public key but it must at maximum be a RSA %d bit public key"
	errFmtJWKSKeyRSAKeyLessThan2048Bits                  = "key #%d with key id '%s': option 'key' is an RSA %d bit private key but it must at minimum be a RSA 2048 bit private key"
	errFmtJWKSKeyNotUsable                               = "key #%d with key id '%s': option 'key' is not usable: %w"
	errFmtJWKSKeyKeyNotRSAOrECDSA                        = "key #%d with key id '%s': option 'key' must be a RSA public key or ECDSA public key but it's type is %T"
	errFmtJWKSKeyNotSupported                            = "key #%d with key id '%s': option 'key' must be a RSA, ECDSA, Ed25519, or ML-DSA public key but it's type is %T"
	errFmtJWKSKeyEncKeyNotRSAOrECDSA                     = "key #%d with key id '%s': option 'key' must be a RSA public key or ECDSA public key when option 'use' is 'enc' but it's type is %T"
	errFmtJWKSKeyCertificateChainKeyMismatch             = "key #%d with key id '%s': option 'certificate_chain' does not appear to contain the public key for the public key provided by option 'key'"
	errFmtJWKSKeyCertificateChainInvalid                 = "key #%d with key id '%s': option 'certificate_chain' produced an error during validation of the chain: %w"
	errFmtOIDCClientPublicKeysROSAMissingAlgorithm       = errFmtOIDCClientOption + "'request_object_signing_alg' must be one of %s configured in the client option 'jwks'"
	errFmtOIDCClientRequireSignedRequestObjectAlgNone    = errFmtOIDCClientOption + "'request_object_signing_alg' must not be configured as 'none' when the %s option 'require_signed_request_object' is 'true' as an unsigned request object can never satisfy this requirement"
	errFmtOIDCClientEncryptionKeyMissing                 = errFmtOIDCClientOption + "'%s_encrypted_response_alg' is configured as '%s' but option 'jwks' does not contain a key with a 'use' of 'enc' and an 'algorithm' of '%s'"
	errFmtOIDCClientEncryptionKeyMissingKeyID            = errFmtOIDCClientOption + "'%s_encrypted_response_alg' is configured as '%s' but option 'jwks' does not contain a key with a 'use' of 'enc', an 'algorithm' of '%s', and a 'key_id' of '%s'"
	errFmtOIDCClientRequestObjectSigningAlgNoKeys        = errFmtOIDCClientOption + "'jwks_uri' or 'jwks' must be configured when 'request_object_signing_alg' is set to '%s'"
)

// WebAuthn Error constants.
const (
	errFmtWebAuthnConveyancePreference                   = "webauthn: %soption 'attestation_conveyance_preference' must be one of %s but it's configured as '%s'"
	errFmtWebAuthnSelectionCriteria                      = "webauthn: %sselection_criteria: option '%s' must be one of %s but it's configured as '%s'"
	errFmtWebAuthnPasskeyDiscoverability                 = "webauthn: %sselection_criteria: option 'discoverability' should generally be configured as '%s' or '%s' when passkey logins are enabled" //nolint:gosec
	errFmtWebAuthnFiltering                              = "webauthn: %sfiltering: option 'permitted_aaguids' and 'prohibited_aaguids' are mutually exclusive however both have values"
	errFmtWebAuthnRelyingPartyPrefix                     = "relying_parties: %s: "
	errFmtWebAuthnRelyingPartyOpaqueOriginEmpty          = "webauthn: %soption 'opaque_origins' item #%d is empty but it must have a value"
	errFmtWebAuthnRelyingPartyOpaqueOriginNotOpaque      = "webauthn: %soption 'opaque_origins' item #%d has value '%s' but it must be an opaque origin and this value belongs in the 'origins' option"
	errFmtWebAuthnRelyingPartyOpaqueOriginUnknown        = "webauthn: %soption 'opaque_origins' item #%d has value '%s' but it must be an opaque origin a client conveys i.e. one prefixed with %s"
	errFmtWebAuthnUnsolicitedOutputPolicy                = "webauthn: %soption 'extensions_unsolicited_output_policy' must be one of %s but it's configured as '%s'"
	errFmtWebAuthnBoolean                                = "webauthn: option '%s' is %t but it must be %t when '%s' is %t"
	errFmtWebAuthnMetadataString                         = "webauthn: metadata: option '%s' is '%s' but it must be %s"
	errFmtWebAuthnRelatedOriginsRelyingPartyIDEmpty      = "webauthn: relying_parties: a dictionary key is empty but each key must be a relying party id"
	errFmtWebAuthnRelatedOriginsRelyingPartyNotLowerCase = "webauthn: %sthe dictionary key is not lower case but it must be as it's the relying party id"
	errFmtWebAuthnRelatedOriginsRelyingPartyNotValid     = "webauthn: %sthe dictionary key is not a valid relying party id: %w"
	errFmtWebAuthnRelatedOriginsRelyingPartyNoOrigin     = "webauthn: %soption 'origins' must have an origin with the relying party id as its hostname when any origin is not the relying party id or a subdomain of it"
	errFmtWebAuthnRelatedOriginsRelyingPartyPublicSuffix = "webauthn: %sthe dictionary key is a public suffix but it must be a registrable domain when no origin has the relying party id as its hostname"
	errFmtWebAuthnRelatedOriginsOriginsEmpty             = "webauthn: %soption 'origins' is empty but it must have at least one value"
	errFmtWebAuthnRelatedOriginsOriginEmpty              = "webauthn: %soption 'origins' item #%d is empty"
	errFmtWebAuthnRelatedOriginsOriginNotValidOrigin     = "webauthn: %soption 'origins' item #%d with value '%s' is invalid as it must only have a scheme, host, and optional port"
	errFmtWebAuthnRelatedOriginsOriginNotRelatable       = "webauthn: %soption 'origins' item #%d with value '%s' is invalid as it must be an absolute URL with the %s scheme and a host"
	errFmtWebAuthnRelatedOriginsOriginDuplicate          = "webauthn: relying_parties: option 'origins' has value '%s' which can only be defined in one relying party but it's defined in %s"
	errFmtWebAuthnRelatedOriginsOriginDuplicateSelf      = "webauthn: %soption 'origins' has value '%s' defined more than once"
	errFmtWebAuthnRelatedOriginsOriginNotSessionCookie   = "webauthn: %soption 'origins' item #%d has value '%s' but this value is not a valid origin for any 'authelia_url' configured in the session cookies"
	errFmtWebAuthnRelatedOriginsLabels                   = "webauthn: %soption 'origins' is invalid: %s"
	errFmtWebAuthnRelatedOriginsLabelsOpaque             = "webauthn: %soption 'origins' is invalid when option 'opaque_origins' is configured: %s"
)

// Access Control error constants.
const (
	errFmtAccessControlDefaultPolicyValue = "access_control: option 'default_policy' must be one of %s but it's " +
		"configured as '%s'"
	errFmtAccessControlDefaultPolicyWithoutRules = "access_control: 'default_policy' option '%s' is invalid: when " +
		"no rules are specified it must be 'two_factor' or 'one_factor'"
	errFmtAccessControlWarnNoRulesDefaultPolicy = "access_control: no rules have been specified so the " +
		"'default_policy' of '%s' is going to be applied to all requests"
	errFmtAccessControlRuleDomainDeprecatedToken = "access_control: rule #%d: domain #%d: domain '%s' uses a " +
		"deprecated user or group wildcard which is translated into the regular expression '%s': it's strongly " +
		"recommended to use the 'domain_regex' option instead as these wildcards only match characters which are " +
		"valid in a hostname"

	errFmtAccessControlRuleNoDomains                    = "access_control: rule %s: option 'domain' or 'domain_regex' must be present but are both absent"
	errFmtAccessControlRuleNoPolicy                     = "access_control: rule %s: option 'policy' must be present but it's absent"
	errFmtAccessControlRuleInvalidPolicy                = "access_control: rule %s: option 'policy' must be one of %s but it's configured as '%s'"
	errAccessControlRuleBypassPolicyOptionBypassIs      = "access_control: rule %s: 'policy' option 'bypass' is "
	errAccessControlRuleBypassPolicyInvalidWithSubjects = errAccessControlRuleBypassPolicyOptionBypassIs +
		"not supported when 'subject' option is configured: see " +
		"https://www.authelia.com/c/acl#bypass"
	errAccessControlRuleBypassPolicyInvalidWithSubjectsWithGroupDomainRegex = errAccessControlRuleBypassPolicyOptionBypassIs +
		"not supported when 'domain_regex' option contains the user or group named matches. For more information see: " +
		"https://www.authelia.com/c/acl-match-concept-2"
	errAccessControlRuleBypassPolicyInvalidWithSubjectsWithResourcesRegex = errAccessControlRuleBypassPolicyOptionBypassIs +
		"not supported when 'resources' option contains the user or group named matches. For more information see: " +
		"https://www.authelia.com/c/acl-match-concept-2"
	errAccessControlRuleBypassPolicyInvalidWithSubjectsWithGroupDomain = errAccessControlRuleBypassPolicyOptionBypassIs +
		"not supported when 'domain' option contains the user or group tokens. For more information see: " +
		"https://www.authelia.com/c/acl-match-concept-2"
	errFmtAccessControlRuleNetworksInvalid = "access_control: rule %s: the network '%s' is not a " +
		"valid Group Name, IP, or CIDR notation"
	errFmtAccessControlRuleSubjectInvalid = "access_control: rule %s: 'subject' option '%s' is " +
		"invalid: must start with 'user:', 'group:', or 'oauth2:client:'"
	errFmtAccessControlRuleOAuth2ClientSubjectInvalid = "access_control: rule %s: option 'subject' with value '%s' is " +
		"invalid: the client id '%s' does not belong to a registered client"
	errFmtAccessControlRuleInvalidEntries              = "access_control: rule %s: option '%s' must only have the values %s but the values %s are present"
	errFmtAccessControlRuleInvalidDuplicates           = "access_control: rule %s: option '%s' must have unique values but the values %s are duplicated"
	errFmtAccessControlRuleQueryInvalid                = "access_control: rule %s: query: option 'operator' must be one of %s but it's configured as '%s'"
	errFmtAccessControlRuleQueryInvalidNoValue         = "access_control: rule %s: query: option '%s' is required but it's absent"
	errFmtAccessControlRuleQueryInvalidNoValueOperator = "access_control: rule %s: query: option '%s' must be present when the option 'operator' is '%s' but it's absent"
	errFmtAccessControlRuleQueryInvalidValue           = "access_control: rule %s: query: option '%s' must not be present when the option 'operator' is '%s' but it's present"
	errFmtAccessControlRuleQueryInvalidValueParse      = "access_control: rule %s: query: option '%s' is " +
		"invalid: %w"
	errFmtAccessControlRuleQueryInvalidValueType = "access_control: rule %s: query: option 'value' is " +
		"invalid: expected type was string but got %T"
)

// Theme Error constants.
const (
	errFmtThemeName = "option 'theme' must be one of %s but it's configured as '%s'"
)

// NTP Error constants.
const (
	errFmtNTPVersion       = "ntp: option 'version' must be either 3 or 4 but it's configured as '%d'"
	errFmtNTPAddressScheme = "ntp: option 'address' with value '%s' is invalid: %w"
)

// Session error constants.
const (
	errFmtSessionDomainLegacy         = "session: option 'domain' is deprecated in v4.38.0 and has been replaced by a multi-domain configuration: this has automatically been mapped for you but you will need to adjust your configuration to remove this message and receive the latest messages"
	errFmtSessionLegacyRedirectionURL = "session: option 'cookies' must be configured with the per cookie option 'default_redirection_url' but the global one is configured which is not supported"
	errFmtSessionOptionRequired       = "session: option '%s' is required"
	errFmtSessionLegacyAndWarning     = "session: option 'domain' and option 'cookies' can't be specified at the same time"
	errFmtSessionSameSite             = "session: option 'same_site' must be one of %s but it's configured as '%s'"
	errFmtSessionStorage              = "session: option 'storage' must be one of %s but it's configured as '%s'"
	errFmtSessionSecretRequired       = "session: option 'secret' is required when option 'storage' is configured as '%s'"
	errStrSessionSecretFallback       = "session: option 'secret' is not configured so the storage option 'encryption_key' has been used to derive the session encryption key instead: it's strongly recommended you explicitly configure this option"

	errFmtCacheMultipleProviders         = "cache: only one provider can be configured at a time but %s are configured"
	errFmtCacheOptionRequired            = "cache: %s: option '%s' is required"
	errFmtCacheRedisAddressNoHost        = "cache: %s: option '%s' must have a hostname but it's configured as '%s'"
	errFmtCacheRedisAddressNoPort        = "cache: %s: option '%s' must have a port but it's configured as '%s'"
	errFmtCacheRedisDatabase             = "cache: %s: option 'database' must be 0 or greater but it's configured as '%d'"
	errFmtCacheRedisSentinelMode         = "cache: redis_sentinel: option 'sentinel_mode' must be one of %s but it's configured as '%s'"
	errFmtCacheRedisSentinelModeRouting  = "cache: redis_sentinel: option '%s' requires option 'sentinel_mode' to be configured as 'cluster' but it's configured as '%s'"
	errFmtCacheRedisSentinelAddressEmpty = "cache: redis_sentinel: option 'addresses' index %d is invalid: the address is empty"
	errFmtCacheRedisClusterAddressEmpty  = "cache: redis_cluster: option 'addresses' index %d is invalid: the address is empty"
	errFmtCacheRedisTLSConfigInvalid     = "cache: %s: tls: %w"

	errFmtCacheRedisConnectionLifetimeJitter = "cache: %s: option 'connection_lifetime_jitter' must not be greater than option 'connection_lifetime' but they're configured as '%s' and '%s' respectively"

	errFmtSessionDomainMustBeRoot                        = "session: domain config %s: option 'domain' must be the domain you wish to protect not a wildcard domain but it's configured as '%s'"
	errFmtSessionDomainAnchorRemoteIPMask                = "session: domain config %s: option 'anchor_remote_ip' option '%s' must be between 1 and %d but it's configured as %d"
	errFmtSessionDomainClearSiteData                     = "session: domain config %s: option 'clear_site_data' must only have the values %s but the values %s are present"
	errFmtSessionDomainSameSite                          = "session: domain config %s: option 'same_site' must be one of %s but it's configured as '%s'"
	errFmtSessionDomainOptionRequired                    = "session: domain config %s: option '%s' is required"
	errFmtSessionDomainNamePrefix                        = "session: domain config %s: option 'name' must not start with '%s' as the cookie name prefixes are added automatically but it's configured as '%s'"
	errFmtSessionDomainHasPeriodPrefix                   = "session: domain config %s: option 'domain' has a prefix of '.' which is not supported or intended behavior: you can use this at your own risk but we recommend removing it"
	errFmtSessionDomainHasPort                           = "session: domain config %s: option 'domain' with value '%s' should probably have value '%s' as it appears to include a port which is not supported and will likely fail to start and is otherwise unsupported"
	errFmtSessionDomainDuplicate                         = "session: domain config %s: option 'domain' is a duplicate value for another configured session domain"
	errFmtSessionDomainDuplicateCookieScope              = "session: domain config %s: option 'domain' shares the same cookie domain scope as another configured session domain"
	errFmtSessionDomainURLNotAbsolute                    = "session: domain config %s: option '%s' is not absolute with a value of '%s'"
	errFmtSessionDomainURLInsecure                       = "session: domain config %s: option '%s' does not have a secure scheme with a value of '%s'"
	errFmtSessionDomainURLNotInCookieScope               = "session: domain config %s: option '%s' does not share a cookie scope with domain '%s' with a value of '%s'"
	errFmtSessionDomainAutheliaURLAndRedirectionURLEqual = "session: domain config %s: option 'default_redirection_url' with value '%s' is effectively equal to option 'authelia_url' with value '%s' which is not permitted"
	errFmtSessionDomainInvalidDomain                     = "session: domain config %s: option 'domain' does not appear to be a valid cookie domain or an ip address"
	errFmtSessionDomainInvalidDomainNoDots               = "session: domain config %s: option 'domain' is not a valid cookie domain: must have at least a single period or be an ip address"
	errFmtSessionDomainInvalidDomainPublic               = "session: domain config %s: option 'domain' is not a valid cookie domain: the domain is part of the special public suffix list"
)

// Regulation Error Consts.
const (
	errFmtRegulationFindTimeGreaterThanBanTime = "regulation: option 'find_time' must be less than or equal to option 'ban_time'"
	errFmtRegulationInvalidMode                = "regulation: option 'modes' must only contain the values 'user' and 'ip' but contains the value '%s'"
)

// Server Error constants.
const (
	errFmtServerTLSCert                        = "server: tls: option 'key' must also be accompanied by option 'certificate'"
	errFmtServerTLSKey                         = "server: tls: option 'certificate' must also be accompanied by option 'key'"
	errFmtServerTLSClientAuthNoAuth            = "server: tls: client authentication cannot be configured if no server certificate and key are provided"
	errFmtServerTLSClientAuthentication        = "server: tls: option 'client_authentication' must be one of %s but it's configured as '%s'"
	errFmtServerTLSClientAuthenticationNoCerts = "server: tls: option 'client_authentication' with the value 'verify_if_given' requires the option 'client_certificates' to be configured"

	errServerHeadersTrustedProxiesWalkNotEnabled     = "server: headers: trusted_proxies: option 'walk_x_forwarded_for' must not be enabled unless option 'enable' is also enabled"
	errServerHeadersTrustedProxiesNetworksNotEnabled = "server: headers: trusted_proxies: option 'networks' must not be configured unless option 'enable' is also enabled"

	errFmtServerAddress = "server: option 'address' with value '%s' is invalid: %w"

	errFmtServerPathNotEndForwardSlash = "server: option 'address' must be a single subpath (i.e. '%s'), but '%s' contains multiple segments"
	errFmtServerPathAlphaNumeric       = "server: option 'address' must have a path with only alphanumeric characters but it's configured as '%s'"

	errFmtServerEndpointsAuthzOptionLegacy               = "server: endpoints: authz: %s: option '%s' must not be configured for the 'Legacy' implementation"
	errFmtServerEndpointsAuthzHeaderInvalidName          = "server: endpoints: authz: %s: headers: %s: header name must only contain valid header name characters"
	errFmtServerEndpointsAuthzHeaderReservedName         = "server: endpoints: authz: %s: headers: %s: header name must not be a standard or reserved header"
	errFmtServerEndpointsAuthzHeaderDuplicateName        = "server: endpoints: authz: %s: headers: %s: header name duplicates the '%s' header as header names are case-insensitive"
	errFmtServerEndpointsAuthzHeaderUserAttributeMissing = "server: endpoints: authz: %s: headers: %s: option 'user_attribute' is required"
	errFmtServerEndpointsAuthzHeaderUserAttribute        = "server: endpoints: authz: %s: headers: %s: option 'user_attribute' must be a known user attribute but it's configured as '%s'"
	errFmtServerEndpointsAuthzImplementation             = "server: endpoints: authz: %s: option 'implementation' must be one of %s but it's configured as '%s'"
	errFmtServerEndpointsAuthzStrategy                   = "server: endpoints: authz: %s: authn_strategies: option 'name' must be one of %s but it's configured as '%s'"
	errFmtServerEndpointsAuthzSchemes                    = "server: endpoints: authz: %s: authn_strategies: strategy #%d (%s): option 'schemes' must only include the values %s but has '%s'"
	errFmtServerEndpointsAuthzSchemeDPoPDisabled         = "server: endpoints: authz: %s: authn_strategies: strategy #%d (%s): option 'schemes' can't include the 'dpop' scheme unless the 'identity_providers.oidc.dpop.enabled' option is enabled"
	errFmtServerEndpointsAuthzSchemesInvalidForStrategy  = "server: endpoints: authz: %s: authn_strategies: strategy #%d (%s): option 'schemes' is not valid for the strategy"
	errFmtServerEndpointsAuthzStrategyNoName             = "server: endpoints: authz: %s: authn_strategies: strategy #%d: option 'name' must be configured"
	errFmtServerEndpointsAuthzStrategySchemeOnlyOption   = "server: endpoints: authz: %s: authn_strategies: strategy #%d: option '%s' can't be configured unless the '%s' scheme is configured but only the %s schemes are configured"
	errFmtServerEndpointsAuthzStrategyDuplicate          = "server: endpoints: authz: %s: authn_strategies: duplicate strategy name detected with name '%s'"
	errFmtServerEndpointsAuthzPrefixDuplicate            = "server: endpoints: authz: %s: endpoint starts with the same prefix as the '%s' endpoint with the '%s' implementation which accepts prefixes as part of its implementation"
	errFmtServerEndpointsHealthProviderUnknown           = "server: endpoints: health: option 'providers' must only include the values %s but it's configured as '%s'"
	errFmtServerEndpointsHealthProviderDuplicate         = "server: endpoints: health: option 'providers' has a duplicate value '%s'"
	errFmtServerEndpointsHealthCacheNegative             = "server: endpoints: health: option 'cache' must be greater than or equal to 0 but it's configured as '%s'"
	errFmtServerEndpointsHealthDetailedNotVerbose        = "server: endpoints: health: option 'detailed' has no effect unless option 'verbose' is enabled"
	errFmtServerEndpointsRateLimitsBucketPeriodZero      = "server: endpoints: rate_limits: %s: bucket %d: option 'period' must have a value"
	errFmtServerEndpointsRateLimitsBucketPeriodTooLow    = "server: endpoints: rate_limits: %s: bucket %d: option 'period' has a value of '%s' but it must be greater than 10 seconds"
	errFmtServerEndpointsRateLimitsBucketRequestsZero    = "server: endpoints: rate_limits: %s: bucket %d: option 'requests' has a value of '%d' but it must be greater than 1"
	errFmtServerEndpointsRateLimitsIPv6Mask              = "server: endpoints: rate_limits: %s: option 'ipv6_mask' has a value of '%d' but it must be between %d and %d"
	errFmtServerEndpointsAuthzURIParser                  = "server: endpoints: authz: %s: option 'uri_parser' must be the name of a uri parser definition but it's configured as '%s'"
	errFmtServerEndpointsAuthzInvalidName                = "server: endpoints: authz: %s: contains invalid characters"

	errFmtServerEndpointsAuthzLegacyInvalidImplementation = "server: endpoints: authz: %s: option 'implementation' is invalid: the endpoint with the name 'legacy' must use the 'Legacy' implementation"
)

const (
	errPasswordPolicyMultipleDefined                        = "password_policy: only a single password policy mechanism can be specified"
	errFmtPasswordPolicyStandardMinLengthNotGreaterThanZero = "password_policy: standard: option 'min_length' must be greater than 0 but it's configured as %d"
	errFmtPasswordPolicyStandardMaxLengthTooLarge           = "password_policy: standard: option 'max_length' must be less than or equal to %d but it's configured as %d"
	errFmtPasswordPolicyZXCVBNMinScoreInvalid               = "password_policy: zxcvbn: option 'min_score' is invalid: must be between 1 and 4 but it's configured as %d"
)

const (
	errPrivacyPolicyEnabledWithoutURL = "privacy_policy: option 'policy_url' must be provided when the option 'enabled' is true"
	errFmtPrivacyPolicyURLNotHTTPS    = "privacy_policy: option 'policy_url' must have the 'https' scheme but it's configured as '%s'"
)

const (
	errFmtDuoMissingOption               = "duo_api: option '%s' is required when duo is enabled but it's absent"
	errFmtDuoDisableCAPinningDuoHostname = "duo_api: option 'experimental_disable_ca_pinning' must be false when the option 'hostname' is a Duo hostname but it's configured as '%s'"
	errDuoDisableCAPinningWarning        = "duo_api: option 'experimental_disable_ca_pinning' is enabled: this option is experimental, insecure, not recommended, and may be removed at any time"
)

// Error constants.
const (
	errFmtInvalidDefault2FAMethod         = "option 'default_2fa_method' must be one of %s but it's configured as '%s'"
	errFmtInvalidDefault2FAMethodDisabled = "option 'default_2fa_method' must be one of the enabled options %s but it's configured as '%s'"

	errFmtReplacedConfigurationKey = "invalid configuration key '%s' was replaced by '%s'"

	errFmtLoggingInvalid = "log: option '%s' must be one of %s but it's configured as '%s'"

	errFmtCookieDomainInPSL = "%s is a suffix"

	errFileHashing  = "config key incorrect: authentication_backend.file.hashing should be authentication_backend.file.password"
	errFilePHashing = "config key incorrect: authentication_backend.file.password_hashing should be authentication_backend.file.password"
	errFilePOptions = "config key incorrect: authentication_backend.file.password_options should be authentication_backend.file.password"
)

const (
	errFmtIdentityValidationResetPasswordJWTAlgorithm               = "identity_validation: reset_password: option 'jwt_algorithm' must be one of %s but it's configured as '%s'"
	errFmtIdentityValidationResetPasswordJWTSecret                  = "identity_validation: reset_password: option 'jwt_secret' is required when the reset password functionality isn't disabled"
	errFmtIdentityValidationElevatedSessionCharacterLength          = "identity_validation: elevated_session: option 'characters' must be between 6 and 12 but it's configured as %d"
	errIdentityValidationElevatedSessionDisableRemoteIPCheckWarning = "identity_validation: elevated_session: option 'experimental_insecure_disable_remote_ip_check' is enabled: this option is experimental, insecure, not recommended, and may be removed at any time"

	errFmtIdentityValidationResetPasswordJWTSecretUserManagement = "identity_validation: reset_password: option 'jwt_secret' is required when user management is enabled even if the reset password functionality is disabled: administrators send password reset links to users which are signed with it"
)

const (
	errAdministrationUserManagementWithoutAdministration = "administration: option 'enable_user_management' is enabled but option 'enabled' is not enabled so user management is not available"
	errFmtAdministrationAdminGroupInvalid                = "administration: option 'admin_group' has the value '%s' which is not a valid group name so no user can be a member of it and administration will be unavailable: a group name may only contain letters, numbers, periods, underscores, hyphens, and inner spaces"

	errFmtAdministrationElevatedSessionCharacters                   = "administration: elevated_session: option 'characters' must be between 6 and 12 but it's configured as %d"
	errFmtAdministrationElevatedSessionReauthenticationLifespan     = "administration: elevated_session: option 'reauthentication_lifespan' must be greater than or equal to option 'elevation_lifespan' but it's configured as '%s' while 'elevation_lifespan' is '%s'"
	errFmtAdministrationElevatedSessionRequireReauthenticationOff   = "administration: elevated_session: option 'require_reauthentication' must not be 'disabled' as the administrator elevation always requires reauthentication: it must be one of %s"
	errFmtAdministrationElevatedSessionRequireReauthentication      = "administration: elevated_session: option 'require_reauthentication' must be one of %s but it's configured as '%s'"
	errFmtAdministrationElevatedSessionRequireSecondFactorNoMethods = "administration: elevated_session: option 'require_second_factor' is enabled but no second factor method is enabled"
)

const (
	errFmtWebhooksDestinationNameRequired            = "webhooks: destinations: destination #%d: option 'name' is required"
	errFmtWebhooksDestinationNameDuplicate           = "webhooks: destinations: destination '%s': option 'name' must be unique"
	errFmtWebhooksDestinationAddressRequired         = "webhooks: destinations: destination '%s': option 'address' is required"
	errFmtWebhooksDestinationAddressScheme           = "webhooks: destinations: destination '%s': option 'address' with value '%s' is invalid: the scheme must be 'https' but it's configured as '%s'"
	errFmtWebhooksDestinationAddressUserInfo         = "webhooks: destinations: destination '%s': option 'address' with value '%s' is invalid: it must not contain user information"
	errFmtWebhooksDestinationAddressHost             = "webhooks: destinations: destination '%s': option 'address' with value '%s' is invalid: it must have a host"
	errFmtWebhooksDestinationAddressFragment         = "webhooks: destinations: destination '%s': option 'address' with value '%s' is invalid: it must not contain a fragment"
	errFmtWebhooksDestinationAddressAccessToken      = "webhooks: destinations: destination '%s': option 'address' with value '%s' is invalid: it must not contain the 'access_token' query parameter, configure the token with the 'authentication.bearer' options instead"
	errFmtWebhooksDestinationEventsRequired          = "webhooks: destinations: destination '%s': option 'events' is required"
	errFmtWebhooksDestinationEventsUnknown           = "webhooks: destinations: destination '%s': option 'events' with value '%s' is invalid: it doesn't match any known event type"
	errFmtWebhooksDestinationAuthRequired            = "webhooks: destinations: destination '%s': authentication: one of the 'bearer' or 'basic' options is required"
	errFmtWebhooksDestinationAuthMultiple            = "webhooks: destinations: destination '%s': authentication: please ensure only one of the 'bearer' or 'basic' options is configured"
	errFmtWebhooksDestinationAuthBasicOption         = "webhooks: destinations: destination '%s': authentication: basic: option '%s' is required"
	errFmtWebhooksDestinationAuthBasicUsername       = "webhooks: destinations: destination '%s': authentication: basic: option 'username' must not contain a colon"
	errFmtWebhooksDestinationAuthBearerToken         = "webhooks: destinations: destination '%s': authentication: bearer: option 'token' is required"
	errFmtWebhooksDestinationAuthBearerMethod        = "webhooks: destinations: destination '%s': authentication: bearer: option 'method' must be one of 'header' or 'query' but it's configured as '%s'"
	errFmtWebhooksDestinationAuthBearerSchemeQuery   = "webhooks: destinations: destination '%s': authentication: bearer: option 'scheme' must not be configured when option 'method' is 'query'"
	errFmtWebhooksDestinationSignatureAlg            = "webhooks: destinations: destination '%s': signature: option 'algorithm' must be one of 'sha256' or 'sha512' but it's configured as '%s'"
	errFmtWebhooksDestinationHeaderReserved          = "webhooks: destinations: destination '%s': option 'headers' must not contain the reserved header '%s'"
	errFmtWebhooksDestinationHeaderName              = "webhooks: destinations: destination '%s': option 'headers' must not contain the header name '%s' as it's not a valid HTTP header name"
	errFmtWebhooksDestinationHeaderValue             = "webhooks: destinations: destination '%s': option 'headers' must not contain the value for header '%s' as it's not a valid HTTP header value"
	errFmtWebhooksDestinationAuthBearerValue         = "webhooks: destinations: destination '%s': authentication: bearer: the assembled value of options 'scheme' and 'token' is not a valid HTTP header value"
	errFmtWebhooksDestinationBufferSize              = "webhooks: destinations: destination '%s': option 'buffer_size' must be greater than 0 but it's configured as '%d'"
	errFmtWebhooksDestinationRetryAttempts           = "webhooks: destinations: destination '%s': retry: option 'attempts' must be greater than 0 but it's configured as '%d'"
	errFmtWebhooksDestinationBatchSize               = "webhooks: destinations: destination '%s': batch: option 'size' must not be negative but it's configured as '%d'"
	errFmtWebhooksDestinationBatchSizeBuffer         = "webhooks: destinations: destination '%s': batch: option 'size' must not be greater than option 'buffer_size' which is '%d' but it's configured as '%d'"
	errFmtWebhooksDestinationBatchImmediate          = "webhooks: destinations: destination '%s': batch: option 'immediate' with value '%s' is invalid: it doesn't match any known event type"
	errFmtWebhooksDestinationValidationOrigin        = "webhooks: destinations: destination '%s': validation: option 'origin' is required when option 'force_origin' is enabled"
	errFmtWebhooksDestinationValidationOriginInvalid = "webhooks: destinations: destination '%s': validation: option 'origin' with value '%s' is invalid: it must be a DNS name"
	errFmtWebhooksDestinationValidationRate          = "webhooks: destinations: destination '%s': validation: option 'rate' must not be negative but it's configured as '%d'"
)

const (
	operatorPresent    = "present"
	operatorAbsent     = "absent"
	operatorEqual      = "equal"
	operatorNotEqual   = "not equal"
	operatorPattern    = "pattern"
	operatorNotPattern = "not pattern"
)

const (
	legacy = "legacy"
)

const (
	auto = "auto"
)

var (
	idnaProfileOrigin = idna.New(idna.MapForLookup(), idna.StrictDomainName(false))
)

var (
	validAuthzImplementations       = []string{schema.AuthzImplementationAuthRequest, schema.AuthzImplementationForwardAuth, schema.AuthzImplementationExtAuthz, schema.AuthzImplementationLegacy}
	validAuthzAuthnStrategies       = []string{schema.AuthzStrategyHeaderCookieSession, schema.AuthzStrategyHeaderAuthorization, schema.AuthzStrategyHeaderProxyAuthorization, schema.AuthzStrategyHeaderAuthRequestProxyAuthorization, schema.AuthzStrategyHeaderLegacy}
	validAuthzAuthnHeaderStrategies = []string{schema.AuthzStrategyHeaderAuthorization, schema.AuthzStrategyHeaderProxyAuthorization, schema.AuthzStrategyHeaderAuthRequestProxyAuthorization}
	validAuthzAuthnStrategySchemes  = []string{schema.SchemeBasic, schema.SchemeBearer, schema.SchemeDPoP}
)

var (
	validLDAPImplementations = []string{
		schema.LDAPImplementationCustom,
		schema.LDAPImplementationActiveDirectory,
		schema.LDAPImplementationRFC2307bis,
		schema.LDAPImplementationFreeIPA,
		schema.LDAPImplementationLLDAP,
		schema.LDAPImplementationGLAuth,
	}

	validLDAPGroupSearchModes = []string{
		schema.LDAPGroupSearchModeFilter,
		schema.LDAPGroupSearchModeMemberOf,
	}

	ldapUserManagementProtectedAttributes = []string{"userPassword", "unicodePwd", "userAccountControl"}
)

var (
	validArgon2Variants    = []string{"argon2id", "id", "argon2i", "i", "argon2d", "d"}
	validSHA2CryptVariants = []string{schema.SHA256Lower, schema.SHA512Lower}
	validPBKDF2Variants    = []string{schema.SHA1Lower, schema.SHA224Lower, schema.SHA256Lower, schema.SHA384Lower, schema.SHA512Lower}
	validBcryptVariants    = []string{"standard", schema.SHA256Lower}
	validScryptVariants    = []string{"scrypt", "yescrypt"}
	validHashAlgorithms    = []string{hashSHA2Crypt, hashPBKDF2, hashScrypt, hashBcrypt, hashArgon2}
)

var (
	validStoragePostgreSQLSSLModes                   = []string{"disable", "require", "verify-ca", "verify-full"}
	validThemeNames                                  = []string{"light", "dark", "grey", "oled", auto}
	validSessionSameSiteValues                       = []string{"none", "lax", "strict"}
	validSessionClearSiteDataValues                  = []string{schema.ClearSiteDataCache, schema.ClearSiteDataCookies, schema.ClearSiteDataStorage}
	validSessionStorageValues                        = []string{schema.SessionStorageCache, schema.SessionStorageInternal}
	validCacheRedisSentinelModes                     = []string{schema.RedisSentinelModeCluster, schema.RedisSentinelModeFailover}
	validLogLevels                                   = []string{logging.LevelTrace, logging.LevelDebug, logging.LevelInfo, logging.LevelWarn, logging.LevelError}
	validLogFormats                                  = []string{logging.FormatText, logging.FormatJSON}
	validWebAuthnConveyancePreferences               = []string{string(protocol.PreferNoAttestation), string(protocol.PreferIndirectAttestation), string(protocol.PreferDirectAttestation)}
	validWebAuthnUserVerificationRequirement         = []string{string(protocol.VerificationDiscouraged), string(protocol.VerificationPreferred), string(protocol.VerificationRequired)}
	validWebAuthnAttachment                          = []string{string(protocol.Platform), string(protocol.CrossPlatform)}
	validWebAuthnExtensionsUnsolicitedOutputPolicies = []string{webauthn.ExtensionsUnsolicitedOutputPolicyReject, webauthn.ExtensionsUnsolicitedOutputPolicyIgnore}
	validWebAuthnDiscoverability                     = []string{string(protocol.ResidentKeyRequirementDiscouraged), string(protocol.ResidentKeyRequirementPreferred), string(protocol.ResidentKeyRequirementRequired)}
)

var (
	validACLRulePolicies  = []string{policyBypass, policyOneFactor, policyTwoFactor, policyDeny}
	validACLRuleOperators = []string{operatorPresent, operatorAbsent, operatorEqual, operatorNotEqual, operatorPattern, operatorNotPattern}
)

var uriParserExclusiveClasses = [][2]string{
	{"path_dot_segment", "path_leading_dot_segment"},
}

var validDefault2FAMethods = []string{"totp", "webauthn", "mobile_push"}

const (
	attrOIDCKey                            = "key"
	attrOIDCKeyID                          = "key_id"
	attrOIDCKeyUse                         = "use"
	attrOIDCAlgorithm                      = "algorithm"
	attrOIDCScopes                         = "scopes"
	attrOIDCResponseTypes                  = "response_types"
	attrOIDCResponseModes                  = "response_modes"
	attrOIDCGrantTypes                     = "grant_types"
	attrOIDCRedirectURIs                   = "redirect_uris"
	attrOIDCRequestURIs                    = "request_uris"
	attrOIDCPostLogoutRedirectURIs         = "post_logout_redirect_uris"
	attrOIDCAudience                       = "audience"
	attrOIDCResource                       = "resource"
	attrOIDCIntrospectionAudience          = "introspection_audience"
	attrOIDCRequestObjectSigningAlg        = "request_object_signing_alg"
	attrOIDCTokenAuthMethod                = "token_endpoint_auth_method"
	attrOIDCTokenAuthSigningAlg            = "token_endpoint_auth_signing_alg"
	attrOIDCRevocationAuthMethod           = "revocation_endpoint_auth_method"
	attrOIDCRevocationAuthSigningAlg       = "revocation_endpoint_auth_signing_alg"
	attrOIDCIntrospectionAuthMethod        = "introspection_endpoint_auth_method"
	attrOIDCIntrospectionAuthSigningAlg    = "introspection_endpoint_auth_signing_alg"
	attrOIDCDiscoSigAlg                    = "discovery_signed_response_alg"
	attrOIDCDiscoSigKID                    = "discovery_signed_response_key_id"
	attrOIDCAuthorizationPrefix            = "authorization"
	attrOIDCIDTokenPrefix                  = "id_token"
	attrOIDCAccessTokenPrefix              = "access_token"
	attrOIDCUserinfoPrefix                 = "userinfo"
	attrOIDCIntrospectionPrefix            = "introspection"
	attrOIDCPKCEChallengeMethod            = "pkce_challenge_method"
	attrOIDCApplicationType                = "application_type"
	attrOIDCRequestedAudienceMode          = "requested_audience_mode"
	attrOIDCRequestedResourceMode          = "requested_resource_mode"
	attrOIDCAudienceStrategy               = "audience_strategy"
	attrOIDCResourceStrategy               = "resource_strategy"
	attrOIDCSecurityProfile                = "security_profile"
	attrOIDCRequestObjectAllowEmptyType    = "request_object_jwt_validation_header_allow_empty_type"
	attrOIDCClientAssertionAllowEmptyType  = "client_assertion_jwt_validation_header_allow_empty_type"
	attrOIDCClientAssertionAllowTypes      = "client_assertion_jwt_validation_header_allow_types"
	attrOIDCSubjectTokenTypesSupported     = "subject_token_types_supported"
	attrOIDCSubjectTokenIssuersSupported   = "subject_token_issuers_supported"
	attrOIDCActorTokenTypesSupported       = "actor_token_types_supported"
	attrOIDCActorTokenIssuersSupported     = "actor_token_issuers_supported"
	attrOIDCRequestTokenTypesSupported     = "request_token_types_supported"
	attrOIDCSubjectTokenClientsSupported   = "subject_token_clients_supported"
	attrOIDCActorTokenWithoutMayActAllowed = "actor_token_without_may_act_allowed"
	attrSessionAutheliaURL                 = "authelia_url"
	attrSessionDomain                      = "domain"
	attrDefaultRedirectionURL              = "default_redirection_url"

	attrOIDCActorTokenClientsSupported              = "actor_token_clients_supported"
	attrOIDCTokenExchangeRefreshTokenAllowed        = "token_exchange_refresh_token_allowed"
	attrOIDCOwnAccessTokenExchangeAllowed           = "own_access_token_exchange_allowed"
	attrOIDCOwnAccessTokenExchangeTargetsRestricted = "own_access_token_exchange_targets_restricted"
	attrOIDCOwnRefreshTokenExchangeAllowed          = "own_refresh_token_exchange_allowed"
	attrOIDCOwnIDTokenExchangeAllowed               = "own_id_token_exchange_allowed" //nolint:gosec
	attrOIDCImpersonationAllowed                    = "impersonation_allowed"
	attrOIDCTokenExchangeMayAct                     = "token_exchange_may_act"
	attrOIDCTokenExchangeTxnTokenReplacement        = "token_exchange_txn_token_replacement"
	attrOIDCIDJAGRelationships                      = "identity_assertion_authorization_grant_relationships"
	attrOIDCIssuer                                  = "issuer"
	attrOIDCAliases                                 = "aliases"
)

const (
	cookieNamePrefixHost   = "__Host-"
	cookieNamePrefixSecure = "__Secure-"
	cookieNamePrefixHTTP   = "__Http-"
)

var (
	validIdentityValidationJWTAlgorithms = []string{oidc.SigningAlgHMACUsingSHA256, oidc.SigningAlgHMACUsingSHA384, oidc.SigningAlgHMACUsingSHA512}
)

var (
	validAdministrationElevatedSessionReauthentication = []string{schema.ElevatedSessionReauthenticationPassword, schema.ElevatedSessionReauthenticationSecondFactor, schema.ElevatedSessionReauthenticationAny}
)

var (
	validOIDCClientPostLogoutRedirectURIForbiddenSchemes = []string{"javascript", "vbscript", "data", "blob", "file"}

	validOIDCCORSEndpoints = []string{oidc.EndpointDeviceAuthorization, oidc.EndpointPushedAuthorizationRequest, oidc.EndpointToken, oidc.EndpointIntrospection, oidc.EndpointRevocation, oidc.EndpointUserinfo, oidc.EndpointEndSession}

	validOIDCReservedClaims                  = []string{oidc.ClaimJWTID, oidc.ClaimAuthorizedParty, oidc.ClaimClientIdentifier, oidc.ClaimScope, oidc.ClaimScopeNonStandard, oidc.ClaimIssuer, oidc.ClaimSubject, oidc.ClaimAudience, oidc.ClaimSessionID, oidc.ClaimStateHash, oidc.ClaimCodeHash, oidc.ClaimIssuedAt, oidc.ClaimUpdatedAt, oidc.ClaimNotBefore, oidc.ClaimExpirationTime, oidc.ClaimAuthenticationTime, oidc.ClaimAuthenticationMethodsReference, oidc.ClaimAuthenticationContextClassReference, oidc.ClaimNonce}
	validOIDCReservedCustomizableScopes      = []string{oidc.ScopeAutheliaPAM}
	validOIDCReservedIDTokenClaims           = []string{oidc.ClaimJWTID, oidc.ClaimAuthorizedParty, oidc.ClaimScope, oidc.ClaimIssuer, oidc.ClaimSubject, oidc.ClaimAudience, oidc.ClaimSessionID, oidc.ClaimStateHash, oidc.ClaimCodeHash, oidc.ClaimIssuedAt, oidc.ClaimNotBefore, oidc.ClaimExpirationTime, oidc.ClaimAuthenticationTime, oidc.ClaimAuthenticationMethodsReference, oidc.ClaimAuthenticationContextClassReference, oidc.ClaimNonce}
	validOIDCClientClaims                    = []string{oidc.ClaimFullName, oidc.ClaimGivenName, oidc.ClaimFamilyName, oidc.ClaimMiddleName, oidc.ClaimNickname, oidc.ClaimPreferredUsername, oidc.ClaimProfile, oidc.ClaimPicture, oidc.ClaimWebsite, oidc.ClaimEmail, oidc.ClaimEmailVerified, oidc.ClaimGender, oidc.ClaimBirthdate, oidc.ClaimZoneinfo, oidc.ClaimLocale, oidc.ClaimPhoneNumber, oidc.ClaimPhoneNumberVerified, oidc.ClaimAddress, oidc.ClaimGroups, oidc.ClaimEmailAlts, oidc.ClaimRequestedAt, oidc.ClaimUpdatedAt}
	validOIDCClientScopes                    = []string{oidc.ScopeOpenID, oidc.ScopeEmail, oidc.ScopeProfile, oidc.ScopeAddress, oidc.ScopePhone, oidc.ScopeGroups, oidc.ScopeOfflineAccess, oidc.ScopeOffline, oidc.ScopeOnlineAccess, oidc.ScopeAutheliaBearerAuthz, oidc.ScopeBoundKey}
	validOIDCClientConsentModes              = []string{auto, oidc.ClientConsentModeImplicit.String(), oidc.ClientConsentModeExplicit.String(), oidc.ClientConsentModePreConfigured.String()}
	validOIDCClientResponseModes             = []string{oidc.ResponseModeFormPost, oidc.ResponseModeQuery, oidc.ResponseModeFragment, oidc.ResponseModeJWT, oidc.ResponseModeFormPostJWT, oidc.ResponseModeQueryJWT, oidc.ResponseModeFragmentJWT}
	validOIDCClientResponseTypes             = []string{oidc.ResponseTypeAuthorizationCodeFlow, oidc.ResponseTypeImplicitFlowIDToken, oidc.ResponseTypeImplicitFlowToken, oidc.ResponseTypeImplicitFlowBoth, oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth}
	validOIDCClientResponseTypesImplicitFlow = []string{oidc.ResponseTypeImplicitFlowIDToken, oidc.ResponseTypeImplicitFlowToken, oidc.ResponseTypeImplicitFlowBoth}
	validOIDCClientResponseTypesHybridFlow   = []string{oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth}
	validOIDCClientResponseTypesRefreshToken = []string{oidc.ResponseTypeAuthorizationCodeFlow, oidc.ResponseTypeHybridFlowIDToken, oidc.ResponseTypeHybridFlowToken, oidc.ResponseTypeHybridFlowBoth}
	validOIDCClientGrantTypes                = []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeImplicit, oidc.GrantTypeClientCredentials, oidc.GrantTypeRefreshToken, oidc.GrantTypeDeviceCode, oidc.GrantTypeTokenExchange, oidc.GrantTypeJWTBearer, oidc.GrantTypeJWTDPoP}
	validOIDCTokenExchangeTokenTypes         = []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken, oidc.TokenTypeIDToken, oidc.TokenTypeTxnToken, oidc.TokenTypeIDJAG}

	validOIDCClientTokenExchangeSubjectTokenTypesDefault = []string{oidc.TokenTypeAccessToken, oidc.TokenTypeRefreshToken}

	validOIDCMTLSImplementations        = []string{schema.MTLSImplementationRFC9440, schema.MTLSImplementationNGINX, schema.MTLSImplementationEnvoy, schema.MTLSImplementationCaddy, schema.MTLSImplementationTraefik, schema.MTLSImplementationHAProxy}
	validServerTLSClientAuthentications = []string{schema.ServerTLSClientAuthenticationRequire, schema.ServerTLSClientAuthenticationVerifyIfGiven, schema.ServerTLSClientAuthenticationRequest}

	validOIDCClientTokenEndpointAuthMethods                = []string{oidc.ClientAuthMethodNone, oidc.ClientAuthMethodClientSecretPost, oidc.ClientAuthMethodClientSecretBasic, oidc.ClientAuthMethodPrivateKeyJWT, oidc.ClientAuthMethodClientSecretJWT, oidc.ClientAuthMethodTLSClientAuth, oidc.ClientAuthMethodSelfSignedTLSClientAuth}
	validOIDCClientTokenEndpointAuthMethodsConfidential    = []string{oidc.ClientAuthMethodClientSecretPost, oidc.ClientAuthMethodClientSecretBasic, oidc.ClientAuthMethodPrivateKeyJWT, oidc.ClientAuthMethodTLSClientAuth, oidc.ClientAuthMethodSelfSignedTLSClientAuth}
	validOIDCClientTokenEndpointAuthSigAlgsClientSecretJWT = []string{oidc.SigningAlgHMACUsingSHA256, oidc.SigningAlgHMACUsingSHA384, oidc.SigningAlgHMACUsingSHA512}
	validOIDCIssuerJWKSigningAlgs                          = append([]string{oidc.SigningAlgRSAUsingSHA256, oidc.SigningAlgRSAPSSUsingSHA256, oidc.SigningAlgECDSAUsingP256AndSHA256, oidc.SigningAlgRSAUsingSHA384, oidc.SigningAlgRSAPSSUsingSHA384, oidc.SigningAlgECDSAUsingP384AndSHA384, oidc.SigningAlgRSAUsingSHA512, oidc.SigningAlgRSAPSSUsingSHA512, oidc.SigningAlgECDSAUsingP521AndSHA512, oidc.SigningAlgEd25519, oidc.SigningAlgEdDSA}, oidc.SigningAlgsMLDSA...)
	validOIDCClientJWKEncryptionKeyAlgs                    = []string{oidc.EncryptionAlgNone, oidc.EncryptionAlgRSA15, oidc.EncryptionAlgRSAOAEP, oidc.EncryptionAlgRSAOAEP256, oidc.EncryptionAlgECDHES, oidc.EncryptionAlgECDHESA128KW, oidc.EncryptionAlgECDHESA192KW, oidc.EncryptionAlgECDHESA256KW, oidc.EncryptionAlgA128KW, oidc.EncryptionAlgA192KW, oidc.EncryptionAlgA256KW, oidc.EncryptionAlgA128GCMKW, oidc.EncryptionAlgA192GCMKW, oidc.EncryptionAlgA256GCMKW, oidc.EncryptionAlgPBES2HS256A128KW, oidc.EncryptionAlgPBES2HS284A192KW, oidc.EncryptionAlgPBES2HS512A256KW}
	validOIDCClientJWKContentEncryptionAlgs                = []string{oidc.EncryptionEncA128GCM, oidc.EncryptionEncA192GCM, oidc.EncryptionEncA256GCM, oidc.EncryptionEncA128CBCHS256, oidc.EncryptionEncA192CBCHS384, oidc.EncryptionEncA256CBCHS512}

	validOIDCClientJWKPublicKeyEncryptionAlgs = []string{oidc.EncryptionAlgRSA15, oidc.EncryptionAlgRSAOAEP, oidc.EncryptionAlgRSAOAEP256, oidc.EncryptionAlgECDHES, oidc.EncryptionAlgECDHESA128KW, oidc.EncryptionAlgECDHESA192KW, oidc.EncryptionAlgECDHESA256KW}
	validOIDCJWKEncryptionAlgs                = []string{oidc.EncryptionAlgRSA15, oidc.EncryptionAlgRSAOAEP, oidc.EncryptionAlgRSAOAEP256, oidc.EncryptionAlgA128KW, oidc.EncryptionAlgA192KW, oidc.EncryptionAlgA256KW, oidc.EncryptionAlgDirect, oidc.EncryptionAlgECDHES, oidc.EncryptionAlgECDHESA128KW, oidc.EncryptionAlgECDHESA192KW, oidc.EncryptionAlgECDHESA256KW, oidc.EncryptionAlgA128GCMKW, oidc.EncryptionAlgA192GCMKW, oidc.EncryptionAlgA256GCMKW, oidc.EncryptionAlgPBES2HS256A128KW, oidc.EncryptionAlgPBES2HS284A192KW, oidc.EncryptionAlgPBES2HS512A256KW}

	validOIDCClientScopesBearerAuthz        = []string{oidc.ScopeOfflineAccess, oidc.ScopeOffline, oidc.ScopeAutheliaBearerAuthz}
	validOIDCClientResponseModesBearerAuthz = []string{oidc.ResponseModeFormPost, oidc.ResponseModeFormPostJWT}
	validOIDCClientResponseTypesBearerAuthz = []string{oidc.ResponseTypeAuthorizationCodeFlow}
	validOIDCIDJAGTrustedIssuerSigningAlgs  = []string{oidc.SigningAlgRSAUsingSHA256, oidc.SigningAlgRSAUsingSHA384, oidc.SigningAlgRSAUsingSHA512, oidc.SigningAlgRSAPSSUsingSHA256, oidc.SigningAlgRSAPSSUsingSHA384, oidc.SigningAlgRSAPSSUsingSHA512, oidc.SigningAlgECDSAUsingP256AndSHA256, oidc.SigningAlgECDSAUsingP384AndSHA384, oidc.SigningAlgECDSAUsingP521AndSHA512}
	validOIDCClientGrantTypesBearerAuthz    = []string{oidc.GrantTypeAuthorizationCode, oidc.GrantTypeRefreshToken, oidc.GrantTypeClientCredentials}
)

const (
	externalIdentityOptionOAuth2 = "oauth2"
	externalIdentityOptionPlex   = "plex"

	externalIdentityTypeOpenIDConnect = "openid_connect"
	externalIdentityTypeDiscord       = "discord"
	externalIdentityTypePlex          = "plex"
	externalIdentityTypeGitHub        = "github"
)

var (
	validExternalIdentityTypes                    = []string{externalIdentityTypeOpenIDConnect, externalIdentityTypeDiscord, externalIdentityTypeGitHub}
	validExternalIdentityAlgs                     = []string{"ES256", "ES384", "ES512", "PS256", "PS384", "PS512", "RS256", "RS384", "RS512"}
	validExternalIdentityAuthMethods              = []string{"client_secret_basic", "client_secret_post", "client_secret_jwt", "private_key_jwt", "tls_client_auth", "self_signed_tls_client_auth", "none"}
	validExternalIdentityConfidentialMethods      = []string{"client_secret_basic", "client_secret_post"}
	validExternalIdentityResponseModes            = []string{"query", "form_post", "jwt", "query.jwt", "form_post.jwt"}
	validExternalIdentityTokenResponseModes       = []string{"form_post", "fragment", "form_post.jwt"}
	validExternalIdentitySignedResponseModes      = []string{"jwt", "query.jwt", "form_post.jwt"}
	validExternalIdentityFAPIAuthMethods          = []string{"private_key_jwt", "tls_client_auth", "self_signed_tls_client_auth"}
	validExternalIdentityFAPI1BaselineAuthMethods = []string{"client_secret_jwt", "private_key_jwt", "tls_client_auth", "self_signed_tls_client_auth", "none"}
	validExternalIdentityFAPIAlgs                 = []string{"ES256", "PS256"}
	validExternalIdentityFAPI1ResponseTypes       = []string{"code", "code id_token"}
	validExternalIdentitySecretAlgs               = []string{"HS256", "HS384", "HS512"}
	validExternalIdentityResponseTypes            = []string{"code", "id_token", "id_token token", "code id_token", "code token", "code id_token token"}
	validExternalIdentityCodeResponseTypes        = []string{"code"}
	validExternalIdentityQueryResponseModes       = []string{"query"}
	defaultExternalIdentityOpenIDConnectScopes    = []string{"openid", "profile", "email"}
	defaultExternalIdentityDiscordScopes          = []string{"identify", "email"}
	defaultExternalIdentityGitHubScopes           = []string{"read:user", "user:email"}
	reservedExternalIdentityAuthParams            = []string{
		"client_assertion", "client_assertion_type", "client_id", "client_secret", "code_challenge", "code_challenge_method",
		"dpop_jkt", "nonce", "redirect_uri", "request", "request_uri", "response_mode", "response_type", "scope", "state", "ui_locales",
	}
)

var (
	reKeyReplacer             = regexp.MustCompile(`\[\d+]`)
	reDomainCharacters        = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+$`)
	reAuthzEndpointName       = regexp.MustCompile(`^[a-zA-Z](([a-zA-Z0-9/._-]*)([a-zA-Z]))?$`)
	reAuthzEndpointHeaderName = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")
	reOpenIDConnectKID        = regexp.MustCompile(`^([a-zA-Z0-9](([a-zA-Z0-9._~-]*)([a-zA-Z0-9]))?)?$`)
	reLDAPAttributeName       = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9-]*|[0-9]+(?:\.[0-9]+)*)$`)
	reRFC3986Unreserved       = regexp.MustCompile(`^[a-zA-Z0-9._~-]+$`)

	reExternalIdentityProviderID       = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	reExternalIdentityLogoURIDataImage = regexp.MustCompile(`(?i)^data:image/[a-z0-9][a-z0-9!#$&^_.+-]*(;[^,]*)?,`)
	reExternalIdentityAuthParamName    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

const (
	attributeUserUsername       = "username"
	attributeUserEmailVerified  = "email_verified"
	attributeUserEmailsExtra    = "emails_extra"
	attributeUserUpdatedAt      = "updated_at"
	attributeUserAddress        = "address"
	attributeUserGroups         = "groups"
	attributeUserDisplayName    = "display_name"
	attributeUserEmail          = "email"
	attributeUserEmails         = "emails"
	attributeUserGivenName      = "given_name"
	attributeUserMiddleName     = "middle_name"
	attributeUserFamilyName     = "family_name"
	attributeUserNickname       = "nickname"
	attributeUserProfile        = "profile"
	attributeUserPicture        = "picture"
	attributeUserWebsite        = "website"
	attributeUserGender         = "gender"
	attributeUserBirthdate      = "birthdate"
	attributeUserZoneInfo       = "zoneinfo"
	attributeUserLocale         = "locale"
	attributeUserPhoneNumber    = "phone_number"
	attributeUserPhoneExtension = "phone_extension"

	attributeUserPhoneNumberRFC3966  = "phone_number_rfc3966"
	attributeUserPhoneNumberVerified = "phone_number_verified"

	attributeUserStreetAddress = "street_address"
	attributeUserLocality      = "locality"
	attributeUserRegion        = "region"
	attributeUserPostalCode    = "postal_code"
	attributeUserCountry       = "country"
)

var reservedAuthzEndpointHeaderNames = []string{
	// Message framing, representation metadata, and hop-by-hop headers.
	"connection", "content-disposition", "content-encoding", "content-language", "content-length",
	"content-location", "content-md5", "content-range", "content-type", "date", "expect", "forwarded", "host",
	"keep-alive", "max-forwards", "proxy-connection", "range", "referer", "server", "te", "trailer",
	"transfer-encoding", "upgrade", "user-agent", "via", "warning",

	// Authentication, authorization, and session headers.
	"authorization", "cookie", "proxy-authenticate", "proxy-authorization", "session-username", "set-cookie",
	"www-authenticate",

	// Redirection, caching, and conditional headers.
	"age", "cache-control", "etag", "expires", "last-modified", "location", "pragma", "refresh", "retry-after",
	"vary",

	// Security headers.
	"alt-svc", "clear-site-data", "content-security-policy", "content-security-policy-report-only", "expect-ct",
	"feature-policy", "nel", "origin", "origin-agent-cluster", "permissions-policy", "referrer-policy",
	"report-to", "strict-transport-security", "timing-allow-origin", "x-content-type-options",
	"x-dns-prefetch-control", "x-download-options", "x-frame-options", "x-permitted-cross-domain-policies",
	"x-xss-protection",

	// Headers utilized by Authelia and the proxies which integrate with it.
	"x-authelia-url", "x-real-ip",
}

var reservedAuthzEndpointHeaderPrefixes = []string{
	"access-control-", "if-", "sec-", "x-forwarded-", "x-original-",
}

var validUserAttributes = []string{
	attributeUserUsername,
	attributeUserGroups,
	attributeUserDisplayName,
	attributeUserEmail,
	attributeUserEmails,
	attributeUserGivenName,
	attributeUserMiddleName,
	attributeUserFamilyName,
	attributeUserNickname,
	attributeUserProfile,
	attributeUserPicture,
	attributeUserWebsite,
	attributeUserGender,
	attributeUserBirthdate,
	attributeUserZoneInfo,
	attributeUserLocale,
	attributeUserPhoneNumber,
	attributeUserPhoneExtension,
	attributeUserStreetAddress,
	attributeUserLocality,
	attributeUserRegion,
	attributeUserPostalCode,
	attributeUserCountry,
}

var replacedKeys = map[string]string{
	"authentication_backend.ldap.skip_verify":         "authentication_backend.ldap.tls.skip_verify",
	"authentication_backend.ldap.minimum_tls_version": "authentication_backend.ldap.tls.minimum_version",
	"notifier.smtp.disable_verify_cert":               "notifier.smtp.tls.skip_verify",
	"logs_level":                                      "log.level",
	"logs_file_path":                                  "log.file_path",
	"log_level":                                       "log.level",
	"log_file_path":                                   "log.file_path",
	"log_format":                                      "log.format",
	"host":                                            "server.host",
	"port":                                            "server.port",
	"tls_key":                                         "server.tls.key",
	"tls_cert":                                        "server.tls.certificate",
}

var specificErrorKeys = map[string]string{
	"google_analytics": "config key removed: google_analytics - this functionality has been deprecated",
	"notifier.smtp.trusted_cert": "invalid configuration key 'notifier.smtp.trusted_cert' it has been removed, " +
		"option has been replaced by the global option 'certificates_directory'",

	"authentication_backend.file.password_options.algorithm":   errFilePOptions,
	"authentication_backend.file.password_options.iterations":  errFilePOptions,
	"authentication_backend.file.password_options.key_length":  errFilePOptions,
	"authentication_backend.file.password_options.salt_length": errFilePOptions,
	"authentication_backend.file.password_options.memory":      errFilePOptions,
	"authentication_backend.file.password_options.parallelism": errFilePOptions,
	"authentication_backend.file.password_hashing.algorithm":   errFilePHashing,
	"authentication_backend.file.password_hashing.iterations":  errFilePHashing,
	"authentication_backend.file.password_hashing.key_length":  errFilePHashing,
	"authentication_backend.file.password_hashing.salt_length": errFilePHashing,
	"authentication_backend.file.password_hashing.memory":      errFilePHashing,
	"authentication_backend.file.password_hashing.parallelism": errFilePHashing,
	"authentication_backend.file.hashing.algorithm":            errFileHashing,
	"authentication_backend.file.hashing.iterations":           errFileHashing,
	"authentication_backend.file.hashing.key_length":           errFileHashing,
	"authentication_backend.file.hashing.salt_length":          errFileHashing,
	"authentication_backend.file.hashing.memory":               errFileHashing,
	"authentication_backend.file.hashing.parallelism":          errFileHashing,
}

const (
	oidcIDJAGTrustedIssuerMaxLength = 512
)

const (
	prefixKeyIdentityProvidersClients = "authentication_backend.identity_providers.clients.*"
)
