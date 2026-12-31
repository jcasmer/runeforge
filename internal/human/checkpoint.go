package human

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

// Checkpoint guarda el commit actual de root como un punto de la historia al
// que se puede volver. Lo crean /rune:historia y quien quiera marcar un punto.
func Checkpoint(root string, git Git, id, nombre string) (runlog.Event, error) {
	if !spec.ValidStoryID(id) {
		return runlog.Event{}, fmt.Errorf("id de historia inválido %q", id)
	}
	if !runlog.ValidCheckpointName(nombre) {
		return runlog.Event{}, fmt.Errorf("nombre de checkpoint inválido %q: minúsculas, números y guiones, como intento-2", nombre)
	}
	out, err := git(root, "rev-parse", "HEAD")
	if err != nil {
		return runlog.Event{}, fmt.Errorf("no hay un commit para el checkpoint: %w", err)
	}
	e := runlog.Event{Historia: id, Tipo: runlog.TipoCheckpoint, Nombre: nombre, Commit: strings.TrimSpace(out)}
	if err := runlog.Append(filepath.Join(root, ".rune"), e); err != nil {
		return runlog.Event{}, err
	}
	return e, nil
}

// Checkpoints devuelve los checkpoints de la historia en el registro de root,
// del más viejo al más nuevo.
func Checkpoints(root, id string) ([]runlog.Event, error) {
	events, err := runlog.Load(filepath.Join(root, ".rune"))
	if err != nil {
		return nil, err
	}
	var out []runlog.Event
	for _, e := range events {
		if e.Historia == id && e.Tipo == runlog.TipoCheckpoint {
			out = append(out, e)
		}
	}
	return out, nil
}

// CheckpointsOnBranch lee los checkpoints de la rama de la historia sin
// hacer checkout. Si no hay rama, o es la actual, lee la copia de trabajo.
func CheckpointsOnBranch(root string, git Git, id string) ([]runlog.Event, error) {
	if !spec.ValidStoryID(id) {
		return nil, fmt.Errorf("id de historia inválido %q", id)
	}
	branch := "feat/" + strings.ToLower(id)
	current := ""
	if out, err := git(root, "symbolic-ref", "--short", "HEAD"); err == nil {
		current = strings.TrimSpace(out)
	}
	if branch == current {
		return Checkpoints(root, id)
	}
	ref := ""
	for _, r := range []string{branch, "origin/" + branch} {
		if _, err := git(root, "rev-parse", "--verify", "--quiet", r); err == nil {
			ref = r
			break
		}
	}
	if ref == "" {
		return Checkpoints(root, id)
	}
	out, err := git(root, "show", ref+":.rune/"+runlog.Dir+"/"+id+".jsonl")
	if err != nil {
		return nil, nil // la rama todavía no tiene registro
	}
	events, err := runlog.Parse([]byte(out))
	if err != nil {
		return nil, err
	}
	var cps []runlog.Event
	for _, e := range events {
		if e.Tipo == runlog.TipoCheckpoint {
			cps = append(cps, e)
		}
	}
	return cps, nil
}

// Restore vuelve los archivos de la historia a como estaban en un checkpoint,
// en su rama y con un commit nuevo: no reescribe historia. Vuelve todo el
// árbol salvo .rune/, también archivos ajenos a la historia que cambiaron
// después del checkpoint (por ejemplo, un merge de la base). No toca .rune/:
// el registro y los intentos usados se conservan, así que volver no regala
// intentos.
func Restore(root string, git Git, id, nombre, motivo, por string) (string, error) {
	if !spec.ValidStoryID(id) {
		return "", fmt.Errorf("id de historia inválido %q", id)
	}
	if strings.TrimSpace(motivo) == "" {
		return "", fmt.Errorf("volver a un checkpoint necesita un motivo")
	}
	msg := fmt.Sprintf("chore: volver a %s de %s\n\n%s\n\nDecidió: %s", nombre, id, strings.TrimSpace(motivo), por)
	return OnStoryBranch(root, git, id, msg, func(work string) error {
		cps, err := Checkpoints(work, id)
		if err != nil {
			return err
		}
		var target *runlog.Event
		for i := range cps {
			if cps[i].Nombre == nombre {
				target = &cps[i] // el último con ese nombre
			}
		}
		if target == nil {
			return fmt.Errorf("la historia %s no tiene el checkpoint %q", id, nombre)
		}
		// En la copia de trabajo, volver pisaría cambios sin commit que no
		// quedarían en ningún lado: se pide guardarlos antes.
		dirty, err := git(work, "status", "--porcelain", "--", ".", ":(exclude).rune")
		if err != nil {
			return fmt.Errorf("no se pudo revisar la copia de trabajo: %w", err)
		}
		if strings.TrimSpace(dirty) != "" {
			return fmt.Errorf("hay cambios sin commit en la copia de trabajo; haz commit o guárdalos (git stash) antes de volver a %s", nombre)
		}
		if _, err := git(work, "merge-base", "--is-ancestor", target.Commit, "HEAD"); err != nil {
			return fmt.Errorf("el commit de %s no está en la historia de la rama %s", nombre, "feat/"+strings.ToLower(id))
		}
		if _, err := git(work, "restore", "--source="+target.Commit, "--staged", "--worktree", "--", ".", ":(exclude).rune"); err != nil {
			return fmt.Errorf("no se pudo volver a %s: %w", nombre, err)
		}
		if _, err := git(work, "diff", "--cached", "--quiet"); err == nil {
			return fmt.Errorf("los archivos ya están como en %s: %w", nombre, ErrNothingToCommit)
		}
		return runlog.Append(filepath.Join(work, ".rune"), runlog.Event{
			Historia: id, Tipo: runlog.TipoRestauracion, Nombre: nombre, Commit: target.Commit,
			Motivo: strings.TrimSpace(motivo), Por: por,
		})
	})
}
