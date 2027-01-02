// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/authelia/authelia/v4/internal/clock"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

func TestDefaultStrategy_GetConfigShouldReturnTheSessionCookieConfiguration(t *testing.T) {
	strategy := newTestStrategy(t, nil)

	config := strategy.GetConfig()

	assert.Equal(t, testDomain, config.Domain)
	assert.Equal(t, testName, config.Name)
	assert.Equal(t, testExpiration, config.Expiration)
}

func TestDefaultStrategy_SaveShouldRejectNilSession(t *testing.T) {
	strategy := newTestStrategy(t, nil)

	assert.EqualError(t, strategy.Save(newTestContext(), nil), "error occurred saving session: it is nil")
}

func TestDefaultStrategy_SaveShouldReturnErrors(t *testing.T) {
	testCases := []struct {
		name     string
		codec    func(codec *failingCodec)
		repo     func(repository *erroringRepository)
		expected string
	}{
		{
			"ShouldReturnErrorGeneratingSessionID",
			func(codec *failingCodec) { codec.errSessionID = errTestFailure },
			nil,
			"error occurred generating session ID: bad stuff",
		},
		{
			"ShouldReturnErrorGeneratingPublicID",
			func(codec *failingCodec) { codec.errPublicID = errTestFailure },
			nil,
			"error occurred generating session public ID: bad stuff",
		},
		{
			"ShouldReturnErrorSealingSession",
			func(codec *failingCodec) { codec.errSeal = errTestFailure },
			nil,
			"error occurred encoding session: bad stuff",
		},
		{
			"ShouldReturnErrorSavingSessionToRepository",
			nil,
			func(repository *erroringRepository) { repository.errSave = errTestFailure },
			"error occurred saving session authz index: bad stuff",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			codec := &failingCodec{Codec: newTestCodec(t)}
			repository := &erroringRepository{testRepository: newTestRepository()}

			if tc.codec != nil {
				tc.codec(codec)
			}

			if tc.repo != nil {
				tc.repo(repository)
			}

			strategy := newTestStrategyWithCodec(t, codec, repository)
			ctx := newTestContext()

			userSession := strategy.NewDefault()
			userSession.Username = testUsername
			userSession.SetOneFactorPassword(time.Now(), false)

			assert.EqualError(t, strategy.Save(ctx, &userSession), tc.expected)
			assert.NotContains(t, ctx.cookies, testNameSession)
		})
	}
}

func TestDefaultStrategy_SaveShouldNotPersistTheSessionWhenTheAuthzIndexCannotBeSaved(t *testing.T) {
	repository := &erroringRepository{testRepository: newTestRepository(), errSave: errTestFailure, errSaveAt: 1}
	strategy := newTestStrategyWithCodec(t, newTestCodec(t), repository)
	ctx := newTestContext()

	userSession := strategy.New(testUsername)

	userSession.SetOneFactorPassword(time.Now(), false)

	err := strategy.Save(ctx, &userSession)

	assert.ErrorIs(t, err, errTestFailure)
	assert.ErrorContains(t, err, "error occurred saving session authz index")
	assert.Empty(t, ctx.cookies)
	assert.Empty(t, repository.data)
}

func TestDefaultStrategy_RegenerateShouldIssueTheSessionCookieWhenTheAuthzIndexCannotBeSaved(t *testing.T) {
	repository := &erroringRepository{testRepository: newTestRepository()}
	strategy := newTestStrategyWithCodec(t, newTestCodec(t), repository)
	ctx := newTestContext()

	userSession := strategy.New(testUsername)

	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	original, authz := ctx.cookies[testNameSession], ctx.cookies[testNameAuthz]

	repository.errSave = errTestFailure
	repository.errSaveAt = repository.saves + 2

	require.NoError(t, strategy.Regenerate(ctx))

	assert.NotEqual(t, original, ctx.cookies[testNameSession])
	assert.Equal(t, authz, ctx.cookies[testNameAuthz])

	actual, err := strategy.Get(ctx)

	require.NoError(t, err)
	assert.Equal(t, testUsername, actual.Username)
	assert.NotEqual(t, authz, ctx.cookies[testNameAuthz])

	resolved, err := strategy.Authz().Get(newTestAuthzContext(ctx))

	require.NoError(t, err)
	assert.Equal(t, testUsername, resolved.Username)
}

