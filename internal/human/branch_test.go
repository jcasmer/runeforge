package human

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jcasmer/runeforge/internal/runlog"
)

const stories = `{"historias":[{"id":"EP-01-H1","epica":"EP-01","titulo":"t","criterios":["c"],"pasa":false,"intentos":1}]}`

func realGit(t *testing.T) Git {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no está instalado")
	}
	return func(dir string, args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return string(out), fmt.Errorf("git %v: %v: %s", args, err, out)
		}
		return string(out), nil
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo crea main y la rama de la historia con dos checkpoints:
// pruebas (solo la prueba) e intento-1 (prueba, código y un archivo extra).
func repo(t *testing.T) (string, Git) {
	t.Helper()
	git := realGit(t)
	root := t.TempDir()
	must := func(args ...string) {
		t.Helper()
		if out, err := git(root, args...); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	must("init", "-q", "-b", "main")
	must("config", "user.name", "Juan")
	must("config", "user.email", "juan@example.com")
	write(t, filepath.Join(root, ".rune", "stories.json"), stories)
	must("add", "-A")
	must("commit", "-qm", "base")
	must("checkout", "-q", "-b", "feat/ep-01-h1")
	write(t, filepath.Join(root, "pago_test.go"), "package pago // prueba")
	must("add", "-A")
	must("commit", "-qm", "test: pruebas de EP-01-H1")
	if _, err := Checkpoint(root, git, "EP-01-H1", "pruebas"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "pago.go"), "package pago // v1")
	write(t, filepath.Join(root, "util.go"), "package pago // extra")
	must("add", "-A")
	must("commit", "-qm", "feat: intento 1")
	if _, err := Checkpoint(root, git, "EP-01-H1", "intento-1"); err != nil {
		t.Fatal(err)
	}
	must("add", "-A")
	must("commit", "-qm", "chore: checkpoints")
	must("checkout", "-q", "main")
	return root, git
}

func TestCheckpointValidation(t *testing.T) {
	root, git := repo(t)
	tests := []struct {
		id, nombre, wantErr string
	}{
		{"EP-01-H1", "Intento 2", "nombre de checkpoint inválido"},
		{"EP-01-H1", "../x", "nombre de checkpoint inválido"},
		{"../x", "pruebas", "id de historia inválido"},
	}
	for _, tt := range tests {
		if _, err := Checkpoint(root, git, tt.id, tt.nombre); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("%s %s: %v", tt.id, tt.nombre, err)
		}
	}
}

func TestRestoreOnStoryBranch(t *testing.T) {
	root, git := repo(t)

	msg, err := Restore(root, git, "EP-01-H1", "pruebas", "el intento 1 tomó un mal camino", "Juan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "commit en feat/ep-01-h1") {
		t.Fatalf("mensaje %q", msg)
	}
	files, _ := git(root, "ls-tree", "-r", "--name-only", "feat/ep-01-h1")
	if strings.Contains(files, "pago.go") || strings.Contains(files, "util.go") || !strings.Contains(files, "pago_test.go") {
		t.Fatalf("la rama debe quedar como en pruebas (sin los archivos del intento 1):\n%s", files)
	}
	runs, _ := git(root, "show", "feat/ep-01-h1:.rune/runs/EP-01-H1.jsonl")
	if strings.Count(runs, `"tipo":"checkpoint"`) != 2 || !strings.Contains(runs, `"tipo":"restauracion"`) || !strings.Contains(runs, `"por":"Juan"`) {
		t.Fatalf("el registro se conserva y suma la restauración:\n%s", runs)
	}
	st, _ := git(root, "show", "feat/ep-01-h1:.rune/stories.json")
	if !strings.Contains(st, `"intentos":1`) {
		t.Fatalf("volver no regala intentos:\n%s", st)
	}
	logOut, _ := git(root, "log", "--format=%s", "feat/ep-01-h1")
	if !strings.Contains(logOut, "chore: volver a pruebas de EP-01-H1") || !strings.Contains(logOut, "feat: intento 1") {
		t.Fatalf("se vuelve con un commit nuevo, sin reescribir la historia:\n%s", logOut)
	}
	if out, _ := git(root, "status", "--porcelain"); out != "" {
		t.Fatalf("la copia de trabajo de main no cambia:\n%s", out)
	}

	if _, err := Restore(root, git, "EP-01-H1", "pruebas", "otra vez", "Juan"); !errors.Is(err, ErrNothingToCommit) {
		t.Fatalf("si ya está como en el checkpoint, no hay nada que hacer: %v", err)
	}
	if _, err := Restore(root, git, "EP-01-H1", "intento-9", "m", "Juan"); err == nil || !strings.Contains(err.Error(), "no tiene el checkpoint") {
		t.Fatalf("checkpoint inexistente: %v", err)
	}
	if _, err := Restore(root, git, "EP-01-H1", "pruebas", " ", "Juan"); err == nil || !strings.Contains(err.Error(), "motivo") {
		t.Fatalf("sin motivo: %v", err)
	}
}

