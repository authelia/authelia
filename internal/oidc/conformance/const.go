// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Package conformance provides the OpenID Connect 1.0 conformance suite plan and client definitions Authelia is
// certified against. It is shared by the authelia-gen conformance generator and the OIDCConformance integration suite
// so that a plan's client identifiers, secrets and redirect URIs cannot drift from the clients Authelia is configured
// with.
package conformance

const (
	// NameConfig is the builder name of the Config OP profile.
	NameConfig = "config"

	// NameBasic is the builder name of the Basic OP profile.
	NameBasic = "basic"

	// NameBasicFormPost is the builder name of the Basic OP profile using the form post response mode.
	NameBasicFormPost = "basic-form-post"

	// NameHybrid is the builder name of the Hybrid OP profile.
	NameHybrid = "hybrid"

	// NameHybridFormPost is the builder name of the Hybrid OP profile using the form post response mode.
	NameHybridFormPost = "hybrid-form-post"

	// NameImplicit is the builder name of the Implicit OP profile.
	NameImplicit = "implicit"

	// NameImplicitFormPost is the builder name of the Implicit OP profile using the form post response mode.
	NameImplicitFormPost = "implicit-form-post"

	// NameRelyingPartyBasic is the builder name of the Basic RP profile.
	NameRelyingPartyBasic = "rp-basic"

	// NameRelyingPartyBasicFormPost is the builder name of the Basic RP profile using the form post response mode.
	NameRelyingPartyBasicFormPost = "rp-basic-form-post"

	// NameRelyingPartyConfig is the builder name of the Config RP profile.
	NameRelyingPartyConfig = "rp-config"

	// NameRPInitiatedLogout is the builder name of the RP-Initiated Logout OP profile.
	NameRPInitiatedLogout = "rp-initiated-logout"

	// NameBackChannelLogout is the builder name of the Back-Channel Logout OP profile.
	NameBackChannelLogout = "backchannel-logout"

	// NameFrontChannelLogout is the builder name of the Front-Channel Logout OP profile.
	NameFrontChannelLogout = "frontchannel-logout"

	// NameSessionManagement is the builder name of the Session Management OP profile.
	NameSessionManagement = "session-management"
)

var (
	// RelyingPartyDiscoveryModules are the modules of the Config RP profile which only finish once Authelia has requested
	// the discovery document. Authelia resolves a provider once, so each of them needs a provider nothing else has used.
	RelyingPartyDiscoveryModules = []RelyingPartyModule{
		{Suffix: "discovery", Name: "oidcc-client-test-discovery-openid-config"},
		{Suffix: "jwks", Name: "oidcc-client-test-discovery-jwks-uri-keys"},
		{Suffix: "issuer", Name: "oidcc-client-test-discovery-issuer-mismatch"},
	}
)

const (
	// NameFAPI2SecurityProfile is the builder name of the FAPI 2.0 Security Profile.
	NameFAPI2SecurityProfile = "fapi2-security-profile"

	// NameFAPI2MessageSigning is the builder name of the FAPI 2.0 Message Signing profile.
	NameFAPI2MessageSigning = "fapi2-message-signing"

	// NameFAPI2SecurityProfileMTLS is the builder name of the FAPI 2.0 Security Profile using mutual TLS client
	// authentication and certificate-bound tokens.
	NameFAPI2SecurityProfileMTLS = "fapi2-security-profile-mtls"

	// NameFAPI2MessageSigningMTLS is the builder name of the FAPI 2.0 Message Signing profile using mutual TLS client
	// authentication and certificate-bound tokens.
	NameFAPI2MessageSigningMTLS = "fapi2-message-signing-mtls"
)

const (
	// NameFAPI1AdvancedMTLSByValue is the builder name of the FAPI 1.0 Advanced plan using mutual TLS client
	// authentication, requests by value and plain responses.
	NameFAPI1AdvancedMTLSByValue = "fapi1-advanced-mtls-by-value"

	// NameFAPI1AdvancedMTLSPushedJARM is the builder name of the FAPI 1.0 Advanced plan using mutual TLS client
	// authentication, pushed authorization requests and JARM responses.
	NameFAPI1AdvancedMTLSPushedJARM = "fapi1-advanced-mtls-pushed-jarm"

	// NameFAPI1AdvancedPrivateKeyJWTByValueJARM is the builder name of the FAPI 1.0 Advanced plan using private_key_jwt
	// client authentication, requests by value and JARM responses.
	NameFAPI1AdvancedPrivateKeyJWTByValueJARM = "fapi1-advanced-private-key-jwt-by-value-jarm"

	// NameFAPI1AdvancedPrivateKeyJWTPushed is the builder name of the FAPI 1.0 Advanced plan using private_key_jwt
	// client authentication, pushed authorization requests and plain responses.
	NameFAPI1AdvancedPrivateKeyJWTPushed = "fapi1-advanced-private-key-jwt-pushed"
)

// fapi2VariantMutualTLS is the value of the client_auth_type and sender_constrain variants of the FAPI 2.0 plans for
// mutual TLS.
const fapi2VariantMutualTLS = "mtls"

// fapi2RedirectURIQuerySuffix is the query the FAPI 2.0 plans append to the second client's redirect_uri, which must be
// part of its registered redirect_uri to test that a query in a registered redirect_uri is handled correctly.
const fapi2RedirectURIQuerySuffix = "?dummy1=lorem&dummy2=ipsum"
