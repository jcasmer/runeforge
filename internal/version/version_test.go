package version

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot sube desde internal/version hasta la raíz del repositorio.
const repoRoot = "../.."

func TestVersionIsSemver(t *testing.T) {
	semver := regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	if !semver.MatchString(Version) {
		t.Fatalf("Version %q no tiene la forma MAYOR.MENOR.PARCHE", Version)
	}
}

// TestVersionMatchesPluginFiles evita que la versión se desincronice entre
// el código Go, el manifiesto del plugin y la skill status.
func TestVersionMatchesPluginFiles(t *testing.T) {
	tests := []struct {
		name string
		path string
		read func(t *testing.T, data []byte) string
	}{
		{
			name: "manifiesto del plugin",
			path: ".claude-plugin/plugin.json",
			read: func(t *testing.T, data []byte) string {
				var m struct {
					Version string `json:"version"`
				}
				if err := json.Unmarshal(data, &m); err != nil {
					t.Fatalf("plugin.json no es JSON válido: %v", err)
				}
				return m.Version
			},
		},
		{
			name: "skill status",
			path: "skills/status/SKILL.md",
			read: func(t *testing.T, data []byte) string {
				if strings.Contains(string(data), "versión "+Version) {
					return Version
				}
				return "(no menciona la versión " + Version + ")"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(repoRoot, tt.path))
			if err != nil {
				t.Fatalf("no se pudo leer %s: %v", tt.path, err)
			}
			if got := tt.read(t, data); got != Version {
				t.Errorf("%s tiene %q; se esperaba %q", tt.path, got, Version)
			}
		})
	}
}
