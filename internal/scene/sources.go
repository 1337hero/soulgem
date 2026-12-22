// Package scene turns one interior cell of a plugin into a static glTF scene
// plus a sidecar of lights and navmesh, in the same frame as the characters.
package scene

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"soulgem/internal/bsa"
	"soulgem/internal/character"
	"soulgem/internal/esp"
)

// LoadWorld loads a plugin's masters from the game Data dir, then the plugin.
func LoadWorld(pluginPath string) (*esp.World, error) {
	masters, err := esp.Masters(pluginPath)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, master := range masters {
		paths = append(paths, filepath.Join(character.Data, master))
	}
	return esp.Load(append(paths, pluginPath)...)
}

// Source is one place a model can come from: an archive or a loose directory.
type Source struct {
	Name    string
	archive *bsa.Archive
	dir     string
}

func (s Source) Has(path string) bool {
	if s.archive != nil {
		return s.archive.Has(path)
	}
	_, err := os.Stat(filepath.Join(s.dir, path))
	return err == nil
}

func (s Source) Read(path string) ([]byte, error) {
	if s.archive != nil {
		return s.archive.Read(path)
	}
	return os.ReadFile(filepath.Join(s.dir, path))
}

// Sources are searched in order: the mod's archives, its loose files, then
// vanilla archives.
type Sources []Source

// MeshSources lists where a plugin's models can be found.
func MeshSources(pluginPath string) (Sources, error) {
	dir := filepath.Dir(pluginPath)
	modArchives, err := archiveSources(filepath.Join(dir, "*.bsa"))
	if err != nil {
		return nil, err
	}
	// ponytail: vanilla means the SE base archives, which already carry the
	// DLC meshes; DLC-named BSAs are not consulted.
	vanilla, err := archiveSources(filepath.Join(character.Data, "Skyrim - Meshes*.bsa"))
	if err != nil {
		return nil, err
	}
	loose := Source{Name: "loose " + dir, dir: dir}
	return append(append(modArchives, loose), vanilla...), nil
}

func archiveSources(pattern string) (Sources, error) {
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var out Sources
	for _, path := range paths {
		archive, err := bsa.Open(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, Source{Name: filepath.Base(path), archive: archive})
	}
	return out, nil
}

// ErrMissing is returned by Read for a model no source has.
var ErrMissing = errors.New("model not found in any source")

func meshPath(model string) string {
	return "meshes/" + strings.ReplaceAll(model, `\`, "/")
}

// Locate names the source a model resolves to, or "MISSING".
func (s Sources) Locate(model string) string {
	path := meshPath(model)
	for _, source := range s {
		if source.Has(path) {
			return source.Name
		}
	}
	return "MISSING"
}

// Read returns a model's bytes from the first source that has it.
func (s Sources) Read(model string) ([]byte, error) {
	path := meshPath(model)
	for _, source := range s {
		if source.Has(path) {
			return source.Read(path)
		}
	}
	return nil, fmt.Errorf("%s: %w", model, ErrMissing)
}
