// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"time"
)

type tmplIssueTemplateData struct {
	Labels   []string
	Versions []string
	Proxies  []string
}

type tmplConfigurationKeysData struct {
	Timestamp time.Time
	Keys      []string
	Package   string
}

type tmplScriptsGEnData struct {
	Package          string
	VersionSwaggerUI string
}

// GitHubTagsJSON represents the JSON struct for the GitHub Tags API.
type GitHubTagsJSON struct {
	Name string `json:"name"`
}

// GitHubReleasesJSON represents the JSON struct for the GitHub Releases API.
type GitHubReleasesJSON struct {
	ID              int              `json:"id"`
	Name            string           `json:"name"`
	TagName         string           `json:"tag_name"`
	TargetCommitISH string           `json:"target_commitish"`
	NodeID          string           `json:"node_id"`
	Draft           bool             `json:"draft"`
	Prerelease      bool             `json:"prerelease"`
	URL             string           `json:"url"`
	AssetsURL       string           `json:"assets_url"`
	UploadURL       string           `json:"upload_url"`
	HTMLURL         string           `json:"html_url"`
	TarballURL      string           `json:"tarball_url"`
	ZipballURL      string           `json:"zipball_url"`
	Assets          []any            `json:"assets"`
	CreatedAt       time.Time        `json:"created_at"`
	PublishedAt     time.Time        `json:"published_at"`
	Author          GitHubAuthorJSON `json:"author"`
	Body            string           `json:"body"`
}

// GitHubAuthorJSON represents the JSON struct for the author of a GitHub release.
type GitHubAuthorJSON struct {
	ID                int    `json:"id"`
	Login             string `json:"login"`
	NodeID            string `json:"node_id"`
	AvatarURL         string `json:"avatar_url"`
	GravatarID        string `json:"gravatar_id"`
	URL               string `json:"url"`
	HTMLURL           string `json:"html_url"`
	FollowersURL      string `json:"followers_url"`
	FollowingURL      string `json:"following_url"`
	GistsURL          string `json:"gists_url"`
	StarredURL        string `json:"starred_url"`
	SubscriptionsURL  string `json:"subscriptions_url"`
	OrganizationsURL  string `json:"organizations_url"`
	ReposURL          string `json:"repos_url"`
	EventsURL         string `json:"events_url"`
	ReceivedEventsURL string `json:"received_events_url"`
	Type              string `json:"type"`
	SiteAdmin         bool   `json:"site_admin"`
}

// DocsDataMisc represents the docs misc data schema.
type DocsDataMisc struct {
	CSP               TemplateCSP                   `json:"csp"`
	Latest            string                        `json:"latest"`
	Support           DocsDataMiscSupport           `json:"support"`
	HashingAlgorithms DocsDataMiscHashingAlgorithms `json:"hashing_algorithms"`
}

// DocsDataMiscHashingAlgorithms represents the hashing algorithm documentation data.
type DocsDataMiscHashingAlgorithms struct {
	PBKDF2 DocsDataMiscHashingAlgorithmsPBKDF2 `json:"pbkdf2"`
}

// DocsDataMiscHashingAlgorithmsPBKDF2 represents the PBKDF2 hashing algorithm documentation data.
type DocsDataMiscHashingAlgorithmsPBKDF2 struct {
	Variants map[string]DocsDataMiscHashingAlgorithmsVariant `json:"variants"`
}

// DocsDataMiscHashingAlgorithmsVariant represents the documentation data for a single hashing algorithm variant.
type DocsDataMiscHashingAlgorithmsVariant struct {
	FIPS              string `json:"fips"`
	DefaultIterations string `json:"default_iterations"`
}

// DocsDataMiscSupport represents the proxy support documentation data.
type DocsDataMiscSupport struct {
	Traefik []string `json:"traefik"`
}

// TemplateCSP represents the CSP template vars.
type TemplateCSP struct {
	TemplateDefault                             string `json:"default"`
	TemplateDevelopment                         string `json:"development"`
	PlaceholderNONCE                            string `json:"nonce"`
	PlaceholderOIDCClientLogoURIs               string `json:"oidc_client_logo_uris"`
	PlaceholderOIDCClientFrontChannelLogoutURIs string `json:"oidc_client_frontchannel_logout_uris"`
}

// ConfigurationKey is the docs json model for the Authelia configuration keys.
type ConfigurationKey struct {
	Path   string `json:"path"`
	Secret bool   `json:"secret"`
	Env    string `json:"env"`
}

// Compose represents a docker compose file.
type Compose struct {
	Services map[string]ComposeService `json:"services"`
}

// ComposeService represents a single service in a docker compose file.
type ComposeService struct {
	Image string `json:"image"`
}

const (
	labelAreaPrefixPriority = "priority"
	labelAreaPrefixType     = "type"
	labelAreaPrefixStatus   = "status"
)

type label interface {
	String() string
	LabelDescription() string
}

type labelPriority int

const (
	labelPriorityCritical labelPriority = iota
	labelPriorityHigh
	labelPriorityMedium
	labelPriorityNormal
	labelPriorityLow
	labelPriorityVeryLow
)

var labelPriorityDescriptions = [...]string{
	"Critical",
	"High",
	"Medium",
	"Normal",
	"Low",
	"Very Low",
}

func (l labelPriority) String() string {
	return fmt.Sprintf("%s/%d/%s", labelAreaPrefixPriority, l+1, labelFormatString(labelPriorityDescriptions[l]))
}

func (l labelPriority) LabelDescription() string {
	return labelPriorityDescriptions[l]
}

type labelStatus int

const (
	labelStatusNeedsDesign labelStatus = iota
	labelStatusNeedsTriage
)

var labelStatusDescriptions = [...]string{
	"Needs Design",
	"Needs Triage",
}

func (l labelStatus) String() string {
	return fmt.Sprintf("%s/%s", labelAreaPrefixStatus, labelFormatString(labelStatusDescriptions[l]))
}

func (l labelStatus) LabelDescription() string {
	return labelStatusDescriptions[l]
}

type labelType int

const (
	labelTypeFeature labelType = iota
	labelTypeBugUnconfirmed
	labelTypeBug
)

var labelTypeDescriptions = [...]string{
	"Feature",
	"Bug: Unconfirmed",
	"Bug",
}

func (l labelType) String() string {
	return fmt.Sprintf("%s/%s", labelAreaPrefixType, labelFormatString(labelTypeDescriptions[l]))
}

func (l labelType) LabelDescription() string {
	return labelTypeDescriptions[l]
}

func labelFormatString(in string) string {
	in = strings.ReplaceAll(in, ": ", "/")
	in = strings.ReplaceAll(in, " ", "-")

	return strings.ToLower(in)
}

// CSPValue represents individual CSP values.
type CSPValue struct {
	Name  string
	Value string
}

// PackageJSON represents a NPM package.json file.
type PackageJSON struct {
	Version string `json:"version"`
}

// AllContributors represents the .all-contributorsrc configuration file.
type AllContributors struct {
	Contributors []Contributor `json:"contributors"`
}

// Contributor represents an individual contributor within an AllContributors.
type Contributor struct {
	ID            string   `json:"-"`
	Login         string   `json:"login"`
	Name          string   `json:"name"`
	AvatarURL     string   `json:"avatar_url"`
	Profile       string   `json:"profile"`
	Contributions []string `json:"contributions"`
}

type openAPIWebhookSchemaDocument struct {
	Name  string
	Value any
}

type webhookJSONSchemaDocument struct {
	Name  string
	Value any
}
