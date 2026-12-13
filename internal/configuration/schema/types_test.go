// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package schema

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-crypt/crypt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"

	"github.com/authelia/jsonschema"
)

func TestPasswordDigest_MarshalYAML(t *testing.T) {
	type Example struct {
		Value    bool            `yaml:"value"`
		Password *PasswordDigest `yaml:"password,omitempty"`
	}

	password, err := crypt.Decode("$pbkdf2-sha256$310000$C./EitMdCemqoluAK4Kapw$TTb4uTnL09mJsfbVnypCzJjGvICiiqO56i8VlU5zx6Q")
	require.NoError(t, err)

	testCases := []struct {
		name     string
		have     Example
		expected string
	}{
		{
			"ShouldMarshalValue",
			Example{
				Password: &PasswordDigest{
					Digest: password,
				},
			},
			"value: false\npassword: $pbkdf2-sha256$310000$C./EitMdCemqoluAK4Kapw$TTb4uTnL09mJsfbVnypCzJjGvICiiqO56i8VlU5zx6Q\n",
		},
		{
			"ShouldOmitValue",
			Example{
				Password: nil,
			},
			"value: false\n",
		},
		{
			"ShouldOmitValueNil",
			Example{
				Password: &PasswordDigest{},
			},
			"value: false\npassword: null\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := yaml.Marshal(tc.have)
			require.NoError(t, err)

			assert.Equal(t, tc.expected, string(data))
		})
	}
}

