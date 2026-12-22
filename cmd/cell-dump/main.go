// Command cell-dump prints every object placed in one interior cell of a
// plugin, with the mesh each one draws and where that mesh can be found.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"

	"soulgem/internal/esp"
	"soulgem/internal/scene"
)

const usage = "usage: cell-dump PLUGIN CELL_EDITOR_ID | cell-dump --cells PLUGIN"

func main() {
	listCells := flag.Bool("cells", false, "list the CELL editor IDs the plugin defines or overrides")
	flag.Parse()
	args := flag.Args()
	var err error
	switch {
	case *listCells && len(args) == 1:
		err = printCells(args[0])
	case !*listCells && len(args) == 2:
		err = dumpCell(args[0], args[1])
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func printCells(pluginPath string) error {
	world, err := esp.Load(pluginPath)
	if err != nil {
		return err
	}
	for _, id := range world.CellEditorIDs() {
		fmt.Println(id)
	}
	return nil
}

// placement is one reference with its base resolved; base is nil when no
// loaded plugin defines it.
type placement struct {
	ref  esp.Ref
	base *esp.Base
}

func (p placement) sig() string {
	if p.base == nil {
		return "?"
	}
	return p.base.Sig
}

func (p placement) model() string {
	if p.base == nil {
		return ""
	}
	return p.base.Model
}

func dumpCell(pluginPath, cellID string) error {
	world, err := scene.LoadWorld(pluginPath)
	if err != nil {
		return err
	}
	cell, err := world.Cell(cellID)
	if err != nil {
		return err
	}
	placements, err := resolve(world, cell.Refs)
	if err != nil {
		return err
	}
	sources, err := scene.MeshSources(pluginPath)
	if err != nil {
		return err
	}
	fmt.Printf("cell %s %q (%s)\n\n", cell.EditorID, cell.Name, cell.FormID)
	printTable(placements)
	printSummary(placements, cell.Navmeshes, sources)
	return nil
}

func resolve(world *esp.World, refs []esp.Ref) ([]placement, error) {
	out := make([]placement, len(refs))
	for i, ref := range refs {
		base, err := world.Base(ref.Base)
		if err != nil && !errors.Is(err, esp.ErrNotFound) {
			return nil, err
		}
		out[i] = placement{ref, base}
	}
	return out, nil
}

func printTable(placements []placement) {
	fmt.Printf("%-20s %-4s %-5s %-36s %-60s %-28s %-22s %-5s %s\n",
		"formID", "ref", "base", "base EDID", "model", "position", "rotation", "scale", "disabled")
	for _, p := range placements {
		editorID := ""
		if p.base != nil {
			editorID = p.base.EditorID
		}
		disabled := ""
		if p.ref.Disabled {
			disabled = "disabled"
		}
		fmt.Printf("%-20s %-4s %-5s %-36s %-60s %-28s %-22s %-5.2f %s\n",
			p.ref.FormID, p.ref.Sig, p.sig(), editorID, p.model(),
			fmt.Sprintf("%.1f,%.1f,%.1f", p.ref.Position[0], p.ref.Position[1], p.ref.Position[2]),
			fmt.Sprintf("%.3f,%.3f,%.3f", p.ref.Rotation[0], p.ref.Rotation[1], p.ref.Rotation[2]),
			p.ref.Scale, disabled)
	}
}

func printSummary(placements []placement, navmeshes []esp.Navmesh, sources scene.Sources) {
	bySig, noModel := map[string]int{}, map[string]int{}
	models := map[string]bool{}
	disabled := 0
	for _, p := range placements {
		bySig[p.sig()]++
		if p.model() == "" {
			noModel[p.sig()]++
		} else {
			models[p.model()] = true
		}
		if p.ref.Disabled {
			disabled++
		}
	}
	fmt.Printf("\nrefs: %d (%d initially disabled)\n", len(placements), disabled)
	printCounts("refs by base sig", bySig)
	printCounts("refs whose base has no model, by base sig", noModel)
	triangles := 0
	for _, nav := range navmeshes {
		triangles += len(nav.Tris)
	}
	fmt.Printf("\nnavmeshes: %d, triangles: %d\n", len(navmeshes), triangles)
	printModelSources(models, sources)
}

func printCounts(title string, counts map[string]int) {
	fmt.Printf("\n%s:\n", title)
	for _, key := range sortedKeys(counts) {
		fmt.Printf("  %-5s %d\n", key, counts[key])
	}
}

func printModelSources(models map[string]bool, sources scene.Sources) {
	found := map[string]int{}
	var lines []string
	for model := range models {
		where := sources.Locate(model)
		found[where]++
		lines = append(lines, fmt.Sprintf("  %-32s %s", where, model))
	}
	sort.Strings(lines)
	fmt.Printf("\nunique models: %d\n", len(models))
	printCounts("models by source", found)
	fmt.Println("\nmodel sources:")
	for _, line := range lines {
		fmt.Println(line)
	}
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
