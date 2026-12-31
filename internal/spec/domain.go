package spec

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// DomainFile es el documento de dominio: el glosario y las reglas de negocio
// numeradas (RN-01, RN-02…) que el PRD y las historias citan por su número.
const DomainFile = "dominio.md"

// Rule es una regla de negocio del dominio.
type Rule struct {
	ID     string // RN-01
	Titulo string
	Fuente string
	Texto  string // el cuerpo de la regla, sin la línea de la fuente
}

// Domain es lo que se lee de dominio.md.
type Domain struct {
	Reglas []Rule
}

var (
	ruleHeading = regexp.MustCompile(`^###\s+(RN-\d{2,})\s*(?::\s*(.*?))?\s*$`)
	looseRule   = regexp.MustCompile(`^#{1,6}\s+RN-`)
	sourceLine  = regexp.MustCompile(`^\s*[-*]?\s*\**Fuente\**\s*:\s*\**\s*(.*?)\s*$`)
	ruleRef     = regexp.MustCompile(`\bRN-\d{2,}\b`)
)

// ParseDomain lee las reglas de dominio.md. Cada regla va en un título
// "### RN-NN: nombre" con su texto y una línea "Fuente: ...". Devuelve las
// reglas que pudo leer y los problemas encontrados.
func ParseDomain(data []byte) (Domain, []error) {
	var d Domain
	var errs []error
	seen := map[string]bool{}
	var cur *Rule
	var body []string
	flush := func() {
		if cur == nil {
			return
		}
		cur.Texto = strings.TrimSpace(strings.Join(body, "\n"))
		switch {
		case cur.Titulo == "":
			errs = append(errs, fmt.Errorf("%s no tiene nombre: usa \"### %s: nombre corto\"", cur.ID, cur.ID))
		case cur.Texto == "":
			errs = append(errs, fmt.Errorf("%s no dice cuál es la regla", cur.ID))
		}
		if cur.Fuente == "" {
			errs = append(errs, fmt.Errorf("%s no tiene fuente: agrega \"- Fuente: documento, sección o requerimiento\"", cur.ID))
		}
		d.Reglas = append(d.Reglas, *cur)
		cur, body = nil, nil
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	inFence := ""
	for sc.Scan() {
		line := sc.Text()
		// Dentro de un bloque de código nada es un título: una línea con #
		// es código (un comentario, un encabezado de ejemplo).
		if fence := codeFence(line); fence != "" && (inFence == "" || fence == inFence) {
			if inFence == "" {
				inFence = fence
			} else {
				inFence = ""
			}
			if cur != nil {
				body = append(body, line)
			}
			continue
		}
		if inFence != "" {
			if cur != nil {
				body = append(body, line)
			}
			continue
		}
		if m := ruleHeading.FindStringSubmatch(line); m != nil {
			flush()
			if seen[m[1]] {
				errs = append(errs, fmt.Errorf("%s está repetida", m[1]))
			}
			seen[m[1]] = true
			cur = &Rule{ID: m[1], Titulo: strings.TrimSpace(m[2])}
			continue
		}
		if looseRule.MatchString(line) {
			errs = append(errs, fmt.Errorf("título de regla mal escrito: %q (usa \"### RN-NN: nombre\")", strings.TrimSpace(line)))
			continue
		}
		if strings.HasPrefix(line, "#") {
			// Otro título cierra la regla en curso.
			flush()
			continue
		}
		if cur == nil {
			continue
		}
		if m := sourceLine.FindStringSubmatch(line); m != nil && cur.Fuente == "" {
			cur.Fuente = m[1]
			continue
		}
		body = append(body, line)
	}
	flush()
	if inFence != "" {
		errs = append(errs, fmt.Errorf("un bloque de código abierto con %s no se cierra", inFence))
	}
	if err := sc.Err(); err != nil {
		errs = append(errs, err)
	}
	if len(d.Reglas) == 0 && len(errs) == 0 {
		errs = append(errs, fmt.Errorf("no hay reglas de negocio: cada una va en un título \"### RN-01: nombre\""))
	}
	return d, errs
}

// codeFence devuelve el marcador (``` o ~~~) si la línea abre o cierra un
// bloque de código.
func codeFence(line string) string {
	t := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(t, "```"):
		return "```"
	case strings.HasPrefix(t, "~~~"):
		return "~~~"
	}
	return ""
}

// IDs devuelve los números de las reglas.
func (d Domain) IDs() map[string]bool {
	ids := map[string]bool{}
	for _, r := range d.Reglas {
		ids[r.ID] = true
	}
	return ids
}

// RuleRefs devuelve las reglas que cita un texto, sin repetir y en orden.
func RuleRefs(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ruleRef.FindAllString(text, -1) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Coverage dice qué historias citan cada regla del dominio.
func Coverage(d Domain, stories []Story) map[string][]string {
	cov := map[string][]string{}
	for _, r := range d.Reglas {
		cov[r.ID] = nil
	}
	for _, s := range stories {
		for _, id := range RuleRefs(s.Titulo + "\n" + strings.Join(s.Criterios, "\n")) {
			if _, ok := cov[id]; ok && !slices.Contains(cov[id], s.ID) {
				cov[id] = append(cov[id], s.ID)
			}
		}
	}
	return cov
}

// unknownRefs devuelve las reglas que cita text y que el dominio no define.
func unknownRefs(text string, ids map[string]bool) []string {
	var out []string
	for _, id := range RuleRefs(text) {
		if !ids[id] {
			out = append(out, id)
		}
	}
	return out
}

// CheckDomain revisa dominio.md y las reglas que citan prd.md y las
// historias dadas.
func CheckDomain(dir string, stories []Story) []error { return checkDomainRefs(dir, stories) }

// checkDomainRefs revisa dominio.md y que el PRD y las historias citen solo
// reglas que existen. Sin dominio.md, citar una regla es un error: no hay
// dónde leerla.
func checkDomainRefs(dir string, stories []Story) []error {
	var errs []error
	ids := map[string]bool{}
	data, err := os.ReadFile(filepath.Join(dir, DomainFile))
	hasDomain := err == nil
	switch {
	case hasDomain:
		d, derrs := ParseDomain(data)
		for _, e := range derrs {
			errs = append(errs, fmt.Errorf("%s: %w", DomainFile, e))
		}
		ids = d.IDs()
	case !errors.Is(err, os.ErrNotExist):
		return []error{err}
	}
	missing := func(where string, refs []string) {
		if len(refs) == 0 {
			return
		}
		if !hasDomain {
			errs = append(errs, fmt.Errorf("%s cita %s, pero no hay %s", where, strings.Join(refs, ", "), DomainFile))
			return
		}
		errs = append(errs, fmt.Errorf("%s cita %s, que no está en %s", where, strings.Join(refs, ", "), DomainFile))
	}
	if prd, err := os.ReadFile(filepath.Join(dir, "prd.md")); err == nil {
		missing("prd.md", unknownRefs(string(prd), ids))
	}
	features, _ := Features(dir)
	for _, f := range features {
		rel := FeaturesDir + "/" + f + "/prd.md"
		if prd, err := os.ReadFile(filepath.Join(dir, rel)); err == nil {
			missing(rel, unknownRefs(string(prd), ids))
		}
	}
	for _, s := range stories {
		missing("stories.json: "+s.ID, unknownRefs(s.Titulo+"\n"+strings.Join(s.Criterios, "\n"), ids))
	}
	return errs
}
