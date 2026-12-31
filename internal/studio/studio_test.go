package studio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStageOf(t *testing.T) {
	open := &PR{State: "OPEN"}
	merged := &PR{State: "MERGED"}
	decision := &PR{State: "OPEN", Decision: true}
	tests := []struct {
		name      string
		pasa      bool
		intentos  int
		hasBranch bool
		pr        *PR
		want      Stage
	}{
		{"sin nada", false, 0, false, nil, StagePending},
		{"con rama", false, 0, true, nil, StageWorking},
		{"con un intento", false, 1, true, nil, StageWorking},
		{"PR abierto", false, 1, true, open, StageReview},
		{"tope de intentos", false, 3, true, open, StageDecision},
		{"etiqueta needs-decision", false, 2, true, decision, StageDecision},
		{"pasó aunque el PR siga abierto", true, 2, true, open, StageDone},
		{"PR mergeado", false, 1, true, merged, StageDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stageOf(tt.pasa, tt.intentos, tt.hasBranch, tt.pr); got != tt.want {
				t.Fatalf("etapa %q, se esperaba %q", got, tt.want)
			}
		})
	}
}

const storiesMain = `{"historias":[
 {"id":"EP-01-H1","epica":"EP-01","titulo":"Uno","criterios":["c"],"pasa":false,"intentos":0},
 {"id":"EP-01-H2","epica":"EP-01","titulo":"Dos","criterios":["c"],"pasa":false,"intentos":0},
 {"id":"EP-01-H3","epica":"EP-01","titulo":"Tres","criterios":["c"],"pasa":false,"intentos":0},
 {"id":"EP-01-H4","epica":"EP-01","titulo":"Cuatro","criterios":["c"],"pasa":false,"intentos":0}
]}`

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeGit responde como git a partir de un mapa de archivos por rama.
func fakeGit(current string, branches []string, files map[string]string) Runner {
	return func(dir string, args ...string) (string, error) {
		switch args[0] {
		case "symbolic-ref":
			return current + "\n", nil
		case "for-each-ref":
			return strings.Join(branches, "\n") + "\n", nil
		case "show":
			if v, ok := files[args[1]]; ok {
				return v, nil
			}
			return "", errors.New("no existe")
		}
		return "", errors.New("comando no esperado")
	}
}

