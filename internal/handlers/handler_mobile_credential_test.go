// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package handlers_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/authentication"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/logging"
	"github.com/authelia/authelia/v4/internal/middlewares"
	"github.com/authelia/authelia/v4/internal/mobile"
	"github.com/authelia/authelia/v4/internal/model"
	"github.com/authelia/authelia/v4/internal/regulation"
	"github.com/authelia/authelia/v4/internal/server"
	"github.com/authelia/authelia/v4/internal/storage"
	"github.com/authelia/authelia/v4/internal/suites/appdevice"
	"github.com/authelia/authelia/v4/internal/templates"
)

type appTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *appTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *appTestClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

func (c *appTestClock) After(d time.Duration) <-chan time.Time {
	return time.After(d)
}

func (c *appTestClock) AfterFunc(d time.Duration, f func()) *time.Timer {
	return time.AfterFunc(d, f)
}

func (c *appTestClock) GetJWTWithTimeFuncOption() jwt.ParserOption {
	return jwt.WithTimeFunc(c.Now)
}

type appTestLogStore struct {
	storage.Provider

	mu       sync.Mutex
	attempts []model.AuthenticationAttempt
}

func (s *appTestLogStore) AppendAuthenticationLog(ctx context.Context, attempt model.AuthenticationAttempt) error {
	s.mu.Lock()
	s.attempts = append(s.attempts, attempt)
	s.mu.Unlock()

	return s.Provider.AppendAuthenticationLog(ctx, attempt)
}

func (s *appTestLogStore) Attempts() []model.AuthenticationAttempt {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]model.AuthenticationAttempt(nil), s.attempts...)
}

type appTestHookStore struct {
	storage.Provider

	mu            sync.Mutex
	afterLoad     func(ctx context.Context, c *model.MobileCredentialChallenge)
	beforeRotate  func(ctx context.Context, id int)
	rotationCalls int
}

func (s *appTestHookStore) LoadMobileCredentialChallengeByConfirmationID(ctx context.Context, id string) (*model.MobileCredentialChallenge, error) {
	c, err := s.Provider.LoadMobileCredentialChallengeByConfirmationID(ctx, id)

	s.mu.Lock()
	hook := s.afterLoad
	s.afterLoad = nil
	s.mu.Unlock()

	if err == nil && hook != nil {
		hook(ctx, c)
	}

	return c, err
}

func (s *appTestHookStore) UpdateMobileCredentialPullIDs(ctx context.Context, id int, expectedCurrent, current, previous []byte) (bool, error) {
	s.mu.Lock()
	hook := s.beforeRotate
	s.rotationCalls++
	s.mu.Unlock()

	if hook != nil {
		hook(ctx, id)
	}

	return s.Provider.UpdateMobileCredentialPullIDs(ctx, id, expectedCurrent, current, previous)
}

func (s *appTestHookStore) setAfterLoad(hook func(ctx context.Context, c *model.MobileCredentialChallenge)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.afterLoad = hook
}

func (s *appTestHookStore) setBeforeRotate(hook func(ctx context.Context, id int)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.beforeRotate = hook
	s.rotationCalls = 0
}

func (s *appTestHookStore) rotations() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.rotationCalls
}

type appTestUserProvider struct {
	authentication.UserProvider
}

func (appTestUserProvider) GetDetailsCached(username string) (*authentication.UserDetails, error) {
	return &authentication.UserDetails{Username: username, DisplayName: username, Emails: []string{username + "@example.com"}}, nil
}

type appTestNotification struct {
	Recipient string
	Subject   string
	Values    templates.EmailEventValues
}

type appTestNotifier struct {
	mu   sync.Mutex
	sent []appTestNotification
}

func (n *appTestNotifier) StartupCheck() error {
	return nil
}

func (n *appTestNotifier) Send(_ context.Context, recipient mail.Address, subject string, _ *templates.EmailTemplate, data any) error {
	values, _ := data.(templates.EmailEventValues)

	n.mu.Lock()
	n.sent = append(n.sent, appTestNotification{Recipient: recipient.Address, Subject: subject, Values: values})
	n.mu.Unlock()

	return nil
}

func (n *appTestNotifier) Sent() []appTestNotification {
	n.mu.Lock()
	defer n.mu.Unlock()

	return append([]appTestNotification(nil), n.sent...)
}

type appTestEnv struct {
	t                   *testing.T
	lastRegistrationKey *mobile.ServerPrivateKey
	notifier            *appTestNotifier
	config              *schema.Configuration
	clock               *appTestClock
	storage             storage.Provider
	hooks               *appTestHookStore
	logs                *appTestLogStore
	providers           middlewares.Providers
	server              *fasthttp.Server
	path                string
	addr                string
	origin              string
	base                string
	client              *http.Client
}

type appTestEnvOptions struct {
	path      string
	base      string
	mode      string
	proxies   schema.ServerHeadersTrustedProxies
	rateLimit func(limits *schema.ServerEndpointRateLimits)
	client    func(addr string) *http.Client

	signIn int

	disablePictures bool
	approveOnly     bool
	disableSignIn   bool

	enforceReauthentication bool
	enforceBiometrics       bool

	readBuffer int
}

type appTestEnvOption func(o *appTestEnvOptions)

func withAppMode(mode string) appTestEnvOption {
	return func(o *appTestEnvOptions) { o.mode = mode }
}

func withAppSignInNonceLength(n int) appTestEnvOption {
	return func(o *appTestEnvOptions) { o.signIn = n }
}

func withAppDisablePictures() appTestEnvOption {
	return func(o *appTestEnvOptions) { o.disablePictures = true }
}

func withAppEnableApproveOnly() appTestEnvOption {
	return func(o *appTestEnvOptions) { o.approveOnly = true }
}

func newAppTestEnv(t *testing.T, opts ...appTestEnvOption) *appTestEnv {
	t.Helper()

	o := &appTestEnvOptions{mode: schema.MobileCredentialAttestationModeNone, signIn: 2}

	for _, opt := range opts {
		opt(o)
	}

	ctx := t.Context()

	config := &schema.Configuration{
		Server: schema.Server{
			Address:   &schema.AddressTCP{Address: schema.NewAddressFromNetworkPathValues("tcp", "127.0.0.1", 0, o.path)},
			Buffers:   schema.DefaultServerConfiguration.Buffers,
			Endpoints: schema.DefaultServerConfiguration.Endpoints,
			Headers:   schema.ServerHeaders{TrustedProxies: o.proxies},
		},
		Storage: schema.Storage{
			EncryptionKey: "authelia-test-key-not-a-secret-authelia-test-key-not-a-secret",
			Local:         &schema.StorageLocal{Path: filepath.Join(t.TempDir(), "db.sqlite3")},
		},
		Regulation:       schema.DefaultRegulationConfiguration,
		MobileCredential: schema.DefaultMobileCredentialConfiguration,
		DuoAPI:           schema.DuoAPI{Disable: true},
	}

	config.MobileCredential.Attestation.Mode = o.mode
	config.MobileCredential.SignInNonceLength = o.signIn
	config.MobileCredential.DisablePictures = o.disablePictures
	config.MobileCredential.EnableApproveOnly = o.approveOnly
	config.MobileCredential.DisableSignIn = o.disableSignIn
	config.MobileCredential.EnforceReauthentication = o.enforceReauthentication || o.enforceBiometrics
	config.MobileCredential.EnforceBiometrics = o.enforceBiometrics

	if o.readBuffer != 0 {
		config.Server.Buffers.Read = o.readBuffer
	}

	limits := &config.Server.Endpoints.RateLimits
	limits.MobileCredentialRegistration.Enable = false
	limits.MobileCredentialCheck.Enable = false
	limits.MobileCredentialConfirmation.Enable = false

	if o.rateLimit != nil {
		o.rateLimit(limits)
	}

	migrator, err := storage.NewSQLiteProvider(config)
	require.NoError(t, err)
	require.NoError(t, migrator.SchemaMigrate(ctx, true, storage.SchemaLatest))
	require.NoError(t, migrator.Close())

	store, err := storage.NewSQLiteProvider(config)
	require.NoError(t, err)

	t.Cleanup(func() { _ = store.Close() })

	clock := &appTestClock{now: time.Now().Truncate(time.Second)}
	logs := &appTestLogStore{Provider: store}

	tmpl, err := templates.New(templates.Config{})
	require.NoError(t, err)

	providers := middlewares.NewProvidersBasic()
	providers.Clock = clock
	hooks := &appTestHookStore{Provider: store}

	notifier := &appTestNotifier{}

	providers.StorageProvider = hooks
	providers.Templates = tmpl
	providers.UserProvider = appTestUserProvider{}
	providers.Notifier = notifier
	providers.Regulator = regulation.NewRegulator(config.Regulation, logs, clock)
	providers.MobileCredential = mobile.NewVerifier(config.MobileCredential.Attestation, mobile.WithClock(clock))

	srv, listener, _, _, err := server.New(config, providers)
	require.NoError(t, err)

	go func() { _ = srv.Serve(listener) }()

	env := &appTestEnv{
		t:         t,
		notifier:  notifier,
		config:    config,
		clock:     clock,
		storage:   store,
		hooks:     hooks,
		logs:      logs,
		providers: providers,
		server:    srv,
		path:      o.path,
		addr:      listener.Addr().String(),
		client:    &http.Client{Timeout: 10 * time.Second},
	}

	t.Cleanup(func() { _ = env.server.Shutdown() })

	env.origin = "http://" + env.addr
	env.base = env.origin + o.path

	if o.base != "" {
		env.base = o.base
	}

	if o.client != nil {
		env.client = o.client(env.addr)
	}

	return env
}

func (e *appTestEnv) restart() {
	e.t.Helper()

	require.NoError(e.t, e.server.Shutdown())

	_, port, err := net.SplitHostPort(e.addr)
	require.NoError(e.t, err)

	n, err := strconv.ParseUint(port, 10, 16)
	require.NoError(e.t, err)

	e.config.Server.Address = &schema.AddressTCP{Address: schema.NewAddressFromNetworkPathValues("tcp", "127.0.0.1", uint16(n), e.path)}

	srv, listener, _, _, err := server.New(e.config, e.providers)
	require.NoError(e.t, err)

	go func() { _ = srv.Serve(listener) }()

	e.server = srv
}

