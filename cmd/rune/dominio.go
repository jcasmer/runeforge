package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jcasmer/runeforge/internal/spec"
)

// dominioCmd revisa .rune/dominio.md y muestra qué historias cubren cada
// regla de negocio. Sale con 1 si el dominio tiene problemas o si el PRD o
// una historia citan una regla que no existe. Una regla sin historias es un
// aviso, no un error: puede quedar para una fase siguiente.
func dominioCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "check" {
		_, _ = fmt.Fprintln(stderr, "Uso: rune dominio check [-dir .rune]")
		return 2
	}
	fs := flag.NewFlagSet("dominio check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".rune", "carpeta del proyecto con dominio.md")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	data, err := os.ReadFile(filepath.Join(*dir, spec.DomainFile))
	if errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintf(stderr, "no hay %s en %s: lo escribe el analista en /rune:feature\n", spec.DomainFile, *dir)
		return 1
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	d, _ := spec.ParseDomain(data)

	var stories []spec.Story
	if sdata, err := os.ReadFile(filepath.Join(*dir, "stories.json")); err == nil {
		stories, err = spec.ParseStories(sdata)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "stories.json: %v\n", err)
			return 1
		}
	}
	problems := spec.CheckDomain(*dir, stories)

	cov := spec.Coverage(d, stories)
	_, _ = fmt.Fprintf(stdout, "%d regla(s) de negocio en %s:\n", len(d.Reglas), spec.DomainFile)
	sinHistoria := 0
	for _, r := range d.Reglas {
		switch {
		case len(stories) == 0:
			_, _ = fmt.Fprintf(stdout, "  %s  %s\n", r.ID, r.Titulo)
		case len(cov[r.ID]) == 0:
			sinHistoria++
			_, _ = fmt.Fprintf(stdout, "  %s  %s  (sin historias)\n", r.ID, r.Titulo)
		default:
			_, _ = fmt.Fprintf(stdout, "  %s  %s  → %v\n", r.ID, r.Titulo, cov[r.ID])
		}
	}
	if sinHistoria > 0 {
		_, _ = fmt.Fprintf(stdout, "Aviso: %d regla(s) sin historias. Si quedan para después, anótalo en las fases siguientes del PRD.\n", sinHistoria)
	}
	if len(problems) > 0 {
		_, _ = fmt.Fprintf(stderr, "%d problema(s):\n", len(problems))
		for _, p := range problems {
			_, _ = fmt.Fprintf(stderr, "  - %v\n", p)
		}
		return 1
	}
	return 0
}
