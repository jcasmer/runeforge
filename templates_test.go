package runeforge

import (
	"io/fs"
	"strings"
	"testing"
)

// TestGitHubTemplatesLeastPrivilege revisa las reglas de seguridad de los
// workflows que copia rune init -github.
func TestGitHubTemplatesLeastPrivilege(t *testing.T) {
	src := GitHubTemplates()
	workflows, err := fs.Glob(src, "workflows/*.yml")
	if err != nil || len(workflows) != 3 {
		t.Fatalf("se esperaban 3 workflows, hay %v (%v)", workflows, err)
	}
	for _, w := range workflows {
		data, err := fs.ReadFile(src, w)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(text, "\npermissions:\n  contents: read\n") {
			t.Errorf("%s: los permisos por defecto deben ser contents: read", w)
		}
		for _, forbidden := range []string{"workflows: write", "administration:", "pull_request_target", "github_token: ${{"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s: no debe contener %q", w, forbidden)
			}
		}
		if strings.Contains(text, "contents: write") && !strings.Contains(text, "persist-credentials: false") {
			t.Errorf("%s: un workflow que escribe debe hacer checkout sin credenciales guardadas", w)
		}
		if !strings.Contains(text, `plugins: "rune@runeforge"`) {
			t.Errorf("%s: debe instalar el plugin desde el marketplace", w)
		}
	}
	if _, err := fs.Stat(src, "ISSUE_TEMPLATE/historia.yml"); err != nil {
		t.Fatal("falta la plantilla de issue")
	}
}

func TestProjectTemplateIsACopy(t *testing.T) {
	a := ProjectTemplate()
	if len(a) == 0 {
		t.Fatal("la plantilla de project.yaml está vacía")
	}
	a[0] = 'X'
	if ProjectTemplate()[0] == 'X' {
		t.Fatal("ProjectTemplate debe devolver una copia")
	}
}
