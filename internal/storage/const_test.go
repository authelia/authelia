// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"time"

	"github.com/google/uuid"
)

const (
	LatestVersion = 37
)

var (
	testUserMetadataSubjectJohn = uuid.MustParse("6a8c1c2d-6f3e-4f4b-9b8e-1d2c3b4a5f60")
	testUserMetadataSubjectFred = uuid.MustParse("0f1e2d3c-4b5a-4968-8776-5a4b3c2d1e0f")

	testUserMetadataJTIPending      = uuid.MustParse("1b6a4f0e-2a5c-4d3e-8f71-0c9b8a7d6e51")
	testUserMetadataJTIAdminPending = uuid.MustParse("2c7b5a1f-3b6d-4e4f-9a82-1d0c9b8e7f62")
	testUserMetadataJTIRevoked      = uuid.MustParse("3d8c6b2a-4c7e-4f5a-8b93-2e1d0c9f8a73")
	testUserMetadataJTIConsumed     = uuid.MustParse("4e9d7c3b-5d8f-4a6b-9ca4-3f2e1d0a9b84")
	testUserMetadataJTIOther        = uuid.MustParse("5fae8d4c-6e9a-4b7c-8db5-4a3f2e1b0c95")

	testUserMetadataExpired = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	testUserMetadataFirst   = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	testUserMetadataSecond  = time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)

	testUserMetadataOAuth2SessionTables = []string{
		tableOAuth2AccessTokenSession,
		tableOAuth2AuthorizeCodeSession,
		tableOAuth2DeviceCodeSession,
		tableOAuth2OpenIDConnectSession,
		tableOAuth2PKCERequestSession,
		tableOAuth2RefreshTokenSession,
	}
)
