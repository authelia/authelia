// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"text/template"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// UserAttribute describes one name of the user management attribute vocabulary. The configuration validator, the
// relative distinguished name template data, the user fields metadata, the update mask validation and the change log
// all use these names.
type UserAttribute struct {
	// Name is the name of the attribute.
	Name string

	// Metadata is the metadata advertised for the attribute by the user fields endpoint. It is nil when the attribute
	// is not advertised.
	Metadata *UserManagementAttributeMetadata

	// Address is true for the address subfields, which the providers name with the PrefixAttributeAddress prefix in
	// an update mask.
	Address bool

	// Maskable is true when the attribute may be named in an update mask.
	Maskable bool

	// RequiredFile is true when the file backend can check the attribute when it is a required attribute.
	RequiredFile bool

	// RequiredLDAP is true when the LDAP backend can check the attribute when it is a required attribute.
	RequiredLDAP bool

	// MappingLDAP returns the configured LDAP attribute the attribute is stored in. It is nil when the attribute does
	// not need a configured LDAP attribute.
	MappingLDAP func(attributes *schema.AuthenticationBackendLDAPAttributes) string

	// Value returns the single value of the attribute used in a relative distinguished name template. It is nil when
	// the attribute can't be used in one.
	Value func(user *UserDetailsExtended) string
}

// IsMappedLDAP returns true when the attribute is available with the given LDAP attribute mappings.
func (a UserAttribute) IsMappedLDAP(attributes *schema.AuthenticationBackendLDAPAttributes) bool {
	return a.MappingLDAP == nil || a.MappingLDAP(attributes) != ""
}

// UserAttributes is the user management attribute vocabulary.
var UserAttributes = []UserAttribute{
	{
		Name:         AttributeUsername,
		Metadata:     &UserManagementAttributeMetadata{Type: Text, Label: "Username"},
		RequiredFile: true,
		RequiredLDAP: true,
		MappingLDAP:  func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Username },
		Value:        func(u *UserDetailsExtended) string { return u.GetUsername() },
	},
	{
		Name:         AttributePassword,
		Metadata:     &UserManagementAttributeMetadata{Type: Password, Label: "Password"},
		RequiredFile: true,
		RequiredLDAP: true,
	},
	{
		Name:     AttributeGroups,
		Metadata: &UserManagementAttributeMetadata{Type: Groups, Multiple: true, Label: "Groups"},
		Maskable: true,
	},
	newUserAttribute(AttributeDisplayName, &UserManagementAttributeMetadata{Type: Text, Label: "Display Name"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.DisplayName },
		func(u *UserDetailsExtended) string { return u.GetDisplayName() }),
	newUserAttribute(AttributeGivenName, &UserManagementAttributeMetadata{Type: Text, Label: "First Name"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.GivenName },
		func(u *UserDetailsExtended) string { return u.GetGivenName() }),
	newUserAttribute(AttributeFamilyName, &UserManagementAttributeMetadata{Type: Text, Label: "Last Name"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.FamilyName },
		func(u *UserDetailsExtended) string { return u.GetFamilyName() }),
	newUserAttribute(AttributeMiddleName, &UserManagementAttributeMetadata{Type: Text, Label: "Middle Name"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.MiddleName },
		func(u *UserDetailsExtended) string { return u.GetMiddleName() }),
	newUserAttribute(AttributeNickname, &UserManagementAttributeMetadata{Type: Text, Label: "Nickname"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Nickname },
		func(u *UserDetailsExtended) string { return u.GetNickname() }),
	{
		Name:         AttributeCommonName,
		Maskable:     true,
		RequiredLDAP: true,
		Value:        func(u *UserDetailsExtended) string { return u.CommonName },
	},
	newUserAttribute(AttributeGender, &UserManagementAttributeMetadata{Type: Text, Label: "Gender"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Gender },
		func(u *UserDetailsExtended) string { return u.GetGender() }),
	newUserAttribute(AttributeBirthdate, &UserManagementAttributeMetadata{Type: Date, Label: "Birthdate"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Birthdate },
		func(u *UserDetailsExtended) string { return u.GetBirthdate() }),
	newUserAttribute(AttributeWebsite, &UserManagementAttributeMetadata{Type: URL, Label: "Website"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Website },
		func(u *UserDetailsExtended) string { return u.GetWebsite() }),
	newUserAttribute(AttributeProfile, &UserManagementAttributeMetadata{Type: URL, Label: "Profile"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Profile },
		func(u *UserDetailsExtended) string { return u.GetProfile() }),
	newUserAttribute(AttributePicture, &UserManagementAttributeMetadata{Type: URL, Label: "Picture"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Picture },
		func(u *UserDetailsExtended) string { return u.GetPicture() }),
	newUserAttribute(AttributeZoneInfo, &UserManagementAttributeMetadata{Type: Text, Label: "Timezone"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.ZoneInfo },
		func(u *UserDetailsExtended) string { return u.GetZoneInfo() }),
	newUserAttribute(AttributeLocale, &UserManagementAttributeMetadata{Type: Text, Label: "Locale"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Locale },
		func(u *UserDetailsExtended) string { return u.GetLocale() }),
	newUserAttribute(AttributePhoneNumber, &UserManagementAttributeMetadata{Type: Telephone, Label: "Phone"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.PhoneNumber },
		func(u *UserDetailsExtended) string { return u.GetPhoneNumber() }),
	newUserAttribute(AttributePhoneExtension, &UserManagementAttributeMetadata{Type: Text, Label: "Phone Ext."},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.PhoneExtension },
		func(u *UserDetailsExtended) string { return u.GetPhoneExtension() }),
	newUserAttribute(AttributeMail, &UserManagementAttributeMetadata{Type: Email, Label: "Email"},
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Mail },
		func(u *UserDetailsExtended) string {
			if emails := u.GetEmails(); len(emails) != 0 {
				return emails[0]
			}

			return ""
		}),
	newUserAddressAttribute(AttributeAddressStreetAddress, "Street",
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.StreetAddress },
		func(u *UserDetailsExtended) string { return u.GetStreetAddress() }),
	newUserAddressAttribute(AttributeAddressLocality, "City",
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Locality },
		func(u *UserDetailsExtended) string { return u.GetLocality() }),
	newUserAddressAttribute(AttributeAddressRegion, "State",
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Region },
		func(u *UserDetailsExtended) string { return u.GetRegion() }),
	newUserAddressAttribute(AttributeAddressPostalCode, "Zip",
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.PostalCode },
		func(u *UserDetailsExtended) string { return u.GetPostalCode() }),
	newUserAddressAttribute(AttributeAddressCountry, "Country",
		func(a *schema.AuthenticationBackendLDAPAttributes) string { return a.Country },
		func(u *UserDetailsExtended) string { return u.GetCountry() }),
}

