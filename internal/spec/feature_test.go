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

func TestPlanReady(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	approve := func(etapa string) {
		t.Helper()
		if _, err := Approve(dir, etapa, "Juan", "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	epic := func(id, extra string) string {
		return "---\nid: " + id + "\ntitulo: t\nskills: [go-testing]\nhooks: []\nlisto_cuando:\n  - listo\n" + extra + "---\n"
	}
	write("prd.md", "# PRD")
	write("architecture.md", "# Arq")
	write("features/reembolsos/prd.md", "# PRD reembolsos")
	write("epics/EP-01.md", epic("EP-01", ""))
	write("epics/EP-04.md", epic("EP-04", "feature: reembolsos\n"))

	check := func(err error, want string) {
		t.Helper()
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Fatalf("%v, se esperaba %q", err, want)
		}
	}
	check(PlanReady(dir, ""), "falta aprobar el PRD")
	approve("prd")
	check(PlanReady(dir, ""), "falta aprobar la arquitectura")
	approve("arquitectura")
	check(PlanReady(dir, ""), "")
	check(StoryPlanReady(dir, "EP-01-H3"), "")

	// El incremento necesita su PRD; la base aprobada no alcanza.
	check(StoryPlanReady(dir, "EP-04-H1"), "el PRD del incremento reembolsos")
	approve("prd/reembolsos")
	check(StoryPlanReady(dir, "EP-04-H1"), "")
	// Si el incremento cambia la arquitectura, esos cambios también.
	write("features/reembolsos/architecture.md", "# Cambios")
	check(PlanReady(dir, "reembolsos"), "los cambios de arquitectura del incremento reembolsos")
	approve("arquitectura/reembolsos")
	check(PlanReady(dir, "reembolsos"), "")
	// Un cambio en la arquitectura base vence también el incremento.
	write("architecture.md", "# Arq cambiada")
	check(PlanReady(dir, "reembolsos"), "la arquitectura base cambió")

	check(PlanReady(dir, "Mal"), "incremento inválido")
	check(StoryPlanReady(dir, "nada"), "id de historia inválido")
	check(StoryPlanReady(dir, "EP-09-H1"), "no se pudo leer la épica EP-09")
	if _, err := EpicFeature(dir, "x"); err == nil {
		t.Fatal("id de épica inválido")
	}
	write("epics/EP-05.md", "sin encabezado")
	if _, err := EpicFeature(dir, "EP-05"); err == nil {
		t.Fatal("épica sin encabezado")
	}
	write("approvals.json", "{roto")
	check(PlanReady(dir, ""), "approvals.json")
}
