// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package oidc

import (
	"time"

	"github.com/authelia/authelia/v4/internal/authorization"
	"github.com/authelia/authelia/v4/internal/configuration/schema"
)

// NewClientAuthorizationPolicy returns a ClientAuthorizationPolicy given a name and its configuration.
func NewClientAuthorizationPolicy(name string, config schema.IdentityProvidersOpenIDConnectPolicy) (policy ClientAuthorizationPolicy) {
	policy = ClientAuthorizationPolicy{
		Name:          name,
		DefaultPolicy: authorization.NewLevel(config.DefaultPolicy),
	}

	for _, r := range config.Rules {
		policy.Rules = append(policy.Rules, ClientAuthorizationPolicyRule{
			Policy:   authorization.NewLevel(r.Policy),
			Subjects: authorization.NewSubjects(r.Subjects),
			Networks: r.Networks,
		})
	}

	return policy
}

// NewClientConsentPolicy converts the config options into an oidc.ClientConsentPolicy.
func NewClientConsentPolicy(mode string, duration *time.Duration) ClientConsentPolicy {
	switch mode {
	case ClientConsentModeImplicit.String():
		return ClientConsentPolicy{Mode: ClientConsentModeImplicit}
	case ClientConsentModePreConfigured.String():
		return ClientConsentPolicy{Mode: ClientConsentModePreConfigured, Duration: *duration}
	case ClientConsentModeExplicit.String():
		return ClientConsentPolicy{Mode: ClientConsentModeExplicit}
	default:
		return ClientConsentPolicy{Mode: ClientConsentModeExplicit}
	}
}

// NewClientRequestedAudienceMode converts the config option into an oidc.ClientRequestedAudienceMode.
func NewClientRequestedAudienceMode(mode string) ClientRequestedAudienceMode {
	switch mode {
	case ClientRequestedAudienceModeImplicit.String():
		return ClientRequestedAudienceModeImplicit
	case ClientRequestedAudienceModeExplicit.String():
		return ClientRequestedAudienceModeExplicit
	default:
		return ClientRequestedAudienceModeImplicit
	}
}

// NewClientRequestedResourceMode converts the config option into an oidc.ClientRequestedResourceMode.
func NewClientRequestedResourceMode(mode string) ClientRequestedResourceMode {
	switch mode {
	case ClientRequestedResourceModeImplicit.String():
		return ClientRequestedResourceModeImplicit
	default:
		return ClientRequestedResourceModeExplicit
	}
}

// ClientAuthorizationPolicy controls and represents a client policy.
type ClientAuthorizationPolicy struct {
	Name          string
	DefaultPolicy authorization.Level
	Rules         []ClientAuthorizationPolicyRule
}

// GetRequiredLevel returns the required authorization.Level given an authorization.Subject.
func (p *ClientAuthorizationPolicy) GetRequiredLevel(subject authorization.Subject) authorization.Level {
	for _, rule := range p.Rules {
		if rule.IsMatch(subject) {
			return rule.Policy
		}
	}

	return p.DefaultPolicy
}

// GetRequiredLevelStrictestNetwork returns the strictest authorization.Level the policy could require of an
// authorization.Subject whose IP is unknown, such as at the Token Endpoint where the request comes from the client rather
// than the user. A rule with networks which matches the subject is treated as possibly applying, so the result is never
// weaker than any level the user could be held to from any network.
func (p *ClientAuthorizationPolicy) GetRequiredLevelStrictestNetwork(subject authorization.Subject) (level authorization.Level) {
	level = authorization.Bypass

	for _, rule := range p.Rules {
		if !rule.matchesSubjectsOnly(subject) {
			continue
		}

		level = max(level, rule.Policy)

		if len(rule.Networks) == 0 {
			return level
		}
	}

	return max(level, p.DefaultPolicy)
}

// GetRequiredLevelLenientNetwork returns the most lenient authorization.Level the policy could require of an
// authorization.Subject whose IP is unknown. A rule with networks which matches the subject is treated as possibly
// applying, so the result is authorization.Denied only when the subject could not be permitted from any network. It is
// used at the Token Endpoint for a grant the user authorized when the IP of the user was not recorded, where the policy
// was already evaluated against the IP of the user during the authorization.
func (p *ClientAuthorizationPolicy) GetRequiredLevelLenientNetwork(subject authorization.Subject) (level authorization.Level) {
	level = authorization.Denied

	for _, rule := range p.Rules {
		if !rule.matchesSubjectsOnly(subject) {
			continue
		}

		level = min(level, rule.Policy)

		if len(rule.Networks) == 0 {
			return level
		}
	}

	return min(level, p.DefaultPolicy)
}

