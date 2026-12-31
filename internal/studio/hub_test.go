package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jcasmer/runeforge/internal/spec"
)

func newHub(t *testing.T) (*Hub, http.Handler) {
	t.Helper()
	h := &Hub{
		Files:      Web(),
		Token:      "secreto",
		RecentFile: filepath.Join(t.TempDir(), "runeforge", "recientes.json"),
		Project: func(root, token string) http.Handler {
			return Server{Build: func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) }, Files: Web(), RuneDir: filepath.Join(root, ".rune"), Token: token}.Handler()
		},
	}
	return h, h.Handler()
}

func getJSON(t *testing.T, h http.Handler, path string, v any) int {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Host = "127.0.0.1:7777"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if v != nil && rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
			t.Fatalf("%s: %v %s", path, err, rec.Body.String())
		}
	}
	return rec.Code
}

func TestHubHomeAndNewProject(t *testing.T) {
	h, handler := newHub(t)
	var home Home
	if code := getJSON(t, handler, "/api/inicio", &home); code != 200 || home.Proyecto != "" || len(home.Recientes) != 0 || home.Token != "secreto" || home.Selector {
		t.Fatalf("sin proyecto: %d %+v", code, home)
	}
	if code := getJSON(t, handler, "/api/state", nil); code != http.StatusConflict {
		t.Fatalf("sin proyecto, el panel responde 409: %d", code)
	}
	if code := getJSON(t, handler, "/", nil); code != 200 {
		t.Fatalf("la página se sirve igual: %d", code)
	}

	nuevo := filepath.Join(t.TempDir(), "facturacion")
	if rec := post(handler, "/api/inicio/nuevo", `{"ruta":"`+nuevo+`","crear":false}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "no existe") {
		t.Fatalf("sin crear la carpeta: %d %s", rec.Code, rec.Body.String())
	}
	rec := post(handler, "/api/inicio/nuevo", `{"ruta":"`+nuevo+`","crear":true}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Proyecto listo") {
		t.Fatalf("nuevo: %d %s", rec.Code, rec.Body.String())
	}
	if !IsProject(nuevo) || h.Root() != nuevo {
		t.Fatal("se crea .rune y queda abierto")
	}
	if data, _ := os.ReadFile(filepath.Join(nuevo, ".gitignore")); !strings.Contains(string(data), ".rune/entrada/") || !strings.Contains(string(data), ".rune/.*.tmp") {
		t.Fatalf("el proyecto nuevo ignora la bandeja y los temporales: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(nuevo, ".rune", "project.yaml")); !strings.Contains(string(data), "/rune:feature la completa") {
		t.Fatalf("project.yaml mínimo: %q", data)
	}
	var st State
	if code := getJSON(t, handler, "/api/state", &st); code != 200 || st.Proyecto != "facturacion" || st.Token != "secreto" {
		t.Fatalf("el panel del proyecto: %d %+v", code, st)
	}
	getJSON(t, handler, "/api/inicio", &home)
	if home.Proyecto != nuevo || len(home.Recientes) != 1 || !home.Recientes[0].Existe || home.Recientes[0].Nombre != "facturacion" {
		t.Fatalf("queda en los recientes: %+v", home)
	}

	// Un proyecto que ya existe no se toca.
	mustWrite(t, filepath.Join(nuevo, ".rune", "project.yaml"), "test: go test ./...\n")
	if rec := post(handler, "/api/inicio/nuevo", `{"ruta":"`+nuevo+`"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if data, _ := os.ReadFile(filepath.Join(nuevo, ".rune", "project.yaml")); string(data) != "test: go test ./...\n" {
		t.Fatal("no se pisa un proyecto existente")
	}

	if rec := post(handler, "/api/inicio/cerrar", `{}`); rec.Code != 200 || h.Root() != "" {
		t.Fatalf("cerrar: %d", rec.Code)
	}
	if code := getJSON(t, handler, "/api/state", nil); code != http.StatusConflict {
		t.Fatal("después de cerrar no hay panel")
	}
}

func TestHubOpenRecentAndForget(t *testing.T) {
	h, handler := newHub(t)
	a, b := t.TempDir(), t.TempDir()
	for _, p := range []string{a, b} {
		if err := os.MkdirAll(filepath.Join(p, ".rune"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plain := t.TempDir()
	if rec := post(handler, "/api/inicio/abrir", `{"ruta":"`+plain+`"}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "no tiene la carpeta .rune") {
		t.Fatalf("una carpeta sin .rune: %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{a, b, a} {
		if rec := post(handler, "/api/inicio/abrir", `{"ruta":"`+p+`"}`); rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
	}
	var home Home
	getJSON(t, handler, "/api/inicio", &home)
	if len(home.Recientes) != 2 || home.Recientes[0].Ruta != a || home.Recientes[1].Ruta != b {
		t.Fatalf("el último abierto va primero y sin repetir: %+v", home.Recientes)
	}
	if err := os.RemoveAll(filepath.Join(b, ".rune")); err != nil {
		t.Fatal(err)
	}
	getJSON(t, handler, "/api/inicio", &home)
	if home.Recientes[1].Existe {
		t.Fatal("un reciente que ya no es proyecto se marca")
	}
	if rec := post(handler, "/api/inicio/olvidar", `{"ruta":"`+b+`"}`); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	getJSON(t, handler, "/api/inicio", &home)
	if len(home.Recientes) != 1 {
		t.Fatalf("olvidar: %+v", home.Recientes)
	}

	for i := 0; i < MaxRecent+3; i++ {
		p := t.TempDir()
		if err := os.MkdirAll(filepath.Join(p, ".rune"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := h.Open(p); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(h.loadRecent()); got != MaxRecent {
		t.Fatalf("se recuerdan %d como máximo: %d", MaxRecent, got)
	}
}

func TestHubPickAndGuards(t *testing.T) {
	h, handler := newHub(t)
	if rec := post(handler, "/api/inicio/elegir", `{"desde":""}`); rec.Code != http.StatusNotImplemented {
		t.Fatalf("sin selector nativo: %d", rec.Code)
	}
	h.Pick = func(start string) string { return "/elegida" }
	handler = h.Handler()
	var home Home
	getJSON(t, handler, "/api/inicio", &home)
	if !home.Selector {
		t.Fatal("con selector se avisa")
	}
	if rec := post(handler, "/api/inicio/elegir", `{"desde":"/x"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), "/elegida") {
		t.Fatalf("elegir: %d %s", rec.Code, rec.Body.String())
	}

	for _, path := range []string{"/api/inicio/abrir", "/api/inicio/nuevo", "/api/inicio/elegir", "/api/inicio/cerrar", "/api/inicio/olvidar"} {
		req := httptest.NewRequest("POST", path, strings.NewReader(`{}`))
		req.Host = "127.0.0.1:7777"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:7777")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s sin token: %d", path, rec.Code)
		}
		if rec := post(handler, path, `{"x":1}`); rec.Code != 400 {
			t.Errorf("%s con un campo extra: %d", path, rec.Code)
		}
	}
	req := httptest.NewRequest("GET", "/api/inicio", nil)
	req.Host = "evil.example"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("solo peticiones locales: %d", rec.Code)
	}
	if code := getJSON(t, handler, "/api/inicio", nil); code != 200 {
		t.Fatal(code)
	}
	req = httptest.NewRequest("POST", "/api/inicio", nil)
	req.Host = "127.0.0.1:7777"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("inicio solo GET: %d", rec.Code)
	}
}

func TestInitProjectErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "archivo")
	mustWrite(t, file, "x")
	if _, err := InitProject(file, true); err == nil || !strings.Contains(err.Error(), "no es una carpeta") {
		t.Fatalf("un archivo: %v", err)
	}
	if _, err := InitProject("  ", true); err == nil {
		t.Fatal("ruta vacía")
	}
	h := &Hub{}
	if err := h.remember("/x"); err != nil || h.forget("/x") != nil {
		t.Fatal("sin archivo de recientes no se guarda nada")
	}
	bad := &Hub{RecentFile: filepath.Join(t.TempDir(), "r.json")}
	mustWrite(t, bad.RecentFile, "{roto")
	if len(bad.loadRecent()) != 0 {
		t.Fatal("un archivo de recientes roto se ignora")
	}
}

func TestExecute(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	mustWrite(t, filepath.Join(runeDir, "stories.json"), `{"historias":[
		{"id":"EP-01-H1","epica":"EP-01","titulo":"a","criterios":["c"],"pasa":true,"intentos":1},
		{"id":"EP-01-H2","epica":"EP-01","titulo":"b","criterios":["c"],"pasa":false,"intentos":0},
		{"id":"EP-02-H1","epica":"EP-02","titulo":"c","criterios":["c"],"pasa":false,"intentos":3}]}`)
	mustWrite(t, filepath.Join(runeDir, "prd.md"), "# PRD")
	mustWrite(t, filepath.Join(runeDir, "architecture.md"), "# Arq")
	epic := func(id, extra string) string {
		return "---\nid: " + id + "\ntitulo: t\nskills: [go-testing]\nhooks: []\nlisto_cuando:\n  - listo\n" + extra + "---\n"
	}
	mustWrite(t, filepath.Join(runeDir, "epics", "EP-01.md"), epic("EP-01", ""))
	mustWrite(t, filepath.Join(runeDir, "epics", "EP-02.md"), epic("EP-02", ""))
	var ran []string
	srv := Server{
		Build: func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) }, Files: Web(),
		RuneDir: runeDir, Token: "secreto",
		Run: func(prompt string) error { ran = append(ran, prompt); return nil },
	}
	h := srv.Handler()

	if rec := post(h, "/api/ejecutar", `{"historia":"EP-01-H2"}`); rec.Code != 409 || !strings.Contains(rec.Body.String(), "falta aprobar el PRD") {
		t.Fatalf("sin aprobaciones no se ejecuta: %d %s", rec.Code, rec.Body.String())
	}
	for _, etapa := range []string{"prd", "arquitectura"} {
		if _, err := spec.Approve(runeDir, etapa, "Juan", "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		body, want string
		code       int
	}{
		"historia":               {`{"historia":"EP-01-H2"}`, "/rune:historia EP-01-H2", 200},
		"épica":                  {`{"epica":"EP-01"}`, "/rune:epica EP-01", 200},
		"historia que pasó":      {`{"historia":"EP-01-H1"}`, "no está pendiente", 409},
		"historia en tope":       {`{"historia":"EP-02-H1"}`, "no está pendiente", 409},
		"épica sin nada":         {`{"epica":"EP-02"}`, "no tiene historias pendientes", 409},
		"historia que no existe": {`{"historia":"EP-09-H1"}`, "no está en stories.json", 409},
		"id inválido":            {`{"historia":"EP-01-H2 && rm"}`, "inválido", 409},
		"épica inválida":         {`{"epica":"EP-1;x"}`, "inválido", 409},
		"las dos":                {`{"historia":"EP-01-H2","epica":"EP-01"}`, "una historia o una épica", 409},
		"campo extra":            {`{"historia":"EP-01-H2","x":1}`, "cuerpo inválido", 400},
	} {
		rec := post(h, "/api/ejecutar", tc.body)
		if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// Los casos salen de un mapa, así que el orden de ejecución varía.
	sort.Strings(ran)
	if strings.Join(ran, ",") != "/rune:epica EP-01,/rune:historia EP-01-H2" {
		t.Fatalf("comandos: %v", ran)
	}

	var st State
	if getJSON(t, h, "/api/state", &st); !st.Ejecutar {
		t.Fatal("el estado avisa que se puede ejecutar")
	}
	srv.Run = func(string) error { return errors.New("no hay terminal") }
	if rec := post(srv.Handler(), "/api/ejecutar", `{"historia":"EP-01-H2"}`); rec.Code != 500 || !strings.Contains(rec.Body.String(), "no hay terminal") {
		t.Fatalf("un error al abrir: %d %s", rec.Code, rec.Body.String())
	}
	srv.Run = nil
	if rec := post(srv.Handler(), "/api/ejecutar", `{"historia":"EP-01-H2"}`); rec.Code != 501 {
		t.Fatalf("sin Run: %d", rec.Code)
	}
	if err := os.Remove(filepath.Join(runeDir, "stories.json")); err != nil {
		t.Fatal(err)
	}
	srv.Run = func(string) error { return nil }
	if rec := post(srv.Handler(), "/api/ejecutar", `{"epica":"EP-01"}`); rec.Code != 409 || !strings.Contains(rec.Body.String(), "todavía no hay historias") {
		t.Fatalf("sin historias: %d %s", rec.Code, rec.Body.String())
	}
}

func TestStageTitle(t *testing.T) {
	for etapa, want := range map[string]string{"prd": "PRD", "fuentes": "Fuentes", "arquitectura": "Arquitectura"} {
		if got := stageTitle(etapa); got != want {
			t.Errorf("stageTitle(%q) = %q", etapa, got)
		}
	}
}

func TestInitProjectCannotCreate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "archivo")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InitProject(filepath.Join(file, "nuevo"), true); err == nil {
		t.Fatal("no se puede crear una carpeta dentro de un archivo")
	}
	h := &Hub{RecentFile: filepath.Join(file, "recientes.json")}
	if err := h.remember(t.TempDir()); err == nil {
		t.Fatal("los recientes dentro de un archivo")
	}
	if err := (&Hub{}).remember("x"); err != nil {
		t.Fatal("sin archivo de recientes no se guarda nada")
	}
	if err := (&Hub{}).forget("x"); err != nil {
		t.Fatal("sin archivo de recientes no hay nada que olvidar")
	}
}

func TestExecuteFeature(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	mustWrite(t, filepath.Join(runeDir, "stories.json"), `{"historias":[
		{"id":"EP-04-H1","epica":"EP-04","titulo":"a","criterios":["c"],"pasa":false,"intentos":0}]}`)
	mustWrite(t, filepath.Join(runeDir, "prd.md"), "# PRD")
	mustWrite(t, filepath.Join(runeDir, "architecture.md"), "# Arq")
	mustWrite(t, filepath.Join(runeDir, "features", "reembolsos", "prd.md"), "# PRD reembolsos")
	mustWrite(t, filepath.Join(runeDir, "epics", "EP-04.md"), "---\nid: EP-04\ntitulo: t\nskills: [go-testing]\nhooks: []\nlisto_cuando:\n  - listo\nfeature: reembolsos\n---\n")
	for _, etapa := range []string{"prd", "arquitectura"} {
		if _, err := spec.Approve(runeDir, etapa, "Juan", "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	var ran []string
	h := Server{
		Build: func() (State, error) { return Build(Options{Root: root, Git: fakeGit("main", nil, nil)}) }, Files: Web(),
		RuneDir: runeDir, Token: "secreto",
		Run: func(prompt string) error { ran = append(ran, prompt); return nil },
	}.Handler()
	for _, body := range []string{`{"historia":"EP-04-H1"}`, `{"epica":"EP-04"}`} {
		if rec := post(h, "/api/ejecutar", body); rec.Code != 409 || !strings.Contains(rec.Body.String(), "PRD del incremento reembolsos") {
			t.Fatalf("%s sin el PRD del incremento: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	if _, err := spec.Approve(runeDir, "prd/reembolsos", "Juan", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"historia":"EP-04-H1"}`, `{"epica":"EP-04"}`} {
		if rec := post(h, "/api/ejecutar", body); rec.Code != 200 {
			t.Fatalf("%s con el plan aprobado: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	if strings.Join(ran, ",") != "/rune:historia EP-04-H1,/rune:epica EP-04" {
		t.Fatalf("comandos: %v", ran)
	}
}

func TestBuildFeatures(t *testing.T) {
	root := t.TempDir()
	runeDir := filepath.Join(root, ".rune")
	epic := func(id, extra string) string {
		return "---\nid: " + id + "\ntitulo: t " + id + "\nskills: [go-testing]\nhooks: []\nlisto_cuando:\n  - listo\n" + extra + "---\n"
	}
	mustWrite(t, filepath.Join(runeDir, "stories.json"), `{"historias":[
		{"id":"EP-01-H1","epica":"EP-01","titulo":"a","criterios":["c"],"pasa":false,"intentos":0},
		{"id":"EP-04-H1","epica":"EP-04","titulo":"b","criterios":["c"],"pasa":false,"intentos":0}]}`)
	mustWrite(t, filepath.Join(runeDir, "prd.md"), "# PRD")
	mustWrite(t, filepath.Join(runeDir, "architecture.md"), "# Arq")
	mustWrite(t, filepath.Join(runeDir, "epics", "EP-01.md"), epic("EP-01", ""))
	mustWrite(t, filepath.Join(runeDir, "epics", "EP-04.md"), epic("EP-04", "feature: reembolsos\n"))
	mustWrite(t, filepath.Join(runeDir, "features", "reembolsos", "context.md"), "# Contexto")
	mustWrite(t, filepath.Join(runeDir, "features", "reembolsos", "prd.md"), "# PRD reembolsos")
	mustWrite(t, filepath.Join(runeDir, "features", "vacio", "context.md"), "# Solo contexto")
	for _, etapa := range []string{"prd", "arquitectura"} {
		if _, err := spec.Approve(runeDir, etapa, "Juan", "", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	st, err := Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Incrementos) != 2 || st.Incrementos[0].ID != "reembolsos" || st.Incrementos[1].ID != "vacio" {
		t.Fatalf("incrementos: %+v", st.Incrementos)
	}
	got := map[string]string{}
	for _, p := range st.Incrementos[0].Planeacion {
		v := fmt.Sprintf("listo=%v aprobable=%v", p.Listo, p.Aprobable)
		if p.Aprobacion != nil {
			v += " " + p.Aprobacion.Estado
		}
		got[p.ID] = v
	}
	want := map[string]string{
		"contexto/reembolsos":     "listo=true aprobable=false",
		"dominio":                 "listo=false aprobable=true falta",
		"prd/reembolsos":          "listo=true aprobable=true falta",
		"arquitectura/reembolsos": "listo=false aprobable=false",
		"epicas/reembolsos":       "listo=true aprobable=false",
		"historias/reembolsos":    "listo=true aprobable=false",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, se esperaba %q", k, got[k], v)
		}
	}
	for _, p := range st.Incrementos[1].Planeacion {
		if (p.ID == "epicas/vacio" || p.ID == "historias/vacio") && p.Listo {
			t.Errorf("un incremento sin épicas: %+v", p)
		}
	}
	byID := map[string]StoryView{}
	for _, h := range st.Historias {
		byID[h.ID] = h
	}
	if h := byID["EP-01-H1"]; h.Feature != "" || !h.PlanListo {
		t.Fatalf("historia de la base: %+v", h)
	}
	if h := byID["EP-04-H1"]; h.Feature != "reembolsos" || h.PlanListo || !strings.Contains(h.PlanFalta, "PRD del incremento reembolsos") {
		t.Fatalf("historia del incremento: %+v", h)
	}
	if st.Epicas[1].Feature != "reembolsos" {
		t.Fatalf("épicas: %+v", st.Epicas)
	}

	// Sin stories.json, los incrementos se muestran igual.
	if err := os.Remove(filepath.Join(runeDir, "stories.json")); err != nil {
		t.Fatal(err)
	}
	st, err = Build(Options{Root: root, Git: fakeGit("main", nil, nil)})
	if err != nil || len(st.Incrementos) != 2 {
		t.Fatalf("sin historias: %+v %v", st.Incrementos, err)
	}
	for _, p := range st.Incrementos[0].Planeacion {
		if p.ID == "historias/reembolsos" && p.Listo {
			t.Fatal("sin stories.json no hay historias")
		}
	}

	for etapa, want := range map[string]string{"prd/reembolsos": "PRD de reembolsos", "arquitectura/reembolsos": "Cambios de arquitectura de reembolsos"} {
		if got := stageTitle(etapa); got != want {
			t.Errorf("stageTitle(%q) = %q", etapa, got)
		}
	}
}