func TestPasswordDigest_UnmarshalYAML(t *testing.T) {
	type Example struct {
		Password *PasswordDigest `yaml:"password,omitempty"`
	}

	password, err := crypt.Decode("$pbkdf2-sha256$310000$C./EitMdCemqoluAK4Kapw$TTb4uTnL09mJsfbVnypCzJjGvICiiqO56i8VlU5zx6Q")
	require.NoError(t, err)

	testCases := []struct {
		name     string
		have     string
		expected Example
		err      string
	}{
		{
			"ShouldUnmarshalValue",
			"password: $pbkdf2-sha256$310000$C./EitMdCemqoluAK4Kapw$TTb4uTnL09mJsfbVnypCzJjGvICiiqO56i8VlU5zx6Q\n",
			Example{
				Password: &PasswordDigest{
					Digest: password,
				},
			},
			"",
		},
		{
			"ShouldErrUnmarshalValue",
			"password: $p-sha256$310000$C./EitMdCemqoluAK4Kapw$TTb4uTnL09mJsfbVnypCzJjGvICiiqO56i8VlU5zx6Q\n",
			Example{},
			"yaml: construct errors: line 1: provided encoded hash has an invalid identifier: the identifier 'p-sha256' is unknown to the decoder",
		},
		{
			"ShouldErrUnmarshalValueType",
			"password: 1\n",
			Example{},
			"yaml: construct errors: line 1: provided encoded hash has an invalid format: the digest doesn't begin with the delimiter '$' and is not one of the other understood formats",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := Example{}

			err = yaml.Unmarshal([]byte(tc.have), &actual)

			if tc.err == "" {
				require.NoError(t, yaml.Unmarshal([]byte(tc.have), &actual))
				assert.Equal(t, tc.expected, actual)
			} else {
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestNewTLSVersion(t *testing.T) {
	testCases := []struct {
		name     string
		have     string
		expected *TLSVersion
		err      string
	}{
		{
			"ShouldParseTLS1.3",
			"TLS1.3",
			&TLSVersion{Value: tls.VersionTLS13},
			"",
		},
		{
			"ShouldParseTLS_1.3",
			"TLS 1.3",
			&TLSVersion{Value: tls.VersionTLS13},
			"",
		},
		{
			"ShouldParse1.3",
			"1.3",
			&TLSVersion{Value: tls.VersionTLS13},
			"",
		},
		{
			"ShouldParseTLS1.2",
			"TLS1.2",
			&TLSVersion{Value: tls.VersionTLS12},
			"",
		},
		{
			"ShouldParseTLS_1.2",
			"TLS 1.2",
			&TLSVersion{Value: tls.VersionTLS12},
			"",
		},
		{
			"ShouldParse1.2",
			"1.2",
			&TLSVersion{Value: tls.VersionTLS12},
			"",
		},
		{
			"ShouldParseTLS1.1",
			"TLS1.1",
			&TLSVersion{Value: tls.VersionTLS11},
			"",
		},
		{
			"ShouldParseTLS_1.1",
			"TLS 1.1",
			&TLSVersion{Value: tls.VersionTLS11},
			"",
		},
		{
			"ShouldParse1.1",
			"1.1",
			&TLSVersion{Value: tls.VersionTLS11},
			"",
		},
		{
			"ShouldParseTLS1.0",
			"TLS1.0",
			&TLSVersion{Value: tls.VersionTLS10},
			"",
		},
		{
			"ShouldParseTLS_1.0",
			"TLS 1.0",
			&TLSVersion{Value: tls.VersionTLS10},
			"",
		},
		{
			"ShouldParse1.0",
			"1.0",
			&TLSVersion{Value: tls.VersionTLS10},
			"",
		},
		{
			"ShouldParseSSL3.0",
			"SSL3.0",
			&TLSVersion{Value: tls.VersionSSL30}, //nolint:staticcheck
			"",
		},
		{
			"ShouldParseSSLv3",
			"SSLv3",
			&TLSVersion{Value: tls.VersionSSL30}, //nolint:staticcheck
			"",
		},
		{
			"ShouldNotParse3.0",
			"3.0",
			nil,
			"supplied tls version isn't supported",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, theError := NewTLSVersion(tc.have)

			if tc.err == "" {
				assert.NoError(t, theError)
				assert.Equal(t, tc.expected, actual)
			} else {
				assert.EqualError(t, theError, tc.err)
				assert.Nil(t, actual)
			}
		})
	}
}

func TestTLSVersion_Functions(t *testing.T) {
	type expected struct {
		min, max uint16
		str      string
	}

	testCases := []struct {
		name     string
		have     *TLSVersion
		expected expected
	}{
		{
			"ShouldReturnCorrectValuesNotConfigured",
			&TLSVersion{},
			expected{
				tls.VersionTLS12,
				tls.VersionTLS13,
				"",
			},
		},
		{
			"ShouldReturnCorrectValueTLS1.3",
			&TLSVersion{Value: tls.VersionTLS13},
			expected{
				tls.VersionTLS13,
				tls.VersionTLS13,
				"TLS 1.3",
			},
		},
		{
			"ShouldReturnCorrectValueTLS1.2",
			&TLSVersion{Value: tls.VersionTLS12},
			expected{
				tls.VersionTLS12,
				tls.VersionTLS12,
				"TLS 1.2",
			},
		},
		{
			"ShouldReturnCorrectValueTLS1.1",
			&TLSVersion{Value: tls.VersionTLS11},
			expected{
				tls.VersionTLS11,
				tls.VersionTLS11,
				"TLS 1.1",
			},
		},
		{
			"ShouldReturnCorrectValueTLS1.0",
			&TLSVersion{Value: tls.VersionTLS10},
			expected{
				tls.VersionTLS10,
				tls.VersionTLS10,
				"TLS 1.0",
			},
		},
		{
			"ShouldReturnCorrectValueSSL3.0",
			&TLSVersion{Value: tls.VersionSSL30}, //nolint:staticcheck
			expected{
				tls.VersionSSL30, //nolint:staticcheck
				tls.VersionSSL30, //nolint:staticcheck
				"SSLv3",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected.min, tc.have.MinVersion())
			assert.Equal(t, tc.expected.max, tc.have.MaxVersion())
			assert.Equal(t, tc.expected.str, tc.have.String())
		})
	}
}

func TestNewX509CertificateChain(t *testing.T) {
	testCases := []struct {
		name             string
		have             string
		thumbprintSHA256 string
		err              string
	}{
		{"ShouldParseCertificate", x509CertificateRSA2048,
			"68a0522fba5df4ec95206ea7f0851f59255617f7abccf42cb1ccc224273ffcfe", ""},
		{"ShouldParseCertificateChain", x509CertificateRSA2048 + "\n" + x509CACertificateRSA2048,
			"68a0522fba5df4ec95206ea7f0851f59255617f7abccf42cb1ccc224273ffcfe", ""},
		{"ShouldNotParseInvalidCertificate", x509CertificateRSAInvalid, "",
			"the PEM data chain contains an invalid certificate: x509: malformed certificate"},
		{"ShouldNotParseInvalidCertificateBlock", x509CertificateRSAInvalidBlock, "", "invalid PEM block"},
		{"ShouldNotParsePrivateKey", x509PrivateKeyRSA2048, "",
			"the PEM data chain contains a PRIVATE KEY but only certificates are expected"},
		{"ShouldNotParseEmptyPEMBlock", x509CertificateEmpty, "", "invalid PEM block"},
		{"ShouldNotParseEmptyData", "", "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := NewX509CertificateChain(tc.have)

			switch len(tc.err) {
			case 0:
				switch len(tc.have) {
				case 0:
					assert.Nil(t, actual)
				default:
					assert.NotNil(t, actual)
					assert.Equal(t, tc.thumbprintSHA256, fmt.Sprintf("%x", actual.Thumbprint(crypto.SHA256)))
					assert.True(t, actual.HasCertificates())
					assert.NotNil(t, actual.Leaf())
					assert.NotNil(t, actual.CertificatesRaw())
				}

				assert.NoError(t, err)
			default:
				assert.Nil(t, actual)
				assert.EqualError(t, err, tc.err)
			}
		})
	}
}

func TestTX509CertificateChain_EncodePEM(t *testing.T) {
	testCases := []struct {
		name string
		have string
	}{
		{
			"ShouldEncodeSingle",
			x509CertificateRSA2048,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			have, err := NewX509CertificateChain(tc.have)

			require.NoError(t, err)
			require.NotNil(t, have)

			actual, err := have.EncodePEM()
			assert.NoError(t, err)

			assert.Equal(t, tc.have, string(actual))
		})
	}
}

