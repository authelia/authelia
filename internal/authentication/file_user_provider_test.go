// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-crypt/crypt/algorithm"
	"github.com/go-crypt/crypt/algorithm/bcrypt"
	"github.com/go-crypt/crypt/algorithm/pbkdf2"
	"github.com/go-crypt/crypt/algorithm/plaintext"
	"github.com/go-crypt/crypt/algorithm/scrypt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestFileUserProviderConcurrentWritesShouldSerializeSave(t *testing.T) {
	const (
		concurrency = 10
		timeout     = 30 * time.Second
	)

	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		require.NoError(t, provider.StartupCheck())

		detector := &concurrentSaveDetectingDatabase{FileUserProviderDatabase: provider.database}
		provider.database = detector

		done := make(chan struct{})

		var (
			addMu     sync.Mutex
			addErrors []error
		)

		go func() {
			defer close(done)

			wg := &sync.WaitGroup{}

			for i := 0; i < concurrency; i++ {
				wg.Add(1)

				go func() {
					defer wg.Done()

					_ = provider.ChangePassword("john", "password", "apple123")
				}()

				wg.Add(1)

				go func() {
					defer wg.Done()

					_ = provider.UpdatePassword("harry", "apple123")
				}()

				wg.Add(1)

				go func(i int) {
					defer wg.Done()

					username := fmt.Sprintf("concurrent%d", i)

					err := provider.Management.AddUser(&UserDetailsExtended{
						UserDetails: &UserDetails{
							Username:    username,
							DisplayName: username,
							Emails:      []string{username + "@example.com"},
						},
						Password: "apple123",
					})

					addMu.Lock()

					addErrors = append(addErrors, err)

					addMu.Unlock()
				}(i)

				wg.Add(1)

				go func() {
					defer wg.Done()

					_ = provider.DeleteUser("bob")
				}()
			}

			wg.Wait()
		}()

		select {
		case <-done:
		case <-time.After(timeout):
			t.Fatalf("deadlock detected: the concurrent workload did not complete within %s", timeout)
		}

		addMu.Lock()

		assert.Len(t, addErrors, concurrency)

		for _, err := range addErrors {
			assert.NoError(t, err)
		}

		addMu.Unlock()

		detector.mu.Lock()

		assert.GreaterOrEqual(t, detector.saves, concurrency)

		detector.mu.Unlock()

		assert.False(t, detector.overlapped, "two Save() calls ran concurrently: writes are not properly serialized by the provider mutex")
	})
}

func TestShouldChangePassword(t *testing.T) {
	testCases := []struct {
		name        string
		username    string
		oldPassword string
		newPassword string
		err         string
	}{
		{
			"ShouldChangePasswordSuccessfully",
			"john",
			"password",
			"newpassword",
			"",
		},
		{
			"ShouldErrUserNotFound",
			"nouser",
			"password",
			"newpassword",
			"user not found",
		},
		{
			"ShouldErrDisabledUser",
			"dis",
			"password",
			"newpassword",
			"user not found",
		},
		{
			"ShouldErrEmptyNewPassword",
			"john",
			"password",
			"",
			"your supplied password does not meet the password policy requirements",
		},
		{
			"ShouldErrWhitespaceNewPassword",
			"john",
			"password",
			"   ",
			"your supplied password does not meet the password policy requirements",
		},
		{
			"ShouldErrSamePassword",
			"john",
			"password",
			"password",
			"your supplied password does not meet the password policy requirements",
		},
		{
			"ShouldErrIncorrectOldPassword",
			"john",
			"wrong_password",
			"newpassword",
			"incorrect password",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				config := DefaultFileAuthenticationBackendConfiguration
				config.Path = path

				provider := NewFileUserProvider(&config)

				assert.NoError(t, provider.StartupCheck())

				err := provider.ChangePassword(tc.username, tc.oldPassword, tc.newPassword)

				if tc.err == "" {
					assert.NoError(t, err)

					// Verify the new password works by resetting the provider.
					provider = NewFileUserProvider(&config)

					assert.NoError(t, provider.StartupCheck())

					ok, err := provider.CheckUserPassword(tc.username, tc.newPassword)
					assert.NoError(t, err)
					assert.True(t, ok)
				} else {
					assert.ErrorContains(t, err, tc.err)
				}
			})
		})
	}
}

func TestShouldChangePasswordHashError(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mock := NewMockHash(ctrl)
		provider.hash = mock

		mock.EXPECT().Hash("newpassword").Return(nil, fmt.Errorf("failed to mock hash"))

		err := provider.ChangePassword("john", "password", "newpassword")
		assert.ErrorContains(t, err, "operation failed")
	})
}

func TestShouldChangePasswordSaveError(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		db := NewFileUserDatabase(path, false, false, nil)
		assert.NoError(t, db.Load())

		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mock := NewMockFileUserDatabase(ctrl)

		provider.database = mock

		details, _ := db.GetUserDetails("john")

		gomock.InOrder(
			mock.EXPECT().GetUserDetails("john").Return(details, nil),
			mock.EXPECT().GetUserDetails("john").Return(details, nil),
			mock.EXPECT().SetUserDetails("john", gomock.Any()),
			mock.EXPECT().Save().Return(fmt.Errorf("failed to mock save")),
			mock.EXPECT().SetUserDetails("john", gomock.Any()),
		)

		err := provider.ChangePassword("john", "password", "newpassword")
		assert.ErrorContains(t, err, "operation failed")
	})
}

func TestFileUserProviderClearExtraAttribute(t *testing.T) {
	testCases := []struct {
		name      string
		username  string
		attribute string
		expected  map[string]any
		err       string
	}{
		{
			"ShouldClearAnAttributeWhichIsSet",
			"john",
			"example",
			nil,
			"",
		},
		{
			"ShouldSkipAnAttributeWhichIsNotSet",
			"john",
			"nonexistent",
			map[string]any{"example": "123"},
			"",
		},
		{
			"ShouldErrorOnAnUnknownUser",
			"nonexistent",
			"example",
			nil,
			"user not found : user not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContentExtra, func(path string) {
				config := DefaultFileAuthenticationBackendConfiguration
				config.Path = path
				config.ExtraAttributes = map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: "string"}}

				provider := NewFileUserProvider(&config)

				require.NoError(t, provider.StartupCheck())

				err := provider.ClearExtraAttribute(tc.username, tc.attribute)

				if tc.err != "" {
					assert.EqualError(t, err, tc.err)

					return
				}

				require.NoError(t, err)

				database := NewFileUserDatabase(path, false, false, getExtra(&config))

				require.NoError(t, database.Load())

				details, err := database.GetUserDetails(tc.username)

				require.NoError(t, err)
				assert.Equal(t, tc.expected, details.Extra)
			})
		})
	}
}

