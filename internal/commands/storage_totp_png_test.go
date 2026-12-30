// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunStorageUserTOTPGeneratePNGMode0600(t *testing.T) {
	cmdCtx := newTestCmdCtx(t)
	buf := new(bytes.Buffer)
	pngFile := filepath.Join(t.TempDir(), "totp.png")

	require.NoError(t, runStorageUserTOTPGenerate(cmdCtx, buf, cmdCtx.providers.StorageProvider, cmdCtx.config, pngFile, "john", "", false))

	info, err := os.Stat(pngFile)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm(), "TOTP QR PNG must be owner-only (0600)")
}

func TestRunStorageUserTOTPExportPNGMode0600AndNoTraversal(t *testing.T) {
	t.Run("Mode0600", func(t *testing.T) {
		cmdCtx := newTestCmdCtx(t)
		seedTOTPConfig(t, context.Background(), cmdCtx.providers.StorageProvider, "john")
		buf := new(bytes.Buffer)
		dir := filepath.Join(t.TempDir(), "png-export")

		require.NoError(t, runStorageUserTOTPExportPNG(cmdCtx, buf, cmdCtx.providers.StorageProvider, dir))

		info, err := os.Stat(filepath.Join(dir, "john.png"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm(), "exported TOTP QR PNG must be owner-only (0600)")
	})

	t.Run("RejectsTraversalUsername", func(t *testing.T) {
		cmdCtx := newTestCmdCtx(t)
		seedTOTPConfig(t, context.Background(), cmdCtx.providers.StorageProvider, "../escape")
		buf := new(bytes.Buffer)
		parent := t.TempDir()
		dir := filepath.Join(parent, "png-export")

		err := runStorageUserTOTPExportPNG(cmdCtx, buf, cmdCtx.providers.StorageProvider, dir)
		assert.Error(t, err, "traversal username must be rejected")

		_, statErr := os.Stat(filepath.Join(parent, "escape.png"))
		assert.True(t, os.IsNotExist(statErr), "must not write escape.png outside export dir")
	})
}
