// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/random"
)

func TestDefaultStrategy_NewDefault(t *testing.T) {
	testCases := []struct {
		name     string
		samesite string
		domain   string
		expected string
	}{
		{
			"ShouldUseConfiguredDomainWithLax",
			"lax",
			testDomain,
			testDomain,
		},
		{
			"ShouldUseConfiguredDomainWithStrict",
			"strict",
			testDomain,
			testDomain,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			strategy := newTestStrategy(t, func(config *schema.SessionCookie) {
				config.SameSite = tc.samesite
				config.Domain = tc.domain
			})

			userSession := strategy.NewDefault()

			assert.Equal(t, tc.expected, userSession.CookieDomain)
		})
	}
}

func TestDefaultStrategy_GetIssuerShouldReturnNonEmptySignature(t *testing.T) {
	strategy := newTestStrategy(t, nil)

	issuer := strategy.GetIssuer()

	assert.NotEmpty(t, issuer)
	assert.Len(t, issuer, 64)
}

func TestDefaultStrategy_GetIssuerShouldBeStableAcrossCalls(t *testing.T) {
	strategy := newTestStrategy(t, nil)

	first := strategy.GetIssuer()
	second := strategy.GetIssuer()

	assert.Equal(t, first, second)
}

func TestDefaultStrategy_GetIssuerShouldBeDerivedFromCookieDomain(t *testing.T) {
	strategyA := newTestStrategy(t, func(config *schema.SessionCookie) {
		config.Domain = "example.com"
	})
	strategyB := newTestStrategy(t, func(config *schema.SessionCookie) {
		config.Domain = "example.com"
	})
	strategyC := newTestStrategy(t, func(config *schema.SessionCookie) {
		config.Domain = "other.example.com"
	})

	assert.Equal(t, strategyA.GetIssuer(), strategyB.GetIssuer())
	assert.NotEqual(t, strategyA.GetIssuer(), strategyC.GetIssuer())
}

func TestDefaultStrategy_GetShouldReturnDefaultSessionForAnonymousRequest(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession, err := strategy.Get(ctx)

	require.NoError(t, err)
	require.NotNil(t, userSession)

	assert.True(t, userSession.IsAnonymous())
	assert.Equal(t, testDomain, userSession.CookieDomain)
}

func TestDefaultStrategy_GetShouldReturnDefaultSessionForUnknownCookie(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	ctx.cookies[testNameSession] = newTestCookie("an-identifier-which-was-never-saved")

	userSession, err := strategy.Get(ctx)

	require.NoError(t, err)
	require.NotNil(t, userSession)

	assert.True(t, userSession.IsAnonymous())
}

func TestDefaultStrategy_SaveAndGetShouldRoundTrip(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	cookie, ok := ctx.cookies[testNameSession]
	require.True(t, ok)
	assert.NotEmpty(t, cookie)

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	require.NotNil(t, actual)

	assert.Equal(t, testUsername, actual.Username)
	assert.Equal(t, testDomain, actual.CookieDomain)
	assert.NotEmpty(t, actual.PublicID)
}

func TestDefaultStrategy_SaveShouldEncodeCookieAsUnpaddedBase64URL(t *testing.T) {
	codec := newTestCodec(t)
	repository := newTestRepository()
	strategy := newTestStrategyWithCodec(t, codec, repository)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	cookie := ctx.cookies[testNameSession]

	assert.Len(t, cookie, base64.RawURLEncoding.EncodedLen(32))
	assert.NotContains(t, cookie, "=")

	id, err := base64.RawURLEncoding.DecodeString(cookie)

	require.NoError(t, err)
	assert.Len(t, id, 32)

	record, err := repository.Get(ctx, codec.Sign([]byte(testDomain)), codec.Sign(id))

	require.NoError(t, err)
	require.NotNil(t, record)
	assert.Equal(t, codec.Sign(id), record.GetSessionSignature())
}

func TestDefaultStrategy_GetShouldReturnDefaultSessionForMalformedCookie(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	ctx.cookies[testNameSession] += "="

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	require.NotNil(t, actual)
	assert.True(t, actual.IsAnonymous())
}

func TestDefaultStrategy_SaveShouldReplaceMalformedCookie(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	ctx.cookies[testNameSession] = "not!valid"

	userSession := newTestAnonymousSessionWithState(strategy)

	require.NoError(t, strategy.Save(ctx, &userSession))

	id, err := base64.RawURLEncoding.DecodeString(ctx.cookies[testNameSession])

	require.NoError(t, err)
	assert.Len(t, id, 32)
}

