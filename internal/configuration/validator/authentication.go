// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"text/template"

	"github.com/go-crypt/crypt/algorithm/argon2"
	"github.com/go-crypt/crypt/algorithm/bcrypt"
	"github.com/go-crypt/crypt/algorithm/pbkdf2"
	"github.com/go-crypt/crypt/algorithm/scrypt"
	"github.com/go-crypt/crypt/algorithm/shacrypt"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/utils"
)

// ValidateAuthenticationBackend validates and updates the authentication backend configuration.
func ValidateAuthenticationBackend(config *schema.Configuration, validator *schema.StructValidator) {
	if config.AuthenticationBackend.LDAP == nil && config.AuthenticationBackend.File == nil {
		validator.Push(errors.New(errFmtAuthBackendNotConfigured))
	}

	if !config.AuthenticationBackend.RefreshInterval.Valid() {
		if config.AuthenticationBackend.File != nil && config.AuthenticationBackend.File.Watch {
			config.AuthenticationBackend.RefreshInterval = schema.NewRefreshIntervalDurationAlways()
		} else {
			config.AuthenticationBackend.RefreshInterval = schema.NewRefreshIntervalDuration(schema.RefreshIntervalDefault)
		}
	}

	if config.AuthenticationBackend.PasswordReset.CustomURL.String() != "" {
		switch config.AuthenticationBackend.PasswordReset.CustomURL.Scheme {
		case schemeHTTP, schemeHTTPS:
			config.AuthenticationBackend.PasswordReset.Disable = false
		default:
			validator.Push(fmt.Errorf(errFmtAuthBackendPasswordResetCustomURLScheme, config.AuthenticationBackend.PasswordReset.CustomURL.String(), config.AuthenticationBackend.PasswordReset.CustomURL.Scheme))
		}
	}

	if config.AuthenticationBackend.Registration.CustomURL.String() != "" {
		switch config.AuthenticationBackend.Registration.CustomURL.Scheme {
		case schemeHTTP, schemeHTTPS:
			break
		default:
			validator.Push(fmt.Errorf(errFmtAuthBackendRegistrationCustomURLScheme, config.AuthenticationBackend.Registration.CustomURL.String(), config.AuthenticationBackend.Registration.CustomURL.Scheme))
		}
	}

	if config.AuthenticationBackend.LDAP != nil && config.AuthenticationBackend.File != nil {
		validator.Push(errors.New(errFmtAuthBackendMultipleConfigured))
	}

	if config.AuthenticationBackend.File != nil {
		validateFileAuthenticationBackend(config.AuthenticationBackend.File, validator)
	}

	if config.AuthenticationBackend.LDAP != nil {
		validateLDAPAuthenticationBackend(config, validator)
	}

	if config.AuthenticationBackend.ExternalIdentity != nil {
		ValidateAuthenticationBackendExternalIdentity(config.AuthenticationBackend.ExternalIdentity, validator)
	}
}

func validateFileAuthenticationBackend(config *schema.AuthenticationBackendFile, validator *schema.StructValidator) {
	if config.Path == "" {
		validator.Push(errors.New(errFmtFileAuthBackendPathNotConfigured))
	}

	for name, attr := range config.ExtraAttributes {
		switch attr.ValueType {
		case authentication.ValueTypeString, authentication.ValueTypeInteger, authentication.ValueTypeBoolean:
			break
		case "":
			validator.Push(fmt.Errorf(errFmtFileAuthBackendExtraAttributeValueTypeMissing, name))
		default:
			validator.Push(fmt.Errorf(errFmtFileAuthBackendExtraAttributeValueType, name, attr.ValueType))
		}

		if expression.IsReservedAttribute(name) {
			validator.Push(fmt.Errorf(errFmtFileAuthBackendExtraAttributeReserved, name, name))
		}
	}

	ValidatePasswordConfiguration(&config.Password, validator)
}

// ValidatePasswordConfiguration validates the file auth backend password configuration.
func ValidatePasswordConfiguration(config *schema.AuthenticationBackendFilePassword, validator *schema.StructValidator) {
	validateFileAuthenticationBackendPasswordConfigLegacy(config)

	switch {
	case config.Algorithm == "":
		config.Algorithm = schema.DefaultPasswordConfig.Algorithm
	case utils.IsStringInSlice(config.Algorithm, validHashAlgorithms):
		break
	default:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordUnknownAlg, utils.StringJoinOr(validHashAlgorithms), config.Algorithm))
	}

	validateFileAuthenticationBackendPasswordConfigArgon2(config, validator)
	validateFileAuthenticationBackendPasswordConfigSHA2Crypt(config, validator)
	validateFileAuthenticationBackendPasswordConfigPBKDF2(config, validator)
	validateFileAuthenticationBackendPasswordConfigBcrypt(config, validator)
	validateFileAuthenticationBackendPasswordConfigScrypt(config, validator)
}

