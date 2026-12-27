// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bufio"
	"database/sql"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-ldap/ldap/v3"
	"github.com/spf13/cobra"
	"golang.org/x/text/language"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/configuration/validator"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/oidc"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/utils"
)

func usersJoinErrors(errs []error) (err error) {
	for i, e := range errs {
		if i == 0 {
			err = e
			continue
		}

		err = fmt.Errorf("%w, %v", err, e)
	}

	return err
}

// ConfigValidateAdministrationRunE validates the administration config before running user management commands.
func (ctx *CmdCtx) ConfigValidateAdministrationRunE(_ *cobra.Command, _ []string) (err error) {
	if errs := ctx.cconfig.validator.Errors(); len(errs) != 0 {
		return usersJoinErrors(errs)
	}

	validator.ValidateAdministration(ctx.config, ctx.cconfig.validator)

	if errs := ctx.cconfig.validator.Errors(); len(errs) != 0 {
		return usersJoinErrors(errs)
	}

	return nil
}

// ConfigValidateUserBackendRunE validates the authentication backend config before running user management commands.
func (ctx *CmdCtx) ConfigValidateUserBackendRunE(_ *cobra.Command, _ []string) (err error) {
	if errs := ctx.cconfig.validator.Errors(); len(errs) != 0 {
		return usersJoinErrors(errs)
	}

	validator.ValidateAuthenticationBackend(ctx.config, ctx.cconfig.validator)

	validator.ValidatePasswordPolicy(&ctx.config.PasswordPolicy, ctx.cconfig.validator)

	if !ctx.config.Administration.IsUserManagementEnabled() {
		validator.ValidateAuthenticationBackendUserManagement(ctx.config, ctx.cconfig.validator)
	}

	if errs := ctx.cconfig.validator.Errors(); len(errs) != 0 {
		return usersJoinErrors(errs)
	}

	return nil
}

// ConfigValidateSessionRunE validates the config of the sessions and the cache they may be stored in.
func (ctx *CmdCtx) ConfigValidateSessionRunE(_ *cobra.Command, _ []string) (err error) {
	if errs := ctx.cconfig.validator.Errors(); len(errs) != 0 {
		return usersJoinErrors(errs)
	}

	validator.ValidateSession(ctx.config, ctx.cconfig.validator)

	validator.ValidateCache(ctx.config, ctx.cconfig.validator)

	if errs := ctx.cconfig.validator.Errors(); len(errs) != 0 {
		return usersJoinErrors(errs)
	}

	return nil
}

// LoadProvidersUserBackendRunE loads the authentication backend (user provider) into the CmdCtx.
func (ctx *CmdCtx) LoadProvidersUserBackendRunE(_ *cobra.Command, _ []string) (err error) {
	if file := ctx.config.AuthenticationBackend.File; file != nil {
		if _, err = os.Stat(file.Path); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("error occurred initializing the authentication backend: user authentication database file doesn't exist at path '%s'", file.Path)
		}
	}

	ctx.providers.UserProvider = middlewares.NewAuthenticationProvider(ctx.config, ctx.trusted)

	if ctx.providers.UserProvider == nil {
		return errors.New("user management requires a configured authentication backend (file or ldap)")
	}

	if err = ctx.providers.UserProvider.StartupCheck(); err != nil {
		return fmt.Errorf("error occurred initializing the authentication backend: %w", err)
	}

	return nil
}

func (ctx *CmdCtx) usersLoadUserBackendPreRunE(cmd *cobra.Command, args []string) (err error) {
	if err = ctx.LoadProvidersUserBackendRunE(cmd, args); err != nil {
		return ctx.usersCloseProviders(err)
	}

	return nil
}

func (ctx *CmdCtx) usersCloseProviders(err error) error {
	errs := []error{err}

	if ctx.providers.UserProvider != nil {
		if cerr := ctx.providers.UserProvider.Close(); cerr != nil {
			errs = append(errs, fmt.Errorf("error occurred closing the authentication backend: %w", cerr))
		}
	}

	if ctx.providers.StorageProvider != nil {
		if cerr := ctx.providers.StorageProvider.Close(); cerr != nil {
			errs = append(errs, fmt.Errorf("error occurred closing the storage provider: %w", cerr))
		}
	}

	if len(errs) == 1 {
		return err
	}

	return errors.Join(errs...)
}

// usersLoadSessionProvider loads the session provider, which must be done after the storage schema has been checked. The
// sessions of the server can't be reached when they're stored in its memory, in which case it ends them itself.
func (ctx *CmdCtx) usersLoadSessionProvider(cmd *cobra.Command) (err error) {
	if ctx.providers.Session != nil {
		return nil
	}

	if ctx.config.Session.Storage == schema.SessionStorageCache {
		ctx.providers.Cache = middlewares.NewCacheProvider(ctx.config, ctx.trusted)

		if err = ctx.providers.Cache.StartupCheck(); err != nil {
			return fmt.Errorf("error occurred initializing the cache: %w", err)
		}

		if ctx.config.Cache.Redis == nil && ctx.config.Cache.RedisSentinel == nil && ctx.config.Cache.RedisCluster == nil {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), usersSessionMemoryWarning)
		}
	}

	if err = ctx.providers.Finalize(ctx); err != nil {
		return fmt.Errorf("error occurred initializing the session provider: %w", err)
	}

	return nil
}

