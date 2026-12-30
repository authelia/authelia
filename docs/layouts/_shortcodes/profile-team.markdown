{{- $profiles := (partialCached "authelia/data" site site.Version.Name).profiles -}}
{{- with index $profiles.teams (.Get "name") -}}
{{- $header := $.Get "header" | default "####" -}}
{{ .description }}

{{ $header }} Responsibilities
{{ range .responsibilities }}
- {{ . }}
{{- end }}

{{ $header }} Members
{{ range .people }}
{{- $person := index $profiles.people . }}
- [{{ $person.display }}]({{ printf "%s/%s/" (absURL "contributors") . }})
{{- end }}
{{- end -}}