//nolint:gocyclo // Function is well formed.
func validateFileAuthenticationBackendPasswordConfigArgon2(config *schema.AuthenticationBackendFilePassword, validator *schema.StructValidator) {
	switch {
	case config.Argon2.Variant == "":
		config.Argon2.Variant = schema.DefaultPasswordConfig.Argon2.Variant
	case utils.IsStringInSlice(config.Argon2.Variant, validArgon2Variants):
		break
	default:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordInvalidVariant, hashArgon2, utils.StringJoinOr(validArgon2Variants), config.Argon2.Variant))
	}

	switch {
	case config.Argon2.Iterations == 0:
		config.Argon2.Iterations = schema.DefaultPasswordConfig.Argon2.Iterations
	case config.Argon2.Iterations < argon2.IterationsMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashArgon2, "iterations", config.Argon2.Iterations, argon2.IterationsMin))
	case config.Argon2.Iterations > argon2.IterationsMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashArgon2, "iterations", config.Argon2.Iterations, argon2.IterationsMax))
	}

	switch {
	case config.Argon2.Parallelism == 0:
		config.Argon2.Parallelism = schema.DefaultPasswordConfig.Argon2.Parallelism
	case config.Argon2.Parallelism < argon2.ParallelismMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashArgon2, "parallelism", config.Argon2.Parallelism, argon2.ParallelismMin))
	case config.Argon2.Parallelism > argon2.ParallelismMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashArgon2, "parallelism", config.Argon2.Parallelism, argon2.ParallelismMax))
	}

	switch {
	case config.Argon2.Memory == 0:
		config.Argon2.Memory = schema.DefaultPasswordConfig.Argon2.Memory
	case config.Argon2.Memory < argon2.MemoryMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashArgon2, "memory", config.Argon2.Memory, argon2.MemoryMin))
	case uint64(config.Argon2.Memory) > uint64(argon2.MemoryMax):
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashArgon2, "memory", config.Argon2.Memory, argon2.MemoryMax))
	case config.Argon2.Memory < (config.Argon2.Parallelism * argon2.MemoryMinParallelismMultiplier):
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordArgon2MemoryTooLow, config.Argon2.Memory, config.Argon2.Parallelism*argon2.MemoryMinParallelismMultiplier, config.Argon2.Parallelism, argon2.MemoryMinParallelismMultiplier))
	}

	switch {
	case config.Argon2.KeyLength == 0:
		config.Argon2.KeyLength = schema.DefaultPasswordConfig.Argon2.KeyLength
	case config.Argon2.KeyLength < argon2.KeyLengthMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashArgon2, "key_length", config.Argon2.KeyLength, argon2.KeyLengthMin))
	case config.Argon2.KeyLength > argon2.KeyLengthMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashArgon2, "key_length", config.Argon2.KeyLength, argon2.KeyLengthMax))
	}

	switch {
	case config.Argon2.SaltLength == 0:
		config.Argon2.SaltLength = schema.DefaultPasswordConfig.Argon2.SaltLength
	case config.Argon2.SaltLength < argon2.SaltLengthMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashArgon2, "salt_length", config.Argon2.SaltLength, argon2.SaltLengthMin))
	case config.Argon2.SaltLength > argon2.SaltLengthMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashArgon2, "salt_length", config.Argon2.SaltLength, argon2.SaltLengthMax))
	}
}

func validateFileAuthenticationBackendPasswordConfigSHA2Crypt(config *schema.AuthenticationBackendFilePassword, validator *schema.StructValidator) {
	switch {
	case config.SHA2Crypt.Variant == "":
		config.SHA2Crypt.Variant = schema.DefaultPasswordConfig.SHA2Crypt.Variant
	case utils.IsStringInSlice(config.SHA2Crypt.Variant, validSHA2CryptVariants):
		break
	default:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordInvalidVariant, hashSHA2Crypt, utils.StringJoinOr(validSHA2CryptVariants), config.SHA2Crypt.Variant))
	}

	switch {
	case config.SHA2Crypt.Iterations == 0:
		config.SHA2Crypt.Iterations = schema.DefaultPasswordConfig.SHA2Crypt.Iterations
	case config.SHA2Crypt.Iterations < shacrypt.IterationsMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashSHA2Crypt, "iterations", config.SHA2Crypt.Iterations, shacrypt.IterationsMin))
	case config.SHA2Crypt.Iterations > shacrypt.IterationsMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashSHA2Crypt, "iterations", config.SHA2Crypt.Iterations, shacrypt.IterationsMax))
	}

	switch {
	case config.SHA2Crypt.SaltLength == 0:
		config.SHA2Crypt.SaltLength = schema.DefaultPasswordConfig.SHA2Crypt.SaltLength
	case config.SHA2Crypt.SaltLength < shacrypt.SaltLengthMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashSHA2Crypt, "salt_length", config.SHA2Crypt.SaltLength, shacrypt.SaltLengthMin))
	case config.SHA2Crypt.SaltLength > shacrypt.SaltLengthMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashSHA2Crypt, "salt_length", config.SHA2Crypt.SaltLength, shacrypt.SaltLengthMax))
	}
}

func validateFileAuthenticationBackendPasswordConfigPBKDF2(config *schema.AuthenticationBackendFilePassword, validator *schema.StructValidator) {
	switch {
	case config.PBKDF2.Variant == "":
		config.PBKDF2.Variant = schema.DefaultPasswordConfig.PBKDF2.Variant
	case utils.IsStringInSlice(config.PBKDF2.Variant, validPBKDF2Variants):
		break
	default:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordInvalidVariant, hashPBKDF2, utils.StringJoinOr(validPBKDF2Variants), config.PBKDF2.Variant))
	}

	switch {
	case config.PBKDF2.Iterations == 0:
		config.PBKDF2.Iterations = schema.PBKDF2VariantDefaultIterations(config.PBKDF2.Variant)
	case config.PBKDF2.Iterations < pbkdf2.IterationsMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashPBKDF2, "iterations", config.PBKDF2.Iterations, pbkdf2.IterationsMin))
	case config.PBKDF2.Iterations > pbkdf2.IterationsMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashPBKDF2, "iterations", config.PBKDF2.Iterations, pbkdf2.IterationsMax))
	}

	switch {
	case config.PBKDF2.SaltLength == 0:
		config.PBKDF2.SaltLength = schema.DefaultPasswordConfig.PBKDF2.SaltLength
	case config.PBKDF2.SaltLength < pbkdf2.SaltLengthMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashPBKDF2, "salt_length", config.PBKDF2.SaltLength, pbkdf2.SaltLengthMin))
	case config.PBKDF2.SaltLength > pbkdf2.SaltLengthMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashPBKDF2, "salt_length", config.PBKDF2.SaltLength, pbkdf2.SaltLengthMax))
	}
}

