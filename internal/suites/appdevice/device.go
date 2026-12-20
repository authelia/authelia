// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Package appdevice is a Go port of the Authelia app fake device. It holds software keys in memory and speaks the
// device side of the mobile credential protocol, for use in tests only.
package appdevice

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	schemeQR     = "authelia-mobile://"
	schemeQRHTTP = "authelia-mobile+http://"
	separator    = "::"

	// TypeBegin is the typ of the signed registration begin response.
	TypeBegin = "authelia-mobile-begin-v1+jwt"

	// TypeRegistration is the typ of the signed registration confirm response.
	TypeRegistration = "authelia-mobile-registration-v1+jwt"

	// TypeChallenge is the typ of the signed check response.
	TypeChallenge = "authelia-mobile-challenge-v1+jwt"

	// TypeConfirmation is the typ of the signed confirmation response.
	TypeConfirmation = "authelia-mobile-confirmation-v1+jwt"

	// TypeDeletion is the typ of the signed deletion response.
	TypeDeletion = "authelia-mobile-deletion-v1+jwt"

	// TypeNonceMode is the typ of the signed nonce mode response.
	TypeNonceMode = "authelia-mobile-nonce-mode-v1+jwt"

	// NonceModeNumber is the sign in nonce mode where the user enters a number.
	NonceModeNumber = "number"

	// NonceModePictures is the sign in nonce mode where the user picks pictures.
	NonceModePictures = "pictures"

	// NonceModeNone is the approve only sign in nonce mode.
	NonceModeNone = "none"

	// ApprovalCheckNone is the approval check level of the device presence key.
	ApprovalCheckNone = "none"

	// ApprovalCheckReauthentication is the approval check level of the device reauthentication key.
	ApprovalCheckReauthentication = "reauthentication"

	// ApprovalCheckBiometrics is the approval check level of the device key.
	ApprovalCheckBiometrics = "biometrics"

	pictureSetSize = 100
	pictureChoices = 12
	picturePicks   = 3

	responseSkew        = 60
	responseMaxLifespan = 300
)

var (
	reQR         = regexp.MustCompile(`^((?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*|\[[0-9A-Fa-f:.]+\])(?::\d{1,5})?)((?:/[A-Za-z0-9._~-]+)*)/api/register/app/([A-Za-z0-9_-]+)\?k=([A-Za-z0-9_-]{43})$`)
	reID         = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)
	reChallenge  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,512}$`)
	reRemainder  = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*(\?[A-Za-z0-9._~=&%-]*)?$`)
	reDefaultTLS = regexp.MustCompile(`:443$`)
)

var (
	// ErrInvalidQR is returned when the QR text is not an Authelia registration code.
	ErrInvalidQR = errors.New("invalid_qr")

	// ErrInvalidResponse is returned when the server response is not valid.
	ErrInvalidResponse = errors.New("invalid_response")

	// ErrBaseURLMismatch is returned when the server returns a URL outside the base URL.
	ErrBaseURLMismatch = errors.New("base_url_mismatch")

	// ErrRejected is returned when the device refuses to send a request, for example a number of the wrong length.
	ErrRejected = errors.New("rejected")

	// ErrStaleTimestamp is returned when the server rejects the timestamp twice.
	ErrStaleTimestamp = errors.New("stale_timestamp")

	// ErrKeyMismatch is returned when the registration key of the begin response does not match the QR code
	// thumbprint.
	ErrKeyMismatch = errors.New("key_mismatch")

	// ErrUnverified is returned when a response is not a JWS the device can verify with the pinned server key.
	// Nothing in such a response is acted on.
	ErrUnverified = errors.New("unverified")
)

// HTTPError is a non-2xx response from the server.
type HTTPError struct {
	Status     int
	Code       string
	ServerTime int64
}

// Error implements the error interface.
func (e *HTTPError) Error() string {
	return fmt.Sprintf("http %d: %s", e.Status, e.Code)
}

// BeginResult is the outcome of beginning a registration.
type BeginResult struct {
	BaseURL         string
	KeyAlgorithm    string
	ServerKeyID     string
	ServerKey       *PublicKey
	Challenge       string
	ConfirmationURL string
	ExpiresAt       int64
	Attestation     string
	NonceModes      []string
	SignInEnabled   bool

	ApprovalCheckMinimum string
}

// Challenge is a pending challenge pulled by a check.
type Challenge struct {
	Challenge      string
	ConfirmationID string
	ExpiresAt      int64
	NonceMode      string
	NonceLength    int
	Pictures       []int
	Details        map[string]any
	Verifier       string
	JTI            string
}

// Info is the device information sent when a registration begins.
type Info struct {
	Platform string `json:"platform"`
	Model    string `json:"model"`
	Name     string `json:"name"`
}

// Option configures a Device.
type Option func(d *Device)

// WithHTTPClient sets the HTTP client used for every request.
func WithHTTPClient(client *http.Client) Option {
	return func(d *Device) {
		d.client = client
	}
}

// WithClock sets the clock of the device.
func WithClock(now func() time.Time) Option {
	return func(d *Device) {
		d.now = now
	}
}

// WithClockOffset shifts the clock of the device by the given offset.
func WithClockOffset(offset time.Duration) Option {
	return func(d *Device) {
		d.offset = offset
	}
}

// WithAllowHTTP allows the authelia-mobile+http QR form.
func WithAllowHTTP() Option {
	return func(d *Device) {
		d.allowHTTP = true
	}
}

// WithInfo sets the device information sent when a registration begins.
func WithInfo(info Info) Option {
	return func(d *Device) {
		d.info = info
	}
}

