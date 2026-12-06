// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package authentication

import (
	"crypto/sha256"
	_ "embed" // Embed the users_database.template files.
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-crypt/crypt/algorithm"
	"github.com/go-crypt/crypt/algorithm/argon2"
	"github.com/go-crypt/crypt/algorithm/bcrypt"
	"github.com/go-crypt/crypt/algorithm/pbkdf2"
	"github.com/go-crypt/crypt/algorithm/scrypt"
	"github.com/go-crypt/crypt/algorithm/shacrypt"
	"github.com/sirupsen/logrus"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/expression"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/utils"
)

// FileUserProvider is a provider reading details from a file.
type FileUserProvider struct {
	config        *schema.AuthenticationBackendFile
	hash          algorithm.Hash
	database      FileUserProviderDatabase
	mutex         sync.Mutex
	timeoutReload time.Time
	digest        *[sha256.Size]byte
	savedDigest   *[sha256.Size]byte

	log *logrus.Entry

	Management UserManagementProvider
}

// ListGroups returns a list of all group names.
func (p *FileUserProvider) ListGroups() ([]string, error) {
	if p.Management == nil {
		return nil, fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.ListGroups()
}

// DeleteGroup deletes a group.
func (p *FileUserProvider) DeleteGroup(group string) error {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.DeleteGroup(group)
}

// AddGroup creates a new group.
func (p *FileUserProvider) AddGroup(newGroup string) error {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.AddGroup(newGroup)
}

// NewFileUserProvider creates a new instance of FileUserProvider.
func NewFileUserProvider(config *schema.AuthenticationBackendFile) (provider *FileUserProvider) {
	provider = &FileUserProvider{
		config:        config,
		timeoutReload: time.Now().Add(-1 * time.Second),
		database:      NewFileUserDatabase(config.Path, config.Search.Email, config.Search.CaseInsensitive, getExtra(config)),
		log:           logging.Logger().WithFields(map[string]any{"provider": "file"}),
	}

	provider.Management = &FileUserManagement{
		provider: provider,
	}

	return provider
}

func getExtra(config *schema.AuthenticationBackendFile) (extra map[string]expression.ExtraAttribute) {
	extra = make(map[string]expression.ExtraAttribute, len(config.ExtraAttributes))

	if len(config.ExtraAttributes) != 0 {
		for name, attribute := range config.ExtraAttributes {
			extra[name] = attribute
		}
	}

	return extra
}

// Reload the database.
func (p *FileUserProvider) Reload() (reloaded bool, err error) {
	now := time.Now()

	p.mutex.Lock()

	defer p.mutex.Unlock()

	digest, errDigest := fileDigest(p.config.Path)

	if errDigest == nil && p.digest != nil && *p.digest == digest {
		return false, nil
	}

	if now.Before(p.timeoutReload) {
		return false, &errReload{err: ErrWatcherCooldown}
	}

	switch err = p.database.Load(); {
	case err == nil:
		p.savedDigest = nil

		if errDigest == nil {
			p.digest = &digest
		}
	case errors.Is(err, ErrWatcherNoContent):
		return false, &errReload{err: err}
	default:
		return false, &errReload{err: fmt.Errorf("failed to reload: %w", err), critical: true}
	}

	p.setTimeoutReload(now)

	return true, nil
}

// Close implements the UserProvider interface.
func (p *FileUserProvider) Close() (err error) {
	return nil
}

// CheckUserPassword checks if provided password matches for the given user.
func (p *FileUserProvider) CheckUserPassword(username string, password string) (match bool, err error) {
	var details FileUserDatabaseUserDetails

	if details, err = p.database.GetUserDetails(username); err != nil {
		return false, err
	}

	if details.Disabled {
		return false, ErrUserNotFound
	}

	return details.Password.MatchAdvanced(password)
}

// GetDetails retrieves a user's information, excluding disabled users.
func (p *FileUserProvider) GetDetails(username string) (details *UserDetails, err error) {
	var d FileUserDatabaseUserDetails

	if d, err = p.database.GetUserDetails(username); err != nil {
		return nil, err
	}

	if d.Disabled {
		return nil, ErrUserNotFound
	}

	return d.ToUserDetails(), nil
}

// GetUser retrieves a user's information, including disabled users.
func (p *FileUserProvider) GetUser(username string) (details *UserDetailsExtended, err error) {
	var d FileUserDatabaseUserDetails

	if d, err = p.database.GetUserDetails(username); err != nil {
		return nil, err
	}

	return d.ToExtendedUserDetails(), nil
}

// ListUsers returns a list of all users and their attributes.
func (p *FileUserProvider) ListUsers() (userList []UserDetailsExtended, err error) {
	if _, err := p.Reload(); err != nil {
		var reloadErr *errReload
		if !errors.As(err, &reloadErr) || !errors.Is(reloadErr.err, ErrWatcherCooldown) {
			return nil, fmt.Errorf("failed to reload user database: %w", err)
		}
	}

	allUsers := p.database.GetAllUsers()
	userList = make([]UserDetailsExtended, 0, len(allUsers))

	for _, details := range allUsers {
		extendedDetails := details.ToExtendedUserDetails()
		userList = append(userList, *extendedDetails)
	}

	return userList, nil
}

// GetDetailsCached is used to get a user's information from the cache if available. The file provider has no cache so
// this is identical to GetDetails.
func (p *FileUserProvider) GetDetailsCached(username string) (details *UserDetails, err error) {
	return p.GetDetails(username)
}

// GetDetailsExtended implements the UserProvider interface.
func (p *FileUserProvider) GetDetailsExtended(username string) (details *UserDetailsExtended, err error) {
	var d FileUserDatabaseUserDetails

	if d, err = p.database.GetUserDetails(username); err != nil {
		return nil, err
	}

	if d.Disabled {
		return nil, ErrUserNotFound
	}

	return d.ToExtendedUserDetails(), nil
}

// GetDetailsExtendedCached is used to get a user's extended information from the cache if available. The file provider
// has no cache so this is identical to GetDetailsExtended.
func (p *FileUserProvider) GetDetailsExtendedCached(username string) (details *UserDetailsExtended, err error) {
	return p.GetDetailsExtended(username)
}

// UpdatePassword updates the password of the given user.
func (p *FileUserProvider) UpdatePassword(username string, newPassword string) (err error) {
	var digest algorithm.Digest

	if digest, err = p.hash.Hash(newPassword); err != nil {
		return err
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()

	if err = p.reloadChangedLocked(); err != nil {
		return err
	}

	var details FileUserDatabaseUserDetails

	if details, err = p.database.GetUserDetails(username); err != nil {
		return err
	}

	if details.Disabled {
		return ErrUserNotFound
	}

	previous := details.Password

	details.Password = schema.NewPasswordDigest(digest)

	p.database.SetUserDetails(details.Username, &details)

	if err = p.saveLocked(); err != nil {
		details.Password = previous

		p.database.SetUserDetails(details.Username, &details)

		return err
	}

	return nil
}

// ChangePassword validates the old password then changes the password of the given user.
func (p *FileUserProvider) ChangePassword(username string, oldPassword string, newPassword string) (err error) {
	var details FileUserDatabaseUserDetails

	if details, err = p.database.GetUserDetails(username); err != nil {
		return fmt.Errorf("%w : %v", ErrUserNotFound, err)
	}

	if details.Disabled {
		return ErrUserNotFound
	}

	if strings.TrimSpace(newPassword) == "" {
		return ErrPasswordWeak
	}

	if oldPassword == newPassword {
		return ErrPasswordWeak
	}

	oldPasswordCorrect, err := details.Password.MatchAdvanced(oldPassword)
	if err != nil {
		return ErrAuthenticationFailed
	}

	if !oldPasswordCorrect {
		return ErrIncorrectPassword
	}

	var digest algorithm.Digest

	if digest, err = p.hash.Hash(newPassword); err != nil {
		return fmt.Errorf("%w : %v", ErrOperationFailed, err)
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()

	if err = p.reloadChangedLocked(); err != nil {
		return fmt.Errorf("%w : %v", ErrOperationFailed, err)
	}

	var current FileUserDatabaseUserDetails

	if current, err = p.database.GetUserDetails(username); err != nil {
		return fmt.Errorf("%w : %v", ErrUserNotFound, err)
	}

	if current.Disabled {
		return ErrUserNotFound
	}

	if current.Password.Encode() != details.Password.Encode() {
		return ErrIncorrectPassword
	}

	previous := current.Password

	current.Password = schema.NewPasswordDigest(digest)

	p.database.SetUserDetails(current.Username, &current)

	if err = p.saveLocked(); err != nil {
		current.Password = previous

		p.database.SetUserDetails(current.Username, &current)

		return fmt.Errorf("%w : %v", ErrOperationFailed, err)
	}

	return nil
}

// AddUser creates a new user in the file database.
func (p *FileUserProvider) AddUser(userData *UserDetailsExtended) (err error) {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.AddUser(userData)
}

// UpdateUserWithMask updates the fields of a user identified by updateMask.
func (p *FileUserProvider) UpdateUserWithMask(username string, userData *UserDetailsExtended, updateMask []string) (err error) {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.UpdateUserWithMask(username, userData, updateMask)
}

// GetRequiredAttributes returns the attributes required to create a user.
func (p *FileUserProvider) GetRequiredAttributes() []string {
	if p.Management == nil {
		return []string{}
	}

	return p.Management.GetRequiredAttributes()
}

// IsExtraAttribute returns true if fieldName is a configured extra attribute.
func (p *FileUserProvider) IsExtraAttribute(fieldName string) bool {
	_, exists := p.config.ExtraAttributes[fieldName]
	return exists
}

// GetSupportedAttributes returns the attributes supported for user creation and update.
func (p *FileUserProvider) GetSupportedAttributes() map[string]UserManagementAttributeMetadata {
	if p.Management == nil {
		return map[string]UserManagementAttributeMetadata{}
	}

	return p.Management.GetSupportedAttributes()
}

// DeleteUser deletes a user from the file database.
func (p *FileUserProvider) DeleteUser(username string) (err error) {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.DeleteUser(username)
}

// ClearExtraAttribute implements the UserProvider interface.
func (p *FileUserProvider) ClearExtraAttribute(username string, attribute string) (err error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	if err = p.reloadChangedLocked(); err != nil {
		return fmt.Errorf("%w : %v", ErrOperationFailed, err)
	}

	var details FileUserDatabaseUserDetails

	if details, err = p.database.GetUserDetails(username); err != nil {
		return fmt.Errorf("%w : %v", ErrUserNotFound, err)
	}

	if details.Disabled {
		return ErrUserNotFound
	}

	if _, ok := details.Extra[attribute]; !ok {
		return nil
	}

	original := details

	details.Extra = maps.Clone(details.Extra)

	delete(details.Extra, attribute)

	p.database.SetUserDetails(details.Username, &details)

	if err = p.saveLocked(); err != nil {
		p.database.SetUserDetails(original.Username, &original)

		return fmt.Errorf("%w : %v", ErrOperationFailed, err)
	}

	return nil
}

// StartupCheck implements the startup check provider interface.
func (p *FileUserProvider) StartupCheck() (err error) {
	if err = checkDatabase(p.config.Path); err != nil {
		logging.Logger().WithError(err).Errorf("Error checking user authentication database")

		return fmt.Errorf("one or more errors occurred checking the authentication database")
	}

	if p.hash, err = NewFileCryptoHashFromConfig(p.config.Password); err != nil {
		return err
	}

	if p.database == nil {
		p.database = NewFileUserDatabase(p.config.Path, p.config.Search.Email, p.config.Search.CaseInsensitive, getExtra(p.config))
	}

	if err = p.database.Load(); err != nil {
		return err
	}

	if digest, errDigest := fileDigest(p.config.Path); errDigest == nil {
		p.digest = &digest
	}

	return nil
}

// ValidateUserData validates the userDetails struct contains all the required fields for new users.
func (p *FileUserProvider) ValidateUserData(userData *UserDetailsExtended) error {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.ValidateUserData(userData)
}

// ValidatePartialUpdate validates data for partial updates (PATCH with field mask).
func (p *FileUserProvider) ValidatePartialUpdate(userData *UserDetailsExtended, updateMask []string) error {
	if p.Management == nil {
		return fmt.Errorf("user management is not configured for this provider")
	}

	return p.Management.ValidatePartialUpdate(userData, updateMask)
}

func fileDigest(path string) (digest [sha256.Size]byte, err error) {
	var content []byte

	if content, err = os.ReadFile(path); err != nil {
		return digest, err
	}

	return sha256.Sum256(content), nil
}

func (p *FileUserProvider) reloadChangedLocked() (err error) {
	digest, errDigest := fileDigest(p.config.Path)

	known := p.digest

	if p.savedDigest != nil {
		known = p.savedDigest
	}

	if errDigest != nil || (known != nil && *known == digest) {
		return nil
	}

	if err = p.database.Load(); err != nil {
		return fmt.Errorf("failed to reload the changed authentication database: %w", err)
	}

	p.digest, p.savedDigest = &digest, nil

	return nil
}

func (p *FileUserProvider) saveLocked() (err error) {
	p.setTimeoutReload(time.Now())

	if err = p.database.Save(); err != nil {
		return err
	}

	if digest, errDigest := fileDigest(p.config.Path); errDigest == nil {
		p.savedDigest = &digest
	}

	return nil
}

func (p *FileUserProvider) setTimeoutReload(now time.Time) {
	p.timeoutReload = now.Add(time.Second / 2)
}

// NewFileCryptoHashFromConfig returns a crypt.Hash given a valid configuration.
func NewFileCryptoHashFromConfig(config schema.AuthenticationBackendFilePassword) (hash algorithm.Hash, err error) {
	switch config.Algorithm {
	case hashArgon2, "":
		hash, err = argon2.New(
			argon2.WithVariantName(config.Argon2.Variant),
			argon2.WithT(config.Argon2.Iterations),
			argon2.WithM(uint32(config.Argon2.Memory)), //nolint:gosec // Validated at runtime.
			argon2.WithP(config.Argon2.Parallelism),
			argon2.WithK(config.Argon2.KeyLength),
			argon2.WithS(config.Argon2.SaltLength),
		)
	case hashSHA2Crypt:
		hash, err = shacrypt.New(
			shacrypt.WithVariantName(config.SHA2Crypt.Variant),
			shacrypt.WithIterations(config.SHA2Crypt.Iterations),
			shacrypt.WithSaltLength(config.SHA2Crypt.SaltLength),
		)
	case hashPBKDF2:
		hash, err = pbkdf2.New(
			pbkdf2.WithVariantName(config.PBKDF2.Variant),
			pbkdf2.WithIterations(config.PBKDF2.Iterations),
			pbkdf2.WithSaltLength(config.PBKDF2.SaltLength),
		)
	case hashScrypt:
		hash, err = scrypt.New(
			scrypt.WithVariantName(config.Scrypt.Variant),
			scrypt.WithLN(config.Scrypt.Iterations),
			scrypt.WithP(config.Scrypt.Parallelism),
			scrypt.WithR(config.Scrypt.BlockSize),
			scrypt.WithKeyLength(config.Scrypt.KeyLength),
			scrypt.WithSaltLength(config.Scrypt.SaltLength),
		)
	case hashBcrypt:
		hash, err = bcrypt.New(
			bcrypt.WithVariantName(config.Bcrypt.Variant),
			bcrypt.WithIterations(config.Bcrypt.Cost),
		)
	default:
		return nil, fmt.Errorf("algorithm '%s' is unknown", config.Algorithm)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to initialize hash settings: %w", err)
	}

	return hash, nil
}

func checkDatabase(path string) (err error) {
	if _, err = os.Stat(path); os.IsNotExist(err) {
		template := userYAMLTemplate

		switch filepath.Ext(path) {
		case utils.ExtTOML:
			template = userTOMLTemplate
		case utils.ExtJSON:
			template = userJSONTemplate
		}

		if err = os.WriteFile(path, template, 0600); err != nil {
			return fmt.Errorf("user authentication database file doesn't exist at path '%s' and could not be generated: %w", path, err)
		}

		return fmt.Errorf("user authentication database file doesn't exist at path '%s' and has been generated", path)
	} else if err != nil {
		return fmt.Errorf("error checking user authentication database file: %w", err)
	}

	return nil
}

var (
	//go:embed users_database.template.yml
	userYAMLTemplate []byte

	//go:embed users_database.template.toml
	userTOMLTemplate []byte

	//go:embed users_database.template.json
	userJSONTemplate []byte
)
