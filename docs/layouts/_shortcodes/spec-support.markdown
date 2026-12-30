{{- $titles := dict "certified" "Certified" "tested" "Conformance passed" "complete" "Complete" "partial" "Partial" "coming" "Coming soon" -}}
{{- index $titles (.Get "level") | default "None" }}{{ with .Get "version" }} ({{ . }}){{ end -}}
