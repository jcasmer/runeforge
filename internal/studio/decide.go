package studio

import "github.com/jcasmer/runeforge/internal/human"

// DecideOnStoryBranch aplica una decisión en la rama de la historia: ver
// human.OnStoryBranch.
func DecideOnStoryBranch(o Options, id, decision, motivo, por string) (string, error) {
	msg, _, err := human.DecideOnBranch(o.Root, human.Git(o.Git), id, decision, motivo, por)
	return msg, err
}

// RestoreOnStoryBranch vuelve la historia a un checkpoint, en su rama.
func RestoreOnStoryBranch(o Options, id, nombre, motivo, por string) (string, error) {
	return human.Restore(o.Root, human.Git(o.Git), id, nombre, motivo, por)
}