func TestDefaultStrategy_RegenerateShouldReturnErrorWhenTheSessionCannotBeRetrieved(t *testing.T) {
	strategy := newTestStrategyWithRepository(t, &failingRepository{testRepository: newTestRepository()}, nil)
	ctx := newTestContext()

	cookie := newTestCookie("an-identifier-which-cannot-be-retrieved")

	ctx.cookies[testNameSession] = cookie

	err := strategy.Regenerate(ctx)

	assert.ErrorIs(t, err, ErrRepositoryGet)
	assert.Equal(t, cookie, ctx.cookies[testNameSession])
}

func TestDefaultStrategy_RegenerateShouldReturnErrors(t *testing.T) {
	testCases := []struct {
		name     string
		persist  bool
		codec    func(codec *failingCodec)
		repo     func(repository *erroringRepository)
		expected string
	}{
		{
			"ShouldReturnErrorGeneratingSessionID",
			false,
			func(codec *failingCodec) { codec.errSessionID = errTestFailure },
			nil,
			"error occurred generating session ID: bad stuff",
		},
		{
			"ShouldReturnErrorSealingSession",
			true,
			func(codec *failingCodec) { codec.errSeal = errTestFailure },
			nil,
			"error occurred encoding session: bad stuff",
		},
		{
			"ShouldReturnErrorChangingSessionID",
			true,
			nil,
			func(repository *erroringRepository) { repository.errChangeID = errTestFailure },
			"error occurred changing session ID: bad stuff",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			codec := &failingCodec{Codec: newTestCodec(t)}
			repository := &erroringRepository{testRepository: newTestRepository()}

			strategy := newTestStrategyWithCodec(t, codec, repository)
			ctx := newTestContext()

			if tc.persist {
				userSession := strategy.NewDefault()
				userSession.Username = testUsername
				userSession.SetOneFactorPassword(time.Now(), false)

				require.NoError(t, strategy.Save(ctx, &userSession))
			}

			original := ctx.cookies[testNameSession]

			if tc.codec != nil {
				tc.codec(codec)
			}

			if tc.repo != nil {
				tc.repo(repository)
			}

			assert.EqualError(t, strategy.Regenerate(ctx), tc.expected)
			assert.Equal(t, original, ctx.cookies[testNameSession])
		})
	}
}

func TestDefaultStrategy_DestroyShouldReturnErrorWhenTheRepositoryFailsToDelete(t *testing.T) {
	repository := &erroringRepository{testRepository: newTestRepository()}
	strategy := newTestStrategyWithRepository(t, repository, nil)
	ctx := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername
	userSession.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &userSession))

	repository.errDelete = errTestFailure

	assert.EqualError(t, strategy.Destroy(ctx), "error occurred deleting session from backend: bad stuff")

	assert.Contains(t, ctx.cookies, testNameSession)
	assert.Nil(t, ctx.cleared)

	repository.errDelete = nil

	require.NoError(t, strategy.Destroy(ctx))

	assert.NotContains(t, ctx.cookies, testNameSession)
	assert.NotNil(t, ctx.cleared)
	assert.Empty(t, repository.data)
}

func TestDefaultStrategy_SaveShouldNotSetCookieOrCacheWhenTheSessionIsSuperseded(t *testing.T) {
	repository := &erroringRepository{testRepository: newTestRepository()}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.New(testUsername)

	require.NoError(t, strategy.Save(previous, &userSession))

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	loaded, err := strategy.Get(ctx)
	require.NoError(t, err)

	repository.errSave = ErrSessionSuperseded

	loaded.LastActivity = 1234

	assert.ErrorIs(t, strategy.Save(ctx, loaded), ErrSessionSuperseded)

	assert.Equal(t, 0, ctx.set)
	assert.Equal(t, previous.cookies[testNameSession], ctx.cookies[testNameSession])

	cached, ok := ctx.CachedSession(testDomain)
	require.True(t, ok)
	assert.Zero(t, cached.LastActivity)
}

