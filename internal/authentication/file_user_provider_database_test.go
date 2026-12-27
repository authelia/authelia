// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/go-crypt/crypt"
	"github.com/pelletier/go-toml/v2"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
)

func TestDatabaseModel_Read(t *testing.T) {
	model := &FileDatabaseModel{}

	dir := t.TempDir()

	_, err := os.Create(filepath.Join(dir, "users_database.yml"))

	assert.NoError(t, err)

	assert.EqualError(t, model.Read(filepath.Join(dir, "users_database.yml")), "no file content")

	assert.NoError(t, os.Mkdir(filepath.Join(dir, "x"), 0000))

	f := filepath.Join(dir, "x", "users_database.yml")

	assert.EqualError(t, model.Read(f), fmt.Sprintf("failed to read the '%s' file: open %s: permission denied", f, f))

	f = filepath.Join(dir, "schema.yml")

	file, err := os.Create(f)
	assert.NoError(t, err)

	_, err = file.WriteString("users:\n\tjohn: {}")

	assert.NoError(t, err)

	assert.EqualError(t, model.Read(f), "could not parse the YAML database: yaml: line 2: found character that cannot start any token")
}

func TestFileUserDatabaseGetUserDetails(t *testing.T) {
	john := FileUserDatabaseUserDetails{
		Username:    "john",
		DisplayName: "John Doe",
		Email:       "john.doe@authelia.com",
	}

	users := map[string]FileUserDatabaseUserDetails{"john": john}

	testCases := []struct {
		name        string
		users       map[string]FileUserDatabaseUserDetails
		emails      map[string]string
		aliases     map[string]string
		searchEmail bool
		searchCI    bool
		have        string
		expected    FileUserDatabaseUserDetails
		err         string
	}{
		{
			"ShouldLookupUsername",
			users,
			nil,
			nil,
			false,
			false,
			"john",
			john,
			"",
		},
		{
			"ShouldNotLookupUnknownUsername",
			users,
			nil,
			nil,
			false,
			false,
			"harry",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldNotLookupUsernameWithMismatchedCase",
			users,
			nil,
			nil,
			false,
			false,
			"JOHN",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldLookupEmail",
			users,
			map[string]string{"john.doe@authelia.com": "john"},
			nil,
			true,
			false,
			"JOHN.doe@authelia.com",
			john,
			"",
		},
		{
			"ShouldNotLookupEmailWhenSearchEmailDisabled",
			users,
			map[string]string{"john.doe@authelia.com": "john"},
			nil,
			false,
			false,
			"john.doe@authelia.com",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldNotLookupEmailAliasForUserWhichNoLongerExists",
			users,
			map[string]string{"harry.potter@authelia.com": "harry"},
			nil,
			true,
			false,
			"harry.potter@authelia.com",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldLookupAlias",
			users,
			nil,
			map[string]string{"john": "john"},
			false,
			true,
			"JOHN",
			john,
			"",
		},
		{
			"ShouldNotLookupAliasWhenSearchCaseInsensitiveDisabled",
			users,
			nil,
			map[string]string{"john": "john"},
			false,
			false,
			"JOHN",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldNotLookupAliasForUserWhichNoLongerExists",
			users,
			nil,
			map[string]string{"harry": "harry"},
			false,
			true,
			"HARRY",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldNotFallbackToAliasWhenEmailAliasForUserWhichNoLongerExists",
			users,
			map[string]string{"harry.potter@authelia.com": "harry"},
			map[string]string{"harry.potter@authelia.com": "john"},
			true,
			true,
			"harry.potter@authelia.com",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
		{
			"ShouldNotFallbackToUsernameWhenAliasForUserWhichNoLongerExists",
			users,
			nil,
			map[string]string{"john": "harry"},
			false,
			true,
			"john",
			FileUserDatabaseUserDetails{},
			"user not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			database := NewFileUserDatabase("", tc.searchEmail, tc.searchCI, nil)

			database.Users = tc.users

			if tc.emails != nil {
				database.Emails = tc.emails
			}

			if tc.aliases != nil {
				database.Aliases = tc.aliases
			}

			actual, err := database.GetUserDetails(tc.have)

			if tc.err == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.err)
			}

			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestFileUserDatabaseShouldNotDeadlockOnSave(t *testing.T) {
	const (
		concurrency = 8
		iterations  = 50
		timeout     = 30 * time.Second
	)

	save := func(db *FileUserDatabase) {
		for i := 0; i < iterations; i++ {
			_ = db.Save()
		}
	}

	set := func(db *FileUserDatabase) {
		for i := 0; i < iterations; i++ {
			details, err := db.GetUserDetails("john")
			if err != nil {
				continue
			}

			db.SetUserDetails("john", &details)
		}
	}

	load := func(db *FileUserDatabase) {
		for i := 0; i < iterations; i++ {
			_ = db.Load()
		}
	}

	get := func(db *FileUserDatabase) {
		for i := 0; i < iterations; i++ {
			_, _ = db.GetUserDetails("john")
		}
	}

	testCases := []struct {
		name    string
		workers []func(db *FileUserDatabase)
	}{
		{
			"ShouldNotDeadlockWithConcurrentSaves",
			[]func(db *FileUserDatabase){save},
		},
		{
			"ShouldNotDeadlockWithConcurrentSavesAndWrites",
			[]func(db *FileUserDatabase){save, set},
		},
		{
			"ShouldNotDeadlockWithConcurrentSavesAndLoads",
			[]func(db *FileUserDatabase){save, load},
		},
		{
			"ShouldNotDeadlockWithConcurrentSavesWritesLoadsAndReads",
			[]func(db *FileUserDatabase){save, set, load, get},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				db := NewFileUserDatabase(path, false, false, nil)

				require.NoError(t, db.Load())

				done := make(chan struct{})

				go func() {
					defer close(done)

					wg := &sync.WaitGroup{}

					for _, worker := range tc.workers {
						for i := 0; i < concurrency; i++ {
							wg.Add(1)

							go func() {
								defer wg.Done()

								worker(db)
							}()
						}
					}

					wg.Wait()
				}()

				select {
				case <-done:
					require.NoError(t, db.Load())
				case <-time.After(timeout):
					t.Fatalf("deadlock detected: the concurrent workload did not complete within %s", timeout)
				}
			})
		})
	}
}