func TestDefaultStrategy_ShouldTreatInvalidCookieAsNewAnonymousSession(t *testing.T) {
	existing := newTestCookieID("an-existing-authenticated-session")

	testCases := []struct {
		name   string
		cookie string
	}{
		{"ShouldIgnoreNonBase64", "not!valid"},
		{"ShouldIgnoreWhitespace", "a b"},
		{"ShouldIgnorePaddedBase64URL", base64.URLEncoding.EncodeToString(existing)},
		{"ShouldIgnoreStandardBase64", base64.StdEncoding.EncodeToString(existing)},
		{"ShouldIgnoreStandardBase64WithoutPadding", base64.RawStdEncoding.EncodeToString(append([]byte{0xfb, 0xff}, existing[2:]...))},
		{"ShouldIgnoreTrailingGarbage", encodeCookieID(existing) + "!"},
		{"ShouldIgnoreTruncatedEncoding", encodeCookieID(existing)[:len(encodeCookieID(existing))-1]},
		{"ShouldIgnoreShortIdentifier", encodeCookieID([]byte("a"))},
		{"ShouldIgnoreIdentifierOneByteShort", encodeCookieID(existing[:31])},
		{"ShouldIgnoreIdentifierOneByteLong", encodeCookieID(append(existing[:32:32], 0))},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repository := &observingRepository{testRepository: newTestRepository()}
			codec := newTestCodec(t)
			strategy := newTestStrategyWithCodec(t, codec, repository)

			authenticated := strategy.New(testUsername)

			authenticated.SetOneFactorPassword(time.Now(), false)

			seed := newTestContext()
			seed.cookies[testNameSession] = encodeCookieID(existing)

			require.NoError(t, strategy.Save(seed, &authenticated))
			require.Equal(t, encodeCookieID(existing), seed.cookies[testNameSession])

			repository.reads, repository.changes, repository.deletes = 0, 0, 0

			t.Run("Get", func(t *testing.T) {
				ctx := newTestContext()
				ctx.cookies[testNameSession] = tc.cookie

				actual, err := strategy.Get(ctx)

				require.NoError(t, err)
				require.NotNil(t, actual)
				assert.True(t, actual.IsAnonymous())
				assert.Empty(t, actual.PublicID)
			})

			t.Run("Save", func(t *testing.T) {
				ctx := newTestContext()
				ctx.cookies[testNameSession] = tc.cookie

				userSession := newTestAnonymousSessionWithState(strategy)

				require.NoError(t, strategy.Save(ctx, &userSession))

				assertNewSessionCookie(t, ctx, tc.cookie, existing)
			})

			t.Run("Regenerate", func(t *testing.T) {
				ctx := newTestContext()
				ctx.cookies[testNameSession] = tc.cookie

				require.NoError(t, strategy.Regenerate(ctx))

				assertNewSessionCookie(t, ctx, tc.cookie, existing)
			})

			t.Run("Destroy", func(t *testing.T) {
				ctx := newTestContext()
				ctx.cookies[testNameSession] = tc.cookie

				require.NoError(t, strategy.Destroy(ctx))

				assert.NotContains(t, ctx.cookies, testNameSession)
				assert.NotNil(t, ctx.cleared)
			})

			assert.Equal(t, 0, repository.reads)
			assert.Equal(t, 0, repository.changes)
			assert.Equal(t, 0, repository.deletes)

			record, err := repository.testRepository.Get(t.Context(), codec.Sign([]byte(testDomain)), codec.Sign(existing))

			require.NoError(t, err)
			require.NotNil(t, record, "the existing session was modified or removed by a malformed cookie")

			actual := &UserSession{}

			require.NoError(t, codec.Open(testDomain, record, actual))
			assert.Equal(t, testUsername, actual.Username)
		})
	}
}

func TestDefaultStrategy_SaveShouldRejectMismatchedDomain(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.CookieDomain = "notexample.com"

	err := strategy.Save(ctx, &userSession)

	assert.EqualError(t, err, "error occurred saving session: domain does not match cookie domain")
}

func TestDefaultStrategy_SaveShouldSetCookieDomainWhenEmpty(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := NewDefaultUserSession()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	assert.Equal(t, testDomain, actual.CookieDomain)
}

func TestDefaultStrategy_SaveShouldApplyRememberMeExpiration(t *testing.T) {
	testCases := []struct {
		name              string
		keepMeLoggedIn    bool
		disableRememberMe bool
		expected          time.Duration
	}{
		{
			"ShouldUseExpirationWhenNotRemembered",
			false,
			false,
			testExpiration,
		},
		{
			"ShouldUseRememberMeWhenRemembered",
			true,
			false,
			testRememberMe,
		},
		{
			"ShouldUseExpirationWhenRememberMeDisabled",
			true,
			true,
			testExpiration,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repository := newTestRepository()

			strategy := newTestStrategyWithRepository(t, repository, func(config *schema.SessionCookie) {
				config.DisableRememberMe = tc.disableRememberMe
			})

			ctx := newTestContext()

			userSession := strategy.NewDefault()
			userSession.Username = testUsername
			userSession.SetOneFactorPassword(time.Now(), false)
			userSession.KeepMeLoggedIn = tc.keepMeLoggedIn

			require.NoError(t, strategy.Save(ctx, &userSession))

			require.Len(t, repository.expirations, 2)

			for _, expiration := range repository.expirations {
				assert.Equal(t, tc.expected, expiration)
			}
		})
	}
}

func TestDefaultStrategyRegenerate(t *testing.T) {
	testCases := []struct {
		Name       string
		Have       Elevations
		Possession int64
		Assert     func(t *testing.T, actual UserSession)
	}{
		{
			Name: "ShouldPreserveElevationsOnRegenerate",
			Have: Elevations{
				User:  &Elevation{ID: 1, RemoteIP: net.ParseIP("192.0.2.1"), Expires: time.Unix(1700000000, 0).UTC()},
				Admin: &Elevation{ID: 2, RemoteIP: net.ParseIP("192.0.2.2"), Expires: time.Unix(1700001800, 0).UTC()},
			},
			Assert: func(t *testing.T, actual UserSession) {
				require.NotNil(t, actual.Elevations.User)
				require.NotNil(t, actual.Elevations.Admin)
				assert.Equal(t, 1, actual.Elevations.User.ID)
				assert.Equal(t, 2, actual.Elevations.Admin.ID)
				assert.Equal(t, "192.0.2.2", actual.Elevations.Admin.RemoteIP.String())
			},
		},
		{
			Name: "ShouldNotInventAdminElevationOnRegenerate",
			Have: Elevations{User: &Elevation{ID: 1}},
			Assert: func(t *testing.T, actual UserSession) {
				require.NotNil(t, actual.Elevations.User)
				assert.Nil(t, actual.Elevations.Admin)
			},
		},
		{
			Name:       "ShouldPreservePossessionTimestampOnRegenerate",
			Possession: 1700000000,
			Assert: func(t *testing.T, actual UserSession) {
				assert.Equal(t, int64(1700000000), actual.SecondFactorPossessionAuthnTimestamp)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			strategy := newTestStrategy(t, nil)
			ctx := newTestContext()

			userSession := strategy.NewDefault()
			userSession.Username = testUsername
			userSession.Elevations = tc.Have
			userSession.SecondFactorPossessionAuthnTimestamp = tc.Possession

			require.NoError(t, strategy.Save(ctx, &userSession))
			require.NoError(t, strategy.Regenerate(ctx))

			actual, err := strategy.Get(ctx)

			require.NoError(t, err)

			if tc.Assert != nil {
				tc.Assert(t, *actual)
			}
		})
	}
}

