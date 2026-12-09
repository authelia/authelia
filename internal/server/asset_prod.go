// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build !dev

package server

import (
	"io/fs"
)

func templatedAssets() fs.ReadFileFS {
	return assets
}
