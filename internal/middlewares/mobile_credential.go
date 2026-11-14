// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"context"
	"strings"
	"time"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/storage"
)

const (
	mobileCredentialGarbageCollectionFrequency = 5 * time.Minute

	pathMobileCredentialRegister        = "/api/register/app"
	pathMobileCredentialRegisterConfirm = "/api/register/app/confirm/"
	pathMobileCredentialChallenge       = "/api/secondfactor/app/challenge/"
	pathMobileCredentialConfirmation    = "/api/secondfactor/app/confirmation/"
	pathMobileCredential                = "/api/secondfactor/app/device"

	valueRedacted = "{redacted}"
)

// NewMobileCredentialGarbageCollector returns a GarbageCollectorProvider which prunes the expired mobile credential
// request nonces, registrations and challenges from the storage provider.
func NewMobileCredentialGarbageCollector(provider storage.Provider, clock clock.Provider) *MobileCredentialGarbageCollector {
	return &MobileCredentialGarbageCollector{provider: provider, clock: clock}
}

// MobileCredentialGarbageCollector is a GarbageCollectorProvider for the mobile credential storage.
type MobileCredentialGarbageCollector struct {
	provider storage.Provider
	clock    clock.Provider
}

// GarbageCollection prunes the expired mobile credential storage.
func (c *MobileCredentialGarbageCollector) GarbageCollection(ctx context.Context) (err error) {
	return c.provider.PruneMobileCredential(ctx, c.clock.Now())
}

// GarbageCollectionFrequency returns the frequency of the mobile credential storage garbage collection.
func (c *MobileCredentialGarbageCollector) GarbageCollectionFrequency(ctx context.Context) (frequency time.Duration) {
	return mobileCredentialGarbageCollectionFrequency
}

// IsMobileCredentialPath returns true if the path, with any base path removed, belongs to the app
// authenticator device endpoints.
func IsMobileCredentialPath(path string) bool {
	_, ok := mobileCredentialPathRedacted(path)

	return ok
}

// RedactMobileCredentialPath returns the path with the secret portion of any mobile credential endpoint
// redacted. Unlike IsMobileCredentialPath the path may include a base path.
func RedactMobileCredentialPath(path string) string {
	for i := 0; i < len(path); i++ {
		if path[i] != '/' || !strings.HasPrefix(path[i:], "/api/") {
			continue
		}

		if redacted, ok := mobileCredentialPathRedacted(path[i:]); ok {
			return path[:i] + redacted
		}
	}

	return path
}

func mobileCredentialPathRedacted(path string) (redacted string, ok bool) {
	switch path {
	case pathMobileCredentialRegister, pathMobileCredential:
		return path, true
	}

	for _, prefix := range []string{pathMobileCredentialRegisterConfirm, pathMobileCredentialRegister + "/", pathMobileCredentialChallenge, pathMobileCredentialConfirmation, pathMobileCredential + "/"} {
		if strings.HasPrefix(path, prefix) {
			return prefix + valueRedacted, true
		}
	}

	return path, false
}