func TestDefaultStrategy_RegenerateShouldChangeCookieAndPreserveSession(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	original := ctx.cookies[testNameSession]

	require.NoError(t, strategy.Regenerate(ctx))

	regenerated := ctx.cookies[testNameSession]

	assert.NotEqual(t, original, regenerated)

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	assert.Equal(t, testUsername, actual.Username)
}

func TestDefaultStrategy_RegenerateShouldPreservePublicID(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	before, err := strategy.Get(ctx)
	require.NoError(t, err)

	originalSID := ctx.cookies[testNameSession]
	originalPublicID := before.PublicID
	require.NotEmpty(t, originalPublicID)

	require.NoError(t, strategy.Regenerate(ctx))

	regeneratedSID := ctx.cookies[testNameSession]
	assert.NotEqual(t, originalSID, regeneratedSID)

	after, err := strategy.Get(ctx)
	require.NoError(t, err)

	assert.Equal(t, originalPublicID, after.PublicID)
}

func TestDefaultStrategy_RegenerateShouldNotErrorForAnonymousRequest(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	require.NoError(t, strategy.Regenerate(ctx))

	assert.NotEmpty(t, ctx.cookies[testNameSession])
}

func TestDefaultStrategy_DestroyShouldClearSession(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))
	require.NoError(t, strategy.Destroy(ctx))

	assert.NotContains(t, ctx.cookies, testNameSession)

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	assert.True(t, actual.IsAnonymous())
}

func TestDefaultStrategy_DestroyShouldDeleteBackendRecordWhenSessionCannotBeDecoded(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))
	require.Len(t, repository.data, 2)

	p, ok := strategy.(*DefaultStrategy)

	require.True(t, ok)

	cookieID, err := base64.RawURLEncoding.DecodeString(ctx.cookies[testNameSession])

	require.NoError(t, err)

	repository.data[repository.key(p.codec.Sign(cookieID), p.issuer)] = []byte("not-a-decodable-session")

	require.NoError(t, strategy.Destroy(ctx))

	assert.NotContains(t, ctx.cookies, testNameSession)
	assert.NotContains(t, ctx.cookies, testNameAuthz)
	assert.Empty(t, repository.data)
}

func TestDefaultStrategy_DestroyShouldClearCookieMatchingTheCookieItSet(t *testing.T) {
	testCases := []struct {
		Name     string
		SameSite string
		Expected string
	}{
		{"ShouldMatchDomainAttributeForLax", "lax", "." + testDomain},
		{"ShouldMatchDomainAttributeForStrict", "strict", testDomain},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			strategy := newTestStrategy(t, func(config *schema.SessionCookie) {
				config.SameSite = tc.SameSite
			})

			ctx := newTestContext()

			userSession := strategy.NewDefault()
			userSession.Username = testUsername
			userSession.SetOneFactorPassword(time.Now(), false)

			require.NoError(t, strategy.Save(ctx, &userSession))
			require.NoError(t, strategy.Destroy(ctx))

			require.Len(t, ctx.cleared, 3)

			assert.Equal(t, testNameSession, ctx.cleared[0].Name)
			assert.Empty(t, ctx.cleared[0].Domain)
			assert.Equal(t, "/", ctx.cleared[0].Path)
			assert.True(t, ctx.cleared[0].Secure)
			assert.True(t, ctx.cleared[0].HttpOnly)
			assert.True(t, ctx.cleared[0].Expires.Before(time.Now()))

			assert.Equal(t, testNameAuthz, ctx.cleared[1].Name)
			assert.Equal(t, tc.Expected, ctx.cleared[1].Domain)

			assert.Equal(t, testNameCSRF, ctx.cleared[2].Name)
		})
	}
}

func TestDefaultStrategy_CSRFTokenShouldBeEmptyForAnonymousRequest(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, ""), ErrCSRFTokenNoSession)
	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, "not-a-token"), ErrCSRFTokenNoSession)

	assert.NoError(t, strategy.SetCSRFCookie(ctx))

	assert.NotContains(t, ctx.cookies, testNameCSRF)
}

func TestDefaultStrategy_CSRFTokenShouldReturnNoSessionForUnknownSessionCookie(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	ctx.cookies[testNameSession] = "an-unknown-session-cookie-value"

	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, "not-a-token"), ErrCSRFTokenNoSession)

	assert.NoError(t, strategy.SetCSRFCookie(ctx))

	assert.NotContains(t, ctx.cookies, testNameCSRF)
}

func TestDefaultStrategy_CSRFTokenShouldRejectUnreadableSession(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.New(testUsername)

	require.NoError(t, strategy.Save(previous, &userSession))

	for key := range repository.data {
		repository.data[key] = []byte("unreadable")
	}

	ctx := newTestContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	err := strategy.VerifyCSRFToken(ctx, previous.cookies[testNameCSRF])

	assert.Error(t, err)
	assert.NotErrorIs(t, err, ErrCSRFTokenNoSession)
	assert.NotErrorIs(t, err, ErrCSRFTokenInvalid)
	assert.Error(t, strategy.SetCSRFCookie(ctx))
}

func TestDefaultStrategy_VerifyCSRFTokenShouldReturnRepositoryFailure(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.New(testUsername)

	require.NoError(t, strategy.Save(previous, &userSession))

	failing := newTestStrategyWithRepository(t, &failingRepository{testRepository: repository}, nil)

	ctx := newTestContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	err := failing.VerifyCSRFToken(ctx, previous.cookies[testNameCSRF])

	assert.ErrorIs(t, err, ErrRepositoryGet)
	assert.NotErrorIs(t, err, ErrCSRFTokenNoSession)
}

func TestDefaultStrategy_SaveShouldDeliverVerifiableCSRFToken(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	token := ctx.cookies[testNameCSRF]

	require.NotEmpty(t, token)
	assert.Len(t, userSession.CSRF, 32)

	assert.Equal(t, strategy.(*DefaultStrategy).csrfToken(userSession.CSRF), token)
	assert.NoError(t, strategy.VerifyCSRFToken(ctx, token))
	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, ""), ErrCSRFTokenInvalid)
	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, token+"00"), ErrCSRFTokenInvalid)
	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, ctx.cookies[testNameSession]), ErrCSRFTokenInvalid)

	assert.NotContains(t, token, string(userSession.CSRF))

	assert.NotEqual(t, ctx.cookies[testNameSession], token)

	for key := range repository.data {
		assert.NotContains(t, key, token)
	}

	cookie := ctx.jar[testNameCSRF]

	require.NotNil(t, cookie)
	assert.Equal(t, "", cookie.Domain)
	assert.Equal(t, "/", cookie.Path)
	assert.True(t, cookie.Secure)
	assert.False(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	assert.False(t, cookie.Expires.IsZero())
	assert.Equal(t, ctx.jar[testNameSession].Expires, cookie.Expires)
}

