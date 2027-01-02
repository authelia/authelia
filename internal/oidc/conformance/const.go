// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

// Package conformance provides the OpenID Connect 1.0 conformance suite plan and client definitions Authelia is
// certified against. It is shared by the authelia-gen conformance generator and the OIDCConformance integration suites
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

	// NameRelyingPartyImplicitIDToken is the builder name of the Implicit RP profile's modules for the 'id_token' response
	// type. The provider id is derived from the name, so the names of these profiles are short enough for it to be valid.
	NameRelyingPartyImplicitIDToken = "rp-implicit-idt" //nolint:gosec // Not a credential.

	// NameRelyingPartyImplicitIDTokenToken is the builder name of the Implicit RP profile's modules for the 'id_token token'
	// response type.
	NameRelyingPartyImplicitIDTokenToken = "rp-implicit-idt-at" //nolint:gosec // Not a credential.

	// NameRelyingPartyHybridIDToken is the builder name of the Hybrid RP profile's modules for the 'code id_token' response
	// type.
	NameRelyingPartyHybridIDToken = "rp-hybrid-idt" //nolint:gosec // Not a credential.

	// NameRelyingPartyHybridToken is the builder name of the Hybrid RP profile's modules for the 'code token' response type.
	NameRelyingPartyHybridToken = "rp-hybrid-at" //nolint:gosec // Not a credential.

	// NameRelyingPartyHybridIDTokenToken is the builder name of the Hybrid RP profile's modules for the 'code id_token token'
	// response type.
	NameRelyingPartyHybridIDTokenToken = "rp-hybrid-idt-at" //nolint:gosec // Not a credential.

	// NameRelyingPartyBackChannelLogout is the builder name of the Back-Channel RP profile.
	NameRelyingPartyBackChannelLogout = "rp-backchannel"

	// NameRelyingPartyFrontChannelLogout is the builder name of the Front-Channel RP profile.
	NameRelyingPartyFrontChannelLogout = "rp-frontchannel"

	// NameRelyingPartyRPInitiatedLogout is the builder name of the RP-Initiated RP profile.
	NameRelyingPartyRPInitiatedLogout = "rp-rpinitiated"

	// NameRelyingPartyInitiateLogin is the builder name of the 3rd Party-Init RP profile.
	NameRelyingPartyInitiateLogin = "rp-initiate-login"

	// NameRelyingPartyDynamic is the builder name of the Dynamic RP profile.
	NameRelyingPartyDynamic = "rp-dynamic"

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

	// RelyingPartyDynamicModules are the modules of the Dynamic RP profile. The conformance suite only knows a client in the
	// module it registered with, so each of them needs a provider of its own, and all of them need the request object to be
	// sent with the 'request_uri' parameter.
	RelyingPartyDynamicModules = []RelyingPartyModule{
		// These find the issuer with WebFinger, from 'acct:<alias>.<module>@<host>' and 'https://<host>/<alias>/<module>', and
		// fail when there is any request after the discovery document.
		{Suffix: "acct", Name: "oidcc-client-test-discovery-webfinger-acct"},
		{Suffix: "url", Name: "oidcc-client-test-discovery-webfinger-url"},

		// This fails when there is any request after the discovery document.
		{Suffix: "discovery", Name: "oidcc-client-test-discovery-openid-config"},
		{Suffix: "jwks", Name: "oidcc-client-test-discovery-jwks-uri-keys"},
		{Suffix: "issuer", Name: "oidcc-client-test-discovery-issuer-mismatch"},

		// This fails when there is any request after the registration.
		{Suffix: "reg", Name: "oidcc-client-test-dynamic-registration"},
		{Suffix: "req-rs256", Name: "oidcc-client-test-request-uri-signed-rs256"},

		// This needs a request object without a signature.
		{Suffix: "req-none", Name: "oidcc-client-test-request-uri-signed-none"},

		// This registers the client with the 'id_token_signed_response_alg' value 'none', and is only skipped rather than never
		// finishing when the client still signs in and then refuses the ID Token.
		{Suffix: "idt-none", Name: "oidcc-client-test-idtoken-sig-none"},
		{Suffix: "rot-pre", Name: "oidcc-client-test-signing-key-rotation-just-before-signing"},
		{Suffix: "rot", Name: "oidcc-client-test-signing-key-rotation"},
		{Suffix: "userinfo", Name: "oidcc-client-test-userinfo-signed"},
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

	// NameFAPI2SecurityProfileJWTMTLS is the builder name of the FAPI 2.0 Security Profile using private_key_jwt client
	// authentication and certificate-bound tokens.
	NameFAPI2SecurityProfileJWTMTLS = "fapi2-security-profile-jwt-mtls"

	// NameFAPI2SecurityProfileMTLSDPoP is the builder name of the FAPI 2.0 Security Profile using mutual TLS client
	// authentication and DPoP sender-constrained tokens.
	NameFAPI2SecurityProfileMTLSDPoP = "fapi2-security-profile-mtls-dpop"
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