func validateFileAuthenticationBackendPasswordConfigBcrypt(config *schema.AuthenticationBackendFilePassword, validator *schema.StructValidator) {
	switch {
	case config.Bcrypt.Variant == "":
		config.Bcrypt.Variant = schema.DefaultPasswordConfig.Bcrypt.Variant
	case utils.IsStringInSlice(config.Bcrypt.Variant, validBcryptVariants):
		break
	default:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordInvalidVariant, hashBcrypt, utils.StringJoinOr(validBcryptVariants), config.Bcrypt.Variant))
	}

	switch {
	case config.Bcrypt.Cost == 0:
		config.Bcrypt.Cost = schema.DefaultPasswordConfig.Bcrypt.Cost
	case config.Bcrypt.Cost < bcrypt.IterationsMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashBcrypt, "cost", config.Bcrypt.Cost, bcrypt.IterationsMin))
	case config.Bcrypt.Cost > bcrypt.IterationsMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashBcrypt, "cost", config.Bcrypt.Cost, bcrypt.IterationsMax))
	}
}

//nolint:gocyclo
func validateFileAuthenticationBackendPasswordConfigScrypt(config *schema.AuthenticationBackendFilePassword, validator *schema.StructValidator) {
	switch {
	case config.Scrypt.Variant == "":
		config.Scrypt.Variant = schema.DefaultPasswordConfig.Scrypt.Variant
	case utils.IsStringInSlice(config.Scrypt.Variant, validScryptVariants):
		break
	default:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordInvalidVariant, hashScrypt, utils.StringJoinOr(validScryptVariants), config.Scrypt.Variant))
	}

	switch {
	case config.Scrypt.Iterations == 0:
		config.Scrypt.Iterations = schema.DefaultPasswordConfig.Scrypt.Iterations
	case config.Scrypt.Iterations < scrypt.IterationsMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashScrypt, "iterations", config.Scrypt.Iterations, scrypt.IterationsMin))
	case config.Scrypt.Iterations > scrypt.IterationsMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashScrypt, "iterations", config.Scrypt.Iterations, scrypt.IterationsMax))
	}

	switch {
	case config.Scrypt.BlockSize == 0:
		config.Scrypt.BlockSize = schema.DefaultPasswordConfig.Scrypt.BlockSize
	case config.Scrypt.BlockSize < scrypt.BlockSizeMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashScrypt, "block_size", config.Scrypt.BlockSize, scrypt.BlockSizeMin))
	case config.Scrypt.BlockSize > scrypt.BlockSizeMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashScrypt, "block_size", config.Scrypt.BlockSize, scrypt.BlockSizeMax))
	}

	switch {
	case config.Scrypt.Parallelism == 0:
		config.Scrypt.Parallelism = schema.DefaultPasswordConfig.Scrypt.Parallelism
	case config.Scrypt.Parallelism < scrypt.ParallelismMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashScrypt, "parallelism", config.Scrypt.Parallelism, scrypt.ParallelismMin))
	case config.Scrypt.Parallelism > scrypt.ParallelismMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashScrypt, "parallelism", config.Scrypt.Parallelism, scrypt.ParallelismMax))
	case config.Scrypt.Variant == "yescrypt" && config.Scrypt.Parallelism != 1:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionInvalid, hashScrypt, "parallelism", config.Scrypt.Parallelism, 1, "variant", config.Scrypt.Variant))
	}

	switch {
	case config.Scrypt.KeyLength == 0:
		config.Scrypt.KeyLength = schema.DefaultPasswordConfig.Scrypt.KeyLength
	case config.Scrypt.KeyLength < scrypt.KeyLengthMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashScrypt, "key_length", config.Scrypt.KeyLength, scrypt.KeyLengthMin))
	case config.Scrypt.KeyLength > scrypt.KeyLengthMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashScrypt, "key_length", config.Scrypt.KeyLength, scrypt.KeyLengthMax))
	}

	switch {
	case config.Scrypt.SaltLength == 0:
		config.Scrypt.SaltLength = schema.DefaultPasswordConfig.Scrypt.SaltLength
	case config.Scrypt.SaltLength < scrypt.SaltLengthMin:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooSmall, hashScrypt, "salt_length", config.Scrypt.SaltLength, scrypt.SaltLengthMin))
	case config.Scrypt.SaltLength > scrypt.SaltLengthMax:
		validator.Push(fmt.Errorf(errFmtFileAuthBackendPasswordOptionTooLarge, hashScrypt, "salt_length", config.Scrypt.SaltLength, scrypt.SaltLengthMax))
	}
}

