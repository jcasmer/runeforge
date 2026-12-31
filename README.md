# Runeforge

Flujo de desarrollo agéntico: de un requerimiento a un PR revisado, con roles, skills y hooks.

Un requerimiento pasa por análisis, PRD, arquitectura y épicas; cada épica declara qué skills y hooks necesita. Un agente implementa historia por historia, otro verifica y uno independiente revisa. Tú apruebas el PRD, la arquitectura y el merge; lo demás corre solo.

## Estado

La base del plugin y su CI están listas. Cada etapa entra como un issue y un PR.

| Nivel | Qué trae | Estado |
| --- | --- | --- |
| 2.1 Base y plugin | Manifiesto, skill de estado, contexto para agentes, CI | Hecho |
| 2.2 Plantillas y validación | Especificaciones y épicas con esquema | Hecho |
| 2.3 Roles, skills y `/feature` | Un subagente por rol y la planeación con aprobaciones | Pendiente |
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

Dentro de la sesión, ejecuta `/runeforge:status`: responde con la versión cargada.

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
