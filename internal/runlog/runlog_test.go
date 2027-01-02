package runlog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/spec"
	"time"
)

func boolp(b bool) *bool { return &b }

func checkErr(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Fatalf("error inesperado: %v", err)
	case want != "" && err == nil:
		t.Fatalf("se esperaba un error con %q", want)
	case want != "" && !strings.Contains(err.Error(), want):
		t.Fatalf("error %q no contiene %q", err, want)
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    int
		wantErr string
	}{
		{"intento y bloqueo", `{"fecha":"2026-12-31T10:00:00Z","historia":"EP-01-H1","tipo":"intento","pasa":true,"intento":1}
{"fecha":"2026-12-31T10:01:00Z","historia":"EP-01-H1","tipo":"bloqueo","hook":"guard-edit","motivo":"x"}
`, 2, ""},
		{"líneas vacías", "\n\n", 0, ""},
		{"campo desconocido", `{"fecha":"2026-12-31T10:00:00Z","tipo":"corrida","modelo":"x"}`, 0, "línea 1: json: unknown field"},
		{"tipo desconocido", `{"fecha":"2026-12-31T10:00:00Z","tipo":"deploy"}`, 0, "tipo de evento desconocido"},
		{"intento sin pasa", `{"fecha":"2026-12-31T10:00:00Z","tipo":"intento","intento":1}`, 0, "necesita pasa"},
		{"bloqueo sin hook", `{"fecha":"2026-12-31T10:00:00Z","tipo":"bloqueo"}`, 0, "necesita el hook"},
		{"costo negativo", `{"fecha":"2026-12-31T10:00:00Z","tipo":"corrida","costo_usd":-1}`, 0, "negativos"},
		{"sin fecha", `{"tipo":"corrida"}`, 0, "falta la fecha"},
		{"decisión completa", `{"fecha":"2026-12-31T10:00:00Z","historia":"EP-01-H1","tipo":"decision","decision":"replanear","motivo":"m","por":"Juan"}`, 1, ""},
		{"checkpoint", `{"fecha":"2026-12-31T10:00:00Z","historia":"EP-01-H1","tipo":"checkpoint","nombre":"intento-2","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`, 1, ""},
		{"checkpoint con commit corto", `{"fecha":"2026-12-31T10:00:00Z","tipo":"checkpoint","nombre":"pruebas","commit":"abc123"}`, 0, "commit completo"},
		{"checkpoint con nombre inválido", `{"fecha":"2026-12-31T10:00:00Z","tipo":"checkpoint","nombre":"Intento 2","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`, 0, "nombre válido"},
		{"skills", `{"fecha":"2026-12-31T10:00:00Z","historia":"EP-01-H1","tipo":"skills","etapa":"qa","skills":["go-testing"]}`, 1, ""},
		{"skills de una etapa de planeación", `{"fecha":"2026-12-31T10:00:00Z","tipo":"skills","etapa":"tech-lead"}`, 1, ""},
		{"skills con etapa desconocida", `{"fecha":"2026-12-31T10:00:00Z","tipo":"skills","etapa":"ux","skills":["a"]}`, 0, "etapa desconocida"},
		{"skills con nombre inválido", `{"fecha":"2026-12-31T10:00:00Z","tipo":"skills","etapa":"qa","skills":["../x"]}`, 0, "skill inválido"},
		{"restauración sin motivo", `{"fecha":"2026-12-31T10:00:00Z","tipo":"restauracion","nombre":"pruebas","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","por":"Juan"}`, 0, "necesita el motivo"},
		{"decisión sin motivo", `{"fecha":"2026-12-31T10:00:00Z","tipo":"decision","decision":"replanear","por":"Juan"}`, 0, "necesita la decisión, el motivo"},
		{"error en la segunda línea", `{"fecha":"2026-12-31T10:00:00Z","tipo":"corrida"}
no es json`, 0, "línea 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.data))
			checkErr(t, err, tt.wantErr)
			if tt.wantErr == "" && len(got) != tt.want {
				t.Fatalf("%d eventos, se esperaban %d", len(got), tt.want)
			}
		})
	}
}

