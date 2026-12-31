---
name: status
description: Muestra qué versión de Runeforge está cargada y qué componentes trae. Úsala para comprobar que el plugin cargó bien.
disable-model-invocation: true
allowed-tools: Bash(grep *)
---

Manifiesto del plugin (la versión sale de aquí, no está escrita en esta skill):

!`grep -m1 '"version"' "${CLAUDE_PLUGIN_ROOT}/.claude-plugin/plugin.json"`

Responde en el idioma del usuario, en pocas líneas:

1. Qué versión de Runeforge está cargada, según la línea del manifiesto de arriba. Si esa línea no aparece, di que no se pudo leer la versión.
2. Componentes: siete roles (analista, ba, arquitecto, planificador, qa, desarrollador, tech-lead), seis skills de stack y los comandos /runeforge:feature y /runeforge:historia. Los hooks y los workflows de GitHub llegan en las fichas 2.4 y 2.5.
3. Para ver el plan completo, el usuario puede leer el README del repositorio.

No ejecutes otros comandos ni leas otros archivos para responder.