func TestDatabaseModel_ReadFormats(t *testing.T) {
	const validHash = "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng"

	yamlBody := "users:\n  john:\n    displayname: John\n    password: '" + validHash + "'\n    email: john@example.com\n"
	jsonBody := `{"users":{"john":{"displayname":"John","password":"` + validHash + `","email":"john@example.com"}}}`
	tomlBody := "[users.john]\ndisplayname = \"John\"\npassword = \"" + validHash + "\"\nemail = \"john@example.com\"\n"

	testCases := []struct {
		name         string
		filename     string
		body         string
		expectedUser string
		err          string
	}{
		{
			"ShouldReadYAML",
			"users.yml",
			yamlBody,
			"john",
			"",
		},
		{
			"ShouldReadYAMLLongExtension",
			"users.yaml",
			yamlBody,
			"john",
			"",
		},
		{
			"ShouldReadJSON",
			"users.json",
			jsonBody,
			"john",
			"",
		},
		{
			"ShouldReadTOML",
			"users.toml",
			tomlBody,
			"john",
			"",
		},
		{
			"ShouldReadUnknownExtensionAsYAML",
			"users.txt",
			yamlBody,
			"john",
			"",
		},
		{
			"ShouldErrorOnMalformedJSON",
			"users.json",
			`{"users":{`,
			"",
			"could not parse the JSON database: jsontext: unexpected EOF",
		},
		{
			"ShouldReadJSONIgnoringTheCaseOfNames",
			"users.json",
			strings.Replace(jsonBody, `"email"`, `"Email"`, 1),
			"john",
			"",
		},
		{
			"ShouldErrorOnDuplicateUserInJSON",
			"users.json",
			`{"users":{"john":{"displayname":"John","password":"x","groups":["users"]},"john":{"displayname":"John","password":"x","groups":["admins"]}}}`,
			"",
			`could not parse the JSON database: jsontext: duplicate object member name "john" within "/users"`,
		},
		{
			"ShouldErrorOnDuplicateAttributeInJSON",
			"users.json",
			`{"users":{"john":{"displayname":"John","password":"x","Disabled":true,"disabled":false}}}`,
			"",
			`could not parse the JSON database: jsontext: duplicate object member name "disabled" within "/users/john"`,
		},
		{
			"ShouldErrorOnMalformedTOML",
			"users.toml",
			"[users.john\npassword=\"x\"",
			"",
			"could not parse the TOML database:",
		},
		{
			"ShouldErrorOnUnknownExtensionWithMalformedYAML",
			"users.txt",
			"users:\n\tjohn: {}",
			"",
			"could not parse the YAML database: yaml: line 2: found character that cannot start any token",
		},
		{
			"ShouldErrorOnSchemaValidationWhenUsersMissing",
			"users.yml",
			"users:\n",
			"",
			"could not validate the schema: users: non zero value required",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.filename)

			require.NoError(t, os.WriteFile(path, []byte(tc.body), 0600))

			model := &FileDatabaseModel{}

			err := model.Read(path)

			if tc.err == "" {
				require.NoError(t, err)
				require.Contains(t, model.Users, tc.expectedUser)
				assert.Equal(t, "john@example.com", model.Users[tc.expectedUser].Email)
			} else {
				assert.ErrorContains(t, err, tc.err)
			}
		})
	}

	t.Run("ShouldErrorOnMissingFile", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "does-not-exist.yml")

		model := &FileDatabaseModel{}

		err := model.Read(path)

		require.ErrorIs(t, err, fs.ErrNotExist)
		assert.ErrorContains(t, err, fmt.Sprintf("failed to read the '%s' file: ", path))
	})
}

func TestFileUserDatabaseShouldRetainJSONSchemaMember(t *testing.T) {
	const (
		validHash = "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng"
		schemaURL = "https://www.authelia.com/schemas/latest/json-schema/user-database.json"
	)

	path := filepath.Join(t.TempDir(), "users.json")

	require.NoError(t, os.WriteFile(path, []byte(`{"$schema":"`+schemaURL+`","users":{"john":{"displayname":"John","password":"`+validHash+`","email":"john@example.com"}}}`), 0600))

	db := NewFileUserDatabase(path, false, false, nil)

	require.NoError(t, db.Load())
	require.Contains(t, db.Users, "john")
	assert.Equal(t, schemaURL, db.Schema)

	require.NoError(t, db.Save())

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var m map[string]any

	require.NoError(t, json.Unmarshal(data, &m))
	assert.Equal(t, schemaURL, m["$schema"])

	t.Run("ShouldNotWriteSchemaToOtherFormats", func(t *testing.T) {
		for _, name := range []string{"users.yml", "users.toml"} {
			other := filepath.Join(t.TempDir(), name)

			require.NoError(t, (&FileDatabaseModel{Schema: schemaURL, Users: map[string]FileDatabaseUserDetailsModel{"john": {Password: validHash, DisplayName: "John"}}}).Write(other))

			data, err := os.ReadFile(other)
			require.NoError(t, err)

			assert.NotContains(t, string(data), "schema")
		}
	})

	t.Run("ShouldOmitEmptySchemaFromJSON", func(t *testing.T) {
		other := filepath.Join(t.TempDir(), "users.json")

		require.NoError(t, (&FileDatabaseModel{Users: map[string]FileDatabaseUserDetailsModel{"john": {Password: validHash, DisplayName: "John"}}}).Write(other))

		data, err := os.ReadFile(other)
		require.NoError(t, err)

		assert.NotContains(t, string(data), "$schema")
	})
}

