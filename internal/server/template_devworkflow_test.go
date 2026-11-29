// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldCommitDevWorkflowIndexTemplateAsJSON(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to read the committed template")
	}

	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skip("the test is not running inside a git checkout")
	}

	// The build overwrites the working tree copy with the built portal page and then empties it, so only the committed
	// blob shows what the dev workflow will serve at /devworkflow and decode as JSON into web/.env.development.
	committed, err := exec.Command("git", "show", "HEAD:internal/server/public_html/index.html").Output()
	require.NoError(t, err)

	var info map[string]string

	require.NoError(t, json.Unmarshal(committed, &info), "internal/server/public_html/index.html must be committed as the JSON dev workflow template, not a built portal page")

	env, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "web", ".env.production"))
	require.NoError(t, err)

	matches := regexp.MustCompile(`\{\{ *\.(\w+) *\}\}`).FindAllStringSubmatch(string(env), -1)
	require.NotEmpty(t, matches)

	for _, match := range matches {
		assert.Contains(t, info, match[1], "key referenced by web/.env.production is missing from the dev workflow template")
	}

	for key, value := range info {
		assert.Equal(t, fmt.Sprintf("{{ .%s }}", key), value, "key '%s' must render its own template field", key)
	}

	tmpl, err := template.New("index.html").Parse(string(committed))
	require.NoError(t, err)

	require.NoError(t, tmpl.Execute(&bytes.Buffer{}, &TemplatedFileCommonData{}), "every key must be a field of TemplatedFileCommonData")
}