//nolint:gocyclo,staticcheck // Function is clear enough and being used for deprecated functionality mapping.
func validateFileAuthenticationBackendPasswordConfigLegacy(config *schema.AuthenticationBackendFilePassword) {
	switch config.Algorithm {
	case hashLegacySHA512:
		config.Algorithm = hashSHA2Crypt

		if config.SHA2Crypt.Variant == "" {
			config.SHA2Crypt.Variant = schema.DefaultPasswordConfig.SHA2Crypt.Variant
		}

		if config.Iterations > 0 && config.SHA2Crypt.Iterations == 0 {
			config.SHA2Crypt.Iterations = config.Iterations
		}

		if config.SaltLength > 0 && config.SHA2Crypt.SaltLength == 0 {
			config.SHA2Crypt.SaltLength = min(config.SaltLength, 16)
		}
	case hashLegacyArgon2id:
		config.Algorithm = hashArgon2

		if config.Argon2.Variant == "" {
			config.Argon2.Variant = schema.DefaultPasswordConfig.Argon2.Variant
		}

		if config.Iterations > 0 && config.Argon2.Memory == 0 {
			config.Argon2.Iterations = config.Iterations
		}

		if config.Memory > 0 && config.Argon2.Memory == 0 {
			config.Argon2.Memory = config.Memory * 1024
		}

		if config.Parallelism > 0 && config.Argon2.Parallelism == 0 {
			config.Argon2.Parallelism = config.Parallelism
		}

		if config.KeyLength > 0 && config.Argon2.KeyLength == 0 {
			config.Argon2.KeyLength = config.KeyLength
		}

		if config.SaltLength > 0 && config.Argon2.SaltLength == 0 {
			config.Argon2.SaltLength = config.SaltLength
		}
	}
}

func validateLDAPAuthenticationBackend(config *schema.Configuration, validator *schema.StructValidator) {
	if config.AuthenticationBackend.LDAP.Implementation == "" {
		config.AuthenticationBackend.LDAP.Implementation = schema.LDAPImplementationCustom
	}

	defaultTLS := validateLDAPAuthenticationBackendImplementation(config, validator)

	defaultTLS.ServerName = validateLDAPAuthenticationAddress(config.AuthenticationBackend.LDAP, validator)

	if config.AuthenticationBackend.LDAP.TLS == nil {
		config.AuthenticationBackend.LDAP.TLS = &schema.TLS{}
	}

	if err := ValidateTLSConfig(config.AuthenticationBackend.LDAP.TLS, defaultTLS); err != nil {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendTLSConfigInvalid, err))
	}

	if config.AuthenticationBackend.LDAP.Pooling.Enable {
		if config.AuthenticationBackend.LDAP.Pooling.Count < 1 {
			config.AuthenticationBackend.LDAP.Pooling.Count = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationCustom.Pooling.Count
		}

		if config.AuthenticationBackend.LDAP.Pooling.Retries < 1 {
			config.AuthenticationBackend.LDAP.Pooling.Retries = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationCustom.Pooling.Retries
		}

		if config.AuthenticationBackend.LDAP.Pooling.Timeout < 1 {
			config.AuthenticationBackend.LDAP.Pooling.Timeout = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationCustom.Pooling.Timeout
		}
	}

	if strings.Contains(config.AuthenticationBackend.LDAP.UsersFilter, "{0}") {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterReplacedPlaceholders, "users_filter", "{0}", "{input}"))
	}

	if strings.Contains(config.AuthenticationBackend.LDAP.GroupsFilter, "{0}") {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterReplacedPlaceholders, "groups_filter", "{0}", "{input}"))
	}

	if strings.Contains(config.AuthenticationBackend.LDAP.GroupsFilter, "{1}") {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterReplacedPlaceholders, "groups_filter", "{1}", "{username}"))
	}

	validateLDAPExtraAttributes(config, validator)
	validateLDAPRequiredParameters(config, validator)

	if config.Administration.Enabled && config.Administration.EnableUserManagement {
		ValidateAuthenticationBackendUserManagement(config, validator)
	}
}

// ValidateAuthenticationBackendUserManagement validates the LDAP user management options regardless of the
// administration settings, so that callers such as the CLI can run the same checks the server runs at startup. It is a
// no-op when the configuration is nil or the LDAP authentication backend is not configured.
func ValidateAuthenticationBackendUserManagement(config *schema.Configuration, validator *schema.StructValidator) {
	if config == nil || config.AuthenticationBackend.LDAP == nil {
		return
	}

	validateLDAPAuthenticationBackendUserManagementObjectClasses(config, validator)
	validateLDAPAuthenticationBackendUserManagementRequiredAttributes(config, validator)
	validateLDAPAuthenticationBackendUserManagementRDNTemplate(config, validator)
	validateLDAPAuthenticationBackendUserManagementRDNAttribute(config, validator)
}

func validateLDAPAuthenticationBackendImplementation(config *schema.Configuration, validator *schema.StructValidator) *schema.TLS {
	var implementation *schema.AuthenticationBackendLDAP

	switch config.AuthenticationBackend.LDAP.Implementation {
	case schema.LDAPImplementationCustom:
		implementation = &schema.DefaultLDAPAuthenticationBackendConfigurationImplementationCustom
	case schema.LDAPImplementationActiveDirectory:
		implementation = &schema.DefaultLDAPAuthenticationBackendConfigurationImplementationActiveDirectory
	case schema.LDAPImplementationRFC2307bis:
		implementation = &schema.DefaultLDAPAuthenticationBackendConfigurationImplementationRFC2307bis
	case schema.LDAPImplementationFreeIPA:
		implementation = &schema.DefaultLDAPAuthenticationBackendConfigurationImplementationFreeIPA
	case schema.LDAPImplementationLLDAP:
		implementation = &schema.DefaultLDAPAuthenticationBackendConfigurationImplementationLLDAP
	case schema.LDAPImplementationGLAuth:
		implementation = &schema.DefaultLDAPAuthenticationBackendConfigurationImplementationGLAuth
	default:
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendOptionMustBeOneOf, "implementation", utils.StringJoinOr(validLDAPImplementations), config.AuthenticationBackend.LDAP.Implementation))
	}

	tlsconfig := &schema.TLS{}

	if implementation != nil {
		if config.AuthenticationBackend.LDAP.Timeout == 0 {
			config.AuthenticationBackend.LDAP.Timeout = implementation.Timeout
		}

		tlsconfig = &schema.TLS{
			MinimumVersion: implementation.TLS.MinimumVersion,
			MaximumVersion: implementation.TLS.MaximumVersion,
		}

		if config.AuthenticationBackend.LDAP.Implementation == schema.LDAPImplementationActiveDirectory && config.AuthenticationBackend.PasswordChange.Disable &&
			config.AuthenticationBackend.LDAP.UsersFilter == "" {
			config.AuthenticationBackend.LDAP.UsersFilter = schema.LDAPUsersFilterActiveDirectoryExcludeMustChange
		}

		setDefaultImplementationLDAPAuthenticationBackendProfileAttributes(config.AuthenticationBackend.LDAP, implementation)
	}

	return tlsconfig
}