func (ctx *CmdCtx) usersLogoutDeleted(username string) (err error) {
	config := ctx.config.IdentityProviders.OIDC

	logout := &oidc.UserLogout{
		Storage:       ctx.providers.StorageProvider,
		Sessions:      ctx.providers.Session,
		OpenIDConnect: config != nil,
		Attempts:      oidc.UserLogoutAttempts,
		Schedule: func() model.OAuth2SessionLogoutTaskSchedule {
			return oidc.NewLogoutCollectorSchedule(config, ctx.GetClock().Now())
		},
	}

	result := logout.End(ctx, username, oidc.NewLogoutScope(oidc.LogoutEventUserDeleted, oidc.LogoutFacts{}))

	var errs []error

	if result.Sessions != nil {
		errs = append(errs, fmt.Errorf("error ending the sessions: %w", result.Sessions))
	}

	// The online refresh tokens which couldn't be revoked are revoked with the data of the user.
	if !result.CompleteOpenIDConnect() {
		errs = append(errs, fmt.Errorf("error ending the OpenID Connect sessions: %w", errors.Join(result.OpenIDConnect...)))
	}

	return errors.Join(errs...)
}

func usersIsNotStandardAttribute(name string) bool {
	_, ok := authentication.LookupUserAttribute(name)

	return !ok
}

func usersResolveRequiredAttributes(required []string, supported map[string]authentication.UserManagementAttributeMetadata) (resolved []string) {
	resolved = make([]string, len(required))

	for i, name := range required {
		resolved[i] = name

		if !usersIsNotStandardAttribute(name) {
			continue
		}

		if _, ok := supported[name]; ok {
			continue
		}

		if _, ok := supported[authentication.PrefixAttributeExtra+name]; ok {
			resolved[i] = authentication.PrefixAttributeExtra + name
		}
	}

	return resolved
}

func usersFormatFlag(cmd *cobra.Command) (format string, err error) {
	if format, err = cmd.Flags().GetString(cmdFlagNameFormat); err != nil {
		return "", err
	}

	switch format {
	case cmdFlagValueFormatTable, cmdFlagValueFormatJSON:
		return format, nil
	default:
		return "", fmt.Errorf("flag '--%s' with value '%s' is invalid, must be one of '%s' or '%s'", cmdFlagNameFormat, format, cmdFlagValueFormatTable, cmdFlagValueFormatJSON)
	}
}

func (ctx *CmdCtx) usersOutputOptions(cmd *cobra.Command) (format string, fields []string, err error) {
	if format, err = usersFormatFlag(cmd); err != nil {
		return "", nil, err
	}

	if !cmd.Flags().Changed(cmdFlagNameFields) {
		required := ctx.providers.UserProvider.GetRequiredAttributes()

		if slices.ContainsFunc(required, usersIsNotStandardAttribute) {
			required = usersResolveRequiredAttributes(required, ctx.providers.UserProvider.GetSupportedAttributes())
		}

		for _, f := range required {
			if f != authentication.AttributePassword {
				fields = append(fields, f)
			}
		}

		return format, fields, nil
	}

	if format == cmdFlagValueFormatJSON {
		return "", nil, fmt.Errorf("flag '--%s' cannot be used with '--%s %s'", cmdFlagNameFields, cmdFlagNameFormat, cmdFlagValueFormatJSON)
	}

	if fields, err = cmd.Flags().GetStringSlice(cmdFlagNameFields); err != nil {
		return "", nil, err
	}

	supported := ctx.providers.UserProvider.GetSupportedAttributes()

	for _, f := range fields {
		if f == authentication.AttributePassword {
			return "", nil, fmt.Errorf("field '%s' cannot be displayed", f)
		}

		if _, ok := supported[f]; !ok {
			return "", nil, fmt.Errorf("field '%s' is not supported by the configured authentication backend", f)
		}
	}

	return format, fields, nil
}

func (ctx *CmdCtx) usersConfirmDeletion(cmd *cobra.Command, prompt, cancelled string) (err error) {
	var force bool

	if force, err = cmd.Flags().GetBool(cmdFlagNameForce); err != nil {
		return err
	}

	if force {
		return nil
	}

	var confirmed bool

	if confirmed, err = ctx.terminal().ReadConfirmation(prompt, usersDeleteConfirmation); err != nil {
		if errors.Is(err, ErrStdinIsNotTerminal) {
			return fmt.Errorf("you must either use an interactive terminal or use the --%s flag", cmdFlagNameForce)
		}

		return err
	}

	if !confirmed {
		return errors.New(cancelled)
	}

	return nil
}

const usersDeleteConfirmation = "DELETE"

