---
name: interrogar-diseno
description: Entrevista de diseño antes de planear o programar algo nuevo o ambiguo; resuelve cada decisión abierta con preguntas de opciones (la recomendada primero) hasta tener un entendimiento compartido. Úsala en modo plan, ante features nuevas, refactors grandes o cuando el usuario dice "ayúdame a pensarlo", "interrógame" o "grill me".
---

# Interrogar el diseño

Antes de diseñar o escribir código, llega a un **entendimiento compartido** con el usuario. La comunidad lo llama *brainstorming* (superpowers) o *grill-me* (Matt Pocock): un plan construido sobre supuestos falla aunque el código sea bueno.

## Cuándo

- Funcionalidad nueva, cambio de comportamiento visible o refactor que toca varias capas.
- El pedido admite dos o más soluciones razonables.
- Aparece un término del negocio que no está definido en el código ni en la documentación.

No la uses para correcciones obvias (un typo o un bug con causa clara) ni cuando el usuario ya dio una especificación completa.

## Proceso

1. **Lee primero y pregunta después.** Revisa el código y los documentos relevantes, como `odd/tasks/` y los ADR. No preguntes lo que el repo ya responde.
2. **Arma el árbol de decisiones.** Lista las decisiones abiertas y ordénalas por impacto. Lo que bloquea otras decisiones va primero.
3. **Pregunta por ramas** con `ask_user_question`:
   - de 1 a 4 preguntas por ronda, cada una con 2 a 4 opciones concretas;
   - la opción recomendada va primero y lleva "(Recomendado)";
   - cada opción explica su consecuencia en una línea;
   - una pregunta nueva se apoya en las respuestas anteriores, sin repetirlas.
4. **Cierra cada rama.** Una decisión queda resuelta cuando hay una respuesta que se puede verificar, como un criterio de aceptación o un caso de ejemplo. Algo como "lo vemos después" queda anotado como riesgo abierto.
5. **Termina** cuando no quedan decisiones que cambien el plan. Resume en 5 a 10 líneas:
   - lo decidido, con su criterio verificable;
   - lo que queda fuera del alcance;
   - los riesgos abiertos.

   Ese resumen es la sección `## Specs` del documento ODD.

## Reglas

- Una ronda de preguntas a la vez. Nunca envíes un cuestionario de 15 preguntas.
- No propongas diseño mientras haya decisiones bloqueantes sin responder.
- Usa el vocabulario del dominio del usuario; si cambia un término, actualiza el resumen.
- Si el usuario dice "decide tú", toma la opción recomendada y anótala como supuesto.