func (e *appTestEnv) device(opts ...appdevice.Option) *appdevice.Device {
	return appdevice.New(append([]appdevice.Option{appdevice.WithAllowHTTP(), appdevice.WithClock(e.clock.Now), appdevice.WithHTTPClient(e.client)}, opts...)...)
}

func (e *appTestEnv) qr(random, thumbprint string) string {
	if strings.HasPrefix(e.base, "https://") {
		return "authelia-mobile://" + strings.TrimPrefix(e.base, "https://") + "/api/register/app/" + random + "?k=" + thumbprint
	}

	return "authelia-mobile+http://" + strings.TrimPrefix(e.base, "http://") + "/api/register/app/" + random + "?k=" + thumbprint
}

// registrationKey returns the registration key of the most recent registration code made by the env.
func (e *appTestEnv) registrationKey() *mobile.ServerPrivateKey {
	require.NotNil(e.t, e.lastRegistrationKey)

	return e.lastRegistrationKey
}

// serverKey returns the server key of the credential of the device.
func (e *appTestEnv) serverKey(d *appdevice.Device) *mobile.ServerPrivateKey {
	stored := e.storedDevice(d)

	key, err := mobile.ParseServerPrivateKey(stored.KeyAlgorithm, stored.ServerKeyID, stored.ServerPrivateKey)
	require.NoError(e.t, err)

	return key
}

func appTestBinding(t *testing.T) []byte {
	b := make([]byte, 32)

	_, err := rand.Read(b)
	require.NoError(t, err)

	return b
}

func (e *appTestEnv) registration(username string) string {
	random, err := mobile.NewID()
	require.NoError(e.t, err)

	key, err := mobile.GenerateRegistrationPrivateKey()
	require.NoError(e.t, err)

	raw, err := key.Bytes()
	require.NoError(e.t, err)

	e.lastRegistrationKey = key

	now := e.clock.Now()

	require.NoError(e.t, e.storage.SaveMobileCredentialRegistration(e.t.Context(), model.MobileCredentialRegistration{
		CreatedAt:     now,
		ExpiresAt:     now.Add(5 * time.Minute),
		Code:          mobile.HashID(random),
		Username:      username,
		PortalBinding: appTestBinding(e.t),
		BaseURL:       e.base,
		State:         model.MobileCredentialRegistrationStateIssued,

		RegistrationPrivateKey: raw,
		RegistrationKeyID:      sql.NullString{String: key.KeyID, Valid: true},
	}))

	return e.qr(random, key.Thumbprint())
}

func (e *appTestEnv) register(username string) *appdevice.Device {
	qr := e.registration(username)

	d := e.device()
	require.NoError(e.t, d.Register(qr))

	return d
}

type appTestChallenge struct {
	ConfirmationID string
	Number         string
}

func (e *appTestEnv) challenge(username string, nonceLength int) appTestChallenge {
	confirmationID, err := mobile.NewID()
	require.NoError(e.t, err)

	challenge, err := mobile.NewID()
	require.NoError(e.t, err)

	number, err := mobile.NewNonce(nonceLength)
	require.NoError(e.t, err)

	now := e.clock.Now()

	require.NoError(e.t, e.storage.SaveMobileCredentialChallenge(e.t.Context(), model.MobileCredentialChallenge{
		CreatedAt:      now,
		ExpiresAt:      now.Add(2 * time.Minute),
		ConfirmationID: confirmationID,
		Username:       username,
		PortalBinding:  appTestBinding(e.t),
		Challenge:      challenge,
		Number:         number,
		NonceLength:    nonceLength,
		State:          model.MobileCredentialChallengeStatePending,
		PortalURL:      sql.NullString{String: "https://auth.example.com", Valid: true},
		RequestedURL:   sql.NullString{String: "https://app.example.com/", Valid: true},
		RemoteIP:       sql.NullString{String: "203.0.113.7", Valid: true},
		UserAgent:      sql.NullString{String: "Firefox on macOS", Valid: true},
	}))

	return appTestChallenge{ConfirmationID: confirmationID, Number: number}
}

func (e *appTestEnv) row(c appTestChallenge) *model.MobileCredentialChallenge {
	row, err := e.storage.LoadMobileCredentialChallengeByConfirmationID(e.t.Context(), c.ConfirmationID)
	require.NoError(e.t, err)

	return row
}

func (e *appTestEnv) state(c appTestChallenge) string {
	return e.row(c).State
}

func (e *appTestEnv) send(req *http.Request) (int, map[string]any) {
	e.t.Helper()

	status, header, data := e.do(req)

	body := map[string]any{}
	require.NoError(e.t, json.Unmarshal(data, &body), string(data))

	assert.Equal(e.t, "application/json", header.Get("Content-Type"))

	return status, body
}

var reAuthorizationNonce = regexp.MustCompile(`nonce="([^"]*)"`)

func (e *appTestEnv) sendAs(d *appdevice.Device, typ string, req *http.Request) (int, map[string]any) {
	e.t.Helper()

	status, header, data := e.do(req)

	if status != http.StatusOK {
		body := map[string]any{}
		require.NoError(e.t, json.Unmarshal(data, &body), string(data))

		assert.Equal(e.t, "application/json", header.Get("Content-Type"))

		return status, body
	}

	m := reAuthorizationNonce.FindStringSubmatch(req.Header.Get("Authorization"))
	require.Len(e.t, m, 2)

	claims, err := d.VerifyResponse(typ, status, header, data, req.Method, req.URL.String(), m[1], e.clock.Now())
	require.NoError(e.t, err, string(data))

	return status, claims
}

func (e *appTestEnv) do(req *http.Request) (int, http.Header, []byte) {
	e.t.Helper()

	clone := req.Clone(e.t.Context())

	if req.GetBody != nil {
		body, err := req.GetBody()
		require.NoError(e.t, err)

		clone.Body = body
	}

	res, err := e.client.Do(clone)
	require.NoError(e.t, err)

	defer res.Body.Close()

	data, err := io.ReadAll(res.Body)
	require.NoError(e.t, err)

	return res.StatusCode, res.Header, data
}

func appTestClaims(t *testing.T, token []byte) map[string]any {
	parts := strings.Split(string(token), ".")
	require.Len(t, parts, 3)

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)

	var claims map[string]any

	require.NoError(t, json.Unmarshal(payload, &claims))

	return claims
}

func (e *appTestEnv) post(url string, body []byte) (int, map[string]any) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	require.NoError(e.t, err)

	req.Header.Set("Content-Type", "application/json")

	return e.send(req)
}

func (e *appTestEnv) checkBody(t *testing.T) []byte {
	b, err := json.Marshal(map[string]any{"code_challenge": strings.Repeat("A", 43), "code_challenge_method": "S256"})
	require.NoError(t, err)

	return b
}

func requireHTTPError(t *testing.T, err error, status int, code string) {
	t.Helper()

	var e *appdevice.HTTPError

	require.True(t, errors.As(err, &e), "expected an http error but got %v", err)
	assert.Equal(t, status, e.Status)
	assert.Equal(t, code, e.Code)
	assert.NotZero(t, e.ServerTime)
}

func assertServerTime(t *testing.T, env *appTestEnv, body map[string]any) {
	t.Helper()

	assert.Equal(t, float64(env.clock.Now().Unix()), body["server_time"])
}

func wrongNumber(number string) string {
	if strings.Trim(number, "0123456789") != "" {
		if number[0] == 'A' {
			return "B" + number[1:]
		}

		return "A" + number[1:]
	}

	n := 0

	for _, c := range number {
		n = n*10 + int(c-'0')
	}

	mod := 1

	for range number {
		mod *= 10
	}

	return fmt.Sprintf("%0*d", len(number), (n+1)%mod)
}

func TestMobileCredentialShouldRegisterAndApprove(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)
	assert.Equal(t, env.base, begin.BaseURL)
	assert.Equal(t, "none", begin.Attestation)
	assert.Equal(t, env.clock.Now().Add(5*time.Minute).Unix(), begin.ExpiresAt)
	assert.Regexp(t, `^`+env.base+`/api/register/app/confirm/[A-Za-z0-9_-]{43}$`, begin.ConfirmationURL)
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, begin.Challenge)

	require.NoError(t, d.RegisterConfirm())
	assert.Equal(t, env.base, d.BaseURL)
	assert.Equal(t, "john", d.Username)
	assert.Equal(t, "Authelia", d.DisplayName)

	device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)
	assert.Equal(t, "john", device.Username)
	assert.Equal(t, env.base, device.BaseURL)
	assert.Equal(t, "fake-device", device.Name)
	assert.Equal(t, "node", device.Platform)
	assert.Equal(t, mobile.AttestationFormatNone, device.AttestationFormat)
	assert.Equal(t, mobile.HashID(d.PullID), device.PullIDCurrent)
	assert.Nil(t, device.PullIDPrevious)

	c, err := d.Check()
	require.NoError(t, err)
	assert.Nil(t, c)

	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, ch.ConfirmationID, pulled.ConfirmationID)
	assert.Equal(t, 2, pulled.NonceLength)
	assert.Equal(t, env.clock.Now().Add(2*time.Minute).Unix(), pulled.ExpiresAt)
	assert.Equal(t, map[string]any{
		"portal_url":    "https://auth.example.com",
		"requested_url": "https://app.example.com/",
		"remote_ip":     "203.0.113.7",
		"user_agent":    "Firefox on macOS",
		"requested_at":  float64(env.clock.Now().Unix()),
	}, pulled.Details)
	assert.Equal(t, model.MobileCredentialChallengeStatePending, env.state(ch))

	result, err := d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)

	row := env.row(ch)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, row.State)
	assert.Equal(t, d.DeviceID, row.DecidedDeviceID.String)
	assert.True(t, row.DecidedAt.Valid)

	result, err = d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, env.state(ch))

	result, err = d.Confirm(pulled, "deny", "", nil)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, env.state(ch))

	attempts := env.logs.Attempts()
	require.Len(t, attempts, 1)
	assert.True(t, attempts[0].Successful)
	assert.Equal(t, regulation.AuthTypeApp, attempts[0].Type)
	assert.Equal(t, "john", attempts[0].Username)

	require.NoError(t, d.Remove())

	_, err = env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	assert.ErrorIs(t, err, sql.ErrNoRows)

	_, err = d.Check()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
}