func TestAppendAndLoad(t *testing.T) {
	dir := t.TempDir()
	events := []Event{
		{Historia: "EP-01-H1", Tipo: TipoIntento, Pasa: boolp(false), Intento: 1},
		{Historia: "EP-01-H1", Tipo: TipoBloqueo, Hook: "guard-edit", Motivo: strings.Repeat("m", 500)},
		{Historia: "EP-01-H2", Tipo: TipoCorrida, CostoUSD: 0.5, DuracionMS: 60000, Turnos: 12},
		{Tipo: TipoBloqueo, Hook: "guard-bash"},
	}
	for _, e := range events {
		if err := Append(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"EP-01-H1.jsonl", "EP-01-H2.jsonl", General + ".jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, Dir, f)); err != nil {
			t.Errorf("falta %s: un archivo por historia", f)
		}
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("%d eventos, se esperaban 4", len(got))
	}
	for _, e := range got {
		if e.Fecha.IsZero() {
			t.Error("Append debe poner la fecha")
		}
		if len(e.Motivo) > maxMotivo+len("…") {
			t.Errorf("el motivo debe recortarse, mide %d", len(e.Motivo))
		}
	}
	if err := Append(dir, Event{Tipo: "deploy"}); err == nil {
		t.Fatal("Append no debe escribir un evento inválido")
	}
}

func TestAppendCutsMotivoByRunes(t *testing.T) {
	dir := t.TempDir()
	motivo := strings.Repeat("ñ", maxMotivo+50) // 2 bytes por letra
	if err := Append(dir, Event{Tipo: TipoBloqueo, Hook: "guard-edit", Motivo: motivo}); err != nil {
		t.Fatal(err)
	}
	events, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := events[0].Motivo
	if strings.ContainsRune(got, '\uFFFD') {
		t.Fatal("el recorte partió una letra")
	}
	if n := len([]rune(got)); n != maxMotivo+1 {
		t.Fatalf("el motivo tiene %d runas, se esperaban %d", n, maxMotivo+1)
	}
}

func TestLoadWithoutRuns(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil || len(got) != 0 {
		t.Fatalf("sin carpeta no hay eventos ni error: %v, %v", got, err)
	}
}

func TestLoadReportsBadFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, Dir, "EP-01-H1.jsonl"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	checkErr(t, err, "EP-01-H1.jsonl: línea 1")
}

func TestIsLogPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/repo/.rune/runs/EP-01-H1.jsonl", true},
		{`E:\app\.rune\runs\general.jsonl`, true},
		{".rune/runs/x.jsonl", true},
		{"/repo/.rune/stories.json", false},
		{"/repo/docs/runs/x.jsonl", false},
	}
	for _, tt := range tests {
		if got := IsLogPath(tt.path); got != tt.want {
			t.Errorf("IsLogPath(%q) = %t, se esperaba %t", tt.path, got, tt.want)
		}
	}
}

func TestSummarize(t *testing.T) {
	ts := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	events := []Event{
		{Fecha: ts, Historia: "EP-01-H1", Tipo: TipoIntento, Pasa: boolp(false), Intento: 1},
		{Fecha: ts, Historia: "EP-01-H1", Tipo: TipoBloqueo, Hook: "guard-edit"},
		{Fecha: ts, Historia: "EP-01-H1", Tipo: TipoGate, Hook: "gate"},
		{Fecha: ts, Historia: "EP-01-H1", Tipo: TipoIntento, Pasa: boolp(true), Intento: 2},
		{Fecha: ts, Historia: "EP-01-H1", Tipo: TipoCorrida, CostoUSD: 1.25, DuracionMS: 90000, Turnos: 30},
		{Fecha: ts, Historia: "EP-01-H2", Tipo: TipoIntento, Pasa: boolp(false), Intento: 3},
		{Fecha: ts, Historia: "EP-01-H2", Tipo: TipoCorrida, CostoUSD: 0.75, DuracionMS: 30000, Turnos: 10},
		{Fecha: ts, Tipo: TipoBloqueo, Hook: "guard-bash"},
	}
	r := Summarize(events)
	if len(r.Historias) != 2 || r.Historias[0].Historia != "EP-01-H1" {
		t.Fatalf("historias mal agrupadas u ordenadas: %+v", r.Historias)
	}
	h1, h2 := r.Historias[0], r.Historias[1]
	if !h1.Pasa || h1.Intentos != 2 || h1.Bloqueos["guard-edit"] != 1 || h1.Gates != 1 {
		t.Errorf("EP-01-H1 mal resumida: %+v", h1)
	}
	if h2.Pasa || h2.Intentos != 3 {
		t.Errorf("EP-01-H2 mal resumida: %+v", h2)
	}
	if r.Pasaron != 1 || r.Total.CostoUSD != 2.0 || r.Total.Turnos != 40 || r.Total.DuracionMS != 120000 {
		t.Errorf("totales mal: %+v (pasaron %d)", r.Total, r.Pasaron)
	}
	if r.General["guard-bash"] != 1 || r.Total.Bloqueos["guard-bash"] != 1 {
		t.Errorf("los bloqueos fuera de una historia deben contar en el total: %+v", r.General)
	}

	md := r.Markdown()
	for _, want := range []string{"| EP-01-H1 | sí | 2 | guard-edit: 1 |", "US$ 2.00", "1 de 2", "2m0s", "Bloqueos fuera de una historia: guard-bash: 1"} {
		if !strings.Contains(md, want) {
			t.Errorf("el reporte no contiene %q:\n%s", want, md)
		}
	}
	if _, err := r.JSON(); err != nil {
		t.Fatal(err)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	r := Summarize(nil)
	if !strings.Contains(r.Markdown(), "No hay registros") {
		t.Fatal("sin eventos, el reporte debe decirlo")
	}
	data, err := r.JSON()
	if err != nil || !strings.Contains(string(data), `"historias": []`) {
		t.Fatalf("el JSON vacío debe tener una lista, no null: %s %v", data, err)
	}
}

func TestCorridaFromExecution(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    Event
		wantErr string
	}{
		{"result al final", `[{"type":"system"},{"type":"assistant"},{"type":"result","total_cost_usd":0.42,"duration_ms":61000,"num_turns":18}]`,
			Event{Historia: "EP-01-H1", Tipo: TipoCorrida, CostoUSD: 0.42, DuracionMS: 61000, Turnos: 18}, ""},
		{"result sin costo", `[{"type":"result","num_turns":3}]`, Event{Historia: "EP-01-H1", Tipo: TipoCorrida, Turnos: 3}, ""},
		{"sin result", `[{"type":"assistant"}]`, Event{}, "no tiene un mensaje result"},
		{"no es json", `hola`, Event{}, "archivo de ejecución inválido"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CorridaFromExecution("EP-01-H1", []byte(tt.data))
			checkErr(t, err, tt.wantErr)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("evento %+v, se esperaba %+v", got, tt.want)
			}
		})
	}
}

