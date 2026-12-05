// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/mocks"
	"github.com/authelia/authelia/v4/internal/templates"
)

func TestShouldCommitDevWorkflowIndexTemplateAsJSON(t *testing.T) {
	tmpl, root := loadCommittedDevWorkflowIndex(t)

	data := &TemplatedFileCommonData{}
	value := reflect.ValueOf(data).Elem()

	// Every field gets a value carrying characters which need escaping, and its own name so a key which renders the
	// wrong field is caught.
	for i := 0; i < value.NumField(); i++ {
		value.Field(i).SetString(value.Type().Field(i).Name + `"\'<>&é`)
	}

	buf := &bytes.Buffer{}

	require.NoError(t, tmpl.GetAssetIndexTemplate().Execute(buf, data))

	var info map[string]string

	require.NoError(t, json.Unmarshal(buf.Bytes(), &info), "internal/server/public_html/index.html must be committed as the JSON dev workflow template, not a built portal page")

	env, err := os.ReadFile(filepath.Join(root, "web", ".env.production"))
	require.NoError(t, err)

	matches := regexp.MustCompile(`\{\{ *\.(\w+) *(?:\| *html *)?\}\}`).FindAllStringSubmatch(string(env), -1)
	require.NotEmpty(t, matches)

	for _, match := range matches {
		assert.Contains(t, info, match[1], "key referenced by web/.env.production is missing from the dev workflow template")
	}

	for key, rendered := range info {
		field := value.FieldByName(key)

		require.True(t, field.IsValid(), "key '%s' is not a field of TemplatedFileCommonData", key)
		assert.Equal(t, field.String(), rendered, "key '%s' must render its own template field", key)
	}
}

func TestShouldServeDevWorkflowIndexTemplateAsJSONWithQuotedPolicyURL(t *testing.T) {
	tmpl, _ := loadCommittedDevWorkflowIndex(t)

	policy, err := url.Parse(`https://example.com/policy?a="b\c`)
	require.NoError(t, err)

	mock := mocks.NewMockAutheliaCtx(t)
	defer mock.Close()

	mock.Ctx.Configuration.Server = schema.DefaultServerConfiguration
	mock.Ctx.Configuration.PrivacyPolicy = schema.PrivacyPolicy{Enabled: true, PolicyURL: policy}

	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedProto, "https")
	mock.Ctx.Request.Header.Set(fasthttp.HeaderXForwardedHost, "auth.example.com")

	ServeTemplatedFile(tmpl.GetAssetIndexTemplate(), NewTemplatedFileOptions(&mock.Ctx.Configuration))(mock.Ctx)

	require.Equal(t, fasthttp.StatusOK, mock.Ctx.Response.StatusCode())

	var info map[string]string

	require.NoError(t, json.Unmarshal(mock.Ctx.Response.Body(), &info))
	assert.Equal(t, policy.String(), info["PrivacyPolicyURL"])
}

func loadCommittedDevWorkflowIndex(t *testing.T) (tmpl *templates.Provider, root string) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to read the committed template")
	}

	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skip("the test is not running inside a git checkout")
	}

	// The build overwrites the working tree copy with the built portal page and then empties it, so only the committed
	// blob shows what the dev workflow will serve at /devworkflow and decode as JSON into web/.env.development.
	committed, err := exec.Command("git", "show", "HEAD:internal/server/public_html/index.html").Output()
	require.NoError(t, err)

	tmpl, err = templates.New(templates.Config{})
	require.NoError(t, err)

	require.NoError(t, tmpl.LoadTemplatedAssets(&readFileDevWorkflowIndex{index: committed}))

	return tmpl, strings.TrimSpace(string(out))
}

type readFileDevWorkflowIndex struct {
	index []byte
}

func (lfs *readFileDevWorkflowIndex) Open(name string) (fs.File, error) {
	return assets.Open(name)
}

func (lfs *readFileDevWorkflowIndex) ReadFile(name string) ([]byte, error) {
	if name == "public_html/index.html" {
		return lfs.index, nil
	}

	return assets.ReadFile(name)
}