func TestDefaultStrategy_GetShouldRejectSessionRecordingAnotherCookieDomain(t *testing.T) {
	codec := newTestCodec(t)
	repository := newTestRepository()
	strategy := newTestStrategyWithCodec(t, codec, repository)
	ctx := newTestContext()

	id := newTestCookieID("an-identifier-for-a-session-of-another-domain")

	sid := codec.Sign(id)

	userSession := NewUserSession(testUsername)
	userSession.CookieDomain = "another.example.com"

	data, err := codec.Seal(testDomain, sid, userSession)
	require.NoError(t, err)

	require.NoError(t, repository.Save(ctx, codec.Sign([]byte(testDomain)), sid, "a-public-id", testUsername, testExpiration, data))

	ctx.cookies[testNameSession] = encodeCookieID(id)

	actual, err := strategy.Get(ctx)

	assert.Nil(t, actual)
	assert.EqualError(t, err, "error occurred getting session: domain does not match cookie domain")
}

func TestNewSameSite(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected http.SameSite
	}{
		{"ShouldParseStrict", "strict", http.SameSiteStrictMode},
		{"ShouldParseLaxCaseInsensitive", "LAX", http.SameSiteLaxMode},
		{"ShouldParseNone", "none", http.SameSiteNoneMode},
		{"ShouldDefaultWhenEmpty", "", http.SameSiteDefaultMode},
		{"ShouldDefaultWhenUnknown", "bogus", http.SameSiteDefaultMode},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, newSameSite(tc.have))
		})
	}
}

var (
	_ Codec      = (*failingCodec)(nil)
	_ Repository = (*erroringRepository)(nil)
)

func TestDefaultStrategy_SaveShouldIssueNewIdentifierWhenNewAnonymousSessionIsSuperseded(t *testing.T) {
	repository := &tombstoneRepository{testRepository: newTestRepository()}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = encodeCookieID(make([]byte, sessionIDLength))

	dead := ctx.cookies[testNameSession]

	repository.tombstoned = func(id string) bool {
		return id == strategy.(*DefaultStrategy).codec.Sign(make([]byte, sessionIDLength))
	}

	loaded, err := strategy.Get(ctx)
	require.NoError(t, err)

	loaded.TOTP = &TOTP{}

	require.NoError(t, strategy.Save(ctx, loaded))

	assert.Equal(t, 2, ctx.set)
	assert.NotEqual(t, dead, ctx.cookies[testNameSession])

	next := newTestContext()
	next.cookies[testNameSession] = ctx.cookies[testNameSession]

	reloaded, err := strategy.Get(next)
	require.NoError(t, err)
	assert.NotNil(t, reloaded.TOTP)
	assert.Equal(t, loaded.PublicID, reloaded.PublicID)
}

func TestDefaultStrategy_SaveShouldKeepTheAuthzCookieWhenAStaleRequestIsGivenANewIdentifier(t *testing.T) {
	var moved string

	repository := &tombstoneRepository{testRepository: newTestRepository(), tombstoned: func(id string) bool { return id == moved }}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	ctx := newTestContext()

	authenticated := strategy.New(testUsername)
	authenticated.SetOneFactorPassword(time.Now(), false)

	require.NoError(t, strategy.Save(ctx, &authenticated))
	require.NotEmpty(t, ctx.cookies[testNameAuthz])

	stale := newTestContext()
	stale.cookies[testNameSession] = ctx.cookies[testNameSession]
	stale.cookies[testNameAuthz] = ctx.cookies[testNameAuthz]

	moved = strategy.(*DefaultStrategy).codec.Sign(strategy.(*DefaultStrategy).getCookieID(stale, testNameSession))

	require.NoError(t, strategy.Regenerate(ctx))

	loaded, err := strategy.Get(stale)
	require.NoError(t, err)
	require.True(t, loaded.IsAnonymous())
	require.Empty(t, stale.cleared)

	loaded.TOTP = &TOTP{}

	require.NoError(t, strategy.Save(stale, loaded))

	assert.NotEqual(t, ctx.cookies[testNameSession], stale.cookies[testNameSession])

	for _, cookie := range stale.cleared {
		assert.NotEqual(t, testNameAuthz, cookie.Name)
	}
}

