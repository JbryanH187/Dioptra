---
name: auditor-reglas-negocio
description: Lee historias de usuario y audita el código fuente del workspace para verificar si cada regla de negocio y criterio de aceptación está implementado, parcial o faltante. Úsalo para hacer análisis de brechas (gap analysis) contra el sistema actual.
---

# Auditor de Reglas de Negocio

## Cuándo usar esta skill
- Cuando el usuario proporcione historias de usuario, épicas o criterios de aceptación y pida verificar si el sistema actual ya los soporta.
- Cuando se necesite detectar reglas de negocio faltantes o discrepancias entre la documentación y el código real.

## Instrucciones de ejecución
1. **Extracción de Reglas:** Lee la historia de usuario proporcionada y desglósala en una lista numerada de reglas de negocio atómicas (validaciones de entrada, cálculos, cambios de estado, permisos y casos borde).
2. **Búsqueda en el Código:** Usa las herramientas de búsqueda de archivos y texto del workspace para localizar los controladores, servicios, modelos, validadores y pruebas relacionados con la funcionalidad.
3. **Evaluación con Evidencia:** Contrasta cada regla contra el código real y clasifícala estrictamente en uno de estos tres estados:
   - ✅ **Implementada:** La lógica existe y cumple al 100 %. Cita el archivo y las líneas exactas (`ruta/archivo.ext:L10-L25`).
   - ⚠️ **Parcial:** La lógica existe pero omite alguna condición, validación o caso borde pedido en la historia. Indica qué falta y dónde está el código actual.
   - ❌ **No implementada:** No existe código que respalde esta regla.
4. **Entrega del Reporte:** Presenta primero una tabla resumen con el ID de la regla, descripción corta, estado y archivo de evidencia. Después, añade una sección de **Hallazgos y Riesgos** con discrepancias técnicas detectadas.

## Restricciones
- **Solo lectura:** No modifiques, crees ni elimines archivos de código fuente durante la auditoría.
- **Cero suposiciones:** Si no encuentras evidencia explícita en el código de una regla, márcala como `No implementada` o `Requiere revisión manual`.
