// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func newStorageCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "storage",
		Short:   cmdAutheliaStorageShort,
		Long:    cmdAutheliaStorageLong,
		Example: cmdAutheliaStorageExample,
		PersistentPreRunE: ctx.ChainRunE(
			ctx.ConfigStorageCommandLineConfigRunE,
			ctx.HelperConfigLoadRunE,
			ctx.ConfigValidateStorageRunE,
			ctx.LoadProvidersStorageRunE,
		),
		Args: cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	addStoragePersistentFlags(cmd)

	cmd.AddCommand(
		newStorageCacheCmd(ctx),
		newStorageMigrateCmd(ctx),
		newStorageSchemaInfoCmd(ctx),
		newStorageEncryptionCmd(ctx),
		newStorageUserCmd(ctx),
		newStorageBansCmd(ctx),
		newStorageLogsCmd(ctx),
		newStorageCleanCmd(ctx),
	)

	return cmd
}

func newStorageCleanCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "clean",
		Short:   cmdAutheliaStorageCleanShort,
		Long:    cmdAutheliaStorageCleanLong,
		Example: cmdAutheliaStorageCleanExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageCleanOAuth2Cmd(ctx),
	)

	return cmd
}

func newStorageCleanOAuth2Cmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "oauth2",
		Short:   cmdAutheliaStorageCleanOAuth2Short,
		Long:    cmdAutheliaStorageCleanOAuth2Long,
		Example: cmdAutheliaStorageCleanOAuth2Example,
		RunE:    ctx.StorageCleanOAuth2RunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameBefore, "", "only remove sessions which expired and were responded to before this duration ago")
	cmd.Flags().Bool(cmdFlagNameDryRun, false, "report what would be removed without removing anything")

	return cmd
}

func newStorageCacheCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "cache",
		Short:   cmdAutheliaStorageCacheShort,
		Long:    cmdAutheliaStorageCacheLong,
		Example: cmdAutheliaStorageCacheExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageCacheMDSCmd(ctx),
	)

	return cmd
}

func newStorageCacheMDSCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "mds3",
		Short:   cmdAutheliaStorageCacheMDS3Short,
		Long:    cmdAutheliaStorageCacheMDS3Long,
		Example: cmdAutheliaStorageCacheMDS3Example,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageCacheMDSDeleteCmd(ctx),
		newStorageCacheMDSStatusCmd(ctx),
		newStorageCacheMDSUpdateCmd(ctx),
		newStorageCacheMDSDumpCmd(ctx),
	)

	return cmd
}

func newStorageCacheMDSDeleteCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "delete",
		Short:             cmdAutheliaStorageCacheMDS3DeleteShort,
		Long:              cmdAutheliaStorageCacheMDS3DeleteLong,
		Example:           cmdAutheliaStorageCacheMDS3DeleteExample,
		Args:              cobra.NoArgs,
		RunE:              ctx.StorageCacheDeleteRunE("mds3", "MDS3"),
		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageCacheMDSStatusCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "status",
		Short:             cmdAutheliaStorageCacheMDS3StatusShort,
		Long:              cmdAutheliaStorageCacheMDS3StatusLong,
		Example:           cmdAutheliaStorageCacheMDS3StatusExample,
		Args:              cobra.NoArgs,
		RunE:              ctx.StorageCacheMDS3StatusRunE,
		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageCacheMDSUpdateCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "update",
		Short:             cmdAutheliaStorageCacheMDS3UpdateShort,
		Long:              cmdAutheliaStorageCacheMDS3UpdateLong,
		Example:           cmdAutheliaStorageCacheMDS3UpdateExample,
		Args:              cobra.NoArgs,
		RunE:              ctx.StorageCacheMDS3UpdateRunE,
		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNamePath, "", "updates from a file rather than from a web request")
	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "forces the update even if it's not expired")

	return cmd
}

func newStorageCacheMDSDumpCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               "dump",
		Short:             cmdAutheliaStorageCacheMDS3DumpShort,
		Long:              cmdAutheliaStorageCacheMDS3DumpLong,
		Example:           cmdAutheliaStorageCacheMDS3DumpExample,
		Args:              cobra.NoArgs,
		RunE:              ctx.StorageCacheMDS3DumpRunE,
		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNamePath, "data.mds3", "the path to save the dumped mds3 data blob")

	return cmd
}

func newStorageEncryptionCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "encryption",
		Short:   cmdAutheliaStorageEncryptionShort,
		Long:    cmdAutheliaStorageEncryptionLong,
		Example: cmdAutheliaStorageEncryptionExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageEncryptionChangeKeyCmd(ctx),
		newStorageEncryptionCheckCmd(ctx),
		newStorageEncryptionRotateCmd(ctx),
	)

	return cmd
}

func newStorageEncryptionRotateCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "rotate",
		Short:   cmdAutheliaStorageEncryptionRotateShort,
		Long:    cmdAutheliaStorageEncryptionRotateLong,
		Example: cmdAutheliaStorageEncryptionRotateExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageEncryptRotateHMACCmd(ctx),
	)

	return cmd
}

func newStorageEncryptRotateHMACCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "hmac",
		Short:   cmdAutheliaStorageEncryptionRotateHMACShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageEncryptRotateHMACOTPCmd(ctx),
		newStorageEncryptRotateHMACOTCCmd(ctx),
		newStorageEncryptRotateHMACRecoveryCodeCmd(ctx),
		newStorageEncryptRotateHMACSessionCmd(ctx),
		newStorageEncryptRotateHMACExternalIdentityLinkCmd(ctx),
		newStorageEncryptRotateHMACSessionAuthzCmd(ctx),
		newStorageEncryptRotateHMACSessionCSRFCmd(ctx),
		newStorageEncryptRotateHMACWHCCmd(ctx),
	)

	return cmd
}

func newStorageEncryptRotateHMACOTCCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "otc",
		Short:   cmdAutheliaStorageEncryptionRotateHMACOTCShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACOTCLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACOTCExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptRotateHMACWHCCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "whc",
		Short:   cmdAutheliaStorageEncryptionRotateHMACWHCShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACWHCLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACWHCExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptRotateHMACOTPCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "otp",
		Short:   cmdAutheliaStorageEncryptionRotateHMACOTPShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACOTPLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACOTPExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptRotateHMACRecoveryCodeCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "rc",
		Short:   cmdAutheliaStorageEncryptionRotateHMACRecoveryCodeShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACRecoveryCodeLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACRecoveryCodeExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptRotateHMACSessionCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "session",
		Short:   cmdAutheliaStorageEncryptionRotateHMACSessionShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACSessionLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACSessionExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptRotateHMACSessionAuthzCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "session-authz",
		Short:   cmdAutheliaStorageEncryptionRotateHMACSessionAuthzShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACSessionAuthzLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACSessionAuthzExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptRotateHMACSessionCSRFCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "session-csrf",
		Short:   cmdAutheliaStorageEncryptionRotateHMACSessionCSRFShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACSessionCSRFLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACSessionCSRFExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func newStorageEncryptionCheckCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "check",
		Short:   cmdAutheliaStorageEncryptionCheckShort,
		Long:    cmdAutheliaStorageEncryptionCheckLong,
		Example: cmdAutheliaStorageEncryptionCheckExample,
		RunE:    ctx.StorageSchemaEncryptionCheckRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().Bool(cmdFlagNameVerbose, false, "enables verbose checking of every row of encrypted data")

	return cmd
}

func newStorageEncryptionChangeKeyCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "change-key",
		Short:   cmdAutheliaStorageEncryptionChangeKeyShort,
		Long:    cmdAutheliaStorageEncryptionChangeKeyLong,
		Example: cmdAutheliaStorageEncryptionChangeKeyExample,
		RunE:    ctx.StorageSchemaEncryptionChangeKeyRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameNewEncryptionKey, "", "the new key to encrypt the data with")

	return cmd
}

func newStorageBansCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "bans",
		Short:   cmdAutheliaStorageBansShort,
		Long:    cmdAutheliaStorageBansLong,
		Example: cmdAutheliaStorageBansExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageBansUserCmd(ctx),
		newStorageBansIPCmd(ctx),
	)

	return cmd
}

func newStorageBansUserCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseUser,
		Short:   cmdAutheliaStorageBansUserShort,
		Long:    cmdAutheliaStorageBansUserLong,
		Example: cmdAutheliaStorageBansUserExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageBansListCmd(ctx, cmdUseUser),
		newStorageBansRevokeCmd(ctx, cmdUseUser),
		newStorageBansAddCmd(ctx, cmdUseUser),
	)

	return cmd
}

func newStorageBansIPCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseIP,
		Short:   cmdAutheliaStorageBansIPShort,
		Long:    cmdAutheliaStorageBansIPLong,
		Example: cmdAutheliaStorageBansIPExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageBansListCmd(ctx, cmdUseIP),
		newStorageBansRevokeCmd(ctx, cmdUseIP),
		newStorageBansAddCmd(ctx, cmdUseIP),
	)

	return cmd
}

func newStorageBansListCmd(ctx *CmdCtx, use string) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "list",
		Short:   fmt.Sprintf(cmdAutheliaStorageBansListShort, use),
		Long:    fmt.Sprintf(cmdAutheliaStorageBansListLong, use, use),
		Example: fmt.Sprintf(cmdAutheliaStorageBansListExample, use),
		Args:    cobra.NoArgs,
		RunE:    ctx.StorageBansListRunE(use),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageBansRevokeCmd(ctx *CmdCtx, use string) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     fmt.Sprintf("revoke [%s]", use),
		Short:   fmt.Sprintf(cmdAutheliaStorageBansRevokeShort, use),
		Long:    fmt.Sprintf(cmdAutheliaStorageBansRevokeLong, use, use),
		Example: fmt.Sprintf(cmdAutheliaStorageBansRevokeExample, use),
		Args:    cobra.RangeArgs(0, 1),
		RunE:    ctx.StorageBansRevokeRunE(use),

		DisableAutoGenTag: true,
	}

	cmd.Flags().IntP("id", "i", 0, fmt.Sprintf("revokes the ban with the given id instead of the %s value", use))

	return cmd
}

func newStorageBansAddCmd(ctx *CmdCtx, use string) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     fmt.Sprintf("add <%s>", use),
		Short:   fmt.Sprintf(cmdAutheliaStorageBansAddShort, use),
		Long:    fmt.Sprintf(cmdAutheliaStorageBansAddLong, use, use),
		Example: fmt.Sprintf(cmdAutheliaStorageBansAddExample, use),
		Args:    cobra.ExactArgs(1),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("permanent") && cmd.Flags().Changed(cmdFlagNameDuration) {
				return fmt.Errorf("invalid flag combination specified: both duration and permanent flags can't be used at the same time")
			}

			return nil
		},
		RunE: ctx.StorageBansAddRunE(use),

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP("permanent", "p", false, "makes the ban effectively permanent")
	cmd.Flags().StringP("reason", "r", "", "includes a reason for the ban")
	cmd.Flags().StringP("duration", "d", "1 day", "the duration for the ban")

	return cmd
}

func newStorageUserCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseUser,
		Short:   cmdAutheliaStorageUserShort,
		Long:    cmdAutheliaStorageUserLong,
		Example: cmdAutheliaStorageUserExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageUserIdentifiersCmd(ctx),
		newStorageUserTOTPCmd(ctx),
		newStorageUserWebAuthnCmd(ctx),
		newStorageUserRecoveryCodesCmd(ctx),
	)

	return cmd
}

func newStorageUserRecoveryCodesCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:   "recovery-codes",
		Short: "Manage user second-factor recovery codes",
		Long:  "Manage user second-factor recovery codes such as listing, generating a new batch, deleting all codes for a user, or showing per-user status.",

		Args: cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageUserRecoveryCodesStatusCmd(ctx),
		newStorageUserRecoveryCodesListCmd(ctx),
		newStorageUserRecoveryCodesGenerateCmd(ctx),
		newStorageUserRecoveryCodesDeleteCmd(ctx),
	)

	return cmd
}

func newStorageUserRecoveryCodesStatusCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:   "status [username]",
		Short: "Show the recovery codes status for a user",
		Long:  "Show how many recovery codes a user has unused, consumed, and revoked, along with the most recent generation and consumption timestamps.",

		RunE: ctx.StorageUserRecoveryCodesStatusRunE,
		Args: cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserRecoveryCodesListCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:   "list [username]",
		Short: "List the recovery code rows for a user",
		Long:  "List the recovery code rows for a user, including row id, created timestamp, and consumed or revoked status. Plaintext codes are never disclosed by this command.",

		RunE: ctx.StorageUserRecoveryCodesListRunE,
		Args: cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserRecoveryCodesGenerateCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:   "generate [username]",
		Short: "Generate a new batch of recovery codes for a user",
		Long:  "Generate a new batch of recovery codes for a user. Any existing codes are revoked. The plaintext codes are printed once to stdout for the operator to deliver to the user.",

		RunE: ctx.StorageUserRecoveryCodesGenerateRunE,
		Args: cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserRecoveryCodesDeleteCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:   "delete [username]",
		Short: "Soft-delete (revoke) all of a user's recovery codes",
		Long:  "Soft-delete (revoke) all of a user's recovery codes. The user will need to generate a new batch from the Two-Factor Authentication settings page or via the generate subcommand to use recovery codes again.",

		RunE: ctx.StorageUserRecoveryCodesDeleteRunE,
		Args: cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserIdentifiersCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "identifiers",
		Short:   cmdAutheliaStorageUserIdentifiersShort,
		Long:    cmdAutheliaStorageUserIdentifiersLong,
		Example: cmdAutheliaStorageUserIdentifiersExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageUserIdentifiersExportCmd(ctx),
		newStorageUserIdentifiersImportCmd(ctx),
		newStorageUserIdentifiersGenerateCmd(ctx),
		newStorageUserIdentifiersAddCmd(ctx),
	)

	return cmd
}

func newStorageUserIdentifiersExportCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseExport,
		Short:   cmdAutheliaStorageUserIdentifiersExportShort,
		Long:    cmdAutheliaStorageUserIdentifiersExportLong,
		Example: cmdAutheliaStorageUserIdentifiersExportExample,
		RunE:    ctx.StorageUserIdentifiersExportRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().StringP(cmdFlagNameFile, "f", "authelia.export.opaque-identifiers.yml", "The file name for the export, the extension determines the format")

	return cmd
}

func newStorageUserIdentifiersImportCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseImportFileName,
		Short:   cmdAutheliaStorageUserIdentifiersImportShort,
		Long:    cmdAutheliaStorageUserIdentifiersImportLong,
		Example: cmdAutheliaStorageUserIdentifiersImportExample,
		RunE:    ctx.StorageUserIdentifiersImportRunE,
		Args:    cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserIdentifiersGenerateCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "generate",
		Short:   cmdAutheliaStorageUserIdentifiersGenerateShort,
		Long:    cmdAutheliaStorageUserIdentifiersGenerateLong,
		Example: cmdAutheliaStorageUserIdentifiersGenerateExample,
		RunE:    ctx.StorageUserIdentifiersGenerateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().StringSlice(cmdFlagNameUsers, nil, "The list of users to generate the opaque identifiers for")
	cmd.Flags().StringSlice(cmdFlagNameServices, []string{identifierServiceOpenIDConnect}, fmt.Sprintf("The list of services to generate the opaque identifiers for, valid values are: %s", strings.Join(validIdentifierServices, ", ")))
	cmd.Flags().StringSlice(cmdFlagNameSectors, []string{""}, "The list of sectors to generate identifiers for")

	return cmd
}

func newStorageUserIdentifiersAddCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "add <username>",
		Short:   cmdAutheliaStorageUserIdentifiersAddShort,
		Long:    cmdAutheliaStorageUserIdentifiersAddLong,
		Example: cmdAutheliaStorageUserIdentifiersAddExample,
		RunE:    ctx.StorageUserIdentifiersAddRunE,
		Args:    cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameIdentifier, "", "The optional version 4 UUID to use, if not set a random one will be used")
	cmd.Flags().String(cmdFlagNameService, identifierServiceOpenIDConnect, fmt.Sprintf("The service to add the identifier for, valid values are: %s", strings.Join(validIdentifierServices, ", ")))
	cmd.Flags().String(cmdFlagNameSector, "", "The sector identifier to use (should usually be blank)")

	return cmd
}

func newStorageUserWebAuthnCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "webauthn",
		Short:   cmdAutheliaStorageUserWebAuthnShort,
		Long:    cmdAutheliaStorageUserWebAuthnLong,
		Example: cmdAutheliaStorageUserWebAuthnExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageUserWebAuthnListCmd(ctx),
		newStorageUserWebAuthnVerifyCmd(ctx),
		newStorageUserWebAuthnDeleteCmd(ctx),
		newStorageUserWebAuthnExportCmd(ctx),
		newStorageUserWebAuthnImportCmd(ctx),
	)

	return cmd
}

func newStorageUserWebAuthnImportCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseImportFileName,
		Short:   cmdAutheliaStorageUserWebAuthnImportShort,
		Long:    cmdAutheliaStorageUserWebAuthnImportLong,
		Example: cmdAutheliaStorageUserWebAuthnImportExample,
		RunE:    ctx.StorageUserWebAuthnImportRunE,
		Args:    cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserWebAuthnExportCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseExport,
		Short:   cmdAutheliaStorageUserWebAuthnExportShort,
		Long:    cmdAutheliaStorageUserWebAuthnExportLong,
		Example: cmdAutheliaStorageUserWebAuthnExportExample,
		RunE:    ctx.StorageUserWebAuthnExportRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().StringP(cmdFlagNameFile, "f", "authelia.export.webauthn.yml", "The file name for the export, the extension determines the format")

	return cmd
}

func newStorageUserWebAuthnListCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "list [username]",
		Short:   cmdAutheliaStorageUserWebAuthnListShort,
		Long:    cmdAutheliaStorageUserWebAuthnListLong,
		Example: cmdAutheliaStorageUserWebAuthnListExample,
		RunE:    ctx.StorageUserWebAuthnListRunE,
		Args:    cobra.MaximumNArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserWebAuthnVerifyCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "verify",
		Short:   cmdAutheliaStorageUserWebAuthnVerifyShort,
		Long:    cmdAutheliaStorageUserWebAuthnVerifyLong,
		Example: cmdAutheliaStorageUserWebAuthnVerifyExample,
		RunE:    ctx.StorageUserWebAuthnVerifyRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().Bool(cmdFlagNameVerbose, false, "enables verbose output")

	return cmd
}

func newStorageUserWebAuthnDeleteCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "delete [username]",
		Short:   cmdAutheliaStorageUserWebAuthnDeleteShort,
		Long:    cmdAutheliaStorageUserWebAuthnDeleteLong,
		Example: cmdAutheliaStorageUserWebAuthnDeleteExample,
		RunE:    ctx.StorageUserWebAuthnDeleteRunE,
		Args:    cobra.MaximumNArgs(1),

		DisableAutoGenTag: true,
	}

	cmd.Flags().Bool(cmdFlagNameAll, false, "delete all of the users WebAuthn credentials")
	cmd.Flags().String(cmdFlagNameDescription, "", "delete a users WebAuthn credential by description")
	cmd.Flags().String(cmdFlagNameKeyID, "", "delete a users WebAuthn credential by key id")

	return cmd
}

func newStorageUserTOTPCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "totp",
		Short:   cmdAutheliaStorageUserTOTPShort,
		Long:    cmdAutheliaStorageUserTOTPLong,
		Example: cmdAutheliaStorageUserTOTPExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageUserTOTPGenerateCmd(ctx),
		newStorageUserTOTPDeleteCmd(ctx),
		newStorageUserTOTPExportCmd(ctx),
		newStorageUserTOTPImportCmd(ctx),
	)

	return cmd
}

func newStorageUserTOTPGenerateCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "generate <username>",
		Short:   cmdAutheliaStorageUserTOTPGenerateShort,
		Long:    cmdAutheliaStorageUserTOTPGenerateLong,
		Example: cmdAutheliaStorageUserTOTPGenerateExample,
		RunE:    ctx.StorageUserTOTPGenerateRunE,
		Args:    cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameSecret, "", "set the shared secret as base32 encoded bytes (no padding), it's recommended that you do not use this option unless you're restoring a configuration")
	cmd.Flags().Uint(cmdFlagNameSecretSize, schema.TOTPSecretSizeDefault, "set the secret size")
	cmd.Flags().Uint(cmdFlagNamePeriod, 30, "set the period between rotations")
	cmd.Flags().Uint(cmdFlagNameDigits, 6, "set the number of digits")
	cmd.Flags().String(cmdFlagNameAlgorithm, "SHA1", "set the algorithm to either SHA1 (supported by most applications), SHA256, or SHA512")
	cmd.Flags().String(cmdFlagNameIssuer, "Authelia", "set the issuer description")
	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "forces the configuration to be generated regardless if it exists or not")
	cmd.Flags().StringP(cmdFlagNamePath, "p", "", "path to a file to create a PNG file with the QR code (optional)")

	return cmd
}

func newStorageUserTOTPDeleteCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "delete <username>",
		Short:   cmdAutheliaStorageUserTOTPDeleteShort,
		Long:    cmdAutheliaStorageUserTOTPDeleteLong,
		Example: cmdAutheliaStorageUserTOTPDeleteExample,
		RunE:    ctx.StorageUserTOTPDeleteRunE,
		Args:    cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserTOTPImportCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseImportFileName,
		Short:   cmdAutheliaStorageUserTOTPImportShort,
		Long:    cmdAutheliaStorageUserTOTPImportLong,
		Example: cmdAutheliaStorageUserTOTPImportExample,
		RunE:    ctx.StorageUserTOTPImportRunE,
		Args:    cobra.ExactArgs(1),

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserTOTPExportCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseExport,
		Short:   cmdAutheliaStorageUserTOTPExportShort,
		Long:    cmdAutheliaStorageUserTOTPExportLong,
		Example: cmdAutheliaStorageUserTOTPExportExample,
		RunE:    ctx.StorageUserTOTPExportRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageUserTOTPExportCSVCmd(ctx),
		newStorageUserTOTPExportPNGCmd(ctx),
		newStorageUserTOTPExportURICmd(ctx),
	)

	cmd.Flags().StringP(cmdFlagNameFile, "f", "authelia.export.totp.yml", "The file name for the export, the extension determines the format")

	return cmd
}

func newStorageUserTOTPExportURICmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "uri",
		Short:   cmdAutheliaStorageUserTOTPExportURIShort,
		Long:    cmdAutheliaStorageUserTOTPExportURILong,
		Example: cmdAutheliaStorageUserTOTPExportURIExample,
		RunE:    ctx.StorageUserTOTPExportURIRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageUserTOTPExportCSVCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "csv",
		Short:   cmdAutheliaStorageUserTOTPExportCSVShort,
		Long:    cmdAutheliaStorageUserTOTPExportCSVLong,
		Example: cmdAutheliaStorageUserTOTPExportCSVExample,
		RunE:    ctx.StorageUserTOTPExportCSVRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().StringP(cmdFlagNameFile, "f", "authelia.export.totp.csv", "The file name for the CSV export")

	return cmd
}

func newStorageUserTOTPExportPNGCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "png",
		Short:   cmdAutheliaStorageUserTOTPExportPNGShort,
		Long:    cmdAutheliaStorageUserTOTPExportPNGLong,
		Example: cmdAutheliaStorageUserTOTPExportPNGExample,
		RunE:    ctx.StorageUserTOTPExportPNGRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagNameDirectory, "", "The directory where all exported png files will be saved to")

	return cmd
}

func newStorageSchemaInfoCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "schema-info",
		Short:   cmdAutheliaStorageSchemaInfoShort,
		Long:    cmdAutheliaStorageSchemaInfoLong,
		Example: cmdAutheliaStorageSchemaInfoExample,
		RunE:    ctx.StorageSchemaInfoRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageMigrateCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "migrate",
		Short:   cmdAutheliaStorageMigrateShort,
		Long:    cmdAutheliaStorageMigrateLong,
		Example: cmdAutheliaStorageMigrateExample,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageMigrateUpCmd(ctx), newStorageMigrateDownCmd(ctx),
		newStorageMigrateListUpCmd(ctx), newStorageMigrateListDownCmd(ctx),
		newStorageMigrateHistoryCmd(ctx),
	)

	return cmd
}

func newStorageMigrateHistoryCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "history",
		Short:   cmdAutheliaStorageMigrateHistoryShort,
		Long:    cmdAutheliaStorageMigrateHistoryLong,
		Example: cmdAutheliaStorageMigrateHistoryExample,
		RunE:    ctx.StorageMigrateHistoryRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageMigrateListUpCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "list-up",
		Short:   cmdAutheliaStorageMigrateListUpShort,
		Long:    cmdAutheliaStorageMigrateListUpLong,
		Example: cmdAutheliaStorageMigrateListUpExample,
		RunE:    ctx.NewStorageMigrateListRunE(true),
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageMigrateListDownCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     "list-down",
		Short:   cmdAutheliaStorageMigrateListDownShort,
		Long:    cmdAutheliaStorageMigrateListDownLong,
		Example: cmdAutheliaStorageMigrateListDownExample,
		RunE:    ctx.NewStorageMigrateListRunE(false),
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageMigrateUpCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     storageMigrateDirectionUp,
		Short:   cmdAutheliaStorageMigrateUpShort,
		Long:    cmdAutheliaStorageMigrateUpLong,
		Example: cmdAutheliaStorageMigrateUpExample,
		RunE:    ctx.NewStorageMigrationRunE(true),
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().IntP(cmdFlagNameTarget, "t", 0, "sets the version to migrate to, by default this is the latest version")

	return cmd
}

func newStorageMigrateDownCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     storageMigrateDirectionDown,
		Short:   cmdAutheliaStorageMigrateDownShort,
		Long:    cmdAutheliaStorageMigrateDownLong,
		Example: cmdAutheliaStorageMigrateDownExample,
		RunE:    ctx.NewStorageMigrationRunE(false),
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().IntP(cmdFlagNameTarget, "t", 0, "sets the version to migrate to")
	cmd.Flags().Bool(cmdFlagNameDestroyData, false, "confirms you want to destroy data with this migration")

	return cmd
}

func newStorageLogsCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               storageLogs,
		Short:             cmdAutheliaStorageLogsShort,
		Long:              cmdAutheliaStorageLogsLong,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageLogsAuthCmd(ctx),
	)

	return cmd
}

func newStorageLogsAuthCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               storageLogsAuth,
		Short:             cmdAutheliaStorageLogsAuthShort,
		Long:              cmdAutheliaStorageLogsAuthLong,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
	}

	cmd.AddCommand(
		newStorageLogsAuthPruneCmd(ctx),
		newStorageLogsAuthStatsCmd(ctx),
	)

	return cmd
}

func newStorageLogsAuthPruneCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               storageLogsAuthPrune,
		Short:             cmdAutheliaStorageLogsAuthPruneShort,
		Long:              cmdAutheliaStorageLogsAuthPruneLong,
		Example:           cmdAutheliaStorageLogsAuthPruneExample,
		RunE:              ctx.StorageLogsAuthPruneRunE,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
	}

	cmd.Flags().String(cmdFlagLogsOlderThan, "", "Delete logs older than this duration (e.g., 90d, 6M, 1y)")
	cmd.Flags().Int(cmdFlagLogsBatchSize, 20000, "Number of records to delete per batch (prevents long-running commands)")
	cmd.Flags().Bool(cmdFlagLogsDryRun, false, "Show what would be deleted without actually deleting")

	if err := cmd.MarkFlagRequired(cmdFlagLogsOlderThan); err != nil {
		panic(err)
	}

	return cmd
}

func newStorageLogsAuthStatsCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:               storageLogsAuthStats,
		Short:             cmdAutheliaStorageLogsAuthStatsShort,
		Long:              cmdAutheliaStorageLogsAuthStatsLong,
		Example:           cmdAutheliaStorageLogsAuthStatsExample,
		RunE:              ctx.StorageLogsAuthStatsRunE,
		Args:              cobra.NoArgs,
		DisableAutoGenTag: true,
	}

	return cmd
}

func newStorageEncryptRotateHMACExternalIdentityLinkCmd(ctx *CmdCtx) (cmd *cobra.Command) {
	cmd = &cobra.Command{
		Use:     cmdUseStorageEncryptionRotateHMACExternalIdentityLink,
		Short:   cmdAutheliaStorageEncryptionRotateHMACExternalIdentityLinkShort,
		Long:    cmdAutheliaStorageEncryptionRotateHMACExternalIdentityLinkLong,
		Example: cmdAutheliaStorageEncryptionRotateHMACExternalIdentityLinkExample,
		RunE:    ctx.StorageSchemaEncryptionRotateRunE,
		Args:    cobra.NoArgs,

		DisableAutoGenTag: true,
	}

	cmd.Flags().BoolP(cmdFlagNameForce, "f", false, "force the rotation without confirmation")

	return cmd
}

func addStoragePersistentFlags(cmd *cobra.Command) {
	cmd.PersistentFlags().String(cmdFlagNameEncryptionKey, "", "the storage encryption key to use")

	cmd.PersistentFlags().String(cmdFlagNameSQLite3Path, "", "the SQLite database path")

	cmd.PersistentFlags().String(cmdFlagNameMySQLAddress, "tcp://127.0.0.1:3306", "the MySQL server address")
	cmd.PersistentFlags().String(cmdFlagNameMySQLDatabase, "authelia", "the MySQL database name")
	cmd.PersistentFlags().String(cmdFlagNameMySQLUsername, "authelia", "the MySQL username")
	cmd.PersistentFlags().String(cmdFlagNameMySQLPassword, "", "the MySQL password")

	cmd.PersistentFlags().String(cmdFlagNamePostgreSQLAddress, "tcp://127.0.0.1:5432", "the PostgreSQL server address")
	cmd.PersistentFlags().String(cmdFlagNamePostgreSQLDatabase, "authelia", "the PostgreSQL database name")
	cmd.PersistentFlags().String(cmdFlagNamePostgreSQLSchema, "public", "the PostgreSQL schema name")
	cmd.PersistentFlags().String(cmdFlagNamePostgreSQLUsername, "authelia", "the PostgreSQL username")
	cmd.PersistentFlags().String(cmdFlagNamePostgreSQLPassword, "", "the PostgreSQL password")
}
