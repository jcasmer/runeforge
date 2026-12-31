package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jcasmer/runeforge/internal/human"
)

// DecideOnStoryBranch aplica una decisión donde vive la historia: en su rama
// feat/<id>, que es de donde la leen los workflows.
//
//   - Si la historia no tiene rama, o su rama es la actual, la decisión se
//     escribe en la copia de trabajo y la persona hace el commit.
//   - Si la rama es otra, se abre en un git worktree temporal, se aplica la
//     decisión y queda como un commit de la persona en esa rama. La copia de
//     trabajo no cambia y nada se sube: el push lo hace la persona.
func DecideOnStoryBranch(o Options, id, decision, motivo, por string) (string, error) {
	st, err := Build(o)
	if err != nil {
		return "", err
	}
	var story *StoryView
	for i := range st.Historias {
		if st.Historias[i].ID == id {
			story = &st.Historias[i]
			break
		}
	}
	if story == nil {
		return "", fmt.Errorf("la historia %s no existe", id)
	}

	branch := strings.TrimPrefix(story.Branch, "origin/")
	if story.Branch == "" || branch == st.RamaActual {
		if _, err := human.Decide(filepath.Join(o.Root, ".rune"), id, decision, motivo, por); err != nil {
			return "", err
		}
		where := st.RamaActual
		if where == "" {
			where = "la rama actual"
		}
		return fmt.Sprintf("%s: decisión guardada en tu copia (%s). Haz commit y push para que GitHub la vea.", id, where), nil
	}

	tmp, err := os.MkdirTemp("", "rune-decision-")
	if err != nil {
		return "", err
	}
	_ = os.Remove(tmp) // git worktree add crea la carpeta
	add := []string{"worktree", "add", "--quiet", tmp, branch}
	if strings.HasPrefix(story.Branch, "origin/") {
		if _, err := o.Git(o.Root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
			// Solo existe en origin: se crea la rama local que la sigue.
			add = []string{"worktree", "add", "--quiet", "-b", branch, tmp, story.Branch}
		}
	}
	if _, err := o.Git(o.Root, add...); err != nil {
		return "", fmt.Errorf("no se pudo abrir la rama %s (¿está abierta en otra carpeta?): %w", branch, err)
	}
	defer func() {
		_, _ = o.Git(o.Root, "worktree", "remove", "--force", tmp)
	}()

	if _, err := human.Decide(filepath.Join(tmp, ".rune"), id, decision, motivo, por); err != nil {
		return "", err
	}
	if _, err := o.Git(tmp, "add", ".rune"); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("chore: decisión sobre %s (%s)\n\n%s\n\nDecidió: %s", id, decision, strings.TrimSpace(motivo), por)
	if _, err := o.Git(tmp, "commit", "--quiet", "-m", msg); err != nil {
		return "", fmt.Errorf("no se pudo hacer el commit en %s (revisa user.name y user.email de git): %w", branch, err)
	}
	return fmt.Sprintf("%s: decisión guardada como commit en %s. Haz push de esa rama para que GitHub la vea.", id, branch), nil
}