func TestMobileCredentialShouldAuthenticateUnderBasePath(t *testing.T) {
	proxy := func(addr string) *http.Client {
		return &http.Client{
			Timeout: 10 * time.Second,
			Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				req = req.Clone(req.Context())
				req.Header.Set("X-Forwarded-Proto", req.URL.Scheme)
				req.Header.Set("X-Forwarded-Host", req.URL.Host)
				req.URL.Scheme = "http"
				req.URL.Host = addr
				req.Host = addr

				return http.DefaultTransport.RoundTrip(req)
			}),
		}
	}

	_, loopback, err := net.ParseCIDR("127.0.0.1/32")
	require.NoError(t, err)

	_, other, err := net.ParseCIDR("10.0.0.0/8")
	require.NoError(t, err)

	t.Run("ShouldApproveWithTrustedProxy", func(t *testing.T) {
		env := newAppTestEnv(t, func(o *appTestEnvOptions) {
			o.path = "/authelia"
			o.base = "https://auth.example.com/authelia"
			o.proxies = schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{loopback}}
			o.client = proxy
		})

		qr := env.registration("john")
		assert.True(t, strings.HasPrefix(qr, "authelia-mobile://auth.example.com/authelia/api/register/app/"))

		d := env.device()

		begin, err := d.RegisterBegin(qr)
		require.NoError(t, err)
		assert.Equal(t, "https://auth.example.com/authelia", begin.BaseURL)
		assert.True(t, strings.HasPrefix(begin.ConfirmationURL, "https://auth.example.com/authelia/api/register/app/confirm/"))

		require.NoError(t, d.RegisterConfirm())
		assert.Equal(t, "https://auth.example.com/authelia", d.BaseURL)

		ch := env.challenge("john", 2)

		pulled, err := d.Check()
		require.NoError(t, err)
		require.NotNil(t, pulled)

		result, err := d.Approve(ch.Number)
		require.NoError(t, err)
		assert.Equal(t, "approved", result)

		require.NoError(t, d.Remove())

		_, err = d.Check()
		requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
	})

	t.Run("ShouldRejectSignatureFromUntrustedProxy", func(t *testing.T) {
		env := newAppTestEnv(t, func(o *appTestEnvOptions) {
			o.path = "/authelia"
			o.base = "https://auth.example.com/authelia"
			o.proxies = schema.ServerHeadersTrustedProxies{Enable: true, Networks: []*net.IPNet{other}}
			o.client = proxy
		})

		d := env.register("john")

		_, err := d.Check()
		requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
	})

	t.Run("ShouldRejectRequestOutsideBasePath", func(t *testing.T) {
		env := newAppTestEnv(t, func(o *appTestEnvOptions) {
			o.path = "/authelia"
		})

		qr := env.registration("john")

		status, body := env.post(strings.Replace(strings.Replace(qr, "authelia-mobile+http://", "http://", 1), "/authelia/", "/", 1), []byte(`{}`))
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, "unknown", body["error"])
	})
}

type roundTripperFunc func(req *http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestMobileCredentialRegistrationShouldVoidOnRegistrationStringWithNonce(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	d.TamperRegistration = func(message string, body map[string]any) {
		appTestResignRegistration(t, d, strings.Replace(message, "::"+begin.Challenge+"::", "::"+begin.Challenge+"::42::", 1), body)
	}

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	d.TamperRegistration = nil

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")

	devices, err := env.storage.LoadMobileCredentialsByUsername(t.Context(), "john")
	require.NoError(t, err)
	assert.Empty(t, devices)
}

func TestMobileCredentialRegistrationShouldConfirmWithoutNumber(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	var signed, verifier string

	d.TamperRegistration = func(message string, body map[string]any) {
		signed, verifier = message, body["verifier"].(string)

		for _, field := range []string{"nonce", "number", "registration_nonce"} {
			assert.NotContains(t, body, field)
		}
	}

	require.NoError(t, d.RegisterConfirm())

	stored := env.storedDevice(d)

	expected := mobile.RegistrationString(env.base, begin.Challenge, verifier,
		mobile.Thumbprint(stored.DeviceKey), mobile.Thumbprint(stored.DeviceTransportKey),
		mobile.Thumbprint(stored.DeviceReauthenticationKey), mobile.Thumbprint(stored.DevicePresenceKey), env.serverKey(d).Thumbprint())

	assert.Equal(t, expected, signed)
	assert.Equal(t, "authelia-mobile-v1:register::"+mobile.EncodeURLField(env.base)+"::"+begin.Challenge+"::"+verifier+"::", signed[:strings.Index(signed, verifier)+len(verifier)+2])
	assert.Equal(t, 8, strings.Count(signed, "::"))
}

func TestMobileCredentialRegistrationBeginShouldNotSendNonceLength(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	body, err := json.Marshal(map[string]any{
		"code_challenge":        mobile.CodeChallengeS256("verifier"),
		"code_challenge_method": "S256",
		"device":                map[string]any{"platform": "ios", "model": "iPhone15,2", "name": "John's iPhone"},
		"key_preference":        []string{"ES256"},
	})
	require.NoError(t, err)

	registrationURL, _, ok := strings.Cut(qr, "?k=")
	require.True(t, ok)

	req, err := http.NewRequest(http.MethodPost, strings.Replace(registrationURL, "authelia-mobile+http://", "http://", 1), bytes.NewReader(body))
	require.NoError(t, err)

	status, header, data := env.do(req)
	require.Equal(t, http.StatusOK, status, string(data))
	assert.Equal(t, "application/authelia-mobile-begin-v1+jwt", header.Get("Content-Type"))

	begin := appTestClaims(t, data)

	assert.NotContains(t, begin, "nonce_length")
	assert.Contains(t, begin, "challenge")
	assert.Contains(t, begin, "nonce_modes")
}

func TestMobileCredentialRegistrationCodeShouldBeSingleUse(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	_, err := env.device().RegisterBegin(qr)
	require.NoError(t, err)

	_, err = env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialRegistrationCodeShouldExpire(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	env.clock.Advance(301 * time.Second)

	_, err := env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusGone, "expired")

	_, err = env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusGone, "expired")
}

func TestMobileCredentialRegistrationSessionShouldExpire(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	env.clock.Advance(301 * time.Second)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusGone, "expired")

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialRegistrationShouldRejectNoneWhenRequired(t *testing.T) {
	env := newAppTestEnv(t, withAppMode(schema.MobileCredentialAttestationModeRequired))

	qr := env.registration("john")

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)
	assert.Equal(t, "required", begin.Attestation)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")

	_, err = env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialRegistrationShouldAcceptNone(t *testing.T) {
	for _, mode := range []string{schema.MobileCredentialAttestationModeNone, schema.MobileCredentialAttestationModePreferred} {
		t.Run(mode, func(t *testing.T) {
			env := newAppTestEnv(t, withAppMode(mode))

			qr := env.registration("john")

			d := env.device()

			begin, err := d.RegisterBegin(qr)
			require.NoError(t, err)
			assert.Equal(t, mode, begin.Attestation)

			require.NoError(t, d.RegisterConfirm())

			c, err := d.Check()
			require.NoError(t, err)
			assert.Nil(t, c)
		})
	}
}

func TestMobileCredentialRegistrationShouldVoidOnFailedAttestationWhenPreferred(t *testing.T) {
	env := newAppTestEnv(t, withAppMode(schema.MobileCredentialAttestationModePreferred))

	qr := env.registration("john")

	attest := func(string) map[string]any {
		return map[string]any{"format": "android-key", "approval_certificate_chain": []string{"AA"}, "transport_certificate_chain": []string{"AA"}}
	}

	d := env.device(appdevice.WithAttestation(attest))

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	appdevice.WithAttestation(func(string) map[string]any { return map[string]any{"format": "none"} })(d)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialRegistrationShouldRejectMalformedRequests(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, registrationURL, err := d.ParseQR(qr)
	require.NoError(t, err)

	unknown, err := mobile.NewID()
	require.NoError(t, err)

	testCases := []struct {
		name   string
		url    string
		body   string
		status int
		code   string
	}{
		{"ShouldRejectNonJSON", registrationURL, `not json`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectNonObject", registrationURL, `[]`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectMissingDevice", registrationURL, `{"code_challenge":"` + strings.Repeat("A", 43) + `","code_challenge_method":"S256"}`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectShortCodeChallenge", registrationURL, `{"code_challenge":"AAAA","code_challenge_method":"S256","device":{}}`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectPlainMethod", registrationURL, `{"code_challenge":"` + strings.Repeat("A", 43) + `","code_challenge_method":"plain","device":{}}`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectUnknownCode", env.base + "/api/register/app/" + unknown, `{}`, http.StatusNotFound, "unknown"},
		{"ShouldRejectInvalidCode", env.base + "/api/register/app/a.b", `{}`, http.StatusNotFound, "unknown"},
		{"ShouldRejectUnknownSession", env.base + "/api/register/app/confirm/" + unknown, `{}`, http.StatusNotFound, "unknown"},
		{"ShouldRejectExtraSegment", env.base + "/api/register/app/confirm/" + unknown + "/x", `{}`, http.StatusNotFound, "unknown"},
		{"ShouldRejectQueryString", registrationURL + "?x=1", `{}`, http.StatusNotFound, "unknown"},
		{"ShouldRejectEncodedPath", strings.Replace(registrationURL, "/app/", "/%61pp/", 1), `{}`, http.StatusNotFound, "unknown"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := env.post(tc.url, []byte(tc.body))
			assert.Equal(t, tc.status, status)
			assert.Equal(t, tc.code, body["error"])
			assertServerTime(t, env, body)
		})
	}

	t.Run("ShouldRejectWrongMethod", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, registrationURL, nil)
		require.NoError(t, err)

		status, body := env.send(req)
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, "unknown", body["error"])
	})

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	for _, payload := range []string{
		`not json`,
		`{"verifier":"short","device_key":"AA","device_transport_key":"AA","device_signature":"AA","device_transport_signature":"AA","attestation":{"format":"none"}}`,
		`{"verifier":"` + strings.Repeat("A", 43) + `","device_key":"","device_transport_key":"AA","device_signature":"AA","device_transport_signature":"AA","attestation":{"format":"none"}}`,
		`{"verifier":"` + strings.Repeat("A", 43) + `","device_key":"A+A","device_transport_key":"AA","device_signature":"AA","device_transport_signature":"AA","attestation":{"format":"none"}}`,
		`{"verifier":"` + strings.Repeat("A", 43) + `","device_key":"AA","device_transport_key":"AA","device_signature":"AA","device_transport_signature":"AA","attestation":"none"}`,
		`{"verifier":"` + strings.Repeat("A", 43) + `","device_key":"AA","device_transport_key":"AA","device_signature":"AA","device_transport_signature":"AA","attestation":{"format":1}}`,
	} {
		status, body := env.post(begin.ConfirmationURL, []byte(payload))
		assert.Equal(t, http.StatusBadRequest, status, payload)
		assert.Equal(t, "invalid_request", body["error"], payload)
	}

	require.NoError(t, d.RegisterConfirm())

	status, body := env.post(registrationURL, []byte(`not json`))
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "already_used", body["error"])
}

