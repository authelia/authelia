{{- $parts := slice (printf "**Type:** %s" (replace (.Get "type" | default "string") "," ", ")) -}}
{{- with .Get "syntax" }}{{ $parts = $parts | append (printf "**Syntax:** %s" .) }}{{ end -}}
{{- with .Get "structure" }}{{ $parts = $parts | append (printf "**Structure:** %s" .) }}{{ end -}}
{{- with .Get "default" }}{{ $parts = $parts | append (printf "**Default:** `%s`" .) }}{{ end -}}
{{- $parts = $parts | append (printf "**Required:** %s" (.Get "required" | default "yes")) -}}
{{- $ref := .Get "common" -}}
{{- if not $ref -}}
  {{- $syntax := .Get "syntax" -}}
  {{- if eq (.Get "type") "structure" }}{{ $ref = .Get "structure" }}{{ else if in (slice "duration" "address" "network") $syntax }}{{ $ref = $syntax }}{{ end -}}
{{- end -}}
{{ delimit $parts " | " }}
{{- with $ref }}

See the [common syntax and structure reference]({{ absURL (partial "authelia/version-url" "/configuration/prologue/common/") }}#{{ . }}).
{{- end }}
{{- if eq (.Get "secret") "yes" }}

This can also be defined using a [secret]({{ absURL (partial "authelia/version-url" "/configuration/methods/secrets/") }}) which is **strongly recommended** especially for containerized deployments.
{{- end -}}
