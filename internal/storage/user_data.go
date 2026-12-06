// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/authelia/authelia/v4/internal/model"
)

// DeleteUserData removes everything the storage provider holds for a deleted user. Every step is attempted in a fixed
// order regardless of the outcome of the steps before it, and the failures are returned joined. The pending identity
// verifications such as password reset links are deleted. The opaque identifiers are retained so a recreated user
// presents the same subject, as are the TOTP history, the bans, the consumed identity verifications, and the one-time
// codes. Sessions are not touched as they aren't held by the storage provider.
func DeleteUserData(ctx context.Context, provider Provider, username string, ip model.NullIP) (err error) {
	var errs []error

	if err = provider.DeleteTOTPConfiguration(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the TOTP configuration: %w", err))
	}

	if err = provider.DeleteWebAuthnCredentialByUsername(ctx, username, ""); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the WebAuthn credentials: %w", err))
	}

	if err = provider.DeleteWebAuthnUsersByUsername(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the WebAuthn user handles: %w", err))
	}

	if err = provider.DeletePreferredDuoDevice(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the preferred Duo device: %w", err))
	}

	if err = provider.RevokeRecoveryCodesByUsername(ctx, username, ip); err != nil {
		errs = append(errs, fmt.Errorf("error revoking the recovery codes: %w", err))
	}

	if err = provider.DeleteIdentityVerificationsByUsername(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the pending identity verifications: %w", err))
	}

	errs = append(errs, deleteUserExternalIdentityLinks(ctx, provider, username)...)

	if err = provider.RevokeOAuth2SessionsByUsername(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error revoking the OAuth 2.0 sessions: %w", err))
	}

	if err = provider.DeleteUserPreferencesByUsername(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the preferences: %w", err))
	}

	if err = provider.DeleteUserByUsername(ctx, username); err != nil {
		errs = append(errs, fmt.Errorf("error deleting the metadata: %w", err))
	}

	return errors.Join(errs...)
}

func deleteUserExternalIdentityLinks(ctx context.Context, provider Provider, username string) (errs []error) {
	links, err := provider.LoadExternalIdentityLinksByUsername(ctx, username)

	switch {
	case errors.Is(err, ErrNoExternalIdentityLink):
		return nil
	case err != nil:
		return []error{fmt.Errorf("error loading the external identity links: %w", err)}
	}

	for _, link := range links {
		if err = provider.DeleteExternalIdentityLink(ctx, username, link.ID); err != nil {
			errs = append(errs, fmt.Errorf("error deleting the external identity link with id '%d': %w", link.ID, err))
		}
	}

	return errs
}
