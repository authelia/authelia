// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"text/template"

	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/go-ldap/ldap/v3"
	"github.com/sirupsen/logrus"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/utils"
)

// LDAPUserProvider is a UserProvider that connects to LDAP servers like ActiveDirectory, OpenLDAP, OpenDJ, FreeIPA, etc.
type LDAPUserProvider struct {
	config  *schema.AuthenticationBackendLDAP
	log     *logrus.Logger
	factory LDAPClientFactory

	Management UserManagementProvider

	clock clock.Provider

	disableResetPassword bool

	// Dynamically generated users values.
	usersBaseDN                                        string
	usersAttributes                                    []string
	usersAttributesExtended                            []string
	usersFilterReplacementInput                        bool
	usersFilterReplacementDateTimeGeneralized          bool
	usersFilterReplacementDateTimeUnixEpoch            bool
	usersFilterReplacementDateTimeMicrosoftNTTimeEpoch bool

	// Dynamically generated groups values.
	groupsBaseDN                        string
	groupsAttributes                    []string
	groupsFilterReplacementInput        bool
	groupsFilterReplacementUsername     bool
	groupsFilterReplacementDN           bool
	groupsFilterReplacementsMemberOfDN  bool
	groupsFilterReplacementsMemberOfRDN bool

	groupsBatchOnce sync.Once
	groupsBatch     *ldapGroupsBatchPlan
}

// NewLDAPUserProvider creates a new instance of LDAPUserProvider with the StandardLDAPClientFactory.
func NewLDAPUserProvider(config schema.AuthenticationBackend, certs *x509.CertPool) (provider *LDAPUserProvider) {
	if config.LDAP.TLS == nil {
		config.LDAP.TLS = schema.DefaultLDAPAuthenticationBackendConfigurationImplementationCustom.TLS
	}

	var factory LDAPClientFactory

	if config.LDAP.Pooling.Enable {
		factory = NewPooledLDAPClientFactory(config.LDAP, certs, nil)
	} else {
		factory = NewStandardLDAPClientFactory(config.LDAP, certs, nil)
	}

	return NewLDAPUserProviderWithFactory(config.LDAP, config.PasswordReset.Disable, factory)
}

// NewLDAPUserProviderWithFactory creates a new instance of LDAPUserProvider with the specified LDAPClientFactory.
func NewLDAPUserProviderWithFactory(config *schema.AuthenticationBackendLDAP, disableResetPassword bool, factory LDAPClientFactory) (provider *LDAPUserProvider) {
	provider = &LDAPUserProvider{
		config:               config,
		log:                  logging.Logger(),
		factory:              factory,
		disableResetPassword: disableResetPassword,
		clock:                clock.New(),
	}

	provider.parseDynamicUsersConfiguration()
	provider.parseDynamicGroupsConfiguration()

	switch config.Implementation {
	case schema.LDAPImplementationActiveDirectory:
		provider.Management = newActiveDirectoryUserManagement(provider)
	case schema.LDAPImplementationRFC2307bis:
		fallthrough
	default:
		provider.Management = newRFC2307bisUserManagement(provider)
	}

	return provider
}

