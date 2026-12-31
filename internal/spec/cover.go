package spec

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// GoCoverage calcula el porcentaje de sentencias cubiertas de un perfil de
// `go test -coverprofile`. Un bloque que aparece varias veces (con -coverpkg
// o varios paquetes) se cuenta una vez: cubierto si alguna lo cubre.
func GoCoverage(profile []byte) (float64, error) {
	sc := bufio.NewScanner(bytes.NewReader(profile))
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "mode: ") {
		return 0, fmt.Errorf("no es un perfil de cobertura de Go: falta la línea mode")
	}

	type block struct {
		stmts   int
		covered bool
	}
	blocks := map[string]*block{}
	line := 1
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		// archivo.go:10.2,12.3 2 1  → bloque, sentencias, veces ejecutado
		f := strings.Fields(text)
		if len(f) != 3 {
			return 0, fmt.Errorf("línea %d: formato inválido", line)
		}
		stmts, err1 := strconv.Atoi(f[1])
		count, err2 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil || stmts < 0 || count < 0 {
			return 0, fmt.Errorf("línea %d: números inválidos", line)
		}
		b, ok := blocks[f[0]]
		if !ok {
			b = &block{stmts: stmts}
			blocks[f[0]] = b
		}
		b.covered = b.covered || count > 0
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}

	var total, covered int
	for _, b := range blocks {
		total += b.stmts
		if b.covered {
			covered += b.stmts
		}
	}
	if total == 0 {
		return 0, fmt.Errorf("el perfil no tiene sentencias")
	}
	return 100 * float64(covered) / float64(total), nil
}
