// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/storage"
)

func TestDeleteUserData(t *testing.T) {
	ip := model.NewNullIP(net.ParseIP("127.0.0.1"))

	testCases := []struct {
		Name   string
		Setup  func(ctx context.Context, provider *mocks.MockStorage)
		Expect string
	}{
		{
			Name: "ShouldRemoveAllUserState",
			Setup: func(ctx context.Context, provider *mocks.MockStorage) {
				gomock.InOrder(
					provider.EXPECT().DeleteTOTPConfiguration(ctx, "john").Return(nil),
					provider.EXPECT().DeleteWebAuthnCredentialByUsername(ctx, "john", "").Return(nil),
					provider.EXPECT().DeleteWebAuthnUsersByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeletePreferredDuoDevice(ctx, "john").Return(nil),
					provider.EXPECT().RevokeRecoveryCodesByUsername(ctx, "john", ip).Return(nil),
					provider.EXPECT().LoadExternalIdentityLinksByUsername(ctx, "john").Return([]model.ExternalIdentityLink{{ID: 4}, {ID: 7}}, nil),
					provider.EXPECT().DeleteExternalIdentityLink(ctx, "john", 4).Return(nil),
					provider.EXPECT().DeleteExternalIdentityLink(ctx, "john", 7).Return(nil),
					provider.EXPECT().RevokeOAuth2SessionsByUsername(ctx, "john").Return(nil),
					provider.EXPECT().RevokeOAuth2ConsentPreConfigurationsByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeleteUserPreferencesByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeleteUserByUsername(ctx, "john").Return(nil),
				)
			},
			Expect: "",
		},
		{
			Name: "ShouldSkipExternalIdentityLinksWhenThereAreNone",
			Setup: func(ctx context.Context, provider *mocks.MockStorage) {
				gomock.InOrder(
					provider.EXPECT().DeleteTOTPConfiguration(ctx, "john").Return(nil),
					provider.EXPECT().DeleteWebAuthnCredentialByUsername(ctx, "john", "").Return(nil),
					provider.EXPECT().DeleteWebAuthnUsersByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeletePreferredDuoDevice(ctx, "john").Return(nil),
					provider.EXPECT().RevokeRecoveryCodesByUsername(ctx, "john", ip).Return(nil),
					provider.EXPECT().LoadExternalIdentityLinksByUsername(ctx, "john").Return(nil, storage.ErrNoExternalIdentityLink),
					provider.EXPECT().RevokeOAuth2SessionsByUsername(ctx, "john").Return(nil),
					provider.EXPECT().RevokeOAuth2ConsentPreConfigurationsByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeleteUserPreferencesByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeleteUserByUsername(ctx, "john").Return(nil),
				)
			},
			Expect: "",
		},
		{
			Name: "ShouldAttemptEveryStepAndJoinEveryFailure",
			Setup: func(ctx context.Context, provider *mocks.MockStorage) {
				gomock.InOrder(
					provider.EXPECT().DeleteTOTPConfiguration(ctx, "john").Return(errors.New("totp")),
					provider.EXPECT().DeleteWebAuthnCredentialByUsername(ctx, "john", "").Return(errors.New("credentials")),
					provider.EXPECT().DeleteWebAuthnUsersByUsername(ctx, "john").Return(errors.New("handles")),
					provider.EXPECT().DeletePreferredDuoDevice(ctx, "john").Return(errors.New("duo")),
					provider.EXPECT().RevokeRecoveryCodesByUsername(ctx, "john", ip).Return(errors.New("recovery")),
					provider.EXPECT().LoadExternalIdentityLinksByUsername(ctx, "john").Return([]model.ExternalIdentityLink{{ID: 4}, {ID: 7}}, nil),
					provider.EXPECT().DeleteExternalIdentityLink(ctx, "john", 4).Return(errors.New("link four")),
					provider.EXPECT().DeleteExternalIdentityLink(ctx, "john", 7).Return(errors.New("link seven")),
					provider.EXPECT().RevokeOAuth2SessionsByUsername(ctx, "john").Return(errors.New("sessions")),
					provider.EXPECT().RevokeOAuth2ConsentPreConfigurationsByUsername(ctx, "john").Return(errors.New("consents")),
					provider.EXPECT().DeleteUserPreferencesByUsername(ctx, "john").Return(errors.New("preferences")),
					provider.EXPECT().DeleteUserByUsername(ctx, "john").Return(errors.New("metadata")),
				)
			},
			Expect: "error deleting the TOTP configuration: totp\n" +
				"error deleting the WebAuthn credentials: credentials\n" +
				"error deleting the WebAuthn user handles: handles\n" +
				"error deleting the preferred Duo device: duo\n" +
				"error revoking the recovery codes: recovery\n" +
				"error deleting the external identity link with id '4': link four\n" +
				"error deleting the external identity link with id '7': link seven\n" +
				"error revoking the OAuth 2.0 sessions: sessions\n" +
				"error revoking the OAuth 2.0 consent pre-configurations: consents\n" +
				"error deleting the preferences: preferences\n" +
				"error deleting the metadata: metadata",
		},
		{
			Name: "ShouldContinueWhenExternalIdentityLinksFailToLoad",
			Setup: func(ctx context.Context, provider *mocks.MockStorage) {
				gomock.InOrder(
					provider.EXPECT().DeleteTOTPConfiguration(ctx, "john").Return(nil),
					provider.EXPECT().DeleteWebAuthnCredentialByUsername(ctx, "john", "").Return(nil),
					provider.EXPECT().DeleteWebAuthnUsersByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeletePreferredDuoDevice(ctx, "john").Return(nil),
					provider.EXPECT().RevokeRecoveryCodesByUsername(ctx, "john", ip).Return(nil),
					provider.EXPECT().LoadExternalIdentityLinksByUsername(ctx, "john").Return(nil, errors.New("links")),
					provider.EXPECT().RevokeOAuth2SessionsByUsername(ctx, "john").Return(nil),
					provider.EXPECT().RevokeOAuth2ConsentPreConfigurationsByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeleteUserPreferencesByUsername(ctx, "john").Return(nil),
					provider.EXPECT().DeleteUserByUsername(ctx, "john").Return(nil),
				)
			},
			Expect: "error loading the external identity links: links",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			provider := mocks.NewMockStorage(ctrl)

			ctx := context.Background()

			if tc.Setup != nil {
				tc.Setup(ctx, provider)
			}

			err := storage.DeleteUserData(ctx, provider, "john", ip)

			if tc.Expect == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Expect)
			}
		})
	}
}
