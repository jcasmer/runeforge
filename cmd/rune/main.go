// Comando rune: la CLI del flujo agéntico de Runeforge.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jcasmer/runeforge"
	"github.com/jcasmer/runeforge/internal/hook"
	"github.com/jcasmer/runeforge/internal/spec"
)

const usage = `Uso: rune <comando> [opciones]

Comandos:
  version                    muestra la versión
  init                       crea .rune/project.yaml desde la plantilla, si no existe
  doctor                     comprueba que el proyecto esté listo para el flujo
  validate                   valida épicas, historias y project.yaml de una carpeta .rune
  story mark <id> -pasa=...  registra el resultado de un intento de una historia
  cover -min <N> <perfil>    falla si la cobertura de un perfil de Go queda bajo N
  hook <nombre>              ejecuta un hook de Claude Code (lee el JSON de stdin)
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		_, _ = fmt.Fprintln(stdout, runeforge.Version())
		return 0
	case "init":
		return initCmd(args[1:], stdout, stderr)
	case "doctor":
		return doctor(args[1:], stdout, stderr)
	case "validate":
		return validate(args[1:], stdout, stderr)
	case "story":
		return story(args[1:], stdout, stderr)
	case "cover":
		return cover(args[1:], stdout, stderr)
	case "hook":
		if len(args) != 2 {
			_, _ = fmt.Fprintf(stderr, "Uso: rune hook <%s>\n", strings.Join(spec.HookNames, "|"))
			return 2
		}
		return hook.Run(args[1], stdin, stderr, hook.DefaultEnv())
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
	dir := fs.String("dir", ".rune", "carpeta con epics/, stories.json y project.yaml")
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

func initCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "raíz del proyecto")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	path := filepath.Join(*root, ".rune", "project.yaml")
	if _, err := os.Stat(path); err == nil {
		_, _ = fmt.Fprintf(stdout, "%s ya existe; no se modifica\n", path)
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.WriteFile(path, runeforge.ProjectTemplate(), 0o644); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "creado %s: ajusta sus comandos al proyecto\n", path)
	return 0
}

func doctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "raíz del proyecto")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return report(spec.Doctor(*root, nil), stdout)
}

func report(checks []spec.Check, w io.Writer) int {
	for _, c := range checks {
		mark := "ok"
		if !c.OK {
			mark = "FALTA"
		}
		_, _ = fmt.Fprintf(w, "%-6s %-18s %s\n", mark, c.Name, c.Info)
	}
	if !spec.AllOK(checks) {
		_, _ = fmt.Fprintln(w, "\nEl proyecto no está listo: corrige lo marcado como FALTA.")
		return 1
	}
	_, _ = fmt.Fprintln(w, "\nEl proyecto está listo.")
	return 0
}

func story(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || args[0] != "mark" {
		_, _ = fmt.Fprint(stderr, "Uso: rune story mark <id> -pasa=true|false [-file .rune/stories.json]\n")
		return 2
	}
	id := args[1]
	fs := flag.NewFlagSet("story mark", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pasa := fs.Bool("pasa", false, "si el intento pasó")
	file := fs.String("file", filepath.Join(".rune", "stories.json"), "archivo de historias")
	if err := fs.Parse(args[2:]); err != nil {
		return 2
	}

	s, err := spec.MarkStory(*file, id, *pasa)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		if errors.Is(err, spec.ErrTopeIntentos) {
			return 3
		}
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s: pasa=%t intentos=%d\n", s.ID, s.Pasa, s.Intentos)
	return 0
}

func cover(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cover", flag.ContinueOnError)
	fs.SetOutput(stderr)
	minimum := fs.Float64("min", 0, "porcentaje mínimo de sentencias cubiertas")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || *minimum <= 0 || *minimum > 100 {
		_, _ = fmt.Fprint(stderr, "Uso: rune cover -min <1-100> <perfil de go test -coverprofile>\n")
		return 2
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	pct, err := spec.GoCoverage(data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", fs.Arg(0), err)
		return 1
	}
	if pct < *minimum {
		_, _ = fmt.Fprintf(stderr, "cobertura %.1f%%, bajo el mínimo de %.1f%%\n", pct, *minimum)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "cobertura %.1f%% (mínimo %.1f%%)\n", pct, *minimum)
	return 0
}