func TestFileUserProviderClearExtraAttributeShouldNotMutateDetailsHeldByCallers(t *testing.T) {
	WithDatabase(t, UserDatabaseContentExtra, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.ExtraAttributes = map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: "string"}}

		provider := NewFileUserProvider(&config)
		require.NoError(t, provider.StartupCheck())

		held, err := provider.GetDetailsExtended("john")
		require.NoError(t, err)

		var wg sync.WaitGroup

		wg.Go(func() {
			for range 1000 {
				_ = held.Extra["example"]
			}
		})

		require.NoError(t, provider.ClearExtraAttribute("john", "example"))

		wg.Wait()

		assert.Equal(t, map[string]any{"example": "123"}, held.Extra)

		after, err := provider.GetDetailsExtended("john")
		require.NoError(t, err)

		assert.Empty(t, after.Extra)
	})
}

func TestFileUserProviderConcurrentUpdatesShouldNotRevertEachOther(t *testing.T) {
	WithDatabase(t, UserDatabaseContentExtra, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.ExtraAttributes = map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: "string"}}

		provider := NewFileUserProvider(&config)
		require.NoError(t, provider.StartupCheck())

		var wg sync.WaitGroup

		wg.Go(func() {
			assert.NoError(t, provider.ChangePassword("john", "password", "a-new-password"))
		})

		wg.Go(func() {
			assert.NoError(t, provider.ClearExtraAttribute("john", "example"))
		})

		wg.Wait()

		valid, err := provider.CheckUserPassword("john", "a-new-password")
		require.NoError(t, err)
		assert.True(t, valid)

		details, err := provider.GetDetailsExtended("john")
		require.NoError(t, err)
		assert.Empty(t, details.Extra)
	})
}

func TestFileUserProviderListUsers(t *testing.T) {
	testCases := []struct {
		Name     string
		content  []byte
		setup    func(t *testing.T, provider *FileUserProvider, path string)
		err      string
		expected []string

		displayName string
	}{
		{
			Name:     "ShouldListAllUsersIncludingDisabled",
			content:  UserDatabaseContent,
			expected: []string{"bob", "dis", "enumeration", "harry", "james", "john"},

			displayName: "Harry Potter",
		},
		{
			Name:    "ShouldReloadChangedDatabase",
			content: UserDatabaseContent,
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))
			},
			expected: []string{"bob", "dis", "enumeration", "harry", "james", "john"},

			displayName: "Harry External",
		},
		{
			Name:    "ShouldReturnReloadError",
			content: UserDatabaseContent,
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentMalformed, 0600))
			},
			err: "failed to reload user database: failed to reload: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name:    "ShouldIgnoreReloadCooldown",
			content: UserDatabaseContent,
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.timeoutReload = time.Now().Add(time.Hour)

				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))
			},
			expected: []string{"bob", "dis", "enumeration", "harry", "james", "john"},

			displayName: "Harry Potter",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, tc.content, func(path string) {
				provider := newTestFileUserProviderFromPath(t, path)

				provider.timeoutReload = time.Now().Add(-time.Second)

				if tc.setup != nil {
					tc.setup(t, provider, path)
				}

				users, err := provider.ListUsers()

				if tc.err != "" {
					assert.Nil(t, users)
					assert.EqualError(t, err, tc.err)

					return
				}

				require.NoError(t, err)

				actual := make([]string, 0, len(users))

				var displayName string

				for _, user := range users {
					actual = append(actual, user.Username)

					if user.Username == "harry" {
						displayName = user.DisplayName
					}
				}

				assert.Equal(t, tc.displayName, displayName)

				assert.ElementsMatch(t, tc.expected, actual)
			})
		})
	}
}

func TestFileUserProviderGetUser(t *testing.T) {
	testCases := []struct {
		Name     string
		username string
		err      string
		disabled bool
		email    string
	}{
		{
			Name:     "ShouldReturnUser",
			username: "john",
			email:    "john.doe@authelia.com",
		},
		{
			Name:     "ShouldReturnDisabledUser",
			username: "dis",
			disabled: true,
			email:    "disabled@authelia.com",
		},
		{
			Name:     "ShouldErrorOnUnknownUser",
			username: "unknown",
			err:      "user not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				provider := newTestFileUserProviderFromPath(t, path)

				user, err := provider.GetUser(tc.username)

				if tc.err != "" {
					assert.Nil(t, user)
					assert.EqualError(t, err, tc.err)

					return
				}

				require.NoError(t, err)

				assert.Equal(t, tc.username, user.Username)
				assert.Equal(t, []string{tc.email}, user.Emails)
			})
		})
	}
}

func TestFileUserProviderManagementDelegation(t *testing.T) {
	user := &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}}
	mask := []string{"display_name"}

	testCases := []struct {
		Name     string
		call     func(p *FileUserProvider) any
		nilValue any
		expected any
	}{
		{
			Name:     "ShouldDelegateListGroups",
			call:     func(p *FileUserProvider) any { _, err := p.ListGroups(); return err },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateDeleteGroup",
			call:     func(p *FileUserProvider) any { return p.DeleteGroup("group") },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateAddGroup",
			call:     func(p *FileUserProvider) any { return p.AddGroup("group") },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateAddUser",
			call:     func(p *FileUserProvider) any { return p.AddUser(user) },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateUpdateUserWithMask",
			call:     func(p *FileUserProvider) any { return p.UpdateUserWithMask("john", user, mask) },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateDeleteUser",
			call:     func(p *FileUserProvider) any { return p.DeleteUser("john") },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateValidateUserData",
			call:     func(p *FileUserProvider) any { return p.ValidateUserData(user) },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateValidatePartialUpdate",
			call:     func(p *FileUserProvider) any { return p.ValidatePartialUpdate(user, mask) },
			nilValue: errTestManagementNotConfigured,
			expected: errTestManagementStub,
		},
		{
			Name:     "ShouldDelegateGetRequiredAttributes",
			call:     func(p *FileUserProvider) any { return p.GetRequiredAttributes() },
			nilValue: []string{},
			expected: []string{"stub"},
		},
		{
			Name:     "ShouldDelegateGetSupportedAttributes",
			call:     func(p *FileUserProvider) any { return p.GetSupportedAttributes() },
			nilValue: map[string]UserManagementAttributeMetadata{},
			expected: map[string]UserManagementAttributeMetadata{"stub": {Type: Text}},
		},
		{
			Name:     "ShouldReportExtraAttribute",
			call:     func(p *FileUserProvider) any { return p.IsExtraAttribute("example") },
			nilValue: true,
			expected: true,
		},
		{
			Name:     "ShouldNotReportUnknownExtraAttribute",
			call:     func(p *FileUserProvider) any { return p.IsExtraAttribute("unknown") },
			nilValue: false,
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			provider := NewFileUserProvider(&schema.AuthenticationBackendFile{
				ExtraAttributes: map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: ValueTypeString}},
			})

			provider.Management = nil

			assert.Equal(t, tc.nilValue, tc.call(provider))

			provider.Management = &stubFileUserManagement{}

			assert.Equal(t, tc.expected, tc.call(provider))
		})
	}
}