func TestDefaultStrategy_VerifyCSRFTokenShouldRejectTokenOfAnotherCookieDomain(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	other := newTestStrategy(t, func(config *schema.SessionCookie) {
		config.Domain = "example.org"
	})

	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	token := ctx.cookies[testNameCSRF]

	require.NotEmpty(t, token)
	assert.NoError(t, strategy.VerifyCSRFToken(ctx, token))

	assert.NotEqual(t, strategy.(*DefaultStrategy).csrfToken(userSession.CSRF), other.(*DefaultStrategy).csrfToken(userSession.CSRF))
	assert.Error(t, other.VerifyCSRFToken(ctx, token))
}

func TestDefaultStrategy_RegenerateShouldRotateCSRFToken(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	original := ctx.cookies[testNameCSRF]

	require.NoError(t, strategy.Regenerate(ctx))

	regenerated := ctx.cookies[testNameCSRF]

	require.NotEmpty(t, regenerated)
	assert.NotEqual(t, original, regenerated)
	assert.NoError(t, strategy.VerifyCSRFToken(ctx, regenerated))
	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, original), ErrCSRFTokenInvalid)
}

func TestDefaultStrategy_DestroyShouldClearCSRFToken(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	token := ctx.cookies[testNameCSRF]

	require.NoError(t, strategy.Destroy(ctx))

	assert.NotContains(t, ctx.cookies, testNameCSRF)

	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, token), ErrCSRFTokenNoSession)
}

func TestDefaultStrategy_SetCSRFCookieShouldDeliverTokenForExistingSession(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	token := ctx.cookies[testNameCSRF]

	delete(ctx.cookies, testNameCSRF)

	require.NoError(t, strategy.SetCSRFCookie(ctx))

	assert.Equal(t, token, ctx.cookies[testNameCSRF])
	assert.NoError(t, strategy.VerifyCSRFToken(ctx, ctx.cookies[testNameCSRF]))
}

func TestDefaultStrategy_CSRFTokenShouldNotHonorTheSessionCookieOnAuthzEndpointRequest(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	token := ctx.cookies[testNameCSRF]

	delete(ctx.cookies, testNameCSRF)

	ctx.authz = true
	ctx.cleared = nil

	set := ctx.set

	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, token), ErrCSRFTokenNoSession)
	assert.NoError(t, strategy.SetCSRFCookie(ctx))
	assert.Equal(t, set, ctx.set)
	assert.NotContains(t, ctx.cookies, testNameCSRF)
}

func TestDefaultStrategy_SaveShouldPreserveCSRFSecret(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	original := ctx.cookies[testNameCSRF]

	userSession.KeepMeLoggedIn = true

	require.NoError(t, strategy.Save(ctx, &userSession))

	assert.Equal(t, original, ctx.cookies[testNameCSRF])
	assert.NoError(t, strategy.VerifyCSRFToken(ctx, original))
}

func TestDefaultStrategy_SetCSRFCookieShouldGenerateSecretForSessionWithoutOne(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	concrete := strategy.(*DefaultStrategy)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(ctx, &userSession))

	userSession.CSRF = nil

	sid := getTestSessionSignature(t, strategy, ctx)

	data, err := concrete.codec.Seal(testDomain, sid, userSession)
	require.NoError(t, err)

	repository.data[repository.key(sid, concrete.issuer)] = data

	delete(ctx.cookies, testNameCSRF)

	assert.ErrorIs(t, strategy.VerifyCSRFToken(ctx, "not-a-token"), ErrCSRFTokenInvalid)

	require.NoError(t, strategy.SetCSRFCookie(ctx))

	token := ctx.cookies[testNameCSRF]

	require.NotEmpty(t, token)
	assert.NoError(t, strategy.VerifyCSRFToken(ctx, token))
}

func TestDefaultStrategy_DestroyShouldNotErrorForAnonymousRequest(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	require.NoError(t, strategy.Destroy(ctx))

	assert.Empty(t, repository.data)
}

func TestDefaultStrategy_SaveShouldPropagateGeneratedPublicID(t *testing.T) {
	strategy := newTestStrategy(t, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.Empty(t, userSession.PublicID)
	require.NoError(t, strategy.Save(ctx, &userSession))

	assert.NotEmpty(t, userSession.PublicID)
}

func TestDefaultStrategy_SaveShouldNotOrphanPublicIDAcrossRegenerate(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := newTestAnonymousSessionWithState(strategy)

	require.NoError(t, strategy.Save(ctx, &userSession))

	pid := userSession.PublicID
	require.NotEmpty(t, pid)

	require.NoError(t, strategy.Regenerate(ctx))

	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	assert.Equal(t, pid, userSession.PublicID)
	assert.Len(t, liveTestRecords(t, strategy, repository, repository.data), 2)
	assert.Len(t, liveTestRecords(t, strategy, repository, repository.publicIDs), 2)
}

func TestDefaultStrategy_GetShouldNotReadSessionOfAnotherDomain(t *testing.T) {
	repository := newTestRepository()

	first := newTestStrategyWithRepository(t, repository, nil)
	second := newTestStrategyWithRepository(t, repository, func(config *schema.SessionCookie) {
		config.Domain = "notexample.com"
	})

	ctx := newTestContext()

	userSession := first.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, first.Save(ctx, &userSession))

	actual, err := second.Get(ctx)

	require.NoError(t, err)
	assert.True(t, actual.IsAnonymous())
}

