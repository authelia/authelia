// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"time"
)

// UserDetailsDigest is a digest of the details of a user which are used to populate claims, along with the time the
// details were first observed to have this digest.
type UserDetailsDigest struct {
	Digest    string
	UpdatedAt time.Time
}