func TestX509CertificateChain_Empty(t *testing.T) {
	have := &X509CertificateChain{}

	assert.Nil(t, have.Leaf())
	assert.Nil(t, have.CertificatesRaw())

	encoded, err := have.EncodePEM()

	assert.Nil(t, encoded)
	assert.Nil(t, err)
}

func TestNewX509CertificateChainFromCerts(t *testing.T) {
	have := NewX509CertificateChainFromCerts(nil)
	assert.NotNil(t, have)
}

func TestX509CertificateChain(t *testing.T) {
	chain := &X509CertificateChain{}

	assert.Nil(t, chain.Thumbprint(crypto.SHA256))
	assert.False(t, chain.HasCertificates())
	assert.Len(t, chain.Certificates(), 0)

	assert.False(t, chain.Equal(nil))
	assert.False(t, chain.Equal(&x509.Certificate{}))

	assert.False(t, chain.EqualKey(nil))
	assert.False(t, chain.EqualKey(&rsa.PrivateKey{}))

	cert := MustParseCertificate(x509CertificateRSA4096)
	cacert := MustParseCertificate(x509CACertificateRSA4096)

	chain = MustParseX509CertificateChain(x509CertificateRSA4096 + "\n" + x509CACertificateRSA4096)
	key := MustParsePKCS8RSAPrivateKey(x509PrivateKeyRSA4096)

	thumbprint := chain.Thumbprint(crypto.SHA256)
	assert.NotNil(t, thumbprint)
	assert.Equal(t, "2d1e64e9dd3d3ebd352e1e4a86f4584745f4e2d83e4011efadd43bc078a1e78b", fmt.Sprintf("%x", thumbprint))

	assert.True(t, chain.Equal(cert))
	assert.False(t, chain.Equal(cacert))
	assert.True(t, chain.EqualKey(key))

	assert.NoError(t, chain.Validate())

	chain = MustParseX509CertificateChain(x509CertificateRSA1024 + "\n" + x509CertificateRSA1024)
	assert.EqualError(t, chain.Validate(), "certificate #1 in chain is not signed properly by certificate #2 in chain: x509: invalid signature: parent certificate cannot sign this kind of certificate")

	chain = MustParseX509CertificateChain(x509CertificateRSAExpired + "\n" + x509CACertificateRSAExpired)

	err := chain.Validate()
	require.NotNil(t, err)
	assert.Regexp(t, regexp.MustCompile(`^certificate #1 in chain is invalid after 31536000 but the time is \d+$`), err.Error())

	chain = MustParseX509CertificateChain(x509CertificateRSANotBefore + "\n" + x509CACertificateRSANotBefore)

	err = chain.Validate()
	require.NotNil(t, err)
	assert.Regexp(t, regexp.MustCompile(`^certificate #1 in chain is invalid before 13569465600 but the time is \d+$`), err.Error())
}

