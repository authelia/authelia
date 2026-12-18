// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
	"github.com/authelia/authelia/v4/internal/random"
	"github.com/authelia/authelia/v4/internal/utils"
)

const (
	oidcConformanceSuiteName          = "OIDCConformance"
	oidcConformanceBaseURL            = "https://conformance.example.com:8443"
	oidcConformanceAutheliaURL        = "https://login.example.com:8080"
	oidcConformancePlansFile          = "conformance-plans.json"
	oidcConformanceClientsFile        = "conformance-clients.yml"
	oidcConformanceMongoDBHostEnv     = "SUITE_OIDC_CONFORMANCE_MONGODB_HOST"
	oidcConformanceMongoDBComposeFile = "OIDCConformance/compose.mongodb.yml"
)

// OIDCConformancePlanFile is one entry of the plans file exchanged between the setup and test processes. The API plan
// name and the variant are carried as their own fields rather than being read back off the embedded
// [conformance.Plan]: that type tags both of them json:"-" because authelia-gen holds them in memory and sends them as
// query parameters while writing only the plan body to disk, so a round trip through this file would otherwise decode
// them as their zero values and the suite would create every plan nameless and unvarianted.
type OIDCConformancePlanFile struct {
	// Name is the builder name of the profile, which is what the suite's per profile test methods look plans up by.
	Name string `json:"name"`

	// PlanName is the conformance suite's own name for the plan, sent as the planName query parameter.
	PlanName string `json:"plan_name"`

	// Variant is the plan's variant, sent as the variant query parameter.
	Variant *conformance.PlanVariant `json:"variant,omitempty"`

	// Plan is the plan body, sent as the request body.
	Plan conformance.Plan `json:"plan"`

	// Provider is the id of the external provider Authelia signs in with for a Relying Party plan, and is empty for an
	// OpenID Provider plan. It is what decides how the plan's modules are driven.
	Provider string `json:"provider,omitempty"`

	// ModuleProviders are the ids of the external providers of the modules which are run with one of their own rather than
	// with Provider, by the name of the module.
	ModuleProviders map[string]string `json:"module_providers,omitempty"`
}

type oidcConformanceClients struct {
	IdentityProviders struct {
		OIDC struct {
			Clients []schema.IdentityProvidersOpenIDConnectClient `yaml:"clients"`
			MTLS    *oidcConformanceMTLS                          `yaml:"mtls,omitempty"`
		} `yaml:"oidc"`
	} `yaml:"identity_providers"`

	AuthenticationBackend struct {
		ExternalIdentity struct {
			Providers []schema.AuthenticationBackendExternalIdentityProvider `yaml:"providers"`
		} `yaml:"external_identity,omitempty"`
	} `yaml:"authentication_backend,omitempty"`
}

// oidcConformanceMTLS is the part of the mutual TLS configuration the plans generate, which is merged with the rest of it
// in the configuration of the suite.
type oidcConformanceMTLS struct {
	TrustAnchors string `yaml:"trust_anchors"`
}

func oidcConformanceGenerate() (err error) {
	suiteURL, err := url.ParseRequestURI(oidcConformanceBaseURL)
	if err != nil {
		return err
	}

	autheliaURL, err := url.ParseRequestURI(oidcConformanceAutheliaURL)
	if err != nil {
		return err
	}

	version := random.New().StringCustom(8, random.CharSetAlphabeticLower+random.CharSetNumeric)

	clients := &oidcConformanceClients{}
	clients.IdentityProviders.OIDC.Clients = []schema.IdentityProvidersOpenIDConnectClient{}
	clients.AuthenticationBackend.ExternalIdentity.Providers = []schema.AuthenticationBackendExternalIdentityProvider{}

	var plans []OIDCConformancePlanFile

	release := oidcConformanceRelease(oidcConformanceRevision())

	for _, builder := range conformance.Builders(version, "implicit", "one_factor", "authelia", suiteURL, autheliaURL) {
		suite := builder.Build()

		if release != "" {
			suite.Plan.Description = builder.Description(release)
		}

		clients.IdentityProviders.OIDC.Clients = append(clients.IdentityProviders.OIDC.Clients, suite.Clients...)
		plans = append(plans, OIDCConformancePlanFile{Name: builder.Name, PlanName: suite.Plan.Name, Variant: suite.Plan.Variant, Plan: suite.Plan})
	}

	for _, builder := range conformance.RelyingPartyBuilders(version, "authelia", suiteURL, autheliaURL) {
		suite := builder.Build()

		if release != "" {
			suite.Plan.Description = builder.Description(release)
		}

		clients.AuthenticationBackend.ExternalIdentity.Providers = append(clients.AuthenticationBackend.ExternalIdentity.Providers, suite.Providers...)
		plans = append(plans, OIDCConformancePlanFile{Name: builder.Name, PlanName: suite.Plan.Name, Variant: suite.Plan.Variant, Plan: suite.Plan, Provider: builder.ProviderID(), ModuleProviders: builder.ModuleProviders()})
	}

	if err = oidcConformanceWriteYAML(SuiteTmpPath(oidcConformanceClientsFile), clients); err != nil {
		return err
	}

	return oidcConformanceWriteJSON(SuiteTmpPath(oidcConformancePlansFile), plans)
}

