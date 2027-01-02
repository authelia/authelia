// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"bytes"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinylib/msgp/msgp"

	"github.com/authelia/authelia/v4/internal/authorization"
)

// msgpCodec is the set of msgp methods every generated type implements.
type msgpCodec interface {
	msgp.Marshaler
	msgp.Unmarshaler
	msgp.Encodable
	msgp.Decodable
	msgp.Sizer
}

var msgpPopulatedTime = time.Unix(1700000000, 123456789).UTC()

func newMsgpPopulatedWebAuthn() *WebAuthn {
	return &WebAuthn{
		SessionData: &webauthn.SessionData{
			Challenge:                 "a-challenge",
			RelyingPartyID:            "example.com",
			Origin:                    "https://auth.example.com",
			UserID:                    []byte("user-id"),
			AllowedCredentialIDs:      [][]byte{[]byte("credential-one"), []byte("credential-two")},
			Expires:                   msgpPopulatedTime,
			UserVerification:          protocol.VerificationRequired,
			Mediation:                 protocol.CredentialMediationRequirement("conditional"),
			AuthorizeUVInitialization: true,
		},
		Description: "a security key",
	}
}

func newMsgpPopulatedTOTP() *TOTP {
	return &TOTP{
		Issuer:    "Authelia",
		Algorithm: "SHA256",
		Digits:    8,
		Period:    60,
		Secret:    "JBSWY3DPEHPK3PXP",
		Expires:   msgpPopulatedTime,
	}
}

func newMsgpPopulatedUserSession() UserSession {
	return UserSession{
		CookieDomain:      "example.com",
		PublicID:          "public-identifier",
		CSRF:              []byte("csrf-secret"),
		RemoteNetwork:     net.ParseIP("192.0.2.1"),
		RemoteNetworkBits: 24,
		Username:          "john",
		KeepMeLoggedIn:    true,
		LastActivity:      1700000001,
		Expires:           1700003600,

		FirstFactorAuthnTimestamp:            1700000002,
		SecondFactorAuthnTimestamp:           1700000003,
		SecondFactorPossessionAuthnTimestamp: 1700000004,

		AuthenticationMethodRefs: authorization.AuthenticationMethodsReferences{
			KnowledgeBasedAuthentication: true,
			UsernameAndPassword:          true,
			TOTP:                         true,
			Duo:                          true,
			WebAuthn:                     true,
			WebAuthnHardware:             true,
			WebAuthnSoftware:             true,
			WebAuthnUserPresence:         true,
			WebAuthnUserVerified:         true,
			RecoveryCode:                 true,
			FederatedIdentity:            true,
			Extra:                        []string{"custom-one", "custom-two"},
		},

		WebAuthn:            newMsgpPopulatedWebAuthn(),
		WebAuthnConditional: newMsgpPopulatedWebAuthn(),
		TOTP:                newMsgpPopulatedTOTP(),

		PasswordResetUsername:          new("john"),
		PasswordResetAction:            "reset",
		PasswordChangeRequiredUsername: new("john"),

		RefreshTTL: msgpPopulatedTime,

		Elevations: Elevations{
			User:  &Elevation{ID: 1, RemoteIP: net.ParseIP("192.0.2.1"), Expires: msgpPopulatedTime},
			Admin: &Elevation{ID: 2, RemoteIP: net.ParseIP("2001:db8::1"), Expires: msgpPopulatedTime},
		},

		ExternalIdentity: &ExternalIdentityFlow{
			Provider:       "provider",
			State:          "state",
			Nonce:          "nonce",
			CodeVerifier:   "code-verifier",
			Handle:         "handle",
			Language:       "en",
			TargetURL:      "https://app.example.com/",
			RequestMethod:  "GET",
			KeepMeLoggedIn: true,
			Expires:        msgpPopulatedTime,
			FlowID:         "flow-id",
			Flow:           "flow",
			SubFlow:        "sub-flow",
			UserCode:       "user-code",
		},

		ExternalIdentityPending: &ExternalIdentityPending{
			Provider:       "provider",
			Type:           "oidc",
			Issuer:         "https://issuer.example.com",
			Subject:        "subject",
			RemoteUsername: "remote-john",
			DisplayName:    "John",
			Email:          "john@example.com",
			Expires:        msgpPopulatedTime,
		},
	}
}