func TestMobileCredentialRegistrationShouldNotConsumeCodeOnMalformedBody(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, registrationURL, err := d.ParseQR(qr)
	require.NoError(t, err)

	status, body := env.post(registrationURL, []byte(`{"code_challenge":"AAAA","code_challenge_method":"S256","device":{}}`))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_request", body["error"])

	require.NoError(t, d.Register(qr))
}

func TestMobileCredentialRegistrationShouldPinServerKey(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	var bodies [][]byte

	client := &http.Client{
		Timeout: env.client.Timeout,
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			res, err := http.DefaultTransport.RoundTrip(req)
			if err != nil {
				return nil, err
			}

			data, err := io.ReadAll(res.Body)
			_ = res.Body.Close()

			if err != nil {
				return nil, err
			}

			bodies = append(bodies, data)
			res.Body = io.NopCloser(bytes.NewReader(data))

			return res, nil
		}),
	}

	d := env.device(appdevice.WithHTTPClient(client), appdevice.WithKeyPreference("ES384", "ES256"))

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	assert.Equal(t, mobile.KeyAlgorithmES256, begin.KeyAlgorithm)
	assert.Equal(t, begin.ServerKey.Thumbprint(), begin.ServerKeyID)

	require.Len(t, bodies, 1)

	registrationKey := env.registrationKey()

	assert.True(t, registrationKey.VerifyResponse(string(bodies[0])))
	assert.True(t, strings.HasSuffix(qr, "?k="+registrationKey.Thumbprint()))
	assert.NotEqual(t, registrationKey.Thumbprint(), begin.ServerKeyID)
	assert.False(t, begin.ServerKey.Equal(registrationKey.Public()))

	beginParts := strings.Split(string(bodies[0]), ".")
	require.Len(t, beginParts, 3)

	signature, err := base64.RawURLEncoding.DecodeString(beginParts[2])
	require.NoError(t, err)
	assert.Len(t, signature, 64)

	rawHeader, err := base64.RawURLEncoding.DecodeString(beginParts[0])
	require.NoError(t, err)

	var beginHeader map[string]any

	require.NoError(t, json.Unmarshal(rawHeader, &beginHeader))

	jwk := registrationKey.ServerKey()

	assert.Equal(t, map[string]any{
		"alg": "ES256",
		"typ": "authelia-mobile-begin-v1+jwt",
		"kid": registrationKey.KeyID,
		"jwk": map[string]any{"kty": "EC", "crv": "P-256", "x": jwk.X, "y": jwk.Y, "alg": "ES256", "kid": registrationKey.KeyID, "use": "sig"},
	}, beginHeader)
	assert.Equal(t, registrationKey.Thumbprint(), registrationKey.KeyID)

	rawClaims, err := base64.RawURLEncoding.DecodeString(beginParts[1])
	require.NoError(t, err)

	var beginClaims map[string]any

	require.NoError(t, json.Unmarshal(rawClaims, &beginClaims))

	random := qr[strings.Index(qr, "/api/register/app/")+len("/api/register/app/") : strings.Index(qr, "?k=")]
	now := env.clock.Now().Unix()

	assert.Equal(t, env.origin, beginClaims["iss"])
	assert.Equal(t, float64(now), beginClaims["iat"])
	assert.Equal(t, float64(now+60), beginClaims["exp"])
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, beginClaims["jti"])
	assert.Equal(t, "POST", beginClaims["htm"])
	assert.Equal(t, env.base+"/api/register/app/"+random, beginClaims["htu"])
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, beginClaims["code_challenge"])
	assert.Equal(t, []any{"ES384", "ES256"}, beginClaims["key_preference"])
	assert.Equal(t, "ES256", beginClaims["key_algorithm"])
	assert.Equal(t, begin.Challenge, beginClaims["challenge"])
	assert.Equal(t, begin.ConfirmationURL, beginClaims["confirmation_url"])
	assert.Equal(t, float64(begin.ExpiresAt), beginClaims["expires_at"])
	assert.Equal(t, "none", beginClaims["attestation"])
	assert.Contains(t, beginClaims, "nonce_modes")
	assert.Contains(t, beginClaims, "sign_in_enabled")
	assert.Contains(t, beginClaims, "approval_check_minimum")
	assert.NotContains(t, beginClaims, "sub")
	assert.NotContains(t, beginClaims, "aud")
	assert.NotContains(t, beginClaims, "server_time")
	assert.NotContains(t, beginClaims, "request_nonce")

	serverKey, ok := beginClaims["server_key"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "EC", serverKey["kty"])
	assert.Equal(t, "P-256", serverKey["crv"])
	assert.Equal(t, begin.ServerKeyID, serverKey["kid"])
	assert.Equal(t, "ES256", serverKey["alg"])
	assert.Equal(t, "sig", serverKey["use"])
	assert.NotContains(t, serverKey, "d")

	require.NoError(t, d.RegisterConfirm())

	assert.Equal(t, begin.ServerKeyID, d.ServerKeyID)
	assert.True(t, d.ServerKey.Equal(env.serverKey(d).Public()))
	assert.Equal(t, mobile.KeyAlgorithmES256, env.storedDevice(d).KeyAlgorithm)

	require.Len(t, bodies, 2)

	parts := strings.Split(string(bodies[1]), ".")
	require.Len(t, parts, 3)

	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)
	assert.JSONEq(t, `{"alg":"ES256","typ":"authelia-mobile-registration-v1+jwt","kid":"`+d.ServerKeyID+`"}`, string(header))

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)

	var claims map[string]any

	require.NoError(t, json.Unmarshal(payload, &claims))

	assert.Equal(t, env.origin, claims["iss"])
	assert.Equal(t, "john", claims["sub"])
	assert.Equal(t, d.DeviceID, claims["aud"])
	assert.Equal(t, d.DeviceID, claims["device_id"])
	assert.Equal(t, "john", claims["username"])
	assert.Equal(t, "POST", claims["htm"])
	assert.Equal(t, begin.ConfirmationURL, claims["htu"])
	assert.Equal(t, begin.Challenge, claims["registration_challenge"])
	assert.Equal(t, env.base, claims["base_url"])
	assert.Equal(t, "Authelia", claims["display_name"])
	assert.NotContains(t, claims, "request_nonce")
	assert.NotContains(t, claims, "server_time")

	for _, body := range bodies {
		assert.NotContains(t, string(body), `"d"`)
	}
}

func TestMobileCredentialRegistrationShouldRefuseMismatchedQRThumbprint(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	i := strings.Index(qr, "?k=")
	require.NotEqual(t, -1, i)

	other, err := mobile.GenerateRegistrationPrivateKey()
	require.NoError(t, err)

	d := env.device()

	_, err = d.RegisterBegin(qr[:i] + "?k=" + other.Thumbprint())
	assert.ErrorIs(t, err, appdevice.ErrKeyMismatch)
	assert.Nil(t, d.DevicePrivateKey)
	assert.Nil(t, d.DeviceTransportPrivateKey)

	for _, bad := range []string{qr[:i], qr[:i] + "?k=short", qr + "&x=1"} {
		_, err = env.device().RegisterBegin(bad)
		assert.ErrorIs(t, err, appdevice.ErrInvalidQR, bad)
	}
}

func TestMobileCredentialRegistrationShouldVoidWhenSignedForAnotherServerKey(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	other, err := mobile.GenerateServerPrivateKey(mobile.KeyAlgorithmES256)
	require.NoError(t, err)

	pinned := begin.ServerKey

	begin.ServerKey = appTestPublicKey(t, other)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	begin.ServerKey = pinned

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialChallengeResponsesShouldBeSigned(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	checkURL := d.BaseURL + "/api/secondfactor/app/challenge/" + d.PullID

	req, err := d.SignRequest(http.MethodPost, checkURL, env.checkBody(t))
	require.NoError(t, err)

	status, header, data := env.do(req)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, "application/authelia-mobile-challenge-v1+jwt", header.Get("Content-Type"))

	parts := strings.Split(string(data), ".")
	require.Len(t, parts, 3)

	jose, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)
	assert.JSONEq(t, `{"alg":"ES256","typ":"authelia-mobile-challenge-v1+jwt","kid":"`+d.ServerKeyID+`"}`, string(jose))

	m := reAuthorizationNonce.FindStringSubmatch(req.Header.Get("Authorization"))
	require.Len(t, m, 2)

	claims, err := d.VerifyResponse(appdevice.TypeChallenge, status, header, data, http.MethodPost, checkURL, m[1], env.clock.Now())
	require.NoError(t, err)

	now := env.clock.Now().Unix()

	assert.Equal(t, env.origin, claims["iss"])
	assert.Equal(t, "john", claims["sub"])
	assert.Equal(t, d.DeviceID, claims["aud"])
	assert.Equal(t, float64(now), claims["iat"])
	assert.Equal(t, float64(now+60), claims["exp"])
	assert.Equal(t, "POST", claims["htm"])
	assert.Equal(t, checkURL, claims["htu"])
	assert.Equal(t, m[1], claims["request_nonce"])

	challenge, ok := claims["challenge"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, ch.ConfirmationID, challenge["confirmation_id"])

	row := env.row(ch)
	assert.Equal(t, claims["jti"], row.BoundJTI.String)

	for name, verify := range map[string]func() error{
		"ShouldRefuseOtherType": func() error {
			_, err := d.VerifyResponse(appdevice.TypeConfirmation, status, header, data, http.MethodPost, checkURL, m[1], env.clock.Now())
			return err
		},
		"ShouldRefuseOtherURL": func() error {
			_, err := d.VerifyResponse(appdevice.TypeChallenge, status, header, data, http.MethodPost, checkURL+"x", m[1], env.clock.Now())
			return err
		},
		"ShouldRefuseOtherNonce": func() error {
			_, err := d.VerifyResponse(appdevice.TypeChallenge, status, header, data, http.MethodPost, checkURL, "AAAAAAAAAAAAAAAAAAAAAA", env.clock.Now())
			return err
		},
		"ShouldRefuseExpired": func() error {
			_, err := d.VerifyResponse(appdevice.TypeChallenge, status, header, data, http.MethodPost, checkURL, m[1], env.clock.Now().Add(2*time.Minute+time.Second))
			return err
		},
		"ShouldRefuseTampered": func() error {
			payload, err := base64.RawURLEncoding.DecodeString(parts[1])
			require.NoError(t, err)

			tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), `"sub":"john"`, `"sub":"jane"`, 1))) + "." + parts[2]

			_, err = d.VerifyResponse(appdevice.TypeChallenge, status, header, []byte(tampered), http.MethodPost, checkURL, m[1], env.clock.Now())

			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, verify(), appdevice.ErrUnverified)
		})
	}
}