func ldapImplementationShouldSetStr(config, implementation string) bool {
	return config == "" && implementation != ""
}

func setDefaultImplementationLDAPAuthenticationBackendProfileAttributes(config *schema.AuthenticationBackendLDAP, implementation *schema.AuthenticationBackendLDAP) {
	if ldapImplementationShouldSetStr(config.AdditionalUsersDN, implementation.AdditionalUsersDN) {
		config.AdditionalUsersDN = implementation.AdditionalUsersDN
	}

	if ldapImplementationShouldSetStr(config.UsersFilter, implementation.UsersFilter) {
		config.UsersFilter = implementation.UsersFilter
	}

	if ldapImplementationShouldSetStr(config.AdditionalGroupsDN, implementation.AdditionalGroupsDN) {
		config.AdditionalGroupsDN = implementation.AdditionalGroupsDN
	}

	if ldapImplementationShouldSetStr(config.GroupsFilter, implementation.GroupsFilter) {
		config.GroupsFilter = implementation.GroupsFilter
	}

	if ldapImplementationShouldSetStr(config.GroupSearchMode, implementation.GroupSearchMode) {
		config.GroupSearchMode = implementation.GroupSearchMode
	}

	setDefaultImplementationLDAPAuthenticationBackendAttributes(&config.Attributes, &implementation.Attributes)
}

// setDefaultImplementationLDAPAuthenticationBackendAttributes copies every attribute name which the user has not
// configured from the implementation defaults. It's performed over every string field so an attribute added to the
// schema is applied without needing to be added here as well.
func setDefaultImplementationLDAPAuthenticationBackendAttributes(config, implementation *schema.AuthenticationBackendLDAPAttributes) {
	values, defaults := reflect.ValueOf(config).Elem(), reflect.ValueOf(implementation).Elem()

	for i := range values.NumField() {
		value := values.Field(i)

		if value.Kind() != reflect.String {
			continue
		}

		if def := defaults.Field(i).String(); ldapImplementationShouldSetStr(value.String(), def) {
			value.SetString(def)
		}
	}
}

func validateLDAPAuthenticationAddress(config *schema.AuthenticationBackendLDAP, validator *schema.StructValidator) (hostname string) {
	if config.Address == nil {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendMissingOption, "address"))

		return
	}

	var (
		err error
	)
	if err = config.Address.ValidateLDAP(); err != nil {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendAddress, config.Address.String(), err))
	}

	return config.Address.Hostname()
}

func validateLDAPRequiredParameters(config *schema.Configuration, validator *schema.StructValidator) {
	if config.AuthenticationBackend.LDAP.PermitUnauthenticatedBind {
		if config.AuthenticationBackend.LDAP.Password != "" {
			validator.Push(errors.New(errFmtLDAPAuthBackendUnauthenticatedBindWithPassword))
		}

		if !config.AuthenticationBackend.PasswordReset.Disable {
			validator.Push(errors.New(errFmtLDAPAuthBackendUnauthenticatedBindWithResetEnabled))
		}
	} else {
		if config.AuthenticationBackend.LDAP.User == "" {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendMissingOption, "user"))
		}

		if config.AuthenticationBackend.LDAP.Password == "" {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendMissingOption, "password"))
		}
	}

	if config.AuthenticationBackend.LDAP.UsersFilter == "" {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendMissingOption, "users_filter"))
	} else {
		if !strings.HasPrefix(config.AuthenticationBackend.LDAP.UsersFilter, "(") || !strings.HasSuffix(config.AuthenticationBackend.LDAP.UsersFilter, ")") {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterEnclosingParenthesis, "users_filter", config.AuthenticationBackend.LDAP.UsersFilter, config.AuthenticationBackend.LDAP.UsersFilter))
		}

		if !strings.Contains(config.AuthenticationBackend.LDAP.UsersFilter, "{username_attribute}") {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterMissingPlaceholder, "users_filter", "username_attribute"))
		}

		// This test helps the user know that users_filter is broken after the breaking change induced by this commit.
		if !strings.Contains(config.AuthenticationBackend.LDAP.UsersFilter, "{input}") {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterMissingPlaceholder, "users_filter", "input"))
		}
	}

	if config.AuthenticationBackend.LDAP.GroupsFilter == "" {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendMissingOption, "groups_filter"))
	} else if !strings.HasPrefix(config.AuthenticationBackend.LDAP.GroupsFilter, "(") || !strings.HasSuffix(config.AuthenticationBackend.LDAP.GroupsFilter, ")") {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterEnclosingParenthesis, "groups_filter", config.AuthenticationBackend.LDAP.GroupsFilter, config.AuthenticationBackend.LDAP.GroupsFilter))
	}

	validateLDAPGroupFilter(config, validator)
}