// WithAttestation sets the function which produces the attestation object sent at registration confirmation.
func WithAttestation(attest func(registrationString string) map[string]any) Option {
	return func(d *Device) {
		d.attest = attest
	}
}

// WithNonceMode sets the sign in nonce mode the device prefers at registration, which defaults to the number mode.
func WithNonceMode(mode string) Option {
	return WithNoncePreference(mode)
}

// WithNoncePreference sets the sign in nonce modes the device prefers at registration, most preferred first. The
// list is sent as it is, so negative tests can send an invalid one.
func WithNoncePreference(modes ...string) Option {
	return func(d *Device) {
		d.noncePreference = modes
	}
}

// WithKeyPreference sets the key algorithms the device prefers at registration, most preferred first, which defaults
// to ES256. The list is sent as it is, so negative tests can send an invalid one.
func WithKeyPreference(algs ...string) Option {
	return func(d *Device) {
		d.keyPreference = algs
	}
}

// WithDeviceKeyAlgorithm makes the device create its keys in the given algorithm whatever the key algorithm Authelia
// chose, for negative tests.
func WithDeviceKeyAlgorithm(alg string) Option {
	return func(d *Device) {
		d.deviceKeyAlgorithm = alg
	}
}

// WithApprovalKeys sets the approval check levels the device creates an approval key for at registration, which
// defaults to all three.
func WithApprovalKeys(levels ...string) Option {
	return func(d *Device) {
		d.approvalKeys = levels
	}
}

// WithApprovalCheck sets the approval check the user chose, which defaults to reauthentication. Each approval uses
// the stricter of it and the last reported minimum, going up to the next level the device has a key for.
func WithApprovalCheck(level string) Option {
	return func(d *Device) {
		d.approvalCheck = level
	}
}

// Device is an in-memory software device.
type Device struct {
	client    *http.Client
	now       func() time.Time
	offset    time.Duration
	allowHTTP bool
	info      Info
	attest    func(registrationString string) map[string]any

	noncePreference    []string
	keyPreference      []string
	deviceKeyAlgorithm string
	approvalKeys       []string
	approvalCheck      string

	pending  *BeginResult
	verifier string

	// DevicePrivateKey, DeviceReauthenticationPrivateKey and DevicePresencePrivateKey are the approval keys of the
	// biometrics, reauthentication and none approval checks. Each is nil when the device did not create it.
	DevicePrivateKey                 *PrivateKey
	DeviceReauthenticationPrivateKey *PrivateKey
	DevicePresencePrivateKey         *PrivateKey
	DeviceTransportPrivateKey        *PrivateKey

	KeyAlgorithm string
	ServerKeyID  string
	ServerKey    *PublicKey

	BaseURL     string
	DeviceID    string
	PullID      string
	Username    string
	DisplayName string

	// NonceMode and NonceModes are the sign in nonce mode of the device and the modes Authelia offers, as the last
	// verified response reported them.
	NonceMode  string
	NonceModes []string

	// SignInEnabled is false while Authelia is registration only, as the last verified response reported it.
	SignInEnabled bool

	// ApprovalCheckMinimum is the weakest approval check Authelia accepts, as the last verified response reported it.
	ApprovalCheckMinimum string

	Last *Challenge

	// TamperRegistration, when set, is called with the registration string and the confirmation body before the body
	// is sent, allowing negative tests to alter it.
	TamperRegistration func(registrationString string, body map[string]any)
}

// New returns a new Device.
func New(opts ...Option) *Device {
	d := &Device{
		client:          http.DefaultClient,
		now:             time.Now,
		noncePreference: []string{NonceModeNumber},
		keyPreference:   []string{KeyAlgorithmES256},
		approvalKeys:    []string{ApprovalCheckNone, ApprovalCheckReauthentication, ApprovalCheckBiometrics},
		approvalCheck:   ApprovalCheckReauthentication,
		info:            Info{Platform: "node", Model: "fake-device", Name: "fake-device"},
		attest: func(string) map[string]any {
			return map[string]any{"format": "none"}
		},
	}

	for _, opt := range opts {
		opt(d)
	}

	return d
}

// SetClockOffset changes the clock offset of the device.
func (d *Device) SetClockOffset(offset time.Duration) {
	d.offset = offset
}

// ParseQR parses QR text into its base URL and registration URL.
func (d *Device) ParseQR(text string) (baseURL, registrationURL string, err error) {
	baseURL, registrationURL, _, err = d.parseQR(text)

	return baseURL, registrationURL, err
}

func (d *Device) parseQR(text string) (baseURL, registrationURL, thumbprint string, err error) {
	text = strings.TrimSpace(text)

	scheme := "https://"

	switch {
	case d.allowHTTP && strings.HasPrefix(text, schemeQRHTTP):
		scheme = "http://"
		text = strings.TrimPrefix(text, schemeQRHTTP)
	case strings.HasPrefix(text, schemeQR):
		text = strings.TrimPrefix(text, schemeQR)
	default:
		return "", "", "", ErrInvalidQR
	}

	m := reQR.FindStringSubmatch(text)
	if m == nil {
		return "", "", "", ErrInvalidQR
	}

	authority, subpath, random, thumbprint := m[1], m[2], m[3], m[4]

	for _, seg := range strings.Split(subpath, "/") {
		if seg == "." || seg == ".." {
			return "", "", "", ErrInvalidQR
		}
	}

	if i := strings.LastIndex(authority, ":"); i != -1 && !strings.HasSuffix(authority, "]") {
		if port, perr := strconv.Atoi(authority[i+1:]); perr != nil || port > 65535 {
			return "", "", "", ErrInvalidQR
		}
	}

	baseURL = scheme + reDefaultTLS.ReplaceAllString(strings.ToLower(authority), "") + subpath

	return baseURL, baseURL + "/api/register/app/" + random, thumbprint, nil
}