func TestPasswordDigest_IsPlainText(t *testing.T) {
	testCases := []struct {
		name              string
		input             string
		decode            bool
		expectedPlainText bool
		expectedValue     string
		expectedErr       string
	}{
		{
			"ShouldReturnTrueForPlainText",
			"$plaintext$exam",
			true,
			true,
			"exam",
			"",
		},
		{
			"ShouldReturnFalseForNilDigest",
			"",
			false,
			false,
			"",
			"error: nil value",
		},
		{
			"ShouldReturnFalseForPBKDF2",
			"$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
			true,
			false,
			"",
			"error: digest isn't plaintext",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var digest *PasswordDigest

			if tc.decode {
				var err error

				digest, err = DecodePasswordDigest(tc.input)
				assert.NoError(t, err)
			} else {
				digest = &PasswordDigest{}
			}

			assert.Equal(t, tc.expectedPlainText, digest.IsPlainText())

			value, err := digest.GetPlainTextValue()

			if tc.expectedErr != "" {
				assert.Nil(t, value)
				assert.EqualError(t, err, tc.expectedErr)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectedValue, string(value))
			}
		})
	}
}

func TestPasswordDigest_PlainText(t *testing.T) {
	testCases := []struct {
		name       string
		input      string
		decode     bool
		expectedOK bool
	}{
		{
			"ShouldReturnPlainTextDigest",
			"$plaintext$exam",
			true,
			true,
		},
		{
			"ShouldReturnFalseForNilDigest",
			"",
			false,
			false,
		},
		{
			"ShouldReturnFalseForNonPlainText",
			"$pbkdf2-sha512$310000$c8p78n7pUMln0jzvd4aK4Q$JNRBzwAo0ek5qKn50cFzzvE9RXV88h1wJn5KGiHrD0YKtZaR/nCb2CJPOsKaPK0hjf.9yHxzQGZziziccp6Yng",
			true,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var digest *PasswordDigest

			if tc.decode {
				var err error

				digest, err = DecodePasswordDigest(tc.input)
				require.NoError(t, err)
			} else {
				digest = &PasswordDigest{}
			}

			v, ok := digest.PlainText()

			assert.Equal(t, tc.expectedOK, ok)

			if tc.expectedOK {
				assert.NotNil(t, v)
			} else {
				assert.Nil(t, v)
			}
		})
	}
}