func TestShouldErrorPermissionsOnLocalFS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping test due to being on windows")
	}

	dir := t.TempDir()

	_ = os.Mkdir(filepath.Join(dir, "noperms"), 0000)

	f := filepath.Join(dir, "noperms", "users_database.yml")
	require.EqualError(t, checkDatabase(f), fmt.Sprintf("error checking user authentication database file: stat %s: permission denied", f))
}

func TestShouldErrorAndGenerateUserDB(t *testing.T) {
	testCases := []struct {
		name string
		file string
	}{
		{"ShouldGenerateYAML", "users_database.yml"},
		{"ShouldGenerateYAMLLong", "users_database.yaml"},
		{"ShouldGenerateTOML", "users_database.toml"},
		{"ShouldGenerateJSON", "users_database.json"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), tc.file)

			require.EqualError(t, checkDatabase(f), fmt.Sprintf("user authentication database file doesn't exist at path '%s' and has been generated", f))

			model := &FileDatabaseModel{}

			require.NoError(t, model.Read(f))
			require.Contains(t, model.Users, "authelia")

			user := model.Users["authelia"]

			assert.True(t, user.Disabled)
			assert.Equal(t, "Test User", user.DisplayName)
			assert.Equal(t, "authelia@authelia.com", user.Email)
			assert.Equal(t, []string{"admins", "dev"}, user.Groups)
			assert.Equal(t, "$argon2id$v=19$m=32768,t=1,p=8$eUhVT1dQa082YVk2VUhDMQ$E8QI4jHbUBt3EdsU1NFDu4Bq5jObKNx7nBKSn1EYQxk", user.Password)
		})
	}
}

func TestShouldErrorFailCreateDB(t *testing.T) {
	dir := t.TempDir()

	assert.NoError(t, os.Mkdir(filepath.Join(dir, "x"), 0000))

	f := filepath.Join(dir, "x", "users.yml")

	provider := NewFileUserProvider(&schema.AuthenticationBackendFile{Path: f, Password: schema.DefaultPasswordConfig})

	require.NotNil(t, provider)

	assert.EqualError(t, provider.StartupCheck(), "one or more errors occurred checking the authentication database")

	assert.NotNil(t, provider.database)

	reloaded, err := provider.Reload()

	assert.False(t, reloaded)
	assert.EqualError(t, err, fmt.Sprintf("failed to reload: error reading the authentication database: failed to read the '%s' file: open %s: permission denied", f, f))
}

func TestShouldErrorBadPasswordConfig(t *testing.T) {
	dir := t.TempDir()

	f := filepath.Join(dir, "users.yml")

	require.NoError(t, os.WriteFile(f, UserDatabaseContent, 0600))

	provider := NewFileUserProvider(&schema.AuthenticationBackendFile{Path: f})

	require.NotNil(t, provider)

	assert.EqualError(t, provider.StartupCheck(), "failed to initialize hash settings: argon2 validation error: parameter is invalid: parameter 't' must be between 1 and 2147483647 but is set to '0'")
}

func TestShouldNotPanicOnNilDB(t *testing.T) {
	dir := t.TempDir()

	f := filepath.Join(dir, "users.yml")

	assert.NoError(t, os.WriteFile(f, UserDatabaseContent, 0600))

	provider := &FileUserProvider{
		config:        &schema.AuthenticationBackendFile{Path: f, Password: schema.DefaultPasswordConfig},
		timeoutReload: time.Now().Add(-1 * time.Second),
	}

	assert.NoError(t, provider.StartupCheck())
	assert.NoError(t, provider.Close())
}

func TestShouldHandleBadConfig(t *testing.T) {
	dir := t.TempDir()

	f := filepath.Join(dir, "users.yml")

	assert.NoError(t, os.WriteFile(f, UserDatabaseContentExtra, 0600))

	provider := &FileUserProvider{
		config:        &schema.AuthenticationBackendFile{Path: f, Password: schema.DefaultPasswordConfig, ExtraAttributes: map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: "integer"}}},
		mutex:         sync.Mutex{},
		timeoutReload: time.Now().Add(-1 * time.Second),
	}

	assert.EqualError(t, provider.StartupCheck(), "error decoding the authentication database: error occurred validating extra attributes for user 'john': attribute 'example' has the known type 'string' but 'integer' is the expected type")
}

func TestShouldReloadDatabase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.yml")

	testCases := []struct {
		name     string
		setup    func(t *testing.T, provider *FileUserProvider)
		expected bool
		err      string
	}{
		{
			"ShouldSkipReloadRecentlyReloaded",
			func(t *testing.T, provider *FileUserProvider) {
				provider.timeoutReload = time.Now().Add(time.Minute)
			},
			false,
			"watcher on cooldown",
		},
		{
			"ShouldReloadWithoutError",
			func(t *testing.T, provider *FileUserProvider) {
				provider.timeoutReload = time.Now().Add(time.Minute * -1)
			},
			true,
			"",
		},
		{
			"ShouldNotReloadWithNoContent",
			func(t *testing.T, provider *FileUserProvider) {
				p := filepath.Join(dir, "empty.yml")

				_, _ = os.Create(p)

				provider.timeoutReload = time.Now().Add(time.Minute * -1)

				provider.config.Path = p

				provider.database = NewFileUserDatabase(p, provider.config.Search.Email, provider.config.Search.CaseInsensitive, nil)
			},
			false,
			"error reading the authentication database: no file content",
		},
	}

	require.NoError(t, os.WriteFile(path, UserDatabaseContent, 0600))

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			provider := NewFileUserProvider(&schema.AuthenticationBackendFile{
				Path:     path,
				Password: schema.DefaultPasswordConfig,
				ExtraAttributes: map[string]schema.AuthenticationBackendExtraAttribute{
					"example": {
						ValueType: "string",
					},
				},
			})

			tc.setup(t, provider)

			actual, theError := provider.Reload()

			assert.Equal(t, tc.expected, actual)

			if tc.err == "" {
				assert.NoError(t, theError)
			} else {
				assert.EqualError(t, theError, tc.err)
			}
		})
	}
}

func TestShouldCheckUserArgon2idPasswordIsCorrect(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("john", "password")

		assert.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestShouldCheckUserSHA512PasswordIsCorrect(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("harry", "password")

		assert.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestShouldCheckUserPasswordIsWrong(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("john", "wrong_password")

		assert.NoError(t, err)
		assert.False(t, ok)
	})
}

func TestShouldCheckUserPasswordIsWrongForEnumerationCompare(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("enumeration", "wrong_password")
		assert.NoError(t, err)
		assert.False(t, ok)
	})
}

func TestShouldCheckUserPasswordOfUserThatDoesNotExist(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("fake", "password")
		assert.Error(t, err)
		assert.Equal(t, false, ok)
		assert.EqualError(t, err, "user not found")
	})
}

func TestShouldRetrieveUserDetails(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		details, err := provider.GetDetails("john")
		assert.NoError(t, err)
		assert.Equal(t, "john", details.Username)
		assert.Equal(t, []string{"john.doe@authelia.com"}, details.Emails)
		assert.Equal(t, []string{"admins", "dev"}, details.Groups)

		extended, err := provider.GetDetailsExtended("john")
		assert.NoError(t, err)
		assert.Equal(t, "john", extended.Username)
		assert.Equal(t, []string{"john.doe@authelia.com"}, extended.Emails)
		assert.Equal(t, []string{"admins", "dev"}, extended.Groups)
	})
}