// ListGroups returns a list of all group names.
func (p *LDAPUserProvider) ListGroups() ([]string, error) {
	if p.Management == nil {
		return nil, fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.ListGroups()
}

// DeleteGroup deletes a group.
func (p *LDAPUserProvider) DeleteGroup(group string) error {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	if err := p.Management.DeleteGroup(group); err != nil {
		return fmt.Errorf("unable to delete group '%s': %w", group, err)
	}

	return nil
}

// AddGroup creates a new group.
func (p *LDAPUserProvider) AddGroup(newGroup string) error {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.AddGroup(newGroup)
}

// BuildUserDN constructs the full distinguished name for a user based on the configured CreatedUsersDN and CreatedUsersRDNFormat.
func (p *LDAPUserProvider) BuildUserDN(userData *UserDetailsExtended) (string, error) {
	baseDN := p.usersBaseDN
	if p.config.UserManagement.CreatedUsersDN != "" {
		baseDN = p.config.UserManagement.CreatedUsersDN + "," + p.usersBaseDN
	}

	var (
		rdn string
		err error
	)

	if p.config.UserManagement.CreatedUsersRDNFormat != "" {
		rdn, err = p.BuildRDNFromTemplate(userData)
		if err != nil {
			return "", fmt.Errorf("failed to build RDN from template for user '%s': %w", userData.GetUsername(), err)
		}
	} else {
		attribute := p.config.UserManagement.CreatedUsersRDNAttribute
		if attribute == "" {
			attribute = p.config.Attributes.Username
		}

		rdn = fmt.Sprintf("%s=%s", attribute, ldap.EscapeDN(userData.GetUsername()))
	}

	return fmt.Sprintf("%s,%s", rdn, baseDN), nil
}

// BuildGroupDN constructs the full distinguished name for a group based on the configured CreatedGroupsDN.
func (p *LDAPUserProvider) BuildGroupDN(groupName string) string {
	baseDN := p.groupsBaseDN
	if p.config.UserManagement.CreatedGroupsDN != "" {
		baseDN = p.config.UserManagement.CreatedGroupsDN + "," + p.groupsBaseDN
	}

	rdn := fmt.Sprintf("%s=%s", p.config.Attributes.GroupName, ldap.EscapeDN(groupName))

	return fmt.Sprintf("%s,%s", rdn, baseDN)
}

// BuildRDNFromTemplate executes the configured RDN template using the user's data.
//
//nolint:gocyclo
func (p *LDAPUserProvider) BuildRDNFromTemplate(userData *UserDetailsExtended) (string, error) {
	if p.config.UserManagement.CreatedUsersRDNFormat == "" {
		return "", fmt.Errorf("no RDN format template configured")
	}

	tmpl, err := template.New("rdn").Delims("[[", "]]").Parse(p.config.UserManagement.CreatedUsersRDNFormat)
	if err != nil {
		return "", fmt.Errorf("failed to parse RDN template: %w", err)
	}

	data := make(map[string]interface{})

	if userData.GetUsername() != "" {
		data["username"] = userData.GetUsername()
	}

	if userData.GetDisplayName() != "" {
		data["display_name"] = userData.GetDisplayName()
	}

	if userData.GetGivenName() != "" {
		data["given_name"] = userData.GetGivenName()
	}

	if userData.GetFamilyName() != "" {
		data["family_name"] = userData.GetFamilyName()
	}

	if userData.MiddleName != "" {
		data["middle_name"] = userData.MiddleName
	}

	if userData.Nickname != "" {
		data["nickname"] = userData.Nickname
	}

	if userData.CommonName != "" {
		data["common_name"] = userData.CommonName
	}

	if userData.GetProfile() != "" {
		data["profile"] = userData.GetProfile()
	}

	if userData.GetPicture() != "" {
		data["picture"] = userData.GetPicture()
	}

	if userData.GetWebsite() != "" {
		data["website"] = userData.GetWebsite()
	}

	if userData.Gender != "" {
		data["gender"] = userData.Gender
	}

	if userData.Birthdate != "" {
		data["birthdate"] = userData.Birthdate
	}

	if userData.GetLocale() != "" {
		data["locale"] = userData.GetLocale()
	}

	if userData.ZoneInfo != "" {
		data["zoneinfo"] = userData.ZoneInfo
	}

	if userData.PhoneNumber != "" {
		data["phone_number"] = userData.PhoneNumber
	}

	if userData.PhoneExtension != "" {
		data["phone_extension"] = userData.PhoneExtension
	}

	if len(userData.GetEmails()) > 0 {
		data["emails"] = userData.GetEmails()[0]
	}

	if userData.Address != nil {
		if userData.Address.StreetAddress != "" {
			data["street_address"] = userData.Address.StreetAddress
		}

		if userData.Address.Locality != "" {
			data["locality"] = userData.Address.Locality
		}

		if userData.Address.Region != "" {
			data["region"] = userData.Address.Region
		}

		if userData.Address.PostalCode != "" {
			data["postal_code"] = userData.Address.PostalCode
		}

		if userData.Address.Country != "" {
			data["country"] = userData.Address.Country
		}
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute RDN template: %w", err)
	}

	rdnValue := strings.TrimSpace(buf.String())
	if rdnValue == "" {
		return "", fmt.Errorf("RDN template produced empty result")
	}

	rdnAttr := p.config.UserManagement.CreatedUsersRDNAttribute

	return fmt.Sprintf("%s=%s", rdnAttr, ldap.EscapeDN(rdnValue)), nil
}

// UpdateUserWithMask updates the fields of a user identified by updateMask.
func (p *LDAPUserProvider) UpdateUserWithMask(username string, userData *UserDetailsExtended, updateMask []string) (err error) {
	return p.Management.UpdateUserWithMask(username, userData, updateMask)
}

// AddUser creates a new user.
func (p *LDAPUserProvider) AddUser(userData *UserDetailsExtended) error {
	return p.Management.AddUser(userData)
}

// DeleteUser deletes a user.
func (p *LDAPUserProvider) DeleteUser(username string) error {
	return p.Management.DeleteUser(username)
}

// IsExtraAttribute returns true if fieldName is a configured extra attribute.
func (p *LDAPUserProvider) IsExtraAttribute(fieldName string) bool {
	for key, extraAttr := range p.config.Attributes.Extra {
		attrName := extraAttr.Name
		if attrName == "" {
			attrName = key
		}

		if attrName == fieldName {
			return true
		}
	}

	return false
}

// GetSupportedAttributes returns the attributes supported for user creation and update.
func (p *LDAPUserProvider) GetSupportedAttributes() map[string]UserManagementAttributeMetadata {
	return p.Management.GetSupportedAttributes()
}

// GetRequiredAttributes returns the attributes required to create a user.
func (p *LDAPUserProvider) GetRequiredAttributes() []string {
	return p.Management.GetRequiredAttributes()
}

// ValidateUserData validates the userDetails struct contains all the required fields for new users.
func (p *LDAPUserProvider) ValidateUserData(userData *UserDetailsExtended) error {
	return p.Management.ValidateUserData(userData)
}

// ValidatePartialUpdate validates data for partial updates (PATCH with field mask).
func (p *LDAPUserProvider) ValidatePartialUpdate(userData *UserDetailsExtended, updateMask []string) error {
	return p.Management.ValidatePartialUpdate(userData, updateMask)
}

// CheckUserPassword checks if provided password matches for the given user.
func (p *LDAPUserProvider) CheckUserPassword(username string, password string) (valid bool, err error) {
	var (
		client, uclient LDAPExtendedClient
		profile         *ldapUserProfile
	)

	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return false, err
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if profile, err = p.getUserProfile(client, username); err != nil {
		return false, err
	}

	if uclient, err = p.factory.GetClient(WithUsername(profile.DN), WithPassword(password)); err != nil {
		if p.config.Implementation == schema.LDAPImplementationActiveDirectory && ldapIsActiveDirectoryPasswordChangeRequired(err) {
			return false, fmt.Errorf("%w: %v", ErrPasswordChangeRequired, err)
		}

		return false, fmt.Errorf("authentication failed. Cause: %w", err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(uclient); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	return true, nil
}

// GetDetails retrieve the users basic information.
func (p *LDAPUserProvider) GetDetails(username string) (details *UserDetails, err error) {
	var (
		client  LDAPExtendedClient
		profile *ldapUserProfile
	)

	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return nil, err
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if profile, err = p.getUserProfile(client, username); err != nil {
		return nil, err
	}

	var (
		groups []string
	)

	if groups, err = p.getUserGroups(client, username, profile); err != nil {
		return nil, err
	}

	return &UserDetails{
		Username:    profile.Username,
		DisplayName: profile.DisplayName,
		Emails:      profile.Emails,
		Groups:      groups,
	}, nil
}

// GetUser returns the extended user details for a given username.
func (p *LDAPUserProvider) GetUser(username string) (details *UserDetailsExtended, err error) {
	if details, err = p.GetDetailsExtended(username); err != nil {
		return nil, err
	}

	ldapDeleteEmptyStringExtra(details.Extra)

	return details, nil
}

// GetDetailsCached is used to get a user's information from the cache if available. The LDAP provider has no cache so
// this is identical to GetDetails.
func (p *LDAPUserProvider) GetDetailsCached(username string) (details *UserDetails, err error) {
	return p.GetDetails(username)
}

// GetDetailsExtended retrieves the UserDetailsExtended values.
func (p *LDAPUserProvider) GetDetailsExtended(username string) (details *UserDetailsExtended, err error) {
	var (
		client  LDAPExtendedClient
		profile *ldapUserProfileExtended
	)

	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return nil, err
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if profile, err = p.getUserProfileExtended(client, username); err != nil {
		return nil, err
	}

	var (
		groups []string
	)

	if groups, err = p.getUserGroups(client, username, profile.ldapUserProfile); err != nil {
		return nil, err
	}

	details = &UserDetailsExtended{
		GivenName:      profile.GivenName,
		FamilyName:     profile.FamilyName,
		MiddleName:     profile.MiddleName,
		Nickname:       profile.Nickname,
		Gender:         profile.Gender,
		Birthdate:      profile.Birthdate,
		ZoneInfo:       profile.ZoneInfo,
		PhoneNumber:    profile.PhoneNumber,
		PhoneExtension: profile.PhoneExtension,
		Address:        profile.Address,
		UserDetails: &UserDetails{
			Username:    profile.Username,
			DisplayName: profile.DisplayName,
			Emails:      profile.Emails,
			Groups:      groups,
		},
		Extra: profile.Extra,
	}

	var (
		uri    *url.URL
		locale language.Tag
	)

	if profile.Profile != "" {
		if uri, err = parseAttributeURI(username, "profile", p.config.Attributes.Profile, profile.Profile); err != nil {
			return nil, err
		} else {
			details.Profile = uri
		}
	}

	if profile.Picture != "" {
		if uri, err = parseAttributeURI(username, "picture", p.config.Attributes.Picture, profile.Picture); err != nil {
			return nil, err
		} else {
			details.Picture = uri
		}
	}

	if profile.Website != "" {
		if uri, err = parseAttributeURI(username, "website", p.config.Attributes.Website, profile.Website); err != nil {
			return nil, err
		} else {
			details.Website = uri
		}
	}

	if profile.Locale != "" {
		if locale, err = language.Parse(profile.Locale); err != nil {
			return nil, fmt.Errorf("error occurred parsing user details for '%s': failed to parse the locale attribute '%s' with value '%s': %w", username, p.config.Attributes.Locale, profile.Locale, err)
		} else {
			details.Locale = &locale
		}
	}

	return details, nil
}

// ListUsers returns the extended user details for all users.
func (p *LDAPUserProvider) ListUsers() (users []UserDetailsExtended, err error) {
	var client LDAPExtendedClient
	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return nil, fmt.Errorf("failed to connect to LDAP server: %w", err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	request := ldap.NewSearchRequest(
		p.usersBaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		0, 0, false,
		p.resolveAllUsersFilter(),
		p.usersAttributesExtended,
		nil,
	)

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("attr", request.Attributes).
		WithField("scope", request.Scope).
		WithField("deref", request.DerefAliases).
		Trace("Performing search for all users (extended)")

	var result *ldap.SearchResult

	if result, err = p.searchWithPaging(client, request); err != nil {
		return nil, fmt.Errorf("failed to search for users: %w", err)
	}

	profiles := make([]*ldapUserProfileExtended, len(result.Entries))

	for i, entry := range result.Entries {
		if profiles[i], err = p.getUserProfileResultToProfileExtended(entry.GetAttributeValue(p.config.Attributes.Username), entry); err != nil {
			return nil, fmt.Errorf("failed to process user entry '%s': %w", entry.DN, err)
		}

		ldapDeleteEmptyStringExtra(profiles[i].Extra)
	}

	var groups [][]string

	if groups, err = p.listUsersGroups(client, profiles); err != nil {
		return nil, fmt.Errorf("failed to get groups for users: %w", err)
	}

	users = make([]UserDetailsExtended, 0, len(profiles))

	for i, profile := range profiles {
		users = append(users, *p.listUsersDetails(profile, groups[i]))
	}

	return users, nil
}

// listUsersDetails builds the UserDetailsExtended for a profile in the same way as the GetDetailsExtended method, except
// that values which cannot be parsed are skipped with a warning.
func (p *LDAPUserProvider) listUsersDetails(profile *ldapUserProfileExtended, groups []string) (userDetails *UserDetailsExtended) {
	userDetails = &UserDetailsExtended{
		GivenName:      profile.GivenName,
		FamilyName:     profile.FamilyName,
		MiddleName:     profile.MiddleName,
		Nickname:       profile.Nickname,
		Gender:         profile.Gender,
		Birthdate:      profile.Birthdate,
		ZoneInfo:       profile.ZoneInfo,
		PhoneNumber:    profile.PhoneNumber,
		PhoneExtension: profile.PhoneExtension,
		Address:        profile.Address,
		UserDetails: &UserDetails{
			Username:    profile.Username,
			DisplayName: profile.DisplayName,
			Emails:      profile.Emails,
			Groups:      groups,
		},
		Extra: profile.Extra,
	}

	var (
		uri    *url.URL
		locale language.Tag
		err    error
	)

	if profile.Profile != "" {
		if uri, err = parseAttributeURI(profile.Username, "profile", p.config.Attributes.Profile, profile.Profile); err != nil {
			p.log.WithError(err).Warnf("Failed to parse profile URL for user: %s", profile.Username)
		} else {
			userDetails.Profile = uri
		}
	}

	if profile.Picture != "" {
		if uri, err = parseAttributeURI(profile.Username, "picture", p.config.Attributes.Picture, profile.Picture); err != nil {
			p.log.WithError(err).Warnf("Failed to parse picture URL for user: %s", profile.Username)
		} else {
			userDetails.Picture = uri
		}
	}

	if profile.Website != "" {
		if uri, err = parseAttributeURI(profile.Username, "website", p.config.Attributes.Website, profile.Website); err != nil {
			p.log.WithError(err).Warnf("Failed to parse website URL for user: %s", profile.Username)
		} else {
			userDetails.Website = uri
		}
	}

	if profile.Locale != "" {
		if locale, err = language.Parse(profile.Locale); err != nil {
			p.log.WithError(err).Warnf("Failed to parse locale for user '%s': %s", profile.Username, profile.Locale)
		} else {
			userDetails.Locale = &locale
		}
	}

	return userDetails
}

// listUsersGroups returns the groups of all of the given profiles, aligned with the profiles slice. When the groups
// filter can be batched it performs a single group search and maps each group back to the profiles it belongs to,
// otherwise it performs the group search of each profile.
func (p *LDAPUserProvider) listUsersGroups(client LDAPExtendedClient, profiles []*ldapUserProfileExtended) (groups [][]string, err error) {
	groups = make([][]string, len(profiles))

	if len(profiles) == 0 {
		return groups, nil
	}

	plan := p.groupsBatchPlan()

	if !plan.batchable {
		return p.listUsersGroupsPerUser(client, profiles)
	}

	request := ldap.NewSearchRequest(
		p.groupsBaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		0, 0, false, p.resolveAllGroupsFilter(), plan.attributes, nil,
	)

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("attributes", request.Attributes).
		WithField("scope", request.Scope).
		WithField("deref", request.DerefAliases).
		WithField("mode", p.config.GroupSearchMode).
		Trace("Performing group search for all users")

	var result *ldap.SearchResult

	if result, err = p.searchWithPaging(client, request); err != nil {
		return nil, err
	}

	if plan.ranged(result) {
		p.log.Debug("Performing the group search of each user as the server returned a ranged member attribute")

		return p.listUsersGroupsPerUser(client, profiles)
	}

	matcher := newLDAPGroupMembershipMatcher(plan, profiles)

	for _, entry := range result.Entries {
		if plan.memberof && len(entry.Attributes) == 0 {
			continue
		}

		var group string

		if group = p.getUserGroupFromEntry(entry); len(group) == 0 {
			continue
		}

		for i, member := range matcher.members(entry) {
			if member {
				groups[i] = append(groups[i], group)
			}
		}
	}

	return groups, nil
}

func (p *LDAPUserProvider) listUsersGroupsPerUser(client LDAPExtendedClient, profiles []*ldapUserProfileExtended) (groups [][]string, err error) {
	groups = make([][]string, len(profiles))

	for i, profile := range profiles {
		if groups[i], err = p.getUserGroups(client, profile.Username, profile.ldapUserProfile); err != nil {
			return nil, err
		}
	}

	return groups, nil
}

func (p *LDAPUserProvider) groupsBatchPlan() *ldapGroupsBatchPlan {
	p.groupsBatchOnce.Do(func() {
		p.groupsBatch = p.newGroupsBatchPlan()
	})

	return p.groupsBatch
}

// newGroupsBatchPlan decides whether the groups filter can be resolved for every user by a single search. It can when
// every user placeholder is the whole value of an equality match which is not negated, and no AND combines two terms
// which contain user placeholders. The {memberof:rdn} placeholder in filter mode and an unknown mode cannot be batched.
func (p *LDAPUserProvider) newGroupsBatchPlan() (plan *ldapGroupsBatchPlan) {
	plan = &ldapGroupsBatchPlan{attributes: append([]string{}, p.groupsAttributes...)}

	switch p.config.GroupSearchMode {
	case "memberof":
		if p.groupsFilterReplacementInput || p.groupsFilterReplacementUsername || p.groupsFilterReplacementDN {
			return plan
		}

		plan.batchable, plan.memberof, plan.memberOf = true, true, true

		return plan
	case "", "filter":
		if p.groupsFilterReplacementsMemberOfRDN {
			return plan
		}
	default:
		return plan
	}

	filter := strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderInput, ldapGroupsBatchSentinelUsername)
	filter = strings.ReplaceAll(filter, ldapPlaceholderUsername, ldapGroupsBatchSentinelUsername)
	filter = strings.ReplaceAll(filter, ldapPlaceholderDistinguishedName, ldapGroupsBatchSentinelDN)
	filter = strings.ReplaceAll(filter, ldapPlaceholderMemberOfDistinguishedName, strings.Repeat(fmt.Sprintf("(%s=%s)", p.config.Attributes.DistinguishedName, ldapGroupsBatchSentinelMemberOf), 2))

	packet, err := ldap.CompileFilter(filter)
	if err != nil {
		return plan
	}

	if !plan.shape(packet) {
		return &ldapGroupsBatchPlan{attributes: plan.attributes}
	}

	plan.batchable = true
	plan.all = !plan.memberOf && len(plan.attributesDN) == 0 && len(plan.attributesUsername) == 0

	for _, attribute := range append(append([]string{}, plan.attributesDN...), plan.attributesUsername...) {
		if !utils.IsStringInSliceFold(attribute, plan.attributes) {
			plan.attributes = append(plan.attributes, attribute)
		}
	}

	return plan
}

type ldapGroupsBatchPlan struct {
	batchable, memberof, memberOf, all bool

	attributes, attributesDN, attributesUsername []string
}

// shape records the attributes compared to user placeholders and returns true only for the filter shapes which can be
// batched: a filter without user placeholders, a placeholder equality, an OR of placeholder equalities, or an AND of
// exactly one of the latter two with any number of terms without user placeholders. The {memberof:dn} placeholder is
// substituted as two terms, as it expands to one term per memberOf value, so it is only accepted directly inside an OR.
func (plan *ldapGroupsBatchPlan) shape(packet *ber.Packet) bool {
	if !ldapGroupsBatchContainsSentinel(packet) {
		return true
	}

	switch packet.Tag {
	case ldap.FilterAnd:
		n := 0

		for _, child := range packet.Children {
			if !ldapGroupsBatchContainsSentinel(child) {
				continue
			}

			n++

			if n > 1 || (!plan.equality(child) && !plan.or(child)) {
				return false
			}
		}

		return true
	case ldap.FilterOr:
		return plan.or(packet)
	default:
		return plan.equality(packet)
	}
}

// or returns true if the packet is an OR whose children are all placeholder equalities.
func (plan *ldapGroupsBatchPlan) or(packet *ber.Packet) bool {
	if packet.Tag != ldap.FilterOr {
		return false
	}

	for _, child := range packet.Children {
		if !plan.equality(child) {
			return false
		}
	}

	return true
}

// equality returns true if the packet is an equality match whose whole value is a user placeholder.
func (plan *ldapGroupsBatchPlan) equality(packet *ber.Packet) bool {
	if packet.Tag != ldap.FilterEqualityMatch {
		return false
	}

	attribute := packet.Children[0].Data.String()

	switch packet.Children[1].Data.String() {
	case ldapGroupsBatchSentinelDN:
		plan.attributesDN = ldapAppendFold(plan.attributesDN, attribute)
	case ldapGroupsBatchSentinelUsername:
		plan.attributesUsername = ldapAppendFold(plan.attributesUsername, attribute)
	case ldapGroupsBatchSentinelMemberOf:
		plan.memberOf = true
	default:
		return false
	}

	return true
}

// ranged returns true if any entry carries a ranged member attribute, such as member;range=0-1499, which means the
// directory did not return every member of the group.
func (plan *ldapGroupsBatchPlan) ranged(result *ldap.SearchResult) bool {
	for _, entry := range result.Entries {
		for _, attr := range entry.Attributes {
			for _, attribute := range append(append([]string{}, plan.attributesDN...), plan.attributesUsername...) {
				if strings.HasPrefix(strings.ToLower(attr.Name), strings.ToLower(attribute)+";range=") {
					return true
				}
			}
		}
	}

	return false
}

func ldapAppendFold(values []string, value string) []string {
	if utils.IsStringInSliceFold(value, values) {
		return values
	}

	return append(values, value)
}

func ldapGroupsBatchContainsSentinel(packet *ber.Packet) bool {
	data := packet.Bytes()

	return bytes.Contains(data, []byte(ldapGroupsBatchSentinelDN)) || bytes.Contains(data, []byte(ldapGroupsBatchSentinelUsername)) || bytes.Contains(data, []byte(ldapGroupsBatchSentinelMemberOf))
}

type ldapGroupMembershipMatcher struct {
	plan *ldapGroupsBatchPlan
	size int

	byDN, byUsername, byMemberOf map[string][]int
}

func newLDAPGroupMembershipMatcher(plan *ldapGroupsBatchPlan, profiles []*ldapUserProfileExtended) (matcher *ldapGroupMembershipMatcher) {
	matcher = &ldapGroupMembershipMatcher{
		plan:       plan,
		size:       len(profiles),
		byDN:       map[string][]int{},
		byUsername: map[string][]int{},
		byMemberOf: map[string][]int{},
	}

	for i, profile := range profiles {
		ldapIndexAppend(matcher.byDN, profile.DN, i)
		ldapIndexAppend(matcher.byUsername, profile.Username, i)

		for _, dn := range profile.MemberOf {
			ldapIndexAppend(matcher.byMemberOf, dn, i)
		}
	}

	return matcher
}

// members returns which profiles, by index, are members of the group entry.
func (m *ldapGroupMembershipMatcher) members(entry *ldap.Entry) (members []bool) {
	members = make([]bool, m.size)

	if m.plan.all {
		for i := range members {
			members[i] = true
		}
	}

	if m.plan.memberOf {
		ldapMarkMembers(members, m.byMemberOf, entry.DN)
	}

	for _, attribute := range m.plan.attributesDN {
		ldapMarkMembers(members, m.byDN, entry.GetEqualFoldAttributeValues(attribute)...)
	}

	for _, attribute := range m.plan.attributesUsername {
		ldapMarkMembers(members, m.byUsername, entry.GetEqualFoldAttributeValues(attribute)...)
	}

	return members
}

func ldapIndexAppend(index map[string][]int, value string, i int) {
	key := strings.ToLower(value)

	index[key] = append(index[key], i)
}

func ldapMarkMembers(members []bool, index map[string][]int, values ...string) {
	for _, value := range values {
		for _, i := range index[strings.ToLower(value)] {
			members[i] = true
		}
	}
}

// GetDetailsExtendedCached is used to get a user's extended information from the cache if available. The LDAP provider
// has no cache so this is identical to GetDetailsExtended.
func (p *LDAPUserProvider) GetDetailsExtendedCached(username string) (details *UserDetailsExtended, err error) {
	return p.GetDetailsExtended(username)
}

// UpdatePassword update the password of the given user.
func (p *LDAPUserProvider) UpdatePassword(username, password string) (err error) {
	var (
		client  LDAPExtendedClient
		profile *ldapUserProfile
	)

	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return fmt.Errorf("unable to update password. Cause: %w", err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if profile, err = p.getUserProfile(client, username); err != nil {
		return fmt.Errorf("unable to update password. Cause: %w", err)
	}

	if err = p.setPassword(client, profile, username, "", password); err != nil {
		return fmt.Errorf("unable to update password. Cause: %w", err)
	}

	return nil
}

// ChangePassword is used to change a user's password but requires their old password to be successfully verified.
func (p *LDAPUserProvider) ChangePassword(username, oldPassword string, newPassword string) (err error) {
	var (
		client  LDAPExtendedClient
		profile *ldapUserProfile
	)

	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return fmt.Errorf("unable to update password for user '%s'. Cause: %w", username, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if profile, err = p.getUserProfile(client, username); err != nil {
		return fmt.Errorf("unable to update password for user '%s'. Cause: %w", username, err)
	}

	userPasswordOk, err := p.CheckUserPassword(username, oldPassword)

	switch {
	case err == nil:
		break
	case errors.Is(err, ErrPasswordChangeRequired):
		userPasswordOk = true
	default:
		if getLDAPResultCode(err) == ldap.LDAPResultInvalidCredentials {
			return ErrIncorrectPassword
		}

		return err
	}

	if !userPasswordOk {
		return ErrIncorrectPassword
	}

	if oldPassword == newPassword {
		return ErrPasswordWeak
	}

	if err = p.setPassword(client, profile, username, oldPassword, newPassword); err != nil {
		if errorCode := getLDAPResultCode(err); errorCode != -1 {
			switch errorCode {
			case ldap.LDAPResultInvalidCredentials,
				ldap.LDAPResultInappropriateAuthentication:
				return fmt.Errorf("%w: %v", ErrIncorrectPassword, err)
			case ldap.LDAPResultConstraintViolation,
				ldap.LDAPResultObjectClassViolation,
				ldap.ErrorEmptyPassword,
				ldap.LDAPResultUnwillingToPerform:
				return fmt.Errorf("%w: %v", ErrPasswordWeak, err)
			default:
				return fmt.Errorf("%w: %v", ErrOperationFailed, err)
			}
		}

		return fmt.Errorf("%w: %v", ErrOperationFailed, err)
	}

	return nil
}

// getGroupDN searches the groups base DN subtree and returns the actual distinguished name of a group by name.
func (p *LDAPUserProvider) getGroupDN(client LDAPExtendedClient, groupName, objectClassFilter string) (string, error) {
	searchRequest := ldap.NewSearchRequest(
		p.groupsBaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		1, 0, false,
		fmt.Sprintf("(&%s(%s=%s))", objectClassFilter, p.config.Attributes.GroupName, ldap.EscapeFilter(groupName)),
		[]string{"dn"},
		nil,
	)

	result, err := p.search(client, searchRequest)
	if err != nil {
		return "", fmt.Errorf("error searching for group '%s': %w", groupName, err)
	}

	if len(result.Entries) == 0 {
		return "", fmt.Errorf("group '%s' not found: %w", groupName, ErrGroupNotFound)
	}

	return result.Entries[0].DN, nil
}

// ClearExtraAttribute implements the UserProvider interface.
func (p *LDAPUserProvider) ClearExtraAttribute(username string, attribute string) (err error) {
	var name string

	if name, err = p.resolveExtraAttribute(attribute); err != nil {
		return err
	}

	var (
		client  LDAPExtendedClient
		profile *ldapUserProfile
	)

	if client, err = p.factory.GetClient(WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return fmt.Errorf("unable to clear attribute '%s' for user '%s'. Cause: %w", attribute, username, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if profile, err = p.getUserProfile(client, username); err != nil {
		return fmt.Errorf("unable to clear attribute '%s' for user '%s'. Cause: %w", attribute, username, err)
	}

	modifyRequest := ldap.NewModifyRequest(profile.DN, nil)

	modifyRequest.Delete(name, nil)

	if err = p.modify(client, modifyRequest); err != nil {
		if getLDAPResultCode(err) == ldap.LDAPResultNoSuchAttribute {
			return nil
		}

		return fmt.Errorf("unable to clear attribute '%s' for user '%s'. Cause: %w", attribute, username, err)
	}

	return nil
}

func (p *LDAPUserProvider) resolveExtraAttribute(attribute string) (name string, err error) {
	for directory, properties := range p.config.Attributes.Extra {
		if properties.Name == attribute || (properties.Name == "" && directory == attribute) {
			return directory, nil
		}
	}

	return "", fmt.Errorf("unable to clear attribute '%s' as it is not a configured extra attribute", attribute)
}

func (p *LDAPUserProvider) setPassword(client LDAPExtendedClient, profile *ldapUserProfile, username, oldPassword, newPassword string) (err error) {
	var controls []ldap.Control

	switch {
	case client.Discovery().Controls.MsftPwdPolHints:
		controls = append(controls, &controlMsftServerPolicyHints{ldapOIDControlMsftServerPolicyHints})
	case client.Discovery().Controls.MsftPwdPolHintsDeprecated:
		controls = append(controls, &controlMsftServerPolicyHints{ldapOIDControlMsftServerPolicyHintsDeprecated})
	}

	switch {
	case p.config.Implementation == schema.LDAPImplementationActiveDirectory:
		var value string

		modifyRequest := ldap.NewModifyRequest(profile.DN, controls)

		if value, err = encodingUTF16LittleEndian.NewEncoder().String(fmt.Sprintf("\"%s\"", newPassword)); err != nil {
			return fmt.Errorf("error occurred encoding new password for user '%s': %w", username, err)
		}

		modifyRequest.Replace(ldapAttributeUnicodePwd, []string{value})

		return p.modify(client, modifyRequest)
	case client.Discovery().Extensions.PwdModify:
		pwdModifyRequest := ldap.NewPasswordModifyRequest(
			profile.DN,
			oldPassword,
			newPassword,
		)

		return p.pwdModify(client, pwdModifyRequest)
	default:
		modifyRequest := ldap.NewModifyRequest(profile.DN, controls)
		modifyRequest.Replace(ldapAttributeUserPassword, []string{newPassword})

		return p.modify(client, modifyRequest)
	}
}

func (p *LDAPUserProvider) search(client LDAPExtendedClient, request *ldap.SearchRequest) (result *ldap.SearchResult, err error) {
	start := p.clock.Now()

	result, err = client.Search(request)
	if err != nil {
		var e *ldap.Error

		if !errors.As(err, &e) {
			return nil, err
		}

		switch e.ResultCode {
		case ldap.LDAPResultReferral:
			if !p.config.PermitReferrals {
				return nil, err
			}
		default:
			return nil, err
		}
	}

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed LDAP search")

	if !p.config.PermitReferrals || result == nil || len(result.Referrals) == 0 {
		return result, nil
	}

	if err = p.searchReferrals(request, result); err != nil {
		return nil, err
	}

	return result, nil
}

func (p *LDAPUserProvider) searchReferral(referral string, request *ldap.SearchRequest, searchResult *ldap.SearchResult) (err error) {
	var (
		client LDAPExtendedClient
		result *ldap.SearchResult
	)

	if client, err = p.factory.GetClient(WithAddress(referral), WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %w", referral, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	start := p.clock.Now()

	result, err = client.Search(request)
	if err != nil {
		return fmt.Errorf("error occurred performing search on referred LDAP server '%s': %w", referral, err)
	}

	p.log.
		WithField("referral", referral).
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed LDAP search on referred server")

	for i := 0; i < len(result.Entries); i++ {
		if !ldapEntriesContainsEntry(result.Entries[i], searchResult.Entries) {
			searchResult.Entries = append(searchResult.Entries, result.Entries[i])
		}
	}

	return nil
}

func (p *LDAPUserProvider) searchReferrals(request *ldap.SearchRequest, result *ldap.SearchResult) (err error) {
	for i := 0; i < len(result.Referrals); i++ {
		if err = p.searchReferral(result.Referrals[i], request, result); err != nil {
			return err
		}
	}

	return nil
}

func (p *LDAPUserProvider) searchWithPaging(client LDAPExtendedClient, request *ldap.SearchRequest) (result *ldap.SearchResult, err error) {
	start := p.clock.Now()

	if result, err = client.SearchWithPaging(ldapCopySearchRequest(request), ldapSearchPagingSize); err != nil {
		var e *ldap.Error

		if !errors.As(err, &e) || e.ResultCode != ldap.LDAPResultReferral || !p.config.PermitReferrals {
			return nil, err
		}
	}

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("paging_size", ldapSearchPagingSize).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed paged LDAP search")

	if !p.config.PermitReferrals || result == nil || len(result.Referrals) == 0 {
		return result, nil
	}

	for _, referral := range result.Referrals {
		if err = p.searchReferralWithPaging(referral, request, result); err != nil {
			return nil, err
		}
	}

	return result, nil
}

func (p *LDAPUserProvider) searchReferralWithPaging(referral string, request *ldap.SearchRequest, searchResult *ldap.SearchResult) (err error) {
	var (
		client LDAPExtendedClient
		result *ldap.SearchResult
	)

	if client, err = p.factory.GetClient(WithAddress(referral), WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); err != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %w", referral, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(client); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	start := p.clock.Now()

	if result, err = client.SearchWithPaging(ldapCopySearchRequest(request), ldapSearchPagingSize); err != nil {
		return fmt.Errorf("error occurred performing search on referred LDAP server '%s': %w", referral, err)
	}

	p.log.
		WithField("referral", referral).
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("paging_size", ldapSearchPagingSize).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed paged LDAP search on referred server")

	for _, entry := range result.Entries {
		if !ldapEntriesContainsEntry(entry, searchResult.Entries) {
			searchResult.Entries = append(searchResult.Entries, entry)
		}
	}

	return nil
}

// ldapCopySearchRequest returns a copy of a search request with its own controls slice, as paging adds a control with
// the paging cookie to the request it is given.
func ldapCopySearchRequest(request *ldap.SearchRequest) *ldap.SearchRequest {
	c := *request

	c.Controls = append([]ldap.Control(nil), request.Controls...)

	return &c
}

func (p *LDAPUserProvider) getUserProfile(client LDAPExtendedClient, username string) (profile *ldapUserProfile, err error) {
	request := ldap.NewSearchRequest(
		p.usersBaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		1, 0, false, p.resolveUsersFilter(username), p.usersAttributes, nil,
	)

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("attr", request.Attributes).
		WithField("scope", request.Scope).
		WithField("deref", request.DerefAliases).
		Trace("Performing user search")

	var result *ldap.SearchResult

	if result, err = p.search(client, request); err != nil {
		return nil, fmt.Errorf("cannot find user DN of user '%s'. Cause: %w", username, err)
	}

	if len(result.Entries) == 0 {
		return nil, ErrUserNotFound
	}

	if len(result.Entries) > 1 {
		return nil, fmt.Errorf("there were %d users found when searching for '%s' but there should only be 1", len(result.Entries), username)
	}

	return p.getUserProfileResultToProfile(username, result.Entries[0])
}

func (p *LDAPUserProvider) getUserProfileResultToProfile(username string, entry *ldap.Entry) (profile *ldapUserProfile, err error) {
	userProfile := ldapUserProfile{
		DN:          entry.DN,
		Emails:      getValuesFromEntry(entry, p.config.Attributes.Mail),
		DisplayName: getValueFromEntry(entry, p.config.Attributes.DisplayName),
		MemberOf:    getValuesFromEntry(entry, p.config.Attributes.MemberOf),
	}

	attrUsername := getValuesFromEntry(entry, p.config.Attributes.Username)

	switch n := len(attrUsername); n {
	case 1:
		userProfile.Username = attrUsername[0]

		if p.config.Attributes.Username == p.config.Attributes.DisplayName && userProfile.DisplayName == "" {
			userProfile.DisplayName = attrUsername[0]
		}

		if p.config.Attributes.Username == p.config.Attributes.Mail && len(userProfile.Emails) == 0 {
			userProfile.Emails = []string{attrUsername[0]}
		}
	case 0:
		return nil, fmt.Errorf("user '%s' must have value for attribute '%s'",
			username, p.config.Attributes.Username)
	default:
		return nil, fmt.Errorf("user '%s' has %d values for attribute '%s' but the attribute must be a single value attribute",
			username, n, p.config.Attributes.Username)
	}

	if userProfile.Username == "" {
		return nil, fmt.Errorf("user '%s' must have value for attribute '%s'",
			username, p.config.Attributes.Username)
	}

	if userProfile.DN == "" {
		return nil, fmt.Errorf("user '%s' must have a distinguished name but the result returned an empty distinguished name", username)
	}

	return &userProfile, nil
}

func (p *LDAPUserProvider) getUserProfileExtended(client LDAPExtendedClient, username string) (profile *ldapUserProfileExtended, err error) {
	request := ldap.NewSearchRequest(
		p.usersBaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		1, 0, false, p.resolveUsersFilter(username), p.usersAttributesExtended, nil,
	)

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("attr", request.Attributes).
		WithField("scope", request.Scope).
		WithField("deref", request.DerefAliases).
		Trace("Performing extended user search")

	var result *ldap.SearchResult

	if result, err = p.search(client, request); err != nil {
		return nil, fmt.Errorf("cannot find user DN of user '%s'. Cause: %w", username, err)
	}

	if len(result.Entries) == 0 {
		return nil, ErrUserNotFound
	}

	if len(result.Entries) > 1 {
		return nil, fmt.Errorf("there were %d users found when searching for '%s' but there should only be 1", len(result.Entries), username)
	}

	return p.getUserProfileResultToProfileExtended(username, result.Entries[0])
}

func (p *LDAPUserProvider) getUserProfileResultToProfileExtended(username string, entry *ldap.Entry) (profile *ldapUserProfileExtended, err error) {
	base, err := p.getUserProfileResultToProfile(username, entry)
	if err != nil {
		return nil, err
	}

	userProfile := ldapUserProfileExtended{
		GivenName:       getValueFromEntry(entry, p.config.Attributes.GivenName),
		FamilyName:      getValueFromEntry(entry, p.config.Attributes.FamilyName),
		MiddleName:      getValueFromEntry(entry, p.config.Attributes.MiddleName),
		Nickname:        getValueFromEntry(entry, p.config.Attributes.Nickname),
		Profile:         getValueFromEntry(entry, p.config.Attributes.Profile),
		Picture:         getValueFromEntry(entry, p.config.Attributes.Picture),
		Website:         getValueFromEntry(entry, p.config.Attributes.Website),
		Gender:          getValueFromEntry(entry, p.config.Attributes.Gender),
		Birthdate:       getValueFromEntry(entry, p.config.Attributes.Birthdate),
		ZoneInfo:        getValueFromEntry(entry, p.config.Attributes.ZoneInfo),
		Locale:          getValueFromEntry(entry, p.config.Attributes.Locale),
		PhoneNumber:     getValueFromEntry(entry, p.config.Attributes.PhoneNumber),
		PhoneExtension:  getValueFromEntry(entry, p.config.Attributes.PhoneExtension),
		Extra:           map[string]any{},
		ldapUserProfile: base,
	}

	street, locality, region, postcode, country := getValueFromEntry(entry, p.config.Attributes.StreetAddress), getValueFromEntry(entry, p.config.Attributes.Locality), getValueFromEntry(entry, p.config.Attributes.Region), getValueFromEntry(entry, p.config.Attributes.PostalCode), getValueFromEntry(entry, p.config.Attributes.Country)

	if street != "" || locality != "" || region != "" || postcode != "" || country != "" {
		userProfile.Address = &UserDetailsAddress{
			StreetAddress: street,
			Locality:      locality,
			Region:        region,
			PostalCode:    postcode,
			Country:       country,
		}
	}

	var attr any

	for attribute, properties := range p.config.Attributes.Extra {
		if attr, err = getExtraValueFromEntry(entry, attribute, properties); err != nil {
			return nil, err
		}

		if attr == nil {
			continue
		}

		if len(properties.Name) == 0 {
			userProfile.Extra[attribute] = attr
		} else {
			userProfile.Extra[properties.Name] = attr
		}
	}

	return &userProfile, nil
}

func (p *LDAPUserProvider) getUserGroups(client LDAPExtendedClient, username string, profile *ldapUserProfile) (groups []string, err error) {
	request := ldap.NewSearchRequest(
		p.groupsBaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		0, 0, false, p.resolveGroupsFilter(username, profile), p.groupsAttributes, nil,
	)

	p.log.
		WithField("base_dn", request.BaseDN).
		WithField("filter", request.Filter).
		WithField("attributes", request.Attributes).
		WithField("scope", request.Scope).
		WithField("deref", request.DerefAliases).
		WithField("mode", p.config.GroupSearchMode).
		Trace("Performing group search")

	switch p.config.GroupSearchMode {
	case "", "filter":
		return p.getUserGroupsRequestFilter(client, username, profile, request)
	case "memberof":
		return p.getUserGroupsRequestMemberOf(client, username, profile, request)
	default:
		return nil, fmt.Errorf("could not perform group search with mode '%s' as it's unknown", p.config.GroupSearchMode)
	}
}

func (p *LDAPUserProvider) getUserGroupsRequestFilter(client LDAPExtendedClient, username string, _ *ldapUserProfile, request *ldap.SearchRequest) (groups []string, err error) {
	var result *ldap.SearchResult

	if result, err = p.search(client, request); err != nil {
		return nil, fmt.Errorf("unable to retrieve groups of user '%s'. Cause: %w", username, err)
	}

	for _, entry := range result.Entries {
		if group := p.getUserGroupFromEntry(entry); len(group) != 0 {
			groups = append(groups, group)
		}
	}

	return groups, nil
}

func (p *LDAPUserProvider) getUserGroupsRequestMemberOf(client LDAPExtendedClient, username string, profile *ldapUserProfile, request *ldap.SearchRequest) (groups []string, err error) {
	var result *ldap.SearchResult

	if result, err = p.search(client, request); err != nil {
		return nil, fmt.Errorf("unable to retrieve groups of user '%s'. Cause: %w", username, err)
	}

	for _, entry := range result.Entries {
		if len(entry.Attributes) == 0 {
			p.log.
				WithField("dn", entry.DN).
				WithField("attributes", request.Attributes).
				WithField("mode", "memberof").
				Trace("Skipping Group as the server did not return any requested attributes")

			continue
		}

		if !utils.IsStringInSliceFold(entry.DN, profile.MemberOf) {
			p.log.
				WithField("dn", entry.DN).
				WithField("mode", "memberof").
				Trace("Skipping Group as it doesn't match the users memberof entries")

			continue
		}

		if group := p.getUserGroupFromEntry(entry); len(group) != 0 {
			groups = append(groups, group)
		}
	}

	return groups, nil
}

func (p *LDAPUserProvider) getUserGroupFromEntry(entry *ldap.Entry) string {
attributes:
	for _, attr := range entry.Attributes {
		switch strings.ToLower(attr.Name) {
		case strings.ToLower(p.config.Attributes.GroupName):
			switch len(attr.Values) {
			case 0:
				p.log.
					WithField("dn", entry.DN).
					WithField("attribute", attr.Name).
					Trace("Group skipped as the server returned a null attribute")
			case 1:
				switch len(attr.Values[0]) {
				case 0:
					p.log.
						WithField("dn", entry.DN).
						WithField("attribute", attr.Name).
						Trace("Skipping group as the configured group name attribute had no value")

				default:
					return attr.Values[0]
				}
			default:
				p.log.
					WithField("dn", entry.DN).
					WithField("attribute", attr.Name).
					Trace("Group skipped as the server returned a multi-valued attribute but it should be a single-valued attribute")
			}

			break attributes
		}
	}

	return ""
}

// resolveAllUsersFilter returns the configured users filter with the input placeholder replaced by a wildcard so it
// matches every user the filter permits.
func (p *LDAPUserProvider) resolveAllUsersFilter() (filter string) {
	filter = strings.ReplaceAll(p.config.UsersFilter, ldapPlaceholderInput, "*")

	if p.usersFilterReplacementDateTimeGeneralized {
		filter = strings.ReplaceAll(filter, ldapPlaceholderDateTimeGeneralized, p.clock.Now().UTC().Format(ldapGeneralizedTimeDateTimeFormat))
	}

	if p.usersFilterReplacementDateTimeUnixEpoch {
		filter = strings.ReplaceAll(filter, ldapPlaceholderDateTimeUnixEpoch, strconv.Itoa(int(p.clock.Now().Unix())))
	}

	if p.usersFilterReplacementDateTimeMicrosoftNTTimeEpoch {
		filter = strings.ReplaceAll(filter, ldapPlaceholderDateTimeMicrosoftNTTimeEpoch, strconv.FormatUint(utils.UnixNanoTimeToMicrosoftNTEpoch(p.clock.Now().UnixNano()), 10))
	}

	p.log.Tracef("Computed all users filter is %s", filter)

	return filter
}

// resolveAllGroupsFilter returns the configured groups filter with every user placeholder replaced by a wildcard so it
// matches the groups of every user.
func (p *LDAPUserProvider) resolveAllGroupsFilter() (filter string) {
	filter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderInput, "*")
	filter = strings.ReplaceAll(filter, ldapPlaceholderUsername, "*")
	filter = strings.ReplaceAll(filter, ldapPlaceholderDistinguishedName, "*")
	filter = strings.ReplaceAll(filter, ldapPlaceholderMemberOfDistinguishedName, fmt.Sprintf("(%s=*)", p.config.Attributes.DistinguishedName))
	filter = strings.ReplaceAll(filter, ldapPlaceholderMemberOfRelativeDistinguishedName, ldapBaseObjectFilter)

	p.log.Tracef("Computed all groups filter is %s", filter)

	return filter
}

func (p *LDAPUserProvider) resolveUsersFilter(input string) (filter string) {
	filter = p.config.UsersFilter

	if p.usersFilterReplacementInput {
		// The {input} placeholder is replaced by the username input.
		filter = strings.ReplaceAll(filter, ldapPlaceholderInput, ldap.EscapeFilter(input))
	}

	if p.usersFilterReplacementDateTimeGeneralized {
		filter = strings.ReplaceAll(filter, ldapPlaceholderDateTimeGeneralized, p.clock.Now().UTC().Format(ldapGeneralizedTimeDateTimeFormat))
	}

	if p.usersFilterReplacementDateTimeUnixEpoch {
		filter = strings.ReplaceAll(filter, ldapPlaceholderDateTimeUnixEpoch, strconv.Itoa(int(p.clock.Now().Unix())))
	}

	if p.usersFilterReplacementDateTimeMicrosoftNTTimeEpoch {
		filter = strings.ReplaceAll(filter, ldapPlaceholderDateTimeMicrosoftNTTimeEpoch, strconv.FormatUint(utils.UnixNanoTimeToMicrosoftNTEpoch(p.clock.Now().UnixNano()), 10))
	}

	p.log.Tracef("Detected user filter is %s", filter)

	return filter
}

func (p *LDAPUserProvider) resolveGroupsFilter(input string, profile *ldapUserProfile) (filter string) {
	filter = p.config.GroupsFilter

	if p.groupsFilterReplacementInput {
		// The {input} placeholder is replaced by the users username input.
		filter = strings.ReplaceAll(p.config.GroupsFilter, ldapPlaceholderInput, ldap.EscapeFilter(input))
	}

	if profile != nil {
		if p.groupsFilterReplacementUsername {
			filter = strings.ReplaceAll(filter, ldapPlaceholderUsername, ldap.EscapeFilter(profile.Username))
		}

		if p.groupsFilterReplacementDN {
			filter = strings.ReplaceAll(filter, ldapPlaceholderDistinguishedName, ldap.EscapeFilter(profile.DN))
		}
	}

	if p.groupsFilterReplacementsMemberOfDN {
		sep := fmt.Sprintf(")(%s=", p.config.Attributes.DistinguishedName)
		values := make([]string, len(profile.MemberOf))

		for i, memberof := range profile.MemberOf {
			values[i] = ldap.EscapeFilter(memberof)
		}

		filter = strings.ReplaceAll(filter, ldapPlaceholderMemberOfDistinguishedName, fmt.Sprintf("(%s=%s)", p.config.Attributes.DistinguishedName, strings.Join(values, sep)))
	}

	if p.groupsFilterReplacementsMemberOfRDN {
		values := make([]string, len(profile.MemberOf))

		for i, memberof := range profile.MemberOf {
			values[i] = ldap.EscapeFilter(strings.SplitN(memberof, ",", 2)[0])
		}

		filter = strings.ReplaceAll(filter, ldapPlaceholderMemberOfRelativeDistinguishedName, fmt.Sprintf("(%s)", strings.Join(values, ")(")))
	}

	p.log.Tracef("Computed groups filter is %s", filter)

	return filter
}

func (p *LDAPUserProvider) modify(client LDAPExtendedClient, modifyRequest *ldap.ModifyRequest) (err error) {
	var result *ldap.ModifyResult

	start := p.clock.Now()

	result, err = client.ModifyWithResult(modifyRequest)
	if err != nil {
		var e *ldap.Error

		if !errors.As(err, &e) {
			return err
		}

		switch e.ResultCode {
		case ldap.LDAPResultReferral:
			if !p.config.PermitReferrals {
				return err
			}
		default:
			return err
		}
	}

	p.log.
		WithField("dn", modifyRequest.DN).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed LDAP modify")

	if !p.config.PermitReferrals || result == nil || len(result.Referral) == 0 {
		return nil
	}

	p.log.Debugf("Attempting Modify on referred URL %s", result.Referral)

	var (
		clientRef LDAPExtendedClient
		errRef    error
	)
	if clientRef, errRef = p.factory.GetClient(WithAddress(result.Referral), WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); errRef != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %+v. Original Error: %w", result.Referral, errRef, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(clientRef); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if errRef = clientRef.Modify(modifyRequest); errRef != nil {
		return fmt.Errorf("error occurred performing modify on referred LDAP server '%s': %+v. Original Error: %w", result.Referral, errRef, err)
	}

	return nil
}

func (p *LDAPUserProvider) add(client LDAPExtendedClient, addRequest *ldap.AddRequest) (err error) {
	start := p.clock.Now()

	if err = client.Add(addRequest); err != nil {
		var e *ldap.Error

		if !errors.As(err, &e) {
			return err
		}

		switch e.ResultCode {
		case ldap.LDAPResultReferral:
			if !p.config.PermitReferrals {
				return err
			}
		default:
			return err
		}
	}

	p.log.
		WithField("dn", addRequest.DN).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed LDAP add")

	if err == nil {
		return nil
	}

	referral, ok := ldapGetReferral(err)
	if !ok {
		return err
	}

	p.log.Debugf("Attempting Add on referred URL %s", referral)

	var (
		clientRef LDAPExtendedClient
		errRef    error
	)
	if clientRef, errRef = p.factory.GetClient(WithAddress(referral), WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); errRef != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %+v. Original Error: %w", referral, errRef, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(clientRef); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if errRef = clientRef.Add(addRequest); errRef != nil {
		return fmt.Errorf("error occurred performing add on referred LDAP server '%s': %+v. Original Error: %w", referral, errRef, err)
	}

	return nil
}

func (p *LDAPUserProvider) del(client LDAPExtendedClient, delRequest *ldap.DelRequest) (err error) {
	start := p.clock.Now()

	if err = client.Del(delRequest); err != nil {
		var e *ldap.Error

		if !errors.As(err, &e) {
			return err
		}

		switch e.ResultCode {
		case ldap.LDAPResultReferral:
			if !p.config.PermitReferrals {
				return err
			}
		default:
			return err
		}
	}

	p.log.
		WithField("dn", delRequest.DN).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed LDAP delete")

	if err == nil {
		return nil
	}

	referral, ok := ldapGetReferral(err)
	if !ok {
		return err
	}

	p.log.Debugf("Attempting Delete on referred URL %s", referral)

	var (
		clientRef LDAPExtendedClient
		errRef    error
	)
	if clientRef, errRef = p.factory.GetClient(WithAddress(referral), WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); errRef != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %+v. Original Error: %w", referral, errRef, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(clientRef); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if errRef = clientRef.Del(delRequest); errRef != nil {
		return fmt.Errorf("error occurred performing delete on referred LDAP server '%s': %+v. Original Error: %w", referral, errRef, err)
	}

	return nil
}

func (p *LDAPUserProvider) pwdModify(client LDAPExtendedClient, pwdModifyRequest *ldap.PasswordModifyRequest) (err error) {
	var result *ldap.PasswordModifyResult

	start := p.clock.Now()

	result, err = client.PasswordModify(pwdModifyRequest)
	if err != nil {
		var e *ldap.Error

		if !errors.As(err, &e) {
			return err
		}

		switch e.ResultCode {
		case ldap.LDAPResultReferral:
			if !p.config.PermitReferrals {
				return err
			}
		default:
			return err
		}
	}

	p.log.
		WithField("dn", pwdModifyRequest.UserIdentity).
		WithField("rtt", p.clock.Now().Sub(start)).
		Trace("Performed LDAP password modify")

	if !p.config.PermitReferrals || result == nil || len(result.Referral) == 0 {
		return nil
	}

	p.log.Debugf("Attempting PwdModify ExOp (1.3.6.1.4.1.4203.1.11.1) on referred URL %s", result.Referral)

	var (
		clientRef LDAPExtendedClient
		errRef    error
	)
	if clientRef, errRef = p.factory.GetClient(WithAddress(result.Referral), WithPermitUnauthenticatedBind(p.config.PermitUnauthenticatedBind)); errRef != nil {
		return fmt.Errorf("error occurred connecting to referred LDAP server '%s': %+v. Original Error: %w", result.Referral, errRef, err)
	}

	defer func() {
		if err := p.factory.ReleaseClient(clientRef); err != nil {
			p.log.WithError(err).Warn("Error occurred releasing the LDAP client")
		}
	}()

	if _, errRef = clientRef.PasswordModify(pwdModifyRequest); errRef != nil {
		return fmt.Errorf("error occurred performing password modify on referred LDAP server '%s': %+v. Original Error: %w", result.Referral, errRef, err)
	}

	return nil
}

func parseAttributeURI(username, attributeName, attribute, value string) (uri *url.URL, err error) {
	if uri, err = url.ParseRequestURI(value); err == nil {
		if uri.Scheme != "http" && uri.Scheme != "https" {
			err = fmt.Errorf("invalid URL scheme '%s' for the attribute", uri.Scheme)
		}
	}

	if err != nil {
		if attributeName == "" {
			return nil, fmt.Errorf("error occurred parsing user details for '%s': failed to parse the '%s' attribute with value '%s': %w", username, attribute, value, err)
		}

		return nil, fmt.Errorf("error occurred parsing user details for '%s': failed to parse the '%s' ('%s') attribute with value '%s': %w", username, attribute, attributeName, value, err)
	}

	return uri, nil
}
