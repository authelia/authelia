// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package webhooks

import (
	"time"

	"github.com/authelia/authelia/v4/internal/storage"
)

const (
	responseBodyLimit = 4096
)

const (
	// PathConfirm is the path of the endpoint a destination requests to confirm it accepts deliveries.
	PathConfirm = "/api/webhooks/confirm"

	// QueryConfirmID is the query parameter of the confirmation endpoint which names the destination.
	QueryConfirmID = "id"

	// QueryConfirmKey is the query parameter of the confirmation endpoint which carries the destination's key.
	QueryConfirmKey = "key"

	callbackSecretLength = 32
	callbackKeyContext   = "authelia webhooks callback v1"

	pendingRecheckInterval = time.Minute

	unansweredRecheckInterval = time.Minute * 5

	goneRecheckInterval = time.Hour

	retryAfterLimit = time.Hour

	grantNamePrefix = storage.CachedDataNamePrefixWebhookConfirmation
	grantNameLength = 20
	grantTimeout    = time.Second * 5
)

const (
	outcomeDelivered = "delivered"
	outcomeRetried   = "retried"
	outcomeDropped   = "dropped"
)

const (
	drainTimeout    = time.Second * 5
	validateTimeout = time.Second * 30
)
