// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package configuration

//nolint:gosec // Test Credentials.
const (
	KEY_EXAMPLE                 = "KEY_EXAMPLE"
	KEY_EXAMPLE_UNDERSCORE      = "KEY_EXAMPLE_UNDERSCORE"
	MYOTHER_CONFIGKEY_FILE      = "MYOTHER_CONFIGKEY_FILE"
	MYSECRET_PASSWORD_FILE      = "MYSECRET_PASSWORD_FILE"
	MYSECRET_USER_PASSWORD_FILE = "MYSECRET_USER_PASSWORD_FILE"
	SOME_SECRET                 = "SOME_SECRET"
	JWT_SECRET_FILE             = "JWT_SECRET_FILE"
)

const (
	pemMaterialPlaceholder = "...\n"
	pemEnd                 = "-----\n"
)

const (
	pathCrypto = "./test_resources/crypto/%s.%s"
)

const constWindows = "windows"