func TestShouldErrOnUserDetailsNoUser(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		details, err := provider.GetDetails("nouser")
		assert.Nil(t, details)
		assert.Equal(t, err, ErrUserNotFound)

		details, err = provider.GetDetails("dis")
		assert.Nil(t, details)
		assert.Equal(t, err, ErrUserNotFound)

		extended, err := provider.GetDetailsExtended("dis")
		assert.Nil(t, extended)
		assert.Equal(t, err, ErrUserNotFound)
	})
}

func TestShouldUpdatePassword(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		err := provider.UpdatePassword("harry", "newpassword")
		assert.NoError(t, err)

		// Reset the provider to force a read from disk.
		provider = NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("harry", "newpassword")
		assert.NoError(t, err)
		assert.True(t, ok)
	})
}

// Checks both that the hashing algo changes and that it removes {CRYPT} from the start.
func TestShouldUpdatePasswordHashingAlgorithmToArgon2id(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		db, ok := provider.database.(*FileUserDatabase)
		require.True(t, ok)

		assert.True(t, strings.HasPrefix(db.Users["harry"].Password.Encode(), "$6$"))

		err := provider.UpdatePassword("harry", "newpassword")
		assert.NoError(t, err)

		// Reset the provider to force a read from disk.
		provider = NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err = provider.CheckUserPassword("harry", "newpassword")
		assert.NoError(t, err)
		assert.True(t, ok)
		assert.True(t, strings.HasPrefix(db.Users["harry"].Password.Encode(), "$argon2id$"))
	})
}

func TestShouldUpdatePasswordHashingAlgorithmToSHA512(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Password.Algorithm = "sha2crypt"
		config.Password.SHA2Crypt.Iterations = 50000

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		db, ok := provider.database.(*FileUserDatabase)
		require.True(t, ok)

		assert.True(t, strings.HasPrefix(db.Users["john"].Password.Encode(), "$argon2id$"))

		err := provider.UpdatePassword("john", "newpassword")
		assert.NoError(t, err)

		// Reset the provider to force a read from disk.
		provider = NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err = provider.CheckUserPassword("john", "newpassword")
		assert.NoError(t, err)
		assert.True(t, ok)
		assert.True(t, strings.HasPrefix(db.Users["john"].Password.Encode(), "$6$"))
	})
}

func TestShouldErrOnUpdatePasswordNoUser(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		assert.Equal(t, provider.UpdatePassword("nousers", "newpassword"), ErrUserNotFound)
		assert.Equal(t, provider.UpdatePassword("dis", "example"), ErrUserNotFound)
	})
}

func TestFileUserProviderShouldNotDeadlockOnUpdatePassword(t *testing.T) {
	const (
		concurrency = 8
		iterations  = 50
		timeout     = 30 * time.Second
	)

	hash, err := plaintext.New()
	require.NoError(t, err)

	update := func(provider *FileUserProvider) {
		for i := 0; i < iterations; i++ {
			_ = provider.UpdatePassword("john", "apple123")
		}
	}

	reload := func(provider *FileUserProvider) {
		for i := 0; i < iterations; i++ {
			_, _ = provider.Reload()
		}
	}

	details := func(provider *FileUserProvider) {
		for i := 0; i < iterations; i++ {
			_, _ = provider.GetDetails("john")
		}
	}

	testCases := []struct {
		name    string
		workers []func(provider *FileUserProvider)
	}{
		{
			"ShouldNotDeadlockWithConcurrentUpdates",
			[]func(provider *FileUserProvider){update},
		},
		{
			"ShouldNotDeadlockWithConcurrentUpdatesAndReloads",
			[]func(provider *FileUserProvider){update, reload},
		},
		{
			"ShouldNotDeadlockWithConcurrentUpdatesReloadsAndReads",
			[]func(provider *FileUserProvider){update, reload, details},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				config := DefaultFileAuthenticationBackendConfiguration
				config.Path = path

				provider := NewFileUserProvider(&config)

				require.NoError(t, provider.StartupCheck())

				provider.hash = hash

				done := make(chan struct{})

				go func() {
					defer close(done)

					wg := &sync.WaitGroup{}

					for _, worker := range tc.workers {
						for i := 0; i < concurrency; i++ {
							wg.Add(1)

							go func() {
								defer wg.Done()

								worker(provider)
							}()
						}
					}

					wg.Wait()
				}()

				select {
				case <-done:
					require.NoError(t, provider.UpdatePassword("john", "apple123"))
				case <-time.After(timeout):
					t.Fatalf("deadlock detected: the concurrent workload did not complete within %s", timeout)
				}
			})
		})
	}
}

func TestFileUserProviderUpdatePassword(t *testing.T) {
	testCases := []struct {
		Name     string
		username string
		setup    func(t *testing.T, provider *FileUserProvider, path string)
		hook     func(t *testing.T, provider *FileUserProvider, path string)
		err      string
		expect   func(t *testing.T, provider *FileUserProvider, path string)
	}{
		{
			Name:     "ShouldNotLoseConcurrentUpdateUserWithMask",
			username: "john",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &loadCountingDatabase{FileUserProviderDatabase: provider.database}
			},
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.UpdateUserWithMask("john", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "Johnny"}, []string{AttributeGivenName}))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assert.Equal(t, 0, provider.database.(*loadCountingDatabase).loads)

				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetailsExtended("john")
				require.NoError(t, err)
				assert.Equal(t, "Johnny", details.GivenName)

				assertTestFileUserProviderPassword(t, reloaded, "john", "apple123")
			},
		},
		{
			Name:     "ShouldReloadWhenFileChangedOnDisk",
			username: "john",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &loadCountingDatabase{FileUserProviderDatabase: provider.database}
			},
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assert.Equal(t, 1, provider.database.(*loadCountingDatabase).loads)

				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetails("harry")
				require.NoError(t, err)
				assert.Equal(t, "Harry External", details.DisplayName)

				assertTestFileUserProviderPassword(t, reloaded, "john", "apple123")
			},
		},
		{
			Name:     "ShouldReloadWhenFileRevertedToOwnSave",
			username: "john",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.UpdatePassword("john", "first"))

				saved := path + ".saved"

				require.NoError(t, os.Rename(path, saved))
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))

				provider.timeoutReload = time.Time{}

				reloaded, err := provider.Reload()
				require.NoError(t, err)
				require.True(t, reloaded)

				require.NoError(t, os.Rename(saved, path))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetails("harry")
				require.NoError(t, err)
				assert.Equal(t, "Harry Potter", details.DisplayName)

				assertTestFileUserProviderPassword(t, reloaded, "john", "apple123")
			},
		},
		{
			Name:     "ShouldReloadWhenFileRevertedToPreSaveContent",
			username: "john",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.UpdateUserWithMask("harry", &UserDetailsExtended{UserDetails: &UserDetails{Username: "harry"}, GivenName: "Changed"}, []string{AttributeGivenName}))
				require.NoError(t, os.WriteFile(path, UserDatabaseContent, 0600))

				provider.database = &loadCountingDatabase{FileUserProviderDatabase: provider.database}
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assert.Equal(t, 1, provider.database.(*loadCountingDatabase).loads)

				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetailsExtended("harry")
				require.NoError(t, err)
				assert.Equal(t, "", details.GivenName)

				assertTestFileUserProviderPassword(t, reloaded, "john", "apple123")
			},
		},
		{
			Name:     "ShouldWriteWhenFileRemoved",
			username: "john",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.Remove(path))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserProviderPassword(t, newTestFileUserProviderFromPath(t, path), "john", "apple123")
			},
		},
		{
			Name:     "ShouldReturnErrorWhenUserDeletedConcurrently",
			username: "john",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.DeleteUser("john"))
			},
			err: "user not found",
		},
		{
			Name:     "ShouldReturnErrorForDisabledUser",
			username: "dis",
			err:      "user not found",
		},
		{
			Name:     "ShouldReturnReloadError",
			username: "john",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentMalformed, 0600))
			},
			err: "failed to reload the changed authentication database: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name:     "ShouldRestoreMemoryWhenSaveFails",
			username: "john",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &saveErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "save failed",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserProviderPassword(t, provider, "john", "password")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				provider := newTestFileUserProviderWithHashHook(t, path, tc.hook)

				if tc.setup != nil {
					tc.setup(t, provider, path)
				}

				err := provider.UpdatePassword(tc.username, "apple123")

				if tc.err == "" {
					require.NoError(t, err)
				} else {
					require.EqualError(t, err, tc.err)
				}

				if tc.expect != nil {
					tc.expect(t, provider, path)
				}
			})
		})
	}
}

