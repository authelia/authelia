// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/model"
)

func TestSQLProviderExternalIdentitySession(t *testing.T) {
	const issuer = "https://op.example.com"

	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	save := func(publicID, subject, sid string) (session model.ExternalIdentitySession) {
		session = model.NewExternalIdentitySession(model.ExternalIdentitySession{
			Protocol: "oauth2", SessionIssuer: "issuer", PublicID: publicID, Provider: "example", ClientID: "client", Issuer: issuer,
			Subject: subject, SessionID: sid, SessionState: "the-state", IDToken: []byte("the.id.token"), CreatedAt: now,
		})

		require.NoError(t, provider.SaveExternalIdentitySession(ctx, session))

		return session
	}

	expected := save("public-1", "john", "sid-1")
	save("public-2", "john", "sid-2")
	save("public-3", "john", "")
	save("public-4", "fred", "sid-4")

	t.Run("ShouldLoadEveryValue", func(t *testing.T) {
		actual, err := provider.LoadExternalIdentitySession(ctx, "issuer", "public-1")
		require.NoError(t, err)
		require.NotNil(t, actual)

		expected.ID = actual.ID

		assert.True(t, expected.CreatedAt.Equal(actual.CreatedAt))

		actual.CreatedAt = expected.CreatedAt

		assert.Equal(t, expected, *actual)
	})

	t.Run("ShouldEncryptOnlyTheIDToken", func(t *testing.T) {
		var row struct {
			IDToken []byte `db:"id_token"`
			Issuer  string `db:"issuer"`
			Subject string `db:"subject"`
			SID     string `db:"sid"`
		}

		require.NoError(t, provider.db.GetContext(ctx, &row, "SELECT id_token, issuer, subject, sid FROM external_identity_session WHERE public_id = 'public-1';"))

		assert.NotContains(t, string(row.IDToken), "the.id.token")
		assert.Equal(t, []string{issuer, "john", "sid-1"}, []string{row.Issuer, row.Subject, row.SID})
	})

	t.Run("ShouldNotDecryptTheIDTokenOfAnotherSession", func(t *testing.T) {
		_, err := provider.db.ExecContext(ctx, "UPDATE external_identity_session SET id_token = (SELECT id_token FROM external_identity_session WHERE public_id = 'public-1') WHERE public_id = 'public-4';")
		require.NoError(t, err)

		_, err = provider.LoadExternalIdentitySession(ctx, "issuer", "public-4")
		assert.ErrorContains(t, err, "error decrypting external identity session id token")

		result, err := provider.SchemaEncryptionCheckKey(ctx, true)
		require.NoError(t, err)

		assert.Equal(t, 1, result.Tables[tableExternalIdentitySession].Invalid)
		assert.Equal(t, 4, result.Tables[tableExternalIdentitySession].Total)
	})

	t.Run("ShouldReturnNilWhenAbsent", func(t *testing.T) {
		actual, err := provider.LoadExternalIdentitySession(ctx, "other", "public-1")

		assert.NoError(t, err)
		assert.Nil(t, actual)
	})

	testCases := []struct {
		name     string
		issuer   string
		subject  string
		sid      string
		expected []string
	}{
		{"ShouldFindTheSessionID", issuer, "", "sid-1", []string{"public-1"}},
		{"ShouldFindTheSessionIDAndTheSubjectWithoutOne", issuer, "john", "sid-1", []string{"public-1", "public-3"}},
		{"ShouldFindEverySessionOfTheSubject", issuer, "john", "", []string{"public-1", "public-2", "public-3"}},
		{"ShouldNotFindAnotherIssuer", "https://other.example.com", "john", "sid-1", nil},
		{"ShouldNotFindEmptyValues", issuer, "", "", nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			sessions, err := provider.LoadExternalIdentitySessionsByLogout(ctx, model.NewExternalIdentityLogout("oauth2", tc.issuer, tc.subject, tc.sid, now, time.Minute))
			require.NoError(t, err)

			var actual []string

			for _, session := range sessions {
				actual = append(actual, session.PublicID)

				assert.Empty(t, session.IDToken)
			}

			assert.Equal(t, tc.expected, actual)
		})
	}

	t.Run("ShouldPageAndDelete", func(t *testing.T) {
		first, err := provider.LoadExternalIdentitySessions(ctx, 0, 3)
		require.NoError(t, err)
		require.Len(t, first, 3)

		require.NoError(t, provider.DeleteExternalIdentitySession(ctx, first[0].ID))
		require.NoError(t, provider.DeleteExternalIdentitySession(ctx, first[0].ID))

		second, err := provider.LoadExternalIdentitySessions(ctx, first[2].ID, 3)
		require.NoError(t, err)
		require.Len(t, second, 1)
		assert.Equal(t, "public-4", second[0].PublicID)

		actual, err := provider.LoadExternalIdentitySession(ctx, "issuer", "public-1")
		require.NoError(t, err)
		assert.Nil(t, actual)
	})

	t.Run("ShouldLoadASessionWithoutAnIDToken", func(t *testing.T) {
		require.NoError(t, provider.SaveExternalIdentitySession(ctx, model.NewExternalIdentitySession(model.ExternalIdentitySession{Protocol: "oauth2", SessionIssuer: "issuer", PublicID: "public-5", Provider: "github", Issuer: "https://github.com", Subject: "1", CreatedAt: now})))

		actual, err := provider.LoadExternalIdentitySession(ctx, "issuer", "public-5")
		require.NoError(t, err)
		require.NotNil(t, actual)
		assert.Empty(t, actual.IDToken)

		sessions, err := provider.LoadExternalIdentitySessionsByLogout(ctx, model.NewExternalIdentityLogout("oauth2", "https://github.com", "1", "", now, time.Minute))
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, "public-5", sessions[0].PublicID)
	})

	t.Run("ShouldNotSaveTheSameSessionTwice", func(t *testing.T) {
		assert.Error(t, provider.SaveExternalIdentitySession(ctx, model.ExternalIdentitySession{SessionIssuer: "issuer", PublicID: "public-2", IDToken: []byte("a")}))
	})
}

