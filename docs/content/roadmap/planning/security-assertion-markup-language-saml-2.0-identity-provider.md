---
# SPDX-FileCopyrightText: 2026 Authelia
#
# SPDX-License-Identifier: Apache-2.0

title: "Security Assertion Markup Language (SAML) 2.0 Provider"
description: "The Authelia roadmap item for the SAML 2.0 Provider role enhancing interoperability with enterprise identity and access management systems and providers."
summary: "The Security Assertion Markup Language (SAML) 2.0 Provider role is a very useful but complex feature to enhance interoperability of Authelia with other products."
date: 2025-03-23T19:03:40+11:00
draft: false
images: []
weight: 225
toc: true
aliases:
  - /r/saml
seo:
  title: "" # custom title (optional)
  description: "" # custom description (recommended)
  canonical: "" # custom canonical URL (optional)
  noindex: false # false (default) or true
---

The [Security Assertion Markup Language (SAML) 2.0] Provider implementation has many of the same benefits of the
[OpenID Connect 1.0 Provider](../active/openid-connect-1.0-provider.md) implementation, but for applications which
support it instead of [OpenID Connect 1.0].

## Stages

This section represents the stages involved in implementation of this feature. The stages are either in order of
implementation due to there being an underlying requirement to implement them in this order, or in their likely order
due to how important or difficult to implement they are.

### Decide On a Library

{{< roadmap-status stage="complete" >}}

We have decided to use [authelia.com/provider/saml], which is a library we maintain. The source code is available in the
[authelia/saml-provider] repository.

There are many pitfalls with [Security Assertion Markup Language (SAML) 2.0] due to the choice to base the protocol on
XML, and maintaining the library ourselves means we can address these directly. The library supports the Identity
Provider role, which is the role Authelia will perform, including:

- Web Browser Single Sign-On started by either the application or Authelia
- Single Logout
- Signed and encrypted assertions
- The HTTP Redirect, HTTP POST, and HTTP Artifact bindings

See the [package documentation](https://pkg.go.dev/authelia.com/provider/saml) for everything it supports and its
limitations.

### Initial Implementation

{{< roadmap-status >}}

Integrate the library with Authelia so that applications can be registered and users can sign in to them with
[Security Assertion Markup Language (SAML) 2.0].

[Security Assertion Markup Language (SAML) 2.0]: https://docs.oasis-open.org/security/saml/Post2.0/sstc-saml-tech-overview-2.0.html
[OpenID Connect 1.0]: https://openid.net/connect/
[authelia.com/provider/saml]: https://pkg.go.dev/authelia.com/provider/saml
[authelia/saml-provider]: https://github.com/authelia/saml-provider