func TestFileUserProviderChangePassword(t *testing.T) {
	testCases := []struct {
		Name   string
		setup  func(t *testing.T, provider *FileUserProvider, path string)
		hook   func(t *testing.T, provider *FileUserProvider, path string)
		err    string
		expect func(t *testing.T, provider *FileUserProvider, path string)
	}{
		{
			Name: "ShouldNotLoseConcurrentUpdateUserWithMask",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &loadCountingDatabase{FileUserProviderDatabase: provider.database}
			},
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.UpdateUserWithMask("john", &UserDetailsExtended{UserDetails: &UserDetails{Username: "john"}, GivenName: "Johnny"}, []string{AttributeGivenName}))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assert.Equal(t, 0, provider.database.(*loadCountingDatabase).loads)

				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetailsExtended("john")
				require.NoError(t, err)
				assert.Equal(t, "Johnny", details.GivenName)

				assertTestFileUserProviderPassword(t, reloaded, "john", "apple123")
			},
		},
		{
			Name: "ShouldReloadWhenFileChangedOnDisk",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyModified, 0600))
			},
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				reloaded := newTestFileUserProviderFromPath(t, path)

				details, err := reloaded.GetDetails("harry")
				require.NoError(t, err)
				assert.Equal(t, "Harry External", details.DisplayName)

				assertTestFileUserProviderPassword(t, reloaded, "john", "apple123")
			},
		},
		{
			Name: "ShouldRejectPasswordChangedConcurrently",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.UpdatePassword("john", "other"))
			},
			err: "incorrect password",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserProviderPassword(t, newTestFileUserProviderFromPath(t, path), "john", "other")
			},
		},
		{
			Name: "ShouldReturnErrorWhenUserDeletedConcurrently",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, provider.DeleteUser("john"))
			},
			err: "user not found : user not found",
		},
		{
			Name: "ShouldReturnErrorWhenUserDisabledConcurrently",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentExternallyDisabled, 0600))
			},
			err: "user not found",
		},
		{
			Name: "ShouldReturnReloadError",
			hook: func(t *testing.T, provider *FileUserProvider, path string) {
				require.NoError(t, os.WriteFile(path, UserDatabaseContentMalformed, 0600))
			},
			err: "operation failed : failed to reload the changed authentication database: error reading the authentication database: could not parse the YAML database: yaml: line 2: did not find expected node content",
		},
		{
			Name: "ShouldReturnAuthenticationFailedWhenMatchErrors",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &matchErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "authentication failed",
		},
		{
			Name: "ShouldRestoreMemoryWhenSaveFails",
			setup: func(t *testing.T, provider *FileUserProvider, path string) {
				provider.database = &saveErrorDatabase{FileUserProviderDatabase: provider.database}
			},
			err: "operation failed : save failed",
			expect: func(t *testing.T, provider *FileUserProvider, path string) {
				assertTestFileUserProviderPassword(t, provider, "john", "password")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				provider := newTestFileUserProviderWithHashHook(t, path, tc.hook)

				if tc.setup != nil {
					tc.setup(t, provider, path)
				}

				err := provider.ChangePassword("john", "password", "apple123")

				if tc.err == "" {
					require.NoError(t, err)
				} else {
					require.EqualError(t, err, tc.err)
				}

				if tc.expect != nil {
					tc.expect(t, provider, path)
				}
			})
		})
	}
}

type concurrentSaveDetectingDatabase struct {
	FileUserProviderDatabase

	mu         sync.Mutex
	busy       bool
	overlapped bool
	saves      int
}

func (d *concurrentSaveDetectingDatabase) Save() (err error) {
	d.mu.Lock()
	if d.busy {
		d.overlapped = true
	}

	d.busy = true
	d.saves++
	d.mu.Unlock()

	time.Sleep(5 * time.Millisecond)

	err = d.FileUserProviderDatabase.Save()

	d.mu.Lock()
	d.busy = false
	d.mu.Unlock()

	return err
}

type failingSaveFileUserDatabase struct {
	FileUserProviderDatabase

	fail bool
}

func (d *failingSaveFileUserDatabase) Save() (err error) {
	if d.fail {
		return fmt.Errorf("failed to mock the save")
	}

	return d.FileUserProviderDatabase.Save()
}

func TestFileUserProviderClearExtraAttributeShouldRestoreTheAttributeWhenTheSaveFails(t *testing.T) {
	WithDatabase(t, UserDatabaseContentExtra, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.ExtraAttributes = map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: "string"}}

		provider := NewFileUserProvider(&config)
		require.NoError(t, provider.StartupCheck())

		database := &failingSaveFileUserDatabase{FileUserProviderDatabase: provider.database, fail: true}
		provider.database = database

		assert.EqualError(t, provider.ClearExtraAttribute("john", "example"), "operation failed : failed to mock the save")

		details, err := provider.GetDetailsExtended("john")
		require.NoError(t, err)
		assert.Equal(t, "123", details.Extra["example"])

		database.fail = false

		require.NoError(t, provider.ClearExtraAttribute("john", "example"))

		reloaded := NewFileUserDatabase(path, false, false, getExtra(&config))
		require.NoError(t, reloaded.Load())

		stored, err := reloaded.GetUserDetails("john")
		require.NoError(t, err)
		assert.Empty(t, stored.Extra)
	})
}

