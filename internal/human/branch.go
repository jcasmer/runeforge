package human

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jcasmer/runeforge/internal/spec"
)

// Git ejecuta git en dir y devuelve su salida.
type Git func(dir string, args ...string) (string, error)

// ErrNothingToCommit indica que la acción no cambió ningún archivo.
var ErrNothingToCommit = errors.New("no hay cambios que guardar")

// OnStoryBranch aplica una acción de una persona donde vive la historia: en
// su rama feat/<id>, que es de donde la leen los workflows.
//
//   - Si la historia no tiene rama, o su rama es la actual, apply trabaja en
//     la copia de trabajo y la persona hace el commit.
//   - Si la rama es otra, se abre en un git worktree temporal, apply trabaja
//     ahí y el resultado queda como un commit de la persona con el mensaje
//     msg. La copia de trabajo no cambia y nada se sube.
//
// apply recibe la raíz donde trabajar (con su .rune). Devuelve un mensaje
// para la persona.
//
// La rama sale de la convención feat/<id en minúsculas>, la misma que usan
// /rune:historia y los workflows. Una historia trabajada en una rama con
// otro nombre se trata como si no tuviera rama.
func OnStoryBranch(root string, git Git, id, msg string, apply func(workRoot string) error) (string, error) {
	branch := "feat/" + strings.ToLower(id)
	current := ""
	if out, err := git(root, "symbolic-ref", "--short", "HEAD"); err == nil {
		current = strings.TrimSpace(out)
	}
	_, errLocal := git(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	_, errRemote := git(root, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	hasLocal, hasRemote := errLocal == nil, errRemote == nil

	if branch == current || (!hasLocal && !hasRemote) {
		if err := apply(root); err != nil {
			return "", err
		}
		where := current
		if where == "" {
			where = "la rama actual"
		}
		out := fmt.Sprintf("%s: guardado en tu copia (%s). Haz commit y push para que GitHub lo vea.", id, where)
		if isProtected(root, current) {
			out += fmt.Sprintf(" Ojo: %s es una rama protegida; pasa el cambio a una rama feat/... antes del commit.", current)
		}
		return out, nil
	}

	tmp, err := os.MkdirTemp("", "rune-")
	if err != nil {
		return "", err
	}
	_ = os.Remove(tmp) // git worktree add crea la carpeta
	add := []string{"worktree", "add", "--quiet", tmp, branch}
	if !hasLocal {
		// Solo existe en origin: se crea la rama local que la sigue.
		add = []string{"worktree", "add", "--quiet", "-b", branch, tmp, "origin/" + branch}
	}
	if _, err := git(root, add...); err != nil {
		return "", fmt.Errorf("no se pudo abrir la rama %s (¿está abierta en otra carpeta?): %w", branch, err)
	}
	defer func() { _, _ = git(root, "worktree", "remove", "--force", tmp) }()

	if err := apply(tmp); err != nil {
		return "", err
	}
	if _, err := git(tmp, "add", "-A"); err != nil {
		return "", err
	}
	if _, err := git(tmp, "diff", "--cached", "--quiet"); err == nil {
		return "", ErrNothingToCommit
	}
	if _, err := git(tmp, "commit", "--quiet", "-m", msg); err != nil {
		return "", fmt.Errorf("no se pudo hacer el commit en %s (revisa user.name y user.email de git): %w", branch, err)
	}
	return fmt.Sprintf("%s: guardado como commit en %s. Haz push de esa rama para que GitHub lo vea.", id, branch), nil
}

// isProtected dice si branch es una rama protegida según .rune/project.yaml
// (main y master si no lo declara). Solo decide un aviso, no una barrera:
// si project.yaml no se puede leer o está incompleto, cae a main y master
// sin error. Las barreras de verdad son guard-bash y la protección de ramas.
func isProtected(root, branch string) bool {
	if branch == "" {
		return false
	}
	ramas := []string{"main", "master"}
	if data, err := os.ReadFile(filepath.Join(root, ".rune", "project.yaml")); err == nil {
		if p, _ := spec.ParseProject(data); len(p.RamasProtegidas) > 0 {
			ramas = p.RamasProtegidas
		}
	}
	for _, r := range ramas {
		if r == branch {
			return true
		}
	}
	return false
}

// DecideOnBranch aplica una decisión sobre la historia en su rama.
// Devuelve también la historia como quedó, para mostrar su tope y estado.
func DecideOnBranch(root string, git Git, id, decision, motivo, por string) (string, spec.Story, error) {
	msg := fmt.Sprintf("chore: decisión sobre %s (%s)\n\n%s\n\nDecidió: %s", id, decision, strings.TrimSpace(motivo), por)
	var story spec.Story
	out, err := OnStoryBranch(root, git, id, msg, func(work string) error {
		var err error
		story, err = Decide(filepath.Join(work, ".rune"), id, decision, motivo, por)
		return err
	})
	return out, story, err
}
