// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"errors"

	"golang.org/x/text/encoding/unicode"
)

const (
	ldapSupportedLDAPVersionAttribute    = "supportedLDAPVersion"
	ldapSupportedFeaturesAttribute       = "supportedFeatures"
	ldapSupportedSASLMechanismsAttribute = "supportedSASLMechanisms"
)

const (
	ldapVendorNameAttribute          = "vendorName"
	ldapVendorVersionAttribute       = "vendorVersion"
	ldapDomainFunctionalityAttribute = "domainFunctionality"
	ldapForestFunctionalityAttribute = "forestFunctionality"
	ldapObjectClassAttribute         = "objectClass"

	ldapVendorNameMicrosoftCorporation = "Microsoft Corporation"
	ldapVendorNameOpenLDAP             = "OpenLDAP"
	ldapVendorOpenLDAPObjectClass      = "OpenLDAProotDSE"
)

const (
	ldapSupportedExtensionAttribute = "supportedExtension"

	// LDAP Extension OID: Password Modify Extended Operation.
	//
	// See the linked documents for more information.
	//
	// RFC3062: https://datatracker.ietf.org/doc/html/rfc3062
	//
	// OID Reference: http://oidref.com/1.3.6.1.4.1.4203.1.11.1
	ldapOIDExtensionPwdModify = "1.3.6.1.4.1.4203.1.11.1"

	// LDAP Extension OID: Transport Layer Security.
	//
	// See the linked documents for more information.
	//
	// RFC2830: https://datatracker.ietf.org/doc/html/rfc2830
	//
	// OID Reference: https://oidref.com/1.3.6.1.4.1.1466.20037
	ldapOIDExtensionTLS = "1.3.6.1.4.1.1466.20037"

	// LDAP Extension OID: Who Am I?
	//
	// See the linked documents for more information.
	//
	// RFC4532: https://datatracker.ietf.org/doc/html/rfc4532
	//
	// OID Reference: https://oidref.com/1.3.6.1.4.1.4203.1.11.3
	ldapOIDExtensionWhoAmI = "1.3.6.1.4.1.4203.1.11.3"
)

const (
	ldapSupportedControlAttribute = "supportedControl"

	// LDAP Control OID: Microsoft Password Policy Hints.
	//
	// See the linked documents for more information.
	//
	// MS ADTS: https://docs.microsoft.com/en-us/openspecs/windows_protocols/ms-adts/4add7bce-e502-4e0f-9d69-1a3f153713e2
	//
	// OID Reference: https://oidref.com/1.2.840.113556.1.4.2239
	ldapOIDControlMsftServerPolicyHints = "1.2.840.113556.1.4.2239"

	// LDAP Control OID: Microsoft Password Policy Hints (deprecated).
	//
	// See the linked documents for more information.
	//
	// MS ADTS: https://docs.microsoft.com/en-us/openspecs/windows_protocols/ms-adts/49751d58-8115-4277-8faf-64c83a5f658f
	//
	// OID Reference: https://oidref.com/1.2.840.113556.1.4.2066
	ldapOIDControlMsftServerPolicyHintsDeprecated = "1.2.840.113556.1.4.2066"
)

const (
	ldapAttributeUnicodePwd   = "unicodePwd"
	ldapAttributeUserPassword = "userPassword"

	ldapAttrCommonName  = "cn"
	ldapAttrObjectClass = "objectClass"

	ldapAttributeMember         = "member"
	ldapAttributeUniqueMember   = "uniqueMember"
	ldapAttributeSAMAccountName = "sAMAccountName"

	ldapObjectClassGroupOfNames       = "groupOfNames"
	ldapObjectClassGroupOfUniqueNames = "groupOfUniqueNames"
)

const (
	ldapBaseObjectFilter = "(objectClass=*)"
)

// ldapSearchPagingSize is the page size used for searches which list every entry. Active Directory answers at most
// 1000 entries per search by default so this must remain below that.
const ldapSearchPagingSize uint32 = 500

// The sentinels substituted for the user placeholders of the groups filter when deciding whether it can be batched.
const (
	ldapGroupsBatchSentinelDN       = "authelia-batch-sentinel-dn"
	ldapGroupsBatchSentinelUsername = "authelia-batch-sentinel-username"
	ldapGroupsBatchSentinelMemberOf = "authelia-batch-sentinel-memberof"
)