func TestFileUserProviderGetDetailsExtendedShouldNotShareExtra(t *testing.T) {
	WithDatabase(t, UserDatabaseContentExtra, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.ExtraAttributes = map[string]schema.AuthenticationBackendExtraAttribute{"example": {ValueType: "string"}}

		provider := NewFileUserProvider(&config)
		require.NoError(t, provider.StartupCheck())

		first, err := provider.GetDetailsExtended("john")
		require.NoError(t, err)

		first.Extra["example"] = "changed"

		second, err := provider.GetDetailsExtended("john")
		require.NoError(t, err)

		assert.Equal(t, "123", second.Extra["example"])
	})
}

func TestShouldRaiseWhenLoadingMalformedDatabaseForFirstTime(t *testing.T) {
	WithDatabase(t, MalformedUserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error reading the authentication database: could not parse the YAML database: yaml: line 4: mapping values are not allowed in this context")
	})
}

func TestShouldRaiseWhenLoadingDatabaseWithBadSchemaForFirstTime(t *testing.T) {
	WithDatabase(t, BadSchemaUserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error reading the authentication database: could not validate the schema: users: non zero value required")
	})
}

func TestShouldRaiseWhenLoadingDatabaseWithBadSHA512HashesForTheFirstTime(t *testing.T) {
	WithDatabase(t, BadSHA512HashContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error decoding the authentication database: error occurred decoding the password hash for 'john': shacrypt decode error: parameter pair 'rounds00000' is not properly encoded: does not contain kv separator '='")
	})
}

func TestShouldRaiseWhenLoadingDatabaseWithBadArgon2idHashSettingsForTheFirstTime(t *testing.T) {
	WithDatabase(t, BadArgon2idHashSettingsContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error decoding the authentication database: error occurred decoding the password hash for 'john': argon2 decode error: parameter pair 'm65536' is not properly encoded: does not contain kv separator '='")
	})
}

func TestShouldRaiseWhenLoadingDatabaseWithBadArgon2idHashKeyForTheFirstTime(t *testing.T) {
	WithDatabase(t, BadArgon2idHashKeyContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error decoding the authentication database: error occurred decoding the password hash for 'john': argon2 decode error: provided encoded hash has a key value that can't be decoded: illegal base64 data at input byte 0")
	})
}

func TestShouldRaiseWhenLoadingDatabaseWithBadArgon2idHashSaltForTheFirstTime(t *testing.T) {
	WithDatabase(t, BadArgon2idHashSaltContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error decoding the authentication database: error occurred decoding the password hash for 'john': argon2 decode error: provided encoded hash has a salt value that can't be decoded: illegal base64 data at input byte 0")
	})
}

func TestShouldSupportHashPasswordWithoutCRYPT(t *testing.T) {
	WithDatabase(t, UserDatabaseWithoutCryptContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("john", "password")

		assert.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestShouldNotAllowLoginOfDisabledUsers(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("dis", "password")

		assert.False(t, ok)
		assert.EqualError(t, err, "user not found")
	})
}

func TestShouldErrorOnInvalidCaseSensitiveFile(t *testing.T) {
	WithDatabase(t, UserDatabaseContentInvalidSearchCaseInsensitive, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.Email = false
		config.Search.CaseInsensitive = true

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error loading authentication database: username 'JOHN' is not lowercase but this is required when case-insensitive search is enabled")
	})
}

func TestShouldErrorOnDuplicateEmail(t *testing.T) {
	WithDatabase(t, UserDatabaseContentInvalidSearchEmail, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.Email = true
		config.Search.CaseInsensitive = false

		provider := NewFileUserProvider(&config)

		err := provider.StartupCheck()
		assert.Regexp(t, regexp.MustCompile(`^error loading authentication database: email 'john.doe@authelia.com' is configured for more than one user \(users are '(harry|john)', '(harry|john)'\) which isn't allowed when email search is enabled$`), err.Error())
	})
}

func TestShouldNotErrorOnEmailAsUsername(t *testing.T) {
	WithDatabase(t, UserDatabaseContentSearchEmailAsUsername, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.Email = true
		config.Search.CaseInsensitive = false

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())
	})
}

func TestShouldErrorOnEmailAsUsernameWithDuplicateEmail(t *testing.T) {
	WithDatabase(t, UserDatabaseContentInvalidSearchEmailAsUsername, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.Email = true
		config.Search.CaseInsensitive = false

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error loading authentication database: email 'john.doe@authelia.com' is also a username which isn't allowed when email search is enabled")
	})
}

func TestShouldErrorOnEmailAsUsernameWithDuplicateEmailCase(t *testing.T) {
	WithDatabase(t, UserDatabaseContentInvalidSearchEmailAsUsernameCase, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.Email = false
		config.Search.CaseInsensitive = true

		provider := NewFileUserProvider(&config)

		assert.EqualError(t, provider.StartupCheck(), "error loading authentication database: username 'john.doe@authelia.com' is configured as an email for user with username 'john' which isn't allowed when case-insensitive search is enabled")
	})
}

