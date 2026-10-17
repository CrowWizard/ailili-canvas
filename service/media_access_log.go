package service

import "regexp"

var mediaAccessQuerySecret = regexp.MustCompile(`(?i)((?:ticket|x-amz-signature|x-amz-security-token|x-amz-credential)=)[A-Za-z0-9_.%/+:~-]+`)
var mediaAccessJSONSecret = regexp.MustCompile(`(?i)("(?:ticket|x-amz-signature|x-amz-security-token|x-amz-credential)"[[:space:]]*:[[:space:]]*")[^"]*`)

// RedactMediaAccessSecrets keeps reusable read grants out of provider diagnostics.
func RedactMediaAccessSecrets(value string) string {
	value = mediaAccessQuerySecret.ReplaceAllString(value, "${1}[redacted]")
	return mediaAccessJSONSecret.ReplaceAllString(value, "${1}[redacted]")
}