func TestMobileCredentialChallengeShouldRejectApprovalForOtherCheckResponse(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.Equal(t, pulled.JTI, env.row(ch).BoundJTI.String)

	forged := *pulled
	forged.JTI = "AAAAAAAAAAAAAAAAAAAAAA"

	result, err := d.Confirm(&forged, "approve", ch.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialResponsesShouldBeRefusedWithOtherPinnedKey(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pinned := d.ServerKey
	pullID := d.PullID

	other, err := mobile.GenerateServerPrivateKey(mobile.KeyAlgorithmES256)
	require.NoError(t, err)

	d.ServerKey = appTestPublicKey(t, other)

	_, err = d.Check()
	assert.ErrorIs(t, err, appdevice.ErrUnverified)
	assert.Equal(t, pullID, d.PullID)
	assert.Nil(t, d.Last)

	d.ServerKey = pinned

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)
	assert.NotEqual(t, pullID, d.PullID)

	d.ServerKey = appTestPublicKey(t, other)

	_, err = d.Confirm(pulled, "deny", "", nil)
	assert.ErrorIs(t, err, appdevice.ErrUnverified)
	assert.Equal(t, model.MobileCredentialChallengeStateDenied, env.state(ch))

	err = d.Remove()
	assert.ErrorIs(t, err, appdevice.ErrUnverified)

	_, err = env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestMobileCredentialRegistrationShouldRejectIdenticalKeys(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	d.DeviceTransportPrivateKey = d.DevicePrivateKey

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
}

func TestMobileCredentialChallengeShouldVoidOnWrongNumber(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)

	result, err := d.Confirm(pulled, "approve", wrongNumber(ch.Number), d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))

	result, err = d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)

	c, err := d.Check()
	require.NoError(t, err)
	assert.Nil(t, c)

	attempts := env.logs.Attempts()
	require.Len(t, attempts, 1)
	assert.False(t, attempts[0].Successful)
	assert.Equal(t, regulation.AuthTypeApp, attempts[0].Type)
}

func TestMobileCredentialChallengeShouldVoidOnWrongLengthNumber(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)
	require.NotNil(t, pulled)

	forged := *pulled
	forged.NonceLength = 3

	result, err := d.Confirm(&forged, "approve", ch.Number+"0", d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialChallengeShouldRejectWrongDeviceKey(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	result, err := d.Confirm(pulled, "approve", ch.Number, appTestKey(t, appdevice.KeyAlgorithmES256))
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialChallengeShouldOnlyConfirmLatestVerifier(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	first := env.challenge("john", 2)

	stale, err := d.Check()
	require.NoError(t, err)

	latest, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, stale.ConfirmationID, latest.ConfirmationID)

	result, err := d.Confirm(stale, "approve", first.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(first))

	second := env.challenge("john", 2)

	_, err = d.Check()
	require.NoError(t, err)

	fresh, err := d.Check()
	require.NoError(t, err)

	result, err = d.Confirm(fresh, "approve", second.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, env.state(second))
}

func TestMobileCredentialChallengeShouldRejectExpired(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	env.clock.Advance(121 * time.Second)

	result, err := d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateExpired, env.state(ch))

	c, err := d.Check()
	require.NoError(t, err)
	assert.Nil(t, c)

	assert.Empty(t, env.logs.Attempts())
}

func TestMobileCredentialChallengeShouldAcceptAtExpiry(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	env.clock.Advance(120 * time.Second)

	result, err := d.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
	assert.Equal(t, ch.ConfirmationID, pulled.ConfirmationID)
}

func TestMobileCredentialChallengeShouldDeny(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	result, err := d.Confirm(pulled, "deny", "", nil)
	require.NoError(t, err)
	assert.Equal(t, "denied", result)
	assert.Equal(t, model.MobileCredentialChallengeStateDenied, env.state(ch))

	result, err = d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateDenied, env.state(ch))

	attempts := env.logs.Attempts()
	require.Len(t, attempts, 1)
	assert.False(t, attempts[0].Successful)
	assert.Equal(t, regulation.AuthTypeApp, attempts[0].Type)
	assert.Equal(t, "https://app.example.com/", attempts[0].RequestURI)
}

func TestMobileCredentialChallengeShouldIsolateUsers(t *testing.T) {
	env := newAppTestEnv(t)

	john := env.register("john")
	jane := env.register("jane")
	ch := env.challenge("john", 2)

	c, err := jane.Check()
	require.NoError(t, err)
	assert.Nil(t, c)

	pulled, err := john.Check()
	require.NoError(t, err)

	_, err = jane.Confirm(pulled, "deny", "", nil)
	requireHTTPError(t, err, http.StatusNotFound, "unknown")
	assert.Equal(t, model.MobileCredentialChallengeStatePending, env.state(ch))

	janes := env.challenge("jane", 2)

	c, err = jane.Check()
	require.NoError(t, err)
	require.NotNil(t, c)
	assert.Equal(t, janes.ConfirmationID, c.ConfirmationID)

	pulled, err = john.Check()
	require.NoError(t, err)
	assert.Equal(t, ch.ConfirmationID, pulled.ConfirmationID)

	pullID := john.PullID
	jane.PullID = pullID

	_, err = jane.Check()
	requireHTTPError(t, err, http.StatusNotFound, "unknown")
}

func TestMobileCredentialChallengeShouldRebindToLastDevice(t *testing.T) {
	env := newAppTestEnv(t)

	a := env.register("john")
	b := env.register("john")
	ch := env.challenge("john", 2)

	pulledByA, err := a.Check()
	require.NoError(t, err)

	pulledByB, err := b.Check()
	require.NoError(t, err)
	assert.Equal(t, pulledByA.ConfirmationID, pulledByB.ConfirmationID)

	result, err := a.Confirm(pulledByA, "approve", ch.Number, a.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))

	result, err = b.Confirm(pulledByB, "approve", ch.Number, b.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
}

func TestMobileCredentialRemovedDeviceCannotCheck(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	require.NoError(t, d.Remove())

	_, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	assert.ErrorIs(t, err, sql.ErrNoRows)

	_, err = d.Check()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	err = d.Remove()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
}

func TestMobileCredentialRemovedDeviceCannotConfirm(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	row := env.row(ch)
	assert.Equal(t, d.DeviceID, row.BoundDeviceID.String)

	require.NoError(t, d.Remove())

	row = env.row(ch)
	assert.False(t, row.BoundDeviceID.Valid)
	assert.False(t, row.BoundCodeChallenge.Valid)
	assert.Equal(t, model.MobileCredentialChallengeStatePending, row.State)

	_, err = d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")
	assert.Equal(t, model.MobileCredentialChallengeStatePending, env.state(ch))

	other := env.register("john")

	_, err = other.Check()
	require.NoError(t, err)

	result, err := other.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialPullIDShouldRotate(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	oldest := d.PullID

	_, err := d.Check()
	require.NoError(t, err)

	lost := d.PullID
	assert.NotEqual(t, oldest, lost)

	d.PullID = oldest

	_, err = d.Check()
	require.NoError(t, err)

	newest := d.PullID
	assert.NotEqual(t, oldest, newest)
	assert.NotEqual(t, lost, newest)

	d.PullID = lost

	_, err = d.Check()
	requireHTTPError(t, err, http.StatusNotFound, "unknown")

	d.PullID = newest

	_, err = d.Check()
	require.NoError(t, err)

	device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)
	assert.Equal(t, mobile.HashID(d.PullID), device.PullIDCurrent)
	assert.Equal(t, mobile.HashID(newest), device.PullIDPrevious)

	latest := d.PullID

	d.PullID = oldest

	_, err = d.Check()
	requireHTTPError(t, err, http.StatusNotFound, "unknown")

	d.PullID = newest

	_, err = d.Check()
	require.NoError(t, err)

	retried := d.PullID

	d.PullID = latest

	_, err = d.Check()
	requireHTTPError(t, err, http.StatusNotFound, "unknown")

	d.PullID = retried

	_, err = d.Check()
	require.NoError(t, err)
}

func TestMobileCredentialPullIDShouldRejectUnknown(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	d.PullID = "nope"

	_, err := d.Check()
	requireHTTPError(t, err, http.StatusNotFound, "unknown")
}