//nolint:gosec // Test Credentials.
func TestDatabaseModelExtended(t *testing.T) {
	mustParseURI := func(in string) *url.URL {
		if u, err := url.ParseRequestURI(in); err != nil {
			panic(err)
		} else {
			return u
		}
	}

	mustParseTag := func(in string) *language.Tag {
		tag, err := language.Parse(in)
		if err != nil {
			panic(err)
		}

		return &tag
	}

	digest, digestErr := crypt.Decode("$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng")
	require.NoError(t, digestErr)

	testCases := []struct {
		name     string
		have     *FileDatabaseUserDetailsModel
		expected *FileUserDatabaseUserDetails
		details  *UserDetailsExtended
		extra    map[string]expression.ExtraAttribute
		err      string
		errExtra string
	}{
		{
			"ShouldHandleEmptyStruct",
			&FileDatabaseUserDetailsModel{},
			nil,
			nil,
			nil,
			"error occurred decoding the password hash for 'example': provided encoded hash has an invalid format: the digest doesn't begin with the delimiter '$' and is not one of the other understood formats",
			"",
		},
		{
			"ShouldHandleBadLocale",
			&FileDatabaseUserDetailsModel{
				Password: "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				Locale:   "Example",
			},
			nil,
			nil,
			nil,
			"error occurred parsing user details for 'example': failed to parse the locale attribute with value 'Example': language: tag is not well-formed",
			"",
		},
		{
			"ShouldHandleMinimal",
			&FileDatabaseUserDetailsModel{
				Password: "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
			},
			&FileUserDatabaseUserDetails{
				Username: "example",
				Password: schema.NewPasswordDigest(digest),
			},
			&UserDetailsExtended{
				UserDetails: &UserDetails{
					Username: "example",
					Emails:   []string(nil),
					Groups:   []string(nil),
				},
			},
			nil,
			"",
			"",
		},
		{
			"ShouldHandleMaximum",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": byte('1'),
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra:          map[string]any{"example": byte('1')},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": byte('1'),
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: false,
					ValueType:   "boolean",
				},
			},
			"",
			"error occurred validating extra attributes for user 'example': attribute 'example' has the unknown type 'uint8'",
		},
		{
			"ShouldHandleBadLocale",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en123kn12kj3n123",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": true,
				},
			},
			nil,
			nil,
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: false,
					ValueType:   "boolean",
				},
			},
			"error occurred parsing user details for 'example': failed to parse the locale attribute with value 'en123kn12kj3n123': language: tag is not well-formed",
			"",
		},
		{
			"ShouldHandleBadProfile",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "notascheme://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": "1",
				},
			},
			nil,
			nil,
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: false,
					ValueType:   "string",
				},
			},
			"error occurred parsing user details for 'example': failed to parse the 'profile' attribute with value 'notascheme://authelia.com/jsmith': invalid URL scheme 'notascheme' for the attribute",
			"",
		},
		{
			"ShouldHandleBadWebsite",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://@@:)!(@*#U!()@#!@.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": 1,
				},
			},
			nil,
			nil,
			map[string]expression.ExtraAttribute{},
			"error occurred parsing user details for 'example': failed to parse the 'website' attribute with value 'https://@@:)!(@*#U!()@#!@.com': parse \"https://@@:)!(@*#U!()@#!@.com\": net/url: invalid userinfo",
			"error occurred validating extra attributes for user 'example': attribute 'example' is unknown",
		},
		{
			"ShouldHandleBadPicture",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "ahttps://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": 1,
				},
			},
			nil,
			nil,
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: false,
					ValueType:   "integer",
				},
			},
			"error occurred parsing user details for 'example': failed to parse the 'picture' attribute with value 'ahttps://authelia.com/jsmith.jpg': invalid URL scheme 'ahttps' for the attribute",
			"",
		},
		{
			"ShouldHandleWrongExtraTypeMismatch",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": 1,
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": 1,
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": 1,
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: false,
					ValueType:   "boolean",
				},
			},
			"",
			"error occurred validating extra attributes for user 'example': attribute 'example' has the known type 'int' but 'boolean' is the expected type",
		},
		{
			"ShouldHandleArrayString",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{"abc", "123"},
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": []any{"abc", "123"},
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{"abc", "123"},
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: true,
					ValueType:   "string",
				},
			},
			"",
			"",
		},
		{
			"ShouldHandleArrayInteger",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{123, 456},
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": []any{123, 456},
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{123, 456},
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: true,
					ValueType:   "integer",
				},
			},
			"",
			"",
		},
		{
			"ShouldHandleArrayBoolean",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{true, false},
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": []any{true, false},
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{true, false},
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: true,
					ValueType:   "boolean",
				},
			},
			"",
			"",
		},
		{
			"ShouldHandleArrayBooleanNotArray",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": true,
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": true,
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": true,
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: true,
					ValueType:   "boolean",
				},
			},
			"",
			"error occurred validating extra attributes for user 'example': attribute 'example' has the type 'bool' but '[]boolean' is the expected type",
		},
		{
			"ShouldHandleArrayByte",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{byte('a'), byte('b')},
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": []any{byte('a'), byte('b')},
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{byte('a'), byte('b')},
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: true,
					ValueType:   "boolean",
				},
			},
			"",
			"error occurred validating extra attributes for user 'example': attribute 'example' has the unknown item type 'uint8'",
		},
		{
			"ShouldHandleArrayStringTypeMismatch",
			&FileDatabaseUserDetailsModel{
				Password:       "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
				DisplayName:    "John Smith",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        "https://authelia.com",
				Profile:        "https://authelia.com/jsmith",
				Picture:        "https://authelia.com/jsmith.jpg",
				ZoneInfo:       "unzone",
				Locale:         "en-US",
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &FileUserDatabaseUserDetailsAddressModel{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{"abc", "123"},
				},
			},
			&FileUserDatabaseUserDetails{
				Username:       "example",
				Password:       schema.NewPasswordDigest(digest),
				DisplayName:    "John Smith",
				GivenName:      "john",
				MiddleName:     "jacob",
				FamilyName:     "smith",
				Nickname:       "johnny",
				Gender:         "male",
				Birthdate:      "2025",
				Website:        mustParseURI("https://authelia.com"),
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Email:          "jsmith@example.com",
				Groups:         []string{"abc"},
				Address:        &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "123 Baker St", Locality: "Internet", Region: "Online", PostalCode: "98765", Country: "US"},
				Extra: map[string]any{
					"example": []any{"abc", "123"},
				},
			},
			&UserDetailsExtended{
				GivenName:      "john",
				FamilyName:     "smith",
				MiddleName:     "jacob",
				Nickname:       "johnny",
				Profile:        mustParseURI("https://authelia.com/jsmith"),
				Picture:        mustParseURI("https://authelia.com/jsmith.jpg"),
				Website:        mustParseURI("https://authelia.com"),
				Gender:         "male",
				Birthdate:      "2025",
				ZoneInfo:       "unzone",
				Locale:         mustParseTag("en-US"),
				PhoneNumber:    "129812",
				PhoneExtension: "123",
				Address: &UserDetailsAddress{
					StreetAddress: "123 Baker St",
					Locality:      "Internet",
					Region:        "Online",
					PostalCode:    "98765",
					Country:       "US",
				},
				Extra: map[string]any{
					"example": []any{"abc", "123"},
				},
				UserDetails: &UserDetails{
					Username:    "example",
					DisplayName: "John Smith",
					Emails:      []string{"jsmith@example.com"},
					Groups:      []string{"abc"},
				},
			},
			map[string]expression.ExtraAttribute{
				"example": schema.AuthenticationBackendExtraAttribute{
					MultiValued: true,
					ValueType:   "integer",
				},
			},
			"",
			"error occurred validating extra attributes for user 'example': attribute 'example' has the known item type 'string' but '[]integer' is the expected type",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := tc.have.ToDatabaseUserDetailsModel("example")

			if len(tc.err) == 0 {
				assert.NoError(t, err)
				assert.Equal(t, tc.expected, actual)

				model := actual.ToUserDetailsModel()

				assert.Equal(t, tc.have, &model)

				details := actual.ToExtendedUserDetails()

				assert.Equal(t, tc.details, details)
			} else {
				assert.EqualError(t, err, tc.err)
			}

			if tc.extra != nil {
				if tc.errExtra == "" {
					assert.NoError(t, tc.have.ValidateExtra("example", tc.extra))
				} else {
					assert.EqualError(t, tc.have.ValidateExtra("example", tc.extra), tc.errExtra)
				}
			}
		})
	}
}