func TestDefaultStrategy_GetShouldRejectSessionSealedForAnotherDomain(t *testing.T) {
	repository := newTestRepository()

	autheliaURL := &url.URL{Scheme: "https", Host: "auth.example.com"}

	first := newTestStrategyWithRepository(t, repository, func(config *schema.SessionCookie) {
		config.AutheliaURL = autheliaURL
	})

	second := newTestStrategyWithRepository(t, repository, func(config *schema.SessionCookie) {
		config.AutheliaURL = autheliaURL
		config.Domain = "notexample.com"
	})

	ctx := newTestContext()

	userSession := first.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, first.Save(ctx, &userSession))

	_, err := second.Get(ctx)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "error occurred decoding session")
}

func TestDefaultStrategy_GetShouldRejectSessionMovedToAnotherRecord(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))
	require.Len(t, repository.data, 2)

	var data []byte

	for _, value := range repository.data {
		data = value
	}

	codec := newTestCodec(t)
	id := newTestCookieID("a-cookie-value-which-was-never-issued")

	require.NoError(t, repository.Save(ctx, codec.Sign([]byte(testDomain)), codec.Sign(id), "a-public-id", testUsername, testExpiration, data))

	ctx.cookies[testNameSession] = encodeCookieID(id)

	_, err := strategy.Get(ctx)

	assert.EqualError(t, err, "error occurred decoding session: unable to decrypt session: cipher: message authentication failed")
}

func TestDefaultStrategy_GetShouldRejectSessionWhenTheBackendReportsAnotherSignature(t *testing.T) {
	strategy := newTestStrategyWithRepository(t, &mismatchedRepository{testRepository: newTestRepository()}, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	_, err := strategy.Get(ctx)

	assert.EqualError(t, err, "error occurred getting session: signature does not match the session identifier")
	assert.NotErrorIs(t, err, ErrRepositoryGet)
}

func TestDefaultStrategy_GetShouldReturnRepositoryErrorWhenTheBackendFails(t *testing.T) {
	strategy := newTestStrategyWithRepository(t, &failingRepository{testRepository: newTestRepository()}, nil)
	ctx := newTestContext()

	ctx.cookies[testNameSession] = newTestCookie("an-identifier-which-cannot-be-retrieved")

	_, err := strategy.Get(ctx)

	assert.ErrorIs(t, err, ErrRepositoryGet)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.EqualError(t, err, "error occurred getting session from backend: context deadline exceeded")
}

func TestRepositoryShouldReturnASignatureWhichOpensASessionFoundByPublicID(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	codec := newTestCodec(t)

	record, err := repository.GetByPublicID(ctx, codec.Sign([]byte(testDomain)), userSession.PublicID)

	require.NoError(t, err)
	require.NotNil(t, record)
	require.NotEmpty(t, record.GetSessionData())
	require.NotEmpty(t, record.GetSessionSignature())

	actual := &UserSession{}

	require.NoError(t, codec.Open(testDomain, record, actual))
	assert.Equal(t, testUsername, actual.Username)
}

func TestDefaultStrategy_RegenerateShouldResealSessionAgainstTheNewIdentifier(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))
	require.Len(t, repository.data, 2)

	var sealed []byte

	for _, value := range repository.data {
		sealed = value
	}

	require.NoError(t, strategy.Regenerate(ctx))
	require.Len(t, liveTestRecords(t, strategy, repository, repository.data), 2)

	var resealed []byte

	for _, value := range liveTestRecords(t, strategy, repository, repository.data) {
		resealed = value
	}

	assert.NotEqual(t, sealed, resealed)

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	assert.Equal(t, testUsername, actual.Username)
}