func validateLDAPExtraAttributes(config *schema.Configuration, validator *schema.StructValidator) {
	for name, attr := range config.AuthenticationBackend.LDAP.Attributes.Extra {
		switch attr.ValueType {
		case authentication.ValueTypeString, authentication.ValueTypeInteger, authentication.ValueTypeBoolean:
			break
		case "":
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendExtraAttributeValueTypeMissing, name))
		default:
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendExtraAttributeValueType, name, attr.ValueType))
		}

		attribute := name

		if attr.Name != "" {
			attribute = attr.Name
		}

		if expression.IsReservedAttribute(attribute) {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendExtraAttributeReserved, name, attribute))
		}
	}
}

func validateLDAPGroupFilter(config *schema.Configuration, validator *schema.StructValidator) {
	if config.AuthenticationBackend.LDAP.GroupSearchMode == "" {
		config.AuthenticationBackend.LDAP.GroupSearchMode = schema.LDAPGroupSearchModeFilter
	}

	if !utils.IsStringInSlice(config.AuthenticationBackend.LDAP.GroupSearchMode, validLDAPGroupSearchModes) {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendOptionMustBeOneOf, "group_search_mode", utils.StringJoinOr(validLDAPGroupSearchModes), config.AuthenticationBackend.LDAP.GroupSearchMode))
	}

	pMemberOfDN, pMemberOfRDN := strings.Contains(config.AuthenticationBackend.LDAP.GroupsFilter, "{memberof:dn}"), strings.Contains(config.AuthenticationBackend.LDAP.GroupsFilter, "{memberof:rdn}")

	if config.AuthenticationBackend.LDAP.GroupSearchMode == schema.LDAPGroupSearchModeMemberOf {
		if !pMemberOfDN && !pMemberOfRDN {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterMissingPlaceholderGroupSearchMode, "groups_filter", utils.StringJoinOr([]string{"{memberof:rdn}", "{memberof:dn}"}), config.AuthenticationBackend.LDAP.GroupSearchMode))
		}
	}

	if pMemberOfDN && config.AuthenticationBackend.LDAP.Attributes.DistinguishedName == "" {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterMissingAttribute, "distinguished_name", utils.StringJoinOr([]string{"{memberof:dn}"})))
	}

	if (pMemberOfDN || pMemberOfRDN) && config.AuthenticationBackend.LDAP.Attributes.MemberOf == "" {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendFilterMissingAttribute, "member_of", utils.StringJoinOr([]string{"{memberof:rdn}", "{memberof:dn}"})))
	}
}

func validateLDAPAuthenticationBackendUserManagementObjectClasses(config *schema.Configuration, validator *schema.StructValidator) {
	if len(config.AuthenticationBackend.LDAP.UserManagement.UserObjectClasses) == 0 {
		switch config.AuthenticationBackend.LDAP.Implementation {
		case schema.LDAPImplementationRFC2307bis:
			config.AuthenticationBackend.LDAP.UserManagement.UserObjectClasses = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationRFC2307bis.UserManagement.UserObjectClasses
		case schema.LDAPImplementationActiveDirectory:
			config.AuthenticationBackend.LDAP.UserManagement.UserObjectClasses = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationActiveDirectory.UserManagement.UserObjectClasses
		default:
			validator.Push(errors.New(errFmtAuthBackendUserManagementUserObjectClassesRequiredForCustom))
		}
	}

	if len(config.AuthenticationBackend.LDAP.UserManagement.GroupObjectClasses) == 0 {
		switch config.AuthenticationBackend.LDAP.Implementation {
		case schema.LDAPImplementationRFC2307bis:
			config.AuthenticationBackend.LDAP.UserManagement.GroupObjectClasses = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationRFC2307bis.UserManagement.GroupObjectClasses
		case schema.LDAPImplementationActiveDirectory:
			config.AuthenticationBackend.LDAP.UserManagement.GroupObjectClasses = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationActiveDirectory.UserManagement.GroupObjectClasses
		default:
			validator.Push(errors.New(errFmtAuthBackendUserManagementGroupObjectClassesRequiredForCustom))
		}
	}
}

func validateLDAPAuthenticationBackendUserManagementRequiredAttributes(config *schema.Configuration, validator *schema.StructValidator) {
	if len(config.AuthenticationBackend.LDAP.UserManagement.RequiredAttributes) == 0 {
		return
	}

	supportedAttributes := getSupportedLDAPUserProfileAttributes(config.AuthenticationBackend.LDAP)

	for _, requiredAttr := range config.AuthenticationBackend.LDAP.UserManagement.RequiredAttributes {
		if !utils.IsStringInSlice(requiredAttr, supportedAttributes) {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendUserManagementRequiredAttributeNotSupported, requiredAttr))
		}
	}
}

// toSnakeCase converts a PascalCase string to snake_case.
func toSnakeCase(s string) string {
	var result strings.Builder

	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			result.WriteRune('_')
		}

		result.WriteRune(r)
	}

	return strings.ToLower(result.String())
}

// getFieldNamesFromStruct extracts field names in snake_case from a struct using reflection.
func getFieldNamesFromStruct(t reflect.Type) map[string]string {
	fieldMap := make(map[string]string)

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		if !field.IsExported() {
			continue
		}

		fieldMap[field.Name] = toSnakeCase(field.Name)
	}

	return fieldMap
}

