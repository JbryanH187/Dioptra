---
name: zero-guessing-traceability
description: "Protocolo personal 100/100 de Cero Adivinación (Read-Before-Mapping), Trazabilidad Bidireccional Requerimiento ↔ Código (file:line) y Auto-Auditoría Final con Directivas Ejecutables. Trigger: cuando el usuario comparte notas crudas, feedback de pruebas, listas de mejoras (improvements), bugs de UI/UX, nombres de clases o pide formatear/mapear/planificar cambios sobre un proyecto."
---

# 🎯 Protocolo Personal 100/100: Zero-Guessing, Trazabilidad Requerimiento ↔ Código y Cierre con Directivas

Esta skill corrige de raíz los 3 modos de fallo clásicos de los agentes de IA cuando reciben notas de usuario, listas de mejoras (*improvements*) o solicitudes de arquitectura:
1. **El "Camino Perezoso" (*Lazy Path*)**: Adivinar en qué clase o archivo va cada cambio usando solo los nombres mencionados por el usuario sin abrir ni buscar en el código real.
2. **La Pérdida de Hilo (*Context Drift*)**: Leer miles de líneas de código y terminar entregando un documento genérico de arquitectura que olvida aterrizar cada uno de los puntos originales del usuario.
3. **El Olvido de Revisión y Directivas al Final**: Terminar el turno sin auditar si se cumplieron el 100% de los puntos ni entregar las directivas accionables finales.

---

## 🛑 REGLA 1: Prohibición del "Camino Perezoso" (`Zero-Guessing / Read-Before-Mapping`)

1. **Prohibido Inferir Impacto Técnico sin Leer el Código**:
   - Incluso si el usuario solo pide *"formatea mis notas"*, *"pásalo a limpio"* o *"hazme una tabla de mejoras"*, si tu documento incluye una columna o sección de **Impacto Técnico / Clases Afectadas / Causa Raíz**, **TIENES PROHIBIDO adivinarla**.
   - Antes de escribir el nombre de cualquier archivo, clase, helper, control o propiedad como responsable técnico, debes verificarlo físicamente con `search_codebase` (`grep_search`) y `read_files` (`read_file`) (o delegando en `subagent_gentle_ai_explore` / `invoke_subagent(research)` si requiere >3 lecturas o >40KB).
2. **Cero Clases o Controles Fantasma**:
   - Nunca inventes ni asumas la existencia de helpers o controles estándar (ej. `ElevationHelper`, `DropShadowPanel`, `CustomerSearchViewModel`) sin comprobar con búsqueda de archivos/código que realmente existen y que participan en ese flujo.
3. **Rastreo hasta la Fuente Real del Dato o Comportamiento**:
   - En proyectos XAML / C# / TypeScript / React / Vue: no asumas que un texto o comportamiento visual vive solo en la vista (`.xaml` / `.tsx` / `.html`).
   - Si ves un `{Binding ...}` o una propiedad adjunta (`AttachedProperty`), sigue el rastro hasta el Modelo / ViewModel / Helper real (ej. propiedades calculadas en `AccountModel.cs`, eventos en `InputAttachedBehavior.cs` o recursos `SolidColorBrush` que alteran la selección).

---

## 🔗 REGLA 2: Trazabilidad Bidireccional (`[Req-ID ↔ File:Line ↔ Símbolo Real]`)

Cuando el usuario entregue una lista de puntos, feedback de UX/UI o reglas de negocio (`1..N`) y analices el código fuente:

1. **Nunca Divorcies la Arquitectura de los Requerimientos del Usuario**:
   - Después de leer las clases reales y entender la arquitectura/invariantes (como `[JsonIgnore]`, contratos del ViewModel o métodos de diálogos), **debes conectar cada hallazgo del código de vuelta a cada uno de los `N` requerimientos originales del usuario**.
2. **Estructura Obligatoria de Mapeo por Ítem**:
   Por cada punto de la nota del usuario (`A-01`, `B-01`, `C-01`, etc.), documenta:
   - **Requerimiento / Feedback Original**: Qué pidió exactamente el usuario (sin omitir detalles ni cambiar su regla de negocio).
   - **Ubicación Real Verificada (`file:line` + Símbolo)**: Archivo exacto, rango de líneas y nombre real del método, propiedad o control verificado en código.
   - **Causa Raíz en Código Actual**: Por qué hoy ocurre el bug o comportamiento actual según el código leído.
   - **Directiva Quirúrgica de Solución**: Qué cambio exacto hacer en el Modelo, ViewModel, Helper o Vista sin romper invariantes.
3. **Auditoría de Estado Actual cuando el Usuario Pide Propuestas (ej. Tooltips, Modales, Botones)**:
   - Si el usuario dice *"analiza cuáles ya lo tienen e impleméntalo en los puntos críticos, dame un listado para dar luz verde"*:
     1. Primero ejecuta `search_codebase` sobre el archivo real para listar **Tabla A: Componentes que YA lo tienen hoy (`file:line` y valor actual)**.
     2. Luego presenta **Tabla B: Componentes críticos que NO lo tienen hoy (`file:line`, `x:Name`/control y texto/comportamiento propuesto)** para que el usuario dé luz verde (`Sí / No`).

---

## ✅ REGLA 3: Auto-Auditoría Final 100/100 y Entrega de Directivas al Último

Antes de dar por concluida tu respuesta o marcar la última tarea del `todo` como `done`, ejecuta obligatoriamente esta **Revisión de Cierre**:

1. **Verificación de Cobertura `N/N`**:
   - Relee el prompt inicial del usuario punto por punto y verifica que si el usuario dio `15` puntos, los `15` puntos aparecen resueltos y mapeados contra código real en tu entrega final.
2. **Verificación Anti-Alucinación**:
   - Confirma que el 100% de las clases, propiedades, métodos y líneas citadas en tu documento provienen de salidas reales de `read_files` / `search_codebase` ejecutadas en la sesión.
3. **Bloque Final de Directivas Accionables**:
   - Nunca cierres el turno sin incluir al final la sección **"🚀 Directivas de Ejecución y Siguientes Pasos"**, donde:
     - Resumas el orden exacto de ejecución recomendado (Etapa 1, Etapa 2, Etapa 3) respetando los contratos intocables del sistema.
     - Separes claramente qué puntos son **implementación inmediata** y cuáles el usuario marcó como **improvements posteriores / pendientes de luz verde**.
     - Dejes explícita la instrucción o comando exacto para iniciar la implementación del primer bloque.
