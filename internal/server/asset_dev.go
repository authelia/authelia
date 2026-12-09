// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build dev

package server

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/authelia/authelia/v4/internal/templates"
)

func templatedAssets() fs.ReadFileFS {
	return devTemplatedAssets{}
}

type devTemplatedAssets struct{}

func (devTemplatedAssets) Open(name string) (fs.File, error) {
	return assets.Open(name)
}

func (devTemplatedAssets) ReadFile(name string) ([]byte, error) {
	switch name {
	case templates.AssetPathAPIIndex, templates.AssetPathAPISpec:
		// The embedded copies are empty placeholders which only the release build replaces with these files.
		return os.ReadFile(filepath.Join("api", path.Base(name)))
	default:
		return assets.ReadFile(name)
	}
}
