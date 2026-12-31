package spec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeLookPath(installed ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, i := range installed {
			if i == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("no encontrado")
	}
}

func TestDoctor(t *testing.T) {
	tests := []struct {
		name      string
		git       bool
		project   string
		installed []string
		wantOK    bool
		wantFalta string
	}{
		{"todo listo", true, validProject, []string{"git", "go"}, true, ""},
		{"no es repo git", false, validProject, []string{"git", "go"}, false, "repositorio git"},
		{"sin project.yaml", true, "", []string{"git", "go"}, false, "project.yaml"},
		{"project.yaml inválido", true, "lint: x\n", []string{"git", "go"}, false, "project.yaml"},
		{"herramienta ausente", true, validProject, []string{"git"}, false, "go"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.git {
				if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if tt.project != "" {
				mustWrite(t, filepath.Join(root, ".rune", "project.yaml"), tt.project)
			}

			checks := Doctor(root, fakeLookPath(tt.installed...))
			if got := AllOK(checks); got != tt.wantOK {
				t.Fatalf("AllOK = %t, se esperaba %t: %+v", got, tt.wantOK, checks)
			}
			if tt.wantFalta != "" {
				found := false
				for _, c := range checks {
					if !c.OK && strings.Contains(c.Name, tt.wantFalta) {
						found = true
					}
				}
				if !found {
					t.Fatalf("se esperaba una falla en %q: %+v", tt.wantFalta, checks)
				}
			}
		})
	}
}
