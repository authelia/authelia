// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package suites

import (
	"context"
	"maps"
	"net/url"
	"os"
	"slices"
	"time"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/oidc/conformance"
	"github.com/authelia/authelia/v4/internal/random"
)

const (
	oidcConformanceRPSuiteName   = "OIDCConformanceRP"
	oidcConformanceRPPlansFile   = "conformance-rp-plans.json"
	oidcConformanceRPClientsFile = "conformance-rp-clients.yml"

	// oidcConformanceRPDynamic is whether the Dynamic RP profile is run. Authelia doesn't support dynamic client registration,
	// WebFinger, or the 'request_uri' parameter, which every module of it needs at least one of. Once it does, the providers
	// have to be configured with them in the builder of the profile.
	oidcConformanceRPDynamic = false
)

func oidcConformanceRPGenerate() (err error) {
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
	clients.AuthenticationBackend.IdentityProviders.Clients = map[string]schema.AuthenticationBackendIdentityProvidersClient{}

	clients.IdentityProviders.OIDC.Clients = []schema.IdentityProvidersOpenIDConnectClient{newConformanceDownstreamClient()}

	builders := slices.Concat(conformance.RelyingPartyBuilders(version, "authelia", suiteURL, autheliaURL), conformance.RelyingPartyFrontChannelBuilders(version, "authelia", suiteURL, autheliaURL), conformance.RelyingPartyLogoutBuilders(version, "authelia", suiteURL, autheliaURL), conformance.RelyingPartyInitiateLoginBuilders(version, "authelia", suiteURL, autheliaURL))

	if oidcConformanceRPDynamic {
		builders = append(builders, conformance.RelyingPartyDynamicBuilders(version, "authelia", suiteURL, autheliaURL)...)
	}

	plans := oidcConformanceRelyingPartyPlans(clients, builders, oidcConformanceRelease(oidcConformanceRevision()))

	if err = oidcConformanceGenerateCertificate(suiteURL.Hostname()); err != nil {
		return err
	}

	if err = oidcConformanceWriteYAML(SuiteTmpPath(oidcConformanceRPClientsFile), clients); err != nil {
		return err
	}

	return oidcConformanceWriteJSON(SuiteTmpPath(oidcConformanceRPPlansFile), plans)
}

func oidcConformanceRelyingPartyPlans(clients *oidcConformanceClients, builders []*conformance.RelyingPartyBuilder, release string) (plans []OIDCConformancePlanFile) {
	for _, builder := range builders {
		suite := builder.Build()

		if release != "" {
			suite.Plan.Description = builder.Description(release)
		}

		maps.Copy(clients.AuthenticationBackend.IdentityProviders.Clients, suite.Providers)
		plans = append(plans, OIDCConformancePlanFile{Name: builder.Name, PlanName: suite.Plan.Name, Variant: suite.Plan.Variant, Plan: suite.Plan, Provider: builder.ProviderID(), ModuleProviders: builder.ModuleProviders(), ResponseType: builder.ResponseType})
	}

	return plans
}

func init() {
	mongodbHost := os.Getenv(oidcConformanceMongoDBHostEnv)

	dockerEnvironment := NewDockerEnvironment(oidcConformanceComposeFilesWith("internal/suites/OIDCConformanceRP/compose.yml", mongodbHost))

	setup := func(suitePath string) (err error) {
		if err = oidcConformanceRPGenerate(); err != nil {
			return err
		}

		if err = dockerEnvironment.Up(); err != nil {
			return err
		}

		if err = waitUntilAutheliaIsReady(dockerEnvironment, oidcConformanceRPSuiteName); err != nil {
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

	GlobalRegistry.Register(oidcConformanceRPSuiteName, Suite{
		SetUp:           setup,
		SetUpTimeout:    3 * time.Minute,
		OnSetupTimeout:  displayLogs,
		OnError:         displayLogs,
		TestTimeout:     20 * time.Minute,
		TearDown:        teardown,
		TearDownTimeout: 1 * time.Minute,
		Description:     "This suite runs the OpenID Foundation conformance suite's Relying Party plans against Authelia's external identity sign in.",
	})
}