// UsersSchemaPrintRunE prints the attributes supported by the configured authentication backend as a table.
func (ctx *CmdCtx) UsersSchemaPrintRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		supported := ctx.providers.UserProvider.GetSupportedAttributes()
		required := usersResolveRequiredAttributes(ctx.providers.UserProvider.GetRequiredAttributes(), supported)

		requiredSet := make(map[string]struct{}, len(required))
		for _, r := range required {
			requiredSet[r] = struct{}{}
		}

		globalMeta := authentication.AttributeMetadataMap

		attrs := make([]string, 0, len(supported))
		for attr := range supported {
			attrs = append(attrs, attr)
		}

		sort.Slice(attrs, func(i, j int) bool {
			_, iRequired := requiredSet[attrs[i]]
			_, jRequired := requiredSet[attrs[j]]

			if iRequired != jRequired {
				return iRequired
			}

			return attrs[i] < attrs[j]
		})

		headers := []string{"Attribute", "Label", "Type", "Required", "Multi-Valued"}

		rows := make([][]string, len(attrs))

		for i, attr := range attrs {
			meta := supported[attr]

			label := meta.Label
			if label == "" {
				if gm, ok := globalMeta[attr]; ok {
					label = gm.Label
				}
			}

			if label == "" {
				label = attributeFieldLabel(attr)
			}

			_, isRequired := requiredSet[attr]

			rows[i] = []string{
				attr,
				label,
				string(meta.Type),
				utils.FormatBool(isRequired),
				utils.FormatBool(meta.Multiple),
			}
		}

		return utils.RenderTable(cmd.OutOrStdout(), headers, rows)
	}
}

// UsersGetRunE retrieves and prints a single user's details in the requested format.
func (ctx *CmdCtx) UsersGetRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		if err = ctx.CheckSchema(); err != nil {
			return storageWrapCheckSchemaErr(err)
		}

		var (
			format string
			fields []string
		)

		if format, fields, err = ctx.usersOutputOptions(cmd); err != nil {
			return err
		}

		var user *authentication.UserDetailsExtended

		if user, err = ctx.providers.UserProvider.GetUser(args[0]); err != nil {
			return fmt.Errorf("error occurred retrieving user '%s': %w", args[0], err)
		}

		user.Password = ""

		var info model.UserInfo

		switch info, err = ctx.providers.StorageProvider.LoadUserInfoAndMetadataByUsername(ctx, user.Username); {
		case err == nil:
			user = authentication.MergeUserDetailsWithInfo(user, info)
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("error occurred retrieving metadata for user '%s': %w", user.Username, err)
		}

		return FormatUserOutput(cmd.OutOrStdout(), []authentication.UserDetailsExtended{*user}, fields, format)
	}
}

var userFieldExtractors = map[string]func(*authentication.UserDetailsExtended) string{
	authentication.AttributeUsername:             func(u *authentication.UserDetailsExtended) string { return u.GetUsername() },
	authentication.AttributeDisplayName:          func(u *authentication.UserDetailsExtended) string { return u.GetDisplayName() },
	authentication.AttributeMail:                 func(u *authentication.UserDetailsExtended) string { return strings.Join(u.GetEmails(), ", ") },
	authentication.AttributeGroups:               func(u *authentication.UserDetailsExtended) string { return strings.Join(u.GetGroups(), ", ") },
	authentication.AttributeGivenName:            func(u *authentication.UserDetailsExtended) string { return u.GetGivenName() },
	authentication.AttributeFamilyName:           func(u *authentication.UserDetailsExtended) string { return u.GetFamilyName() },
	authentication.AttributeMiddleName:           func(u *authentication.UserDetailsExtended) string { return u.GetMiddleName() },
	authentication.AttributeCommonName:           func(u *authentication.UserDetailsExtended) string { return u.CommonName },
	authentication.AttributeNickname:             func(u *authentication.UserDetailsExtended) string { return u.GetNickname() },
	authentication.AttributeGender:               func(u *authentication.UserDetailsExtended) string { return u.GetGender() },
	authentication.AttributeBirthdate:            func(u *authentication.UserDetailsExtended) string { return u.GetBirthdate() },
	authentication.AttributeWebsite:              func(u *authentication.UserDetailsExtended) string { return u.GetWebsite() },
	authentication.AttributeProfile:              func(u *authentication.UserDetailsExtended) string { return u.GetProfile() },
	authentication.AttributePicture:              func(u *authentication.UserDetailsExtended) string { return u.GetPicture() },
	authentication.AttributeZoneInfo:             func(u *authentication.UserDetailsExtended) string { return u.GetZoneInfo() },
	authentication.AttributeLocale:               func(u *authentication.UserDetailsExtended) string { return u.GetLocale() },
	authentication.AttributePhoneNumber:          func(u *authentication.UserDetailsExtended) string { return u.GetPhoneNumber() },
	authentication.AttributePhoneExtension:       func(u *authentication.UserDetailsExtended) string { return u.GetPhoneExtension() },
	authentication.AttributeAddressStreetAddress: func(u *authentication.UserDetailsExtended) string { return u.GetStreetAddress() },
	authentication.AttributeAddressLocality:      func(u *authentication.UserDetailsExtended) string { return u.GetLocality() },
	authentication.AttributeAddressRegion:        func(u *authentication.UserDetailsExtended) string { return u.GetRegion() },
	authentication.AttributeAddressPostalCode:    func(u *authentication.UserDetailsExtended) string { return u.GetPostalCode() },
	authentication.AttributeAddressCountry:       func(u *authentication.UserDetailsExtended) string { return u.GetCountry() },
}

