// ExtensiÃ³n ligera de DioptraEngine para Gentle Shell / Pi.
// Reglas verificadas contra gentle-shell (extensions/gentle-design.ts & lib/append-system-prompt.ts):
// 1. No inyectar a subagentes trabajadores (GENTLE_PI_AGENTS_CHILD === "1").
// 2. Solo activar cuando Dioptra estÃ© cargado entre las herramientas MCP de Pi.
// 3. Inyectar mediante systemPromptOptions.appendSystemPrompt para que alcance todos los proveedores.

const DIOPTRA_GOAL_CLOSE_RULE = `## Entrega Visual al Cierre (DioptraEngine MCP)
- **Solo al cierre (Paso 7 Close de ODD):** Nunca publiques borradores ni avances durante los pasos 1-6 ni en respuestas menores a 40 lÃ­neas.
- **Entregables extensos (> 40 lÃ­neas, planes, auditorÃ­as, comparativas o especificaciones):** No imprimas el reporte completo en la terminal. PublÃ­calo con \`publish_report\` (\`title\`, \`project\`, \`markdown\`, y opcionalmente \`model\` con tu modelo activo) y responde en terminal Ãºnicamente un resumen de 3 a 5 lÃ­neas + el \`id\` + la \`url\` **+ la lÃ­nea literal \`cost.consoleLine\` que devuelve \`publish_report\`** (nunca metas ese costo en la UI).
- **Idempotencia (cero duplicados):** Si modificas un reporte ya publicado, NO crees copias repetidas; reenvÃ­a el mismo \`id\` o \`idempotency_key\` (o mismo \`title\`+\`project\`) junto con \`change_note\` (1 lÃ­nea explicando quÃ© cambiÃ³) para actualizar ese mismo documento in-place con leyenda de Ãºltima actualizaciÃ³n.
- **Markdown primero (0 JSON):** envÃ­a \`{ title, project, tool: 'Genius Shell', model, markdown }\` (project = nombre de la carpeta raÃ­z del repo). El Markdown de GitHub ya se convierte en bloques ricos: \`##\` â†’ secciones, tablas â†’ tablas ordenables, \`> [!WARNING] TÃ­tulo\` â†’ callout, \`- [ ] tarea @dueÃ±o\` â†’ checklist aprobable, fences \`mermaid\` â†’ diagramas, fence \`kpi\` (\`Etiqueta | valor | unidad | delta | sev\`) â†’ KPIs, fence \`diff\` â†’ diff resaltado, \`<details><summary>\` â†’ secciÃ³n plegada. Sigue la skill \`dioptra-report-writer\` para la estructura.
- **Solo si el Markdown no alcanza** (selecciÃ³n de KPIs a medida, columnas tipadas, simulaciÃ³n en \`free-canvas\`): llama \`get_layout_contract\` (con \`include_canvas_tokens: true\` solo para canvas) y envÃ­a \`blocks_override\` junto con el \`markdown\` completo.
- **Checklists:** Si el humano ya revisÃ³ un reporte con casillas pendientes, consulta \`get_report_state\` antes de ejecutar cambios.`;

interface BeforeAgentStartEvent {
	systemPromptOptions?: {
		appendSystemPrompt?: string;
	} | null;
}

interface ExtensionAPI {
	getAllTools?: () => Array<{ name: string }>;
	on(
		event: "before_agent_start",
		handler: (event: BeforeAgentStartEvent) => undefined,
	): void;
}

function appendSystemPromptOnce(
	options: BeforeAgentStartEvent["systemPromptOptions"],
	text: string,
): void {
	if (!options || !text) return;
	const current = options.appendSystemPrompt ?? "";
	if (current.includes(text)) return;
	options.appendSystemPrompt = current ? `${current}\n\n${text}` : text;
}

export default function dioptraGoalClose(pi: ExtensionAPI): void {
	pi.on("before_agent_start", (event) => {
		if (process.env.GENTLE_PI_AGENTS_CHILD === "1") {
			return undefined;
		}
		const tools = pi.getAllTools?.() ?? [];
		const hasDioptra = tools.some(
			(t) =>
				t.name === "publish_report" ||
				t.name.endsWith("__publish_report") ||
				t.name.startsWith("mcp__dioptra__"),
		);
		if (hasDioptra) {
			appendSystemPromptOnce(event.systemPromptOptions, DIOPTRA_GOAL_CLOSE_RULE);
		}
		return undefined;
	});
}
