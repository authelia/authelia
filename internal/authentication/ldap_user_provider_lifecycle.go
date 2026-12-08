// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"strconv"
	"strings"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/utils"
)

var ldapStartupCheckRetryDelay = time.Millisecond * 500

// Close implements the UserProvider interface.
func (p *LDAPUserProvider) Close() (err error) {
	return p.factory.Close()
}

// StartupCheck implements the startup check provider interface. Network errors are retried up to 19 times with a 500ms
// delay between attempts. Each attempt may block for up to the configured LDAP timeout per dial, and when pooling is
// enabled initialization dials every pooled client sequentially, so an unreachable server which does not actively
// refuse the connection can delay startup for a long time (up to roughly 19 * timeout, multiplied by the pool count when
// pooling is enabled) before the startup check fails.
func (p *LDAPUserProvider) StartupCheck() (err error) {
	var client LDAPExtendedClient

	for i := 0; i < 19; i++ {
		if i != 0 {
			time.Sleep(ldapStartupCheckRetryDelay)
		}

		if err = p.factory.Initialize(); err == nil {
			if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err == nil {
				break
			}
		}

		if !isLDAPNetworkError(err) {
			return err
		}

		p.log.WithError(err).WithField("attempt", i+1).Debug("Error occurred connecting to the LDAP server during the startup check")
	}

	if err != nil {
		return err
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	p.logStartupCheckDiscovery(client.Discovery())

	return nil
}

func (p *LDAPUserProvider) logStartupCheckDiscovery(discovery LDAPDiscovery) {
	version := none

	if discovery.LDAPVersion != nil {
		values := make([]string, 0, len(discovery.LDAPVersion))

		for _, v := range discovery.LDAPVersion {
			values = append(values, strconv.Itoa(v))
		}

		version = strings.Join(values, ", ")
	}

	controls, extensions, features, saslMechanisms := discovery.Strings()

	if discovery.Vendor.Name == ldapVendorNameMicrosoftCorporation {
		p.log.Debugf("LDAP Discovery. LDAP Version: %s; Controls: %s; Extensions: %s; Features: %s; SASL Mechanisms: %s; Vendor Name: %s; Domain Functionality Level: %d, Forest Functionality Level: %d", version, controls, extensions, features, saslMechanisms, discovery.Vendor.Name, discovery.Vendor.DomainFunctionalLevel, discovery.Vendor.ForestFunctionalLevel)
	} else {
		p.log.Debugf("LDAP Discovery. LDAP Version: %s; Controls: %s; Extensions: %s; Features: %s; SASL Mechanisms: %s; Vendor Name: %s; Vendor Version: %s", version, controls, extensions, features, saslMechanisms, discovery.Vendor.Name, discovery.Vendor.Version)
	}

	if discovery.Successful {
		if len(discovery.LDAPVersion) == 0 {
			p.log.Warn("The configured LDAP server does not advertise the version of LDAP it supports or does not advertise the version it supports correctly. This server is not supported.")
		} else if !utils.IsIntegerInSlice(3, discovery.LDAPVersion) {
			p.log.Warnf("The configured LDAP server advertises it supports %s but only LDAPv3 is supported. This server is not supported.", fmtLDAPVersions(discovery.LDAPVersion))
		}
	} else {
		p.log.Warn("The configured LDAP server does not support discovery via searching the RootDSE.")
	}

	if !discovery.Extensions.PwdModify && !p.passwordWritesDisabled &&
		p.config.Implementation != schema.LDAPImplementationActiveDirectory {
		p.log.Warn("Your LDAP server implementation may not support a method for password hashing " +
			"known to Authelia, it's strongly recommended you ensure your directory server hashes the password " +
			"attribute when users reset their password via Authelia.")
	}

	if discovery.Extensions.TLS && !p.config.StartTLS && p.config.Address.Scheme() == schema.AddressSchemeLDAP {
		p.log.WithField("address", p.config.Address.String()).Warn("Your LDAP Server advertises support for StartTLS but it is not being used. We strongly " +
			"recommend using the scheme 'ldaps://' or enabling the StartTLS option to secure connections with your " +
			"LDAP Server.")
	}
}

//nolint:gocyclo
func (p *LDAPUserProvider) parseDynamicUsersConfiguration() {
	p.config.UsersFilter = strings.ReplaceAll(p.config.UsersFilter, ldapPlaceholderDistinguishedNameAttribute, p.config.Attributes.DistinguishedName)
	p.config.UsersFilter = strings.ReplaceAll(p.config.UsersFilter, ldapPlaceholderUsernameAttribute, p.config.Attributes.Username)
	p.config.UsersFilter = strings.ReplaceAll(p.config.UsersFilter, ldapPlaceholderDisplayNameAttribute, p.config.Attributes.DisplayName)
	p.config.UsersFilter = strings.ReplaceAll(p.config.UsersFilter, ldapPlaceholderMailAttribute, p.config.Attributes.Mail)
	p.config.UsersFilter = strings.ReplaceAll(p.config.UsersFilter, ldapPlaceholderMemberOfAttribute, p.config.Attributes.MemberOf)

	p.log.Tracef("Dynamically generated users filter is %s", p.config.UsersFilter)

	if len(p.config.Attributes.Username) != 0 && !utils.IsStringInSlice(p.config.Attributes.Username, p.usersAttributes) {
		p.usersAttributes = append(p.usersAttributes, p.config.Attributes.Username)
		p.usersAttributesExtended = append(p.usersAttributesExtended, p.config.Attributes.Username)
	}

	if len(p.config.Attributes.Mail) != 0 && !utils.IsStringInSlice(p.config.Attributes.Mail, p.usersAttributes) {
		p.usersAttributes = append(p.usersAttributes, p.config.Attributes.Mail)
		p.usersAttributesExtended = append(p.usersAttributesExtended, p.config.Attributes.Mail)
	}

	if len(p.config.Attributes.DisplayName) != 0 && !utils.IsStringInSlice(p.config.Attributes.DisplayName, p.usersAttributes) {
		p.usersAttributes = append(p.usersAttributes, p.config.Attributes.DisplayName)
		p.usersAttributesExtended = append(p.usersAttributesExtended, p.config.Attributes.DisplayName)
	}

	if len(p.config.Attributes.MemberOf) != 0 {
		if !utils.IsStringInSlice(p.config.Attributes.MemberOf, p.usersAttributes) {
			p.usersAttributes = append(p.usersAttributes, p.config.Attributes.MemberOf)
			p.usersAttributesExtended = append(p.usersAttributesExtended, p.config.Attributes.MemberOf)
		}
	}

	attributesExtended := []string{
		p.config.Attributes.GivenName,
		p.config.Attributes.MiddleName,
		p.config.Attributes.FamilyName,
		p.config.Attributes.Nickname,
		p.config.Attributes.Gender,
		p.config.Attributes.Birthdate,
		p.config.Attributes.Website,
		p.config.Attributes.Profile,
		p.config.Attributes.Picture,
		p.config.Attributes.ZoneInfo,
		p.config.Attributes.Locale,
		p.config.Attributes.PhoneNumber,
		p.config.Attributes.PhoneExtension,
		p.config.Attributes.StreetAddress,
		p.config.Attributes.Locality,
		p.config.Attributes.Region,
		p.config.Attributes.PostalCode,
		p.config.Attributes.Country,
	}

	for _, attribute := range attributesExtended {
		if len(attribute) != 0 && !utils.IsStringInSlice(attribute, p.usersAttributesExtended) {
			p.usersAttributesExtended = append(p.usersAttributesExtended, attribute)
		}
	}

	for attribute := range p.config.Attributes.Extra {
		if !utils.IsStringInSlice(attribute, p.usersAttributesExtended) {
			p.usersAttributesExtended = append(p.usersAttributesExtended, attribute)
		}
	}

	if p.config.AdditionalUsersDN != "" {
		p.usersBaseDN = p.config.AdditionalUsersDN + "," + p.config.BaseDN
	} else {
		p.usersBaseDN = p.config.BaseDN
	}

	p.log.Tracef("Dynamically generated users BaseDN is %s", p.usersBaseDN)

	if strings.Contains(p.config.UsersFilter, ldapPlaceholderInput) {
		p.usersFilterReplacementInput = true
	}

	if strings.Contains(p.config.UsersFilter, ldapPlaceholderDateTimeGeneralized) {
		p.usersFilterReplacementDateTimeGeneralized = true
	}

	if strings.Contains(p.config.UsersFilter, ldapPlaceholderDateTimeUnixEpoch) {
		p.usersFilterReplacementDateTimeUnixEpoch = true
	}

	if strings.Contains(p.config.UsersFilter, ldapPlaceholderDateTimeMicrosoftNTTimeEpoch) {
		p.usersFilterReplacementDateTimeMicrosoftNTTimeEpoch = true
	}

	p.log.Tracef("Detected user filter replacements that need to be resolved per lookup are: %s=%v",
		ldapPlaceholderInput, p.usersFilterReplacementInput)
}

func (p *LDAPUserProvider) parseDynamicGroupsConfiguration() {
	p.config.GroupsFilter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderDistinguishedNameAttribute, p.config.Attributes.DistinguishedName)
	p.config.GroupsFilter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderUsernameAttribute, p.config.Attributes.Username)
	p.config.GroupsFilter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderDisplayNameAttribute, p.config.Attributes.DisplayName)
	p.config.GroupsFilter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderMailAttribute, p.config.Attributes.Mail)
	p.config.GroupsFilter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderMemberOfAttribute, p.config.Attributes.MemberOf)

	if len(p.config.Attributes.GroupName) != 0 && !utils.IsStringInSlice(p.config.Attributes.GroupName, p.groupsAttributes) {
		p.groupsAttributes = append(p.groupsAttributes, p.config.Attributes.GroupName)
	}

	if p.config.AdditionalGroupsDN != "" {
		p.groupsBaseDN = p.config.AdditionalGroupsDN + "," + p.config.BaseDN
	} else {
		p.groupsBaseDN = p.config.BaseDN
	}

	p.log.Tracef("Dynamically generated groups BaseDN is %s", p.groupsBaseDN)

	if strings.Contains(p.config.GroupsFilter, ldapPlaceholderInput) {
		p.groupsFilterReplacementInput = true
	}

	if strings.Contains(p.config.GroupsFilter, ldapPlaceholderUsername) {
		p.groupsFilterReplacementUsername = true
	}

	if strings.Contains(p.config.GroupsFilter, ldapPlaceholderDistinguishedName) {
		p.groupsFilterReplacementDN = true
	}

	if strings.Contains(p.config.GroupsFilter, ldapPlaceholderMemberOfDistinguishedName) {
		p.groupsFilterReplacementsMemberOfDN = true
	}

	if strings.Contains(p.config.GroupsFilter, ldapPlaceholderMemberOfRelativeDistinguishedName) {
		p.groupsFilterReplacementsMemberOfRDN = true
	}

	p.log.Tracef("Detected group filter replacements that need to be resolved per lookup are: input=%v, username=%v, dn=%v", p.groupsFilterReplacementInput, p.groupsFilterReplacementUsername, p.groupsFilterReplacementDN)
}
