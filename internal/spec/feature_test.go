package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStageFile(t *testing.T) {
	for etapa, want := range map[string]string{
		"prd":                     "prd.md",
		"dominio":                 "dominio.md",
		"prd/reembolsos":          "features/reembolsos/prd.md",
		"arquitectura/reembolsos": "features/reembolsos/architecture.md",
		"fuentes/reembolsos":      "",
		"dominio/reembolsos":      "",
		"prd/Reembolsos":          "",
		"prd/../x":                "",
		"prd/":                    "",
		"diseño":                  "",
	} {
		got, ok := StageFile(etapa)
		if got != want || ok != (want != "") {
			t.Errorf("StageFile(%q) = %q %v, se esperaba %q", etapa, got, ok, want)
		}
	}
	if StageID("prd", "") != "prd" || StageID("prd", "reembolsos") != "prd/reembolsos" {
		t.Fatal("StageID")
	}
}

func TestValidFeature(t *testing.T) {
	for name, want := range map[string]bool{"reembolsos": true, "pagos-2": true, "a": false, "-x": false, "Pagos": false, "con espacio": false, "../x": false, strings.Repeat("a", 41): false} {
		if ValidFeature(name) != want {
			t.Errorf("ValidFeature(%q) = %v", name, !want)
		}
	}
}

func TestFeatureApproval(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "features", "reembolsos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "features", "reembolsos", "prd.md"), []byte("# PRD de reembolsos\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := Approve(dir, "prd/reembolsos", "Juan", "", time.Now())
	if err != nil || a.Archivo != "features/reembolsos/prd.md" {
		t.Fatalf("aprobar un incremento: %+v %v", a, err)
	}
	if _, st, err := ApprovalStatus(dir, "prd/reembolsos"); err != nil || st != ApprovalApproved {
		t.Fatalf("estado: %v %v", st, err)
	}
	if _, st, _ := ApprovalStatus(dir, "prd"); st != ApprovalMissing {
		t.Fatal("la base no queda aprobada por el incremento")
	}
	if err := os.WriteFile(filepath.Join(dir, "features", "reembolsos", "prd.md"), []byte("# PRD cambiado\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := ApprovalStatus(dir, "prd/reembolsos"); st != ApprovalStale {
		t.Fatal("la aprobación del incremento vence si cambia su PRD")
	}
	if _, err := Approve(dir, "arquitectura/reembolsos", "Juan", "", time.Now()); err == nil || !strings.Contains(err.Error(), "no existe") {
		t.Fatalf("sin architecture.md en el incremento: %v", err)
	}
	if _, err := Approve(dir, "fuentes/reembolsos", "Juan", "", time.Now()); err == nil || !strings.Contains(err.Error(), "-feature") {
		t.Fatalf("las fuentes no son por incremento: %v", err)
	}
}

func TestFeaturesAndCheck(t *testing.T) {
	dir := t.TempDir()
	if got, err := Features(dir); err != nil || len(got) != 0 {
		t.Fatalf("sin incrementos: %v %v", got, err)
	}
	mk := func(rel, text string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if text != "-" {
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk("features/reembolsos/prd.md", "# PRD")
	mk("features/pagos-2/context.md", "# sin PRD")
	mk("features/Mal Nombre/prd.md", "# PRD")
	mk("features/suelto.md", "x")
	got, err := Features(dir)
	if err != nil || strings.Join(got, ",") != "pagos-2,reembolsos" {
		t.Fatalf("Features: %v %v", got, err)
	}
	errs := checkFeatures(dir, map[string]string{"EP-01": "", "EP-04": "reembolsos", "EP-05": "otro"})
	var msgs []string
	for _, e := range errs {
		msgs = append(msgs, e.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"pagos-2: falta el prd.md", "Mal Nombre: el nombre de un incremento", "suelto.md: en features/ solo van carpetas", `EP-05: el incremento "otro" no existe`} {
		if !strings.Contains(all, want) {
			t.Errorf("falta %q en:\n%s", want, all)
		}
	}
	if strings.Contains(all, "EP-04") || len(errs) != 4 {
		t.Fatalf("errores de más:\n%s", all)
	}
	// Un .rune/features que es un archivo no se puede leer.
	file := t.TempDir()
	if err := os.WriteFile(filepath.Join(file, "features"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if errs := checkFeatures(file, nil); len(errs) != 1 {
		t.Fatalf("features como archivo: %v", errs)
	}
	if _, err := Features(file); err == nil {
		t.Fatal("Features de un archivo")
	}
}