func TestDefaultStrategy_SaveShouldErrorWhenNewAnonymousSessionIsSupersededTwice(t *testing.T) {
	repository := &tombstoneRepository{testRepository: newTestRepository(), tombstoned: func(string) bool { return true }}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = encodeCookieID(make([]byte, sessionIDLength))

	loaded, err := strategy.Get(ctx)
	require.NoError(t, err)

	loaded.TOTP = &TOTP{}

	assert.ErrorIs(t, strategy.Save(ctx, loaded), ErrSessionSuperseded)
	assert.Equal(t, 0, ctx.set)
}

func TestDefaultStrategy_SaveShouldDiscardStaleAnonymousSessionLoadedFromRecord(t *testing.T) {
	repository := &erroringRepository{testRepository: newTestRepository()}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.NewDefault()
	userSession.TOTP = &TOTP{}

	require.NoError(t, strategy.Save(previous, &userSession))

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	loaded, err := strategy.Get(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, loaded.PublicID)

	repository.errSave = ErrSessionSuperseded

	assert.ErrorIs(t, strategy.Save(ctx, loaded), ErrSessionSuperseded)

	assert.Equal(t, 0, ctx.set)
	assert.Equal(t, previous.cookies[testNameSession], ctx.cookies[testNameSession])
}

func TestDefaultStrategy_RegenerateShouldReplaceUnreadableSession(t *testing.T) {
	repository := &deleteRecordingRepository{erroringRepository: erroringRepository{testRepository: newTestRepository()}}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.New(testUsername)

	require.NoError(t, strategy.Save(previous, &userSession))

	for key := range repository.data {
		repository.data[key] = []byte("unreadable")
	}

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	_, err := strategy.Get(ctx)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrRepositoryGet)

	require.NoError(t, strategy.Regenerate(ctx))

	assert.Equal(t, 2, repository.deleted)
	assert.Equal(t, 1, ctx.set)
	assert.NotEqual(t, previous.cookies[testNameSession], ctx.cookies[testNameSession])

	current, err := strategy.Get(ctx)
	require.NoError(t, err)
	assert.Empty(t, current.Username)
}

func TestDefaultStrategy_RegenerateShouldErrorWhenUnreadableSessionCannotBeDeleted(t *testing.T) {
	repository := &deleteRecordingRepository{erroringRepository: erroringRepository{testRepository: newTestRepository()}}
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.New(testUsername)

	require.NoError(t, strategy.Save(previous, &userSession))

	for key := range repository.data {
		repository.data[key] = []byte("unreadable")
	}

	repository.errDelete = errTestFailure

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	assert.ErrorIs(t, strategy.Regenerate(ctx), errTestFailure)
	assert.Equal(t, 0, ctx.set)
	assert.Equal(t, previous.cookies[testNameSession], ctx.cookies[testNameSession])
}

func TestDefaultStrategy_RegenerateShouldErrorWhenRepositoryIsUnavailable(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, &failingRepository{testRepository: repository}, nil)

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = encodeCookieID(make([]byte, sessionIDLength))

	cookie := ctx.cookies[testNameSession]

	assert.ErrorIs(t, strategy.Regenerate(ctx), ErrRepositoryGet)
	assert.Equal(t, 0, ctx.set)
	assert.Equal(t, cookie, ctx.cookies[testNameSession])
}

type deleteRecordingRepository struct {
	erroringRepository

	deleted int
}

func (r *deleteRecordingRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	r.deleted++

	return r.erroringRepository.Delete(ctx, issuer, id, pid, username)
}

type tombstoneRepository struct {
	*testRepository

	tombstoned func(id string) bool
}

func (r *tombstoneRepository) Save(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	if r.tombstoned(id) {
		return ErrSessionSuperseded
	}

	return r.testRepository.Save(ctx, issuer, id, pid, username, expiration, data)
}

type failingCodec struct {
	Codec

	errSessionID error
	errPublicID  error
	errSeal      error
}

