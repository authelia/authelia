{{- /* Markdown version of a client guide. Tested versions come from the front matter. */ -}}
# {{ .Title }}
{{ with .Params.summary }}
{{ . }}
{{ end }}
{{- with .Params.client.tested_versions }}
## Tested Versions
{{ $groups := slice }}
{{- range . }}{{ $groups = $groups | append (.group | default "") }}{{ end }}
{{- $versions := . }}
{{- range $group := uniq $groups }}
{{- with $group }}
### {{ . }}
{{ end }}
{{- range $versions }}
{{- if eq (.group | default "") $group }}
- {{ .name }}: {{ with .url }}[{{ end }}{{ .version }}{{ with .url }}]({{ . }}){{ end }}
{{- end }}
{{- end }}
{{ end }}
{{- end }}
{{ partial "authelia/markdown-content.html" . }}
