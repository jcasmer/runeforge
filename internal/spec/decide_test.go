package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func storiesWith(t *testing.T, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stories.json")
	mustWrite(t, path, `{"historias":[
  {"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":3`+extra+`},
  {"id":"EP-01-H2","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":1},
  {"id":"EP-01-H3","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":true,"intentos":1},
  {"id":"EP-01-H4","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":2,"estado":"replanear"}
]}`)
	return path
}

func TestDecideStory(t *testing.T) {
	tests := []struct {
		name     string
		extra    string
		id       string
		decision string
		motivo   string
		check    func(Story) bool
		wantErr  string
	}{
		{"otro intento en el tope", "", "EP-01-H1", DecisionOtroIntento, "faltaba un caso límite", func(s Story) bool { return s.Extra == 1 && s.Tope() == 4 }, ""},
		{"otro intento con intentos libres", "", "EP-01-H2", DecisionOtroIntento, "m", nil, "todavía tiene intentos"},
		{"otro intento sin extra disponible", `,"extra":3,"intentos":6`, "EP-01-H1", DecisionOtroIntento, "m", nil, "hay que replanearla"},
		{"otro intento en historia que pasó", "", "EP-01-H3", DecisionOtroIntento, "m", nil, "ya pasó"},
		{"otro intento en historia replaneada", "", "EP-01-H4", DecisionOtroIntento, "m", nil, "reactívala primero"},
		{"replanear", "", "EP-01-H2", DecisionReplanear, "los criterios se contradicen", func(s Story) bool { return s.Estado == EstadoReplanear }, ""},
		{"descartar", "", "EP-01-H1", DecisionDescartar, "ya no hace falta", func(s Story) bool { return s.Estado == EstadoDescartada }, ""},
		{"descartar una que pasó", "", "EP-01-H3", DecisionDescartar, "m", nil, "ya pasó"},
		{"reactivar", "", "EP-01-H4", DecisionReactivar, "criterios corregidos", func(s Story) bool { return s.Estado == "" }, ""},
		{"reactivar una que está en el flujo", "", "EP-01-H2", DecisionReactivar, "m", nil, "ya está en el flujo"},
		{"sin motivo", "", "EP-01-H1", DecisionOtroIntento, "  ", nil, "necesita un motivo"},
		{"decisión desconocida", "", "EP-01-H1", "aprobar", "m", nil, "decisión desconocida"},
		{"historia inexistente", "", "EP-09-H1", DecisionReplanear, "m", nil, "no existe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// El intento 6 con extra 3 reemplaza el valor por defecto.
			path := storiesWith(t, "")
			if tt.extra != "" {
				data, _ := os.ReadFile(path)
				mustWrite(t, path, strings.Replace(string(data), `"intentos":3`, strings.TrimPrefix(tt.extra, ","), 1))
			}
			before, _ := os.ReadFile(path)
			s, err := DecideStory(path, tt.id, tt.decision, tt.motivo)
			checkErr(t, err, tt.wantErr)
			after, _ := os.ReadFile(path)
			if tt.wantErr != "" {
				if string(before) != string(after) {
					t.Fatal("una decisión rechazada no modifica el archivo")
				}
				return
			}
			if !tt.check(s) {
				t.Fatalf("historia después de decidir: %+v", s)
			}
			if _, err := ParseStories(after); err != nil {
				t.Fatalf("el archivo quedó inválido: %v", err)
			}
		})
	}
}

func TestDecisionsChangeTheFlow(t *testing.T) {
	path := storiesWith(t, "")
	if _, err := MarkStory(path, "EP-01-H1", false); err == nil {
		t.Fatal("en el tope no se puede marcar otro intento")
	}
	if _, err := DecideStory(path, "EP-01-H1", DecisionOtroIntento, "un caso más"); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := StoryStatus(path, "EP-01-H1"); st != StoryPending {
		t.Fatalf("con un intento extra vuelve a estar pendiente, estado %d", st)
	}
	s, err := MarkStory(path, "EP-01-H1", true)
	if err != nil || s.Intentos != 4 || !s.Pasa {
		t.Fatalf("el intento extra se puede marcar: %+v %v", s, err)
	}

	if _, err := DecideStory(path, "EP-01-H2", DecisionReplanear, "criterios ambiguos"); err != nil {
		t.Fatal(err)
	}
	if _, err := MarkStory(path, "EP-01-H2", true); err == nil || !strings.Contains(err.Error(), "reactivarla") {
		t.Fatalf("una historia replaneada no se marca: %v", err)
	}
	if _, st, _ := StoryStatus(path, "EP-01-H2"); st != StoryReplan {
		t.Fatalf("estado %d, se esperaba replanear", st)
	}
	if _, err := DecideStory(path, "EP-01-H2", DecisionDescartar, "ya no aplica"); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := StoryStatus(path, "EP-01-H2"); st != StoryDiscarded {
		t.Fatalf("estado %d, se esperaba descartada", st)
	}
}