func TestShouldAllowLookupByEmail(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.Email = true

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("john", "password")

		assert.NoError(t, err)
		assert.True(t, ok)

		ok, err = provider.CheckUserPassword("john.doe@authelia.com", "password")

		assert.NoError(t, err)
		assert.True(t, ok)

		ok, err = provider.CheckUserPassword("JOHN.doe@authelia.com", "password")

		assert.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestShouldAllowLookupCI(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Path = path
		config.Search.CaseInsensitive = true

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ok, err := provider.CheckUserPassword("john", "password")

		assert.NoError(t, err)
		assert.True(t, ok)

		ok, err = provider.CheckUserPassword("John", "password")

		assert.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestShouldRegenerateAliasesOnReload(t *testing.T) {
	testCases := []struct {
		name            string
		searchEmail     bool
		searchCI        bool
		expectedEmails  map[string]string
		expectedAliases map[string]string
	}{
		{
			"ShouldRegenerateNothing",
			false,
			false,
			map[string]string{},
			map[string]string{},
		},
		{
			"ShouldRegenerateEmails",
			true,
			false,
			map[string]string{"john.doe@authelia.com": "john"},
			map[string]string{},
		},
		{
			"ShouldRegenerateAliases",
			false,
			true,
			map[string]string{},
			map[string]string{"john": "john"},
		},
		{
			"ShouldRegenerateEmailsAndAliases",
			true,
			true,
			map[string]string{"john.doe@authelia.com": "john"},
			map[string]string{"john": "john"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			WithDatabase(t, UserDatabaseContent, func(path string) {
				database := NewFileUserDatabase(path, tc.searchEmail, tc.searchCI, nil)

				require.NoError(t, database.Load())

				require.NoError(t, os.WriteFile(path, UserDatabaseContentSingleUser, fileAuthenticationMode))
				require.NoError(t, database.Load())

				assert.Equal(t, tc.expectedEmails, database.Emails)
				assert.Equal(t, tc.expectedAliases, database.Aliases)

				_, err := database.GetUserDetails("harry")
				assert.EqualError(t, err, "user not found")

				_, err = database.GetUserDetails("harry.potter@authelia.com")
				assert.EqualError(t, err, "user not found")
			})
		})
	}
}

func TestNewFileCryptoHashFromConfig(t *testing.T) {
	testCases := []struct {
		name     string
		have     schema.AuthenticationBackendFilePassword
		expected any
		err      string
	}{
		{
			"ShouldCreatePBKDF2",
			schema.AuthenticationBackendFilePassword{
				Algorithm: "pbkdf2",
				PBKDF2: schema.AuthenticationBackendFilePasswordPBKDF2{
					Variant:    "sha256",
					Iterations: 100000,
					SaltLength: 16,
				},
			},
			&pbkdf2.Hasher{},
			"",
		},
		{
			"ShouldCreateScrypt",
			schema.AuthenticationBackendFilePassword{
				Algorithm: "scrypt",
				Scrypt: schema.AuthenticationBackendFilePasswordScrypt{
					Iterations:  12,
					SaltLength:  16,
					Parallelism: 1,
					BlockSize:   1,
					KeyLength:   32,
				},
			},
			&scrypt.Hasher{},
			"",
		},
		{
			"ShouldCreateBcrypt",
			schema.AuthenticationBackendFilePassword{
				Algorithm: "bcrypt",
				Bcrypt: schema.AuthenticationBackendFilePasswordBcrypt{
					Variant: "standard",
					Cost:    12,
				},
			},
			&bcrypt.Hasher{},
			"",
		},
		{
			"ShouldFailToCreateScryptInvalidParameter",
			schema.AuthenticationBackendFilePassword{
				Algorithm: "scrypt",
			},
			nil,
			"failed to initialize hash settings: scrypt validation error: parameter is invalid: parameter 'iterations' must be between 1 and 58 but is set to '0'",
		},
		{
			"ShouldFailUnknown",
			schema.AuthenticationBackendFilePassword{
				Algorithm: "unknown",
			},
			nil,
			"algorithm 'unknown' is unknown",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, theError := NewFileCryptoHashFromConfig(tc.have)

			if tc.err == "" {
				assert.NoError(t, theError)
				require.NotNil(t, actual)
				assert.IsType(t, tc.expected, actual)
			} else {
				assert.EqualError(t, theError, tc.err)
				assert.Nil(t, actual)
			}
		})
	}
}

func TestHashError(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		config := DefaultFileAuthenticationBackendConfiguration
		config.Search.CaseInsensitive = true
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mock := NewMockHash(ctrl)
		provider.hash = mock

		mock.EXPECT().Hash("apple123").Return(nil, fmt.Errorf("failed to mock hash"))

		assert.EqualError(t, provider.UpdatePassword("john", "apple123"), "failed to mock hash")
	})
}

func TestDatabaseError(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		db := NewFileUserDatabase(path, false, false, nil)
		assert.NoError(t, db.Load())

		config := DefaultFileAuthenticationBackendConfiguration
		config.Search.CaseInsensitive = true
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mock := NewMockFileUserDatabase(ctrl)

		provider.database = mock

		gomock.InOrder(
			mock.EXPECT().GetUserDetails("john").Return(db.GetUserDetails("john")),
			mock.EXPECT().SetUserDetails("john", gomock.Any()),
			mock.EXPECT().Save().Return(fmt.Errorf("failed to mock save")),
			mock.EXPECT().SetUserDetails("john", gomock.Any()),
		)

		assert.EqualError(t, provider.UpdatePassword("john", "apple123"), "failed to mock save")
	})
}

func TestDatabaseErrorExtended(t *testing.T) {
	WithDatabase(t, UserDatabaseContent, func(path string) {
		db := NewFileUserDatabase(path, false, false, nil)
		assert.NoError(t, db.Load())

		config := DefaultFileAuthenticationBackendConfiguration
		config.Search.CaseInsensitive = true
		config.Path = path

		provider := NewFileUserProvider(&config)

		assert.NoError(t, provider.StartupCheck())

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		mock := NewMockFileUserDatabase(ctrl)

		provider.database = mock

		gomock.InOrder(
			mock.EXPECT().GetUserDetails("john").Return(FileUserDatabaseUserDetails{}, fmt.Errorf("bad")),
		)

		details, err := provider.GetDetailsExtended("john")
		assert.Nil(t, details)
		assert.EqualError(t, err, "bad")
	})
}

var (
	DefaultFileAuthenticationBackendConfiguration = schema.AuthenticationBackendFile{
		Path:     "",
		Password: schema.DefaultCIPasswordConfig,
	}
)

var UserDatabaseContent = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev

  harry:
    displayname: "Harry Potter"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: harry.potter@authelia.com
    groups: []

  bob:
    displayname: "Bob Dylan"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: bob.dylan@authelia.com
    groups:
      - dev

  james:
    displayname: "James Dean"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: james.dean@authelia.com


  enumeration:
    displayname: "Enumeration"
    password: "$argon2id$v=19$m=131072,p=8$BpLnfgDsc2WD8F2q$O126GHPeZ5fwj7OLSs7PndXsTbje76R+QW9/EGfhkJg"
    email: enumeration@authelia.com


  dis:
    displayname: "Enumeration"
    password: "$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    disabled: true
    email: disabled@authelia.com
`)

var UserDatabaseContentSingleUser = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
`)

var UserDatabaseContentExtra = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
    extra:
      example: '123'
`)

var UserDatabaseContentInvalidSearchCaseInsensitive = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev

  JOHN:
    displayname: "Harry Potter"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: harry.potter@authelia.com
    groups: []
`)

var UserDatabaseContentInvalidSearchEmail = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev

  harry:
    displayname: "Harry Potter"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: john.doe@authelia.com
    groups: []
`)

var UserDatabaseContentSearchEmailAsUsername = []byte(`
users:
  john.doe@authelia.com:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev

  harry:
    displayname: "Harry Potter"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: harry.potter@authelia.com
    groups: []
`)

var UserDatabaseContentInvalidSearchEmailAsUsername = []byte(`
users:
  john.doe@authelia.com:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john@authelia.com
    groups:
      - admins
      - dev

  harry:
    displayname: "Harry Potter"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: john.doe@authelia.com
    groups: []
`)

var UserDatabaseContentInvalidSearchEmailAsUsernameCase = []byte(`
users:
  john.doe@authelia.com:
    displayname: "John Doe"
    password: "{CRYPT}$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: JOHN@authelia.com
    groups:
      - admins
      - dev

  john:
    displayname: "John Potter"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: john.doe@authelia.com
    groups: []
`)

var MalformedUserDatabaseContent = []byte(`
users
john
email: john.doe@authelia.com
groups:
- admins
- dev
`)

// The YAML is valid but the root key is user instead of users.
var BadSchemaUserDatabaseContent = []byte(`
user:
  john:
    displayname: "John Doe"
    password: "{CRYPT}$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
