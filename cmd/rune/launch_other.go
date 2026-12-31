//go:build !windows

package main

// En Mac y Linux rune se abre desde una terminal: no hay doble clic que
// atender.
func launchedByDoubleClick() bool { return false }

func pickFolder(string) string { return "" }

// folderPicker: fuera de Windows no hay selector nativo; Studio pide la ruta.
func folderPicker() func(string) string { return nil }
