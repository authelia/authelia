// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"encoding/json"
	"net/mail"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"
)

func TestUserDetails_Addresses(t *testing.T) {
	details := &UserDetails{}

	assert.Equal(t, []mail.Address(nil), details.Addresses())

	details = &UserDetails{
		DisplayName: "Example",
		Emails:      []string{"abc@123.com"},
	}

	assert.Equal(t, []mail.Address{{Name: "Example", Address: "abc@123.com"}}, details.Addresses())

	details = &UserDetails{
		DisplayName: "Example",
		Emails:      []string{"abc@123.com", "two@apple.com"},
	}

	assert.Equal(t, []mail.Address{{Name: "Example", Address: "abc@123.com"}, {Name: "Example", Address: "two@apple.com"}}, details.Addresses())

	details = &UserDetails{
		DisplayName: "",
		Emails:      []string{"abc@123.com"},
	}

	assert.Equal(t, []mail.Address{{Address: "abc@123.com"}}, details.Addresses())
}

func TestUserDetailsExtended_Addresses(t *testing.T) {
	testCases := []struct {
		Name     string
		have     *UserDetailsExtended
		expected []mail.Address
	}{
		{
			Name: "ShouldReturnNilForNilReceiver",
		},
		{
			Name: "ShouldReturnNilForNilUserDetails",
			have: &UserDetailsExtended{},
		},
		{
			Name:     "ShouldReturnAddresses",
			have:     &UserDetailsExtended{UserDetails: &UserDetails{DisplayName: "Example", Emails: []string{"abc@123.com", "two@apple.com"}}},
			expected: []mail.Address{{Name: "Example", Address: "abc@123.com"}, {Name: "Example", Address: "two@apple.com"}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.have.Addresses())
		})
	}
}

func TestUserDetails_Address(t *testing.T) {
	assert.Equal(t, mail.Address{}, (&UserDetails{DisplayName: "Example"}).Address())
	assert.Equal(t, mail.Address{Name: "Example", Address: "abc@123.com"}, (&UserDetails{DisplayName: "Example", Emails: []string{"abc@123.com", "two@apple.com"}}).Address())
	assert.Equal(t, mail.Address{Address: "abc@123.com"}, (&UserDetails{Emails: []string{"abc@123.com"}}).Address())
}

func TestLevel_String(t *testing.T) {
	assert.Equal(t, "one_factor", OneFactor.String())
	assert.Equal(t, "two_factor", TwoFactor.String())
	assert.Equal(t, "not_authenticated", NotAuthenticated.String())
	assert.Equal(t, "invalid", Level(-1).String())
}

func TestUserDetails(t *testing.T) {
	testCases := []struct {
		name        string
		have        *UserDetails
		username    string
		displayname string
		groups      []string
		emails      []string
	}{
		{
			"ShouldHandleDefaultValues",
			&UserDetails{},
			"",
			"",
			nil,
			nil,
		},
		{
			"ShouldHandleAllValues",
			&UserDetails{
				Username:    "john",
				DisplayName: "john smith",
				Emails:      []string{"john@example.com"},
				Groups:      []string{"jgroup"},
			},
			"john",
			"john smith",
			[]string{"jgroup"},
			[]string{"john@example.com"},
		},
		{
			"ShouldHandleSpecialCharacters",
			&UserDetails{
				Username:    "john.o'connor",
				DisplayName: "John O'Connor-Smith",
				Emails:      []string{"john@example.com", "john.oconnor@example.com"},
				Groups:      []string{"admin", "users"},
			},
			"john.o'connor",
			"John O'Connor-Smith",
			[]string{"admin", "users"},
			[]string{"john@example.com", "john.oconnor@example.com"},
		},
		{
			"ShouldHandleEmptyGroups",
			&UserDetails{
				Username:    "jane",
				DisplayName: "Jane Doe",
				Emails:      []string{"jane@example.com"},
				Groups:      []string{},
			},
			"jane",
			"Jane Doe",
			[]string{},
			[]string{"jane@example.com"},
		},
		{
			"ShouldHandleUnicodeDisplayName",
			&UserDetails{
				Username:    "zhang",
				DisplayName: "张三",
				Emails:      []string{"zhang@example.com"},
				Groups:      []string{"users"},
			},
			"zhang",
			"张三",
			[]string{"users"},
			[]string{"zhang@example.com"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.username, tc.have.GetUsername())
			assert.Equal(t, tc.displayname, tc.have.GetDisplayName())
			assert.Equal(t, tc.groups, tc.have.GetGroups())
			assert.Equal(t, tc.emails, tc.have.GetEmails())
		})
	}
}

