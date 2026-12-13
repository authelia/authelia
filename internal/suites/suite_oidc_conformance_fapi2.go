// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
	"github.com/authelia/authelia/v4/internal/random"
)

const (
	oidcConformanceFAPI2SuiteName   = "OIDCConformanceFAPI2"
	oidcConformanceFAPI2PlansFile   = "conformance-fapi2-plans.json"
	oidcConformanceFAPI2ClientsFile = "conformance-fapi2-clients.yml"

	// oidcConformanceFAPI2MutualTLSURL is the base URL of the mutual TLS endpoint aliases, which is served by a listener
	// requesting the client certificate.
	oidcConformanceFAPI2MutualTLSURL = "https://mtls.example.com:8080"
)

func oidcConformanceFAPI2Generate() (err error) {
	suiteURL, err := url.ParseRequestURI(oidcConformanceBaseURL)
	if err != nil {
		return err
	}

	autheliaURL, err := url.ParseRequestURI(oidcConformanceAutheliaURL)
	if err != nil {
		return err
	}

	mutualTLSURL, err := url.ParseRequestURI(oidcConformanceFAPI2MutualTLSURL)
	if err != nil {
		return err
	}

	version := random.New().StringCustom(8, random.CharSetAlphabeticLower+random.CharSetNumeric)

	clients := &oidcConformanceClients{}
	clients.IdentityProviders.OIDC.Clients = []schema.IdentityProvidersOpenIDConnectClient{}

	var (
		plans        []OIDCConformancePlanFile
		trustAnchors []string
	)

	release := oidcConformanceRelease(oidcConformanceRevision())

	for _, builder := range conformance.FAPI2Builders(version, "implicit", "one_factor", "authelia", suiteURL, autheliaURL, mutualTLSURL) {
		var suite conformance.Suite

		if suite, err = builder.Build(); err != nil {
			return err
		}

		if release != "" {
			suite.Plan.Description = builder.Description(release)
		}

		clients.IdentityProviders.OIDC.Clients = append(clients.IdentityProviders.OIDC.Clients, suite.Clients...)
		trustAnchors = append(trustAnchors, suite.TrustAnchors...)
		plans = append(plans, OIDCConformancePlanFile{Name: suite.Name, PlanName: suite.Plan.Name, Variant: suite.Plan.Variant, Plan: suite.Plan})
	}

	if len(trustAnchors) != 0 {
		clients.IdentityProviders.OIDC.MTLS = &oidcConformanceMTLS{TrustAnchors: strings.Join(trustAnchors, "")}
	}

	if err = oidcConformanceWriteYAML(SuiteTmpPath(oidcConformanceFAPI2ClientsFile), clients); err != nil {
		return err
	}

	return oidcConformanceWriteJSON(SuiteTmpPath(oidcConformanceFAPI2PlansFile), plans)
}

func oidcConformanceFAPI2ComposeFiles(mongodbHost string) []string {
	return oidcConformanceComposeFilesWith("internal/suites/OIDCConformanceFAPI2/compose.yml", mongodbHost)
}

func init() {
	mongodbHost := os.Getenv(oidcConformanceMongoDBHostEnv)

	dockerEnvironment := NewDockerEnvironment(oidcConformanceFAPI2ComposeFiles(mongodbHost))

	setup := func(suitePath string) (err error) {
		if err = oidcConformanceFAPI2Generate(); err != nil {
			return err
		}

		if err = dockerEnvironment.Up(); err != nil {
			return err
		}

		if err = waitUntilAutheliaIsReady(dockerEnvironment, oidcConformanceFAPI2SuiteName); err != nil {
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

	GlobalRegistry.Register(oidcConformanceFAPI2SuiteName, Suite{
		SetUp:           setup,
		SetUpTimeout:    3 * time.Minute,
		OnSetupTimeout:  displayLogs,
		OnError:         displayLogs,
		TestTimeout:     60 * time.Minute,
		TearDown:        teardown,
		TearDownTimeout: 1 * time.Minute,
		Description:     "This suite runs the OpenID Foundation conformance suite's FAPI 2.0 Security Profile and Message Signing plans against Authelia configured to those profiles, each once with private_key_jwt client authentication and DPoP sender-constrained tokens, and once with mutual TLS (tls_client_auth) client authentication and certificate-bound tokens via the mutual TLS endpoint aliases, with signed authorization requests (JAR) and responses (JARM) for the latter plan.",
	})
}