const (
	ldapPlaceholderInput                             = "{input}"
	ldapPlaceholderDistinguishedName                 = "{dn}"
	ldapPlaceholderMemberOfDistinguishedName         = "{memberof:dn}"
	ldapPlaceholderMemberOfRelativeDistinguishedName = "{memberof:rdn}"
	ldapPlaceholderUsername                          = "{username}"
	ldapPlaceholderDateTimeGeneralized               = "{date-time:generalized}"
	ldapPlaceholderDateTimeMicrosoftNTTimeEpoch      = "{date-time:microsoft-nt}"
	ldapPlaceholderDateTimeUnixEpoch                 = "{date-time:unix}"
	ldapPlaceholderDistinguishedNameAttribute        = "{distinguished_name_attribute}"
	ldapPlaceholderUsernameAttribute                 = "{username_attribute}"
	ldapPlaceholderDisplayNameAttribute              = "{display_name_attribute}"
	ldapPlaceholderMailAttribute                     = "{mail_attribute}"
	ldapPlaceholderMemberOfAttribute                 = "{member_of_attribute}"
)

const (
	ldapGeneralizedTimeDateTimeFormat = "20060102150405.0Z"
)

const (
	none = "none"
)

const (
	hashArgon2    = "argon2"
	hashSHA2Crypt = "sha2crypt"
	hashPBKDF2    = "pbkdf2"
	hashScrypt    = "scrypt"
	hashBcrypt    = "bcrypt"
)

var (
	// ErrUserNotFound indicates the user wasn't found in the authentication backend.
	ErrUserNotFound = errors.New("user not found")

	// ErrUserExists is returned when attempting to create a user that already exists in the authentication backend.
	ErrUserExists = errors.New("user already exists")

	// ErrUserInvalid is returned when the details supplied to create or update a user are invalid or would produce a
	// user database that cannot be loaded.
	ErrUserInvalid = errors.New("user details are invalid")

	// ErrGroupNotFound indicates the group wasn't found in the authentication backend.
	ErrGroupNotFound = errors.New("group not found")

	// ErrGroupExists is returned when attempting to create a group that already exists in the authentication backend.
	ErrGroupExists = errors.New("group already exists")

	// ErrWatcherNoContent is returned when the file is empty.
	ErrWatcherNoContent = errors.New("no file content")

	// ErrWatcherCooldown is returned when the file watcher is on cooldown.
	ErrWatcherCooldown = errors.New("watcher on cooldown")

	// ErrOperationFailed is returned when an operation against the user provider fails.
	ErrOperationFailed = errors.New("operation failed")

	// ErrIncorrectPassword is returned when the password provided is incorrect.
	ErrIncorrectPassword = errors.New("incorrect password")

	// ErrPasswordWeak is returned when the password provided does not meet the password policy requirements.
	ErrPasswordWeak = errors.New("your supplied password does not meet the password policy requirements")

	// ErrAuthenticationFailed is returned when authentication of a user fails.
	ErrAuthenticationFailed = errors.New("authentication failed")

	// ErrPasswordChangeRequired is returned when the password provided is correct but the backend will not
	// authenticate the user until they have changed it.
	ErrPasswordChangeRequired = errors.New("password change required")

	// ErrLDAPHealthCheckFailedEntryCount is returned when the RootDSE search performed during the LDAP health check returns an unexpected number of entries.
	ErrLDAPHealthCheckFailedEntryCount = errors.New("incorrect number entries found when performing RootDSE search")

	// ErrPoolClosed is returned by acquisition attempts made against a pool which is closing or closed.
	ErrPoolClosed = NewPoolCtxErr(errors.New("error acquiring client: the pool is closed"))

	// ErrPoolClosedInitialize is returned when a pool is initialized after it has been closed, which is unsupported as
	// the clients it dialed would never be usable.
	ErrPoolClosedInitialize = NewPoolCtxErr(errors.New("error initializing client pool: the pool is closed"))
)

var (
	// ErrUsernameIsRequired is returned when a username is required but was not provided.
	ErrUsernameIsRequired = errors.New("username is required")

	// ErrFamilyNameIsRequired is returned when a family name is required but was not provided.
	ErrFamilyNameIsRequired = errors.New("family name is required")
)

const fileAuthenticationMode = 0600

var (
	encodingUTF16LittleEndian = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
)

// Attribute value type strings.
const (
	ValueTypeString  = "string"
	ValueTypeInteger = "integer"
	ValueTypeBoolean = "boolean"
)

type errReload struct {
	err      error
	critical bool
}

func (e *errReload) Error() string {
	return e.err.Error()
}

func (e *errReload) Unwrap() error {
	return e.err
}

func (e *errReload) WatcherReloadErrorCritical() bool {
	return e.critical
}

