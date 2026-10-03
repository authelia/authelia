// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package webhooks

import (
	"errors"
)

var (
	errHandshakePending = errors.New("the destination withheld its confirmation and may grant it using the callback")
	errHandshakeRetired = errors.New("received status code 410")
)
