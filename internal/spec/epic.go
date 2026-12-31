package spec

import (
	"fmt"
	"regexp"
	"sort"
)

var epicID = regexp.MustCompile(`^EP-\d{2,}$`)

// ValidEpicID dice si id tiene la forma de una épica, como EP-01.
func ValidEpicID(id string) bool { return epicID.MatchString(id) }

// Epic es el encabezado de una épica.
type Epic struct {
	ID          string
	Titulo      string
	Skills      []string
	Hooks       []string
	ListoCuando []string
	// Feature es el incremento al que pertenece la épica, en
	// .rune/features/<nombre>/. Vacío: la base.
	Feature string
}

var epicKeys = map[string]bool{"id": true, "titulo": true, "skills": true, "hooks": true, "listo_cuando": true, "feature": true}

// ParseEpic lee el encabezado de una épica. Solo revisa la forma; las reglas
// de contenido están en Validate.
func ParseEpic(data []byte) (Epic, error) {
	fields, _, err := parseFrontmatter(data)
	if err != nil {
		return Epic{}, err
	}

	var unknown []string
	for k := range fields {
		if !epicKeys[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return Epic{}, fmt.Errorf("claves desconocidas: %v", unknown)
	}

	var e Epic
	var errs []error
	scalar := func(key string, dst *string) {
		f, ok := fields[key]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("falta %q", key))
		case f.IsList:
			errs = append(errs, fmt.Errorf("%q debe ser un texto, no una lista", key))
		default:
			*dst = f.Scalar
		}
	}
	list := func(key string, dst *[]string) {
		f, ok := fields[key]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("falta %q", key))
		case !f.IsList:
			errs = append(errs, fmt.Errorf("%q debe ser una lista", key))
		default:
			*dst = f.List
		}
	}
	scalar("id", &e.ID)
	scalar("titulo", &e.Titulo)
	list("skills", &e.Skills)
	list("hooks", &e.Hooks)
	list("listo_cuando", &e.ListoCuando)
	if f, ok := fields["feature"]; ok {
		if f.IsList {
			errs = append(errs, fmt.Errorf("%q debe ser un texto, no una lista", "feature"))
		} else {
			e.Feature = f.Scalar
		}
	}

	if len(errs) > 0 {
		return Epic{}, joinErrors(errs)
	}
	return e, nil
}

// Validate revisa las reglas de una épica contra el catálogo de skills
// disponibles. Devuelve todos los problemas, no solo el primero.
func (e Epic) Validate(skills map[string]bool) []error {
	var errs []error
	if !epicID.MatchString(e.ID) {
		errs = append(errs, fmt.Errorf("id %q debe tener la forma EP-01", e.ID))
	}
	if e.Titulo == "" {
		errs = append(errs, fmt.Errorf("titulo vacío"))
	}
	if e.Feature != "" && !ValidFeature(e.Feature) {
		errs = append(errs, fmt.Errorf("feature %q: el nombre de un incremento va en minúsculas, con números y guiones", e.Feature))
	}
	if len(e.Skills) == 0 {
		errs = append(errs, fmt.Errorf("skills vacía: cada épica declara al menos una"))
	}
	seen := map[string]bool{}
	for _, s := range e.Skills {
		if seen[s] {
			errs = append(errs, fmt.Errorf("skill %q repetida", s))
		}
		seen[s] = true
		if !skills[s] {
			errs = append(errs, fmt.Errorf("skill %q no existe en el catálogo", s))
		}
	}
	if len(e.ListoCuando) == 0 {
		errs = append(errs, fmt.Errorf("listo_cuando vacío: la épica no tiene cómo cerrarse"))
	}
	for i, c := range e.ListoCuando {
		if c == "" {
			errs = append(errs, fmt.Errorf("listo_cuando[%d] vacío", i))
		}
	}
	return errs
}
