**Status:** {{ replace (.Get "stage" | default "not-started") "-" " " }}{{ with .Get "version" }} | **Version:** {{ . }}{{ end -}}