// Register runs both registration steps.
func (d *Device) Register(qr string) error {
	if _, err := d.RegisterBegin(qr); err != nil {
		return err
	}

	return d.RegisterConfirm()
}

// RegisterBegin begins a registration and creates the keys. The begin response is a JWS signed with the registration
// key, whose JWK in the header must match the QR code thumbprint, and which carries the server key in the key
// algorithm Authelia chose from the key preference.
//
//nolint:gocyclo
func (d *Device) RegisterBegin(qr string) (*BeginResult, error) {
	baseURL, registrationURL, pinned, err := d.parseQR(qr)
	if err != nil {
		return nil, err
	}

	verifier, codeChallenge, err := newVerifier()
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(map[string]any{
		"code_challenge":        codeChallenge,
		"code_challenge_method": "S256",
		"device":                d.info,
		"key_preference":        d.keyPreference,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, registrationURL, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	status, header, raw, err := d.do(req)
	if err != nil {
		return nil, err
	}

	if status < 200 || status >= 300 {
		return nil, httpError(status, decodeError(raw))
	}

	body, err := d.verifyBegin(pinned, status, header, raw)
	if err != nil {
		return nil, err
	}

	result := &BeginResult{BaseURL: baseURL}

	if err = d.beginClaims(body, result, baseURL, registrationURL, codeChallenge); err != nil {
		return nil, err
	}

	if err = beginResult(body, result); err != nil {
		return nil, err
	}

	alg := result.KeyAlgorithm

	if d.deviceKeyAlgorithm != "" {
		alg = d.deviceKeyAlgorithm
	}

	d.DevicePrivateKey, d.DeviceReauthenticationPrivateKey, d.DevicePresencePrivateKey = nil, nil, nil

	for _, level := range d.approvalKeys {
		key, err := GenerateKey(alg)
		if err != nil {
			return nil, err
		}

		switch level {
		case ApprovalCheckBiometrics:
			d.DevicePrivateKey = key
		case ApprovalCheckReauthentication:
			d.DeviceReauthenticationPrivateKey = key
		case ApprovalCheckNone:
			d.DevicePresencePrivateKey = key
		}
	}

	if d.DeviceTransportPrivateKey, err = GenerateKey(alg); err != nil {
		return nil, err
	}

	d.pending, d.verifier = result, verifier

	return result, nil
}

func (d *Device) verifyBegin(pinned string, status int, header http.Header, data []byte) (map[string]any, error) {
	jose, decoded, parts, err := decodeResponse(TypeBegin, status, header, data)
	if err != nil {
		return nil, err
	}

	if jose["alg"] != KeyAlgorithmES256 || jose["typ"] != TypeBegin {
		return nil, unverified("header")
	}

	key, kid, err := ParseJWK(KeyAlgorithmES256, jose["jwk"])
	if err != nil {
		return nil, unverified("jwk")
	}

	if key.Thumbprint() != pinned {
		return nil, ErrKeyMismatch
	}

	if jose["kid"] != kid {
		return nil, unverified("kid")
	}

	if !key.verify(parts[0]+"."+parts[1], decoded[2]) {
		return nil, unverified("signature")
	}

	var claims map[string]any

	if err = json.Unmarshal(decoded[1], &claims); err != nil || claims == nil {
		return nil, unverified("payload")
	}

	return claims, nil
}

//nolint:gocyclo
func (d *Device) beginClaims(claims map[string]any, result *BeginResult, baseURL, registrationURL, codeChallenge string) (err error) {
	origin, err := responseOrigin(baseURL)
	if err != nil {
		return unverified("origin")
	}

	iat, okIAT := integer(claims["iat"])
	exp, okEXP := integer(claims["exp"])
	jti, _ := claims["jti"].(string)
	unix := d.clock().Unix()

	_, hasSub := claims["sub"]
	_, hasAud := claims["aud"]

	switch {
	case claims["iss"] != origin:
		return unverified("iss")
	case hasSub || hasAud:
		return unverified("sub")
	case !okIAT || iat > unix+responseSkew:
		return unverified("iat")
	case !okEXP || exp <= iat || exp-iat > responseMaxLifespan || exp < unix-responseSkew:
		return unverified("exp")
	case !reID.MatchString(jti):
		return unverified("jti")
	case claims["htm"] != http.MethodPost:
		return unverified("htm")
	case claims["htu"] != registrationURL:
		return unverified("htu")
	case claims["code_challenge"] != codeChallenge:
		return unverified("code_challenge")
	}

	echo, ok := claims["key_preference"].([]any)
	if !ok || len(echo) != len(d.keyPreference) {
		return unverified("key_preference")
	}

	for i, alg := range echo {
		if alg != d.keyPreference[i] {
			return unverified("key_preference")
		}
	}

	if result.KeyAlgorithm, ok = claims["key_algorithm"].(string); !ok || !slices.Contains(d.keyPreference, result.KeyAlgorithm) || !slices.Contains(KeyAlgorithms, result.KeyAlgorithm) {
		return unverified("key_algorithm")
	}

	if result.ServerKey, result.ServerKeyID, err = ParseJWK(result.KeyAlgorithm, claims["server_key"]); err != nil {
		return fmt.Errorf("%w: server_key", ErrInvalidResponse)
	}

	return nil
}

func beginResult(body map[string]any, result *BeginResult) (err error) {
	if result.ConfirmationURL, err = str(body, "confirmation_url"); err != nil {
		return err
	}

	if result.Attestation, err = str(body, "attestation"); err != nil {
		return err
	}

	switch result.Attestation {
	case "required", "preferred", "none":
	default:
		return ErrInvalidResponse
	}

	if !withinBase(result.BaseURL, result.ConfirmationURL) {
		return ErrBaseURLMismatch
	}

	if result.Challenge, err = match(body, "challenge", reChallenge); err != nil {
		return err
	}

	if result.ExpiresAt, err = num(body, "expires_at"); err != nil {
		return err
	}

	if result.NonceModes, err = nonceModes(body); err != nil {
		return err
	}

	if result.SignInEnabled, err = boolean(body, "sign_in_enabled"); err != nil {
		return err
	}

	if result.ApprovalCheckMinimum, err = approvalCheckMinimum(body); err != nil {
		return err
	}

	return nil
}

// SetRegistrationVerifier replaces the verifier of the begun registration, for negative tests.
func (d *Device) SetRegistrationVerifier(verifier string) {
	d.verifier = verifier
}

// RegisterConfirm confirms the begun registration.
func (d *Device) RegisterConfirm() error {
	if d.pending == nil {
		return ErrRejected
	}

	p := d.pending

	deviceTransportKey, err := d.DeviceTransportPrivateKey.SPKI()
	if err != nil {
		return err
	}

	approvals, err := d.approvals()
	if err != nil {
		return err
	}

	message := strings.Join([]string{"authelia-mobile-v1:register", b64(p.BaseURL), p.Challenge, d.verifier, approvals[0].thumbprint(), thumbprint(deviceTransportKey), approvals[1].thumbprint(), approvals[2].thumbprint(), p.ServerKey.Thumbprint()}, separator)

	deviceTransportSignature, err := d.DeviceTransportPrivateKey.Sign(message)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"verifier":                   d.verifier,
		"device_transport_key":       base64.RawURLEncoding.EncodeToString(deviceTransportKey),
		"device_transport_signature": deviceTransportSignature,
		"attestation":                d.attest(message),
		"nonce_preference":           d.noncePreference,
	}

	if err = signApprovals(approvals, message, payload); err != nil {
		return err
	}

	if d.TamperRegistration != nil {
		d.TamperRegistration(message, payload)
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, p.ConfirmationURL, bytes.NewReader(data))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	status, header, raw, err := d.do(req)
	if err != nil {
		return err
	}

	if status < 200 || status >= 300 {
		return httpError(status, decodeError(raw))
	}

	return d.registerVerify(p, status, header, raw)
}

type approvalKey struct {
	prefix string
	key    *PrivateKey
	spki   []byte
}

func (k approvalKey) thumbprint() string {
	if k.spki == nil {
		return ""
	}

	return thumbprint(k.spki)
}

func (d *Device) approvals() (approvals []approvalKey, err error) {
	approvals = []approvalKey{
		{prefix: "device", key: d.DevicePrivateKey},
		{prefix: "device_reauthentication", key: d.DeviceReauthenticationPrivateKey},
		{prefix: "device_presence", key: d.DevicePresencePrivateKey},
	}

	for i := range approvals {
		if approvals[i].key == nil {
			continue
		}

		if approvals[i].spki, err = approvals[i].key.SPKI(); err != nil {
			return nil, err
		}
	}

	return approvals, nil
}

func signApprovals(approvals []approvalKey, message string, payload map[string]any) error {
	for _, approval := range approvals {
		if approval.key == nil {
			continue
		}

		signature, err := approval.key.Sign(message)
		if err != nil {
			return err
		}

		payload[approval.prefix+"_key"] = base64.RawURLEncoding.EncodeToString(approval.spki)
		payload[approval.prefix+"_signature"] = signature
	}

	return nil
}

func (d *Device) registerVerify(p *BeginResult, status int, header http.Header, raw []byte) error {
	claims, err := verifyResponse(p.ServerKey, p.ServerKeyID, TypeRegistration, status, header, raw)
	if err != nil {
		return err
	}

	baseURL, err := str(claims, "base_url")
	if err != nil {
		return err
	}

	if baseURL != p.BaseURL {
		return ErrBaseURLMismatch
	}

	deviceID, err := match(claims, "device_id", reID)
	if err != nil {
		return err
	}

	username, err := str(claims, "username")
	if err != nil {
		return err
	}

	if err = checkClaims(claims, p.BaseURL, username, deviceID, http.MethodPost, p.ConfirmationURL, "", d.clock()); err != nil {
		return err
	}

	if claims["registration_challenge"] != p.Challenge {
		return fmt.Errorf("%w: registration_challenge", ErrUnverified)
	}

	pullID, err := match(claims, "pull_id", reID)
	if err != nil {
		return err
	}

	displayName, err := str(claims, "display_name")
	if err != nil {
		return err
	}

	mode, modes, err := deviceNonceMode(claims)
	if err != nil {
		return err
	}

	signInEnabled, err := boolean(claims, "sign_in_enabled")
	if err != nil {
		return err
	}

	minimum, err := approvalCheckMinimum(claims)
	if err != nil {
		return err
	}

	d.NonceMode, d.NonceModes, d.SignInEnabled, d.ApprovalCheckMinimum = mode, modes, signInEnabled, minimum
	d.DeviceID, d.PullID, d.Username, d.DisplayName = deviceID, pullID, username, displayName
	d.KeyAlgorithm, d.ServerKeyID, d.ServerKey = p.KeyAlgorithm, p.ServerKeyID, p.ServerKey
	d.BaseURL, d.pending, d.verifier = p.BaseURL, nil, ""

	return nil
}

// Check pulls a pending challenge, storing the next pull id before anything else.
func (d *Device) Check() (*Challenge, error) {
	verifier, codeChallenge, err := newVerifier()
	if err != nil {
		return nil, err
	}

	body, err := d.signedFetchVerified(TypeChallenge, http.MethodPost, d.BaseURL+"/api/secondfactor/app/challenge/"+d.PullID, map[string]any{
		"code_challenge":        codeChallenge,
		"code_challenge_method": "S256",
	})
	if err != nil {
		return nil, err
	}

	pullID, err := match(body, "pull_id", reID)
	if err != nil {
		return nil, err
	}

	raw, ok := body["challenge"]
	if !ok {
		return nil, fmt.Errorf("%w: challenge", ErrInvalidResponse)
	}

	mode, modes, err := deviceNonceMode(body)
	if err != nil {
		return nil, err
	}

	signInEnabled, err := boolean(body, "sign_in_enabled")
	if err != nil {
		return nil, err
	}

	minimum, err := approvalCheckMinimum(body)
	if err != nil {
		return nil, err
	}

	d.PullID, d.Last = pullID, nil

	if raw != nil && !signInEnabled {
		return nil, fmt.Errorf("%w: challenge while sign in is disabled", ErrInvalidResponse)
	}

	d.NonceMode, d.NonceModes, d.SignInEnabled, d.ApprovalCheckMinimum = mode, modes, signInEnabled, minimum

	if raw == nil {
		return nil, nil
	}

	c, ok := raw.(map[string]any)
	if !ok {
		return nil, ErrInvalidResponse
	}

	jti, _ := body["jti"].(string)

	challenge, err := parseChallenge(c, verifier, jti)
	if err != nil {
		return nil, err
	}

	d.Last = challenge

	return challenge, nil
}

func parseChallenge(c map[string]any, verifier, jti string) (challenge *Challenge, err error) {
	challenge = &Challenge{Verifier: verifier, JTI: jti}

	if challenge.Details, err = details(c); err != nil {
		return nil, err
	}

	if challenge.ExpiresAt, err = num(c, "expires_at"); err != nil {
		return nil, err
	}

	if challenge.Challenge, err = match(c, "challenge", reChallenge); err != nil {
		return nil, err
	}

	if challenge.ConfirmationID, err = match(c, "confirmation_id", reID); err != nil {
		return nil, err
	}

	switch challenge.NonceMode, _ = c["nonce_mode"].(string); challenge.NonceMode {
	case NonceModeNone:
		_, length := c["nonce_length"]
		_, pictures := c["pictures"]

		if length || pictures {
			return nil, fmt.Errorf("%w: nonce_mode", ErrInvalidResponse)
		}
	case NonceModePictures:
		if challenge.Pictures, err = pictures(c); err != nil {
			return nil, err
		}

		challenge.NonceLength = picturePicks * 2
	case NonceModeNumber:
		if challenge.NonceLength, err = nonceLength(c); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: nonce_mode", ErrInvalidResponse)
	}

	return challenge, nil
}

// Approve approves the challenge from the last check with the number shown in the portal.
func (d *Device) Approve(number string) (string, error) {
	if d.Last == nil {
		return "", ErrRejected
	}

	c := d.Last

	level := d.ApprovalLevel()
	if level == "" {
		return "", ErrRejected
	}

	result, err := d.ConfirmWithApprovalCheck(c, "approve", number, level, d.ApprovalKey(level))
	if err == nil || !errors.Is(err, ErrRejected) {
		d.Last = nil
	}

	return result, err
}

// ApprovePictures approves the pictures challenge from the last check with the pictures picked, in any order.
func (d *Device) ApprovePictures(picks ...int) (string, error) {
	return d.Approve(PictureNonce(picks))
}

// Deny denies the challenge from the last check.
func (d *Device) Deny() (string, error) {
	if d.Last == nil {
		return "", ErrRejected
	}

	c := d.Last
	d.Last = nil

	return d.Confirm(c, "deny", "", nil)
}

// ApprovalKey returns the approval key of the given approval check level, or nil if the device has none.
func (d *Device) ApprovalKey(level string) *PrivateKey {
	switch level {
	case ApprovalCheckBiometrics:
		return d.DevicePrivateKey
	case ApprovalCheckReauthentication:
		return d.DeviceReauthenticationPrivateKey
	case ApprovalCheckNone:
		return d.DevicePresencePrivateKey
	default:
		return nil
	}
}

// ApprovalLevel returns the approval check an approval uses: the stricter of the user's choice and the last
// reported minimum, going up to the next level the device has a key for. It is empty when no key is strong enough.
func (d *Device) ApprovalLevel() string {
	levels := []string{ApprovalCheckNone, ApprovalCheckReauthentication, ApprovalCheckBiometrics}

	start := max(slices.Index(levels, d.approvalCheck), slices.Index(levels, d.ApprovalCheckMinimum), 0)

	for _, level := range levels[start:] {
		if d.ApprovalKey(level) != nil {
			return level
		}
	}

	return ""
}

// Confirm sends a decision for the given challenge. An approval is signed with the given key, and names the
// approval check of that key, or the approval check of ApprovalLevel for a key the device does not hold.
func (d *Device) Confirm(c *Challenge, decision, number string, key *PrivateKey) (string, error) {
	level := d.ApprovalLevel()

	for _, candidate := range []string{ApprovalCheckBiometrics, ApprovalCheckReauthentication, ApprovalCheckNone} {
		if held := d.ApprovalKey(candidate); held != nil && key != nil && held.Equal(key) {
			level = candidate

			break
		}
	}

	return d.ConfirmWithApprovalCheck(c, decision, number, level, key)
}

// ConfirmWithApprovalCheck sends a decision for the given challenge. An approval is signed with the given key and
// names the given approval check, which is left out when empty.
func (d *Device) ConfirmWithApprovalCheck(c *Challenge, decision, number, level string, key *PrivateKey) (string, error) {
	payload := map[string]any{"decision": decision, "verifier": c.Verifier}

	if decision == "approve" {
		number = NormalizeNonce(number)

		switch c.NonceMode {
		case NonceModeNone:
			if number != "" {
				return "", ErrRejected
			}
		case NonceModePictures:
			if !isPictureNonce(number, c.Pictures) {
				return "", ErrRejected
			}
		default:
			if !isNonce(number, c.NonceLength) {
				return "", ErrRejected
			}
		}

		if key == nil {
			return "", ErrRejected
		}

		signature, err := key.Sign(strings.Join([]string{"authelia-mobile-v1:approve", b64(d.BaseURL), d.DeviceID, c.Challenge, number, c.Verifier, c.JTI}, separator))
		if err != nil {
			return "", err
		}

		payload["signature"] = signature

		if level != "" {
			payload["approval_check"] = level
		}
	}

	body, err := d.signedFetchVerified(TypeConfirmation, http.MethodPost, d.BaseURL+"/api/secondfactor/app/confirmation/"+c.ConfirmationID, payload)
	if err != nil {
		return "", err
	}

	if body["confirmation_id"] != c.ConfirmationID {
		return "", fmt.Errorf("%w: confirmation_id", ErrUnverified)
	}

	result, _ := body["result"].(string)

	switch result {
	case "approved", "denied", "rejected":
		return result, nil
	default:
		return "", ErrInvalidResponse
	}
}

// SetNonceMode asks Authelia to use the given sign in nonce mode for this device. It returns the verified result,
// which is updated or unsupported, and stores the mode and the offered modes the response reports.
func (d *Device) SetNonceMode(mode string) (string, error) {
	body, err := d.signedFetchVerified(TypeNonceMode, http.MethodPost, d.BaseURL+"/api/secondfactor/app/device/nonce-mode", map[string]any{"nonce_mode": mode})
	if err != nil {
		return "", err
	}

	current, modes, err := deviceNonceMode(body)
	if err != nil {
		return "", err
	}

	result, _ := body["result"].(string)

	switch {
	case result == "updated" && current == mode, result == "unsupported":
	default:
		return "", fmt.Errorf("%w: result", ErrUnverified)
	}

	d.NonceMode, d.NonceModes = current, modes

	return result, nil
}

// Remove removes the device from the server. It succeeds only on a verified deletion response.
func (d *Device) Remove() error {
	body, err := d.signedFetchVerified(TypeDeletion, http.MethodDelete, d.BaseURL+"/api/secondfactor/app/device", nil)
	if err != nil {
		return err
	}

	if body["result"] != "deleted" {
		return fmt.Errorf("%w: result", ErrUnverified)
	}

	return nil
}

// SignRequest builds a request signed with the transport key at the current device time. The returned request can
// be sent more than once by cloning it and resetting its body with GetBody.
func (d *Device) SignRequest(method, url string, body []byte) (*http.Request, error) {
	req, _, err := d.signRequest(method, url, body, d.clock())

	return req, err
}

func (d *Device) signRequest(method, url string, body []byte, now time.Time) (*http.Request, string, error) {
	nonce := make([]byte, 16)

	if _, err := rand.Read(nonce); err != nil {
		return nil, "", err
	}

	ts := strconv.FormatInt(now.Unix(), 10)
	requestNonce := base64.RawURLEncoding.EncodeToString(nonce)
	hash := sha256.Sum256(body)

	signed := strings.Join([]string{"authelia-mobile-v1:request", b64(d.BaseURL), d.DeviceID, strings.ToUpper(method), b64(url), ts, requestNonce, base64.RawURLEncoding.EncodeToString(hash[:])}, separator)

	sig, err := d.DeviceTransportPrivateKey.Sign(signed)
	if err != nil {
		return nil, "", err
	}

	var reader io.Reader

	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return nil, "", err
	}

	req.Header.Set("Authorization", fmt.Sprintf(`AutheliaApp device_id="%s", ts="%s", nonce="%s", sig="%s"`, d.DeviceID, ts, requestNonce, sig))

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, requestNonce, nil
}

