//go:build windows

package main

import (
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

// launchedByDoubleClick dice si rune.exe se abrió desde el Explorador: en ese
// caso Windows le crea una consola propia y es el único proceso en ella.
// Desde una terminal, la consola la comparte con cmd o PowerShell.
func launchedByDoubleClick() bool {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	if proc.Find() != nil {
		return false
	}
	var ids [2]uint32
	n, _, _ := proc.Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	return n == 1
}

// folderPicker devuelve el selector de carpetas nativo de Windows.
func folderPicker() func(string) string { return pickFolder }

// pickFolder muestra el selector de carpetas de Windows con PowerShell, que
// viene con el sistema. Devuelve "" si la persona cancela.
func pickFolder(start string) string {
	script := `Add-Type -AssemblyName System.Windows.Forms;` +
		`$d = New-Object System.Windows.Forms.FolderBrowserDialog;` +
		`$d.Description = 'Elige la carpeta del proyecto (la que tiene .rune)';` +
		`$d.SelectedPath = $env:RUNE_START;` +
		`if ($d.ShowDialog() -eq 'OK') { [Console]::Out.Write($d.SelectedPath) }`
	cmd := exec.Command("powershell", "-NoProfile", "-STA", "-Command", script)
	cmd.Env = append(cmd.Environ(), "RUNE_START="+start)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