// UsersListRunE retrieves and prints all users' details in the requested format.
func (ctx *CmdCtx) UsersListRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		if err = ctx.CheckSchema(); err != nil {
			return storageWrapCheckSchemaErr(err)
		}

		var (
			format string
			fields []string
		)

		if format, fields, err = ctx.usersOutputOptions(cmd); err != nil {
			return err
		}

		var users []authentication.UserDetailsExtended

		if users, err = ctx.providers.UserProvider.ListUsers(); err != nil {
			return fmt.Errorf("error occurred retrieving user list: %w", err)
		}

		for i := range users {
			users[i].Password = ""
		}

		var infos []model.UserInfo

		if infos, err = ctx.providers.StorageProvider.LoadAllUserInfoAndMetadata(ctx); err != nil {
			return fmt.Errorf("error occurred retrieving user metadata: %w", err)
		}

		users = authentication.MergeUserDetailsWithInfoMany(users, infos)

		return FormatUserOutput(cmd.OutOrStdout(), users, fields, format)
	}
}

// FormatUserOutput writes a list of users to w in the requested format (table or json).
func FormatUserOutput(w io.Writer, users []authentication.UserDetailsExtended, fields []string, format string) (err error) {
	switch format {
	case cmdFlagValueFormatJSON:
		out := make([]map[string]any, len(users))

		for i := range users {
			var raw []byte

			var m map[string]any

			if raw, err = jsonv2.Marshal(&users[i], jsontext.AllowInvalidUTF8(true)); err == nil {
				err = jsonv2.Unmarshal(raw, &m, utils.WithJSONNumbers())
			}

			if err != nil {
				return fmt.Errorf("error occurred encoding users as JSON: %w", err)
			}

			out[i] = utils.StripEmpty(m)
		}

		if err = utils.WriteJSON(w, out, jsontext.WithIndent("  ")); err != nil {
			return fmt.Errorf("error occurred encoding users as JSON: %w", err)
		}

		return nil
	default:
		supported := authentication.AttributeMetadataMap

		headers := make([]string, len(fields))

		for i, field := range fields {
			if meta, ok := supported[field]; ok && meta.Label != "" {
				headers[i] = meta.Label
			} else {
				headers[i] = attributeFieldLabel(field)
			}
		}

		rows := make([][]string, len(users))

		for i, u := range users {
			row := make([]string, len(fields))

			for j, field := range fields {
				if extractor, ok := userFieldExtractors[field]; ok {
					row[j] = extractor(&u)
				} else if strings.HasPrefix(field, authentication.PrefixAttributeExtra) {
					extraKey := strings.TrimPrefix(field, authentication.PrefixAttributeExtra)
					if u.Extra != nil {
						if v, exists := u.Extra[extraKey]; exists {
							row[j] = formatExtraCell(v)
						}
					}
				}
			}

			rows[i] = row
		}

		return utils.RenderTable(w, headers, rows)
	}
}

func formatExtraCell(v any) string {
	if values, ok := v.([]any); ok {
		parts := make([]string, len(values))

		for i, value := range values {
			parts[i] = fmt.Sprint(value)
		}

		return strings.Join(parts, ", ")
	}

	if values, ok := v.([]string); ok {
		return strings.Join(values, ", ")
	}

	return fmt.Sprint(v)
}

func attributeFieldLabel(field string) string {
	field = strings.TrimPrefix(field, authentication.PrefixAttributeExtra)

	words := strings.Split(field, "_")

	for i, w := range words {
		if len(w) > 0 {
			r, size := utf8.DecodeRuneInString(w)
			words[i] = string(unicode.ToTitle(r)) + w[size:]
		}
	}

	return strings.Join(words, " ")
}

const usersFileWatchDisabledWarning = "Warning: authentication_backend.file.watch is disabled, a running Authelia server will not see this change until it is restarted"

const usersSessionMemoryWarning = "Warning: the sessions are stored in the memory of the running Authelia server, it will end the sessions of the user once it determines they no longer exist"

func (ctx *CmdCtx) usersWarnFileWatchDisabled(cmd *cobra.Command) {
	if ctx.config.AuthenticationBackend.File == nil || ctx.config.AuthenticationBackend.File.Watch {
		return
	}

	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), usersFileWatchDisabledWarning)
}

// UsersAddRunE builds a new user from a JSON file or interactive prompts, validates it, and creates it in the authentication backend.
func (ctx *CmdCtx) UsersAddRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		if err = ctx.CheckSchema(); err != nil {
			return storageWrapCheckSchemaErr(err)
		}

		var newUser *authentication.UserDetailsExtended

		if cmd.Flags().Changed(cmdFlagNameFile) {
			if newUser, err = usersAddFromJSON(cmd); err != nil {
				return err
			}
		} else {
			if newUser, err = ctx.usersAddInteractive(cmd); err != nil {
				return err
			}
		}

		var userData *authentication.UserDetailsExtended

		if userData, err = authentication.ValidateNewUser(ctx.providers.UserProvider, middlewares.NewPasswordPolicyProvider(ctx.config.PasswordPolicy), newUser); err != nil {
			return usersAddValidationError(newUser, err)
		}

		if err = ctx.providers.UserProvider.AddUser(userData); err != nil {
			return ctx.usersAddFailedError(userData.Username, err)
		}

		ctx.usersWarnFileWatchDisabled(cmd)

		var username string

		if username, err = ctx.usersAddCanonicalMetadata(userData.Username); err != nil {
			return fmt.Errorf("user '%s' was created but %w", userData.Username, err)
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Successfully created user '%s'.\n", username)

		return nil
	}
}