// Do sends a request and decodes the JSON response body.
func (d *Device) Do(req *http.Request) (status int, body map[string]any, err error) {
	status, _, data, err := d.do(req)
	if err != nil {
		return 0, nil, err
	}

	return status, decodeError(data), nil
}

func (d *Device) do(req *http.Request) (status int, header http.Header, data []byte, err error) {
	res, err := d.client.Do(req) //nolint:gosec // The test device sends its requests to the server named by the QR code.
	if err != nil {
		return 0, nil, nil, err
	}

	defer res.Body.Close()

	if data, err = io.ReadAll(res.Body); err != nil {
		return 0, nil, nil, err
	}

	return res.StatusCode, res.Header, data, nil
}

func decodeError(data []byte) map[string]any {
	body := map[string]any{}

	_ = json.Unmarshal(data, &body)

	return body
}

func (d *Device) clock() time.Time {
	return d.now().Add(d.offset)
}

func (d *Device) signedFetchVerified(typ, method, url string, payload any) (map[string]any, error) {
	var data []byte

	if payload != nil {
		var err error

		if data, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}

	var offset time.Duration

	for attempt := 0; attempt < 2; attempt++ {
		now := d.clock().Add(offset)

		req, nonce, err := d.signRequest(method, url, data, now)
		if err != nil {
			return nil, err
		}

		status, header, raw, err := d.do(req)
		if err != nil {
			return nil, err
		}

		if status >= 200 && status < 300 {
			return d.VerifyResponse(typ, status, header, raw, method, url, nonce, now)
		}

		body := decodeError(raw)

		if status == http.StatusUnauthorized && body["error"] == "stale_timestamp" {
			if serverTime, ok := body["server_time"].(float64); ok && attempt == 0 {
				offset = time.Unix(int64(serverTime), 0).Sub(d.clock())

				continue
			}

			return nil, ErrStaleTimestamp
		}

		return nil, httpError(status, body)
	}

	return nil, ErrStaleTimestamp
}