func TestValidCheckpointName(t *testing.T) {
	for n, want := range map[string]bool{"pruebas": true, "intento-2": true, "a": true, "Intento": false, "-x": false, "a b": false, "../x": false, strings.Repeat("a", 41): false} {
		if got := ValidCheckpointName(n); got != want {
			t.Errorf("ValidCheckpointName(%q) = %t", n, got)
		}
	}
}

func TestSummarizeSkills(t *testing.T) {
	events := []Event{
		{Tipo: TipoSkills, Etapa: "planificador", Skills: []string{"crear-epicas"}},
		{Tipo: TipoSkills, Etapa: "ba"},
		{Historia: "EP-01-H1", Tipo: TipoSkills, Etapa: "qa", Skills: []string{"go-testing"}},
		{Historia: "EP-01-H1", Tipo: TipoSkills, Etapa: "qa", Skills: []string{"go-testing", "go-hexagonal"}},
	}
	rep := Summarize(events)
	if got := strings.Join(rep.Historias[0].Skills["qa"], ","); got != "go-testing,go-hexagonal" {
		t.Fatalf("queda la última vez que corrió la etapa: %q", got)
	}
	md := rep.Markdown()
	for _, want := range []string{"Skills por etapa:", "- Planeación: ba (ninguna); planificador (crear-epicas)", "- EP-01-H1: qa (go-testing, go-hexagonal)"} {
		if !strings.Contains(md, want) {
			t.Fatalf("falta %q en:\n%s", want, md)
		}
	}
	if md := Summarize(events[:1]).Markdown(); !strings.Contains(md, "Planeación") {
		t.Fatalf("solo con planeación también hay reporte:\n%s", md)
	}
}

func TestEtapasMatchSpec(t *testing.T) {
	if len(etapas) != len(spec.Etapas) {
		t.Fatalf("runlog tiene %d etapas y spec %d", len(etapas), len(spec.Etapas))
	}
	for _, e := range spec.Etapas {
		if !etapas[e] {
			t.Errorf("falta la etapa %q en runlog", e)
		}
	}
}

func TestSummarizeEmptyJSON(t *testing.T) {
	data, err := json.Marshal(Summarize(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"historias":[]`) {
		t.Fatalf("sin corridas, historias va como lista vacía y no null: %s", data)
	}
}

func TestAgentesMatchSpec(t *testing.T) {
	if len(agentes) != len(spec.Agentes) {
		t.Fatalf("runlog tiene %d agentes y spec %d", len(agentes), len(spec.Agentes))
	}
	for _, a := range spec.Agentes {
		if !agentes[a] {
			t.Errorf("falta el agente %q en runlog", a)
		}
	}
	ok := Event{Fecha: time.Now(), Tipo: TipoAgente, Etapa: "desarrollador", Agente: "codex"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Event{
		{Fecha: time.Now(), Tipo: TipoAgente, Etapa: "desarrollador", Agente: "cursor"},
		{Fecha: time.Now(), Tipo: TipoAgente, Etapa: "diseño", Agente: "claude"},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("%+v debería ser inválido", bad)
		}
	}
}