func usersAddValidationError(user *authentication.UserDetailsExtended, err error) error {
	var nerr *authentication.NewUserError

	if !errors.As(err, &nerr) {
		return fmt.Errorf("validation failed for user '%s': %w", user.GetUsername(), err)
	}

	switch nerr.Reason {
	case authentication.ErrUsernameIsRequired:
		return errors.New("username is required")
	case authentication.ErrUsernameInvalid:
		return fmt.Errorf("username '%s' is invalid: %s", user.GetUsername(), middlewares.ErrorMessageUserUsernameInvalid.Message)
	case authentication.ErrPasswordIsRequired:
		return errors.New("password is required")
	case authentication.ErrDisplayNameInvalid:
		return fmt.Errorf("display name is invalid: %s", middlewares.ErrorMessageUserDisplayNameInvalid.Message)
	case authentication.ErrGroupNameInvalid:
		return fmt.Errorf("group name '%s' is invalid: %s", nerr.Group, middlewares.ErrorMessageGroupNameInvalid.Message)
	case authentication.ErrEmailInvalid:
		return fmt.Errorf("email address '%s' is invalid", user.Emails[0])
	case authentication.ErrEmailMultiple:
		return fmt.Errorf("only one email address is allowed for user '%s'", user.GetUsername())
	case authentication.ErrGroupNotFound:
		return fmt.Errorf("group validation failed for user '%s': %w", user.GetUsername(), nerr.Err)
	case authentication.ErrGroupLookupFailed:
		return fmt.Errorf("error occurred retrieving groups to validate user '%s': %w", user.GetUsername(), nerr.Err)
	case authentication.ErrPasswordWeak:
		return fmt.Errorf("password does not meet policy requirements: %w", nerr.Err)
	default:
		return fmt.Errorf("validation failed for user '%s': %w", user.GetUsername(), nerr.Err)
	}
}

func (ctx *CmdCtx) usersAddFailedError(username string, cause error) error {
	err := fmt.Errorf("error occurred creating user '%s': %w", username, cause)

	if errors.Is(cause, authentication.ErrUserExists) || ldap.IsErrorAnyOf(cause, ldap.LDAPResultEntryAlreadyExists) {
		return err
	}

	existing, lerr := ctx.providers.UserProvider.GetUser(username)

	switch {
	case lerr == nil:
		break
	case errors.Is(lerr, authentication.ErrUserNotFound):
		return err
	default:
		return errors.Join(err, fmt.Errorf("error occurred checking whether user '%s' exists after the failure: %w", username, lerr))
	}

	if lerr = ctx.usersAddEnsureMetadata(existing.Username); lerr != nil {
		return errors.Join(err, fmt.Errorf("user '%s' is present in the authentication backend but %w", existing.Username, lerr))
	}

	return errors.Join(err, fmt.Errorf("user '%s' is present in the authentication backend; its metadata was ensured", existing.Username))
}

func (ctx *CmdCtx) usersAddCanonicalMetadata(username string) (canonical string, err error) {
	var created *authentication.UserDetailsExtended

	if created, err = ctx.providers.UserProvider.GetUser(username); err != nil {
		return "", fmt.Errorf("its canonical username could not be retrieved to create its metadata: %w", err)
	}

	if err = ctx.usersAddEnsureMetadata(created.Username); err != nil {
		return "", err
	}

	return created.Username, nil
}

func (ctx *CmdCtx) usersAddEnsureMetadata(username string) (err error) {
	_, err = ctx.providers.StorageProvider.LoadUserMetadataByUsername(ctx, username)

	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		if err = ctx.providers.StorageProvider.CreateNewUserMetadata(ctx, username); err != nil {
			return fmt.Errorf("its metadata could not be created: %w", err)
		}

		return nil
	default:
		return fmt.Errorf("its metadata could not be loaded: %w", err)
	}
}

func usersAddFromJSON(cmd *cobra.Command) (user *authentication.UserDetailsExtended, err error) {
	var filePath string

	if filePath, err = cmd.Flags().GetString(cmdFlagNameFile); err != nil {
		return nil, err
	}

	var data []byte

	switch filePath {
	case "-":
		if data, err = io.ReadAll(cmd.InOrStdin()); err != nil {
			return nil, fmt.Errorf("error reading from stdin: %w", err)
		}
	default:
		if data, err = os.ReadFile(filePath); err != nil {
			return nil, fmt.Errorf("error reading file '%s': %w", filePath, err)
		}
	}

	if err = usersCheckJSONKeys(data); err != nil {
		return nil, fmt.Errorf("error parsing user JSON: %w", err)
	}

	user = &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

	if err = jsonv2.Unmarshal(data, user); err != nil {
		return nil, fmt.Errorf("error parsing user JSON: %w", err)
	}

	return user, nil
}