func TestDefaultStrategyDestroyByUsername(t *testing.T) {
	testCases := []struct {
		Name       string
		Repository func(base *testRepository, codec Codec) Repository
		Sessions   []string
		Exclude    func(pids []string) []string
		Expected   string
		Remaining  []string
	}{
		{
			Name:       "ShouldDeleteEverySessionOfTheUser",
			Repository: nil,
			Sessions:   []string{testUsername, testUsername, "fred"},
			Exclude:    nil,
			Expected:   "",
			Remaining:  []string{"fred"},
		},
		{
			Name:       "ShouldSucceedWhenTheUserHasNoSessions",
			Repository: nil,
			Sessions:   []string{"fred"},
			Exclude:    nil,
			Expected:   "",
			Remaining:  []string{"fred"},
		},
		{
			Name:       "ShouldKeepTheExcludedSessions",
			Repository: nil,
			Sessions:   []string{testUsername, testUsername, testUsername, "fred"},
			Exclude: func(pids []string) []string {
				return []string{pids[0], "", pids[2]}
			},
			Expected:  "",
			Remaining: []string{testUsername, testUsername, "fred"},
		},
		{
			Name:       "ShouldIgnoreUnknownExcludedSessions",
			Repository: nil,
			Sessions:   []string{testUsername, "fred"},
			Exclude: func(_ []string) []string {
				return []string{"unknown"}
			},
			Expected:  "",
			Remaining: []string{"fred"},
		},
		{
			Name: "ShouldReturnErrorWhenTheExcludedSessionLookupFails",
			Repository: func(base *testRepository, _ Codec) Repository {
				return &destroyFailingRepository{testRepository: base, publicID: true}
			},
			Sessions: []string{testUsername, testUsername},
			Exclude: func(pids []string) []string {
				return []string{pids[0]}
			},
			Expected:  "error occurred retrieving the excluded session from backend: public id lookup failed",
			Remaining: []string{testUsername, testUsername},
		},
		{
			Name: "ShouldReturnErrorWhenTheLookupFails",
			Repository: func(base *testRepository, _ Codec) Repository {
				return &destroyFailingRepository{testRepository: base, lookup: true}
			},
			Sessions:  []string{testUsername},
			Exclude:   nil,
			Expected:  "error occurred retrieving the sessions from backend: lookup failed",
			Remaining: []string{testUsername},
		},
		{
			Name: "ShouldAttemptEverySessionAndJoinTheDeleteFailures",
			Repository: func(base *testRepository, _ Codec) Repository {
				return &destroyFailingRepository{testRepository: base, delete: true}
			},
			Sessions:  []string{testUsername, testUsername},
			Exclude:   nil,
			Expected:  "error occurred deleting session from backend: delete failed\nerror occurred deleting session from backend: delete failed",
			Remaining: []string{testUsername, testUsername},
		},
		{
			Name: "ShouldDeleteSessionMovedDuringRevocation",
			Repository: func(base *testRepository, codec Codec) Repository {
				return &churningRepository{testRepository: base, codec: codec, move: 1}
			},
			Sessions:  []string{testUsername, testUsername, "fred"},
			Exclude:   nil,
			Expected:  "",
			Remaining: []string{"fred"},
		},
		{
			Name: "ShouldKeepExcludedSessionMovedDuringRevocation",
			Repository: func(base *testRepository, codec Codec) Repository {
				return &churningRepository{testRepository: base, codec: codec, move: 0}
			},
			Sessions: []string{testUsername, testUsername, testUsername, "fred"},
			Exclude: func(pids []string) []string {
				return []string{pids[0]}
			},
			Expected:  "",
			Remaining: []string{testUsername, "fred"},
		},
		{
			Name: "ShouldKeepExcludedSessionMovedBeforeItsPublicIDIsIndexed",
			Repository: func(base *testRepository, codec Codec) Repository {
				return &churningRepository{testRepository: base, codec: codec, move: 0, stale: true}
			},
			Sessions: []string{testUsername, testUsername, testUsername, "fred"},
			Exclude: func(pids []string) []string {
				return []string{pids[0]}
			},
			Expected:  "",
			Remaining: []string{testUsername, "fred"},
		},
		{
			Name: "ShouldNotDeleteSessionWhenTheExclusionCheckFails",
			Repository: func(base *testRepository, _ Codec) Repository {
				return &failingRepository{testRepository: base}
			},
			Sessions: []string{testUsername, testUsername},
			Exclude: func(pids []string) []string {
				return []string{pids[0]}
			},
			Expected:  "error occurred retrieving the session from backend: context deadline exceeded",
			Remaining: []string{testUsername, testUsername},
		},
		{
			Name: "ShouldReturnErrorWhenSessionsKeepAppearing",
			Repository: func(base *testRepository, codec Codec) Repository {
				return &churningRepository{testRepository: base, codec: codec, move: -1, fresh: true}
			},
			Sessions:  []string{testUsername, "fred"},
			Exclude:   nil,
			Expected:  "error occurred deleting sessions from backend: sessions of the user were still being created",
			Remaining: []string{"fred"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			base := newTestRepository()
			codec := newTestCodec(t)

			var repository Repository = base

			if tc.Repository != nil {
				repository = tc.Repository(base, codec)
			}

			strategy := newTestStrategyWithRepository(t, repository, nil)

			pids := make([]string, 0, len(tc.Sessions))

			for _, username := range tc.Sessions {
				userSession := strategy.New(username)

				require.NoError(t, strategy.Save(newTestContext(), &userSession))

				pids = append(pids, userSession.PublicID)
			}

			var exclude []string

			if tc.Exclude != nil {
				exclude = tc.Exclude(pids)
			}

			err := strategy.DestroyByUsername(context.Background(), testUsername, exclude...)

			if tc.Expected == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, tc.Expected)
			}

			remaining := make([]string, 0, len(tc.Remaining))

			for key, data := range base.data {
				_, id, _ := strings.Cut(key, ":")

				userSession := &UserSession{}

				require.NoError(t, codec.Open(testDomain, NewRecord(id, data), userSession))

				remaining = append(remaining, userSession.Username)
			}

			assert.ElementsMatch(t, tc.Remaining, remaining)
		})
	}
}

var (
	_ Repository = (*testRepository)(nil)
	_ Repository = (*mismatchedRepository)(nil)
	_ Context    = (*testContext)(nil)
)

type failingRepository struct {
	*testRepository
}

func (r *failingRepository) Get(_ context.Context, _, _ string) (record Record, err error) {
	return nil, context.DeadlineExceeded
}

type destroyFailingRepository struct {
	*testRepository

	lookup, delete, publicID bool
}

func (r *destroyFailingRepository) GetByPublicID(ctx context.Context, issuer, pid string) (record Record, err error) {
	if r.publicID {
		return nil, errors.New("public id lookup failed")
	}

	return r.testRepository.GetByPublicID(ctx, issuer, pid)
}

func (r *destroyFailingRepository) GetIDsByUsername(ctx context.Context, issuer, username string) (ids []string, err error) {
	if r.lookup {
		return nil, errors.New("lookup failed")
	}

	return r.testRepository.GetIDsByUsername(ctx, issuer, username)
}

func (r *destroyFailingRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	if r.delete {
		return errors.New("delete failed")
	}

	return r.testRepository.Delete(ctx, issuer, id, pid, username)
}

type churningRepository struct {
	*testRepository

	codec        Codec
	saved        []string
	move         int
	moved, stale bool
	fresh        bool
}

func (r *churningRepository) Save(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	if username != "" {
		r.saved = append(r.saved, id)
	}

	return r.testRepository.Save(ctx, issuer, id, pid, username, expiration, data)
}

func (r *churningRepository) GetIDsByUsername(ctx context.Context, issuer, username string) (ids []string, err error) {
	if r.fresh {
		if err = r.create(ctx, issuer, username); err != nil {
			return nil, err
		}
	}

	return slices.Clone(r.usernames[r.key(username, issuer)]), nil
}

func (r *churningRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	if username != "" && !r.moved && r.move >= 0 {
		r.moved = true

		if err = r.relocate(ctx, issuer, r.saved[r.move]); err != nil {
			return err
		}
	}

	if err = r.testRepository.Delete(ctx, issuer, id, pid, ""); err != nil {
		return err
	}

	if username != "" {
		key := r.key(username, issuer)

		r.usernames[key] = slices.DeleteFunc(r.usernames[key], func(value string) bool { return value == id })
	}

	return nil
}