func TestUserDetailsExtended(t *testing.T) {
	tag, err := language.Parse("en-US")
	require.NoError(t, err)

	testCases := []struct {
		name       string
		have       *UserDetailsExtended
		given      string
		middle     string
		family     string
		nickname   string
		locale     string
		zoneinfo   string
		profile    string
		picture    string
		website    string
		phone      string
		ext        string
		phonerfc   string
		birthdate  string
		gender     string
		street     string
		locality   string
		region     string
		postalcode string
		country    string
		extra      map[string]any
	}{
		{
			"ShouldHandleDefaultValues",
			&UserDetailsExtended{},
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			"",
			nil,
		},
		{
			"ShouldHandleAllValues",
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jones",
				Nickname:       "johnny",
				Profile:        &url.URL{Scheme: "https", Host: "example.com", Path: "/profile", RawQuery: "id=123&type=null", Fragment: "section1"},
				Picture:        &url.URL{Scheme: "https", Host: "example1.com"},
				Website:        &url.URL{Scheme: "https", Host: "example2.com"},
				Gender:         "male",
				Birthdate:      "2024-03-15",
				ZoneInfo:       "yes",
				Locale:         &tag,
				PhoneNumber:    "+1-555-0123",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Example St",
					Locality:      "An Area",
					Region:        "An Region",
					PostalCode:    "12354-1234",
					Country:       "US",
				},
			},
			"john",
			"jones",
			"smith",
			"johnny",
			"en-US",
			"yes",
			"https://example.com/profile?id=123&type=null#section1",
			"https://example1.com",
			"https://example2.com",
			"+1-555-0123",
			"123",
			"+1-555-0123;ext=123",
			"2024-03-15",
			"male",
			"123 Example St",
			"An Area",
			"An Region",
			"12354-1234",
			"US",
			nil,
		},
		{
			"ShouldHandleAllValuesNoExt",
			&UserDetailsExtended{
				GivenName:   "john",
				FamilyName:  "smith",
				MiddleName:  "jones",
				Nickname:    "johnny",
				Profile:     &url.URL{Scheme: "https", Host: "example.com"},
				Picture:     &url.URL{Scheme: "https", Host: "example1.com"},
				Website:     &url.URL{Scheme: "https", Host: "example2.com"},
				Gender:      "male",
				Birthdate:   "2024",
				ZoneInfo:    "yes",
				Locale:      &tag,
				PhoneNumber: "1235",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Example St",
					Locality:      "An Area",
					Region:        "An Region",
					PostalCode:    "12354",
					Country:       "US",
				},
				Extra: map[string]any{
					"example":      1,
					"string_value": "test",
					"int_value":    42,
					"bool_value":   true,
					"nested_map": map[string]string{
						"key": "value",
					},
					"string_slice": []string{"a", "b", "c"},
				},
			},
			"john",
			"jones",
			"smith",
			"johnny",
			"en-US",
			"yes",
			"https://example.com",
			"https://example1.com",
			"https://example2.com",
			"1235",
			"",
			"1235",
			"2024",
			"male",
			"123 Example St",
			"An Area",
			"An Region",
			"12354",
			"US",
			map[string]any{
				"example":      1,
				"string_value": "test",
				"int_value":    42,
				"bool_value":   true,
				"nested_map": map[string]string{
					"key": "value",
				},
				"string_slice": []string{"a", "b", "c"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.given, tc.have.GetGivenName())
			assert.Equal(t, tc.middle, tc.have.GetMiddleName())
			assert.Equal(t, tc.family, tc.have.GetFamilyName())
			assert.Equal(t, tc.nickname, tc.have.GetNickname())
			assert.Equal(t, tc.locale, tc.have.GetLocale())
			assert.Equal(t, tc.zoneinfo, tc.have.GetZoneInfo())
			assert.Equal(t, tc.profile, tc.have.GetProfile())
			assert.Equal(t, tc.picture, tc.have.GetPicture())
			assert.Equal(t, tc.website, tc.have.GetWebsite())
			assert.Equal(t, tc.phone, tc.have.GetPhoneNumber())
			assert.Equal(t, tc.ext, tc.have.GetPhoneExtension())
			assert.Equal(t, tc.phonerfc, tc.have.GetPhoneNumberRFC3966())
			assert.Equal(t, tc.birthdate, tc.have.GetBirthdate())
			assert.Equal(t, tc.gender, tc.have.GetGender())
			assert.Equal(t, tc.street, tc.have.GetStreetAddress())
			assert.Equal(t, tc.locality, tc.have.GetLocality())
			assert.Equal(t, tc.region, tc.have.GetRegion())
			assert.Equal(t, tc.postalcode, tc.have.GetPostalCode())
			assert.Equal(t, tc.country, tc.have.GetCountry())
			assert.Equal(t, tc.extra, tc.have.GetExtra())
		})
	}
}