var (
	usersJSONKeys = []string{
		authentication.AttributeUsername, authentication.AttributePassword, authentication.AttributeDisplayName,
		authentication.AttributeMail, authentication.AttributeGroups, authentication.AttributeGivenName,
		authentication.AttributeFamilyName, authentication.AttributeMiddleName, authentication.AttributeCommonName,
		authentication.AttributeNickname, authentication.AttributeProfile, authentication.AttributePicture,
		authentication.AttributeWebsite, authentication.AttributeGender, authentication.AttributeBirthdate,
		authentication.AttributeZoneInfo, authentication.AttributeLocale, authentication.AttributePhoneNumber,
		authentication.AttributePhoneExtension, authentication.AttributeAddress, authentication.AttributeExtra,
	}

	usersJSONAddressKeys = []string{
		authentication.AttributeAddressStreetAddress, authentication.AttributeAddressLocality,
		authentication.AttributeAddressRegion, authentication.AttributeAddressPostalCode,
		authentication.AttributeAddressCountry,
	}
)

func usersCheckJSONKeys(data []byte) (err error) {
	var raw map[string]jsontext.Value

	if err = jsonv2.Unmarshal(data, &raw); err != nil {
		return err
	}

	if err = usersCheckKeys(raw, usersJSONKeys, ""); err != nil {
		return err
	}

	address, ok := raw[authentication.AttributeAddress]
	if !ok {
		return nil
	}

	var rawAddress map[string]jsontext.Value

	if err = jsonv2.Unmarshal(address, &rawAddress); err != nil {
		return fmt.Errorf("invalid %s: %w", authentication.AttributeAddress, err)
	}

	return usersCheckKeys(rawAddress, usersJSONAddressKeys, authentication.PrefixAttributeAddress)
}

func usersCheckKeys(raw map[string]jsontext.Value, known []string, prefix string) error {
	unknown := make([]string, 0, len(raw))

	for key := range raw {
		if !slices.Contains(known, key) {
			unknown = append(unknown, prefix+key)
		}
	}

	if len(unknown) == 0 {
		return nil
	}

	sort.Strings(unknown)

	if len(unknown) == 1 {
		return fmt.Errorf("unknown field '%s'", unknown[0])
	}

	return fmt.Errorf("unknown fields '%s'", strings.Join(unknown, "', '"))
}

func (ctx *CmdCtx) usersAddInteractive(cmd *cobra.Command) (user *authentication.UserDetailsExtended, err error) {
	required := ctx.providers.UserProvider.GetRequiredAttributes()
	supported := ctx.providers.UserProvider.GetSupportedAttributes()

	required = usersResolveRequiredAttributes(required, supported)

	user = &authentication.UserDetailsExtended{UserDetails: &authentication.UserDetails{}}

	out := cmd.OutOrStdout()
	scanner := bufio.NewScanner(cmd.InOrStdin())

	for _, attr := range required {
		meta, ok := supported[attr]
		if !ok {
			return nil, fmt.Errorf("required attribute '%s' is not supported by the configured authentication backend", attr)
		}

		if err = ctx.usersAddPromptAttribute(scanner, out, user, attr, meta); err != nil {
			return nil, err
		}
	}

	requiredSet := make(map[string]struct{}, len(required))
	for _, r := range required {
		requiredSet[r] = struct{}{}
	}

	optional := make([]string, 0, len(supported))
	for attr := range supported {
		if _, isRequired := requiredSet[attr]; !isRequired {
			optional = append(optional, attr)
		}
	}

	sort.Strings(optional)

	if len(optional) == 0 {
		return user, nil
	}

	_, _ = fmt.Fprintf(out, "Add additional attributes? Supported: %s\n(Enter comma-separated list or leave empty to skip): ", strings.Join(optional, ", "))

	var line string

	if line, err = usersScanLine(scanner, "additional attributes"); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return user, nil
		}

		return nil, err
	}

	for _, sel := range splitTrimmedCSV(line) {
		meta, ok := supported[sel]
		if !ok {
			return nil, fmt.Errorf("attribute '%s' is not supported by the configured authentication backend", sel)
		}

		if err = ctx.usersAddPromptAttribute(scanner, out, user, sel, meta); err != nil {
			return nil, err
		}
	}

	return user, nil
}

func usersScanLine(scanner *bufio.Scanner, label string) (line string, err error) {
	if scanner.Scan() {
		return strings.TrimSpace(scanner.Text()), nil
	}

	if err = scanner.Err(); err != nil {
		return "", fmt.Errorf("error reading %s: %w", label, err)
	}

	return "", fmt.Errorf("error reading %s: %w", label, io.ErrUnexpectedEOF)
}

func (ctx *CmdCtx) usersAddPromptAttribute(scanner *bufio.Scanner, out io.Writer, user *authentication.UserDetailsExtended, attr string, meta authentication.UserManagementAttributeMetadata) (err error) {
	label := strings.ReplaceAll(attr, "_", " ")

	switch meta.Type {
	case authentication.Password:
		return ctx.usersPromptPassword(user, attr, label)
	case authentication.Groups:
		return usersPromptMultiValue(scanner, out, user, attr, label)
	case authentication.Checkbox:
		return usersPromptTypedValue(scanner, out, user, attr, label, utils.AttributeValueTypeBoolean, meta.Multiple)
	case authentication.Number:
		return usersPromptTypedValue(scanner, out, user, attr, label, utils.AttributeValueTypeInteger, meta.Multiple)
	case authentication.Text:
		fallthrough
	default:
		if meta.Multiple {
			return usersPromptMultiValue(scanner, out, user, attr, label)
		}

		return usersPromptSingleValue(scanner, out, user, attr, label)
	}
}

