package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{"sin argumentos", nil, 2, "Uso:"},
		{"comando desconocido", []string{"volar"}, 2, "comando desconocido"},
		{"versión", []string{"version"}, 0, "."},
		{"ejemplo válido", []string{"validate", "-dir", "../../examples/minimal/.runeforge", "-skills", "../../skills"}, 0, "es válido"},
		{"carpeta inexistente", []string{"validate", "-dir", "no-existe", "-skills", "../../skills"}, 1, "no hay épicas"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tt.args, &out, &errOut)
			if code != tt.wantCode {
				t.Fatalf("código %d, se esperaba %d (salida: %s%s)", code, tt.wantCode, out.String(), errOut.String())
			}
			if all := out.String() + errOut.String(); !strings.Contains(all, tt.wantOut) {
				t.Fatalf("la salida %q no contiene %q", all, tt.wantOut)
			}
		})
	}
}
