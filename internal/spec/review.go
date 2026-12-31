package spec

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

// Los dos veredictos que acepta una revisión, tal como los escribe la
// plantilla templates/review.md.
const (
	VerdictApproved = "Aprobada"
	VerdictBlocking = "Con hallazgos bloqueantes"
)

// ParseVerdict lee el veredicto de una revisión: la primera línea con texto
// bajo el encabezado "## Veredicto". Devuelve true si está aprobada.
//
// Lo lee código, no un modelo: el resultado de la revisión decide si el PR
// puede entrar, así que un veredicto ambiguo es un error, no una aprobación.
func ParseVerdict(review []byte) (bool, error) {
	sc := bufio.NewScanner(bytes.NewReader(review))
	inSection := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") {
			if inSection {
				break
			}
			inSection = strings.EqualFold(strings.TrimSpace(strings.TrimLeft(line, "#")), "Veredicto")
			continue
		}
		if !inSection || line == "" {
			continue
		}
		v := strings.TrimSpace(strings.Trim(line, "*_`"))
		switch {
		case strings.EqualFold(v, VerdictApproved):
			return true, nil
		case strings.EqualFold(v, VerdictBlocking):
			return false, nil
		default:
			return false, fmt.Errorf("veredicto inválido %q: debe ser %q o %q", v, VerdictApproved, VerdictBlocking)
		}
	}
	if err := sc.Err(); err != nil {
		return false, err
	}
	if inSection {
		return false, fmt.Errorf("la sección Veredicto está vacía")
	}
	return false, fmt.Errorf("falta la sección \"## Veredicto\"")
}
