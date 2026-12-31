package runeforge

import (
	"os"
	"regexp"
	"testing"
)

var semver = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func TestManifest(t *testing.T) {
	m, err := LoadManifest()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		ok   bool
		msg  string
	}{
		{"nombre del plugin", m.Name == "runeforge", "name debe ser \"runeforge\", es " + m.Name},
		{"versión con forma MAYOR.MENOR.PARCHE", semver.MatchString(m.Version), "version inválida: " + m.Version},
		{"Version() devuelve la del manifiesto", Version() == m.Version, "Version() = " + Version()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.ok {
				t.Error(tt.msg)
			}
		})
	}
}

// TestNoHardcodedVersion asegura que ningún archivo fuera de plugin.json
// tenga la versión escrita a mano.
func TestNoHardcodedVersion(t *testing.T) {
	version := regexp.MustCompile(`\b\d+\.\d+\.\d+\b`)
	files := []string{
		"skills/status/SKILL.md",
		"README.md",
	}
	for _, path := range files {
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("no se pudo leer %s: %v", path, err)
			}
			if v := version.Find(data); v != nil {
				t.Errorf("%s tiene la versión %q escrita; debe leerla de plugin.json", path, v)
			}
		})
	}
}
