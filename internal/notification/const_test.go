// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package notification

import (
	"sync"
)

var (
	testSOCKS5ProxyOnce     sync.Once
	testSOCKS5ProxyInstance *testSOCKS5Proxy
	testSOCKS5ProxyErr      error
)

const (
	testSMTPServerModePlain testSMTPServerMode = iota
	testSMTPServerModeStartTLS
	testSMTPServerModeImplicitTLS
)
