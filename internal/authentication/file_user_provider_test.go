// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-crypt/crypt/algorithm/bcrypt"
	"github.com/go-crypt/crypt/algorithm/pbkdf2"
	"github.com/go-crypt/crypt/algorithm/plaintext"
	"github.com/go-crypt/crypt/algorithm/scrypt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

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

type concurrentSaveDetectingDatabase struct {
	FileUserProviderDatabase

	mu         sync.Mutex
	busy       bool
	overlapped bool
}

func (d *concurrentSaveDetectingDatabase) Save() (err error) {
	d.mu.Lock()
	if d.busy {
		d.overlapped = true
	}

	d.busy = true
	d.mu.Unlock()

	time.Sleep(5 * time.Millisecond)

	err = d.FileUserProviderDatabase.Save()

	d.mu.Lock()
	d.busy = false
	d.mu.Unlock()

	return err
}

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

					_ = provider.Management.AddUser(&UserDetailsExtended{
						UserDetails: &UserDetails{
							Username:    username,
							DisplayName: username,
							Emails:      []string{username + "@example.com"},
						},
						Password: "apple123",
					})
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