func (ctx *CmdCtx) usersPromptPassword(user *authentication.UserDetailsExtended, attr, label string) (err error) {
	var password, confirm string

	if password, err = ctx.terminal().ReadPassword(fmt.Sprintf("Enter %s: ", label), cmdFlagNameFile); err != nil {
		return err
	}

	if confirm, err = ctx.terminal().ReadPassword(fmt.Sprintf("Confirm %s: ", label), cmdFlagNameFile); err != nil {
		return err
	}

	if password != confirm {
		return errors.New("passwords do not match")
	}

	return usersSetField(user, attr, password)
}

func usersPromptSingleValue(scanner *bufio.Scanner, out io.Writer, user *authentication.UserDetailsExtended, attr, label string) (err error) {
	_, _ = fmt.Fprintf(out, "Enter %s: ", label)

	var text string

	if text, err = usersScanLine(scanner, label); err != nil {
		return err
	}

	if text == "" {
		return nil
	}

	return usersSetField(user, attr, text)
}

func usersPromptMultiValue(scanner *bufio.Scanner, out io.Writer, user *authentication.UserDetailsExtended, attr, label string) (err error) {
	_, _ = fmt.Fprintf(out, "Enter %s (comma-separated): ", label)

	var text string

	if text, err = usersScanLine(scanner, label); err != nil {
		return err
	}

	values := splitTrimmedCSV(text)

	if len(values) == 0 {
		return nil
	}

	return usersSetFieldMultiple(user, attr, values)
}

func usersPromptTypedValue(scanner *bufio.Scanner, out io.Writer, user *authentication.UserDetailsExtended, attr, label, valueType string, multiple bool) (err error) {
	prompt := fmt.Sprintf("Enter %s", label)

	if multiple {
		prompt += " (comma-separated)"
	}

	if valueType == utils.AttributeValueTypeBoolean {
		prompt += " (yes/no)"
	}

	_, _ = fmt.Fprintf(out, "%s: ", prompt)

	var text string

	if text, err = usersScanLine(scanner, label); err != nil {
		return err
	}

	if text == "" {
		return nil
	}

	if multiple {
		return usersSetTypedValues(user, attr, splitTrimmedCSV(text), valueType)
	}

	var converted any

	if converted, err = utils.ConvertAttributeValue(text, valueType, false); err != nil {
		return fmt.Errorf("invalid value for attribute '%s': %w", attr, err)
	}

	return usersSetExtra(user, attr, converted)
}

func usersSetTypedValues(user *authentication.UserDetailsExtended, attr string, values []string, valueType string) (err error) {
	if len(values) == 0 {
		return nil
	}

	var converted any

	items := make([]any, 0, len(values))

	for _, value := range values {
		if converted, err = utils.ConvertAttributeValue(value, valueType, false); err != nil {
			return fmt.Errorf("invalid value for attribute '%s': %w", attr, err)
		}

		items = append(items, converted)
	}

	return usersSetExtra(user, attr, items)
}

func usersSetExtra(user *authentication.UserDetailsExtended, attr string, value any) error {
	if !strings.HasPrefix(attr, authentication.PrefixAttributeExtra) {
		return fmt.Errorf("attribute '%s' is not supported", attr)
	}

	if user.Extra == nil {
		user.Extra = make(map[string]any)
	}

	user.Extra[strings.TrimPrefix(attr, authentication.PrefixAttributeExtra)] = value

	return nil
}

func splitTrimmedCSV(line string) []string {
	parts := strings.Split(line, ",")
	values := make([]string, 0, len(parts))

	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			values = append(values, p)
		}
	}

	return values
}

//nolint:gocyclo
func usersSetField(user *authentication.UserDetailsExtended, attr, value string) (err error) {
	switch attr {
	case authentication.AttributeUsername:
		user.Username = value
	case authentication.AttributePassword:
		user.Password = value
	case authentication.AttributeDisplayName:
		user.DisplayName = value
	case authentication.AttributeMail:
		user.Emails = []string{value}
	case authentication.AttributeGivenName:
		user.GivenName = value
	case authentication.AttributeFamilyName:
		user.FamilyName = value
	case authentication.AttributeMiddleName:
		user.MiddleName = value
	case authentication.AttributeCommonName:
		user.CommonName = value
	case authentication.AttributeNickname:
		user.Nickname = value
	case authentication.AttributeGender:
		user.Gender = value
	case authentication.AttributeBirthdate:
		user.Birthdate = value
	case authentication.AttributeZoneInfo:
		user.ZoneInfo = value
	case authentication.AttributePhoneNumber:
		user.PhoneNumber = value
	case authentication.AttributePhoneExtension:
		user.PhoneExtension = value
	case authentication.AttributeProfile:
		if user.Profile, err = authentication.ParseUserAttributeURI(user.Username, attr, value); err != nil {
			return err
		}
	case authentication.AttributePicture:
		if user.Picture, err = authentication.ParseUserAttributeURI(user.Username, attr, value); err != nil {
			return err
		}
	case authentication.AttributeWebsite:
		if user.Website, err = authentication.ParseUserAttributeURI(user.Username, attr, value); err != nil {
			return err
		}
	case authentication.AttributeLocale:
		var tag language.Tag

		if tag, err = language.Parse(value); err != nil {
			return fmt.Errorf("invalid locale for attribute '%s': %w", attr, err)
		}

		user.Locale = &tag
	case authentication.AttributeAddressStreetAddress:
		if user.Address == nil {
			user.Address = &authentication.UserDetailsAddress{}
		}

		user.Address.StreetAddress = value
	case authentication.AttributeAddressLocality:
		if user.Address == nil {
			user.Address = &authentication.UserDetailsAddress{}
		}

		user.Address.Locality = value
	case authentication.AttributeAddressRegion:
		if user.Address == nil {
			user.Address = &authentication.UserDetailsAddress{}
		}

		user.Address.Region = value
	case authentication.AttributeAddressPostalCode:
		if user.Address == nil {
			user.Address = &authentication.UserDetailsAddress{}
		}

		user.Address.PostalCode = value
	case authentication.AttributeAddressCountry:
		if user.Address == nil {
			user.Address = &authentication.UserDetailsAddress{}
		}

		user.Address.Country = value
	default:
		return usersSetExtra(user, attr, value)
	}

	return nil
}

