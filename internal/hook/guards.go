package hook

import (
	"path"
	"regexp"
	"strings"

	"github.com/jcasmer/runeforge/internal/runlog"
	"github.com/jcasmer/runeforge/internal/spec"
)

// fuentesRecord es el registro de las fuentes que declaró una persona
// (fuentes.RecordFile): lo escribe rune fuentes agregar o quitar.
const fuentesRecord = "fuentes-declaradas.json"

// GuardBash revisa un comando de terminal. Bloquea el push a una rama
// protegida (explícita o la rama actual), el push forzado, el merge de un PR
// y las escrituras a stories.json. Con noPush bloquea cualquier push: en los
// workflows de GitHub lo hace un paso fijo, no el agente.
func GuardBash(command string, protectedBranches []string, currentBranch string, noPush bool) Decision {
	return GuardBashAs(command, protectedBranches, currentBranch, noPush, "")
}

// GuardBashAs es GuardBash sabiendo qué subagente corre el comando: al
// desarrollador tampoco lo deja escribir project.yaml ni las skills del
// proyecto, igual que guard-edit.
func GuardBashAs(command string, protectedBranches []string, currentBranch string, noPush bool, agentType string) Decision {
	for _, seg := range segments(command) {
		args := strings.Fields(seg)
		args = skipEnv(args)
		if len(args) == 0 {
			continue
		}
		// El comando se compara por su nombre: ./rune, /usr/local/bin/rune
		// y rune.exe son rune.
		args[0] = commandName(args[0])

		switch args[0] {
		case "git":
			if d := guardGit(args[1:], protectedBranches, currentBranch, noPush); d.Block {
				return d
			}
		case "rune":
			// rune log registra la corrida desde un paso fijo del workflow,
			// con el archivo de ejecución de la Action. Un agente no se
			// registra a sí mismo.
			if len(args) > 1 && args[1] == "log" {
				return block("Bloqueado por Runeforge: rune log lo usan los workflows para registrar la corrida, no un agente.")
			}
			// Aprobar y decidir son de una persona: un agente no se aprueba
			// a sí mismo ni se da más intentos.
			if len(args) > 1 && args[1] == "approve" {
				return block("Bloqueado por Runeforge: aprobar es de una persona. Pídele que corra `rune approve` en su terminal o que apruebe en Runeforge Studio.")
			}
			if len(args) > 2 && args[1] == "checkpoint" && args[2] == "restore" {
				return block("Bloqueado por Runeforge: volver a un checkpoint descarta trabajo y es decisión de una persona. Explica por qué convendría y espera.")
			}
			// Qué entra a las fuentes lo decide una persona: el agente no
			// sube archivos ni cambia las rutas que se leen.
			if len(args) > 2 && args[1] == "fuentes" && (args[2] == "subir" || args[2] == "agregar" || args[2] == "quitar") {
				return block("Bloqueado por Runeforge: qué entra a las fuentes lo decide una persona. Pídele que suba el archivo o agregue la ruta en Runeforge Studio o con `rune fuentes`.")
			}
			// Las historias nuevas las agrega el orquestador después de la
			// planeación; un subagente no se agrega trabajo.
			if agentType != "" && len(args) > 2 && args[1] == "story" && args[2] == "add" {
				return block("Bloqueado por Runeforge: las historias nuevas las agrega quien orquesta la planeación, no un subagente.")
			}
			// rune run lanza otro agente, que puede editar sin pedir
			// permiso: un subagente no se delega trabajo, y un rol de solo
			// lectura no consigue así quien edite por él.
			if agentType != "" && len(args) > 1 && args[1] == "run" {
				return block("Bloqueado por Runeforge: rune run lo usa quien orquesta el flujo, no un subagente. Si hace falta otra etapa, explícalo en tu resumen.")
			}
			if len(args) > 2 && args[1] == "story" && args[2] == "decide" {
				return block("Bloqueado por Runeforge: decidir sobre una historia es de una persona. Explica la situación y espera su decisión.")
			}
		case "gh":
			if len(args) >= 3 && args[1] == "pr" && args[2] == "merge" {
				return block("Bloqueado por Runeforge: ningún agente hace merge. El merge lo hace una persona después de revisar el PR.")
			}
		}

		if writesProtected(seg, args, "stories.json") {
			return block("Bloqueado por Runeforge: stories.json solo cambia con `rune story mark <id> -pasa=true|false`.")
		}
		if writesProtected(seg, args, "approvals.json") {
			return block("Bloqueado por Runeforge: approvals.json solo cambia con `rune approve`, que corre una persona.")
		}
		if writesProtected(seg, args, ".rune/runs/") {
			return block("Bloqueado por Runeforge: el registro de .rune/runs/ lo escribe rune, no un agente.")
		}
		if writesProtected(seg, args, ".rune/entrada/") {
			return block("Bloqueado por Runeforge: .rune/entrada tiene los originales que subió una persona; rune fuentes preparar es lo único que escribe ahí.")
		}
		if agentType != "" && writesProtected(seg, args, ".rune/project.yaml") {
			return block("Bloqueado por Runeforge: ningún subagente modifica project.yaml; decide los comandos, las skills de cada etapa y las fuentes.")
		}
		if agentType != "" {
			for _, c := range HookConfigs {
				if writesProtected(seg, args, c) {
					return block(hookConfigMsg)
				}
			}
		}
		if writesProtected(seg, args, fuentesRecord) {
			return block("Bloqueado por Runeforge: el registro de fuentes declaradas solo cambia con `rune fuentes agregar` o `quitar`, que corre una persona.")
		}
		if isDeveloper(agentType) && writesProtected(seg, args, ".rune/skills/") {
			return block("Bloqueado por Runeforge: el desarrollador no modifica las skills del proyecto; deciden cómo se prueba y se revisa su trabajo.")
		}
		// Va al final para que un archivo protegido explique su propia regla.
		if spec.RoleEdit(agentType) != spec.EditAll {
			if d := readOnlyShell(seg, args, agentType); d.Block {
				return d
			}
		}
	}
	return allow()
}

