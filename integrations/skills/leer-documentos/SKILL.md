---
name: leer-documentos
description: Leer PDF, Word (.docx), PowerPoint (.pptx) y Excel (.xlsx) como Markdown con MarkItDown de Microsoft. Úsala cuando el usuario pida leer, resumir, analizar o extraer información de uno de esos archivos.
---

# Leer documentos con MarkItDown

MarkItDown (Microsoft, MIT) convierte PDF, Word, PowerPoint y Excel a Markdown conservando títulos, listas y tablas.

## Cómo
- **Documento corto (pocas páginas):** usa la herramienta MCP `markitdown` → `convert_to_markdown` con una URI `file:///` absoluta. Codifica los espacios como `%20`, por ejemplo `file:///C:/Users/<tu-usuario>/Desktop/Mi%20archivo.pdf`.
- **Documento largo:** no lo cargues entero en el contexto. Conviértelo a un archivo y léelo por partes:
  ```powershell
  & "$env:USERPROFILE\.markitdown-venv\Scripts\markitdown.exe" "C:\ruta\archivo.pdf" -o "C:\ruta\archivo.md"
  ```
  Después busca los títulos (`^#`) y lee solo las secciones que necesitas.

## Reglas
- Solo archivos que el usuario pidió. Nada de credenciales, configuración ni datos internos de herramientas: el servidor lee cualquier archivo del usuario.
- Cita la sección o página de donde sale cada dato. Si la conversión perdió algo (imágenes, diagramas o tablas escaneadas), dilo.
