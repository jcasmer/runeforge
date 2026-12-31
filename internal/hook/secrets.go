package hook

import "regexp"

// secretPatterns son formas reconocibles de credenciales. Son estrechas a
// propósito: un falso positivo enseña a desactivar el hook.
var secretPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"token de GitHub", regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36}\b`)},
	{"token de GitHub", regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{60,}`)},
	{"clave de Anthropic", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{32,}`)},
	{"clave de OpenAI", regexp.MustCompile(`\bsk-(proj-)?[A-Za-z0-9_-]{40,}`)},
	{"clave de acceso de AWS", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"clave de Google", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"token de Slack", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{"llave privada", regexp.MustCompile(`-----BEGIN (RSA |EC |DSA |OPENSSH |ENCRYPTED )?PRIVATE KEY-----`)},
}

// FindSecret devuelve el tipo del primer secreto que encuentra en text, o
// "" si no hay. Nunca devuelve el secreto: el motivo de un bloqueo queda en
// registros y no debe repetirlo.
func FindSecret(text string) string {
	for _, p := range secretPatterns {
		if p.re.MatchString(text) {
			return p.name
		}
	}
	return ""
}
