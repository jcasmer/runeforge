---
name: historia
description: Ejecuta una historia de .runeforge/stories.json con el ciclo de Runeforge - QA escribe pruebas que fallan, el desarrollador implementa, se verifican y el tech lead revisa.
disable-model-invocation: true
argument-hint: <id de historia, por ejemplo EP-01-H1>
---

Vas a ejecutar la historia **$ARGUMENTS** con el ciclo de Runeforge.

Plantilla de revisión: `${CLAUDE_PLUGIN_ROOT}/templates/review.md`

## Antes de empezar
1. Lee la historia en `.runeforge/stories.json` y su épica en `.runeforge/epics/`. Si no existe, o ya tiene `pasa: true`, detente y dilo.
2. Si `intentos` ya es 3, detente: la historia necesita una decisión humana.
3. Crea o usa la rama `feat/<id de la historia en minúsculas>`. Nunca trabajes en `main`.

## Ciclo
1. **Pruebas.** Subagente `qa`: escribe las pruebas de los criterios y confirma que fallan. Pásale las skills de la épica.
2. **Commit de las pruebas.** Haz un commit solo con lo que escribió QA: `test: pruebas de <id>`. Anota su hash: es la base para comprobar que nadie modifica esas pruebas después. Solo se hace en el primer intento; en los reintentos se usa el mismo commit.
3. **Implementación.** Subagente `desarrollador`: implementa hasta que las pruebas pasen, sin modificarlas. Pásale las skills de la épica.
4. **Pruebas intactas.** Ejecuta `git diff --name-only <hash de QA> -- <archivos de QA>` (incluidos los cambios sin commit). Si alguno cambió, la historia falla en este intento: el desarrollador no puede modificar las pruebas.
5. **Verificación.** Ejecuta tú el comando de pruebas del proyecto (está en `AGENTS.md`). No delegues este paso: el resultado tiene que salir del comando, no de un agente.
6. **Revisión.** Subagente `tech-lead`: revisa el diff contra la rama base. Pásale el hash del commit de QA. Guarda su veredicto en `.runeforge/reviews/<id>.md`.

## Resultado
- Si las pruebas pasan y el tech lead aprueba: cambia `pasa` a `true` en `stories.json` y suma uno a `intentos`. Haz commit en la rama.
- Si algo falla: suma uno a `intentos` y vuelve al paso 3 con la salida de las pruebas o los hallazgos bloqueantes. Al llegar a 3 intentos, detente y resume qué bloquea.

En `stories.json` solo cambias `pasa` e `intentos` de esta historia. Nada más.

## Al terminar
Informa: qué prueba cubre cada criterio, el veredicto del tech lead y cuántos intentos tomó. Recuerda que el merge lo hace una persona.