func (r *churningRepository) relocate(ctx context.Context, issuer, oldID string) (err error) {
	userSession := UserSession{}

	if err = r.codec.Open(testDomain, NewRecord(oldID, r.data[r.key(oldID, issuer)]), &userSession); err != nil {
		return err
	}

	var (
		raw  []byte
		data []byte
	)

	if raw, err = r.codec.GenerateSessionID(); err != nil {
		return err
	}

	id := r.codec.Sign(raw)

	if data, err = r.codec.Seal(testDomain, id, userSession); err != nil {
		return err
	}

	if err = r.ChangeID(ctx, issuer, oldID, id, userSession.PublicID, userSession.Username, r.expirations[r.key(oldID, issuer)], data); err != nil {
		return err
	}

	if r.stale {
		r.publicIDs[r.key(userSession.PublicID, issuer)] = oldID
	}

	key := r.key(userSession.Username, issuer)

	r.usernames[key] = append(slices.DeleteFunc(r.usernames[key], func(value string) bool { return value == oldID }), id)

	return nil
}

func (r *churningRepository) create(ctx context.Context, issuer, username string) (err error) {
	var (
		raw  []byte
		pid  string
		data []byte
	)

	if raw, err = r.codec.GenerateSessionID(); err != nil {
		return err
	}

	if pid, err = r.codec.GeneratePublicID(); err != nil {
		return err
	}

	id := r.codec.Sign(raw)

	if data, err = r.codec.Seal(testDomain, id, UserSession{Username: username, PublicID: pid, CookieDomain: testDomain}); err != nil {
		return err
	}

	return r.testRepository.Save(ctx, issuer, id, pid, username, time.Hour, data)
}

type testContext struct {
	context.Context

	cookies    map[string]string
	jar        map[string]*http.Cookie
	set        int
	cleared    []*http.Cookie
	authz      bool
	firstParty bool
	remoteIP   net.IP
}

func (c *testContext) IsFirstPartyRequest() bool {
	return c.firstParty
}

func (c *testContext) RemoteIP() net.IP {
	return c.remoteIP
}

func (c *testContext) GetCookie(name string) string {
	return c.cookies[name]
}

func (c *testContext) IsAuthzEndpointRequest() bool {
	return c.authz
}

func (c *testContext) SetCookie(cookie *http.Cookie) {
	c.set++
	c.cookies[cookie.Name] = cookie.Value
	c.jar[cookie.Name] = cookie
}

func (c *testContext) ClearCookie(cookie *http.Cookie) {
	c.cleared = append(c.cleared, cookie)

	delete(c.cookies, cookie.Name)
	delete(c.jar, cookie.Name)
}

type testRepository struct {
	data        map[string][]byte
	publicIDs   map[string]string
	usernames   map[string][]string
	expirations map[string]time.Duration
	touches     int
}

func (r *testRepository) key(id, issuer string) string {
	return issuer + ":" + id
}

func (r *testRepository) Get(_ context.Context, issuer, id string) (record Record, err error) {
	key := r.key(id, issuer)

	data, ok := r.data[key]
	if !ok {
		return nil, nil
	}

	return NewRecordWithTTL(id, data, r.expirations[key]), nil
}

func (r *testRepository) Touch(_ context.Context, issuer, id, _, _ string, expiration time.Duration) (err error) {
	key := r.key(id, issuer)

	if _, ok := r.data[key]; !ok {
		return nil
	}

	r.touches++

	if expiration > r.expirations[key] {
		r.expirations[key] = expiration
	}

	return nil
}

func (r *testRepository) GetByPublicID(_ context.Context, issuer, pid string) (record Record, err error) {
	id, ok := r.publicIDs[r.key(pid, issuer)]
	if !ok {
		return nil, nil
	}

	data, ok := r.data[r.key(id, issuer)]
	if !ok {
		return nil, nil
	}

	return NewRecord(id, data), nil
}

func (r *testRepository) GetIDsByUsername(_ context.Context, issuer, username string) (ids []string, err error) {
	return r.usernames[r.key(username, issuer)], nil
}

func (r *testRepository) Save(_ context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	key := r.key(id, issuer)

	r.data[key] = data
	r.expirations[key] = expiration
	r.publicIDs[r.key(pid, issuer)] = id

	if username != "" {
		usernameKey := r.key(username, issuer)
		r.usernames[usernameKey] = append(r.usernames[usernameKey], id)
	}

	return nil
}

func (r *testRepository) SaveData(_ context.Context, issuer, id, _, _ string, expiration time.Duration, previous, data []byte) (err error) {
	key := r.key(id, issuer)

	if previous != nil {
		if current, ok := r.data[key]; !ok || !bytes.Equal(current, previous) {
			return ErrSessionSuperseded
		}
	}

	r.data[key] = data
	r.expirations[key] = expiration

	return nil
}

func (r *testRepository) Delete(_ context.Context, issuer, id, pid, username string) (err error) {
	delete(r.data, r.key(id, issuer))
	delete(r.expirations, r.key(id, issuer))
	delete(r.publicIDs, r.key(pid, issuer))
	delete(r.usernames, r.key(username, issuer))

	return nil
}

func (r *testRepository) ChangeID(_ context.Context, issuer, oldID, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	oldKey, key := r.key(oldID, issuer), r.key(id, issuer)

	if _, ok := r.data[oldKey]; !ok {
		return ErrSessionSuperseded
	}

	r.data[key] = data
	r.expirations[key] = expiration

	delete(r.data, oldKey)
	delete(r.expirations, oldKey)

	r.publicIDs[r.key(pid, issuer)] = id

	return nil
}

func (r *testRepository) GarbageCollection(_ context.Context) (err error) {
	return nil
}

func (r *testRepository) StartupCheck() (err error) {
	return nil
}

func (r *testRepository) GarbageCollectionFrequency(_ context.Context) (frequency time.Duration) {
	return 0
}

type mismatchedRepository struct {
	*testRepository
}

func (r *mismatchedRepository) Get(ctx context.Context, issuer, id string) (record Record, err error) {
	if record, err = r.testRepository.Get(ctx, issuer, id); err != nil || record == nil {
		return record, err
	}

	return NewRecord("a-signature-which-was-not-requested", record.GetSessionData()), nil
}

func newTestStrategy(t *testing.T, modify func(config *schema.SessionCookie)) Strategy {
	t.Helper()

	return newTestStrategyWithRepository(t, newTestRepository(), modify)
}

