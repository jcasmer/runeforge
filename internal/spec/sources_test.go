package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const corpusIndex = `{"documentos":[
  {"id":"doc-01","titulo":"Contrato de la API","origen":"docs/api.md","resumen":"doc-01.md","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
  {"id":"doc-02","titulo":"Reglas de facturación","origen":"mcp:google-drive:reglas","resumen":"doc-02.md"}
]}`

func writeCorpus(t *testing.T) string {
	t.Helper()
	runeDir := filepath.Join(t.TempDir(), ".rune")
	mustWrite(t, filepath.Join(runeDir, SourcesDir, SourcesIndex), corpusIndex)
	mustWrite(t, filepath.Join(runeDir, SourcesDir, "doc-01.md"), "La API cobra en pesos.\n")
	mustWrite(t, filepath.Join(runeDir, SourcesDir, "doc-02.md"), "Toda factura lleva CUFE.\n")
	return runeDir
}

func TestCheckSources(t *testing.T) {
	runeDir := writeCorpus(t)
	files, errs := CheckSources(runeDir)
	if len(errs) != 0 || len(files) != 3 {
		t.Fatalf("corpus válido: %v %v", files, errs)
	}

	dir := filepath.Join(runeDir, SourcesDir)
	tests := []struct {
		name  string
		setup func()
		want  string
	}{
		{"archivo suelto", func() { mustWrite(t, filepath.Join(dir, "copia.pdf"), "x") }, "copia.pdf no está en el índice"},
		{"carpeta suelta", func() { mustWrite(t, filepath.Join(dir, "originales", "a.md"), "x") }, "carpeta originales"},
		{"resumen vacío", func() { mustWrite(t, filepath.Join(dir, "doc-01.md"), "  \n") }, "doc-01: el resumen está vacío"},
		{"resumen muy grande", func() { mustWrite(t, filepath.Join(dir, "doc-01.md"), strings.Repeat("a", MaxSummaryBytes+1)) }, "el máximo es"},
		{"falta un resumen", func() { _ = os.Remove(filepath.Join(dir, "doc-02.md")) }, "doc-02: falta el resumen"},
		{"campo fuera del esquema", func() {
			mustWrite(t, filepath.Join(dir, SourcesIndex), `{"documentos":[{"id":"doc-01","titulo":"t","origen":"o","resumen":"doc-01.md","url":"x"}]}`)
		}, "inválido"},
		{"índice vacío", func() { mustWrite(t, filepath.Join(dir, SourcesIndex), `{"documentos":[]}`) }, "no tiene documentos"},
		{"campos y nombres", func() {
			mustWrite(t, filepath.Join(dir, SourcesIndex), `{"documentos":[
				{"id":"Doc 1","titulo":"t","origen":"o","resumen":"x.md"},
				{"id":"doc-01","titulo":"","origen":"","resumen":"doc-01.md"},
				{"id":"doc-01","titulo":"t","origen":"o","resumen":"doc-01.md"},
				{"id":"doc-02","titulo":"t","origen":"o","resumen":"otro.md"}]}`)
		}, `id inválido "Doc 1"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runeDir = writeCorpus(t)
			dir = filepath.Join(runeDir, SourcesDir)
			tt.setup()
			_, errs := CheckSources(runeDir)
			joined := ""
			for _, e := range errs {
				joined += e.Error() + "\n"
			}
			if !strings.Contains(joined, tt.want) {
				t.Fatalf("se esperaba %q en:\n%s", tt.want, joined)
			}
		})
	}

	runeDir = writeCorpus(t)
	mustWrite(t, filepath.Join(runeDir, SourcesDir, SourcesIndex), `{"documentos":[
		{"id":"doc-01","titulo":"","origen":"","resumen":"doc-01.md"},
		{"id":"doc-01","titulo":"t","origen":"o","resumen":"doc-01.md"},
		{"id":"doc-02","titulo":"t","origen":"o","resumen":"otro.md"},
		{"id":"doc-03","titulo":"t","origen":"o","resumen":"doc-03.md","sha256":"ABC"}]}`)
	mustWrite(t, filepath.Join(runeDir, SourcesDir, "doc-03.md"), "x")
	_, errs = CheckSources(runeDir)
	joined := ""
	for _, e := range errs {
		joined += e.Error() + "\n"
	}
	for _, want := range []string{"falta el título", "falta el origen", "id repetido", "debe llamarse doc-02.md", "sha256 inválido"} {
		if !strings.Contains(joined, want) {
			t.Errorf("falta %q en:\n%s", want, joined)
		}
	}

	if _, errs := CheckSources(filepath.Join(t.TempDir(), ".rune")); len(errs) != 1 || !strings.Contains(errs[0].Error(), "falta .rune/fuentes/indice.json") {
		t.Fatalf("sin corpus: %v", errs)
	}
}

func TestSourcesText(t *testing.T) {
	runeDir := writeCorpus(t)
	text, err := SourcesText(runeDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2 documento(s)", "## doc-01: Contrato de la API", "Origen: mcp:google-drive:reglas", "Toda factura lleva CUFE."} {
		if !strings.Contains(text, want) {
			t.Fatalf("falta %q en:\n%s", want, text)
		}
	}
	if err := os.Remove(filepath.Join(runeDir, SourcesDir, "doc-02.md")); err != nil {
		t.Fatal(err)
	}
	if text, _ := SourcesText(runeDir); !strings.Contains(text, "(falta el resumen)") {
		t.Fatalf("un resumen que falta se marca:\n%s", text)
	}
	if _, err := SourcesText(t.TempDir()); err == nil {
		t.Fatal("sin índice")
	}
	if text, err := DocText(runeDir, "fuentes"); err != nil || !strings.Contains(text, "doc-01") {
		t.Fatalf("DocText de fuentes: %v", err)
	}
}

func TestApproveSourcesFolder(t *testing.T) {
	runeDir := writeCorpus(t)
	now := time.Now()
	a, err := Approve(runeDir, "fuentes", "Juan", "", now)
	if err != nil || a.Archivo != "fuentes/" {
		t.Fatalf("%+v %v", a, err)
	}
	if _, st, _ := ApprovalStatus(runeDir, "fuentes"); st != ApprovalApproved {
		t.Fatalf("estado %v", st)
	}
	for name, change := range map[string]func(dir string){
		"cambia un resumen":    func(dir string) { mustWrite(t, filepath.Join(dir, "doc-01.md"), "La API cobra en dólares.\n") },
		"se agrega un archivo": func(dir string) { mustWrite(t, filepath.Join(dir, "doc-03.md"), "x") },
		"se borra un resumen":  func(dir string) { _ = os.Remove(filepath.Join(dir, "doc-02.md")) },
	} {
		t.Run(name, func(t *testing.T) {
			runeDir := writeCorpus(t)
			if _, err := Approve(runeDir, "fuentes", "Juan", "", now); err != nil {
				t.Fatal(err)
			}
			change(filepath.Join(runeDir, SourcesDir))
			if _, st, _ := ApprovalStatus(runeDir, "fuentes"); st != ApprovalStale {
				t.Fatalf("la aprobación debía vencer: %v", st)
			}
		})
	}

	empty := filepath.Join(t.TempDir(), ".rune")
	if _, err := Approve(empty, "fuentes", "Juan", "", now); err == nil || !strings.Contains(err.Error(), "no hay nada que aprobar") {
		t.Fatalf("sin corpus: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(empty, SourcesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(empty, "fuentes", "Juan", "", now); err == nil || !strings.Contains(err.Error(), "vacía") {
		t.Fatalf("carpeta vacía: %v", err)
	}
	if _, err := Approve(empty, "diseño", "Juan", "", now); err == nil || !strings.Contains(err.Error(), "fuentes, dominio, prd, arquitectura") {
		t.Fatalf("etapa desconocida: %v", err)
	}
	if _, err := DocText(empty, "diseño"); err == nil {
		t.Fatal("DocText de una etapa desconocida")
	}
	if _, err := DocText(empty, "prd"); err == nil {
		t.Fatal("DocText sin PRD")
	}
}

func TestProjectSources(t *testing.T) {
	p, errs := ParseProject([]byte(projectBase + "fuentes: [docs/, mcp:google-drive]\n"))
	if len(errs) != 0 || strings.Join(p.Fuentes, ",") != "docs/,mcp:google-drive" {
		t.Fatalf("%v %v", p.Fuentes, errs)
	}
	for yaml, want := range map[string]string{
		"fuentes: docs/\n":        "debe ser una lista",
		"fuentes: [mcp:Google]\n": "mcp:<nombre>",
		"fuentes: [\"\"]\n":       "entrada vacía",
	} {
		if _, errs := ParseProject([]byte(projectBase + yaml)); len(errs) != 1 || !strings.Contains(errs[0].Error(), want) {
			t.Errorf("%q: %v", yaml, errs)
		}
	}

	if srcs, err := ProjectSources([]byte("fuentes: [docs/]\n")); err != nil || len(srcs) != 1 {
		t.Fatalf("project.yaml incompleto: %v %v", srcs, err)
	}
	if srcs, err := ProjectSources([]byte("test: x\n")); err != nil || srcs != nil {
		t.Fatalf("sin fuentes: %v %v", srcs, err)
	}
	for _, bad := range []string{"fuentes: docs/\n", "fuentes: [mcp:X]\n", "fuentes: [\n"} {
		if _, err := ProjectSources([]byte(bad)); err == nil {
			t.Errorf("%q debía fallar", bad)
		}
	}
}

func TestSourcesSymlink(t *testing.T) {
	runeDir := writeCorpus(t)
	outside := filepath.Join(t.TempDir(), "fuera.md")
	mustWrite(t, outside, "texto de fuera")
	summary := filepath.Join(runeDir, SourcesDir, "doc-02.md")
	if err := os.Remove(summary); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, summary); err != nil {
		t.Skip("sin enlaces simbólicos")
	}
	_, errs := CheckSources(runeDir)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "no es un archivo normal") {
		t.Fatalf("un resumen que es un enlace se rechaza: %v", errs)
	}
	if _, err := Approve(runeDir, "fuentes", "Juan", "", time.Now()); err == nil || !strings.Contains(err.Error(), "no es un archivo normal") {
		t.Fatalf("el hash tampoco sigue enlaces: %v", err)
	}
	if text, _ := SourcesText(runeDir); strings.Contains(text, "texto de fuera") {
		t.Fatal("el texto para revisar no sigue enlaces")
	}
	index := filepath.Join(runeDir, SourcesDir, SourcesIndex)
	if err := os.Rename(index, index+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(index+".bak", index); err != nil {
		t.Fatal(err)
	}
	if _, errs := CheckSources(runeDir); len(errs) != 1 || !strings.Contains(errs[0].Error(), "no es un archivo normal") {
		t.Fatalf("un índice que es un enlace: %v", errs)
	}
}

func TestApproveFiles(t *testing.T) {
	runeDir := writeCorpus(t)
	files, errs := CheckSources(runeDir)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	a, err := ApproveFiles(runeDir, "fuentes", files, "Juan", "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, st, _ := ApprovalStatus(runeDir, "fuentes"); st != ApprovalApproved {
		t.Fatalf("el hash de lo revisado coincide con la carpeta: %v %+v", st, a)
	}
	// Si el corpus cambió entre la revisión y la aprobación, la aprobación
	// nace vencida: aprueba lo que se revisó, no lo que hay ahora.
	files["doc-01.md"] = []byte("otra cosa")
	if _, err := ApproveFiles(runeDir, "fuentes", files, "Juan", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := ApprovalStatus(runeDir, "fuentes"); st != ApprovalStale {
		t.Fatalf("estado %v", st)
	}
	for name, tc := range map[string]struct {
		etapa string
		files map[string][]byte
		want  string
	}{
		"etapa desconocida": {"diseño", files, "etapa desconocida"},
		"etapa de archivo":  {"prd", files, "aprueba un archivo"},
		"sin archivos":      {"fuentes", nil, "vacía"},
		"sin quién":         {"fuentes", files, "falta quién"},
	} {
		por := "Juan"
		if name == "sin quién" {
			por = " "
		}
		if _, err := ApproveFiles(runeDir, tc.etapa, tc.files, por, "", time.Now()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
