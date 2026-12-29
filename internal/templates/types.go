// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package templates

import (
	th "html/template"
	"io"
	tt "text/template"
)

// Templates is the struct which holds all the *[html/template.Template] and *[text/template.Template] values.
type Templates struct {
	notification NotificationTemplates
	asset        AssetTemplates
	oidc         OpenIDConnectTemplates
}

// OpenIDConnectTemplates holds the templates used by the OpenID Connect 1.0 handlers.
type OpenIDConnectTemplates struct {
	formpost *th.Template
	fragment *th.Template
}

// AssetTemplates are templates for specific key assets.
type AssetTemplates struct {
	index Template
	api   OpenAPIAssetTemplates
}

// OpenAPIAssetTemplates are asset templates for the OpenAPI specification.
type OpenAPIAssetTemplates struct {
	index Template
	spec  Template
}

// NotificationTemplates are the templates for the notification system.
type NotificationTemplates struct {
	jwtIdentityVerification *EmailTemplate
	otcIdentityVerification *EmailTemplate
	event                   *EmailTemplate
}

// Template covers shared implementations between [text/template.Template] and [html/template.Template].
type Template interface {
	Execute(wr io.Writer, data any) error
	ExecuteTemplate(wr io.Writer, name string, data any) error
	Name() string
	DefinedTemplates() string
}

// Config for the Provider.
type Config struct {
	EmailTemplatesPath string
}

// EmailTemplate is the template type which contains both the html and txt versions of a template.
type EmailTemplate struct {
	HTML *th.Template
	Text *tt.Template
}

// EmailEventValues are the values used for event templates.
type EmailEventValues struct {
	Title       string
	BodyPrefix  string
	BodySuffix  string
	BodyEvent   string
	DisplayName string
	Details     map[string]any
	RemoteIP    string
}

// EmailIdentityVerificationJWTValues are the values used for the identity verification JWT templates.
type EmailIdentityVerificationJWTValues struct {
	Title              string
	DisplayName        string
	Domain             string
	RemoteIP           string
	LinkURL            string
	LinkText           string
	RevocationLinkURL  string
	RevocationLinkText string
}

// EmailIdentityVerificationOTCValues are the values used for the identity verification OTC templates.
type EmailIdentityVerificationOTCValues struct {
	Title              string
	DisplayName        string
	Domain             string
	RemoteIP           string
	OneTimeCode        string
	RevocationLinkURL  string
	RevocationLinkText string
}
