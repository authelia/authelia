{{- /* Markdown version of a client guide. Tested versions come from the front matter, and markup which only matters to the HTML version is replaced or removed. */ -}}
{{- $content := .RawContent -}}
{{- if findRE `(?m)^<div class="au-` $content 1 -}}
  {{- $content = replaceRE `(?m)^(?:<div class="au-[^"]*">|</div>)\n+` "" $content -}}
{{- end -}}
{{- $content = replaceRE `(?m)^\{\{< steps-nav(?: [^\n]*)? >\}\}\n+` "" $content -}}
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
{{ $content -}}