// getSupportedLDAPUserProfileAttributes returns a list of all attributes that are supported based on the LDAP configuration's attribute mappings and extra attributes.
//
//nolint:gocyclo
func getSupportedLDAPUserProfileAttributes(config *schema.AuthenticationBackendLDAP) []string {
	var attributes []string

	if config.Attributes.Username != "" {
		attributes = append(attributes, "username")
	}

	if config.Attributes.DisplayName != "" {
		attributes = append(attributes, "display_name")
	}

	if config.Attributes.Mail != "" {
		attributes = append(attributes, "mail")
	}

	if config.Attributes.GivenName != "" {
		attributes = append(attributes, "given_name")
	}

	if config.Attributes.FamilyName != "" {
		attributes = append(attributes, "family_name")
	}

	if config.Attributes.MiddleName != "" {
		attributes = append(attributes, "middle_name")
	}

	if config.Attributes.Nickname != "" {
		attributes = append(attributes, "nickname")
	}

	if config.Attributes.Profile != "" {
		attributes = append(attributes, "profile")
	}

	if config.Attributes.Picture != "" {
		attributes = append(attributes, "picture")
	}

	if config.Attributes.Website != "" {
		attributes = append(attributes, "website")
	}

	if config.Attributes.Gender != "" {
		attributes = append(attributes, "gender")
	}

	if config.Attributes.Birthdate != "" {
		attributes = append(attributes, "birthdate")
	}

	if config.Attributes.ZoneInfo != "" {
		attributes = append(attributes, "zoneinfo")
	}

	if config.Attributes.Locale != "" {
		attributes = append(attributes, "locale")
	}

	if config.Attributes.PhoneNumber != "" {
		attributes = append(attributes, "phone_number")
	}

	if config.Attributes.PhoneExtension != "" {
		attributes = append(attributes, "phone_extension")
	}

	if config.Attributes.StreetAddress != "" {
		attributes = append(attributes, "address", "address.street_address")
	}

	if config.Attributes.Locality != "" {
		attributes = append(attributes, "address", "address.locality")
	}

	if config.Attributes.Region != "" {
		attributes = append(attributes, "address", "address.region")
	}

	if config.Attributes.PostalCode != "" {
		attributes = append(attributes, "address", "address.postal_code")
	}

	if config.Attributes.Country != "" {
		attributes = append(attributes, "address", "address.country")
	}

	if config.Attributes.MemberOf != "" || config.Attributes.GroupName != "" {
		attributes = append(attributes, "groups")
	}

	for name := range config.Attributes.Extra {
		attributes = append(attributes, name)
	}

	attributes = append(attributes, "password", "full_name")

	seen := make(map[string]bool)
	unique := make([]string, 0, len(attributes))

	for _, attr := range attributes {
		if !seen[attr] {
			seen[attr] = true
			unique = append(unique, attr)
		}
	}

	return unique
}

// getSupportedLDAPRDNTemplateFields returns a list of all fields that are supported in RDN templates
// based on the LDAP configuration's attribute mappings and extra attributes.
// Field names are derived from the ldapUserProfileExtended struct and converted to snake_case for template usage.
//
//nolint:gocyclo
func getSupportedLDAPRDNTemplateFields(config *schema.AuthenticationBackendLDAP) []string {
	var attributes []string

	// Map LDAP attribute configuration to template field names (snake_case versions of struct fields)
	// These correspond to fields in ldapUserProfileExtended and its embedded ldapUserProfile.
	if config.Attributes.Username != "" {
		attributes = append(attributes, "username")
	}

	if config.Attributes.DisplayName != "" {
		attributes = append(attributes, "display_name")
	}

	if config.Attributes.Mail != "" {
		attributes = append(attributes, "mail")
	}

	if config.Attributes.GivenName != "" {
		attributes = append(attributes, "given_name")
	}

	if config.Attributes.FamilyName != "" {
		attributes = append(attributes, "family_name")
	}

	if config.Attributes.MiddleName != "" {
		attributes = append(attributes, "middle_name")
	}

	if config.Attributes.Nickname != "" {
		attributes = append(attributes, "nickname")
	}

	if config.Attributes.Profile != "" {
		attributes = append(attributes, "profile")
	}

	if config.Attributes.Picture != "" {
		attributes = append(attributes, "picture")
	}

	if config.Attributes.Website != "" {
		attributes = append(attributes, "website")
	}

	if config.Attributes.Gender != "" {
		attributes = append(attributes, "gender")
	}

	if config.Attributes.Birthdate != "" {
		attributes = append(attributes, "birthdate")
	}

	if config.Attributes.ZoneInfo != "" {
		attributes = append(attributes, "zoneinfo")
	}

	if config.Attributes.Locale != "" {
		attributes = append(attributes, "locale")
	}

	if config.Attributes.PhoneNumber != "" {
		attributes = append(attributes, "phone_number")
	}

	if config.Attributes.PhoneExtension != "" {
		attributes = append(attributes, "phone_extension")
	}

	addressType := reflect.TypeOf(authentication.UserDetailsAddress{})
	addressFieldMap := getFieldNamesFromStruct(addressType)

	if config.Attributes.StreetAddress != "" {
		if addrField, exists := addressFieldMap["StreetAddress"]; exists {
			attributes = append(attributes, "address", "address."+addrField)
		}
	}

	if config.Attributes.Locality != "" {
		if addrField, exists := addressFieldMap["Locality"]; exists {
			attributes = append(attributes, "address", "address."+addrField)
		}
	}

	if config.Attributes.Region != "" {
		if addrField, exists := addressFieldMap["Region"]; exists {
			attributes = append(attributes, "address", "address."+addrField)
		}
	}

	if config.Attributes.PostalCode != "" {
		if addrField, exists := addressFieldMap["PostalCode"]; exists {
			attributes = append(attributes, "address", "address."+addrField)
		}
	}

	if config.Attributes.Country != "" {
		if addrField, exists := addressFieldMap["Country"]; exists {
			attributes = append(attributes, "address", "address."+addrField)
		}
	}

	if config.Attributes.MemberOf != "" || config.Attributes.GroupName != "" {
		attributes = append(attributes, "groups")
	}

	for name := range config.Attributes.Extra {
		attributes = append(attributes, name)
	}

	attributes = append(attributes, "password", "full_name")

	seen := make(map[string]bool)
	unique := make([]string, 0, len(attributes))

	for _, attr := range attributes {
		if !seen[attr] {
			seen[attr] = true
			unique = append(unique, attr)
		}
	}

	return unique
}