func TestDatabaseModel_WriteFormats(t *testing.T) {
	const validHash = "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng"

	testCases := []struct {
		name     string
		filename string
		contains string
	}{
		{"ShouldWriteYML", "users.yml", "password: " + validHash},
		{"ShouldWriteYAML", "users.yaml", "password: " + validHash},
		{"ShouldWriteJSON", "users.json", `"password": "` + validHash + `"`},
		{"ShouldWriteTOML", "users.toml", "password = '" + validHash + "'"},
		{"ShouldWriteUnknownExtensionAsYAML", "users.txt", "password: " + validHash},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.filename)

			model := &FileDatabaseModel{
				Users: map[string]FileDatabaseUserDetailsModel{
					"john": {
						Password:    validHash,
						DisplayName: "John",
						Email:       "john@example.com",
						Groups:      []string{"admins", "dev"},
						Address:     &FileUserDatabaseUserDetailsAddressModel{StreetAddress: "1 Road", Country: "AU"},
						Extra:       map[string]any{"example": "value"},
					},
				},
			}

			require.NoError(t, model.Write(path))

			data, err := os.ReadFile(path)
			require.NoError(t, err)

			assert.Contains(t, string(data), tc.contains)

			actual := &FileDatabaseModel{}

			require.NoError(t, actual.Read(path))

			require.Contains(t, actual.Users, "john")

			assert.Equal(t, model.Users["john"].Password, actual.Users["john"].Password)
			assert.Equal(t, model.Users["john"].DisplayName, actual.Users["john"].DisplayName)
			assert.Equal(t, model.Users["john"].Email, actual.Users["john"].Email)
			assert.Equal(t, model.Users["john"].Groups, actual.Users["john"].Groups)
			assert.Equal(t, model.Users["john"].Extra, actual.Users["john"].Extra)

			require.NotNil(t, actual.Users["john"].Address)

			assert.Equal(t, model.Users["john"].Address.StreetAddress, actual.Users["john"].Address.StreetAddress)
			assert.Equal(t, model.Users["john"].Address.Country, actual.Users["john"].Address.Country)
		})
	}
}