func TestUserDetailsMarshalJSON(t *testing.T) {
	testCases := []struct {
		Name     string
		have     any
		expected string
	}{
		{
			Name: "ShouldMarshalExactShape",
			have: &UserDetails{
				Username:    "john",
				DisplayName: "John Smith",
				Emails:      []string{"john@example.com", "john.smith@example.com"},
				Groups:      []string{"admins", "dev"},
			},
			expected: `{"username":"john","display_name":"John Smith","mail":["john@example.com","john.smith@example.com"],"groups":["admins","dev"]}`,
		},
		{
			Name:     "ShouldOmitEmptyOptionalFields",
			have:     &UserDetails{},
			expected: `{"username":"","display_name":"","mail":null,"groups":null}`,
		},
		{
			Name: "ShouldMarshalValueExactShape",
			have: UserDetails{
				Username: "john",
				Emails:   []string{},
				Groups:   []string{},
			},
			expected: `{"username":"john","display_name":"","mail":[],"groups":[]}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			data, err := json.Marshal(tc.have)

			require.NoError(t, err)
			assert.JSONEq(t, tc.expected, string(data))
		})
	}
}

func TestUserDetailsExtendedMarshalJSON(t *testing.T) {
	testCases := []struct {
		Name     string
		have     any
		expected string
	}{
		{
			Name:     "ShouldMarshalExactShape",
			have:     newUserDetailsExtendedJSONFixture(t),
			expected: userDetailsExtendedJSONFixture,
		},
		{
			Name:     "ShouldOmitEmptyOptionalFields",
			have:     &UserDetailsExtended{},
			expected: `{}`,
		},
		{
			Name:     "ShouldMarshalEmbeddedUserDetailsWithoutOmitEmpty",
			have:     &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}},
			expected: `{"username":"john","display_name":"","mail":null,"groups":null}`,
		},
		{
			Name:     "ShouldNeverMarshalPassword",
			have:     &UserDetailsExtended{Password: "supersecret", UserDetails: &UserDetails{Username: "john", Emails: []string{"john@example.com"}}},
			expected: `{"username":"john","display_name":"","mail":["john@example.com"],"groups":null}`,
		},
		{
			Name:     "ShouldMarshalSliceElementsExactShape",
			have:     []UserDetailsExtended{*newUserDetailsExtendedJSONFixture(t)},
			expected: "[" + userDetailsExtendedJSONFixture + "]",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			data, err := json.Marshal(tc.have)

			require.NoError(t, err)
			assert.JSONEq(t, tc.expected, string(data))
			assert.NotContains(t, string(data), "supersecret")
			assert.NotContains(t, string(data), `"password"`)
		})
	}
}

func TestUserDetailsExtendedUnmarshalJSON(t *testing.T) {
	testCases := []struct {
		Name     string
		data     string
		err      string
		expected func(t *testing.T) *UserDetailsExtended
	}{
		{
			Name: "ShouldUnmarshalFullObject",
			data: `{
				"username": "john",
				"given_name": "john",
				"family_name": "smith",
				"mail": "john@example.com",
				"profile": "https://example.com/profile",
				"picture": "https://example1.com",
				"website": "https://example2.com",
				"locale": "en-US",
				"password": "supersecret"
			}`,
			expected: func(t *testing.T) *UserDetailsExtended {
				tag, err := language.Parse("en-US")
				require.NoError(t, err)

				return &UserDetailsExtended{
					GivenName:  "john",
					FamilyName: "smith",
					Profile:    mustParseURL(t, "https://example.com/profile"),
					Picture:    mustParseURL(t, "https://example1.com"),
					Website:    mustParseURL(t, "https://example2.com"),
					Locale:     &tag,
					UserDetails: &UserDetails{
						Username: "john",
						Emails:   []string{"john@example.com"},
					},
					Password: "supersecret",
				}
			},
		},
		{
			Name: "ShouldUnmarshalMailArray",
			data: `{"mail": ["john@example.com", "other@example.com"]}`,
			expected: func(t *testing.T) *UserDetailsExtended {
				return &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com", "other@example.com"}}}
			},
		},
		{
			Name: "ShouldHandleEmptyMailString",
			data: `{"mail": ""}`,
			expected: func(t *testing.T) *UserDetailsExtended {
				return &UserDetailsExtended{}
			},
		},
		{
			Name: "ShouldHandleNoSpecialFields",
			data: `{"gender": "male"}`,
			expected: func(t *testing.T) *UserDetailsExtended {
				return &UserDetailsExtended{Gender: "male"}
			},
		},
		{
			Name: "ShouldRoundTripMarshaledDocument",
			data: userDetailsExtendedJSONFixture,
			expected: func(t *testing.T) *UserDetailsExtended {
				expected := newUserDetailsExtendedJSONFixture(t)

				expected.Password = ""

				return expected
			},
		},
		{
			Name: "ShouldErrorOnInvalidPassword",
			data: `{"password": 123}`,
			err:  "invalid password: json: cannot unmarshal JSON number into Go string",
		},
		{
			Name: "ShouldErrorOnInvalidProfileType",
			data: `{"profile": 123}`,
			err:  "invalid profile: json: cannot unmarshal JSON number into Go string",
		},
		{
			Name: "ShouldErrorOnInvalidPictureType",
			data: `{"picture": 123}`,
			err:  "invalid picture: json: cannot unmarshal JSON number into Go string",
		},
		{
			Name: "ShouldErrorOnInvalidWebsiteType",
			data: `{"website": 123}`,
			err:  "invalid website: json: cannot unmarshal JSON number into Go string",
		},
		{
			Name: "ShouldErrorOnNonHTTPProfileURL",
			data: `{"username": "john", "profile": "ftp://example.com/profile"}`,
			err:  "invalid profile URL: error occurred parsing user details for 'john': failed to parse the 'profile' attribute with value 'ftp://example.com/profile': invalid URL scheme 'ftp' for the attribute",
		},
		{
			Name: "ShouldErrorOnRelativePictureURL",
			data: `{"picture": "picture.png"}`,
			err:  "invalid picture URL: error occurred parsing user details for '': failed to parse the 'picture' attribute with value 'picture.png': parse \"picture.png\": invalid URI for request",
		},
		{
			Name: "ShouldErrorOnNonHTTPWebsiteURL",
			data: `{"username": "john", "website": "mailto:john@example.com"}`,
			err:  "invalid website URL: error occurred parsing user details for 'john': failed to parse the 'website' attribute with value 'mailto:john@example.com': invalid URL scheme 'mailto' for the attribute",
		},
		{
			Name: "ShouldErrorOnInvalidLocaleType",
			data: `{"locale": 123}`,
			err:  "invalid locale: json: cannot unmarshal JSON number into Go string",
		},
		{
			Name: "ShouldErrorOnInvalidLocaleValue",
			data: `{"locale": "!!!not-a-locale!!!"}`,
			err:  "invalid locale: language: tag is not well-formed",
		},
		{
			Name: "ShouldErrorOnInvalidMailType",
			data: `{"mail": 123}`,
			err:  "mail must be a string or array of strings: json: cannot unmarshal JSON number into Go []string",
		},
		{
			Name: "ShouldUnmarshalMailStringWithoutUserDetails",
			data: `{"mail": "john@example.com"}`,
			expected: func(t *testing.T) *UserDetailsExtended {
				return &UserDetailsExtended{UserDetails: &UserDetails{Emails: []string{"john@example.com"}}}
			},
		},
		{
			Name: "ShouldErrorOnNonObjectJSON",
			data: `[]`,
			err:  "json: cannot unmarshal array into Go value of type map[string]jsontext.Value",
		},
		{
			Name: "ShouldErrorOnInvalidRemainingFieldType",
			data: `{"username": 123}`,
			err:  "json: cannot unmarshal number into Go struct field UserDetailsExtended.username of type string",
		},
		{
			Name: "ShouldErrorOnMalformedJSON",
			data: `{`,
			err:  "unexpected end of JSON input",
		},
		{
			Name: "ShouldErrorOnDuplicateNames",
			data: `{"username": "john", "username": "mallory"}`,
			err:  "duplicate object member name",
		},
		{
			// The URLs are validated by the exact name, so any other case must not be able to set them.
			Name: "ShouldNotMatchNamesWithDifferentCase",
			data: `{"username": "john", "PROFILE": {"Scheme": "javascript", "Opaque": "alert(1)"}, "Given_Name": "John"}`,
			expected: func(t *testing.T) *UserDetailsExtended {
				return &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			actual := &UserDetailsExtended{}

			err := json.Unmarshal([]byte(tc.data), actual)

			if tc.err != "" {
				require.Error(t, err)

				// The wording is deliberately chosen at random by encoding/json/v2 once per process.
				assert.Equal(t, tc.err, strings.Replace(err.Error(), "unable to unmarshal", "cannot unmarshal", 1))

				return
			}

			require.NoError(t, err)

			if tc.expected != nil {
				assert.Equal(t, tc.expected(t), actual)
			}
		})
	}
}

func TestNewUser(t *testing.T) {
	tag := language.MustParse("en-AU")
	profile := &url.URL{Scheme: "https", Host: "example.com", Path: "/profile"}
	picture := &url.URL{Scheme: "https", Host: "example.com", Path: "/picture.png"}
	website := &url.URL{Scheme: "https", Host: "example.com"}

	testCases := []struct {
		Name   string
		build  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder
		modify func(d *UserDetailsExtended)
	}{
		{
			Name:   "ShouldBuildDefaults",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b },
			modify: nil,
		},
		{
			Name: "ShouldSetDisplayName",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithDisplayName("John Smith")
			},
			modify: func(d *UserDetailsExtended) { d.DisplayName = "John Smith" },
		},
		{
			Name: "ShouldSetEmail",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithEmail("john@example.com")
			},
			modify: func(d *UserDetailsExtended) { d.Emails = []string{"john@example.com"} },
		},
		{
			Name: "ShouldSetEmails",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithEmails([]string{"a@example.com", "b@example.com"})
			},
			modify: func(d *UserDetailsExtended) { d.Emails = []string{"a@example.com", "b@example.com"} },
		},
		{
			Name: "ShouldSetGroups",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithGroups([]string{"admins"})
			},
			modify: func(d *UserDetailsExtended) { d.Groups = []string{"admins"} },
		},
		{
			Name:   "ShouldSetCommonName",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithCommonName("John Smith") },
			modify: func(d *UserDetailsExtended) { d.CommonName = "John Smith" },
		},
		{
			Name:   "ShouldSetGivenName",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithGivenName("John") },
			modify: func(d *UserDetailsExtended) { d.GivenName = "John" },
		},
		{
			Name:   "ShouldSetFamilyName",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithFamilyName("Smith") },
			modify: func(d *UserDetailsExtended) { d.FamilyName = "Smith" },
		},
		{
			Name:   "ShouldSetMiddleName",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithMiddleName("Jacob") },
			modify: func(d *UserDetailsExtended) { d.MiddleName = "Jacob" },
		},
		{
			Name:   "ShouldSetNickname",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithNickname("Johnny") },
			modify: func(d *UserDetailsExtended) { d.Nickname = "Johnny" },
		},
		{
			Name:   "ShouldSetGender",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithGender("male") },
			modify: func(d *UserDetailsExtended) { d.Gender = "male" },
		},
		{
			Name:   "ShouldSetBirthdate",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithBirthdate("1990-01-02") },
			modify: func(d *UserDetailsExtended) { d.Birthdate = "1990-01-02" },
		},
		{
			Name: "ShouldSetPhoneNumber",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithPhoneNumber("+61 400 000 000")
			},
			modify: func(d *UserDetailsExtended) { d.PhoneNumber = "+61 400 000 000" },
		},
		{
			Name:   "ShouldSetPhoneExtension",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithPhoneExtension("1234") },
			modify: func(d *UserDetailsExtended) { d.PhoneExtension = "1234" },
		},
		{
			Name: "ShouldSetZoneInfo",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithZoneInfo("Australia/Melbourne")
			},
			modify: func(d *UserDetailsExtended) { d.ZoneInfo = "Australia/Melbourne" },
		},
		{
			Name:   "ShouldSetProfile",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithProfile(profile) },
			modify: func(d *UserDetailsExtended) { d.Profile = profile },
		},
		{
			Name:   "ShouldSetPicture",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithPicture(picture) },
			modify: func(d *UserDetailsExtended) { d.Picture = picture },
		},
		{
			Name:   "ShouldSetWebsite",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithWebsite(website) },
			modify: func(d *UserDetailsExtended) { d.Website = website },
		},
		{
			Name:   "ShouldSetLocale",
			build:  func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder { return b.WithLocale(&tag) },
			modify: func(d *UserDetailsExtended) { d.Locale = &tag },
		},
		{
			Name: "ShouldLeaveNilValuesUnset",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithProfile(nil).WithPicture(nil).WithWebsite(nil).WithLocale(nil)
			},
			modify: nil,
		},
		{
			Name: "ShouldSetAddress",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithAddress("1 Example St", "Melbourne", "VIC", "3000", "AU")
			},
			modify: func(d *UserDetailsExtended) {
				d.Address = &UserDetailsAddress{StreetAddress: "1 Example St", Locality: "Melbourne", Region: "VIC", PostalCode: "3000", Country: "AU"}
			},
		},
		{
			Name: "ShouldSetExtra",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithExtra("example", "value")
			},
			modify: func(d *UserDetailsExtended) { d.Extra = map[string]any{"example": "value"} },
		},
		{
			Name: "ShouldAppendExtra",
			build: func(b *UserDetailsExtendedBuilder) *UserDetailsExtendedBuilder {
				return b.WithExtra("a", "1").WithExtra("b", int64(2))
			},
			modify: func(d *UserDetailsExtended) { d.Extra = map[string]any{"a": "1", "b": int64(2)} },
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			expected := &UserDetailsExtended{
				UserDetails: &UserDetails{Username: "john", Emails: []string{}, Groups: []string{}},
				Password:    "password",
			}

			if tc.modify != nil {
				tc.modify(expected)
			}

			assert.Equal(t, expected, tc.build(NewUser("john", "password")).Build())
		})
	}
}

const userDetailsExtendedJSONFixture = `{
	"username": "john",
	"display_name": "John Smith",
	"mail": ["john@example.com", "john.smith@example.com"],
	"groups": ["admins", "dev"],
	"given_name": "John",
	"family_name": "Smith",
	"middle_name": "Jacob",
	"common_name": "John Jacob Smith",
	"nickname": "Johnny",
	"profile": "https://example.com/profile",
	"picture": "https://example.com/picture.png",
	"website": "https://example.com",
	"gender": "male",
	"birthdate": "1990-01-02",
	"zoneinfo": "Australia/Melbourne",
	"locale": "en-AU",
	"phone_number": "+61 400 000 000",
	"phone_extension": "1234",
	"address": {
		"street_address": "1 Example St",
		"locality": "Melbourne",
		"region": "VIC",
		"postal_code": "3000",
		"country": "AU"
	},
	"extra": {"example": "value"},
	"last_logged_in": "2026-01-02T03:04:05Z",
	"last_password_change": "2026-01-03T03:04:05Z",
	"user_created_at": "2026-01-01T03:04:05Z",
	"method": "webauthn",
	"has_totp": true,
	"has_webauthn": true,
	"has_duo": true
}`

func newUserDetailsExtendedJSONFixture(t *testing.T) *UserDetailsExtended {
	t.Helper()

	tag, err := language.Parse("en-AU")
	require.NoError(t, err)

	lastLoggedIn := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	lastPasswordChange := time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)
	userCreatedAt := time.Date(2026, 1, 1, 3, 4, 5, 0, time.UTC)

	return &UserDetailsExtended{
		GivenName:      "John",
		FamilyName:     "Smith",
		MiddleName:     "Jacob",
		CommonName:     "John Jacob Smith",
		Nickname:       "Johnny",
		Profile:        mustParseURL(t, "https://example.com/profile"),
		Picture:        mustParseURL(t, "https://example.com/picture.png"),
		Website:        mustParseURL(t, "https://example.com"),
		Gender:         "male",
		Birthdate:      "1990-01-02",
		ZoneInfo:       "Australia/Melbourne",
		Locale:         &tag,
		PhoneNumber:    "+61 400 000 000",
		PhoneExtension: "1234",
		Address: &UserDetailsAddress{
			StreetAddress: "1 Example St",
			Locality:      "Melbourne",
			Region:        "VIC",
			PostalCode:    "3000",
			Country:       "AU",
		},
		Extra: map[string]any{"example": "value"},
		UserDetails: &UserDetails{
			Username:    "john",
			DisplayName: "John Smith",
			Emails:      []string{"john@example.com", "john.smith@example.com"},
			Groups:      []string{"admins", "dev"},
		},
		Password:           "supersecret",
		LastLoggedIn:       &lastLoggedIn,
		LastPasswordChange: &lastPasswordChange,
		UserCreatedAt:      &userCreatedAt,
		Method:             "webauthn",
		HasTOTP:            true,
		HasWebAuthn:        true,
		HasDuo:             true,
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()

	uri, err := url.Parse(raw)
	require.NoError(t, err)

	return uri
}
