// Comando runeforge: la CLI del flujo agéntico.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/jcasmer/runeforge"
	"github.com/jcasmer/runeforge/internal/spec"
)

const usage = `Uso: runeforge <comando> [opciones]

Comandos:
  version    muestra la versión
  validate   valida las épicas y historias de una carpeta .runeforge
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		_, _ = fmt.Fprintln(stdout, runeforge.Version())
		return 0
	case "validate":
		return validate(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "comando desconocido: %s\n\n%s", args[0], usage)
		return 2
	}
}

func validate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".runeforge", "carpeta con epics/ y stories.json")
	skills := fs.String("skills", "skills", "carpeta del catálogo de skills")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	errs := spec.ValidateDir(*dir, *skills)
	if len(errs) > 0 {
		_, _ = fmt.Fprintf(stderr, "%d problema(s) en %s:\n", len(errs), *dir)
		for _, err := range errs {
			_, _ = fmt.Fprintf(stderr, "  - %v\n", err)
		}
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s es válido\n", *dir)
	return 0
}