func TestDatabaseModel_WriteShouldOmitUnsetFields(t *testing.T) {
	const validHash = "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng"

	testCases := []struct {
		name      string
		filename  string
		unmarshal func(data []byte, v any) error
	}{
		{"ShouldOmitYAML", "users.yml", yaml.Unmarshal},
		{"ShouldOmitTOML", "users.toml", toml.Unmarshal},
		{"ShouldOmitJSON", "users.json", json.Unmarshal},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.filename)

			model := &FileDatabaseModel{
				Users: map[string]FileDatabaseUserDetailsModel{
					"john": {
						Password:    validHash,
						DisplayName: "John",
					},
					"jane": {
						Password:    validHash,
						DisplayName: "Jane",
						Address:     &FileUserDatabaseUserDetailsAddressModel{Country: "AU"},
					},
				},
			}

			require.NoError(t, model.Write(path))

			data, err := os.ReadFile(path)
			require.NoError(t, err)

			raw := map[string]map[string]map[string]any{}

			require.NoError(t, tc.unmarshal(data, &raw))

			john := map[string]any{"password": validHash, "displayname": "John"}
			jane := map[string]any{"password": validHash, "displayname": "Jane", "address": map[string]any{"country": "AU"}}

			// The JSON format always includes the disabled status.
			if filepath.Ext(tc.filename) == ".json" {
				john["disabled"], jane["disabled"] = false, false
			}

			assert.Equal(t, john, raw["users"]["john"])
			assert.Equal(t, jane, raw["users"]["jane"])
		})
	}
}

func TestFileDatabaseModelMarshalJSONShape(t *testing.T) {
	model := &FileDatabaseModel{
		Users: map[string]FileDatabaseUserDetailsModel{
			"john": {
				Password:    "hash",
				DisplayName: "John <john> & Co",
				Groups:      []string{},
				Disabled:    true,
				Extra:       map[string]any{"b": 2, "a": 1},
			},
			"adam": {
				Password:    "hash",
				DisplayName: "Adam",
				Address:     &FileUserDatabaseUserDetailsAddressModel{},
			},
		},
	}

	expected := `{
  "users": {
    "adam": {
      "password": "hash",
      "displayname": "Adam",
      "disabled": false,
      "address": {}
    },
    "john": {
      "password": "hash",
      "displayname": "John \u003cjohn\u003e \u0026 Co",
      "groups": [],
      "disabled": true,
      "extra": {
        "a": 1,
        "b": 2
      }
    }
  }
}`

	data, err := model.marshal("users.json")
	require.NoError(t, err)
	assert.Equal(t, expected, string(data))

	model.Users["adam"] = FileDatabaseUserDetailsModel{Password: "hash", DisplayName: "bad\xff"}

	_, err = model.marshal("users.json")
	assert.ErrorContains(t, err, "could not marshal the JSON database: ")
	assert.ErrorContains(t, err, "invalid UTF-8")
}

