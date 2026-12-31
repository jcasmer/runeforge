package spec

import "testing"

func TestParseVerdict(t *testing.T) {
	tests := []struct {
		name     string
		review   string
		approved bool
		wantErr  string
	}{
		{"aprobada", "# Revisión: PR 20\n\n## Veredicto\n\nAprobada\n\n## Hallazgos\n", true, ""},
		{"con hallazgos", "## Veredicto\nCon hallazgos bloqueantes\n", false, ""},
		{"en negrita", "## Veredicto\n\n**Aprobada**\n", true, ""},
		{"mayúsculas distintas", "## veredicto\naprobada\n", true, ""},
		{"falta la sección", "# Revisión\n\nTodo bien.\n", false, "falta la sección"},
		{"sección vacía", "## Veredicto\n\n## Hallazgos\nnada\n", false, "está vacía"},
		{"plantilla sin llenar", "## Veredicto\n\nAprobada | Con hallazgos bloqueantes\n", false, "veredicto inválido"},
		{"veredicto inventado", "## Veredicto\nAprobada con observaciones\n", false, "veredicto inválido"},
		{"solo la primera línea cuenta", "## Veredicto\nCon hallazgos bloqueantes\nAprobada\n", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseVerdict([]byte(tt.review))
			checkErr(t, err, tt.wantErr)
			if tt.wantErr == "" && got != tt.approved {
				t.Fatalf("aprobada = %t, se esperaba %t", got, tt.approved)
			}
		})
	}
}