// VerifyResponse verifies a response to a signed request the way the app does, returning its claims. The method, URL
// and nonce are those of the request it answers, and now is the device time, corrected by any measured offset.
func (d *Device) VerifyResponse(typ string, status int, header http.Header, data []byte, method, requestURL, nonce string, now time.Time) (map[string]any, error) {
	claims, err := verifyResponse(d.ServerKey, d.ServerKeyID, typ, status, header, data)
	if err != nil {
		return nil, err
	}

	if err = checkClaims(claims, d.BaseURL, d.Username, d.DeviceID, method, requestURL, nonce, now); err != nil {
		return nil, err
	}

	return claims, nil
}

func unverified(reason string) error {
	return fmt.Errorf("%w: %s", ErrUnverified, reason)
}

func decodeResponse(typ string, status int, header http.Header, data []byte) (jose map[string]any, decoded [][]byte, parts []string, err error) {
	if status != http.StatusOK {
		return nil, nil, nil, unverified("status")
	}

	if mediaType, _, err := mime.ParseMediaType(header.Get("Content-Type")); err != nil || !strings.EqualFold(mediaType, "application/"+typ) {
		return nil, nil, nil, unverified("content type")
	}

	parts = strings.Split(string(data), ".")
	if len(parts) != 3 {
		return nil, nil, nil, unverified("token shape")
	}

	decoded = make([][]byte, 3)

	for i, part := range parts {
		if decoded[i], err = base64.RawURLEncoding.Strict().DecodeString(part); err != nil || part == "" {
			return nil, nil, nil, unverified("token encoding")
		}
	}

	if err = json.Unmarshal(decoded[0], &jose); err != nil || jose == nil {
		return nil, nil, nil, unverified("header")
	}

	if _, ok := jose["crit"]; ok {
		return nil, nil, nil, unverified("crit")
	}

	return jose, decoded, parts, nil
}

