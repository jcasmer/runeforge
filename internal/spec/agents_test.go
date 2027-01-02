package spec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const agentsBase = "test: go test ./...\nherramientas: [go]\npruebas: [\"*_test.go\"]\nramas_protegidas: [main]\n"

func TestProjectAgents(t *testing.T) {
	p, errs := ParseProject([]byte(agentsBase))
	if len(errs) != 0 || p.AgentFor("desarrollador") != "claude" || len(p.AgentWarnings()) != 0 {
		t.Fatalf("sin agentes, todo con claude y sin avisos: %+v %v", p, errs)
	}
	p, errs = ParseProject([]byte(agentsBase + "agente: claude\nagente_arquitecto: gemini\nagente_desarrollador: codex\nagente_tech_lead: antigravity\n"))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	for etapa, want := range map[string]string{"analista": "claude", "arquitecto": "gemini", "desarrollador": "codex", "tech-lead": "antigravity"} {
		if got := p.AgentFor(etapa); got != want {
			t.Errorf("%s: %s, se esperaba %s", etapa, got, want)
		}
	}
	if len(p.AgentWarnings()) != 0 {
		t.Fatal("tech lead y desarrollador distintos: sin aviso")
	}
	p, _ = ParseProject([]byte(agentsBase + "agente: gemini\n"))
	if w := p.AgentWarnings(); len(w) != 1 || !strings.Contains(w[0], "mismo agente (gemini)") {
		t.Fatalf("mismo agente para desarrollar y revisar: %v", w)
	}
	for yaml, want := range map[string]string{
		"agente: cursor\n":           `agente desconocido "cursor"`,
		"agente_desarrollador: x\n":  `agente_desarrollador: agente desconocido "x"`,
		"agente_diseño: claude\n":    `etapa desconocida "agente_diseño"`,
		"agente: [claude, gemini]\n": "debe ser un texto",
		"agente_qa: [claude]\n":      "debe ser un texto",
	} {
		_, errs := ParseProject([]byte(agentsBase + yaml))
		if err := errors.Join(errs...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, se esperaba %q", yaml, err, want)
		}
	}
}

func TestDoctorAgents(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, root+"/.rune/project.yaml", agentsBase+"agente_desarrollador: codex\nagente_tech_lead: codex\n")
	checks := Doctor(root, func(name string) (string, error) {
		if name == "codex" {
			return "", errors.New("no")
		}
		return "/bin/" + name, nil
	})
	var agent []Check
	for _, c := range checks {
		if strings.HasPrefix(c.Name, "agente ") {
			agent = append(agent, c)
		}
	}
	if len(agent) != 1 || agent[0].Name != "agente codex" || agent[0].OK {
		t.Fatalf("solo los agentes declarados, una vez cada uno: %+v", agent)
	}
}

func mustWriteFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
