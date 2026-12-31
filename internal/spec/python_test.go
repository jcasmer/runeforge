package spec

import (
	"errors"
	"path/filepath"
	"testing"
)

// TestPythonSkillsCanBeAssigned comprueba que una épica de Python valida con
// el catálogo real del plugin.
func TestPythonSkillsCanBeAssigned(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "epics", "EP-01.md"), `---
id: EP-01
titulo: API de pagos en Python
skills: [python-practices, python-pytest, python-fastapi]
hooks: []
listo_cuando:
  - Las pruebas de la API de pagos pasan
---
`)
	if errs := ValidateDir(dir, "../../skills"); len(errs) > 0 {
		t.Fatalf("la épica de Python no valida: %v", errors.Join(errs...))
	}
}
