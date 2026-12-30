{{- $titles := dict "full" "Yes" "partial" "Partial" "legacy" "Legacy" "unknown" "Unknown" -}}
{{- $title := index $titles (.Get "support" | default "none") | default "No" -}}
{{- with .Get "link" }}[{{ $title }}]({{ . }}){{ else }}{{ $title }}{{ end -}}
