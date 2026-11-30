// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// AssetOverride allows overriding and serving of specific embedded assets from disk.
func AssetOverride(root string, strip int, next http.Handler) http.Handler {
	if root == "" {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asset := filepath.Join(root, filepath.FromSlash(stripPathSlashes(path.Clean(strSlash+requestPath(r)), strip)))

		if _, err := os.Stat(asset); err != nil {
			next.ServeHTTP(w, r)

			return
		}

		http.ServeFile(w, r, asset)
	})
}

func stripPathSlashes(p string, strip int) string {
	for ; strip > 0 && len(p) != 0; strip-- {
		if p[0] == '/' {
			p = p[1:]
		}

		i := strings.IndexByte(p, '/')
		if i < 0 {
			return ""
		}

		p = p[i:]
	}

	return p
}
