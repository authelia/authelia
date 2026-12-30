| Application | SHA1 | SHA256 | SHA512 | 6 Digits | 8 Digits |
|:-----------:|:----:|:------:|:------:|:--------:|:--------:|
{{- range (partialCached "authelia/data" site site.Version.Name).support.totp }}
| [{{ .name }}]({{ .url }}) | {{ cond .algorithms.SHA1 "Yes" "No" }} | {{ cond .algorithms.SHA256 "Yes" "No" }} | {{ cond .algorithms.SHA512 "Yes" "No" }} | {{ cond .digits.six "Yes" "No" }} | {{ cond .digits.eight "Yes" "No" }} |
{{- end }}