func TestValidateStoriesExtraAndState(t *testing.T) {
	epics := map[string]bool{"EP-01": true}
	tests := []struct {
		name    string
		story   Story
		wantErr string
	}{
		{"extra válido", Story{ID: "EP-01-H1", Epica: "EP-01", Titulo: "t", Criterios: []string{"c"}, Intentos: 5, Extra: 2}, ""},
		{"intentos sobre el tope ampliado", Story{ID: "EP-01-H1", Epica: "EP-01", Titulo: "t", Criterios: []string{"c"}, Intentos: 5, Extra: 1}, "fuera de 0 a 4"},
		{"extra excesivo", Story{ID: "EP-01-H1", Epica: "EP-01", Titulo: "t", Criterios: []string{"c"}, Extra: 4}, "extra 4"},
		{"estado desconocido", Story{ID: "EP-01-H1", Epica: "EP-01", Titulo: "t", Criterios: []string{"c"}, Estado: "pausada"}, "estado \"pausada\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := ValidateStories([]Story{tt.story}, epics)
			var err error
			if len(errs) > 0 {
				err = errs[0]
			}
			checkErr(t, err, tt.wantErr)
		})
	}
}

func TestApprovals(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	if _, st, err := ApprovalStatus(dir, "prd"); err != nil || st != ApprovalMissing {
		t.Fatalf("sin aprobaciones: estado %d, %v", st, err)
	}
	if _, err := Approve(dir, "prd", "Juan", "", now); err == nil || !strings.Contains(err.Error(), "no hay nada que aprobar") {
		t.Fatalf("sin prd.md no se aprueba: %v", err)
	}
	mustWrite(t, filepath.Join(dir, "prd.md"), "   \n")
	if _, err := Approve(dir, "prd", "Juan", "", now); err == nil || !strings.Contains(err.Error(), "vacío") {
		t.Fatalf("un prd.md vacío no se aprueba: %v", err)
	}
	mustWrite(t, filepath.Join(dir, "prd.md"), "# PRD\nConciliar pagos.\n")
	if _, err := Approve(dir, "prd", " ", "", now); err == nil {
		t.Fatal("hace falta quién aprueba")
	}
	if _, err := Approve(dir, "diseño", "Juan", "", now); err == nil || !strings.Contains(err.Error(), "etapa desconocida") {
		t.Fatalf("etapa desconocida: %v", err)
	}

	a, err := Approve(dir, "prd", "Juan", "Alcance acotado a la fase 1", now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Archivo != "prd.md" || len(a.SHA256) != 64 || a.Por != "Juan" {
		t.Fatalf("aprobación incompleta: %+v", a)
	}
	if got, st, _ := ApprovalStatus(dir, "prd"); st != ApprovalApproved || got.Nota != "Alcance acotado a la fase 1" {
		t.Fatalf("aprobada: estado %d %+v", st, got)
	}
	if _, st, _ := ApprovalStatus(dir, "arquitectura"); st != ApprovalMissing {
		t.Fatal("aprobar el PRD no aprueba la arquitectura")
	}

	mustWrite(t, filepath.Join(dir, "prd.md"), "# PRD\nConciliar pagos y facturar.\n")
	if _, st, _ := ApprovalStatus(dir, "prd"); st != ApprovalStale {
		t.Fatal("si el documento cambia, la aprobación vence")
	}
	if _, err := Approve(dir, "prd", "Juan", "", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, st, _ := ApprovalStatus(dir, "prd"); st != ApprovalApproved {
		t.Fatal("una aprobación nueva cubre la versión nueva")
	}

	data, _ := os.ReadFile(filepath.Join(dir, ApprovalsFile))
	list, err := ParseApprovals(data)
	if err != nil || len(list) != 2 {
		t.Fatalf("las aprobaciones se acumulan como historial: %d %v", len(list), err)
	}
}

func TestParseApprovalsRejects(t *testing.T) {
	tests := []struct {
		name, data, wantErr string
	}{
		{"campo desconocido", `{"aprobaciones":[],"x":1}`, "unknown field"},
		{"etapa desconocida", `{"aprobaciones":[{"etapa":"deploy","archivo":"x","sha256":"` + strings.Repeat("a", 64) + `","por":"J","fecha":"2026-12-31T00:00:00Z"}]}`, "etapa desconocida"},
		{"sin hash", `{"aprobaciones":[{"etapa":"prd","archivo":"prd.md","sha256":"","por":"J","fecha":"2026-12-31T00:00:00Z"}]}`, "incompleta"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseApprovals([]byte(tt.data))
			checkErr(t, err, tt.wantErr)
		})
	}
}

func TestValidStoryID(t *testing.T) {
	for id, want := range map[string]bool{"EP-01-H1": true, "EP-123-H45": true, "EP-1-H1": false, "../EP-01-H1": false, "ep-01-h1": false, "EP-01-H1/..": false} {
		if got := ValidStoryID(id); got != want {
			t.Errorf("ValidStoryID(%q) = %t", id, got)
		}
	}
}