func (c *failingCodec) GenerateSessionID() (id []byte, err error) {
	if c.errSessionID != nil {
		return nil, c.errSessionID
	}

	return c.Codec.GenerateSessionID()
}

func (c *failingCodec) GeneratePublicID() (id string, err error) {
	if c.errPublicID != nil {
		return "", c.errPublicID
	}

	return c.Codec.GeneratePublicID()
}

func (c *failingCodec) Seal(domain, id string, session UserSession) (data []byte, err error) {
	if c.errSeal != nil {
		return nil, c.errSeal
	}

	return c.Codec.Seal(domain, id, session)
}

type erroringRepository struct {
	*testRepository

	errSave     error
	errSaveAt   int
	errChangeID error
	errDelete   error

	saves int
}

func (r *erroringRepository) Save(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	r.saves++

	if r.errSave != nil && (r.errSaveAt == 0 || r.errSaveAt == r.saves) {
		return r.errSave
	}

	return r.testRepository.Save(ctx, issuer, id, pid, username, expiration, data)
}

func (r *erroringRepository) ChangeID(ctx context.Context, issuer, oldID, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	if r.errChangeID != nil {
		return r.errChangeID
	}

	return r.testRepository.ChangeID(ctx, issuer, oldID, id, pid, username, expiration, data)
}

func (r *erroringRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	if r.errDelete != nil {
		return r.errDelete
	}

	return r.testRepository.Delete(ctx, issuer, id, pid, username)
}

func newTestStrategyWithCodec(t *testing.T, codec Codec, repository Repository) Strategy {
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

	return NewStrategy(config, clock.New(), codec, repository)
}

func TestDefaultStrategy_SaveShouldDeleteTheAuthzIndexWhenANewSessionCannotBeSaved(t *testing.T) {
	repository := &erroringRepository{testRepository: newTestRepository(), errSave: errTestFailure, errSaveAt: 2}
	strategy := newTestStrategyWithCodec(t, newTestCodec(t), repository)
	ctx := newTestContext()

	userSession := strategy.New(testUsername)

	userSession.SetOneFactorPassword(time.Now(), false)

	err := strategy.Save(ctx, &userSession)

	assert.ErrorIs(t, err, errTestFailure)
	assert.ErrorContains(t, err, "error occurred saving session to registry")
	assert.Equal(t, 2, repository.saves)
	assert.Empty(t, ctx.cookies)
	assert.Empty(t, repository.data)
}

func TestDefaultStrategy_SaveShouldHandleTheAuthzIndexWhenAnExistingSessionCannotBeSaved(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		retained bool
	}{
		{"ShouldDeleteWhenSuperseded", ErrSessionSuperseded, false},
		{"ShouldRetainOnFailure", errTestFailure, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repository := &erroringRepository{testRepository: newTestRepository()}
			strategy := newTestStrategyWithRepository(t, repository, nil)
			saved := newTestAuthenticatedContext(t, strategy)
			pointer := testPointerKey(t, strategy, saved)

			require.Contains(t, repository.data, pointer)

			ctx := newTestContext()

			ctx.cookies[testNameSession] = saved.cookies[testNameSession]
			ctx.cookies[testNameAuthz] = saved.cookies[testNameAuthz]

			userSession, err := strategy.Get(ctx)
			require.NoError(t, err)

			repository.errSave = tc.err
			repository.errSaveAt = repository.saves + 2

			userSession.SetTwoFactorTOTP(time.Now())

			_ = strategy.Save(ctx, userSession)

			assert.Equal(t, repository.errSaveAt, repository.saves)

			if tc.retained {
				assert.Contains(t, repository.data, pointer)
			} else {
				assert.NotContains(t, repository.data, pointer)
			}
		})
	}
}

func TestDefaultStrategy_RegenerateShouldNotRecreateASessionDestroyedAfterItWasRead(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)

	previous := newTestContext()

	userSession := strategy.NewDefault()
	userSession.Username = testUsername

	require.NoError(t, strategy.Save(previous, &userSession))

	ctx := newTestCachingContext()
	ctx.cookies[testNameSession] = previous.cookies[testNameSession]

	loaded, err := strategy.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, testUsername, loaded.Username)

	other := newTestContext()
	other.cookies[testNameSession] = previous.cookies[testNameSession]

	require.NoError(t, strategy.Destroy(other))

	assert.ErrorIs(t, strategy.Regenerate(ctx), ErrSessionSuperseded)
	assert.Empty(t, repository.data)
	assert.Equal(t, previous.cookies[testNameSession], ctx.cookies[testNameSession])
}

