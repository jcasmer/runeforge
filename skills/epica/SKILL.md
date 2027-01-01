---
name: epica
description: Ejecuta en orden las historias pendientes de una épica de Runeforge, cada una con el ciclo de /rune:historia, y se detiene en la primera que necesite una decisión de una persona.
disable-model-invocation: true
argument-hint: "<id de épica, por ejemplo EP-01>"
---

Vas a ejecutar las historias pendientes de la épica **$0**, una por una.

## Antes de empezar
1. Ejecuta `rune approval plan -epica $0`. Sigue solo si sale con 0: revisa el plan de la épica, de la base o de su incremento. No se implementa sobre un plan sin aprobar: si sale con 1, detente, muestra qué falta y pide que una persona lo apruebe (en Runeforge Studio o con `rune approve`).
2. Lee `.rune/epics/$0.md` y las historias de `.rune/stories.json` con `"epica": "$0"`. Si la épica no existe, detente y dilo.
3. Arma la lista en el orden de `stories.json`. Para cada historia, corre `rune story status <id>` y deja solo las que salen con 1 (pendiente). Muéstrale la lista a la persona antes de empezar.

## Ciclo
Para cada historia pendiente, en orden:

1. Ejecútala siguiendo **completo** el ciclo de `${CLAUDE_PLUGIN_ROOT}/skills/historia/SKILL.md`, con todas sus reglas: su rama propia `feat/<id>`, QA, desarrollo, verificación con los comandos de `project.yaml`, revisión del tech lead, `rune story mark` y checkpoints. No te saltes ni acortes pasos porque haya más historias en la cola.
2. Al terminar la historia, vuelve a `main` (o a la rama base del proyecto) antes de empezar la siguiente: cada historia sale de la base, no de la anterior.
3. **Detente** (no sigas con la próxima historia) si:
   - `rune story mark` sale con 3: la historia llegó al tope y una persona tiene que decidir;
   - la historia depende de otra que todavía no pasó;
   - algo del entorno falla (`rune doctor`, comandos de `project.yaml`).

   En ese caso resume qué pasó y qué tiene que decidir la persona: dar otro intento, replanear o descartar, en Runeforge Studio o con `rune story decide`. Tú no puedes decidir.
4. Si la historia pasó, sigue con la siguiente.

## Al terminar
Resume por historia: si pasó, cuántos intentos usó, su rama y si quedó algo pendiente. Las ramas quedan listas para que una persona haga push y abra los PR; ningún agente hace merge.

## Reglas
- Cada subagente corre en primer plano: al delegar, espera su resultado en la misma vuelta (con la herramienta Agent, `run_in_background: false`). Nunca termines tu turno esperando que un subagente avise: en un workflow de GitHub no hay nadie que te retome, y la sesión se cierra sin resultado.
- Una historia a la vez. Nunca mezcles cambios de dos historias en una rama.
- Las reglas de `/rune:historia` aplican a cada historia, incluido que solo `rune story mark` cambia `stories.json` y que volver a un checkpoint o decidir es de una persona.
- Si el contexto de la conversación se vuelve muy largo, termina la historia en curso, resume y pídele a la persona que siga con `/rune:epica $0` en una sesión nueva: las historias que ya pasaron se saltan solas.
