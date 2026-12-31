package hook

import (
	"errors"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/spec"
)

func TestFindSecret(t *testing.T) {
	// Los ejemplos se arman por partes para que el repo no contenga cadenas
	// con forma de secreto que detecte un escáner.
	tests := []struct {
		name string
		text string
		want string
	}{
		{"token clásico de GitHub", "token := \"" + "ghp_" + strings.Repeat("a1B2", 9) + "\"", "token de GitHub"},
		{"token fino de GitHub", "github_pat_" + strings.Repeat("A1b_", 16), "token de GitHub"},
		{"clave de Anthropic", "ANTHROPIC_API_KEY=" + "sk-ant-" + strings.Repeat("x9Y-", 10), "clave de Anthropic"},
		{"clave de OpenAI", "sk-proj-" + strings.Repeat("Ab1_", 12), "clave de OpenAI"},
		{"clave de AWS", "aws_access_key_id = " + "AKIA" + "Q3EXAMPLE7ZZTOPX", "clave de acceso de AWS"},
		{"clave de Google", "AIza" + strings.Repeat("b", 35), "clave de Google"},
		{"token de Slack", "xoxb-" + "1234567890-abcdefghij", "token de Slack"},
		{"llave privada", "-----BEGIN " + "OPENSSH PRIVATE KEY-----\nb3Bl...", "llave privada"},
		{"variable de entorno está bien", `token := os.Getenv("GITHUB_TOKEN")`, ""},
		{"placeholder está bien", "ANTHROPIC_API_KEY=sk-ant-...", ""},
		{"texto que menciona el formato", "Los tokens de GitHub empiezan con ghp_", ""},
		{"llave pública está bien", "-----BEGIN PUBLIC KEY-----", ""},
		{"hash de commit está bien", "commit 1fd521291ade19773abd1dc1b3a87fab706c82cc", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FindSecret(tt.text); got != tt.want {
				t.Fatalf("FindSecret = %q, se esperaba %q", got, tt.want)
			}
		})
	}
}

func TestGuardEditBlocksSecretWithoutRepeatingIt(t *testing.T) {
	secret := "ghp_" + strings.Repeat("z9Q1", 9)
	d := GuardEdit("/repo/config.go", "var token = \""+secret+"\"", "/repo", nil, "rune:qa")
	checkDecision(t, d, "secreto (token de GitHub)")
	if strings.Contains(d.Reason, secret) {
		t.Fatal("el motivo no debe repetir el secreto")
	}
}

func TestGate(t *testing.T) {
	full := &spec.Project{Test: "go test ./...", Lint: "golangci-lint run", Coverage: "rune cover -min 80 cover.out"}
	tests := []struct {
		name      string
		proj      *spec.Project
		active    bool
		failOn    string
		wantRun   string
		wantBlock string
	}{
		{"todo pasa", full, false, "", "go test ./...|golangci-lint run|rune cover -min 80 cover.out", ""},
		{"fallan las pruebas", full, false, "go test ./...", "go test ./...", "falló \"go test ./...\" (test)"},
		{"falla el lint", full, false, "golangci-lint run", "go test ./...|golangci-lint run", "(lint)"},
		{"falla la cobertura", full, false, "rune cover -min 80 cover.out", "go test ./...|golangci-lint run|rune cover -min 80 cover.out", "(coverage)"},
		{"sin lint ni coverage", &spec.Project{Test: "pytest"}, false, "", "pytest", ""},
		{"sin proyecto no bloquea", nil, false, "", "", ""},
		{"reintento por un bloqueo anterior", full, true, "go test ./...", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ran []string
			run := func(dir, command string) (string, error) {
				ran = append(ran, command)
				if command == tt.failOn {
					return "--- FAIL: TestConciliar\nFAIL", errors.New("exit status 1")
				}
				return "ok", nil
			}
			d := Gate("/repo", tt.proj, tt.active, run)
			checkDecision(t, d, tt.wantBlock)
			if got := strings.Join(ran, "|"); got != tt.wantRun {
				t.Fatalf("ejecutó %q, se esperaba %q", got, tt.wantRun)
			}
			if tt.wantBlock != "" && !strings.Contains(d.Reason, "--- FAIL: TestConciliar") {
				t.Fatal("el motivo debe incluir la salida del comando")
			}
		})
	}
}

func TestTail(t *testing.T) {
	long := strings.Repeat("a", 10) + "FINAL"
	if got := tail(long, 5); got != "[…]\nFINAL" {
		t.Fatalf("tail = %q", got)
	}
	if got := tail("  corto  ", 50); got != "corto" {
		t.Fatalf("tail = %q", got)
	}
}
