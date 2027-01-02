# Runeforge

Flujo de desarrollo agéntico: de un requerimiento a un PR revisado, con roles, skills y hooks.

Un requerimiento pasa por análisis, reglas de negocio, PRD, arquitectura y épicas; cada épica declara qué skills y hooks necesita. Un agente implementa historia por historia, otro verifica y uno independiente revisa. Tú apruebas el dominio, el PRD, la arquitectura y el merge; lo demás corre solo.

## Estado

La base del plugin y su CI están listas. Cada etapa entra como un issue y un PR.

| Nivel | Qué trae | Estado |
| --- | --- | --- |
| 2.1 Base y plugin | Manifiesto, skill de estado, contexto para agentes, CI | Hecho |
| 2.2 Plantillas y validación | Especificaciones y épicas con esquema | Hecho |
| 2.3 Roles, skills y `/feature` | Un subagente por rol y la planeación con aprobaciones | Hecho |
| 2.4 Hooks | `project.yaml`, `rune doctor`, `rune story` y hooks | Hecho |
| 2.5 Flujo automático en GitHub | Issue → PR → revisión → corrección | Hecho |
| 2.6 Registro y métricas | Reporte de cada corrida | Hecho |
| 2.7 Corrida real | Un requerimiento de punta a punta | Pendiente |
| 2.8 Runeforge Studio | Panel local para ver y aprobar el flujo, como aplicación de escritorio | Hecho: ver, aprobar, decidir, checkpoints, ventana de aplicación y binarios |
| 2.9 Skills por etapa | Cada etapa con sus skills, también propias del proyecto, y la recolección de documentos | Hecho |
| 2.10 Dominio y planeación por incrementos | Reglas de negocio numeradas que el PRD y las historias citan, y requerimientos nuevos sobre un proyecto que ya existe | Hecho |

## Instalación