// testMsgpRoundTrip ensures a populated value survives both the byte and the stream encoders, and that the decoded
// value encodes to exactly the same bytes.
func testMsgpRoundTrip[T any, P interface {
	*T
	msgpCodec
}](t *testing.T, value T) {
	t.Helper()

	encoded := P(&value)

	bts, err := encoded.MarshalMsg(nil)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, encoded.Msgsize(), len(bts))

	var decoded T

	left, err := P(&decoded).UnmarshalMsg(bts)
	require.NoError(t, err)
	assert.Empty(t, left)

	again, err := P(&decoded).MarshalMsg(nil)
	require.NoError(t, err)
	assert.Equal(t, bts, again)

	left, err = msgp.Skip(bts)
	require.NoError(t, err)
	assert.Empty(t, left)

	var buf bytes.Buffer

	writer := msgp.NewWriter(&buf)
	require.NoError(t, encoded.EncodeMsg(writer))
	require.NoError(t, writer.Flush())

	var streamed T

	require.NoError(t, P(&streamed).DecodeMsg(msgp.NewReader(&buf)))

	streamedBytes, err := P(&streamed).MarshalMsg(nil)
	require.NoError(t, err)
	assert.Equal(t, bts, streamedBytes)
}

// testMsgpTruncated ensures every strict prefix of a valid encoding is rejected, by both decoders.
func testMsgpTruncated[T any, P interface {
	*T
	msgpCodec
}](t *testing.T, value T) {
	t.Helper()

	bts, err := P(&value).MarshalMsg(nil)
	require.NoError(t, err)

	for i := range len(bts) {
		var v T

		_, err = P(&v).UnmarshalMsg(bts[:i])
		assert.Errorf(t, err, "UnmarshalMsg should fail on a %d byte prefix", i)

		var w T

		err = P(&w).DecodeMsg(msgp.NewReader(bytes.NewReader(bts[:i])))
		assert.Errorf(t, err, "DecodeMsg should fail on a %d byte prefix", i)
	}
}

// testMsgpVariants runs fn against the populated value, and against a copy of it for every field with that field
// zeroed in turn, so the branches which are only taken when a field is absent or empty are exercised too.
func testMsgpVariants[T any](t *testing.T, value T, fn func(t *testing.T, value T)) {
	t.Helper()

	t.Run("Populated", func(t *testing.T) {
		fn(t, value)
	})

	rv := reflect.TypeOf(value)

	for i := range rv.NumField() {
		variant := value

		reflect.ValueOf(&variant).Elem().Field(i).SetZero()

		t.Run("Zero"+rv.Field(i).Name, func(t *testing.T) {
			fn(t, variant)
		})
	}
}

// msgpFailingWriter is an io.Writer which fails every write once it has accepted the configured number of bytes.
type msgpFailingWriter struct {
	remaining int
}

func (w *msgpFailingWriter) Write(p []byte) (n int, err error) {
	if len(p) > w.remaining {
		n = w.remaining
		w.remaining = 0

		return n, errors.New("failing writer")
	}

	w.remaining -= len(p)

	return len(p), nil
}

// testMsgpWriteFailures ensures the stream encoder reports a failure of the underlying writer at every byte offset.
func testMsgpWriteFailures[T any, P interface {
	*T
	msgpCodec
}](t *testing.T, value T) {
	t.Helper()

	bts, err := P(&value).MarshalMsg(nil)
	require.NoError(t, err)

	for i := range len(bts) {
		// The smallest buffer forces the writer to be reached during EncodeMsg, and Flush surfaces the rest.
		writer := msgp.NewWriterSize(&msgpFailingWriter{remaining: i}, 0)

		err = P(&value).EncodeMsg(writer)
		if err == nil {
			err = writer.Flush()
		}

		assert.Errorf(t, err, "EncodeMsg should fail when the writer fails after %d bytes", i)
	}
}

// testMsgpAll runs the round trip, truncation, and write failure checks against the populated value and its variants.
func testMsgpAll[T any, P interface {
	*T
	msgpCodec
}](t *testing.T, value T) {
	t.Helper()

	testMsgpVariants(t, value, func(t *testing.T, value T) {
		testMsgpRoundTrip[T, P](t, value)
		testMsgpTruncated[T, P](t, value)
		testMsgpWriteFailures[T, P](t, value)
	})
}

