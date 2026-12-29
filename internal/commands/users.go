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
		Short:   cmdAutheliaUsersShort,
		Long:    cmdAutheliaUsersLong,
		Example: cmdAutheliaUsersExample,
		PersistentPreRunE: usersSkipParentsPreRunE(ctx.ChainRunE(
			ctx.ConfigRequireExplicitRunE,
			ctx.ConfigStorageCommandLineConfigRunE,
			ctx.HelperConfigLoadRunE,
			ctx.ConfigValidateAdministrationRunE,
			ctx.ConfigValidateUserBackendRunE,
			ctx.LoadTrustedCertificatesStrictRunE,
		)),
		Args: cobra.NoArgs,
		RunE: usersParentRunE,

		DisableAutoGenTag: true,
	}

	addStoragePersistentFlags(cmd)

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
		Short:             cmdAutheliaUsersGetShort,
		Long:              cmdAutheliaUsersGetLong,
		Example:           cmdAutheliaUsersGetExample,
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
		Short:             cmdAutheliaUsersListShort,
		Long:              cmdAutheliaUsersListLong,
		Example:           cmdAutheliaUsersListExample,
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
		Short:             cmdAutheliaUsersAddShort,
		Long:              cmdAutheliaUsersAddLong,
		Example:           cmdAutheliaUsersAddExample,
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
		Short:             cmdAutheliaUsersDeleteShort,
		Long:              cmdAutheliaUsersDeleteLong,
		Example:           cmdAutheliaUsersDeleteExample,
		Args:              cobra.ExactArgs(1),
		PreRunE:           ctx.usersDeletePreRunE(),
		RunE:              ctx.UsersDeleteRunE(),
		DisableAutoGenTag: true,
	}

	cmd.Flags().Bool(cmdFlagNameForce, false, "delete the user without confirmation")

	return cmd
}

func newUsersGroupsCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "groups",
		Short:   cmdAutheliaUsersGroupsShort,
		Long:    cmdAutheliaUsersGroupsLong,
		Example: cmdAutheliaUsersGroupsExample,
		Args:    cobra.NoArgs,
		RunE:    usersParentRunE,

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
		Short:             cmdAutheliaUsersGroupsListShort,
		Long:              cmdAutheliaUsersGroupsListLong,
		Example:           cmdAutheliaUsersGroupsListExample,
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
		Short:             cmdAutheliaUsersGroupsAddShort,
		Long:              cmdAutheliaUsersGroupsAddLong,
		Example:           cmdAutheliaUsersGroupsAddExample,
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
		Short:             cmdAutheliaUsersGroupsDeleteShort,
		Long:              cmdAutheliaUsersGroupsDeleteLong,
		Example:           cmdAutheliaUsersGroupsDeleteExample,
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
		Short:             cmdAutheliaUsersSchemaShort,
		Long:              cmdAutheliaUsersSchemaLong,
		Example:           cmdAutheliaUsersSchemaExample,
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

func (ctx *CmdCtx) usersDeletePreRunE() CobraRunECmd {
	return ctx.ChainRunE(
		ctx.ConfigValidateStorageRunE,
		ctx.ConfigValidateSessionRunE,
		ctx.LoadProvidersStorageOnlyRunE,
		ctx.usersLoadUserBackendPreRunE,
	)
}

func usersParentRunE(cmd *cobra.Command, _ []string) (err error) {
	return cmd.Help()
}

func usersSkipParentsPreRunE(next CobraRunECmd) CobraRunECmd {
	return func(cmd *cobra.Command, args []string) (err error) {
		if cmd.HasSubCommands() {
			return nil
		}

		return next(cmd, args)
	}
}
