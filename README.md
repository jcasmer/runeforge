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
| 2.4 Hooks | Controles que no dependen del modelo | Pendiente |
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
| `/runeforge:status` | Muestra la versión cargada y sus componentes |
| `/runeforge:feature <requerimiento>` | Contexto, PRD, arquitectura, épicas e historias, con dos aprobaciones tuyas |
| `/runeforge:historia <id>` | QA escribe pruebas que fallan, el desarrollador implementa, se verifica y el tech lead revisa |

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

Para validar las épicas e historias de una carpeta `.runeforge`:

```bash
go run ./cmd/runeforge validate -dir examples/minimal/.runeforge -skills skills
```

Las plantillas de cada artefacto están en [`templates/`](templates).

## Desarrollo

```bash
go vet ./...
go test ./...
golangci-lint run
```

Las reglas para agentes y personas están en [AGENTS.md](AGENTS.md).