// gitValueOptions son las opciones globales de git que llevan su valor en
// el argumento siguiente.
var gitValueOptions = map[string]bool{"-C": true, "-c": true, "--git-dir": true, "--work-tree": true, "--namespace": true, "--super-prefix": true, "--config-env": true, "--exec-path": true, "--list-cmds": true}

// gitArgs salta las opciones globales de git (-C <dir>, -c clave=valor,
// --work-tree <dir>, --git-dir=…) y devuelve el subcomando con sus
// argumentos.
func gitArgs(args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if gitValueOptions[args[0]] && len(args) > 1 {
			args = args[2:]
			continue
		}
		args = args[1:]
	}
	return args
}

// gitReads son los subcomandos de git que solo leen. Un rol sin Edit solo
// corre estos: una lista de lo permitido no depende de conocer cada forma de
// escribir.
var gitReads = map[string]bool{"status": true, "diff": true, "log": true, "show": true, "blame": true, "grep": true, "ls-files": true, "ls-tree": true, "rev-parse": true, "rev-list": true, "describe": true, "shortlog": true, "cat-file": true, "show-ref": true, "merge-base": true, "name-rev": true, "diff-tree": true, "diff-index": true, "diff-files": true, "for-each-ref": true, "count-objects": true, "check-ignore": true, "version": true, "help": true, "branch": true}

// gitBranchList son los argumentos con los que git branch solo lista.
var gitBranchList = map[string]bool{"--show-current": true, "-a": true, "--all": true, "-r": true, "--remotes": true, "-l": true, "--list": true, "-v": true, "-vv": true, "--no-color": true}

// gitReadOnly dice si el comando git solo lee.
func gitReadOnly(args []string) bool {
	sub := gitArgs(args)
	if len(sub) == 0 {
		return true // git --version
	}
	if !gitReads[sub[0]] {
		return false
	}
	for _, a := range sub[1:] {
		// git diff --output=archivo y git log --output escriben un archivo.
		if strings.HasPrefix(a, "--output") {
			return false
		}
		if sub[0] == "branch" && !gitBranchList[a] {
			return false
		}
	}
	return true
}