func TestJSONSchema(t *testing.T) {
	testCases := []customSchemaImpl{
		&Address{},
		&AddressSMTP{},
		&AddressTCP{},
		&AddressLDAP{},
		&AddressUDP{},
		&PasswordDigest{},
		&TLSVersion{},
		&X509CertificateChain{},
		&AccessControlRuleDomains{},
		&AccessControlRuleMethods{},
		&AccessControlRuleRegex{},
		&AccessControlRuleRegexCI{},
		&AccessControlRuleSubjects{},
		&IdentityProvidersOpenIDConnectClientURIs{},
	}

	for _, tc := range testCases {
		t.Run(reflect.TypeOf(tc).String(), func(t *testing.T) {
			assert.NotNil(t, tc.JSONSchema())
		})
	}
}

func TestAccessControlRuleRegexCIToRegexp(t *testing.T) {
	testCases := []struct {
		name     string
		have     AccessControlRuleRegexCI
		expected []regexp.Regexp
	}{
		{
			"ShouldConvertEmpty",
			AccessControlRuleRegexCI{},
			[]regexp.Regexp{},
		},
		{
			"ShouldConvertSingle",
			AccessControlRuleRegexCI{{*regexp.MustCompile(`(?i)^abc\.example\.com$`)}},
			[]regexp.Regexp{*regexp.MustCompile(`(?i)^abc\.example\.com$`)},
		},
		{
			"ShouldConvertMultiplePreservingOrder",
			AccessControlRuleRegexCI{
				{*regexp.MustCompile(`(?i)^abc\.example\.com$`)},
				{*regexp.MustCompile(`(?i)^def\.example\.com$`)},
			},
			[]regexp.Regexp{
				*regexp.MustCompile(`(?i)^abc\.example\.com$`),
				*regexp.MustCompile(`(?i)^def\.example\.com$`),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := tc.have.ToRegexp()

			require.Len(t, result, len(tc.expected))
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestDecodeAlgorithmDigest(t *testing.T) {
	testCases := []struct {
		name        string
		input       string
		expectedErr bool
	}{
		{
			"ShouldDecodeArgon2id",
			"$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM",
			false,
		},
		{
			"ShouldDecodeBcrypt",
			"$2b$12$WApznUPhDubN0oeveSXHp.Uka5bMCMzlTijNPCdUhEVqZBGBMkNKm",
			false,
		},
		{
			"ShouldErrInvalidDigest",
			"not-a-valid-digest",
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			digest, err := DecodeAlgorithmDigest(tc.input)

			if tc.expectedErr {
				assert.Error(t, err)
				assert.Nil(t, digest)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, digest)
			}
		})
	}
}

func TestNewPasswordDigest(t *testing.T) {
	testCases := []struct {
		name          string
		input         string
		expectedValid bool
		expectedPlain bool
	}{
		{
			"ShouldCreateFromAlgorithmDigest",
			"$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM",
			true,
			false,
		},
		{
			"ShouldCreateFromNilDigest",
			"",
			false,
			false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var pd *PasswordDigest

			if tc.input != "" {
				d, err := DecodeAlgorithmDigest(tc.input)
				require.NoError(t, err)

				pd = NewPasswordDigest(d)
			} else {
				pd = NewPasswordDigest(nil)
			}

			assert.NotNil(t, pd)
			assert.Equal(t, tc.expectedValid, pd.Valid())

			if tc.expectedValid {
				assert.Equal(t, tc.expectedPlain, pd.IsPlainText())
			}
		})
	}
}

func TestRefreshIntervalDuration(t *testing.T) {
	testCases := []struct {
		name           string
		duration       RefreshIntervalDuration
		expectedValid  bool
		expectedUpdate bool
		expectedAlways bool
		expectedNever  bool
		expectedValue  time.Duration
	}{
		{
			"ShouldCreateWithDuration",
			NewRefreshIntervalDuration(5 * time.Minute),
			true,
			true,
			false,
			false,
			5 * time.Minute,
		},
		{
			"ShouldCreateAlways",
			NewRefreshIntervalDurationAlways(),
			true,
			false,
			true,
			false,
			time.Duration(0),
		},
		{
			"ShouldCreateNever",
			NewRefreshIntervalDurationNever(),
			true,
			false,
			false,
			true,
			time.Duration(0),
		},
		{
			"ShouldBeInvalidWhenZeroValue",
			RefreshIntervalDuration{},
			false,
			true,
			false,
			false,
			time.Duration(0),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expectedValid, tc.duration.Valid())
			assert.Equal(t, tc.expectedUpdate, tc.duration.Update())
			assert.Equal(t, tc.expectedAlways, tc.duration.Always())
			assert.Equal(t, tc.expectedNever, tc.duration.Never())
			assert.Equal(t, tc.expectedValue, tc.duration.Value())
		})
	}

	t.Run("ShouldReturnJSONSchema", func(t *testing.T) {
		var d RefreshIntervalDuration

		s := d.JSONSchema()

		assert.NotNil(t, s)
		assert.Equal(t, "5 minutes", s.Default)
		assert.Len(t, s.OneOf, 3)
	})
}

