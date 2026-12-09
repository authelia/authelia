// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

//go:build dev

package server

import (
	"errors"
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
		// The embedded copies are empty placeholders in a checkout, so the hot reloaded backend reads the files from it.
		// Packaged dev builds such as the coverage image have no checkout and embed the real files instead.
		if data, err := os.ReadFile(filepath.Join("api", path.Base(name))); !errors.Is(err, fs.ErrNotExist) {
			return data, err
		}
	}

	return assets.ReadFile(name)
}