func verifyResponse(key *PublicKey, kid, typ string, status int, header http.Header, data []byte) (map[string]any, error) {
	jose, decoded, parts, err := decodeResponse(typ, status, header, data)
	if err != nil {
		return nil, err
	}

	if key == nil || jose["alg"] != key.Algorithm() || jose["typ"] != typ || jose["kid"] != kid {
		return nil, unverified("header")
	}

	if !key.verify(parts[0]+"."+parts[1], decoded[2]) {
		return nil, unverified("signature")
	}

	var claims map[string]any

	if err = json.Unmarshal(decoded[1], &claims); err != nil || claims == nil {
		return nil, unverified("payload")
	}

	return claims, nil
}

//nolint:gocyclo
func checkClaims(claims map[string]any, baseURL, username, deviceID, method, requestURL, nonce string, now time.Time) error {
	origin, err := responseOrigin(baseURL)
	if err != nil {
		return unverified("origin")
	}

	iat, okIAT := integer(claims["iat"])
	exp, okEXP := integer(claims["exp"])
	jti, _ := claims["jti"].(string)
	unix := now.Unix()

	switch {
	case claims["iss"] != origin:
		return unverified("iss")
	case claims["sub"] != username:
		return unverified("sub")
	case claims["aud"] != deviceID:
		return unverified("aud")
	case !okIAT || iat > unix+responseSkew:
		return unverified("iat")
	case !okEXP || exp <= iat || exp-iat > responseMaxLifespan || exp < unix-responseSkew:
		return unverified("exp")
	case !reID.MatchString(jti):
		return unverified("jti")
	case claims["htm"] != strings.ToUpper(method):
		return unverified("htm")
	case claims["htu"] != requestURL:
		return unverified("htu")
	}

	if nonce != "" && claims["request_nonce"] != nonce {
		return unverified("request_nonce")
	}

	return nil
}