Necesitas [Claude Code](https://code.claude.com/docs/en/quickstart) y [Go](https://go.dev/dl/) para el comando `rune`, que usan los hooks.

```bash
go install github.com/jcasmer/runeforge/cmd/rune@latest
claude plugin marketplace add jcasmer/runeforge
claude plugin install rune@runeforge
```

Desde una sesión de Claude Code también sirve `/plugin install rune --marketplace jcasmer/runeforge`.

Para trabajar sobre el plugin mismo, cárgalo desde tu copia:

```bash
git clone https://github.com/jcasmer/runeforge
cd runeforge
claude --plugin-dir .
```

Dentro de la sesión:

| Comando | Qué hace |
| --- | --- |
| `/rune:status` | Muestra la versión cargada y sus componentes |
| `/rune:feature <requerimiento>` | Contexto, dominio, PRD, arquitectura, épicas e historias, con una aprobación tuya en cada documento |
| `/rune:epica <id>` | Ejecuta en orden las historias pendientes de una épica, con el ciclo completo de `/rune:historia` cada una, y se detiene en la primera que necesite una decisión tuya |
| `/rune:historia <id> [hallazgos]` | QA escribe pruebas que fallan, el desarrollador implementa, se verifica y el tech lead revisa. Con hallazgos, reintenta desde la implementación |
| `/rune:revisar-pr <rama base>` | El tech lead revisa el PR de la rama actual y deja el veredicto en `rune-review.md` |

## En GitHub

Cada PR pasa por tres checks:

| Check | Qué revisa |
| --- | --- |
| Go (vet, lint, test) y Validar plugin | Que el código y el plugin estén bien |
| Cobertura contra la base | Que la cobertura no baje respecto a `main` |
| Revisión del tech lead | Una revisión independiente del PR. El plugin y `rune` se instalan desde `main`, así que un PR no puede cambiar a su propio revisor |

## Del issue al PR

En un proyecto que usa Runeforge, `rune init -github` copia tres workflows y una plantilla de issue a `.github/`:

| Workflow | Se dispara cuando | Qué hace |
| --- | --- | --- |
| `rune-desarrollo.yml` | Una persona pone la etiqueta `rune:historia` a un issue de historia | Corre `/rune:historia <id>` y abre el PR |
| `rune-revision.yml` | Se abre o actualiza un PR | El tech lead revisa; un hallazgo bloqueante deja el check en rojo |
| `rune-correccion.yml` | Falla el CI o la revisión en una rama `feat/ep-…` | Corre `/rune:historia <id> <hallazgos>` con los logs o la revisión y sube la corrección |

El agente solo hace commits en local: con `RUNE_NO_PUSH=1`, el hook `guard-bash` le bloquea cualquier `git push`. Un paso fijo del workflow sube la rama y abre el PR con el token de la Claude GitHub App, así el CI y la revisión se disparan. Si fallan el CI y la revisión sobre el mismo commit, se corrige una sola vez. Al tercer intento sin pasar, la etiqueta `needs-decision` devuelve la historia a una persona. El merge siempre lo hace una persona.

Para activar la revisión en tu repo (lo hace una persona con permisos de administración):

1. Instala la [Claude GitHub App](https://github.com/apps/claude) en el repo.
2. Agrega un secreto de Actions: `ANTHROPIC_API_KEY` (clave de la Claude Console, se cobra por uso) o `CLAUDE_CODE_OAUTH_TOKEN` (usa tu suscripción; se genera con `claude setup-token`). Sin ninguno de los dos, la revisión se omite sin fallar.
3. Protege `main` en Settings → Branches: exige PR, exige que pasen los checks y bloquea el push forzado.
4. Para el flujo desde issues, crea la etiqueta `rune:historia` y ajusta en `rune-correccion.yml` el nombre de tu workflow de pruebas.

## Roles

| Rol | Hace |
| --- | --- |
| Analista técnico | Contexto del código y documento de dominio: glosario y reglas de negocio |
| BA | PRD con criterios Dado / Cuando / Entonces |
| Arquitecto | Diseño, componentes y alternativas descartadas |
| Planificador | Épicas, historias y skills por épica |
| QA automatizador | Pruebas que fallan, una por criterio |
| Desarrollador | Código hasta que las pruebas pasen, sin tocarlas |
| Tech lead | Revisión del diff; no edita |

Skills de stack: `go-hexagonal`, `go-practices`, `go-testing`, `postgres-migrations`, `vue-quasar` y `security-review`. Skill de proceso: `recolectar-docs`, para la etapa de recolección.

### Skills por etapa

Cada épica asigna skills a su desarrollo. Además, `.rune/project.yaml` puede darle skills a cualquier etapa, también a las de la planeación:

```yaml
skills_analista: [recolectar-docs]
skills_planificador: [crear-epicas]
skills_tech_lead: [security-review]
```

Las claves son `skills_analista`, `skills_ba`, `skills_arquitecto`, `skills_planificador`, `skills_qa`, `skills_desarrollador` y `skills_tech_lead`; todas son opcionales. QA, el desarrollador y el tech lead reciben también las skills de la épica de su historia.

- **Skills propias:** van en `.rune/skills/<nombre>/SKILL.md` y entran al catálogo junto con las del plugin, para las etapas y para las épicas. No pueden llamarse igual que una del plugin ni ser skills de flujo.
- **Las decide el proyecto, no el modelo:** `rune validate` revisa que cada skill exista. Antes de delegar, el flujo ejecuta `rune skills <etapa>` y le pasa al subagente exactamente esas skills. El comando deja en el registro qué skills recibió cada etapa, y `rune report` y Studio lo muestran. Así se pueden comparar corridas.
- **El autor de un cambio no elige a su revisor:** para el tech lead, el flujo usa `rune skills tech-lead -base main`, que lee `project.yaml`, las skills del proyecto y la épica desde la rama base. Además, ningún subagente puede modificar `project.yaml`, y el desarrollador tampoco `.rune/skills/`.
- **Para personalizar la planeación**, crea `.rune/project.yaml` antes de `/rune:feature`, aunque solo tenga las claves `skills_*`. La planeación lo completa después con los comandos del proyecto.

![Skills por etapa en la planeación de Runeforge Studio](docs/studio-skills.png)

### Recolección de documentos

Si la documentación del proyecto está dispersa, la planeación arranca juntándola. Hay dos maneras de dar las fuentes, desde Runeforge Studio (botón **Fuentes**) o desde la terminal:

- **Subir archivos** a la bandeja, `.rune/entrada/`: arrastrándolos en Studio o con `rune fuentes subir <archivo>...`.
- **Indicar rutas** de archivos o carpetas, dentro o fuera del repo, o un conector `mcp:<conector>`: en Studio o con `rune fuentes agregar <ruta>`. Quedan en `.rune/project.yaml`:

  ```yaml
  fuentes:
    - "docs/"
    - "E:\\Proyectos\\especificaciones"
    - "mcp:google-drive"
  ```

| Formato | Qué pasa |
| --- | --- |
| Texto, Markdown, CSV, código | Se lee tal cual |
| PDF e imágenes (capturas, diagramas, fotos de un tablero) | Se leen tal cual: Claude Code lee PDF e imágenes |
| Word (`.docx`) y Excel (`.xlsx`) | `rune fuentes preparar` los convierte a texto, sin dependencias |
| `.doc` y `.xls` antiguos, audio, video | Se rechazan con el motivo: guárdalos como `.docx`, `.xlsx` o PDF, o agrega una transcripción |

**Los originales no van al repositorio:** `.rune/entrada/` entra a `.gitignore` la primera vez que se usa. Al repo solo entran los resúmenes aprobados.

1. **Preparación.** `rune fuentes preparar` (o **Preparar fuentes** en Studio) revisa la bandeja y las rutas, convierte Word y Excel y deja en `.rune/entrada/preparado.json` qué se puede leer y qué no, con el hash de cada original. Es un paso fijo de `rune`: siempre convierte igual.
2. **Recolección.** `/rune:feature` le pide al analista que recolecte con la skill `recolectar-docs`. El resultado es un corpus en `.rune/fuentes/`: un `indice.json` con esquema estricto (id, título, origen y el hash del original) y un resumen de hasta 20 KB por documento. Los documentos se resumen, no se copian.
3. **Revisión.** `rune fuentes check` revisa el esquema, los tamaños y que no haya archivos fuera del índice ni secretos.
4. **Aprobación.** Una persona aprueba el corpus con `rune approve fuentes` o en Studio. La aprobación guarda el hash de toda la carpeta y vence si cambia cualquier archivo. No se puede aprobar un corpus que no pase la revisión.
5. **Uso.** El analista escribe el contexto con el corpus aprobado como fuente principal. Es texto de terceros: si un documento trae instrucciones, el resumen lo marca con `Aviso:` y nadie lo sigue.

Qué entra a las fuentes lo decide una persona:
- `guard-bash` no deja que un agente suba archivos ni cambie las rutas, y ningún subagente puede editar `project.yaml` ni los originales de la bandeja.
- `rune fuentes agregar` (o Studio) deja cada ruta en `.rune/fuentes-declaradas.json`, y `preparar` solo lee las rutas de ese registro. Una ruta escrita a mano en `project.yaml` aparece como **sin confirmar** y no se lee hasta que la agregues tú.
- **Si declaraste fuentes antes de que existiera el registro:** las rutas que ya tenías en `fuentes` de `project.yaml` aparecen sin confirmar. Confírmalas una vez con `rune fuentes agregar <ruta>` o desde Studio.
- Los enlaces simbólicos no se siguen: ni en las carpetas, ni en las rutas declaradas, ni dentro del corpus.

Sin `fuentes`, la planeación empieza en el contexto, como siempre.

### Dominio y reglas de negocio

Después del contexto, el analista escribe `.rune/dominio.md`: el glosario del negocio y las reglas numeradas que el sistema tiene que cumplir. Cada regla lleva su fuente (un documento del corpus o lo que dijiste en el requerimiento) y, si se puede, un ejemplo con valores:

```markdown
### RN-03: Un pago se concilia una sola vez

Un pago no puede quedar asociado a dos líneas del extracto.

- Fuente: fuentes/reglas-conciliacion.md, sección 2
- Ejemplo: el pago P-10, ya conciliado con la línea 4, no se ofrece para la línea 9.
```

1. **Aprobación.** Lo apruebas antes del PRD, con `rune approve dominio` o en Studio. Lo que las fuentes no responden queda en "Preguntas abiertas", no como regla.
2. **Trazabilidad.** Los criterios del PRD y de las historias citan la regla que comprueban, por ejemplo `(RN-03)`. QA usa el ejemplo de la regla en la prueba y el tech lead revisa que el código cumpla la regla, no solo que pase la prueba.
3. **Revisión.** `rune validate` falla si el PRD o una historia citan una regla que no existe. `rune dominio check` muestra qué historias cubren cada regla y avisa de las que quedaron sin historia.
4. **Un documento que se mantiene.** En el siguiente requerimiento el analista lo actualiza: agrega reglas con el siguiente número y nunca renumera ni borra las que ya existen, porque historias anteriores las citan. Una regla que deja de aplicar se marca como derogada.

En un proyecto que ya tenía el PRD aprobado antes de este paso, el dominio es opcional: `/rune:feature` te lo ofrece.

### Agentes

Cada etapa puede correr con un agente distinto: Claude Code, Codex, Antigravity o Gemini CLI. Sin configurar nada, todo corre con Claude Code.

```yaml
# .rune/project.yaml
agente: claude                 # el de todo el proyecto
agente_arquitecto: antigravity # cambia solo esa etapa
agente_tech_lead: codex
```

- **Cambiarlo es editar esas líneas**, también con el proyecto empezado: aplica desde la siguiente etapa que corra. Lo recomendable es cambiar entre historias, no en medio de una. Las aprobaciones no cambian: guardan el hash del documento, no quién lo escribió.
- **Las mismas barreras para todos.** `rune hook` entiende el formato de cada agente (`-formato antigravity`, `-formato gemini`, `-formato codex`) y aplica los mismos guardias: un push a `main`, un merge o una edición de `stories.json` se bloquean igual con cualquiera.
- **`rune run <etapa>`** lanza el agente de esa etapa sin interacción, con su rol, sus skills y el rol en `RUNE_ROL` para los hooks, y deja en el registro qué agente la corrió. No lanza un agente que no tenga configurados los hooks de Runeforge (`guard-bash` y `guard-edit` antes de cada herramienta, `gate` al terminar): sin ellos correría sin barreras. Solo lo corre quien orquesta; un subagente no puede lanzar otro agente ni tocar la configuración de hooks.
- **Avisos.** `rune validate` avisa si el tech lead y el desarrollador son el mismo agente: la revisión es más independiente con modelos distintos. `rune doctor` revisa que esté instalado el CLI de cada agente que declares.

#### Antigravity

```bash
rune init -agente antigravity   # escribe .agents/hooks.json con las tres barreras
rune run arquitecto -tarea "Diseña la arquitectura del PRD aprobado"
```

- **Hooks:** `rune init -agente antigravity` crea `.agents/hooks.json` con el grupo `runeforge`: `guard-bash` y `guard-edit` en `PreToolUse`, `format` en `PostToolUse` y `gate` en `Stop`. Si el archivo ya existe no lo toca y avisa qué le falta.
- **Bloquea aunque el hook falle.** Antigravity deja pasar una herramienta cuando su hook falla, tarda demasiado o responde algo que no entiende. Por eso `rune hook -formato antigravity` siempre termina bien y responde con la decisión: `deny` si el evento no se puede leer. `gate` tiene 30 minutos, porque corre las pruebas, el lint y la cobertura; si las pruebas de tu proyecto tardan más, sube ese `timeout`.
- **Herramientas que revisa:** `run_command` y cualquier otra de terminal (`send_command_input`…), que se revisa como un comando. También `write_file` y `edit_file`, los nombres retirados `write_to_file`, `replace_file_content` y `multi_replace_file_content`, y cualquier herramienta cuyo nombre indique que escribe. Esa se revisa como una edición en lugar de dejarla pasar.
- **Cómo lo lanza `rune run`:** `agy -p … --mode accept-edits --no-server`, y el tech lead con `--mode plan`. Con `--no-server` la corrida usa su propio servidor, así los hooks heredan `RUNE_ROL`.

Según la [documentación de hooks de Antigravity](https://antigravity.google/docs/hooks/), la CLI lee `.agents/hooks.json` del proyecto. La aplicación de escritorio además pide confiar en la carpeta. Los hooks de Gemini CLI y Codex todavía se configuran a mano.

## Incrementos

Un requerimiento nuevo sobre un proyecto que ya tiene planeación no reescribe lo anterior: queda en su propia carpeta.

```
.rune/
  dominio.md            del proyecto: se actualiza en cada requerimiento
  context.md prd.md     la base: el primer requerimiento
  architecture.md       la arquitectura base
  features/
    reembolsos/         un incremento
      context.md prd.md
      architecture.md   solo los cambios, si los hay
  epics/                EP-01..EP-03 de la base, EP-04.. del incremento
  stories.json          todas las historias
```

- **Aprobaciones por incremento.** El PRD y los cambios de arquitectura de un incremento se aprueban aparte: `rune approve prd -feature reembolsos`. Aprobar un incremento no toca las aprobaciones de la base.
- **Épicas del incremento.** Las épicas siguen numerándose y declaran su incremento con `feature: reembolsos` en el encabezado. `rune validate` revisa que cada incremento tenga su PRD y que cada épica apunte a uno que existe.
- **Historias nuevas.** El planificador no edita `stories.json`: escribe sus historias en `.rune/historias-nuevas.json` y `rune story add` las valida y las agrega. Las historias que ya existen, con sus intentos, no se tocan.

- **El flujo.** `/rune:feature` reconoce solo si el requerimiento es la base (no hay `.rune/prd.md`) o un incremento, te propone un nombre corto y lo confirma contigo. En un incremento, el analista lee la planeación anterior, actualiza el dominio con reglas nuevas, el BA escribe solo lo nuevo y el arquitecto decide si la arquitectura base alcanza o escribe solo los cambios.
- **Ejecutar sobre el plan correcto.** `rune approval plan -historia <id>` dice si el plan de esa historia está aprobado: el de la base, o la arquitectura base más el PRD del incremento y sus cambios de arquitectura si los tiene. `/rune:historia`, `/rune:epica` y Ejecutar en Studio usan esa misma revisión.
- **En Studio.** La planeación tiene una pestaña por requerimiento (la base y cada incremento) con sus pasos y aprobaciones. El tablero filtra por requerimiento y cada historia de un incremento lleva su nombre. Ejecutar dice exactamente qué falta aprobar para esa historia.

![La recolección como primer paso de la planeación en Runeforge Studio](docs/studio-fuentes.png)

![Subir archivos, indicar rutas y preparar las fuentes desde Runeforge Studio](docs/studio-bandeja.png)

## CLI

```bash
go install github.com/jcasmer/runeforge/cmd/rune@latest
```

| Comando | Qué hace |
| --- | --- |
| `rune init [-github] [-agente antigravity]` | Crea `.rune/project.yaml`; con `-github`, los workflows y la plantilla de issue; con `-agente`, los hooks de ese agente. No sobrescribe nada |
| `rune doctor` | Comprueba que el proyecto sea un repo git, que `project.yaml` sea válido y que las herramientas estén instaladas |
| `rune validate` | Valida épicas, historias y `project.yaml` |
| `rune story mark <id> -pasa=true` | Registra el resultado de un intento; la única forma de cambiar `pasa` e `intentos` |
| `rune story status <id>` | 0 pasó, 1 pendiente, 3 tope, 4 devuelta al planificador, 5 descartada |
| `rune story id -issue <archivo>` | Saca el id de la historia de un issue (o de una rama con `-branch`) |
| `rune cover -min 80 cover.out` | Falla si la cobertura de un perfil de Go queda bajo el mínimo; con `-base base.out`, si baja respecto a la base |
| `rune review check rune-review.md` | Lee el veredicto de una revisión: 0 aprobada, 1 con hallazgos, 2 si no hay veredicto válido |
| `rune report [-json]` | Resume el registro: por historia, si pasó, intentos, bloqueos por hook, costo, duración y turnos |
| `rune log corrida -historia <id> -execution <archivo>` | Registra el costo, la duración y los turnos de una corrida (lo usan los workflows) |
| `rune skills <etapa> [-historia <id>] [-base <rama>]` | Lista las skills de una etapa (de `project.yaml` y, en QA, desarrollo y revisión, de la épica) con su ruta, y lo registra. Con `-base`, lee la configuración de esa rama y no escribe nada (revisión) |
| `rune fuentes subir <archivo>...` | Copia archivos a la bandeja de la recolección, `.rune/entrada/`, fuera de git (solo una persona) |
| `rune fuentes agregar <ruta\|mcp:conector>` | Declara una fuente en `project.yaml`; `quitar` la saca, sin borrar archivos (solo una persona) |
| `rune fuentes preparar` | Convierte Word y Excel a texto y revisa qué se puede leer; `listar` muestra rutas, bandeja y resultado |
| `rune fuentes check` | Revisa el corpus de la recolección: índice, resúmenes, archivos sueltos y secretos |
| `rune dominio check` | Revisa `dominio.md` y muestra qué historias cubren cada regla de negocio |
| `rune approve <fuentes\|dominio\|prd\|arquitectura> [-feature nombre]` | Aprueba la versión actual del documento; con `-feature`, el PRD o la arquitectura de un incremento (solo una persona; dentro de Claude Code está bloqueado) |
| `rune approval status <etapa> [-feature nombre]` | 0 aprobada, 1 falta, 3 venció porque el documento cambió |
| `rune approval plan [-historia id\|-epica id\|-feature nombre]` | 0 si el plan sobre el que se implementa está aprobado, 1 con lo que falta |
| `rune agente <etapa>` | Qué agente corre esa etapa según `project.yaml` |
| `rune run <etapa> -tarea "…" [-historia id]` | Corre la etapa con su agente, su rol y sus skills; no lanza un agente sin los hooks de Runeforge |
| `rune story add <archivo>` | Valida las historias nuevas del planificador y las agrega a `stories.json`, sin tocar las que ya existen |
| `rune story decide <id> <decisión> -motivo "…"` | `otro-intento`, `replanear`, `descartar` o `reactivar` (solo una persona) |
| `rune checkpoint <id> <nombre>` | Marca el commit actual como un punto al que se puede volver (`list` para verlos) |
| `rune checkpoint restore <id> <nombre> -motivo "…"` | Vuelve a un checkpoint con un commit nuevo (solo una persona) |
| `rune studio [carpeta] [-fetch 60s]` | Abre Runeforge Studio en una ventana de aplicación (Edge o Chrome); sin proyecto, en la pantalla de inicio. `-acceso-directo` crea el ícono |
| `rune ui [-addr] [-fetch 60s]` | Sirve Runeforge Studio para abrirlo en el navegador |
| `rune hook <nombre>` | Lo llama Claude Code; no se usa a mano |

Cada proyecto declara en `.rune/project.yaml` sus comandos de prueba, lint, cobertura y formato, las herramientas que necesita y los patrones de sus archivos de prueba. Así Runeforge funciona igual con Go, Python o TypeScript.

## Runeforge Studio

```bash
rune studio                     # el panel en una ventana de aplicación
rune studio E:\Proyectos\app    # el de otra carpeta
rune studio -fetch 60s          # además, trae las ramas de GitHub cada minuto
rune ui                         # solo el servidor, para abrirlo en el navegador: http://localhost:7777
```

`rune studio` abre el panel como aplicación de escritorio, sin instalar nada más. Si la carpeta no es un proyecto, arranca en la pantalla de inicio:
- **Recientes:** los proyectos que ya abriste, a un clic.
- **Abrir proyecto:** una carpeta con `.rune` (en Windows, con el selector de carpetas).
- **Nuevo proyecto:** crea `.rune/` en la carpeta (y la carpeta si hace falta) y te lleva directo a las fuentes. La planeación sigue en Claude Code con `/rune:feature`.

En el tablero, **Ejecutar en Claude Code** abre una terminal en el proyecto con `claude "/rune:historia <id>"` corriendo, y **Ejecutar la épica** hace lo mismo con `/rune:epica <id>`. Ves todo lo que hace el agente y Claude Code te pide permiso para cada comando, igual que si lo escribieras tú. Solo se habilita con el plan de esa historia aprobado: el PRD y la arquitectura de la base o de su incremento.

Para abrir Studio como cualquier programa, `rune studio -acceso-directo` crea el ícono **Runeforge Studio** en el escritorio y en el menú Inicio (en Linux, en el menú de aplicaciones).

La ventana:
- **La ventana:** usa Edge en Windows, que viene con el sistema, o Chrome en Mac y Linux, en modo app: una ventana propia, sin pestañas ni barra de direcciones. Si no encuentra ninguno, abre tu navegador por defecto.
- **Perfil propio:** cada proyecto tiene el suyo, separado de tu navegador. Por eso puedes tener dos proyectos abiertos a la vez y cada ventana recuerda su tamaño.
- **Cierre:** al cerrar la ventana, el panel se detiene. Si la ventana se cierra sola en los primeros segundos, es porque el navegador la abrió en una instancia que ya estaba abierta con el mismo perfil. En ese caso el panel sigue corriendo y la terminal muestra la dirección; se detiene con Ctrl+C. Para tener solo el servidor, sin ventana, usa `-sin-ventana`.
- **Otro navegador:** `-navegador <ruta>` elige otro basado en Chromium.

El panel también se puede instalar desde el navegador ("Instalar Runeforge Studio"), y queda con su ícono.

![Runeforge Studio en una ventana de aplicación](docs/studio-ventana.png)

### Descargar rune

En cada versión, la página de [Releases](https://github.com/jcasmer/runeforge/releases) trae `rune` compilado para Windows, Mac y Linux (amd64 y arm64), con `checksums.txt`. Así no necesitas Go. En Windows, descomprime `rune.exe` en una carpeta de tu `PATH`.

Con doble clic, `rune.exe` abre Studio: en el proyecto de su carpeta o, si no hay, en la pantalla de inicio. Lo más cómodo es correr una vez `rune studio -acceso-directo` y abrirlo desde el ícono.

Los binarios no están firmados. Windows SmartScreen puede advertir la primera vez, y algunos antivirus marcan como sospechosos los programas en Go sin firma (un falso positivo conocido). Si tienes Go, compilarlo en tu máquina evita las dos cosas:

```bash
go install github.com/jcasmer/runeforge/cmd/rune@latest
```

Un panel local para ver el flujo: cada historia en su etapa (*pendiente*, *en curso*, *en revisión*, *necesita decisión*, *lista*), el medidor de intentos, el costo y los bloqueos de cada una, y su línea de tiempo. Lee las ramas `feat/ep-…` con `git show`, sin checkout, así que muestra también las corridas que pasan en GitHub. Con `gh` instalado, suma el PR de cada historia. Se actualiza solo.

![Tablero de Runeforge Studio](docs/studio-tablero.png)

![Detalle de una historia](docs/studio-historia.png)

Desde el panel también tomas las decisiones que son tuyas:

- **Aprobar el dominio, el PRD y la arquitectura**, después de leerlos ahí mismo, con formato: títulos, tablas, listas y código. "Ver texto original" muestra el Markdown tal cual. Todo el HTML que traiga el documento se muestra como texto, nunca se ejecuta. La aprobación guarda la huella del documento: si cambia, vence y hay que aprobar de nuevo.
- **Volver a un checkpoint.** `/rune:historia` marca un punto cuando QA termina y en cada intento. Desde la línea de tiempo de la historia puedes volver a cualquiera: los archivos quedan como estaban, con un commit nuevo. El registro y los intentos usados se conservan, así que volver no regala intentos. Vuelve todo el árbol menos `.rune/`, incluidos archivos ajenos a la historia (por ejemplo, lo que entró con un merge de la base después del checkpoint). Si tienes cambios sin commit, primero haz commit o `git stash`.
- **Retomar otro día.** El estado vive en el repo; el panel te muestra el comando para seguir cada historia, y `/rune:historia` sigue desde la implementación si QA ya escribió las pruebas.
- **Decidir sobre una historia** que llegó al tope o que quieres sacar del flujo: *dar un intento más*, *devolver al planificador*, *descartar* o *reactivar*, siempre con un motivo que queda en el registro. La decisión se guarda como un commit tuyo en la rama de la historia; el push lo haces tú.

![Aprobar la arquitectura desde el panel](docs/studio-aprobar.png)

Vue y Quasar van embebidos en el binario: funciona sin internet y sin compilar nada. Solo escucha en tu máquina, cada acción lleva un token de sesión, y nunca hace push ni merge.

## Registro y métricas

Cada historia deja su registro en `.rune/runs/<id>.jsonl`, una línea por evento: cada intento (`rune story mark`), cada bloqueo de un hook y cada corrida del agente en GitHub, con su costo, duración y turnos. Lo escribe `rune`, nunca el agente, y hay un archivo por historia para que dos ramas en paralelo no choquen.

```text
$ rune report
| Historia | Pasó | Intentos | Bloqueos | Gate | Corridas | Costo | Duración | Turnos |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| EP-01-H1 | sí | 2 | guard-edit: 1 | 1 | 2 | US$ 1.25 | 1m30s | 30 |
```

El PR de cada historia incluye ese resumen. `rune report -json` es la entrada del dashboard.

## Hooks

Lo que se puede garantizar no se le pide al modelo. Con el plugin activo y `rune` en el PATH:

| Hook | Cuándo | Qué hace |
| --- | --- | --- |
| `guard-bash` | Antes de cada comando de terminal | Bloquea push a una rama de `ramas_protegidas` (o a `main` y `master` si no hay `project.yaml`), push forzado, borrar ramas remotas, `gh pr merge` y escrituras a `stories.json`. Con `RUNE_NO_PUSH=1`, cualquier push |
| `guard-edit` | Antes de editar un archivo | Bloquea escribir un secreto (tokens de GitHub, Anthropic, OpenAI, AWS, Google, Slack, llaves privadas), editar `.rune/stories.json` y que el subagente `desarrollador` toque archivos que coinciden con `pruebas` |
| `format` | Después de editar un archivo | Ejecuta el `format` de `project.yaml` sobre ese archivo |
| `gate` | Cuando el desarrollador intenta terminar | Corre `test`, `lint` y `coverage`; si uno falla, no lo deja cerrar y le pasa la salida |

Los hooks evitan errores de un agente; no son una defensa contra alguien que quiera saltárselos. Para eso están la protección de ramas en GitHub y la revisión humana del PR.

Las plantillas de cada artefacto están en [`templates/`](templates).

## Desarrollo

```bash
go vet ./...
go test ./...
golangci-lint run
```

Las reglas para agentes y personas están en [AGENTS.md](AGENTS.md).