// testMsgpFields ensures every field of a generated type rejects a value of an incompatible type, and that unknown keys
// are skipped without error.
func testMsgpFields[T any, P interface {
	*T
	msgpCodec
}](t *testing.T, keys ...string) {
	t.Helper()

	var v T

	_, err := P(&v).UnmarshalMsg(msgp.AppendString(nil, "not-a-map"))
	assert.Error(t, err)

	unknown := msgp.AppendMapHeader(nil, 1)
	unknown = msgp.AppendString(unknown, "zz-unknown")
	unknown = msgp.AppendInt(unknown, 1)

	_, err = P(&v).UnmarshalMsg(unknown)
	assert.NoError(t, err)

	values := [][]byte{
		msgp.AppendNil(nil),
		msgp.AppendString(nil, "not-the-right-type"),
		msgp.AppendInt(nil, 1),
	}

	for _, key := range keys {
		failed := false

		for _, value := range values {
			b := msgp.AppendMapHeader(nil, 1)
			b = msgp.AppendString(b, key)
			b = append(b, value...)

			var w T

			if _, err = P(&w).UnmarshalMsg(b); err != nil {
				failed = true
			}
		}

		assert.Truef(t, failed, "field %q should reject a value of an incompatible type", key)
	}
}

func TestMsgpPopulatedUserSession(t *testing.T) {
	value := newMsgpPopulatedUserSession()

	testMsgpAll(t, value)
	testMsgpFields[UserSession](t,
		"d", "p", "csrf", "ip", "ipb", "u", "r", "act", "x", "ffa", "mfa", "mfap", "amr", "wa", "wac", "otp",
		"pru", "pra", "pcru", "ttl", "e", "eid", "eidp",
	)
}

func TestMsgpPopulatedUserSessionWithoutOptionalState(t *testing.T) {
	value := UserSession{
		CookieDomain: "example.com",
		PublicID:     "public-identifier",
		Username:     "john",
		RefreshTTL:   msgpPopulatedTime,
	}

	testMsgpRoundTrip(t, value)
}

func TestMsgpPopulatedWebAuthn(t *testing.T) {
	value := newMsgpPopulatedWebAuthn()

	testMsgpAll(t, *value)
	testMsgpFields[WebAuthn](t, "SessionData", "desc")
}

func TestMsgpPopulatedElevations(t *testing.T) {
	value := Elevations{
		User:  &Elevation{ID: 1, RemoteIP: net.ParseIP("192.0.2.1"), Expires: msgpPopulatedTime},
		Admin: &Elevation{ID: 2, RemoteIP: net.ParseIP("192.0.2.2"), Expires: msgpPopulatedTime},
	}

	testMsgpAll(t, value)
	testMsgpFields[Elevations](t, "u", "a")
}

func TestMsgpPopulatedElevation(t *testing.T) {
	value := Elevation{ID: 3, RemoteIP: net.ParseIP("2001:db8::3"), Expires: msgpPopulatedTime}

	testMsgpAll(t, value)
	testMsgpFields[Elevation](t, "id", "ip", "exp")
}

func TestMsgpPopulatedTOTP(t *testing.T) {
	value := *newMsgpPopulatedTOTP()

	testMsgpAll(t, value)
	testMsgpFields[TOTP](t, "iss", "alg", "n", "t", "k", "exp")
}

func TestMsgpPopulatedMessagePackAMR(t *testing.T) {
	value := MessagePackAMR{
		KnowledgeBasedAuthentication: true,
		UsernameAndPassword:          true,
		TOTP:                         true,
		Duo:                          true,
		WebAuthn:                     true,
		WebAuthnHardware:             true,
		WebAuthnSoftware:             true,
		WebAuthnUserPresence:         true,
		WebAuthnUserVerified:         true,
		RecoveryCode:                 true,
		FederatedIdentity:            true,
		Extra:                        []string{"extra-one", "extra-two"},
	}

	testMsgpAll(t, value)
	testMsgpFields[MessagePackAMR](t,
		"kba", "pwd", "otp", "duo", "wa", "hwk", "swk", "up", "uv", "rc", "fed", "extra",
	)
}

func TestMsgpPopulatedExternalIdentityFlow(t *testing.T) {
	value := *newMsgpPopulatedUserSession().ExternalIdentity

	testMsgpAll(t, value)
	testMsgpFields[ExternalIdentityFlow](t,
		"p", "s", "n", "cv", "h", "l", "t", "m", "r", "exp", "fid", "f", "sf", "uc",
	)
}

func TestMsgpPopulatedExternalIdentityPending(t *testing.T) {
	value := *newMsgpPopulatedUserSession().ExternalIdentityPending

	testMsgpAll(t, value)
	testMsgpFields[ExternalIdentityPending](t, "p", "typ", "iss", "sub", "u", "dn", "e", "exp")
}