func TestFileDatabaseModelWrite(t *testing.T) {
	const validHash = "$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng"

	original := []byte("original content")

	testCases := []struct {
		Name       string
		mode       os.FileMode
		symlink    bool
		temp       func(file *os.File) fileDatabaseTempFile
		createTemp error
		rename     error
		writeFile  error
		err        func(tmp, target string) string
		expect     func(t *testing.T, target string, before os.FileInfo, hook *test.Hook)
	}{
		{
			Name: "ShouldReplaceAtomically",
			mode: 0600,
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.False(t, os.SameFile(before, after))
				assert.Equal(t, os.FileMode(0600), after.Mode().Perm())
				assert.Empty(t, hook.AllEntries())
			},
		},
		{
			Name: "ShouldCreateWithDefaultMode",
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.Equal(t, os.FileMode(fileAuthenticationMode), after.Mode().Perm())
			},
		},
		{
			Name: "ShouldPreserveMode",
			mode: 0640,
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.Equal(t, os.FileMode(0640), after.Mode().Perm())
			},
		},
		{
			Name: "ShouldPreserveOwner",
			mode: 0600,
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				uidBefore, gidBefore, ok := fileOwner(before)
				require.True(t, ok)

				uidAfter, gidAfter, ok := fileOwner(after)
				require.True(t, ok)

				assert.Equal(t, uidBefore, uidAfter)
				assert.Equal(t, gidBefore, gidAfter)
			},
		},
		{
			Name:    "ShouldReplaceSymlinkTarget",
			mode:    0640,
			symlink: true,
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				info, err := os.Lstat(filepath.Join(filepath.Dir(target), "link.yml"))
				require.NoError(t, err)

				assert.Equal(t, os.ModeSymlink, info.Mode()&os.ModeSymlink)

				after, err := os.Lstat(target)
				require.NoError(t, err)

				assert.True(t, after.Mode().IsRegular())
				assert.Equal(t, os.FileMode(0640), after.Mode().Perm())
			},
		},
		{
			Name: "ShouldIgnoreChownPermissionError",
			mode: 0600,
			temp: func(file *os.File) fileDatabaseTempFile {
				return &testFileDatabaseTempFile{File: file, errChown: &os.PathError{Op: "chown", Path: file.Name(), Err: syscall.EPERM}}
			},
		},
		{
			Name:   "ShouldFallBackToInPlaceWriteOnEXDEV",
			mode:   0640,
			rename: &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EXDEV},
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.True(t, os.SameFile(before, after))
				assert.Equal(t, os.FileMode(0640), after.Mode().Perm())

				require.Len(t, hook.AllEntries(), 1)

				entry := hook.LastEntry()

				assert.Equal(t, logrus.DebugLevel, entry.Level)
				assert.Equal(t, fmt.Sprintf("Failed to atomically replace the authentication database at '%s', falling back to an in-place write", target), entry.Message)
				assert.EqualError(t, entry.Data[logrus.ErrorKey].(error), "rename a b: "+syscall.EXDEV.Error())
			},
		},
		{
			Name:   "ShouldFallBackToInPlaceWriteOnEBUSY",
			mode:   0600,
			rename: &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EBUSY},
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.True(t, os.SameFile(before, after))
				require.Len(t, hook.AllEntries(), 1)
				assert.Equal(t, logrus.DebugLevel, hook.LastEntry().Level)
			},
		},
		{
			Name:   "ShouldFallBackToInPlaceWriteOnEPERM",
			mode:   0600,
			rename: &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EPERM},
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.True(t, os.SameFile(before, after))
				require.Len(t, hook.AllEntries(), 1)
				assert.Equal(t, logrus.DebugLevel, hook.LastEntry().Level)
			},
		},
		{
			Name:      "ShouldReturnErrorWhenInPlaceWriteFails",
			mode:      0600,
			rename:    &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.EXDEV},
			writeFile: fmt.Errorf("write failed"),
			err: func(tmp, target string) string {
				return "failed to write the authentication database in place: write failed"
			},
		},
		{
			Name:   "ShouldReturnRenameError",
			mode:   0600,
			rename: &os.LinkError{Op: "rename", Old: "a", New: "b", Err: syscall.ENOENT},
			err: func(tmp, target string) string {
				return "failed to replace the authentication database: rename a b: " + syscall.ENOENT.Error()
			},
		},
		{
			Name:       "ShouldFallBackToInPlaceWriteWhenCreateTempFailsWithEACCES",
			mode:       0640,
			createTemp: &os.PathError{Op: "open", Path: "tmp", Err: syscall.EACCES},
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.True(t, os.SameFile(before, after))
				assert.Equal(t, os.FileMode(0640), after.Mode().Perm())

				require.Len(t, hook.AllEntries(), 1)

				entry := hook.LastEntry()

				assert.Equal(t, logrus.DebugLevel, entry.Level)
				assert.Equal(t, fmt.Sprintf("Failed to create a temporary file to atomically replace the authentication database at '%s', falling back to an in-place write", target), entry.Message)
				assert.EqualError(t, entry.Data[logrus.ErrorKey].(error), "open tmp: "+syscall.EACCES.Error())
			},
		},
		{
			Name:       "ShouldFallBackToInPlaceWriteWhenCreateTempFailsWithEPERM",
			mode:       0640,
			createTemp: &os.PathError{Op: "open", Path: "tmp", Err: syscall.EPERM},
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.True(t, os.SameFile(before, after))
				assert.Equal(t, os.FileMode(0640), after.Mode().Perm())

				require.Len(t, hook.AllEntries(), 1)

				entry := hook.LastEntry()

				assert.Equal(t, logrus.DebugLevel, entry.Level)
				assert.Equal(t, fmt.Sprintf("Failed to create a temporary file to atomically replace the authentication database at '%s', falling back to an in-place write", target), entry.Message)
				assert.EqualError(t, entry.Data[logrus.ErrorKey].(error), "open tmp: "+syscall.EPERM.Error())
			},
		},
		{
			Name:       "ShouldFallBackToInPlaceWriteWhenCreateTempFailsWithEROFS",
			mode:       0640,
			createTemp: &os.PathError{Op: "open", Path: "tmp", Err: syscall.EROFS},
			expect: func(t *testing.T, target string, before os.FileInfo, hook *test.Hook) {
				after, err := os.Stat(target)
				require.NoError(t, err)

				assert.True(t, os.SameFile(before, after))
				assert.Equal(t, os.FileMode(0640), after.Mode().Perm())

				require.Len(t, hook.AllEntries(), 1)

				entry := hook.LastEntry()

				assert.Equal(t, logrus.DebugLevel, entry.Level)
				assert.Equal(t, fmt.Sprintf("Failed to create a temporary file to atomically replace the authentication database at '%s', falling back to an in-place write", target), entry.Message)
				assert.EqualError(t, entry.Data[logrus.ErrorKey].(error), "open tmp: "+syscall.EROFS.Error())
			},
		},
		{
			Name:       "ShouldReturnErrorWhenInPlaceWriteFailsAfterCreateTempFails",
			mode:       0600,
			createTemp: &os.PathError{Op: "open", Path: "tmp", Err: syscall.EROFS},
			writeFile:  fmt.Errorf("write failed"),
			err: func(tmp, target string) string {
				return "failed to write the authentication database in place: write failed"
			},
		},
		{
			Name:       "ShouldReturnErrorWhenCreateTempFails",
			mode:       0600,
			createTemp: fmt.Errorf("create failed"),
			err: func(tmp, target string) string {
				return "failed to create a temporary file to write the authentication database: create failed"
			},
		},
		{
			Name: "ShouldLeaveOriginalWhenWriteFails",
			mode: 0600,
			temp: func(file *os.File) fileDatabaseTempFile {
				return &testFileDatabaseTempFile{File: file, errWrite: fmt.Errorf("disk full")}
			},
			err: func(tmp, target string) string {
				return fmt.Sprintf("failed to write the temporary file '%s' for the authentication database: disk full", tmp)
			},
		},
		{
			Name: "ShouldLeaveOriginalWhenChmodFails",
			mode: 0600,
			temp: func(file *os.File) fileDatabaseTempFile {
				return &testFileDatabaseTempFile{File: file, errChmod: fmt.Errorf("chmod failed")}
			},
			err: func(tmp, target string) string {
				return fmt.Sprintf("failed to write the temporary file '%s' for the authentication database: chmod failed", tmp)
			},
		},
		{
			Name: "ShouldLeaveOriginalWhenChownFails",
			mode: 0600,
			temp: func(file *os.File) fileDatabaseTempFile {
				return &testFileDatabaseTempFile{File: file, errChown: fmt.Errorf("chown failed")}
			},
			err: func(tmp, target string) string {
				return fmt.Sprintf("failed to write the temporary file '%s' for the authentication database: chown failed", tmp)
			},
		},
		{
			Name: "ShouldLeaveOriginalWhenSyncFails",
			mode: 0600,
			temp: func(file *os.File) fileDatabaseTempFile {
				return &testFileDatabaseTempFile{File: file, errSync: fmt.Errorf("sync failed")}
			},
			err: func(tmp, target string) string {
				return fmt.Sprintf("failed to write the temporary file '%s' for the authentication database: sync failed", tmp)
			},
		},
		{
			Name: "ShouldLeaveOriginalWhenCloseFails",
			mode: 0600,
			temp: func(file *os.File) fileDatabaseTempFile {
				return &testFileDatabaseTempFile{File: file, errClose: fmt.Errorf("close failed")}
			},
			err: func(tmp, target string) string {
				return fmt.Sprintf("failed to close the temporary file '%s' for the authentication database: close failed", tmp)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "users.yml")
			path := target

			var before os.FileInfo

			if tc.mode != 0 {
				require.NoError(t, os.WriteFile(target, original, tc.mode))
				require.NoError(t, os.Chmod(target, tc.mode))

				var err error

				before, err = os.Stat(target)
				require.NoError(t, err)
			}

			if tc.symlink {
				path = filepath.Join(dir, "link.yml")

				require.NoError(t, os.Symlink(target, path))
			}

			resolvedDir, err := filepath.EvalSymlinks(dir)
			require.NoError(t, err)

			resolved := filepath.Join(resolvedDir, "users.yml")

			logger, hook := test.NewNullLogger()
			logger.SetLevel(logrus.TraceLevel)

			var tmp string

			writer := newFileDatabaseWriter()
			writer.log = logrus.NewEntry(logger)
			writer.createTemp = func(dir, pattern string) (fileDatabaseTempFile, error) {
				if tc.createTemp != nil {
					return nil, tc.createTemp
				}

				file, err := os.CreateTemp(dir, pattern)
				if err != nil {
					return nil, err
				}

				tmp = file.Name()

				if tc.temp != nil {
					return tc.temp(file), nil
				}

				return file, nil
			}

			if tc.rename != nil {
				writer.rename = func(oldpath, newpath string) error {
					return tc.rename
				}
			}

			if tc.writeFile != nil {
				writer.writeFile = func(name string, data []byte, perm os.FileMode) error {
					return tc.writeFile
				}
			}

			model := &FileDatabaseModel{
				Users: map[string]FileDatabaseUserDetailsModel{
					"john": {Password: validHash, DisplayName: "John"},
				},
			}

			err = model.write(path, writer)

			entries, errDir := os.ReadDir(dir)
			require.NoError(t, errDir)

			names := make([]string, 0, len(entries))

			for _, entry := range entries {
				names = append(names, entry.Name())
			}

			if tc.symlink {
				assert.ElementsMatch(t, []string{"users.yml", "link.yml"}, names)
			} else {
				assert.Equal(t, []string{"users.yml"}, names)
			}

			if tc.err != nil {
				assert.EqualError(t, err, tc.err(tmp, resolved))

				data, errRead := os.ReadFile(target)
				require.NoError(t, errRead)

				assert.Equal(t, original, data)
			} else {
				require.NoError(t, err)

				actual := &FileDatabaseModel{}

				require.NoError(t, actual.Read(target))
				require.Contains(t, actual.Users, "john")
				assert.Equal(t, "John", actual.Users["john"].DisplayName)
			}

			if tc.expect != nil {
				tc.expect(t, resolved, before, hook)
			}
		})
	}
}