func TestPasswordDigestValid(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(t *testing.T) *PasswordDigest
		expected bool
	}{
		{
			"ShouldReturnFalseForNil",
			func(t *testing.T) *PasswordDigest {
				return nil
			},
			false,
		},
		{
			"ShouldReturnFalseForNilDigest",
			func(t *testing.T) *PasswordDigest {
				return &PasswordDigest{}
			},
			false,
		},
		{
			"ShouldReturnTrueForValidDigest",
			func(t *testing.T) *PasswordDigest {
				d, err := DecodePasswordDigest("$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM")
				require.NoError(t, err)

				return d
			},
			true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.setup(t)

			assert.Equal(t, tc.expected, d.Valid())
		})
	}
}

func TestPasswordDigestGetPlainTextValue(t *testing.T) {
	testCases := []struct {
		name          string
		setup         func(t *testing.T) *PasswordDigest
		expectedValue []byte
		expectedErr   string
	}{
		{
			"ShouldErrForNil",
			func(t *testing.T) *PasswordDigest {
				return nil
			},
			nil,
			"error: nil value",
		},
		{
			"ShouldErrForNonPlainText",
			func(t *testing.T) *PasswordDigest {
				d, err := DecodePasswordDigest("$argon2id$v=19$m=65536,t=3,p=2$BpLnfgDsc2WD8F2q$o/vzA4myCqZZ36bUGsDY//8mKUYNZZaR0t4MFFSs+iM")
				require.NoError(t, err)

				return d
			},
			nil,
			"error: digest isn't plaintext",
		},
		{
			"ShouldReturnValueForPlainText",
			func(t *testing.T) *PasswordDigest {
				d, err := DecodePasswordDigest("$plaintext$example")
				require.NoError(t, err)

				return d
			},
			[]byte("example"),
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.setup(t)

			value, err := d.GetPlainTextValue()

			if tc.expectedErr != "" {
				assert.Nil(t, value)
				assert.EqualError(t, err, tc.expectedErr)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectedValue, value)
			}
		})
	}
}

