// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestExternalIdentityLogoutIncludes(t *testing.T) {
	const issuer = "https://op.example.com"

	now := time.Unix(1700000000, 0)

	session := func(issuer, subject, sid string) ExternalIdentitySession {
		return NewExternalIdentitySession(ExternalIdentitySession{Protocol: "oauth2", Issuer: issuer, Subject: subject, SessionID: sid})
	}

	another := NewExternalIdentitySession(ExternalIdentitySession{Protocol: "saml2", Issuer: issuer, Subject: "sub", SessionID: "a"})

	testCases := []struct {
		name     string
		subject  string
		sid      string
		session  ExternalIdentitySession
		expected bool
	}{
		{"ShouldIncludeTheSessionID", "", "a", session(issuer, "sub", "a"), true},
		{"ShouldIncludeTheSessionIDOfAnotherSubject", "other", "a", session(issuer, "sub", "a"), true},
		{"ShouldNotIncludeAnotherSessionIDOfTheSubject", "sub", "a", session(issuer, "sub", "b"), false},
		{"ShouldIncludeTheSubjectWithoutASessionID", "sub", "a", session(issuer, "sub", ""), true},
		{"ShouldIncludeEverySessionOfTheSubject", "sub", "", session(issuer, "sub", "b"), true},
		{"ShouldNotIncludeAnotherSubject", "sub", "", session(issuer, "other", "b"), false},
		{"ShouldNotIncludeAnotherIssuer", "sub", "a", session("https://other.example.com", "sub", "a"), false},
		{"ShouldNotIncludeTheSessionIDOfAnotherProtocol", "sub", "a", another, false},
		{"ShouldNotIncludeTheSubjectOfAnotherProtocol", "sub", "", another, false},
		{"ShouldNotIncludeEmptyValues", "", "a", session(issuer, "", ""), false},
		{"ShouldNotIncludeASubjectWhichIsTheSessionID", "", "a", session(issuer, "a", ""), false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, NewExternalIdentityLogout("oauth2", issuer, tc.subject, tc.sid, now, time.Minute).Includes(tc.session))
		})
	}
}

func TestExternalIdentityLogoutIncludesSignIn(t *testing.T) {
	const issuer = "https://op.example.com"

	received := time.Unix(1700000000, 0)
	session := NewExternalIdentitySession(ExternalIdentitySession{Protocol: "oauth2", Issuer: issuer, Subject: "sub", SessionID: "a"})

	testCases := []struct {
		name     string
		subject  string
		sid      string
		started  time.Duration
		now      time.Duration
		expected bool
	}{
		{"ShouldIncludeASignInWhichWasInProgress", "sub", "", -time.Minute, time.Second, true},
		{"ShouldNotIncludeALaterSignInOfTheSubject", "sub", "", time.Minute, time.Minute * 2, false},
		{"ShouldIncludeALaterSignInWithTheSessionID", "", "a", time.Minute, time.Minute * 2, true},
		{"ShouldAllowForDifferentClocks", "sub", "", time.Second * 3, time.Second * 4, true},
		{"ShouldNotIncludeOnceExpired", "", "a", -time.Minute, time.Minute * 6, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logout := NewExternalIdentityLogout("oauth2", issuer, tc.subject, tc.sid, received, time.Minute*5)

			assert.Equal(t, tc.expected, logout.IncludesSignIn(session, received.Add(tc.started), received.Add(tc.now)))
		})
	}
}
