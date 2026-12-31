package runeforge

import _ "embed"

//go:embed templates/project.yaml
var projectTemplate []byte

// ProjectTemplate devuelve la plantilla de .rune/project.yaml que usa
// rune init.
func ProjectTemplate() []byte {
	return append([]byte(nil), projectTemplate...)
}
