# Dominio: <nombre del negocio o del área>

Lo escribe el analista a partir de `context.md` y del corpus aprobado de `.rune/fuentes/`, si lo hay. Una persona lo aprueba antes del PRD. Es un documento que se mantiene: en el siguiente requerimiento se actualiza, no se reescribe.

El PRD y las historias citan las reglas por su número (`RN-01`). `rune validate` falla si citan una regla que no está aquí, y `rune dominio check` muestra qué historias cubren cada regla.

## Glosario

Los términos del negocio que un agente sin contexto no conocería, con su significado en este dominio.

- **Término**: qué significa aquí. Si hay sinónimos, cuál se usa.

## Reglas de negocio

Una regla por título, con este formato exacto: `### RN-NN: nombre corto`. Cada regla dice algo que el sistema tiene que cumplir y que se puede comprobar. Lleva siempre una línea `- Fuente:` y, si se puede, un ejemplo concreto. Los números no se reutilizan: si una regla deja de aplicar, se marca como derogada y no se borra.

### RN-01: <nombre corto>

<La regla, en una o dos frases verificables.>

- Fuente: <documento del corpus y sección, o "requerimiento" si la dio la persona>
- Ejemplo: <un caso concreto con valores>

## Preguntas abiertas

Lo que las fuentes no responden o se contradicen. Lo resuelve una persona antes de aprobar.

- P-01: <pregunta>