func newTestStrategyWithRepository(t *testing.T, repository Repository, modify func(config *schema.SessionCookie)) Strategy {
	t.Helper()

	config := schema.SessionCookie{
		SessionCookieCommon: schema.SessionCookieCommon{
			Name:       testName,
			SameSite:   "lax",
			Expiration: testExpiration,
			RememberMe: testRememberMe,

			AnonymousExpiration: testAnonymousExpiration,
		},
		Domain: testDomain,
	}

	if modify != nil {
		modify(&config)
	}

	return NewStrategy(config, clock.New(), newTestCodec(t), repository)
}

func newTestCodec(t *testing.T) Codec {
	t.Helper()

	codec, err := NewCodec(testSecret, newTestHMACKeys(), random.NewMathematical())
	require.NoError(t, err)

	return codec
}

// newTestAnonymousSessionWithState returns an anonymous session which carries state, and therefore requires persistence.
func newTestAnonymousSessionWithState(strategy Strategy) UserSession {
	userSession := strategy.NewDefault()

	username := testUsername

	userSession.PasswordResetUsername = &username

	return userSession
}

func newTestHMACKeys() HMACKeys {
	return HMACKeys{
		Session:      []byte(testHMACKey),
		SessionAuthz: []byte(testHMACKeyAuthz),
		SessionCSRF:  []byte(testHMACKeyCSRF),
	}
}

func newTestCookieID(label string) []byte {
	id := sha256.Sum256([]byte(label))

	return id[:]
}

func newTestCookie(label string) string {
	return encodeCookieID(newTestCookieID(label))
}

func newTestContext() *testContext {
	return &testContext{Context: context.Background(), cookies: map[string]string{}, jar: map[string]*http.Cookie{}, remoteIP: testRemoteIP}
}

func newTestRepository() *testRepository {
	return &testRepository{
		data:        map[string][]byte{},
		publicIDs:   map[string]string{},
		usernames:   map[string][]string{},
		expirations: map[string]time.Duration{},
	}
}

type observingRepository struct {
	*testRepository

	reads, changes, deletes, saves int
}

func (r *observingRepository) Save(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	r.saves++

	return r.testRepository.Save(ctx, issuer, id, pid, username, expiration, data)
}

func (r *observingRepository) SaveData(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, previous, data []byte) (err error) {
	r.saves++

	return r.testRepository.SaveData(ctx, issuer, id, pid, username, expiration, previous, data)
}

func (r *observingRepository) Get(ctx context.Context, issuer, id string) (record Record, err error) {
	r.reads++

	return r.testRepository.Get(ctx, issuer, id)
}

func (r *observingRepository) ChangeID(ctx context.Context, issuer, oldID, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	r.changes++

	return r.testRepository.ChangeID(ctx, issuer, oldID, id, pid, username, expiration, data)
}

func (r *observingRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	r.deletes++

	return r.testRepository.Delete(ctx, issuer, id, pid, username)
}

func assertNewSessionCookie(t *testing.T, ctx *testContext, presented string, existing []byte) {
	t.Helper()

	cookie := ctx.cookies[testNameSession]

	assert.NotEqual(t, presented, cookie)
	assert.NotEqual(t, encodeCookieID(existing), cookie)

	id, err := base64.RawURLEncoding.DecodeString(cookie)

	require.NoError(t, err)
	assert.Len(t, id, sessionIDLength)
}

func TestNewDomain(t *testing.T) {
	testCases := []struct {
		name     string
		value    string
		sameSite http.SameSite
		expected string
	}{
		{"ShouldPrefixHostnameWithLax", "example.com", http.SameSiteLaxMode, ".example.com"},
		{"ShouldNotPrefixHostnameWithStrict", "example.com", http.SameSiteStrictMode, "example.com"},
		{"ShouldNotPrefixPrefixedHostname", ".example.com", http.SameSiteLaxMode, ".example.com"},
		{"ShouldNotPrefixIPv4", "192.168.1.10", http.SameSiteLaxMode, "192.168.1.10"},
		{"ShouldNotPrefixIPv4WithNone", "192.168.1.10", http.SameSiteNoneMode, "192.168.1.10"},
		{"ShouldNotPrefixIPv6", "2001:db8::1", http.SameSiteLaxMode, "2001:db8::1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, newDomain(tc.value, tc.sameSite))
		})
	}
}

func TestDefaultStrategy_GetCookieExpires(t *testing.T) {
	now := time.Unix(1700000000, 0)

	testCases := []struct {
		name       string
		expiration time.Duration
		rememberMe time.Duration
		disabled   bool
		expected   time.Time
	}{
		{"ShouldUseTheMinimumLifetime", time.Hour, time.Hour * 24, false, now.Add(sessionCookieLifetimeMinimum)},
		{"ShouldUseTheMinimumLifetimeWhenRememberMeIsDisabled", time.Hour, time.Hour * 24 * 90, true, now.Add(sessionCookieLifetimeMinimum)},
		{"ShouldUseALongerRememberMe", time.Hour, time.Hour * 24 * 90, false, now.Add(time.Hour * 24 * 90)},
		{"ShouldUseALongerExpiration", time.Hour * 24 * 60, time.Hour * 24, false, now.Add(time.Hour * 24 * 60)},
		{"ShouldIssueABrowserSessionCookieForAnUnlimitedExpiration", 0, time.Hour * 24 * 90, false, expireUnlimited},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := schema.SessionCookie{
				SessionCookieCommon: schema.SessionCookieCommon{
					Name:              testName,
					Expiration:        tc.expiration,
					RememberMe:        tc.rememberMe,
					DisableRememberMe: tc.disabled,
				},
				Domain: testDomain,
			}

			strategy, ok := NewStrategy(config, clock.NewFixed(now), newTestCodec(t), newTestRepository()).(*DefaultStrategy)

			require.True(t, ok)

			assert.Equal(t, tc.expected, strategy.getCookieExpires(tc.expiration))
		})
	}
}

func liveTestRecords[V any](t *testing.T, _ Strategy, repository *testRepository, records map[string]V) map[string]V {
	t.Helper()

	live := make(map[string]V, len(records))

	for key, value := range records {
		if string(repository.data[key]) == authzIndexMoved {
			continue
		}

		live[key] = value
	}

	return live
}
