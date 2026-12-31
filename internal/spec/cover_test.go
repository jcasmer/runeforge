package spec

import (
	"math"
	"testing"
)

func TestGoCoverage(t *testing.T) {
	tests := []struct {
		name    string
		profile string
		want    float64
		wantErr string
	}{
		{"todo cubierto", "mode: set\na.go:1.1,2.2 2 1\n", 100, ""},
		{"mitad", "mode: count\na.go:1.1,2.2 2 5\na.go:3.1,4.2 2 0\n", 50, ""},
		{"bloque repetido cuenta una vez", "mode: set\na.go:1.1,2.2 2 0\na.go:1.1,2.2 2 1\na.go:3.1,4.2 2 0\n", 50, ""},
		{"líneas vacías", "mode: set\n\na.go:1.1,2.2 4 1\n\n", 100, ""},
		{"sin línea mode", "a.go:1.1,2.2 2 1\n", 0, "falta la línea mode"},
		{"vacío", "", 0, "falta la línea mode"},
		{"sin sentencias", "mode: set\n", 0, "no tiene sentencias"},
		{"formato inválido", "mode: set\na.go:1.1,2.2 2\n", 0, "línea 2: formato inválido"},
		{"número inválido", "mode: set\na.go:1.1,2.2 dos 1\n", 0, "números inválidos"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GoCoverage([]byte(tt.profile))
			checkErr(t, err, tt.wantErr)
			if tt.wantErr == "" && math.Abs(got-tt.want) > 0.001 {
				t.Fatalf("cobertura %.2f, se esperaba %.2f", got, tt.want)
			}
		})
	}
}