// JWKThumbprint returns the RFC 7638 SHA-256 thumbprint of a P-256 public key.
func JWKThumbprint(key *ecdsa.PublicKey) string {
	uncompressed, err := key.Bytes()
	if err != nil || len(uncompressed) != 65 {
		return ""
	}

	h := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"` + base64.RawURLEncoding.EncodeToString(uncompressed[1:33]) + `","y":"` + base64.RawURLEncoding.EncodeToString(uncompressed[33:]) + `"}`))

	return base64.RawURLEncoding.EncodeToString(h[:])
}

func responseOrigin(baseURL string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}

	if u.Scheme == "" || u.Host == "" {
		return "", ErrInvalidResponse
	}

	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host), nil
}

func integer(v any) (int64, bool) {
	f, ok := v.(float64)
	if !ok || f != float64(int64(f)) {
		return 0, false
	}

	return int64(f), true
}

func httpError(status int, body map[string]any) error {
	e := &HTTPError{Status: status, Code: fmt.Sprintf("HTTP %d", status)}

	if code, ok := body["error"].(string); ok {
		e.Code = code
	}

	if serverTime, ok := body["server_time"].(float64); ok {
		e.ServerTime = int64(serverTime)
	}

	return e
}

func newVerifier() (verifier, codeChallenge string, err error) {
	b := make([]byte, 32)

	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}

	verifier = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(verifier))

	return verifier, base64.RawURLEncoding.EncodeToString(h[:]), nil
}

func thumbprint(spki []byte) string {
	h := sha256.Sum256(spki)

	return base64.RawURLEncoding.EncodeToString(h[:])
}

func b64(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

// NormalizeNonce returns the nonce as the app signs it: upper case with every whitespace character removed.
func NormalizeNonce(nonce string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}

		return r
	}, nonce))
}

// isNonce reports whether the normalized nonce is valid for its length: decimal digits for a length of 2 to 4, and the
// Crockford base32 alphabet, which omits I, L, O, and U, for a length of 5 to 8.
func isNonce(nonce string, length int) bool {
	alphabet := "0123456789"

	if length > 4 {
		alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	}

	if len(nonce) != length {
		return false
	}

	for _, r := range nonce {
		if !strings.ContainsRune(alphabet, r) {
			return false
		}
	}

	return true
}

func withinBase(baseURL, candidate string) bool {
	base := strings.TrimRight(baseURL, "/")

	if candidate == base {
		return true
	}

	if !strings.HasPrefix(candidate, base+"/") {
		return false
	}

	remainder := candidate[len(base):]

	if !reRemainder.MatchString(remainder) {
		return false
	}

	path, _, _ := strings.Cut(remainder, "?")

	for _, seg := range strings.Split(path[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}

	return true
}

func str(body map[string]any, key string) (string, error) {
	v, ok := body[key].(string)
	if !ok || v == "" {
		return "", fmt.Errorf("%w: %s", ErrInvalidResponse, key)
	}

	return v, nil
}

func match(body map[string]any, key string, re *regexp.Regexp) (string, error) {
	v, ok := body[key].(string)
	if !ok || !re.MatchString(v) {
		return "", fmt.Errorf("%w: %s", ErrInvalidResponse, key)
	}

	return v, nil
}

func num(body map[string]any, key string) (int64, error) {
	v, ok := body[key].(float64)
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrInvalidResponse, key)
	}

	return int64(v), nil
}

func approvalCheckMinimum(body map[string]any) (string, error) {
	minimum, err := str(body, "approval_check_minimum")
	if err != nil {
		return "", err
	}

	switch minimum {
	case ApprovalCheckNone, ApprovalCheckReauthentication, ApprovalCheckBiometrics:
		return minimum, nil
	default:
		return "", fmt.Errorf("%w: approval_check_minimum", ErrInvalidResponse)
	}
}

func boolean(body map[string]any, key string) (bool, error) {
	v, ok := body[key].(bool)
	if !ok {
		return false, fmt.Errorf("%w: %s", ErrInvalidResponse, key)
	}

	return v, nil
}

func details(c map[string]any) (map[string]any, error) {
	result := map[string]any{}

	raw, ok := c["details"]
	if !ok {
		return result, nil
	}

	values, ok := raw.(map[string]any)
	if !ok {
		return nil, ErrInvalidResponse
	}

	for _, k := range []string{"portal_url", "requested_url", "remote_ip", "user_agent"} {
		if v, ok := values[k].(string); ok {
			result[k] = v
		}
	}

	if v, ok := values["requested_at"].(float64); ok {
		result["requested_at"] = v
	}

	return result, nil
}

func nonceLength(body map[string]any) (int, error) {
	v, ok := body["nonce_length"].(float64)
	if !ok || v != float64(int(v)) || (v != 0 && (v < 2 || v > 8)) {
		return 0, fmt.Errorf("%w: nonce_length", ErrInvalidResponse)
	}

	return int(v), nil
}

func nonceModes(body map[string]any) ([]string, error) {
	raw, ok := body["nonce_modes"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: nonce_modes", ErrInvalidResponse)
	}

	modes := make([]string, 0, len(raw))

	for _, v := range raw {
		mode, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%w: nonce_modes", ErrInvalidResponse)
		}

		modes = append(modes, mode)
	}

	if !slices.Contains(modes, NonceModeNumber) {
		return nil, fmt.Errorf("%w: nonce_modes", ErrInvalidResponse)
	}

	return modes, nil
}

func deviceNonceMode(body map[string]any) (mode string, modes []string, err error) {
	if modes, err = nonceModes(body); err != nil {
		return "", nil, err
	}

	if mode, _ = body["nonce_mode"].(string); !slices.Contains(modes, mode) {
		return "", nil, fmt.Errorf("%w: nonce_mode", ErrInvalidResponse)
	}

	return mode, modes, nil
}

func pictures(c map[string]any) ([]int, error) {
	raw, ok := c["pictures"].([]any)
	if !ok || len(raw) != pictureChoices {
		return nil, fmt.Errorf("%w: pictures", ErrInvalidResponse)
	}

	result := make([]int, 0, len(raw))

	for _, v := range raw {
		f, ok := v.(float64)
		if !ok || f != float64(int(f)) || f < 0 || f >= pictureSetSize || slices.Contains(result, int(f)) {
			return nil, fmt.Errorf("%w: pictures", ErrInvalidResponse)
		}

		result = append(result, int(f))
	}

	return result, nil
}

// PictureNonce returns the picture nonce of the picked pictures: their indexes in ascending order, each as two decimal
// digits.
func PictureNonce(picks []int) string {
	sorted := slices.Clone(picks)

	slices.Sort(sorted)

	var b strings.Builder

	for _, pick := range sorted {
		_, _ = fmt.Fprintf(&b, "%02d", pick)
	}

	return b.String()
}

func isPictureNonce(nonce string, offered []int) bool {
	if len(nonce) != picturePicks*2 {
		return false
	}

	previous := -1

	for i := 0; i < len(nonce); i += 2 {
		pick, err := strconv.Atoi(nonce[i : i+2])
		if err != nil || nonce[i] < '0' || nonce[i] > '9' || pick <= previous || !slices.Contains(offered, pick) {
			return false
		}

		previous = pick
	}

	return true
}