func TestBuild(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	mustWrite(t, filepath.Join(root, ".rune", "epics", "EP-01.md"), "---\nid: EP-01\ntitulo: Pagos\nskills: [go-hexagonal]\nhooks: []\nlisto_cuando:\n  - x\n---\n")
	// H3 es la rama actual: su registro sale del árbol de trabajo, sin commit.
	mustWrite(t, filepath.Join(root, ".rune", "runs", "EP-01-H3.jsonl"), `{"fecha":"2026-12-31T10:00:00Z","historia":"EP-01-H3","tipo":"bloqueo","hook":"guard-edit"}`+"\n")
	mustWrite(t, filepath.Join(root, ".rune", "runs", "general.jsonl"), `{"fecha":"2026-12-31T10:00:00Z","tipo":"bloqueo","hook":"guard-bash"}`+"\n")

	storiesH1 := strings.Replace(storiesMain, `"titulo":"Uno","criterios":["c"],"pasa":false,"intentos":0`, `"titulo":"Uno","criterios":["c"],"pasa":true,"intentos":2`, 1)
	git := fakeGit("feat/ep-01-h3", []string{"feat/ep-01-h1", "origin/feat/ep-01-h1", "origin/feat/ep-01-h2", "feat/ep-01-h3"}, map[string]string{
		"feat/ep-01-h1:.rune/stories.json":               storiesH1,
		"feat/ep-01-h1:.rune/runs/EP-01-H1.jsonl":        `{"fecha":"2026-12-31T10:05:00Z","historia":"EP-01-H1","tipo":"corrida","costo_usd":0.5,"turnos":10}` + "\n" + `{"fecha":"2026-12-31T10:01:00Z","historia":"EP-01-H1","tipo":"intento","pasa":true,"intento":2}` + "\n",
		"origin/feat/ep-01-h2:.rune/stories.json":        storiesMain,
		"origin/feat/ep-01-h2:.rune/runs/EP-01-H2.jsonl": "esto no es json\n",
	})
	gh := func(dir string, args ...string) (string, error) {
		return `[{"number":7,"url":"https://github.com/x/y/pull/7","state":"OPEN","isDraft":false,"headRefName":"feat/ep-01-h2","labels":[]},
		         {"number":3,"url":"https://github.com/x/y/pull/3","state":"CLOSED","isDraft":false,"headRefName":"feat/ep-01-h2","labels":[]},
		         {"number":9,"url":"https://github.com/x/y/pull/9","state":"OPEN","isDraft":false,"headRefName":"fix/otra","labels":[]}]`, nil
	}
	fixed := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	st, err := Build(Options{Root: root, Git: git, GH: gh, Now: func() time.Time { return fixed }})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]StoryView{}
	for _, h := range st.Historias {
		by[h.ID] = h
	}

	h1 := by["EP-01-H1"]
	if h1.Stage != StageDone || !h1.Pasa || h1.Intentos != 2 || h1.Branch != "feat/ep-01-h1" {
		t.Errorf("H1 debe leerse de su rama local (no de origin) y estar lista: %+v", h1)
	}
	if len(h1.Eventos) != 2 || h1.Eventos[0].Tipo != "intento" || h1.Resumen.CostoUSD != 0.5 {
		t.Errorf("H1: eventos ordenados por fecha y resumen con costo: %+v", h1)
	}
	h2 := by["EP-01-H2"]
	if h2.Stage != StageReview || h2.PR == nil || h2.PR.Number != 7 || h2.Branch != "origin/feat/ep-01-h2" {
		t.Errorf("H2: rama de origin y el PR más reciente abierto: %+v", h2)
	}
	h3 := by["EP-01-H3"]
	if h3.Stage != StageWorking || h3.Resumen.Bloqueos["guard-edit"] != 1 {
		t.Errorf("H3: la rama actual se lee del árbol de trabajo: %+v", h3)
	}
	if by["EP-01-H4"].Stage != StagePending {
		t.Errorf("H4 sin rama está pendiente: %+v", by["EP-01-H4"])
	}
	if !st.GitHub || st.RamaActual != "feat/ep-01-h3" || len(st.Epicas) != 1 || st.Epicas[0].Titulo != "Pagos" {
		t.Errorf("estado general mal: github=%t rama=%q epicas=%+v", st.GitHub, st.RamaActual, st.Epicas)
	}
	if st.Reporte.General["guard-bash"] != 1 {
		t.Errorf("los bloqueos de general.jsonl deben contar: %+v", st.Reporte.General)
	}
	if len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "registro de EP-01-H2 inválido") {
		t.Errorf("un registro roto es un aviso, no un error: %v", st.Avisos)
	}
	if !st.Actualizado.Equal(fixed) {
		t.Errorf("hora de actualización: %v", st.Actualizado)
	}
}

func TestBuildWithoutStories(t *testing.T) {
	st, err := Build(Options{Root: t.TempDir(), Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Historias) != 0 || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "/rune:feature") {
		t.Fatalf("sin stories.json, el panel invita a planear: %+v", st)
	}
	data, _ := json.Marshal(st)
	if !strings.Contains(string(data), `"historias":[]`) {
		t.Fatal("las listas vacías van como [], no null, para el frontend")
	}
}

func TestBuildGHFailureIsAWarning(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	gh := func(string, ...string) (string, error) { return "", errors.New("gh: no autenticado") }
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil), GH: gh})
	if err != nil {
		t.Fatal(err)
	}
	if st.GitHub || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "no autenticado") {
		t.Fatalf("un fallo de gh es un aviso: %+v", st.Avisos)
	}
}

func TestBuildRejectsBadStories(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), `{"historias":[{"id":"EP-01-H1","campo_inventado":1}]}`)
	if _, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)}); err == nil {
		t.Fatal("un stories.json inválido es un error")
	}
}

func testServer(t *testing.T) http.Handler {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	return Server{
		Build:    func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) },
		Interval: 20 * time.Millisecond,
		Files:    Web(),
	}.Handler()
}