// scriptedRepository delegates to the wrapped Repository, failing the operations which have a configured error. Gets
// fail from the getFrom call onward, and SaveData fails only on the saveFrom call, when they are set.
type scriptedRepository struct {
	Repository

	getErr   error
	getFrom  int
	gets     int
	missing  string
	corrupt  string
	saveErr  error
	saveFrom int
	saves    int

	touchErr error
	touches  int

	deleteErr    error
	deleteIssuer string
}

func (r *scriptedRepository) Get(ctx context.Context, issuer, id string) (record Record, err error) {
	r.gets++

	if r.getErr != nil && (r.getFrom == 0 || r.gets >= r.getFrom) {
		return nil, r.getErr
	}

	if id == r.missing {
		return nil, nil
	}

	if id == r.corrupt {
		return NewRecord(id, []byte("not-sealed")), nil
	}

	return r.Repository.Get(ctx, issuer, id)
}

func (r *scriptedRepository) SaveData(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, previous, data []byte) (err error) {
	r.saves++

	if r.saveErr != nil && (r.saveFrom == 0 || r.saves == r.saveFrom) {
		return r.saveErr
	}

	return r.Repository.SaveData(ctx, issuer, id, pid, username, expiration, previous, data)
}

func (r *scriptedRepository) Touch(ctx context.Context, issuer, id, pid, username string, expiration time.Duration) (err error) {
	r.touches++

	if r.touchErr != nil {
		return r.touchErr
	}

	return r.Repository.Touch(ctx, issuer, id, pid, username, expiration)
}

func (r *scriptedRepository) Delete(ctx context.Context, issuer, id, pid, username string) (err error) {
	if r.deleteErr != nil && issuer == r.deleteIssuer {
		return r.deleteErr
	}

	return r.Repository.Delete(ctx, issuer, id, pid, username)
}

// csrfFailingCodec is a Codec which fails to generate a CSRF secret.
type csrfFailingCodec struct {
	Codec

	err error
}

func (c *csrfFailingCodec) GenerateCSRFSecret() (secret []byte, err error) {
	return nil, c.err
}

func TestDefaultStrategy_SaveShouldReturnSessionIDGenerationFailure(t *testing.T) {
	strategy := newTestStrategyWithRepository(t, newTestRepository(), nil)
	p := strategy.(*DefaultStrategy)
	p.codec = &failingCodec{Codec: p.codec, errSessionID: errTestFailure}

	userSession := strategy.New(testUsername)

	err := strategy.Save(newTestContext(), &userSession)
	assert.ErrorIs(t, err, errTestFailure)
	assert.ErrorContains(t, err, "error occurred generating session ID")
}

func TestDefaultStrategy_RegenerateShouldReturnCSRFSecretFailure(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	saved := newTestSavedContext(t, strategy, testUsername)

	p := strategy.(*DefaultStrategy)
	p.codec = &csrfFailingCodec{Codec: p.codec, err: errTestFailure}

	ctx := newTestContext()
	ctx.cookies[testNameSession] = saved.cookies[testNameSession]

	assert.ErrorIs(t, strategy.Regenerate(ctx), errTestFailure)
}

func TestDefaultStrategy_DestroyByUsernameShouldReturnAuthzIndexDeleteFailure(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	newTestSavedContext(t, strategy, testUsername)

	p := strategy.(*DefaultStrategy)
	p.repository = &scriptedRepository{Repository: repository, deleteIssuer: p.authzIssuer, deleteErr: errTestFailure}

	err := strategy.DestroyByUsername(t.Context(), testUsername)
	assert.ErrorIs(t, err, errTestFailure)
	assert.ErrorContains(t, err, "error occurred deleting session authz index from backend")
}

