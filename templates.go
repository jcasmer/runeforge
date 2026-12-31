package runeforge

import (
	"embed"
	"io/fs"
)

//go:embed templates/project.yaml
var projectTemplate []byte

//go:embed templates/github
var githubTemplates embed.FS

// ProjectTemplate devuelve la plantilla de .rune/project.yaml que usa
// rune init.
func ProjectTemplate() []byte {
	return append([]byte(nil), projectTemplate...)
}

// GitHubTemplates devuelve los archivos que rune init -github copia a la
// carpeta .github de un proyecto: workflows y plantilla de issue.
func GitHubTemplates() fs.FS {
	sub, err := fs.Sub(githubTemplates, "templates/github")
	if err != nil {
		panic(err) // la ruta está embebida; no puede faltar
	}
	return sub
}