func usersSetFieldMultiple(user *authentication.UserDetailsExtended, attr string, values []string) error {
	switch attr {
	case authentication.AttributeGroups:
		user.Groups = values
	case authentication.AttributeMail:
		user.Emails = values
	default:
		return usersSetExtra(user, attr, values)
	}

	return nil
}

// UsersDeleteRunE deletes a user from the authentication backend along with the data held for them in storage.
func (ctx *CmdCtx) UsersDeleteRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		if err = ctx.CheckSchema(); err != nil {
			return storageWrapCheckSchemaErr(err)
		}

		username := args[0]

		var details *authentication.UserDetailsExtended

		if details, err = ctx.providers.UserProvider.GetUser(username); err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Error occurred retrieving user '%s' from the authentication backend: %v\n", username, err)

			return err
		}

		username = details.Username

		// This is done before the user is deleted, as nothing is changed when the sessions can't be reached.
		if err = ctx.usersLoadSessionProvider(cmd); err != nil {
			return err
		}

		if err = ctx.usersConfirmDeletion(cmd, fmt.Sprintf("This will delete the user '%s' from the authentication backend and all data stored for them, this is not reversible, type '%s' and press return to continue: ", username, usersDeleteConfirmation), fmt.Sprintf("cancelling deletion of user '%s' as it was not confirmed", username)); err != nil {
			return err
		}

		if err = ctx.providers.UserProvider.DeleteUser(username); err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Error occurred deleting user '%s' from the authentication backend: %v\n", username, err)

			return err
		}

		ctx.usersWarnFileWatchDisabled(cmd)

		if err = errors.Join(
			ctx.usersLogoutDeleted(username),
			storage.DeleteUserData(ctx, ctx.providers.StorageProvider, username, model.NullIP{}),
		); err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Error occurred deleting data for user '%s': %v\n", username, err)

			return err
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Successfully deleted user '%s'.\n", username)

		return nil
	}
}

// UsersGroupsListRunE retrieves and prints all groups known to the authentication backend in the requested format.
func (ctx *CmdCtx) UsersGroupsListRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		var format string

		if format, err = usersFormatFlag(cmd); err != nil {
			return err
		}

		var groups []string

		if groups, err = ctx.providers.UserProvider.ListGroups(); err != nil {
			return fmt.Errorf("error occurred retrieving groups: %w", err)
		}

		switch format {
		case cmdFlagValueFormatJSON:
			return utils.WriteJSON(cmd.OutOrStdout(), groups, jsontext.WithIndent("  "), jsontext.AllowInvalidUTF8(true))
		default:
			return utils.RenderTable(cmd.OutOrStdout(), []string{"Group"}, func() [][]string {
				rows := make([][]string, len(groups))
				for i, g := range groups {
					rows[i] = []string{g}
				}

				return rows
			}())
		}
	}
}

// UsersGroupsAddRunE creates a new standalone group in the authentication backend.
func (ctx *CmdCtx) UsersGroupsAddRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		group := args[0]

		if !utils.ValidateNewGroup(group) {
			return fmt.Errorf("group name '%s' is invalid: %s", group, middlewares.ErrorMessageGroupNameInvalid.Message)
		}

		if err = ctx.providers.UserProvider.AddGroup(group); err != nil {
			return fmt.Errorf("error occurred creating group '%s': %w", group, err)
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Successfully created group '%s'.\n", group)

		return nil
	}
}

// UsersGroupsDeleteRunE deletes a standalone group from the authentication backend.
func (ctx *CmdCtx) UsersGroupsDeleteRunE() func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) (err error) {
		defer func() {
			err = ctx.usersCloseProviders(err)
		}()

		group := args[0]

		if authentication.SupportsGroupManagement(ctx.providers.UserProvider) {
			if err = ctx.usersConfirmDeletion(cmd, fmt.Sprintf("This will delete the group '%s' from the authentication backend, this is not reversible, type '%s' and press return to continue: ", group, usersDeleteConfirmation), fmt.Sprintf("cancelling deletion of group '%s' as it was not confirmed", group)); err != nil {
				return err
			}
		}

		if err = ctx.providers.UserProvider.DeleteGroup(group); err != nil {
			return fmt.Errorf("error occurred deleting group '%s': %w", group, err)
		}

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Successfully deleted group '%s'.\n", group)

		return nil
	}
}
