# Runeforge

Flujo de desarrollo agéntico: de un requerimiento a un PR revisado, con roles, skills y hooks.

Un requerimiento pasa por análisis, PRD, arquitectura y épicas; cada épica declara qué skills y hooks necesita. Un agente implementa historia por historia, otro verifica y uno independiente revisa. Tú apruebas el PRD, la arquitectura y el merge; lo demás corre solo.

## Estado

La base del plugin y su CI están listas. Cada etapa entra como un issue y un PR.

| Nivel | Qué trae | Estado |
| --- | --- | --- |
| 2.1 Base y plugin | Manifiesto, skill de estado, contexto para agentes, CI | Hecho |
| 2.2 Plantillas y validación | Especificaciones y épicas con esquema | Hecho |
| 2.3 Roles, skills y `/feature` | Un subagente por rol y la planeación con aprobaciones | Hecho |
| 2.4 Hooks | `project.yaml`, `rune doctor`, `rune story` y hooks | Hecho |
| 2.5 Flujo automático en GitHub | Issue → PR → revisión → corrección | Pendiente |
| 2.6 Registro y métricas | Reporte de cada corrida | Pendiente |
| 2.7 Corrida real | Un requerimiento de punta a punta | Pendiente |

## Probarlo

Necesitas [Claude Code](https://code.claude.com/docs/en/quickstart).

```bash
git clone https://github.com/jcasmer/runeforge
cd runeforge
claude plugin validate .
claude --plugin-dir .
```

Dentro de la sesión:

| Comando | Qué hace |
| --- | --- |
| `/rune:status` | Muestra la versión cargada y sus componentes |
| `/rune:feature <requerimiento>` | Contexto, PRD, arquitectura, épicas e historias, con dos aprobaciones tuyas |
| `/rune:historia <id>` | QA escribe pruebas que fallan, el desarrollador implementa, se verifica y el tech lead revisa |

## Roles

| Rol | Hace |
| --- | --- |
| Analista técnico | Contexto del código y del dominio |
| BA | PRD con criterios Dado / Cuando / Entonces |
| Arquitecto | Diseño, componentes y alternativas descartadas |
| Planificador | Épicas, historias y skills por épica |
| QA automatizador | Pruebas que fallan, una por criterio |
| Desarrollador | Código hasta que las pruebas pasen, sin tocarlas |
| Tech lead | Revisión del diff; no edita |

Skills de stack: `go-hexagonal`, `go-practices`, `go-testing`, `postgres-migrations`, `vue-quasar` y `security-review`.

## CLI

```bash
go install github.com/jcasmer/runeforge/cmd/rune@latest
```

| Comando | Qué hace |
| --- | --- |
| `rune init` | Crea `.rune/project.yaml` desde la plantilla, si no existe |
| `rune doctor` | Comprueba que el proyecto sea un repo git, que `project.yaml` sea válido y que las herramientas estén instaladas |
| `rune validate` | Valida épicas, historias y `project.yaml` |
| `rune story mark <id> -pasa=true` | Registra el resultado de un intento; la única forma de cambiar `pasa` e `intentos` |
| `rune cover -min 80 cover.out` | Falla si la cobertura de un perfil de Go queda bajo el mínimo |
| `rune hook <nombre>` | Lo llama Claude Code; no se usa a mano |

Cada proyecto declara en `.rune/project.yaml` sus comandos de prueba, lint, cobertura y formato, las herramientas que necesita y los patrones de sus archivos de prueba. Así Runeforge funciona igual con Go, Python o TypeScript.

## Hooks

Lo que se puede garantizar no se le pide al modelo. Con el plugin activo y `rune` en el PATH:

| Hook | Cuándo | Qué hace |
| --- | --- | --- |
| `guard-bash` | Antes de cada comando de terminal | Bloquea push a una rama de `ramas_protegidas` (o a `main` y `master` si no hay `project.yaml`), push forzado, borrar ramas remotas, `gh pr merge` y escrituras a `stories.json` |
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