// LookupUserAttribute returns the attribute of the user management attribute vocabulary with the given name.
func LookupUserAttribute(name string) (attribute UserAttribute, ok bool) {
	for _, attribute = range UserAttributes {
		if attribute.Name == name {
			return attribute, true
		}
	}

	return UserAttribute{}, false
}

// NewRDNTemplate parses a created users relative distinguished name format exactly as the LDAP provider does when it
// creates a user.
func NewRDNTemplate(format string) (*template.Template, error) {
	return template.New("rdn").Delims("[[", "]]").Option("missingkey=error").Parse(format)
}

func newUserAttribute(name string, metadata *UserManagementAttributeMetadata, mapping func(attributes *schema.AuthenticationBackendLDAPAttributes) string, value func(user *UserDetailsExtended) string) UserAttribute {
	return UserAttribute{
		Name:         name,
		Metadata:     metadata,
		Maskable:     true,
		RequiredFile: true,
		RequiredLDAP: true,
		MappingLDAP:  mapping,
		Value:        value,
	}
}

func newUserAddressAttribute(name, label string, mapping func(attributes *schema.AuthenticationBackendLDAPAttributes) string, value func(user *UserDetailsExtended) string) UserAttribute {
	attribute := newUserAttribute(name, &UserManagementAttributeMetadata{Type: Text, Label: label}, mapping, value)
	attribute.Address = true

	return attribute
}

func newAttributeMetadataMap() map[string]UserManagementAttributeMetadata {
	metadata := make(map[string]UserManagementAttributeMetadata, len(UserAttributes))

	for _, attribute := range UserAttributes {
		if attribute.Metadata != nil {
			metadata[attribute.Name] = *attribute.Metadata
		}
	}

	return metadata
}
