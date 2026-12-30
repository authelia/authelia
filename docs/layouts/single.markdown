{{- /* Markdown version of a page. */ -}}
# {{ .Title }}
{{ with .Params.summary | default .Params.description }}
{{ . }}
{{ end }}
{{ partial "authelia/markdown-content.html" . }}
