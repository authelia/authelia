// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package validator

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

const (
	id = "id"

	testInvalid       = "invalid"
	testJWTSecret     = "a_secret"
	testLDAPBaseDN    = "base_dn"
	testLDAPPassword  = "password"
	testLDAPURL       = "ldap://ldap"
	testLDAPUser      = "user"
	testEncryptionKey = "a_not_so_secure_encryption_key"

	member            = "member"
	memberof          = "memberof"
	memberOf          = "memberOf"
	filterMemberOfRDN = "(|({memberof:rdn}))"
)

const (
	authdot       = "auth."
	exampleDotCom = "example.com"
	rs256         = "rs256"
)

var (
	testLDAPAddress = MustParseAddressPtr(testLDAPURL)
)

func MustParseAddressPtr(input string) *schema.Address {
	address, err := schema.NewAddress(input)
	if err != nil {
		panic(err)
	}

	return address
}

func MustParseAddress(input string) schema.Address {
	address, err := schema.NewAddress(input)
	if err != nil {
		panic(err)
	}

	return *address
}

const unexistingFilePath = "/tmp/unexisting_file"

const (
	pathCrypto = "../test_resources/crypto/%s.%s"
)

var (
	tOpenIDConnectPBKDF2ClientSecret, tOpenIDConnectPlainTextClientSecret *schema.PasswordDigest

	keyRSA1024, keyRSA2048, keyRSA2048Legacy, keyRSA4096 *rsa.PrivateKey
	certRSA1024, certRSA2048, certRSA4096                schema.X509CertificateChain

	keyECDSAP224, keyECDSAP256, keyECDSAP384, keyECDSAP521     *ecdsa.PrivateKey
	certECDSAP224, certECDSAP256, certECDSAP384, certECDSAP521 schema.X509CertificateChain

	keyEd25519  ed25519.PrivateKey
	certEd25519 schema.X509CertificateChain
)

const (
	loopback                  = "127.0.0.1"
	hashScryptVariantYesCrypt = "yescrypt"
)