func TestTLSVersionMarshalYAML(t *testing.T) {
	testCases := []struct {
		name     string
		value    uint16
		expected string
	}{
		{
			"ShouldMarshalTLS13",
			tls.VersionTLS13,
			"TLS 1.3",
		},
		{
			"ShouldMarshalTLS12",
			tls.VersionTLS12,
			"TLS 1.2",
		},
		{
			"ShouldMarshalZeroValue",
			0,
			"",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			v := TLSVersion{Value: tc.value}

			result, err := v.MarshalYAML()

			assert.NoError(t, err)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestX509CertificateChainEqualKeyECDSA(t *testing.T) {
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
	}

	certBytes, err := x509.CreateCertificate(rand.Reader, template, template, &ecKey.PublicKey, ecKey)
	require.NoError(t, err)

	cert, err := x509.ParseCertificate(certBytes)
	require.NoError(t, err)

	chain := NewX509CertificateChainFromCerts([]*x509.Certificate{cert})

	otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	testCases := []struct {
		name     string
		key      any
		expected bool
	}{
		{"ShouldMatchECDSAPublicKeyPointer", &ecKey.PublicKey, true},
		{"ShouldMatchECDSAPublicKeyValue", ecKey.PublicKey, true},
		{"ShouldMatchECDSAPrivateKeyPointer", ecKey, true},
		{"ShouldMatchECDSAPrivateKeyValue", *ecKey, true},
		{"ShouldNotMatchDifferentECDSAKey", &otherKey.PublicKey, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, chain.EqualKey(tc.key))
		})
	}
}

func TestX509CertificateChainEqualKeyEd25519(t *testing.T) {
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
	}

	certBytes, err := x509.CreateCertificate(rand.Reader, template, template, edPub, edPriv)
	require.NoError(t, err)

	cert, err := x509.ParseCertificate(certBytes)
	require.NoError(t, err)

	chain := NewX509CertificateChainFromCerts([]*x509.Certificate{cert})

	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	testCases := []struct {
		name     string
		key      any
		expected bool
	}{
		{"ShouldMatchEd25519PublicKeyPointer", &edPub, true},
		{"ShouldMatchEd25519PublicKeyValue", edPub, true},
		{"ShouldMatchEd25519PrivateKeyPointer", &edPriv, true},
		{"ShouldMatchEd25519PrivateKeyValue", edPriv, true},
		{"ShouldNotMatchDifferentEd25519Key", &otherPub, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, chain.EqualKey(tc.key))
		})
	}
}

func TestX509CertificateChainEqualKeyRSA(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
	}

	certBytes, err := x509.CreateCertificate(rand.Reader, template, template, &rsaKey.PublicKey, rsaKey)
	require.NoError(t, err)

	cert, err := x509.ParseCertificate(certBytes)
	require.NoError(t, err)

	chain := NewX509CertificateChainFromCerts([]*x509.Certificate{cert})

	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	testCases := []struct {
		name     string
		key      any
		expected bool
	}{
		{"ShouldMatchRSAPublicKeyPointer", &rsaKey.PublicKey, true},
		{"ShouldMatchRSAPublicKeyValue", rsaKey.PublicKey, true},
		{"ShouldMatchRSAPrivateKeyPointer", rsaKey, true},
		{"ShouldMatchRSAPrivateKeyValue", *rsaKey, true},
		{"ShouldNotMatchDifferentRSAKey", &otherKey.PublicKey, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, chain.EqualKey(tc.key))
		})
	}
}

func TestX509CertificateChainEqualKeyEdgeCases(t *testing.T) {
	t.Run("ShouldReturnFalseForNil", func(t *testing.T) {
		chain := NewX509CertificateChainFromCerts(nil)

		assert.False(t, chain.EqualKey(&rsa.PublicKey{}))
	})

	t.Run("ShouldReturnFalseForNilKey", func(t *testing.T) {
		ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)

		template := &x509.Certificate{
			SerialNumber:          big.NewInt(1),
			Subject:               pkix.Name{CommonName: "test"},
			NotBefore:             time.Now().Add(-time.Hour),
			NotAfter:              time.Now().Add(time.Hour),
			BasicConstraintsValid: true,
		}

		certBytes, err := x509.CreateCertificate(rand.Reader, template, template, &ecKey.PublicKey, ecKey)
		require.NoError(t, err)

		cert, err := x509.ParseCertificate(certBytes)
		require.NoError(t, err)

		chain := NewX509CertificateChainFromCerts([]*x509.Certificate{cert})

		assert.False(t, chain.EqualKey(nil))
	})

	t.Run("ShouldReturnFalseForUnknownType", func(t *testing.T) {
		ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)

		template := &x509.Certificate{
			SerialNumber:          big.NewInt(1),
			Subject:               pkix.Name{CommonName: "test"},
			NotBefore:             time.Now().Add(-time.Hour),
			NotAfter:              time.Now().Add(time.Hour),
			BasicConstraintsValid: true,
		}

		certBytes, err := x509.CreateCertificate(rand.Reader, template, template, &ecKey.PublicKey, ecKey)
		require.NoError(t, err)

		cert, err := x509.ParseCertificate(certBytes)
		require.NoError(t, err)

		chain := NewX509CertificateChainFromCerts([]*x509.Certificate{cert})

		assert.False(t, chain.EqualKey("not a key"))
	})
}