func TestFileUserDatabaseReloadShouldKeepContentWhenInvalid(t *testing.T) {
	testCases := []struct {
		Name    string
		content []byte
		err     string
	}{
		{
			Name:    "ShouldKeepContentWhenAliasesFail",
			content: UserDatabaseContentUppercaseUser,
			err:     "error loading authentication database: username 'Mallory' is not lowercase but this is required when case-insensitive search is enabled",
		},
		{
			Name:    "ShouldKeepContentWhenMalformed",
			content: UserDatabaseContentMalformed,
			err:     "error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name:    "ShouldKeepContentWhenEmpty",
			content: []byte{},
			err:     "error reading the authentication database: no file content",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				db := NewFileUserDatabase(path, true, true, nil)

				require.NoError(t, db.Load())

				before := db.GetAllUsers()

				require.NoError(t, os.WriteFile(path, tc.content, 0600))

				reloaded, err := db.Reload()

				assert.False(t, reloaded)
				assert.EqualError(t, err, tc.err)

				assert.Equal(t, before, db.GetAllUsers())

				details, err := db.GetUserDetails("john.doe@authelia.com")
				require.NoError(t, err)
				assert.Equal(t, "john", details.Username)

				details, err = db.GetUserDetails("HARRY")
				require.NoError(t, err)
				assert.Equal(t, "harry", details.Username)

				_, err = db.GetUserDetails("mallory")
				assert.EqualError(t, err, "user not found")
			})
		})
	}
}