func TestDefaultStrategy_DestroyByUsernameShouldDestroyWhenExcludedSessionCannotBeResolved(t *testing.T) {
	testCases := []struct {
		name    string
		corrupt bool
	}{
		{"ShouldDestroyWhenSessionIsMissing", false},
		{"ShouldDestroyWhenSessionCannotBeOpened", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			repository := newTestRepository()
			strategy := newTestStrategyWithRepository(t, repository, nil)
			saved := newTestSavedContext(t, strategy, testUsername)
			sid := getTestSessionSignature(t, strategy, saved)

			p := strategy.(*DefaultStrategy)
			scripted := &scriptedRepository{Repository: repository}

			if tc.corrupt {
				scripted.corrupt = sid
			} else {
				scripted.missing = sid
			}

			p.repository = scripted

			require.NoError(t, strategy.DestroyByUsername(t.Context(), testUsername, "another-public-id"))

			record, err := repository.Get(t.Context(), p.issuer, sid)
			require.NoError(t, err)
			assert.Nil(t, record)
		})
	}
}

func TestDefaultAuthzStrategy_SaveActivityShouldReturnFailures(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	saved := newTestSavedContext(t, strategy, testUsername)
	p := strategy.(*DefaultStrategy)

	ctx := newTestAuthzContext(saved)

	userSession, err := strategy.Authz().Get(ctx)
	require.NoError(t, err)

	t.Run("ShouldRejectNilSession", func(t *testing.T) {
		assert.ErrorContains(t, strategy.Authz().SaveActivity(ctx, nil), "it is nil")
	})

	t.Run("ShouldReturnResolveFailure", func(t *testing.T) {
		original := p.repository
		p.repository = &scriptedRepository{Repository: repository, getErr: errTestFailure}

		defer func() { p.repository = original }()

		assert.Error(t, strategy.Authz().SaveActivity(ctx, userSession))
	})

	t.Run("ShouldReturnSealFailure", func(t *testing.T) {
		original := p.codec
		p.codec = &failingCodec{Codec: original, errSeal: errTestFailure}

		defer func() { p.codec = original }()

		assert.ErrorContains(t, strategy.Authz().SaveActivity(ctx, userSession), "error occurred encoding session")
	})

	t.Run("ShouldReturnAuthzIndexSaveFailure", func(t *testing.T) {
		original := p.repository
		p.repository = &scriptedRepository{Repository: repository, saveErr: errTestFailure, saveFrom: 2}

		defer func() { p.repository = original }()

		assert.ErrorIs(t, strategy.Authz().SaveActivity(ctx, userSession), errTestFailure)
	})
}

func TestDefaultStrategy_ClearStaleAuthzCookieShouldIgnoreRepositoryFailure(t *testing.T) {
	repository := newTestRepository()
	strategy := newTestStrategyWithRepository(t, repository, nil)
	saved := newTestSavedContext(t, strategy, testUsername)

	p := strategy.(*DefaultStrategy)
	p.repository = &scriptedRepository{Repository: repository, getErr: errTestFailure}

	ctx := newTestContext()
	ctx.cookies[testNameAuthz] = saved.cookies[testNameAuthz]

	p.clearStaleAuthzCookie(ctx, "another-session")

	assert.Contains(t, ctx.cookies, testNameAuthz)
	assert.Empty(t, ctx.cleared)
}

func TestDefaultStrategy_HealAuthzShouldNotIssueCookieForExpiredSession(t *testing.T) {
	strategy := newTestStrategy(t, nil).(*DefaultStrategy)

	ctx := newTestContext()
	session := UserSession{Username: testUsername, Expires: strategy.clock.Now().Add(-time.Hour).Unix()}

	strategy.healAuthz(ctx, "session-identifier", &session)

	assert.Zero(t, ctx.set)
}

func TestGetAuthzIndexPublicIDShouldTruncateLongIndex(t *testing.T) {
	long := strings.Repeat("a", authzIndexPublicIDLength+8)

	assert.Equal(t, long[:authzIndexPublicIDLength], getAuthzIndexPublicID(long))
	assert.Equal(t, "short", getAuthzIndexPublicID("short"))
}