func TestServerState(t *testing.T) {
	h := testServer(t)
	tests := []struct {
		name   string
		method string
		host   string
		path   string
		code   int
	}{
		{"estado", http.MethodGet, "127.0.0.1:7777", "/api/state", 200},
		{"localhost", http.MethodGet, "localhost:7777", "/api/state", 200},
		{"host externo", http.MethodGet, "evil.example:7777", "/api/state", 403},
		{"solo GET", http.MethodPost, "127.0.0.1:7777", "/api/state", 405},
		{"página", http.MethodGet, "127.0.0.1:7777", "/", 200},
		{"vendor", http.MethodGet, "127.0.0.1:7777", "/vendor/vue.global.prod.js", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Host = tt.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.code {
				t.Fatalf("código %d, se esperaba %d: %s", rec.Code, tt.code, rec.Body.String())
			}
			if tt.code == 200 && !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") {
				t.Fatal("falta la política de seguridad de contenido")
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Host = "127.0.0.1:7777"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || len(st.Historias) != 4 {
		t.Fatalf("estado inválido: %v %s", err, rec.Body.String())
	}
}

func TestServerEvents(t *testing.T) {
	srv := httptest.NewServer(testServer(t))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	req.Host = "127.0.0.1"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var estados, sinCambios int
	for sc.Scan() && (estados < 1 || sinCambios < 2) {
		line := sc.Text()
		switch {
		case line == "event: estado":
			estados++
		case strings.HasPrefix(line, ": sin cambios"):
			sinCambios++
		}
	}
	if estados != 1 || sinCambios < 2 {
		t.Fatalf("se esperaba un estado y luego avisos sin cambios: estados=%d sin cambios=%d", estados, sinCambios)
	}
}

func TestWebFiles(t *testing.T) {
	for _, f := range []string{"index.html", "app.js", "studio.css", "vendor/vue.global.prod.js", "vendor/quasar.umd.prod.js", "vendor/quasar.prod.css", "vendor/inter.woff2", "vendor/LICENSES.md"} {
		if _, err := fs.Stat(Web(), f); err != nil {
			t.Errorf("falta %s en el binario: %v", f, err)
		}
	}
	index, _ := fs.ReadFile(Web(), "index.html")
	if strings.Contains(string(index), `src="http`) || strings.Contains(string(index), `href="http`) {
		t.Error("el panel no carga nada de internet: todo sale del binario")
	}
}

func TestBuildBranchEdgeCases(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	git := fakeGit("main", []string{"feat/ep-01-h1", "feat/ep-01-h2"}, map[string]string{
		"feat/ep-01-h1:.rune/stories.json": "{roto",
		"feat/ep-01-h2:.rune/stories.json": `{"historias":[{"id":"EP-09-H1","epica":"EP-09","titulo":"otra","criterios":["c"],"pasa":true,"intentos":1}]}`,
	})
	st, err := Build(Options{Root: root, Git: git})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "feat/ep-01-h1: stories.json inválido") {
		t.Fatalf("stories.json roto en una rama es un aviso: %v", st.Avisos)
	}
	for _, h := range st.Historias[:2] {
		if h.Stage != StageWorking || h.Pasa {
			t.Errorf("%s: sin datos válidos de la rama queda en curso con los datos de main: %+v", h.ID, h)
		}
	}
}

func TestLoadPRsInvalidJSON(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	gh := func(string, ...string) (string, error) { return "no es json", nil }
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil), GH: gh})
	if err != nil {
		t.Fatal(err)
	}
	if st.GitHub || len(st.Avisos) != 1 || !strings.Contains(st.Avisos[0], "respuesta de gh inválida") {
		t.Fatalf("respuesta de gh inválida es un aviso: %v", st.Avisos)
	}
}

func TestPRWithNeedsDecisionLabel(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".rune", "stories.json"), storiesMain)
	gh := func(string, ...string) (string, error) {
		return `[{"number":5,"url":"u","state":"OPEN","isDraft":false,"headRefName":"feat/ep-01-h1","labels":[{"name":"needs-decision"}]}]`, nil
	}
	st, err := Build(Options{Root: root, Git: fakeGit("main", []string{"feat/ep-01-h1"}, nil), GH: gh})
	if err != nil {
		t.Fatal(err)
	}
	if st.Historias[0].Stage != StageDecision {
		t.Fatalf("la etiqueta needs-decision lleva a necesita decisión: %+v", st.Historias[0])
	}
}

func TestServerBuildError(t *testing.T) {
	h := Server{Build: func() (State, error) { return State{}, errors.New("stories.json roto") }, Interval: 10 * time.Millisecond, Files: Web()}.Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "stories.json roto") {
		t.Fatalf("un error del estado es un 500 con el motivo: %d %s", rec.Code, rec.Body.String())
	}

	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if sc.Text() == "event: error" {
			return
		}
	}
	t.Fatal("el stream debe avisar el error con event: error")
}