func MustParseX509CertificateChain(data string) *X509CertificateChain {
	chain, err := NewX509CertificateChain(data)
	if err != nil {
		panic(err)
	}

	if chain == nil {
		panic("nil chain")
	}

	return chain
}

func MustParseCertificate(data string) *x509.Certificate {
	block, x := pem.Decode([]byte(data))
	if block == nil {
		panic("not pem")
	}

	if len(x) != 0 {
		panic("extra data")
	}

	if block.Type != blockCERTIFICATE {
		panic(fmt.Sprintf("not certificate block: %s", block.Type))
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		panic(err)
	}

	return cert
}

func MustParsePKCS8RSAPrivateKey(data string) *rsa.PrivateKey {
	return MustParsePKCS8PrivateKey(data).(*rsa.PrivateKey)
}

func MustParsePKCS8PrivateKey(data string) CryptographicPrivateKey {
	block, _ := pem.Decode([]byte(data))
	if block == nil || block.Bytes == nil || len(block.Bytes) == 0 {
		panic("not pem encoded")
	}

	if block.Type != "PRIVATE KEY" {
		panic("not PKCS8 private key")
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		panic(err)
	}

	if pkey, ok := key.(CryptographicPrivateKey); ok {
		return pkey
	}

	panic("key does not implement the required members")
}

type customSchemaImpl interface {
	JSONSchema() *jsonschema.Schema
}

func MustLoadCryptoSet(alg string, legacy bool, extra ...string) (certCA, keyCA, cert, key string) {
	extraAlt := make([]string, len(extra))

	copy(extraAlt, extra)

	if legacy {
		extraAlt = append(extraAlt, "legacy")
	}

	return MustLoadCryptoRaw(true, alg, "crt", extra...), MustLoadCryptoRaw(true, alg, "pem", extra...), MustLoadCryptoRaw(false, alg, "crt", extraAlt...), MustLoadCryptoRaw(false, alg, "pem", extraAlt...)
}

func MustLoadCryptoRaw(ca bool, alg, ext string, extra ...string) string {
	var fparts []string

	if ca {
		fparts = append(fparts, "ca")
	}

	fparts = append(fparts, strings.ToLower(alg))

	if len(extra) != 0 {
		fparts = append(fparts, extra...)
	}

	var (
		data []byte
		err  error
	)
	if data, err = os.ReadFile(fmt.Sprintf(pathCrypto, strings.Join(fparts, "."), ext)); err != nil {
		panic(err)
	}

	return string(data)
}

func init() {
	_, _, x509CertificateRSA1024, _ = MustLoadCryptoSet("RSA", false, "1024")
	x509CACertificateRSA2048, _, x509CertificateRSA2048, x509PrivateKeyRSA2048 = MustLoadCryptoSet("RSA", false, "2048")
	x509CACertificateRSA4096, _, x509CertificateRSA4096, x509PrivateKeyRSA4096 = MustLoadCryptoSet("RSA", false, "4096")
}

type testAddressMarshaler interface {
	MarshalYAML() (any, error)
	MarshalText() ([]byte, error)
}
