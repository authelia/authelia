// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"github.com/spf13/cobra"
)

func newUsersCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "users",
		Short:   "Manage users",
		Long:    "Manage users in Authelia. This subcommand has several methods to interact with the Authelia SQL Database. This allows doing several advanced operations that would be difficult normally.",
		Example: "authelia users --help",
		PersistentPreRunE: ctx.ChainRunE(
			ctx.ConfigRequireExplicitRunE,
			ctx.ConfigStorageCommandLineConfigRunE,
			ctx.HelperConfigLoadRunE,
			ctx.ConfigValidateAdministrationRunE,
			ctx.ConfigValidateUserBackendRunE,
			ctx.LoadTrustedCertificatesStrictRunE,
		),
		Args: cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newUsersGetCmd(ctx),
		newUsersListCmd(ctx),
		newUsersAddCmd(ctx),
		newUsersDeleteCmd(ctx),
		newUsersGroupsCmd(ctx),
		newUsersSchemaCmd(ctx),
	)

	return cmd
}

func newUsersGetCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "get <username>",
		Short:             "Get details for a user",
		Long:              "Get details for a user",
		Example:           "authelia users get <username>",
		Args:              cobra.ExactArgs(1),
		PreRunE:           ctx.usersStoragePreRunE(),
		RunE:              ctx.UsersGetRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "output format, options are 'table' or 'json'")
	cmd.Flags().StringSlice(cmdFlagNameFields, nil, "fields to display as columns, defaults to the backend's required attributes (excluding password)")

	return cmd
}

func newUsersListCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "list",
		Short:             "Get details for all users",
		Long:              "Get details for all users",
		Example:           "authelia users list --help",
		Args:              cobra.NoArgs,
		PreRunE:           ctx.usersStoragePreRunE(),
		RunE:              ctx.UsersListRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "output format, options are 'table' or 'json'")
	cmd.Flags().StringSlice(cmdFlagNameFields, nil, "fields to display as columns, defaults to the backend's required attributes (excluding password)")

	return cmd
}

func newUsersAddCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "add",
		Short:             "Add a user",
		Long:              "Add a user",
		Example:           "authelia users add\nauthelia users add --file user.json\nauthelia users add --file - < user.json",
		Args:              cobra.NoArgs,
		PreRunE:           ctx.usersStoragePreRunE(),
		RunE:              ctx.UsersAddRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().StringP(cmdFlagNameFile, "f", "", "path to a JSON file describing the user, use '-' for stdin")

	return cmd
}

func newUsersDeleteCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "delete <username>",
		Short:             "Delete a user",
		Long:              "Delete a user",
		Example:           "authelia users delete <username>\nauthelia users delete <username> --force",
		Args:              cobra.ExactArgs(1),
		PreRunE:           ctx.usersStoragePreRunE(),
		RunE:              ctx.UsersDeleteRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().Bool(cmdFlagNameForce, false, "delete the user without confirmation")

	return cmd
}

func newUsersGroupsCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "groups",
		Short:   "Manage user groups",
		Long:    "Manage user groups in Authelia. This subcommand has several methods to interact with Authelia Users. This allows doing several advanced operations that would be difficult normally.",
		Example: "authelia users groups --help",
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newUsersGroupsListCmd(ctx),
		newUsersGroupsAddCmd(ctx),
		newUsersGroupsDeleteCmd(ctx),
	)

	return cmd
}

func newUsersGroupsListCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "list",
		Short:             "List all user groups",
		Long:              "List all user groups",
		Example:           "authelia users groups list --format json",
		Args:              cobra.NoArgs,
		PreRunE:           ctx.usersLoadUserBackendPreRunE,
		RunE:              ctx.UsersGroupsListRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameFormat, cmdFlagValueFormatTable, "output format, options are 'table' or 'json'")

	return cmd
}

func newUsersGroupsAddCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "add <group>",
		Short:             "Add a group",
		Long:              "Add a group",
		Example:           "authelia users groups add <group>",
		Args:              cobra.ExactArgs(1),
		PreRunE:           ctx.usersLoadUserBackendPreRunE,
		RunE:              ctx.UsersGroupsAddRunE(),
		DisableAutoGenTag: true,
	}

	return cmd
}

func newUsersGroupsDeleteCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "delete <group>",
		Short:             "Delete a group",
		Long:              "Delete a group",
		Example:           "authelia users groups delete <group>\nauthelia users groups delete <group> --force",
		Args:              cobra.ExactArgs(1),
		PreRunE:           ctx.usersLoadUserBackendPreRunE,
		RunE:              ctx.UsersGroupsDeleteRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().Bool(cmdFlagNameForce, false, "delete the group without confirmation")

	return cmd
}

func newUsersSchemaCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "schema",
		Short:             "View user schema",
		Long:              "View user schema",
		Example:           "authelia users schema",
		Args:              cobra.NoArgs,
		PreRunE:           ctx.usersLoadUserBackendPreRunE,
		RunE:              ctx.UsersSchemaPrintRunE(),
		DisableAutoGenTag: true,
	}

	return cmd
}

func (ctx *CmdCtx) usersStoragePreRunE() CobraRunECmd {
	return ctx.ChainRunE(
		ctx.ConfigValidateStorageRunE,
		ctx.LoadProvidersStorageOnlyRunE,
		ctx.usersLoadUserBackendPreRunE,
	)
}