func guardGit(args, protectedBranches []string, currentBranch string, noPush bool) Decision {
	args = gitArgs(args)
	if len(args) == 0 || args[0] != "push" {
		return allow()
	}
	if noPush {
		return block("Bloqueado por Runeforge: en este flujo el agente no hace push. Haz commit; un paso fijo del workflow sube la rama.")
	}

	var positional []string
	for _, a := range args[1:] {
		switch {
		case a == "--force" || a == "-f" || strings.HasPrefix(a, "--force-with-lease") || a == "--force-if-includes":
			return block("Bloqueado por Runeforge: no se hace push forzado. Crea un commit nuevo en tu rama.")
		case a == "--all" || a == "--mirror":
			return block("Bloqueado por Runeforge: push de todas las ramas. Haz push solo de tu rama de trabajo.")
		case a == "--delete" || a == "-d":
			return block("Bloqueado por Runeforge: no se borran ramas remotas desde un agente.")
		case strings.HasPrefix(a, "-"):
			continue
		default:
			positional = append(positional, a)
		}
	}

	// positional[0] es el remoto; el resto, refspecs.
	var targets []string
	if len(positional) > 1 {
		for _, ref := range positional[1:] {
			if strings.HasPrefix(ref, "+") {
				return block("Bloqueado por Runeforge: no se hace push forzado (refspec con +).")
			}
			dst := ref
			if i := strings.LastIndex(ref, ":"); i >= 0 {
				dst = ref[i+1:]
			}
			if dst == "HEAD" || dst == "" {
				dst = currentBranch
			}
			targets = append(targets, strings.TrimPrefix(dst, "refs/heads/"))
		}
	} else {
		targets = []string{currentBranch}
	}

	for _, t := range targets {
		for _, p := range protectedBranches {
			if t == p {
				return blockf("Bloqueado por Runeforge: %s es una rama protegida. Trabaja en una rama feat/... y abre un PR.", p)
			}
		}
	}
	return allow()
}

// commandName quita la ruta y la extensión .exe del ejecutable.
func commandName(arg string) string {
	return strings.TrimSuffix(path.Base(slash(arg)), ".exe")
}

// segments parte un comando en los comandos simples que encadena.
func segments(command string) []string {
	// >| es una redirección (ignora noclobber), no una tubería: se
	// normaliza antes de partir por |.
	command = strings.ReplaceAll(command, ">|", ">")
	r := strings.NewReplacer("&&", "\n", "||", "\n", ";", "\n", "|", "\n", "&", "\n", "(", "\n", ")", "\n", "`", "\n", "$(", "\n")
	return strings.Split(r.Replace(command), "\n")
}

// skipEnv quita las asignaciones VAR=valor al inicio de un comando.
func skipEnv(args []string) []string {
	for len(args) > 0 && strings.Contains(args[0], "=") && !strings.HasPrefix(args[0], "-") {
		args = args[1:]
	}
	return args
}

// redirectRe encuentra redirecciones de salida: > archivo, >> archivo,
// 2> archivo (y >|, que segments ya normaliza a >). No cuenta 2>&1, que no
// escribe en un archivo.
var redirectRe = regexp.MustCompile(`\d?>>?\s*([^\s&|;]\S*)`)

func redirectTargets(seg string) []string {
	var targets []string
	for _, m := range redirectRe.FindAllStringSubmatch(seg, -1) {
		targets = append(targets, m[1])
	}
	return targets
}

// readOnlyShell bloquea que un rol sin Edit (el tech lead, y los roles de
// documentos, que no tienen Bash con Claude Code) escriba desde la terminal.
// Con Gemini CLI o Codex el rol tiene terminal aunque su lista tools no la
// tenga. Puede leer y escribir en /tmp o /dev/null. Los comandos de rune
// pasan: los que no debe correr los bloquean las reglas de rune de arriba, y
// lo que rune escribe lo valida rune. Como el resto de guard-bash, no ve las
// escrituras de un script (python -c, node -e): ese límite está en AGENTS.md.
func readOnlyShell(seg string, args []string, agentType string) Decision {
	msg := blockf("Bloqueado por Runeforge: el rol %s no modifica archivos desde la terminal. %s", roleLabel(agentType), roleHint(agentType))
	for _, target := range redirectTargets(seg) {
		t := path.Clean(slash(strings.Trim(target, `"'`)))
		if t != "/dev/null" && !strings.HasPrefix(t, "/tmp/") {
			return msg
		}
	}
	switch {
	case args[0] == "rune":
		return allow()
	case writers[args[0]]:
		return msg
	case args[0] == "git":
		if !gitReadOnly(args[1:]) {
			return msg
		}
	case args[0] == "sed" || args[0] == "perl":
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "-i") {
				return msg
			}
		}
	}
	return allow()
}