`)

var UserDatabaseWithoutCryptContent = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
  james:
    displayname: "James Dean"
    password: "$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: james.dean@authelia.com
`)

var BadSHA512HashContent = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "$6$rounds00000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
  james:
    displayname: "James Dean"
    password: "$6$rounds=500000$jgiCMRyGXzoqpxS3$w2pJeZnnH8bwW3zzvoMWtTRfQYsHbWbD/hquuQ5vUeIyl9gdwBIt6RWk2S6afBA0DPakbeWgD/4SZPiS0hYtU/"
    email: james.dean@authelia.com
`)

var BadArgon2idHashSettingsContent = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "$argon2id$v=19$m65536,t3,p2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
  james:
    displayname: "James Dean"
    password: "$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: james.dean@authelia.com
`)

var BadArgon2idHashKeyContent = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$^^vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
`)

var BadArgon2idHashSaltContent = []byte(`
users:
  john:
    displayname: "John Doe"
    password: "$argon2id$v=19$m=65536,t=3,p=2$^^LnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM"
    email: john.doe@authelia.com
    groups:
      - admins
      - dev
`)

var (
	errTestManagementNotConfigured = errors.New("user management is not configured for this provider")
	errTestManagementStub          = errors.New("stub")
)

type stubFileUserManagement struct{}

func (s *stubFileUserManagement) AddUser(userData *UserDetailsExtended) (err error) {
	return errTestManagementStub
}

func (s *stubFileUserManagement) UpdateUserWithMask(username string, userData *UserDetailsExtended, updateMask []string) (err error) {
	return errTestManagementStub
}

func (s *stubFileUserManagement) DeleteUser(username string) (err error) {
	return errTestManagementStub
}

func (s *stubFileUserManagement) AddGroup(newGroup string) error {
	return errTestManagementStub
}

func (s *stubFileUserManagement) DeleteGroup(group string) (err error) {
	return errTestManagementStub
}

func (s *stubFileUserManagement) ListGroups() ([]string, error) {
	return nil, errTestManagementStub
}

func (s *stubFileUserManagement) GetRequiredAttributes() []string {
	return []string{"stub"}
}

func (s *stubFileUserManagement) GetSupportedAttributes() map[string]UserManagementAttributeMetadata {
	return map[string]UserManagementAttributeMetadata{"stub": {Type: Text}}
}

func (s *stubFileUserManagement) ValidateUserData(userData *UserDetailsExtended) error {
	return errTestManagementStub
}

func (s *stubFileUserManagement) ValidatePartialUpdate(userData *UserDetailsExtended, updateMask []string) error {
	return errTestManagementStub
}

func WithDatabase(t *testing.T, content []byte, f func(path string)) {
	t.Helper()

	dir := t.TempDir()

	db, err := os.CreateTemp(dir, "users_database.*.yml")
	require.NoError(t, err)

	_, err = db.Write(content)
	require.NoError(t, err)

	f(db.Name())

	require.NoError(t, db.Close())
}

func TestShouldNotStartReloadCooldownWhenContentUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.yml")

	require.NoError(t, os.WriteFile(path, UserDatabaseContent, 0600))

	provider := NewFileUserProvider(&schema.AuthenticationBackendFile{Path: path, Password: schema.DefaultPasswordConfig})

	require.NoError(t, provider.StartupCheck())

	reloaded, err := provider.Reload()

	assert.False(t, reloaded)
	assert.NoError(t, err)
	assert.False(t, time.Now().Before(provider.timeoutReload))

	_, err = provider.GetDetails("harry")
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(path, bytes.Replace(UserDatabaseContent, []byte("harry:"), []byte("harold:"), 1), 0600))

	reloaded, err = provider.Reload()

	assert.True(t, reloaded)
	assert.NoError(t, err)

	_, err = provider.GetDetails("harold")
	assert.NoError(t, err)

	require.NoError(t, provider.UpdatePassword("john", "apple123"))

	reloaded, err = provider.Reload()

	assert.False(t, reloaded)
	assert.EqualError(t, err, "watcher on cooldown")
}

func newTestFileUserProviderWithHashHook(t *testing.T, path string, hook func(t *testing.T, provider *FileUserProvider, path string)) *FileUserProvider {
	t.Helper()

	config := DefaultFileAuthenticationBackendConfiguration
	config.Path = path

	return newTestFileUserProviderWithConfigAndHashHook(t, &config, hook)
}

func newTestFileUserProviderWithConfigAndHashHook(t *testing.T, config *schema.AuthenticationBackendFile, hook func(t *testing.T, provider *FileUserProvider, path string)) *FileUserProvider {
	t.Helper()

	path := config.Path

	provider := NewFileUserProvider(config)

	require.NoError(t, provider.StartupCheck())

	hash, err := pbkdf2.New(pbkdf2.WithIterations(pbkdf2.IterationsMin))
	require.NoError(t, err)

	ctrl := gomock.NewController(t)

	mock := NewMockHash(ctrl)

	hooked := false

	mock.EXPECT().Hash(gomock.Any()).DoAndReturn(func(value string) (algorithm.Digest, error) {
		if value == "apple123" && hook != nil && !hooked {
			hooked = true

			hook(t, provider, path)
		}

		return hash.Hash(value)
	}).AnyTimes()

	provider.hash = mock

	return provider
}

func newTestFileUserProviderFromPath(t *testing.T, path string) *FileUserProvider {
	t.Helper()

	config := DefaultFileAuthenticationBackendConfiguration
	config.Path = path

	provider := NewFileUserProvider(&config)

	require.NoError(t, provider.StartupCheck())

	return provider
}

func assertTestFileUserProviderPassword(t *testing.T, provider *FileUserProvider, username, password string) {
	t.Helper()

	match, err := provider.CheckUserPassword(username, password)
	require.NoError(t, err)
	assert.True(t, match)
}

type loadCountingDatabase struct {
	FileUserProviderDatabase

	loads int
}

func (d *loadCountingDatabase) Load() (err error) {
	d.loads++

	return d.FileUserProviderDatabase.Load()
}

type matchErrorDatabase struct {
	FileUserProviderDatabase
}

func (d *matchErrorDatabase) GetUserDetails(username string) (details FileUserDatabaseUserDetails, err error) {
	if details, err = d.FileUserProviderDatabase.GetUserDetails(username); err != nil {
		return details, err
	}

	details.Password = schema.NewPasswordDigest(&matchErrorDigest{Digest: details.Password.Digest})

	return details, nil
}

type matchErrorDigest struct {
	algorithm.Digest
}

func (d *matchErrorDigest) MatchAdvanced(password string) (match bool, err error) {
	return false, fmt.Errorf("match failed")
}

var (
	UserDatabaseContentExternallyModified = bytes.Replace(UserDatabaseContent, []byte(`displayname: "Harry Potter"`), []byte(`displayname: "Harry External"`), 1)
	UserDatabaseContentExternallyDisabled = bytes.Replace(UserDatabaseContent, []byte("  john:\n"), []byte("  john:\n    disabled: true\n"), 1)
	UserDatabaseContentMalformed          = []byte("users: [")
)