func TestMobileCredentialCheckShouldNotRotateOnMalformedBody(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	pullID := d.PullID

	for _, payload := range []string{`not json`, `{}`, `{"code_challenge":"AAAA","code_challenge_method":"S256"}`, `{"code_challenge":"` + strings.Repeat("A", 43) + `","code_challenge_method":"plain"}`} {
		req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+pullID, []byte(payload))
		require.NoError(t, err)

		status, body := env.send(req)
		assert.Equal(t, http.StatusBadRequest, status, payload)
		assert.Equal(t, "invalid_request", body["error"], payload)
	}

	_, err := d.Check()
	require.NoError(t, err)

	device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)
	assert.Equal(t, mobile.HashID(pullID), device.PullIDPrevious)
}

func TestMobileCredentialConfirmShouldRejectMalformedRequests(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	unknown, err := mobile.NewID()
	require.NoError(t, err)

	testCases := []struct {
		name   string
		id     string
		body   string
		status int
		code   string
	}{
		{"ShouldRejectNonJSON", ch.ConfirmationID, `not json`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectUnknownID", unknown, `{"decision":"deny"}`, http.StatusNotFound, "unknown"},
		{"ShouldRejectBadDecision", ch.ConfirmationID, `{"decision":"maybe","verifier":"` + pulled.Verifier + `"}`, http.StatusBadRequest, "invalid_request"},
		{"ShouldRejectMissingDecision", ch.ConfirmationID, `{"verifier":"` + pulled.Verifier + `"}`, http.StatusBadRequest, "invalid_request"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/confirmation/"+tc.id, []byte(tc.body))
			require.NoError(t, err)

			status, body := env.sendAs(d, appdevice.TypeConfirmation, req)
			assert.Equal(t, tc.status, status)
			assert.Equal(t, tc.code, body["error"])
			assert.Equal(t, model.MobileCredentialChallengeStatePending, env.state(ch))
		})
	}

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/confirmation/"+ch.ConfirmationID, []byte(`{"decision":"approve","verifier":"`+pulled.Verifier+`"}`))
	require.NoError(t, err)

	status, body := env.sendAs(d, appdevice.TypeConfirmation, req)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "rejected", body["result"])
	assert.Equal(t, ch.ConfirmationID, body["confirmation_id"])
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialConfirmShouldVoidOnMalformedVerifier(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 2)

	_, err := d.Check()
	require.NoError(t, err)

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/confirmation/"+ch.ConfirmationID, []byte(`{"decision":"deny","verifier":"short"}`))
	require.NoError(t, err)

	status, body := env.sendAs(d, appdevice.TypeConfirmation, req)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "rejected", body["result"])
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialRequestShouldRejectStaleTimestamp(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, env.checkBody(t))
	require.NoError(t, err)

	env.clock.Advance(61 * time.Second)

	status, body := env.send(req)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "stale_timestamp", body["error"])
	assertServerTime(t, env, body)

	d.SetClockOffset(-61 * time.Second)

	req, err = d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, env.checkBody(t))
	require.NoError(t, err)

	status, body = env.send(req)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "stale_timestamp", body["error"])
}

func TestMobileCredentialRequestShouldAcceptTimestampSixtySecondsOff(t *testing.T) {
	for _, offset := range []time.Duration{-60 * time.Second, 60 * time.Second} {
		t.Run(offset.String(), func(t *testing.T) {
			var count atomic.Int32

			env := newAppTestEnv(t, func(o *appTestEnvOptions) {
				o.client = func(string) *http.Client {
					return &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
						count.Add(1)

						return http.DefaultTransport.RoundTrip(req)
					})}
				}
			})

			d := env.register("john")

			d.SetClockOffset(offset)

			before := count.Load()

			c, err := d.Check()
			require.NoError(t, err)
			assert.Nil(t, c)
			assert.Equal(t, int32(1), count.Load()-before)
		})
	}
}

func TestMobileCredentialRequestShouldRecoverFromClockSkew(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	d.SetClockOffset(600 * time.Second)

	c, err := d.Check()
	require.NoError(t, err)
	assert.Nil(t, c)

	d.SetClockOffset(-1200 * time.Second)

	c, err = d.Check()
	require.NoError(t, err)
	assert.Nil(t, c)
}

func TestMobileCredentialRequestShouldRejectReplay(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, env.checkBody(t))
	require.NoError(t, err)

	status, body := env.sendAs(d, appdevice.TypeChallenge, req)
	require.Equal(t, http.StatusOK, status)
	assert.Nil(t, body["challenge"])
	assert.Contains(t, body, "challenge")
	assert.Equal(t, float64(env.clock.Now().Unix()), body["iat"])
	assert.NotContains(t, body, "server_time")

	status, body = env.send(req)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "replay", body["error"])
	assertServerTime(t, env, body)
}

func TestMobileCredentialRequestShouldRejectTamperedBody(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, env.checkBody(t))
	require.NoError(t, err)

	tampered, err := http.NewRequest(http.MethodPost, req.URL.String(), strings.NewReader(`{"code_challenge":"`+strings.Repeat("B", 43)+`","code_challenge_method":"S256"}`))
	require.NoError(t, err)

	tampered.Header = req.Header.Clone()

	status, body := env.send(tampered)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "bad_signature", body["error"])

	status, _ = env.sendAs(d, appdevice.TypeChallenge, req)
	assert.Equal(t, http.StatusOK, status)
}

