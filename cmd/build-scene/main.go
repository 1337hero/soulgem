// Command build-scene turns one interior cell of a plugin into
// scenes/<cell>/<cell>.glb plus a <cell>.json sidecar of lights and navmesh.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"soulgem/internal/project"
	"soulgem/internal/scene"
)

const usage = "usage: build-scene [--tex N] [--check] PLUGIN CELL_EDITOR_ID"

func main() {
	texSize := flag.Int("tex", 512, "maximum texture size in pixels")
	check := flag.Bool("check", false, "only print navmesh support; write nothing")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(flag.Arg(0), flag.Arg(1), *texSize, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(plugin, cell string, texSize int, check bool) error {
	start := time.Now()
	root, err := project.Root()
	if err != nil {
		return err
	}
	result, err := scene.Build(scene.Options{Plugin: plugin, Cell: cell, Root: root, TexSize: texSize})
	if err != nil {
		return err
	}
	r := result.Report
	if check {
		printCheck(r)
		return nil
	}
	glbPath, err := result.WriteFiles(filepath.Join(root, "scenes", result.Sidecar.Cell))
	if err != nil {
		return err
	}
	printReport(r, glbPath)
	if spawn := result.Sidecar.Spawn; spawn != nil {
		fmt.Printf("spawn:            %.3f,%.3f,%.3f yaw %.3f\n",
			spawn.Position[0], spawn.Position[1], spawn.Position[2], spawn.Yaw)
	}
	fmt.Printf("build time:       %s\n", time.Since(start).Round(time.Millisecond))
	return nil
}

func printReport(r scene.Report, glbPath string) {
	fmt.Printf("refs:             %d considered, %d placed\n", r.Refs, r.Placed)
	printCounts("skipped", r.Skipped)
	failures := 0
	for _, n := range r.ParseFailures {
		failures += n
	}
	fmt.Printf("nif failures:     %d\n", failures)
	printCounts("  by error", r.ParseFailures)
	fmt.Printf("unique meshes:    %d\n", r.UniqueMeshes)
	fmt.Printf("primitives:       %d shapes placed -> %d merged\n", r.ShapesPlaced, r.Prims)
	fmt.Printf("geometry:         %d verts, %d tris\n", r.Verts, r.Tris)
	fmt.Printf("vertex colours:   %d placed shapes (COLOR_0)\n", r.ColoredShapes)
	fmt.Printf("non-diffuse:      %d shapes dropped (per unique mesh)\n", len(r.NonDiffuse))
	for _, line := range r.NonDiffuse {
		fmt.Printf("  %s\n", line)
	}
	fmt.Printf("textures:         %d embedded (%d JPEG, %d PNG), %.1f MB\n",
		r.Textures, r.JPEGs, r.PNGs, float64(r.TexBytes)/1e6)
	fmt.Printf("missing textures: %d (grey)\n", len(r.MissingTextures))
	for _, path := range r.MissingTextures[:min(10, len(r.MissingTextures))] {
		fmt.Printf("  %s\n", path)
	}
	fmt.Printf("glb:              %s, %.1f MB\n", glbPath, float64(r.GLBSize)/1e6)
	fmt.Printf("sidecar:          %d lights, %d navmesh tris\n", r.Lights, r.NavTris)
	printCheck(r)
}

func printCheck(r scene.Report) {
	for _, row := range []struct {
		name  string
		check scene.Check
	}{{"clockwise (used)", r.Clockwise}, {"counter-clockwise", r.CounterClockwise}} {
		fmt.Printf("euler %-18s navmesh support %.1f%%, wall crossings %d of %d edges\n",
			row.name, row.check.Support, row.check.Crossings, row.check.Edges)
	}
}

func printCounts(title string, counts map[string]int) {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Printf("%s: %-20s %d\n", title, key, counts[key])
	}
}
