{{- $conformance := (partialCached "authelia/data" site site.Version.Name).openid.conformance -}}
Authelia is [OpenID Certified™](https://openid.net/certification/certified-openid-providers-profiles/) to the {{ delimit $conformance.certified " / " }} profiles of the [OpenID Connect™ protocol](https://openid.net/developers/how-connect-works/).
{{- with $conformance.tested }}

Authelia is not certified for these profiles right now, but passes their conformance plans in our automated tests: {{ delimit . ", " }}.
{{- end -}}
