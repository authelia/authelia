// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssetOverride(t *testing.T) {
	var example http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("example"))
	})

	dir := t.TempDir()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.txt"), []byte("test"), 0600))

	testCases := []struct {
		name     string
		root     string
		path     string
		strip    int
		next     http.Handler
		expected string
	}{
		{
			"ShouldReturnEmpty",
			"",
			"",
			0,
			example,
			"example",
		},
		{
			"ShouldReturnedOverrideAsset",
			dir,
			"index.txt",
			0,
			example,
			"test",
		},
		{
			"ShouldNextAsset",
			dir,
			"index.html",
			0,
			example,
			"example",
		},
		{
			"ShouldReturnStrippedOverrideAsset",
			dir,
			"path/index.txt",
			1,
			example,
			"test",
		},
		{
			"ShouldReturnOverrideAssetWithLeadingSlash",
			dir,
			"/index.txt",
			0,
			example,
			"test",
		},
		{
			"ShouldNextAssetWithLeadingSlash",
			dir,
			"/index.html",
			0,
			example,
			"example",
		},
		{
			"ShouldReturnStrippedOverrideAssetMulti",
			dir,
			"/a/b/index.txt",
			2,
			example,
			"test",
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			handler := AssetOverride(tc.root, tc.strip, tc.next)

			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.URL.Path = tc.path
			w := NewResponse()

			handler.ServeHTTP(w, r)

			assert.Equal(t, tc.expected, string(w.Body()))
		})
	}
}