func oidcConformanceRevision() (commit, branch, pullRequest, header string) {
	commit, _, _ = utils.RunCommandAndReturnOutput("git rev-parse HEAD")
	header, _, _ = utils.RunCommandAndReturnOutput("git log -1 --format=%s HEAD")

	if branch = os.Getenv("BUILDKITE_BRANCH"); branch == "" {
		branch, _, _ = utils.RunCommandAndReturnOutput("git rev-parse --abbrev-ref HEAD")
	}

	return commit, branch, os.Getenv("BUILDKITE_PULL_REQUEST"), header
}

func oidcConformanceRelease(commit, branch, pullRequest, header string) string {
	switch {
	case commit == "":
		return ""
	case branch == "master" && strings.HasPrefix(header, "release: "):
		if fields := strings.Fields(strings.TrimPrefix(header, "release: ")); len(fields) != 0 {
			return fmt.Sprintf("release v%s commit %s", strings.TrimPrefix(fields[0], "v"), commit)
		}
	case strings.Contains(branch, ":") && pullRequest != "" && pullRequest != "false":
		return fmt.Sprintf("PR #%s commit %s", pullRequest, commit)
	}

	if branch == "" || branch == "HEAD" {
		return "commit " + commit
	}

	return fmt.Sprintf("branch %s commit %s", branch, commit)
}

func oidcConformanceComposeFiles(mongodbHost string) (files []string) {
	return oidcConformanceComposeFilesWith("internal/suites/OIDCConformance/compose.yml", mongodbHost)
}

func oidcConformanceComposeFilesWith(compose, mongodbHost string) (files []string) {
	files = []string{
		"internal/suites/compose.yml",
		compose,
		"internal/suites/example/compose/authelia/compose.backend.{}.yml",
		"internal/suites/example/compose/authelia/compose.frontend.{}.yml",
		"internal/suites/example/compose/nginx/backend/compose.yml",
		"internal/suites/example/compose/nginx/portal/compose.yml",
		"internal/suites/example/compose/smtp/compose.yml",
		"internal/suites/example/compose/redis/compose.yml",
		"internal/suites/example/compose/postgres/compose.yml",
	}

	if mongodbHost == "" {
		files = append(files, "internal/suites/"+oidcConformanceMongoDBComposeFile)
	}

	return files
}

func oidcConformanceLogServices(mongodbHost string) (services []string) {
	services = []string{"authelia-backend", "authelia-frontend", "postgres"}

	if mongodbHost == "" {
		services = append(services, "conformance-mongodb")
	}

	return append(services, "conformance-server")
}

func oidcConformanceWriteYAML(path string, value any) (err error) {
	f, err := os.OpenFile(path, os.O_TRUNC|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("error closing '%s': %w", path, cerr)
		}
	}()

	encoder := yaml.NewEncoder(f)
	encoder.SetIndent(2)

	defer func() {
		if cerr := encoder.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("error flushing '%s': %w", path, cerr)
		}
	}()

	return encoder.Encode(value)
}

func oidcConformanceWriteJSON(path string, value any) (err error) {
	f, err := os.OpenFile(path, os.O_TRUNC|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("error closing '%s': %w", path, cerr)
		}
	}()

	return json.NewEncoder(f).Encode(value)
}

func oidcConformanceReadPlans(file string) (plans []OIDCConformancePlanFile, err error) {
	data, err := os.ReadFile(SuiteTmpPath(file))
	if err != nil {
		return nil, fmt.Errorf("error reading the generated conformance plans, was the suite set up?: %w", err)
	}

	if err = json.Unmarshal(data, &plans); err != nil {
		return nil, err
	}

	return plans, nil
}

func init() {
	mongodbHost := os.Getenv(oidcConformanceMongoDBHostEnv)

	dockerEnvironment := NewDockerEnvironment(oidcConformanceComposeFiles(mongodbHost))

	setup := func(suitePath string) (err error) {
		if err = oidcConformanceGenerate(); err != nil {
			return err
		}

		if err = dockerEnvironment.Up(); err != nil {
			return err
		}

		if err = waitUntilAutheliaIsReady(dockerEnvironment, oidcConformanceSuiteName); err != nil {
			return err
		}

		if err = waitUntilPortalServesRoot(oidcConformanceAutheliaURL); err != nil {
			return err
		}

		client, err := NewConformanceClient(oidcConformanceBaseURL)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(context.Background(), time.Minute*2)
		defer cancel()

		if err = client.WaitReady(ctx); err != nil {
			return err
		}

		return updateDevEnvFileForDomain(BaseDomain, dockerEnvironment)
	}

	displayLogs := func() error {
		return dockerEnvironment.PrintLogs(oidcConformanceLogServices(mongodbHost)...)
	}

	teardown := func(suitePath string) error {
		return dockerEnvironment.Down()
	}

	GlobalRegistry.Register(oidcConformanceSuiteName, Suite{
		SetUp:           setup,
		SetUpTimeout:    3 * time.Minute,
		OnSetupTimeout:  displayLogs,
		OnError:         displayLogs,
		TestTimeout:     10 * time.Minute,
		TearDown:        teardown,
		TearDownTimeout: 1 * time.Minute,
		Description:     "This suite runs the OpenID Foundation conformance suite against Authelia for every OpenID Provider profile Authelia is OpenID Certified for, and for the Relying Party profiles Authelia's external identity provider support is tested against.",
	})
}