func TestRestoreOnCurrentBranch(t *testing.T) {
	root, git := repo(t)
	if _, err := git(root, "checkout", "-q", "feat/ep-01-h1"); err != nil {
		t.Fatal(err)
	}
	msg, err := Restore(root, git, "EP-01-H1", "pruebas", "volver", "Juan")
	if err != nil || !strings.Contains(msg, "en tu copia") {
		t.Fatalf("en la rama actual se trabaja en la copia: %q %v", msg, err)
	}
	if _, err := os.Stat(filepath.Join(root, "pago.go")); !os.IsNotExist(err) {
		t.Fatal("la copia debe quedar como en pruebas")
	}
	cps, err := Checkpoints(root, "EP-01-H1")
	if err != nil || len(cps) != 2 || cps[0].Nombre != "pruebas" {
		t.Fatalf("checkpoints: %+v %v", cps, err)
	}
}

func TestDecideOnRemoteOnlyBranch(t *testing.T) {
	root, git := repo(t)
	for _, args := range [][]string{{"update-ref", "refs/remotes/origin/feat/ep-01-h1", "feat/ep-01-h1"}, {"branch", "-D", "feat/ep-01-h1"}} {
		if out, err := git(root, args...); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	msg, story, err := DecideOnBranch(root, git, "EP-01-H1", "replanear", "alcance nuevo", "Juan")
	if err != nil || !strings.Contains(msg, "commit en feat/ep-01-h1") || story.Estado != "replanear" {
		t.Fatalf("%q %+v %v", msg, story, err)
	}
	if out, _ := git(root, "show", "feat/ep-01-h1:.rune/stories.json"); !strings.Contains(out, `"estado": "replanear"`) {
		t.Fatalf("se crea la rama local desde origin con la decisión:\n%s", out)
	}
}

func TestCheckpointWithoutCommit(t *testing.T) {
	git := realGit(t)
	root := t.TempDir()
	if _, err := git(root, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	if _, err := Checkpoint(root, git, "EP-01-H1", "pruebas"); err == nil || !strings.Contains(err.Error(), "no hay un commit") {
		t.Fatalf("sin commits no hay checkpoint: %v", err)
	}
}

func TestCheckpointsOnBranch(t *testing.T) {
	root, git := repo(t)
	cps, err := CheckpointsOnBranch(root, git, "EP-01-H1")
	if err != nil || len(cps) != 2 || cps[1].Nombre != "intento-1" {
		t.Fatalf("desde main se leen los checkpoints de la rama: %+v %v", cps, err)
	}
	cps, err = CheckpointsOnBranch(root, git, "EP-01-H9")
	if err != nil || len(cps) != 0 {
		t.Fatalf("sin rama ni registro no hay checkpoints: %+v %v", cps, err)
	}
	if _, err := CheckpointsOnBranch(root, git, "../x"); err == nil {
		t.Fatal("id inválido")
	}
}

func TestOnStoryBranchBusy(t *testing.T) {
	root, git := repo(t)
	other := filepath.Join(t.TempDir(), "otra")
	if out, err := git(root, "worktree", "add", "--quiet", other, "feat/ep-01-h1"); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	_, _, err := DecideOnBranch(root, git, "EP-01-H1", "replanear", "m", "Juan")
	if err == nil || !strings.Contains(err.Error(), "abierta en otra carpeta") {
		t.Fatalf("si la rama está abierta en otro worktree se explica: %v", err)
	}
}

func TestOnStoryBranchApplyError(t *testing.T) {
	root, git := repo(t)
	_, _, err := DecideOnBranch(root, git, "EP-01-H1", "reactivar", "m", "Juan")
	if err == nil || !strings.Contains(err.Error(), "ya está en el flujo") {
		t.Fatalf("el error de la acción llega a la persona: %v", err)
	}
	if wt, _ := git(root, "worktree", "list"); strings.Count(wt, "\n") != 1 {
		t.Fatalf("el worktree temporal se borra también si la acción falla:\n%s", wt)
	}
}

func TestCheckpointsOnBranchBadLog(t *testing.T) {
	root, git := repo(t)
	if _, err := git(root, "checkout", "-q", "feat/ep-01-h1"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ".rune", "runs", "EP-01-H1.jsonl"), "{roto\n")
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "roto"}, {"checkout", "-q", "main"}} {
		if out, err := git(root, args...); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if _, err := CheckpointsOnBranch(root, git, "EP-01-H1"); err == nil {
		t.Fatal("un registro roto en la rama es un error")
	}
	if _, err := Restore(root, git, "EP-01-H1", "pruebas", "m", "Juan"); err == nil {
		t.Fatal("con el registro roto no se puede volver")
	}
}