func TestFileUserDatabaseReplaceShouldNotExposeContentBeforeWritten(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		db := NewFileUserDatabase(path, true, false, nil)

		require.NoError(t, db.Load())

		writing, release := make(chan struct{}), make(chan struct{})

		db.writer = newFileDatabaseWriter()
		db.writer.createTemp = func(dir, pattern string) (fileDatabaseTempFile, error) {
			close(writing)

			<-release

			return nil, fmt.Errorf("disk full")
		}

		users := db.GetAllUsers()

		john := users["john"]
		john.Email = "johnny@authelia.com"
		john.Disabled = true
		users["john"] = john

		delete(users, "harry")

		done := make(chan error)

		go func() {
			done <- db.Replace(users)
		}()

		<-writing

		details, err := db.GetUserDetails("john.doe@authelia.com")
		require.NoError(t, err)
		assert.False(t, details.Disabled)

		_, err = db.GetUserDetails("johnny@authelia.com")
		assert.EqualError(t, err, "user not found")

		_, err = db.GetUserDetails("harry")
		assert.NoError(t, err)

		close(release)

		assert.EqualError(t, <-done, "failed to create a temporary file to write the authentication database: disk full")

		details, err = db.GetUserDetails("john.doe@authelia.com")
		require.NoError(t, err)
		assert.False(t, details.Disabled)

		_, err = db.GetUserDetails("harry")
		assert.NoError(t, err)

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, UserDatabaseContent, content)
	})
}

func TestFileUserDatabaseReloadShouldDetectChangeMadeAfterWrite(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		db := NewFileUserDatabase(path, false, false, nil)

		require.NoError(t, db.Load())

		db.writer = newFileDatabaseWriter()
		db.writer.rename = func(oldpath, newpath string) error {
			if err := os.Rename(oldpath, newpath); err != nil {
				return err
			}

			return os.WriteFile(newpath, UserDatabaseContentExternallyModified, 0600)
		}

		users := db.GetAllUsers()

		john := users["john"]
		john.DisplayName = "John Written"
		users["john"] = john

		require.NoError(t, db.Replace(users))

		details, err := db.GetUserDetails("john")
		require.NoError(t, err)
		assert.Equal(t, "John Written", details.DisplayName)

		reloaded, err := db.Reload()
		require.NoError(t, err)
		assert.True(t, reloaded)

		details, err = db.GetUserDetails("harry")
		require.NoError(t, err)
		assert.Equal(t, "Harry External", details.DisplayName)

		reloaded, err = db.Reload()
		require.NoError(t, err)
		assert.False(t, reloaded)
	})
}

func TestFileUserDatabaseShouldNotShareContentWithCallers(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		db := NewFileUserDatabase(path, false, false, map[string]expression.ExtraAttribute{
			"ids": schema.AuthenticationBackendExtraAttribute{ValueType: ValueTypeInteger, MultiValued: true},
		})

		require.NoError(t, db.Load())

		users := db.GetAllUsers()

		john := users["john"]
		john.Address = &FileUserDatabaseUserDetailsAddressModel{Locality: "Melbourne"}
		john.Extra = map[string]any{"ids": []any{1, 2}}
		john.Website = &url.URL{Scheme: "https", Host: "example.com"}
		users["john"] = john

		require.NoError(t, db.Replace(users))

		expected, err := db.GetUserDetails("john")
		require.NoError(t, err)

		details, err := db.GetUserDetails("john")
		require.NoError(t, err)

		details.Groups[0] = "mutated"
		details.Address.Locality = "mutated"
		details.Extra["ids"].([]any)[0] = 99
		details.Extra["other"] = true
		details.Website.Host = "mutated.com"

		all := db.GetAllUsers()

		all["john"].Groups[1] = "mutated"
		all["john"].Address.Region = "mutated"

		actual, err := db.GetUserDetails("john")
		require.NoError(t, err)

		assert.Equal(t, expected, actual)
		assert.Equal(t, []string{"admins", "dev"}, actual.Groups)
	})
}

func TestFileOwner(t *testing.T) {
	testCases := []struct {
		Name     string
		info     func(t *testing.T) os.FileInfo
		expected bool
	}{
		{
			Name: "ShouldReturnOwnerOfFile",
			info: func(t *testing.T) os.FileInfo {
				path := filepath.Join(t.TempDir(), "users.yml")

				require.NoError(t, os.WriteFile(path, []byte("x"), 0600))

				info, err := os.Stat(path)
				require.NoError(t, err)

				return info
			},
			expected: true,
		},
		{
			Name: "ShouldNotReturnOwnerWithoutStat",
			info: func(t *testing.T) os.FileInfo {
				return testFileInfo{}
			},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			uid, gid, ok := fileOwner(tc.info(t))

			assert.Equal(t, tc.expected, ok)

			if tc.expected {
				assert.Equal(t, os.Getuid(), uid)
				assert.Equal(t, os.Getgid(), gid)
			} else {
				assert.Equal(t, 0, uid)
				assert.Equal(t, 0, gid)
			}
		})
	}
}

type testFileDatabaseTempFile struct {
	*os.File

	errWrite, errChmod, errChown, errSync, errClose error
}

func (f *testFileDatabaseTempFile) Write(b []byte) (n int, err error) {
	if f.errWrite != nil {
		return 0, f.errWrite
	}

	return f.File.Write(b)
}

func (f *testFileDatabaseTempFile) Chmod(mode os.FileMode) error {
	if f.errChmod != nil {
		return f.errChmod
	}

	return f.File.Chmod(mode)
}

func (f *testFileDatabaseTempFile) Chown(uid, gid int) error {
	if f.errChown != nil {
		return f.errChown
	}

	return f.File.Chown(uid, gid)
}

func (f *testFileDatabaseTempFile) Sync() error {
	if f.errSync != nil {
		return f.errSync
	}

	return f.File.Sync()
}

func (f *testFileDatabaseTempFile) Close() error {
	err := f.File.Close()

	if f.errClose != nil {
		return f.errClose
	}

	return err
}

type testFileInfo struct {
	os.FileInfo
}

func (testFileInfo) Sys() any {
	return nil
}

var UserDatabaseContentUppercaseUser = append(append([]byte{}, UserDatabaseContent...), []byte(`
  Mallory:
    displayname: "Mallory"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: mallory@authelia.com
`)...)