func validateLDAPAuthenticationBackendUserManagementRDNTemplate(config *schema.Configuration, validator *schema.StructValidator) {
	if config.AuthenticationBackend.LDAP.UserManagement.CreatedUsersRDNFormat == "" {
		return
	}

	tmpl, err := template.New("rdn").Delims("[[", "]]").Funcs(template.FuncMap{}).Parse(config.AuthenticationBackend.LDAP.UserManagement.CreatedUsersRDNFormat)
	if err != nil {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendUserManagementRDNTemplateInvalid, err))
		return
	}

	supportedFields := getSupportedLDAPRDNTemplateFields(config.AuthenticationBackend.LDAP)
	fields := extractTemplateFields(config.AuthenticationBackend.LDAP.UserManagement.CreatedUsersRDNFormat)

	// Get the base required attributes for the implementation.
	requiredAttributes := authentication.GetBaseRequiredAttributesForImplementation(config.AuthenticationBackend.LDAP.Implementation)
	requiredAttributes = append(requiredAttributes, config.AuthenticationBackend.LDAP.UserManagement.RequiredAttributes...)

	for _, field := range fields {
		if !utils.IsStringInSlice(field, supportedFields) {
			validator.Push(fmt.Errorf(errFmtLDAPAuthBackendUserManagementRDNTemplateFieldUnsupported, field))
		}

		if !utils.IsStringInSlice(field, requiredAttributes) {
			validator.Push(fmt.Errorf("authentication: ldap: user_management: created_users_rdn_format: field '%s' must be in required_attributes when used in RDN template", field))
		}
	}

	_ = tmpl
}

func validateLDAPAuthenticationBackendUserManagementRDNAttribute(config *schema.Configuration, validator *schema.StructValidator) {
	um := &config.AuthenticationBackend.LDAP.UserManagement

	if um.CreatedUsersRDNAttribute == "" {
		if um.CreatedUsersRDNFormat != "" {
			validator.Push(fmt.Errorf("authentication_backend: ldap: user_management: rdn_attribute must be set when using created_users_rdn_format"))

			return
		}

		if config.AuthenticationBackend.LDAP.Implementation == schema.LDAPImplementationActiveDirectory {
			um.CreatedUsersRDNAttribute = "cn"
		} else {
			um.CreatedUsersRDNAttribute = config.AuthenticationBackend.LDAP.Attributes.Username
		}
	}

	if um.CreatedUsersRDNAttribute != "" && !reLDAPAttributeName.MatchString(um.CreatedUsersRDNAttribute) {
		validator.Push(fmt.Errorf(errFmtLDAPAuthBackendUserManagementRDNAttributeInvalid, um.CreatedUsersRDNAttribute))
	}
}

// extractTemplateFields extracts field names from a Go template string.
func extractTemplateFields(tmplStr string) []string {
	var fields []string

	re := regexp.MustCompile(`\[\[\s*\.(\w+)\s*\]\]`)
	matches := re.FindAllStringSubmatch(tmplStr, -1)

	for _, match := range matches {
		if len(match) > 1 {
			fields = append(fields, match[1])
		}
	}

	return fields
}

func validateAuthenticationBackendPasswordChange(config *schema.Configuration, validator *schema.StructValidator) {
	name, clear := config.AuthenticationBackend.PasswordChange.RequiredAttribute, config.AuthenticationBackend.PasswordChange.ClearAttribute

	if name == "" {
		if clear != "" {
			validator.Push(errors.New(errFmtAuthBackendPasswordChangeClearAttributeRequired))
		}

		return
	}

	if config.AuthenticationBackend.PasswordChange.Disable {
		validator.Push(errors.New(errFmtAuthBackendPasswordChangeRequiredAttributeDisabled))

		return
	}

	if !isUserAttributeValid(name, config) {
		validator.Push(fmt.Errorf(errFmtAuthBackendPasswordChangeRequiredAttributeUnknown, name))
	} else if _, ok := config.Definitions.UserAttributes[name]; !ok {
		if attribute, found := getAuthenticationBackendExtraAttribute(name, config); !found || attribute.ValueType != authentication.ValueTypeBoolean || attribute.IsMultiValued() {
			validator.Push(fmt.Errorf(errFmtAuthBackendPasswordChangeRequiredAttributeNotBoolean, name))
		}
	}

	if _, found := getAuthenticationBackendExtraAttribute(clear, config); clear != "" && !found {
		validator.Push(fmt.Errorf(errFmtAuthBackendPasswordChangeClearAttributeUnknown, clear))
	}
}

func getAuthenticationBackendExtraAttribute(name string, config *schema.Configuration) (attribute schema.AuthenticationBackendExtraAttribute, found bool) {
	if config.AuthenticationBackend.File != nil {
		attribute, found = config.AuthenticationBackend.File.ExtraAttributes[name]

		return attribute, found
	}

	if config.AuthenticationBackend.LDAP != nil {
		for directory, properties := range config.AuthenticationBackend.LDAP.Attributes.Extra {
			if properties.Name == name || (properties.Name == "" && directory == name) {
				return properties.AuthenticationBackendExtraAttribute, true
			}
		}
	}

	return attribute, false
}