func TestOnStoryBranchCommitFails(t *testing.T) {
	root, git := repo(t)
	// Un hook de pre-commit que falla simula un commit rechazado.
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	write(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := DecideOnBranch(root, git, "EP-01-H1", "replanear", "m", "Juan"); err == nil || !strings.Contains(err.Error(), "no se pudo hacer el commit") {
		t.Fatalf("un commit rechazado se explica: %v", err)
	}
}

func TestRestoreDirtyCopy(t *testing.T) {
	for name, change := range map[string]func(root string){
		"archivo modificado": func(root string) { write(t, filepath.Join(root, "pago.go"), "package pago // a medias\n") },
		"archivo nuevo":      func(root string) { write(t, filepath.Join(root, "nuevo.go"), "package pago\n") },
	} {
		t.Run(name, func(t *testing.T) {
			root, git := repo(t)
			if _, err := git(root, "checkout", "-q", "feat/ep-01-h1"); err != nil {
				t.Fatal(err)
			}
			change(root)
			before, _ := git(root, "status", "--porcelain")
			_, err := Restore(root, git, "EP-01-H1", "pruebas", "volver", "Juan")
			if err == nil || !strings.Contains(err.Error(), "cambios sin commit") {
				t.Fatalf("con la copia sucia no se vuelve: %v", err)
			}
			if after, _ := git(root, "status", "--porcelain"); after != before {
				t.Fatalf("la copia no debe cambiar:\nantes %q\ndespués %q", before, after)
			}
			if cps, _ := Checkpoints(root, "EP-01-H1"); len(cps) != 2 {
				t.Fatal("no se registra una vuelta que no pasó")
			}
		})
	}
}

func TestRestoreNotAncestor(t *testing.T) {
	root, git := repo(t)
	if _, err := git(root, "checkout", "-q", "-b", "otra"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "ajeno.go"), "package x\n")
	for _, args := range [][]string{{"add", "ajeno.go"}, {"commit", "-qm", "ajeno"}} {
		if out, err := git(root, args...); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	ajeno, _ := git(root, "rev-parse", "HEAD")
	if _, err := git(root, "checkout", "-q", "feat/ep-01-h1"); err != nil {
		t.Fatal(err)
	}
	e := runlog.Event{Historia: "EP-01-H1", Tipo: runlog.TipoCheckpoint, Nombre: "ajeno", Commit: strings.TrimSpace(ajeno)}
	if err := runlog.Append(filepath.Join(root, ".rune"), e); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(root, git, "EP-01-H1", "ajeno", "volver", "Juan"); err == nil || !strings.Contains(err.Error(), "no está en la historia") {
		t.Fatalf("un commit de otra rama no sirve de checkpoint: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "ajeno.go")); !os.IsNotExist(err) {
		t.Fatal("no se traen archivos de otra rama")
	}
}

func TestRestoreInvalidID(t *testing.T) {
	root, git := repo(t)
	if _, err := Restore(root, git, "../EP-01-H1", "pruebas", "volver", "Juan"); err == nil || !strings.Contains(err.Error(), "inválido") {
		t.Fatalf("id inválido: %v", err)
	}
}

func TestOnStoryBranchProtectedWarning(t *testing.T) {
	root, git := repo(t)
	// EP-01-H2 no tiene rama: la acción cae en la copia de trabajo, en main.
	msg, err := OnStoryBranch(root, git, "EP-01-H2", "m", func(string) error { return nil })
	if err != nil || !strings.Contains(msg, "main es una rama protegida") {
		t.Fatalf("en una rama protegida se avisa: %q %v", msg, err)
	}
	write(t, filepath.Join(root, ".rune", "project.yaml"), "test: go test ./...\nramas_protegidas: [develop]\n")
	if msg, _ := OnStoryBranch(root, git, "EP-01-H2", "m", func(string) error { return nil }); strings.Contains(msg, "protegida") {
		t.Fatalf("project.yaml decide cuáles son protegidas: %q", msg)
	}
	if isProtected(root, "") {
		t.Fatal("sin rama no hay aviso")
	}
}