func roleLabel(agentType string) string {
	if i := strings.LastIndex(agentType, ":"); i >= 0 {
		return agentType[i+1:]
	}
	return agentType
}

func roleHint(agentType string) string {
	if spec.RoleEdit(agentType) == spec.EditNone {
		return "Revisa y deja tu veredicto en la respuesta; no corrige."
	}
	return "Escribe tus documentos de .rune/ con la herramienta de escritura."
}

var writers = map[string]bool{"tee": true, "mv": true, "cp": true, "rm": true, "truncate": true, "dd": true, "touch": true, "ln": true}

// writesProtected detecta un comando que escribe en un archivo protegido
// (stories.json, el registro) por fuera de rune.
func writesProtected(seg string, args []string, marker string) bool {
	if !strings.Contains(slash(seg), marker) {
		return false
	}
	// Una redirección hacia el archivo protegido escribe en él, sea cual sea
	// el comando: también rune report > .rune/runs/x.jsonl.
	for _, target := range redirectTargets(seg) {
		if strings.Contains(slash(target), marker) {
			return true
		}
	}
	// rune escribe estos archivos validando lo que escribe.
	if args[0] == "rune" {
		return false
	}
	if writers[args[0]] {
		return true
	}
	for _, a := range args[1:] {
		if (args[0] == "sed" || args[0] == "perl") && strings.HasPrefix(a, "-i") {
			return true
		}
	}
	return false
}

// GuardEdit revisa una edición de archivo. Bloquea escribir un secreto,
// editar .rune/stories.json y que el desarrollador modifique las pruebas de
// QA.
func GuardEdit(file, text, root string, p *spec.Project, agentType string) Decision {
	if kind := FindSecret(text); kind != "" {
		return blockf("Bloqueado por Runeforge: el contenido parece incluir un secreto (%s). Ningún secreto va en el código: léelo de una variable de entorno o de un gestor de secretos.", kind)
	}
	norm := slash(file)
	// Una ruta relativa (.rune/stories.json) se ancla para que las reglas
	// por sufijo la reconozcan.
	if !strings.HasPrefix(norm, "/") {
		norm = "/" + norm
	}
	// Sin . ni ..: .rune/../cmd/x.go es cmd/x.go y no pasa por un documento.
	norm = path.Clean(norm)
	if strings.HasSuffix(strings.ToLower(norm), "/.rune/stories.json") {
		return block("Bloqueado por Runeforge: stories.json solo cambia con `rune story mark <id> -pasa=true|false`.")
	}
	if strings.HasSuffix(strings.ToLower(norm), "/.rune/approvals.json") {
		return block("Bloqueado por Runeforge: approvals.json solo cambia con `rune approve`, que corre una persona.")
	}
	if runlog.IsLogPath(norm) {
		return block("Bloqueado por Runeforge: el registro de .rune/runs/ lo escribe rune, no un agente.")
	}
	if strings.Contains(strings.ToLower(norm), "/.rune/entrada/") {
		return block("Bloqueado por Runeforge: .rune/entrada tiene los originales que subió una persona; ningún agente los modifica.")
	}
	lower := strings.ToLower(norm)
	// project.yaml decide los comandos, las skills de cada etapa y las
	// fuentes que se leen: ningún subagente lo cambia. Lo completa el
	// orquestador en la planeación, y las fuentes las declara una persona.
	if agentType != "" && strings.HasSuffix(lower, "/.rune/project.yaml") {
		return block("Bloqueado por Runeforge: ningún subagente modifica project.yaml; decide los comandos, las skills de cada etapa y las fuentes. Si hace falta un cambio, explícalo en tu resumen.")
	}
	if agentType != "" && isHookConfig(lower) {
		return block(hookConfigMsg)
	}
	// Lo que puede escribir cada rol, igual a su lista tools: fuera de Claude
	// Code nadie más la aplica.
	switch spec.RoleEdit(agentType) {
	case spec.EditNone:
		return blockf("Bloqueado por Runeforge: el rol %s no edita archivos. %s", roleLabel(agentType), roleHint(agentType))
	case spec.EditDocs:
		if !strings.Contains(lower, "/.rune/") {
			return blockf("Bloqueado por Runeforge: el rol %s solo escribe sus documentos en .rune/; el código lo cambia el desarrollador.", roleLabel(agentType))
		}
	}
	if strings.HasSuffix(lower, "/.rune/"+fuentesRecord) {
		return block("Bloqueado por Runeforge: el registro de fuentes declaradas solo cambia con `rune fuentes agregar` o `quitar`, que corre una persona.")
	}
	// Las skills del proyecto deciden con qué conocimiento trabajan QA y el
	// tech lead: el desarrollador no puede cambiar quién lo revisa.
	if isDeveloper(agentType) && strings.Contains(lower, "/.rune/skills/") {
		return block("Bloqueado por Runeforge: el desarrollador no modifica las skills del proyecto; deciden cómo se prueba y se revisa su trabajo.")
	}
	if p == nil || !isDeveloper(agentType) {
		return allow()
	}
	rel, ok := relTo(root, file)
	if !ok {
		return allow()
	}
	if IsTestFile(rel, p.Pruebas) {
		return blockf("Bloqueado por Runeforge: %s es una prueba de QA y el desarrollador no la modifica. Si la prueba está mal, explícalo en tu resumen para que QA la revise.", rel)
	}
	return allow()
}