// LDAP Boolean Syntax Values.
//
// See the linked documents for more information.
//
// RFC4517 Section 3.3.3: https://datatracker.ietf.org/doc/html/rfc4517#section-3.3.3
//
// Syntax OID Reference: https://oidref.com/1.3.6.1.4.1.1466.115.121.1.7
const (
	BooleanValueTrue  = "TRUE"
	BooleanValueFalse = "FALSE"
)

// User management attribute names for update masks.
const (
	AttributeUsername       = "username"
	AttributePassword       = "password"
	AttributeDisplayName    = "display_name"
	AttributeGivenName      = "given_name"
	AttributeFamilyName     = "family_name"
	AttributeMiddleName     = "middle_name"
	AttributeNickname       = "nickname"
	AttributeGender         = "gender"
	AttributeBirthdate      = "birthdate"
	AttributeWebsite        = "website"
	AttributeProfile        = "profile"
	AttributePicture        = "picture"
	AttributeZoneInfo       = "zoneinfo"
	AttributeLocale         = "locale"
	AttributePhoneNumber    = "phone_number"
	AttributePhoneExtension = "phone_extension"
	AttributeMail           = "mail"
	AttributeGroups         = "groups"
	AttributeAddress        = "address"
	AttributeExtra          = "extra"
	AttributeCommonName     = "common_name"
)

// Address subfield attribute names.
const (
	AttributeAddressStreetAddress = "street_address"
	AttributeAddressLocality      = "locality"
	AttributeAddressRegion        = "region"
	AttributeAddressPostalCode    = "postal_code"
	AttributeAddressCountry       = "country"
)

// Attribute prefixes for composite attributes.
const (
	PrefixAttributeExtra   = "extra."
	PrefixAttributeAddress = "address."
)

// AttributeMetadataMap maps user management attribute names to their metadata.
var AttributeMetadataMap = map[string]UserManagementAttributeMetadata{
	AttributeUsername:             {Type: Text, Multiple: false, Label: "Username"},
	AttributeGroups:               {Type: Groups, Multiple: true, Label: "Groups"},
	AttributePassword:             {Type: Password, Multiple: false, Label: "Password"},
	AttributeDisplayName:          {Type: Text, Multiple: false, Label: "Display Name"},
	AttributeFamilyName:           {Type: Text, Multiple: false, Label: "Last Name"},
	AttributeGivenName:            {Type: Text, Multiple: false, Label: "First Name"},
	AttributeMiddleName:           {Type: Text, Multiple: false, Label: "Middle Name"},
	AttributeNickname:             {Type: Text, Multiple: false, Label: "Nickname"},
	AttributeGender:               {Type: Text, Multiple: false, Label: "Gender"},
	AttributeBirthdate:            {Type: Date, Multiple: false, Label: "Birthdate"},
	AttributeWebsite:              {Type: Url, Multiple: false, Label: "Website"},
	AttributeProfile:              {Type: Url, Multiple: false, Label: "Profile"},
	AttributePicture:              {Type: Url, Multiple: false, Label: "Picture"},
	AttributeZoneInfo:             {Type: Text, Multiple: false, Label: "Timezone"},
	AttributeLocale:               {Type: Text, Multiple: false, Label: "Locale"},
	AttributePhoneNumber:          {Type: Telephone, Multiple: false, Label: "Phone"},
	AttributePhoneExtension:       {Type: Text, Multiple: false, Label: "Phone Ext."},
	AttributeAddressStreetAddress: {Type: Text, Multiple: false, Label: "Street"},
	AttributeAddressLocality:      {Type: Text, Multiple: false, Label: "City"},
	AttributeAddressRegion:        {Type: Text, Multiple: false, Label: "State"},
	AttributeAddressPostalCode:    {Type: Text, Multiple: false, Label: "Zip"},
	AttributeAddressCountry:       {Type: Text, Multiple: false, Label: "Country"},
	AttributeMail:                 {Type: Email, Multiple: false, Label: "Email"},
}

// Active Directory reports why a simple bind was refused in the diagnostic message of an Invalid Credentials
// result, as a hexadecimal code following the literal "data ". These are the two which mean the password itself was
// accepted and only its age or a reset stands in the way, which a wrong password never produces.
//
// Reference: https://learn.microsoft.com/en-us/troubleshoot/windows-server/active-directory/ldap-error-messages
const (
	ldapActiveDirectoryErrDataPrefix = "data "

	// ldapActiveDirectoryErrDataPasswordExpired is ERROR_PASSWORD_EXPIRED.
	ldapActiveDirectoryErrDataPasswordExpired = "532"

	// ldapActiveDirectoryErrDataPasswordMustChange is ERROR_PASSWORD_MUST_CHANGE.
	ldapActiveDirectoryErrDataPasswordMustChange = "773"
)
