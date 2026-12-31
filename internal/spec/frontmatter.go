// Package spec lee y valida los artefactos de la planeación: épicas con
// encabezado YAML e historias en stories.json.
package spec

import (
	"fmt"
	"strings"
)

// Field es un valor del encabezado: un texto o una lista de textos.
type Field struct {
	Scalar string
	List   []string
	IsList bool
}

// parseFrontmatter separa el encabezado entre las líneas "---" del cuerpo
// del Markdown.
//
// Solo acepta un subconjunto plano de YAML, a propósito:
//
//	clave: valor
//	clave: [a, b, c]
//	clave:
//	  - elemento
//
// Cualquier otra forma es un error con su número de línea. Así el esquema se
// mantiene simple y el validador no necesita dependencias externas.
func parseFrontmatter(data []byte) (map[string]Field, string, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, "", fmt.Errorf("falta el encabezado: la primera línea debe ser ---")
	}

	fields := map[string]Field{}
	var current string // clave cuya lista "- elemento" se está leyendo

	for i := 1; i < len(lines); i++ {
		raw := lines[i]
		line := strings.TrimSpace(raw)
		n := i + 1

		if line == "---" {
			return fields, strings.Join(lines[i+1:], "\n"), nil
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "- ") || line == "-" {
			if current == "" {
				return nil, "", fmt.Errorf("línea %d: elemento de lista sin clave", n)
			}
			if raw == line {
				return nil, "", fmt.Errorf("línea %d: los elementos de lista van con sangría", n)
			}
			f := fields[current]
			f.List = append(f.List, unquote(strings.TrimSpace(strings.TrimPrefix(line, "-"))))
			fields[current] = f
			continue
		}

		if raw != line {
			return nil, "", fmt.Errorf("línea %d: sangría inesperada", n)
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, "", fmt.Errorf("línea %d: se esperaba \"clave: valor\"", n)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			return nil, "", fmt.Errorf("línea %d: clave vacía", n)
		}
		if _, dup := fields[key]; dup {
			return nil, "", fmt.Errorf("línea %d: la clave %q está repetida", n, key)
		}

		switch {
		case value == "":
			fields[key] = Field{IsList: true, List: []string{}}
			current = key
		case strings.HasPrefix(value, "["):
			if !strings.HasSuffix(value, "]") {
				return nil, "", fmt.Errorf("línea %d: lista sin cerrar", n)
			}
			fields[key] = Field{IsList: true, List: splitInline(value[1 : len(value)-1])}
			current = ""
		default:
			fields[key] = Field{Scalar: unquote(value)}
			current = ""
		}
	}
	return nil, "", fmt.Errorf("el encabezado no se cierra con ---")
}

func splitInline(s string) []string {
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, unquote(p))
		}
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