func TestSQLProviderExternalIdentityLogout(t *testing.T) {
	const issuer = "https://op.example.com"

	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	require.NoError(t, provider.SaveExternalIdentityLogout(ctx, model.NewExternalIdentityLogout("oauth2", issuer, "john", "", now, time.Minute)))
	require.NoError(t, provider.SaveExternalIdentityLogout(ctx, model.NewExternalIdentityLogout("oauth2", issuer, "", "sid-1", now, time.Minute*5)))

	session := model.NewExternalIdentitySession(model.ExternalIdentitySession{Protocol: "oauth2", Issuer: issuer, Subject: "john", SessionID: "sid-1"})

	logouts, err := provider.LoadExternalIdentityLogoutsBySession(ctx, session)
	require.NoError(t, err)
	require.Len(t, logouts, 2)
	assert.True(t, now.Equal(logouts[0].ReceivedAt))

	logouts, err = provider.LoadExternalIdentityLogoutsBySession(ctx, model.NewExternalIdentitySession(model.ExternalIdentitySession{Protocol: "oauth2", Issuer: issuer, Subject: "fred"}))
	require.NoError(t, err)
	assert.Empty(t, logouts)

	require.NoError(t, provider.DeleteExpiredExternalIdentityLogouts(ctx, now.Add(time.Minute*2)))

	logouts, err = provider.LoadExternalIdentityLogoutsBySession(ctx, session)
	require.NoError(t, err)
	assert.Len(t, logouts, 1)
}

func TestSQLProviderExternalIdentityEndSession(t *testing.T) {
	provider := newTestSQLiteProvider(t)
	require.NoError(t, provider.StartupCheck())

	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	require.NoError(t, provider.SaveExternalIdentityEndSession(ctx, model.NewExternalIdentityEndSession("a", "https://a.example.com", now, now.Add(time.Minute))))
	require.NoError(t, provider.SaveExternalIdentityEndSession(ctx, model.NewExternalIdentityEndSession("b", "https://b.example.com", now, now.Add(time.Hour))))

	actual, err := provider.ConsumeExternalIdentityEndSession(ctx, "a")
	require.NoError(t, err)
	assert.Nil(t, actual, "the state itself isn't stored")

	require.NoError(t, provider.DeleteExpiredExternalIdentityEndSessions(ctx, now.Add(time.Minute*2)))

	actual, err = provider.ConsumeExternalIdentityEndSession(ctx, model.NewExternalIdentityEndSessionSignature("a"))
	require.NoError(t, err)
	assert.Nil(t, actual)

	actual, err = provider.ConsumeExternalIdentityEndSession(ctx, model.NewExternalIdentityEndSessionSignature("b"))
	require.NoError(t, err)
	require.NotNil(t, actual)
	assert.Equal(t, "https://b.example.com", actual.TargetURL)
	assert.True(t, now.Add(time.Hour).Equal(actual.ExpiresAt))

	actual, err = provider.ConsumeExternalIdentityEndSession(ctx, model.NewExternalIdentityEndSessionSignature("b"))
	require.NoError(t, err)
	assert.Nil(t, actual, "a logout only returns once")
}