// HookConfigs son los archivos donde cada agente declara sus hooks. Un
// subagente que los cambia se quita las barreras para la corrida siguiente.
var HookConfigs = []string{".claude/settings.json", ".claude/settings.local.json", ".gemini/settings.json", ".codex/hooks.json", ".agents/hooks.json", ".gemini/config/hooks.json"}

const hookConfigMsg = "Bloqueado por Runeforge: ningún subagente modifica la configuración de hooks de un agente; son sus barreras. Si hace falta un cambio, explícalo en tu resumen."

func isHookConfig(lower string) bool {
	for _, c := range HookConfigs {
		if strings.HasSuffix(lower, "/"+c) {
			return true
		}
	}
	return false
}

// isDeveloper reconoce al subagente desarrollador con o sin el prefijo del
// plugin (rune:desarrollador).
func isDeveloper(agentType string) bool {
	return agentType == "desarrollador" || strings.HasSuffix(agentType, ":desarrollador")
}

// IsTestFile dice si una ruta relativa a la raíz coincide con algún patrón
// de pruebas. Un patrón que termina en / es una carpeta en cualquier nivel;
// uno con / se compara con la ruta completa; uno sin / con el nombre del
// archivo.
func IsTestFile(rel string, patterns []string) bool {
	rel = strings.TrimPrefix(slash(rel), "./")
	base := path.Base(rel)
	for _, pat := range patterns {
		pat = slash(pat)
		switch {
		case strings.HasSuffix(pat, "/"):
			dir := strings.TrimSuffix(pat, "/")
			if strings.HasPrefix(rel, dir+"/") || strings.Contains(rel, "/"+dir+"/") {
				return true
			}
		case strings.Contains(pat, "/"):
			if ok, _ := path.Match(pat, rel); ok {
				return true
			}
		default:
			if ok, _ := path.Match(pat, base); ok {
				return true
			}
		}
	}
	return false
}

// slash pasa una ruta a barras normales, venga de Windows o no.
func slash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

// relTo devuelve file relativo a root. Compara sin mayúsculas porque en
// Windows E:\Proyectos y e:\proyectos son la misma carpeta.
func relTo(root, file string) (string, bool) {
	r := strings.TrimSuffix(slash(root), "/")
	f := slash(file)
	if r == "" || len(f) <= len(r)+1 || !strings.EqualFold(f[:len(r)], r) || f[len(r)] != '/' {
		return "", false
	}
	return f[len(r)+1:], true
}

// Format ejecuta el comando format del proyecto sobre file, sin shell: la
// ruta va como un solo argumento, así un nombre raro no se interpreta.
func Format(file, root string, p *spec.Project, run func(dir string, argv []string) error) error {
	if p == nil || p.Format == "" || file == "" {
		return nil
	}
	if _, ok := relTo(root, file); !ok {
		return nil
	}
	argv := strings.Fields(p.Format)
	for i, a := range argv {
		argv[i] = strings.ReplaceAll(a, "{archivo}", file)
	}
	return run(root, argv)
}