func TestMobileCredentialRequestShouldRejectBadAuthorization(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	url := d.BaseURL + "/api/secondfactor/app/challenge/" + d.PullID

	req, err := d.SignRequest(http.MethodPost, url, env.checkBody(t))
	require.NoError(t, err)

	header := req.Header.Get("Authorization")

	unknown, err := mobile.NewID()
	require.NoError(t, err)

	testCases := []struct {
		name   string
		header string
	}{
		{"ShouldRejectMissing", ""},
		{"ShouldRejectScheme", strings.Replace(header, "AutheliaApp", "Bearer", 1)},
		{"ShouldRejectShortNonce", strings.Replace(header, `nonce="`, `nonce="A`, 1)},
		{"ShouldRejectSpacing", strings.Replace(header, `", ts=`, `",ts=`, 1)},
		{"ShouldRejectUnknownDevice", strings.Replace(header, d.DeviceID, unknown, 1)},
		{"ShouldRejectBadSignature", reSig.ReplaceAllString(header, `sig="${1}AA"`)},
		{"ShouldRejectUndecodableSignature", reSig.ReplaceAllString(header, `sig="A"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := req.Clone(t.Context())
			r.Header.Set("Authorization", tc.header)

			status, body := env.send(r)
			assert.Equal(t, http.StatusUnauthorized, status)
			assert.Equal(t, "bad_signature", body["error"])
			assertServerTime(t, env, body)
		})
	}

	status, _ := env.sendAs(d, appdevice.TypeChallenge, req)
	assert.Equal(t, http.StatusOK, status)
}

var reSig = regexp.MustCompile(`sig="([A-Za-z0-9_-]+)[A-Za-z0-9_-]{2}"`)

func TestMobileCredentialRequestShouldRejectOversizedBody(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, registrationURL, err := d.ParseQR(qr)
	require.NoError(t, err)

	large := []byte(`{"pad":"` + strings.Repeat("x", mobile.MaxBodySize+1024) + `"}`)

	status, body := env.post(registrationURL, large)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_request", body["error"])

	status, body = env.post(env.base+"/api/register/app/a.b", large)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_request", body["error"])

	status, body = env.post(env.base+"/api/register/app/confirm/a/b", large)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_request", body["error"])

	registered := env.register("john")

	req, err := registered.SignRequest(http.MethodPost, registered.BaseURL+"/api/secondfactor/app/challenge/"+registered.PullID, large)
	require.NoError(t, err)

	status, body = env.send(req)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_request", body["error"])
}

func TestMobileCredentialRequestShouldRejectQueryString(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID+"?x=1", env.checkBody(t))
	require.NoError(t, err)

	status, body := env.send(req)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "unknown", body["error"])

	req, err = d.SignRequest(http.MethodDelete, d.BaseURL+"/api/secondfactor/app/device?", nil)
	require.NoError(t, err)

	status, body = env.send(req)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "unknown", body["error"])

	_, err = d.Check()
	require.NoError(t, err)
}

func TestMobileCredentialNonceLengthFour(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(4))

	d := env.register("john")

	ch := env.challenge("john", 4)
	assert.Regexp(t, `^[0-9]{4}$`, ch.Number)

	pulled, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, 4, pulled.NonceLength)

	result, err := d.Approve(" " + ch.Number + " ")
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, env.state(ch))
}

func TestMobileCredentialNonceLengthSix(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(6))

	d := env.register("john")

	ch := env.challenge("john", 6)
	assert.Regexp(t, `^[0-9A-HJKMNP-TV-Z]{6}$`, ch.Number)

	pulled, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, 6, pulled.NonceLength)

	result, err := d.Approve(" " + strings.ToLower(ch.Number) + " ")
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, env.state(ch))
}

func TestMobileCredentialNonceShouldSupportEveryLength(t *testing.T) {
	for length := 2; length <= 8; length++ {
		t.Run(strconv.Itoa(length), func(t *testing.T) {
			env := newAppTestEnv(t)

			qr := env.registration("john")

			d := env.device()
			require.NoError(t, d.Register(qr))

			ch := env.challenge("john", length)

			pulled, err := d.Check()
			require.NoError(t, err)
			assert.Equal(t, length, pulled.NonceLength)

			result, err := d.Approve(ch.Number)
			require.NoError(t, err)
			assert.Equal(t, "approved", result)
		})
	}
}

func TestMobileCredentialSignInWithoutNonce(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(0))

	d := env.register("john")
	ch := env.challenge("john", 0)
	assert.Empty(t, ch.Number)

	pulled, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, 0, pulled.NonceLength)

	_, err = d.Confirm(pulled, "approve", "12", d.DevicePrivateKey)
	assert.ErrorIs(t, err, appdevice.ErrRejected)
	assert.Equal(t, model.MobileCredentialChallengeStatePending, env.state(ch))

	result, err := d.Approve(" ")
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
	assert.Equal(t, model.MobileCredentialChallengeStateApproved, env.state(ch))
}

func TestMobileCredentialSignInWithoutNonceShouldRejectSignatureWithNumber(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")
	ch := env.challenge("john", 0)

	pulled, err := d.Check()
	require.NoError(t, err)

	forged := *pulled
	forged.NonceLength = 2

	result, err := d.Confirm(&forged, "approve", "00", d.DevicePrivateKey)
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialNonceShouldRejectAmbiguousCharacters(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(5))

	d := env.register("john")
	ch := env.challenge("john", 5)

	_, err := d.Check()
	require.NoError(t, err)

	_, err = d.Approve("O" + ch.Number[1:])
	assert.ErrorIs(t, err, appdevice.ErrRejected)

	_, err = d.Approve("A" + ch.Number[1:4])
	assert.ErrorIs(t, err, appdevice.ErrRejected)

	assert.Equal(t, model.MobileCredentialChallengeStatePending, env.state(ch))

	result, err := d.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)
}

func TestMobileCredentialNonceLengthFourWrongNumber(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(4))

	d := env.register("john")

	ch := env.challenge("john", 4)

	_, err := d.Check()
	require.NoError(t, err)

	result, err := d.Approve(wrongNumber(ch.Number))
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)
	assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
}

func TestMobileCredentialChallengeShouldKeepStoredNonceLength(t *testing.T) {
	env := newAppTestEnv(t, withAppSignInNonceLength(4))

	qr := env.registration("jane")

	jane := env.device()

	_, err := jane.RegisterBegin(qr)
	require.NoError(t, err)

	require.NoError(t, jane.RegisterConfirm())
	assert.Equal(t, "jane", jane.Username)

	d := env.register("john")
	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)
	assert.Equal(t, 2, pulled.NonceLength)

	pulled, err = d.Check()
	require.NoError(t, err)
	assert.Equal(t, 2, pulled.NonceLength)

	result, err := d.Approve(ch.Number)
	require.NoError(t, err)
	assert.Equal(t, "approved", result)

	next := env.challenge("john", 3)

	pulled, err = d.Check()
	require.NoError(t, err)
	assert.Equal(t, 3, pulled.NonceLength)
	assert.Equal(t, next.ConfirmationID, pulled.ConfirmationID)
}

func TestMobileCredentialShouldUpdateLastUsed(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	lastUsed := func() time.Time {
		device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
		require.NoError(t, err)
		require.True(t, device.LastUsedAt.Valid)

		return device.LastUsedAt.Time
	}

	first := env.clock.Now()

	_, err := d.Check()
	require.NoError(t, err)
	assert.True(t, first.Equal(lastUsed()))

	env.clock.Advance(30 * time.Second)

	_, err = d.Check()
	require.NoError(t, err)
	assert.True(t, first.Equal(lastUsed()))

	env.clock.Advance(31 * time.Second)

	_, err = d.Check()
	require.NoError(t, err)
	assert.True(t, env.clock.Now().Equal(lastUsed()))
}

func TestMobileCredentialShouldRateLimit(t *testing.T) {
	env := newAppTestEnv(t, func(o *appTestEnvOptions) {
		o.rateLimit = func(limits *schema.ServerEndpointRateLimits) {
			limits.MobileCredentialCheck = schema.ServerEndpointRateLimit{
				Enable:  true,
				Buckets: []schema.ServerEndpointRateLimitBucket{{Period: time.Minute, Requests: 1}},
			}
		}
	})

	d := env.register("john")

	_, err := d.Check()
	require.NoError(t, err)

	req, err := d.SignRequest(http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, env.checkBody(t))
	require.NoError(t, err)

	status, body := env.send(req)
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, map[string]any{"error": "rate_limited", "server_time": float64(env.clock.Now().Unix())}, body)
}

func TestMobileCredentialShouldNotUseEnvelope(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	req, err := d.SignRequest(http.MethodDelete, d.BaseURL+"/api/secondfactor/app/device", nil)
	require.NoError(t, err)

	status, body := env.sendAs(d, appdevice.TypeDeletion, req)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "deleted", body["result"])
	assert.Equal(t, float64(env.clock.Now().Unix()), body["iat"])
	assert.NotContains(t, body, "server_time")
	assert.NotContains(t, body, "status")
}

func TestMobileCredentialShouldNotLogSecrets(t *testing.T) {
	logger := logging.Logger()
	level := logger.GetLevel()
	hook := logtest.NewLocal(logger)

	logger.SetLevel(logrus.TraceLevel)

	t.Cleanup(func() {
		logger.SetLevel(level)
		logger.ReplaceHooks(make(logrus.LevelHooks))
	})

	var signatures []string

	env := newAppTestEnv(t, func(o *appTestEnvOptions) {
		o.rateLimit = func(limits *schema.ServerEndpointRateLimits) {
			limits.MobileCredentialConfirmation = schema.ServerEndpointRateLimit{
				Enable:  true,
				Buckets: []schema.ServerEndpointRateLimitBucket{{Period: time.Minute, Requests: 2}},
			}
		}
		o.client = func(addr string) *http.Client {
			return &http.Client{
				Timeout: 10 * time.Second,
				Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
					if m := reSig.FindStringSubmatch(req.Header.Get("Authorization")); m != nil {
						signatures = append(signatures, m[1])
					}

					return http.DefaultTransport.RoundTrip(req)
				}),
			}
		}
	})

	d := env.register("john")
	secrets := make([]string, 0, 4)
	d1, err := env.serverKey(d).Bytes()
	require.NoError(t, err)

	secrets = append(secrets, d.PullID, base64.RawURLEncoding.EncodeToString(d1))

	ch := env.challenge("john", 2)

	pulled, err := d.Check()
	require.NoError(t, err)

	secrets = append(secrets, d.PullID, pulled.Verifier)

	result, err := d.Approve(wrongNumber(ch.Number))
	require.NoError(t, err)
	assert.Equal(t, "rejected", result)

	d.PullID = "nope"

	_, err = d.Check()
	requireHTTPError(t, err, http.StatusNotFound, "unknown")

	_, err = d.Confirm(pulled, "deny", "", nil)
	require.NoError(t, err)

	_, err = d.Confirm(pulled, "deny", "", nil)
	requireHTTPError(t, err, http.StatusTooManyRequests, "rate_limited")

	entries := hook.AllEntries()
	require.NotEmpty(t, entries)
	require.NotEmpty(t, signatures)

	secrets = append(secrets, signatures...)

	for _, entry := range entries {
		line, err := entry.String()
		require.NoError(t, err)

		for _, secret := range secrets {
			assert.NotContains(t, line, secret)
		}

		assert.NotContains(t, line, ch.ConfirmationID)
	}
}

func TestMobileCredentialShouldLogRequestResults(t *testing.T) {
	logger := logging.Logger()
	level := logger.GetLevel()
	hook := logtest.NewLocal(logger)

	logger.SetLevel(logrus.InfoLevel)

	t.Cleanup(func() {
		logger.SetLevel(level)
		logger.ReplaceHooks(make(logrus.LevelHooks))
	})

	env := newAppTestEnv(t)

	d := env.register("john")

	_, err := d.Check()
	require.NoError(t, err)

	ch := env.challenge("john", 2)

	_, err = d.Check()
	require.NoError(t, err)

	_, err = d.Approve(ch.Number)
	require.NoError(t, err)

	require.NoError(t, d.Remove())

	type completed struct {
		result, typ, path string
	}

	var actual []completed

	for _, entry := range hook.AllEntries() {
		if entry.Message != "Mobile credential request completed" {
			continue
		}

		assert.Equal(t, logrus.InfoLevel, entry.Level)
		assert.Regexp(t, `^[A-Za-z0-9_-]{1,256}$`, entry.Data["jti"])

		path, _ := entry.Data["path"].(string)

		actual = append(actual, completed{result: entry.Data["result"].(string), typ: entry.Data["type"].(string), path: path})

		if entry.Data["result"] == "begun" {
			assert.NotContains(t, entry.Data, "device_id")
		} else {
			assert.Equal(t, d.DeviceID, entry.Data["device_id"])
		}
	}

	require.Len(t, actual, 6)

	assert.Equal(t, completed{"begun", "authelia-mobile-begin-v1+jwt", "/api/register/app/{redacted}"}, actual[0])

	actual = actual[1:]

	assert.Equal(t, completed{"registered", "authelia-mobile-registration-v1+jwt", "/api/register/app/confirm/{redacted}"}, actual[0])
	assert.Equal(t, "none", actual[1].result)
	assert.Equal(t, "authelia-mobile-challenge-v1+jwt", actual[1].typ)
	assert.Equal(t, "challenge", actual[2].result)
	assert.Equal(t, completed{"approved", "authelia-mobile-confirmation-v1+jwt", actual[3].path}, actual[3])
	assert.Equal(t, completed{"deleted", "authelia-mobile-deletion-v1+jwt", "/api/secondfactor/app/device"}, actual[4])
}

func TestMobileCredentialRegistrationShouldTruncateDeviceInfo(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device(appdevice.WithInfo(appdevice.Info{Platform: strings.Repeat("p", 40), Model: strings.Repeat("m", 100), Name: strings.Repeat("é", 100)}))

	require.NoError(t, d.Register(qr))

	device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("p", 16), device.Platform)
	assert.Equal(t, strings.Repeat("m", 64), device.Model)
	assert.Equal(t, strings.Repeat("é", 64), device.Name)
}

func TestMobileCredentialRegistrationShouldVoidOnWrongVerifier(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	wrong, err := mobile.NewID()
	require.NoError(t, err)

	d.SetRegistrationVerifier(wrong)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialRegistrationShouldVoidOnBadTransportSignature(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	d.TamperRegistration = func(message string, body map[string]any) {
		h := sha256.Sum256([]byte(message))

		sig, err := ecdsa.SignASN1(rand.Reader, other, h[:])
		require.NoError(t, err)

		body["device_transport_signature"] = base64.RawURLEncoding.EncodeToString(sig)
	}

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	d.TamperRegistration = nil

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialRegistrationCodeShouldBeUsedAfterSessionExpiry(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	_, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	env.clock.Advance(301 * time.Second)

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusGone, "expired")

	_, err = env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusConflict, "already_used")

	env.clock.Advance(time.Hour)

	_, err = env.device().RegisterBegin(qr)
	requireHTTPError(t, err, http.StatusConflict, "already_used")
}

func TestMobileCredentialChallengeShouldVoidWhenBindingChangesBeforeSettle(t *testing.T) {
	t.Run("ShouldVoidOnRebind", func(t *testing.T) {
		env := newAppTestEnv(t)

		a := env.register("john")
		b := env.register("john")
		ch := env.challenge("john", 2)

		pulled, err := a.Check()
		require.NoError(t, err)

		env.hooks.setAfterLoad(func(_ context.Context, c *model.MobileCredentialChallenge) {
			rebound := *c
			rebound.BoundDeviceID = sql.NullString{String: b.DeviceID, Valid: true}
			rebound.BoundCodeChallenge = sql.NullString{String: strings.Repeat("B", 43), Valid: true}

			updated, err := env.storage.UpdateMobileCredentialChallenge(t.Context(), rebound, model.MobileCredentialChallengeStatePending)
			assert.NoError(t, err)
			assert.True(t, updated)
		})

		result, err := a.Confirm(pulled, "approve", ch.Number, a.DevicePrivateKey)
		require.NoError(t, err)
		assert.Equal(t, "rejected", result)

		row := env.row(ch)
		assert.Equal(t, model.MobileCredentialChallengeStateVoided, row.State)
		assert.Equal(t, a.DeviceID, row.DecidedDeviceID.String)

		attempts := env.logs.Attempts()
		require.Len(t, attempts, 1)
		assert.False(t, attempts[0].Successful)
	})

	t.Run("ShouldVoidOnRemoval", func(t *testing.T) {
		env := newAppTestEnv(t)

		d := env.register("john")
		ch := env.challenge("john", 2)

		pulled, err := d.Check()
		require.NoError(t, err)

		env.hooks.setAfterLoad(func(_ context.Context, _ *model.MobileCredentialChallenge) {
			assert.NoError(t, env.storage.DeleteMobileCredential(t.Context(), d.DeviceID))
		})

		result, err := d.Confirm(pulled, "approve", ch.Number, d.DevicePrivateKey)
		require.NoError(t, err)
		assert.Equal(t, "rejected", result)
		assert.Equal(t, model.MobileCredentialChallengeStateVoided, env.state(ch))
	})
}

func TestMobileCredentialPullIDShouldRestartLostRotation(t *testing.T) {
	compete := func(env *appTestEnv, keepPrevious bool) func(context.Context, int) {
		return func(ctx context.Context, id int) {
			device, err := env.storage.LoadMobileCredentialByID(ctx, id)
			if !assert.NoError(env.t, err) {
				return
			}

			competitor, err := mobile.NewID()
			if !assert.NoError(env.t, err) {
				return
			}

			previous := device.PullIDCurrent
			if keepPrevious {
				previous = device.PullIDPrevious
			}

			updated, err := env.storage.UpdateMobileCredentialPullIDs(ctx, id, device.PullIDCurrent, mobile.HashID(competitor), previous)
			assert.NoError(env.t, err)
			assert.True(env.t, updated)
		}
	}

	t.Run("ShouldSucceedAfterRestart", func(t *testing.T) {
		env := newAppTestEnv(t)

		d := env.register("john")
		original := d.PullID

		race := compete(env, false)
		once := sync.Once{}

		env.hooks.setBeforeRotate(func(ctx context.Context, id int) {
			once.Do(func() { race(ctx, id) })
		})

		_, err := d.Check()
		require.NoError(t, err)
		assert.Equal(t, 2, env.hooks.rotations())

		device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
		require.NoError(t, err)
		assert.Equal(t, mobile.HashID(d.PullID), device.PullIDCurrent)
		assert.Equal(t, mobile.HashID(original), device.PullIDPrevious)
	})

	t.Run("ShouldAnswerUnknownWhenEveryAttemptIsLost", func(t *testing.T) {
		env := newAppTestEnv(t)

		d := env.register("john")

		_, err := d.Check()
		require.NoError(t, err)

		previous := d.PullID

		_, err = d.Check()
		require.NoError(t, err)

		d.PullID = previous

		env.hooks.setBeforeRotate(compete(env, true))

		_, err = d.Check()
		requireHTTPError(t, err, http.StatusNotFound, "unknown")
		assert.Equal(t, 3, env.hooks.rotations())
	})
}

func TestMobileCredentialRequestShouldIgnoreForwardedURIForOrigin(t *testing.T) {
	env := newAppTestEnv(t, func(o *appTestEnvOptions) {
		o.client = func(string) *http.Client {
			return &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				req = req.Clone(req.Context())
				req.Header.Set("X-Forwarded-URI", "@other.example/")

				return http.DefaultTransport.RoundTrip(req)
			})}
		}
	})

	d := env.register("john")

	c, err := d.Check()
	require.NoError(t, err)
	assert.Nil(t, c)
}

func TestMobileCredentialShouldAnswerUnknownForOtherMethods(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	_, registrationURL, err := d.ParseQR(qr)
	require.NoError(t, err)

	urls := []string{
		registrationURL,
		begin.ConfirmationURL,
		env.base + "/api/secondfactor/app/challenge/" + strings.Repeat("A", 43),
		env.base + "/api/secondfactor/app/confirmation/" + strings.Repeat("A", 43),
		env.base + "/api/secondfactor/app/device",
		env.base + "/api/secondfactor/app/device/extra",
	}

	for _, method := range []string{http.MethodOptions, http.MethodPut, http.MethodPatch, http.MethodGet} {
		for _, url := range urls {
			t.Run(method+url[len(env.base):], func(t *testing.T) {
				req, err := http.NewRequest(method, url, nil)
				require.NoError(t, err)

				status, body := env.send(req)
				assert.Equal(t, http.StatusNotFound, status)
				assert.Equal(t, "unknown", body["error"])
				assertServerTime(t, env, body)
			})
		}
	}
}

func TestMobileCredentialShouldNotifyOnRegistrationAndRemoval(t *testing.T) {
	env := newAppTestEnv(t)

	d := env.register("john")

	sent := env.notifier.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, "john@example.com", sent[0].Recipient)
	assert.Equal(t, "Second Factor Method Added", sent[0].Subject)
	assert.Equal(t, "was added to your account.", sent[0].Values.BodySuffix)
	assert.Equal(t, map[string]any{
		"Action":      "Second Factor Method Added",
		"Category":    "Authelia app",
		"Description": "fake-device",
	}, sent[0].Values.Details)

	require.NoError(t, d.Remove())

	sent = env.notifier.Sent()
	require.Len(t, sent, 2)
	assert.Equal(t, "john@example.com", sent[1].Recipient)
	assert.Equal(t, "Second Factor Method Removed", sent[1].Subject)
	assert.Equal(t, "was removed from your account.", sent[1].Values.BodySuffix)
	assert.Equal(t, map[string]any{
		"Action":      "Second Factor Method Removed",
		"Category":    "Authelia app",
		"Description": "fake-device",
	}, sent[1].Values.Details)

	err := d.Remove()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	assert.Len(t, env.notifier.Sent(), 2)
}

func TestMobileCredentialResponsesShouldUseEachCredentialsOwnKey(t *testing.T) {
	env := newAppTestEnv(t)

	a := env.register("john")
	keyA := env.serverKey(a).Thumbprint()

	b := env.register("john")
	keyB := env.serverKey(b).Thumbprint()

	assert.NotEqual(t, keyA, keyB)
	assert.Equal(t, keyA, a.ServerKeyID)
	assert.Equal(t, keyB, b.ServerKeyID)

	for _, d := range []*appdevice.Device{a, b} {
		device, err := env.storage.LoadMobileCredentialByDeviceID(t.Context(), d.DeviceID)
		require.NoError(t, err)
		assert.Equal(t, d.ServerKeyID, device.ServerKeyID)

		key, err := mobile.ParseServerPrivateKey(device.KeyAlgorithm, device.ServerKeyID, device.ServerPrivateKey)
		require.NoError(t, err)
		assert.True(t, d.ServerKey.Equal(key.Public()))
	}

	_, err := a.Check()
	require.NoError(t, err)

	a.ServerKeyID, a.ServerKey = b.ServerKeyID, b.ServerKey

	_, err = a.Check()
	assert.ErrorIs(t, err, appdevice.ErrUnverified)

	_, err = b.Check()
	require.NoError(t, err)
}

func TestMobileCredentialRegistrationShouldDropServerPrivateKeyWhenVoided(t *testing.T) {
	env := newAppTestEnv(t)

	qr := env.registration("john")

	random := qr[strings.Index(qr, "/api/register/app/")+len("/api/register/app/") : strings.Index(qr, "?k=")]

	d := env.device()

	begin, err := d.RegisterBegin(qr)
	require.NoError(t, err)

	registration, err := env.storage.LoadMobileCredentialRegistrationByCode(t.Context(), mobile.HashID(random))
	require.NoError(t, err)
	assert.NotEmpty(t, registration.ServerPrivateKey)
	assert.Equal(t, begin.ServerKeyID, registration.ServerKeyID.String)
	assert.Equal(t, begin.ServerKey.Thumbprint(), registration.ServerKeyID.String)
	assert.Nil(t, registration.RegistrationPrivateKey)
	assert.False(t, registration.RegistrationKeyID.Valid)

	d.SetRegistrationVerifier(strings.Repeat("A", 43))

	err = d.RegisterConfirm()
	requireHTTPError(t, err, http.StatusUnauthorized, "bad_signature")

	registration, err = env.storage.LoadMobileCredentialRegistrationByCode(t.Context(), mobile.HashID(random))
	require.NoError(t, err)
	assert.Equal(t, model.MobileCredentialRegistrationStateVoided, registration.State)
	assert.Nil(t, registration.ServerPrivateKey)
	assert.False(t, registration.ServerKeyID.Valid)
}

func appTestResignRegistration(t *testing.T, d *appdevice.Device, message string, body map[string]any) {
	t.Helper()

	for field, key := range map[string]*appdevice.PrivateKey{
		"device_transport_signature":        d.DeviceTransportPrivateKey,
		"device_signature":                  d.DevicePrivateKey,
		"device_reauthentication_signature": d.DeviceReauthenticationPrivateKey,
		"device_presence_signature":         d.DevicePresencePrivateKey,
	} {
		if key == nil {
			continue
		}

		body[field] = appTestSign(t, key, message)
	}
}