// ClientAuthorizationPolicyRule describes the authorization.Level for particular criteria relevant to OpenID Connect 1.0 Clients.
type ClientAuthorizationPolicyRule struct {
	Subjects []authorization.AccessControlSubjects
	Networks authorization.AccessControlNetworks
	Policy   authorization.Level
}

// MatchesSubjects returns true if the rule matches the subjects.
func (p *ClientAuthorizationPolicyRule) MatchesSubjects(subject authorization.Subject) (match bool) {
	if !p.matchesSubjectsOnly(subject) {
		return false
	}

	return p.Networks.IsMatch(subject)
}

func (p *ClientAuthorizationPolicyRule) matchesSubjectsOnly(subject authorization.Subject) (match bool) {
	if len(p.Subjects) == 0 {
		return true
	}

	if subject.IsAnonymous() {
		return false
	}

	for _, rule := range p.Subjects {
		if rule.IsMatch(subject) {
			return true
		}
	}

	return false
}

// IsMatch returns true if all elements of an AccessControlRule match the object and subject.
func (p *ClientAuthorizationPolicyRule) IsMatch(subject authorization.Subject) (match bool) {
	return p.MatchesSubjects(subject)
}

// ClientConsentPolicy is the consent configuration for a client.
type ClientConsentPolicy struct {
	Mode     ClientConsentMode
	Duration time.Duration
}

// String returns the string representation of the ClientConsentMode.
func (c ClientConsentPolicy) String() string {
	return c.Mode.String()
}

// ClientConsentMode represents the consent mode for a client.
type ClientConsentMode int

const (
	// ClientConsentModeExplicit means the client does not implicitly assume consent, and does not allow pre-configured
	// consent sessions.
	ClientConsentModeExplicit ClientConsentMode = iota

	// ClientConsentModePreConfigured means the client does not implicitly assume consent, but does allow pre-configured
	// consent sessions.
	ClientConsentModePreConfigured

	// ClientConsentModeImplicit means the client does implicitly assume consent, and does not allow pre-configured
	// consent sessions.
	ClientConsentModeImplicit
)

// String returns the string representation of the ClientConsentMode.
func (c ClientConsentMode) String() string {
	switch c {
	case ClientConsentModeExplicit:
		return valueExplicit
	case ClientConsentModeImplicit:
		return valueImplicit
	case ClientConsentModePreConfigured:
		return valuePreconfigured
	default:
		return ""
	}
}

// ClientRequestedAudienceMode represents the requested audience mode for a client.
type ClientRequestedAudienceMode int

const (
	// ClientRequestedAudienceModeExplicit means the client requires that the audience is explicitly requested
	// for it to be considered requested and therefore granted.
	ClientRequestedAudienceModeExplicit ClientRequestedAudienceMode = iota

	// ClientRequestedAudienceModeImplicit means the client implicitly assumes that the requested audience is all of the
	// permitted audiences when the request parameter is absent.
	ClientRequestedAudienceModeImplicit
)

// String returns the string representation of the ClientRequestedAudienceMode.
func (ram ClientRequestedAudienceMode) String() string {
	switch ram {
	case ClientRequestedAudienceModeExplicit:
		return valueExplicit
	case ClientRequestedAudienceModeImplicit:
		return valueImplicit
	default:
		return ""
	}
}

// ClientRequestedResourceMode represents the requested resource mode for a client.
type ClientRequestedResourceMode int

const (
	// ClientRequestedResourceModeExplicit means the client requires that the resource is explicitly requested
	// for it to be considered requested and therefore granted.
	ClientRequestedResourceModeExplicit ClientRequestedResourceMode = iota

	// ClientRequestedResourceModeImplicit means the client implicitly assumes that the requested resource is all of the
	// permitted resources when the audience and resource request parameters are absent.
	ClientRequestedResourceModeImplicit
)

// String returns the string representation of the ClientRequestedResourceMode.
func (rrm ClientRequestedResourceMode) String() string {
	switch rrm {
	case ClientRequestedResourceModeExplicit:
		return valueExplicit
	case ClientRequestedResourceModeImplicit:
		return valueImplicit
	default:
		return ""
	}
}
