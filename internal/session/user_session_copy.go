// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"maps"
	"slices"
)

func (s UserSession) deepCopy() (session UserSession) {
	session = s

	session.CSRF = slices.Clone(s.CSRF)
	session.RemoteNetwork = slices.Clone(s.RemoteNetwork)
	session.AuthenticationMethodRefs.Extra = slices.Clone(s.AuthenticationMethodRefs.Extra)
	session.WebAuthn = s.WebAuthn.deepCopy()
	session.Elevations.User = s.Elevations.User.deepCopy()
	session.Elevations.Admin = s.Elevations.Admin.deepCopy()

	if s.PasswordResetUsername != nil {
		session.PasswordResetUsername = new(*s.PasswordResetUsername)
	}

	if s.PasswordChangeRequiredUsername != nil {
		session.PasswordChangeRequiredUsername = new(*s.PasswordChangeRequiredUsername)
	}

	if s.TOTP != nil {
		session.TOTP = new(*s.TOTP)
	}

	if s.ExternalIdentity != nil {
		session.ExternalIdentity = new(*s.ExternalIdentity)
	}

	if s.ExternalIdentityPending != nil {
		session.ExternalIdentityPending = new(*s.ExternalIdentityPending)
	}

	if s.MobileCredential != nil {
		session.MobileCredential = new(*s.MobileCredential)
	}

	return session
}

func (w *WebAuthn) deepCopy() (webAuthn *WebAuthn) {
	if w == nil {
		return nil
	}

	value := *w

	if w.SessionData != nil {
		data := *w.SessionData

		data.UserID = slices.Clone(w.UserID)
		data.CredParams = slices.Clone(w.CredParams)
		data.Extensions.Requested = slices.Clone(w.Extensions.Requested)
		data.Extensions.Extra = maps.Clone(w.Extensions.Extra)

		if w.AllowedCredentialIDs != nil {
			data.AllowedCredentialIDs = make([][]byte, len(w.AllowedCredentialIDs))

			for i, id := range w.AllowedCredentialIDs {
				data.AllowedCredentialIDs[i] = slices.Clone(id)
			}
		}

		value.SessionData = &data
	}

	return &value
}

func (e *Elevation) deepCopy() (elevation *Elevation) {
	if e == nil {
		return nil
	}

	value := *e

	value.RemoteIP = slices.Clone(e.RemoteIP)

	return &value
}
