package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"dioptra/internal/contract"
	"dioptra/internal/export"
	"dioptra/internal/publishers"
	"dioptra/internal/store"
)

// runPublishers administra los transportes declarativos opcionales (publishers.json).
//
//	dioptra publishers list
//	dioptra publishers init [--force]
//	dioptra publishers test <id>
func runPublishers(args []string) error {
	fs := flag.NewFlagSet("publishers", flag.ContinueOnError)
	dir := fs.String("dir", store.DefaultReportsDir(), "Directorio raíz de reportes Markdown (publishers.json vive en su directorio padre)")
	force := fs.Bool("force", false, "Sobrescribir publishers.json existente en init")

	var pos []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if len(pos) == 0 {
		pos = []string{"list"}
	}

	reports := expandHomePath(*dir)
	mgr := publishers.NewManager(reports)

	switch pos[0] {
	case "list":
		list, err := mgr.Destinations()
		if err != nil {
			return err
		}
		fmt.Println("Configuración:", mgr.Path())
		if len(list) == 0 {
			fmt.Println("Sin destinos declarados. Ejecuta: dioptra publishers init")
			return nil
		}
		for _, d := range list {
			state := "activo"
			if !d.IsEnabled() {
				state = "deshabilitado"
			}
			fmt.Printf("  %-18s  %-8s  %-6s  [%s]  %s\n", d.ID, d.Kind, d.DefaultFormat, state, d.Label)
		}
		return nil

	case "init":
		target := mgr.Path()
		if _, err := os.Stat(target); err == nil && !*force {
			return fmt.Errorf("%s ya existe (usa --force para reemplazarlo)", target)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, publishers.StarterTemplateJSON(), 0o600); err != nil {
			return fmt.Errorf("escribiendo %s: %w", target, err)
		}
		fmt.Printf("Plantilla creada en: %s\n", target)
		fmt.Println("Edita el archivo y cambia \"enabled\": true en los destinos que quieras activar.")
		return nil

	case "test":
		if len(pos) < 2 {
			return errors.New("uso: dioptra publishers test <id>")
		}
		destID := pos[1]
		dest, ok, err := mgr.Lookup(destID, true)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("destino %q no encontrado en %s", destID, mgr.Path())
		}

		ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
		defer cancel()

		testEnv := &contract.Envelope{
			V: 1,
			Report: contract.Report{
				ID:      "r_pub_probe",
				Project: "dioptra",
				Title:   "Prueba de Conectividad — Dioptra Share Hub",
				TS:      time.Now().Format(time.RFC3339),
				Blocks: []map[string]any{
					{
						"t":     "callout",
						"sev":   "success",
						"title": "Conector verificado",
						"body":  "Este artefacto confirma que el destino `" + dest.ID + "` funciona correctamente.",
					},
				},
			},
		}

		format := dest.DefaultFormat
		var data []byte
		contentType := "application/octet-stream"
		switch format {
		case "html":
			data, err = export.ExportReportStandaloneHTML(ctx, testEnv, nil)
			contentType = "text/html; charset=utf-8"
		case "md":
			data = []byte(export.SynthesizeMarkdown(testEnv))
			contentType = "text/markdown; charset=utf-8"
		default:
			format = "pptx"
			data, err = export.ExportReportPPTX(ctx, testEnv, export.ReportPPTXOptions{})
			contentType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		}
		if err != nil {
			return err
		}

		res, err := mgr.Send(ctx, dest.ID, publishers.Artifact{
			TargetType:  "report",
			ID:          "r_pub_probe",
			Project:     "dioptra",
			Slug:        "dioptra-test",
			Title:       testEnv.Report.Title,
			Format:      format,
			Filename:    "dioptra-test." + format,
			ContentType: contentType,
			Data:        data,
		}, true)
		if err != nil {
			return err
		}
		fmt.Printf("OK [%s · %s]", res.DestID, res.Kind)
		if res.SavedPath != "" {
			fmt.Printf(" → archivo: %s", res.SavedPath)
		}
		if res.URL != "" {
			fmt.Printf(" → url: %s", res.URL)
		}
		fmt.Println()
		return nil

	default:
		return fmt.Errorf("subcomando publishers desconocido: %q (usa list|init|test <id>)", pos[0])
	}
}
