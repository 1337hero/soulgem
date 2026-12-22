package glb

import (
	"crypto/md5"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"soulgem/internal/bsa"
	"soulgem/internal/character"
	"soulgem/internal/mathutil"
	"soulgem/internal/pyjson"
)

// Assets resolves the game's texture paths to PNG files on disk.
//
// Game textures live in three places at once — loose files under a mod's
// directory, loose files under the game's Data, and inside BSA archives — and
// the paths inside a NIF are Windows-cased. Everything to do with finding them
// and converting DDS to PNG lives here; nothing downstream touches the disk.
type Assets struct {
	Cache    string
	archives map[string]*bsa.Archive
}

func NewAssets(root string) (*Assets, error) {
	cache := filepath.Join(root, "texcache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, err
	}
	return &Assets{Cache: cache, archives: make(map[string]*bsa.Archive)}, nil
}

// Archive opens a BSA by name, relative to data unless it is absolute.
func (a *Assets) Archive(data, name string) (*bsa.Archive, error) {
	if archive, ok := a.archives[name]; ok {
		return archive, nil
	}
	archive, err := bsa.Open(resolve(data, name))
	if err != nil {
		return nil, err
	}
	a.archives[name] = archive
	return archive, nil
}

// ciFind walks a relative path case-insensitively. Game assets reference each
// other with Windows casing, which does not survive on a case-sensitive
// filesystem.
func ciFind(root, relative string) string {
	path := filepath.Join(root, filepath.FromSlash(relative))
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return path
	}
	current := root
	for _, part := range strings.Split(relative, "/") {
		info, err := os.Stat(current)
		if err != nil || !info.IsDir() {
			return ""
		}
		entries, err := os.ReadDir(current)
		if err != nil {
			return ""
		}
		match := ""
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), part) {
				match = entry.Name()
				break
			}
		}
		if match == "" {
			return ""
		}
		current = filepath.Join(current, match)
	}
	if info, err := os.Stat(current); err == nil && !info.IsDir() {
		return current
	}
	return ""
}

// fromBSA extracts a texture from the first archive that has it, caching the
// extracted file.
func (a *Assets) fromBSA(data, relative string, archives []string) (string, error) {
	for _, name := range archives {
		archive, err := a.Archive(data, name)
		if err != nil {
			return "", err
		}
		if _, ok := archive.Files[strings.ToLower(relative)]; !ok {
			continue
		}
		// Keyed by archive and full path: a scene uses textures that share a
		// file name across folders, and mods ship the same path as vanilla.
		out := filepath.Join(a.Cache, "bsa", filepath.Base(name), filepath.FromSlash(strings.ToLower(relative)))
		if _, err := os.Stat(out); os.IsNotExist(err) {
			extracted, err := archive.Read(relative)
			if err != nil {
				return "", err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(out, extracted, 0o644); err != nil {
				return "", err
			}
		}
		return out, nil
	}
	return "", nil
}

// FindTexture resolves a NIF texture path, honouring the character's remaps and
// searching loose directories before the BSAs.
func (a *Assets) FindTexture(cfg character.Config, gamePath string) (string, error) {
	// The game reads a texture path from its "textures\" onwards, which is
	// what makes paths like "dlc02\build\pc\data\textures\..." resolve.
	key := strings.ToLower(gamePath)
	if i := strings.Index(key, `textures\`); i >= 0 {
		key = key[i+len(`textures\`):]
	}
	relative, ok := cfg.Remap[key]
	if !ok {
		relative = strings.ReplaceAll(key, `\`, "/")
	}
	roots := append(append([]string(nil), cfg.DataRoots...), cfg.Data)
	for _, root := range roots {
		if hit := ciFind(root, "textures/"+relative); hit != "" {
			return hit, nil
		}
	}
	return a.fromBSA(cfg.Data, "textures/"+relative, cfg.TextureBSAs)
}

// tupleKey renders a vector the way Python's repr of a tuple did. It only feeds
// a cache-key hash, but the hash appears in cached filenames.
func tupleKey(values mathutil.Vec3) string {
	out := []byte{'('}
	for i, value := range values {
		if i != 0 {
			out = append(out, ", "...)
		}
		out = pyjson.AppendFloat(out, value)
	}
	return string(append(out, ')'))
}

// ToPNG converts a DDS to a cached PNG. Two conversions are special: the face
// gets its FaceGen tint multiplied in, and the body gets per-channel factors
// that match the head's skin tone.
func (a *Assets) ToPNG(cfg character.Config, ddsPath string, maxSize int) (string, error) {
	if strings.Contains(strings.ToLower(ddsPath), "femalehead") {
		return a.faceToPNG(cfg, ddsPath)
	}
	baked := cfg.BodyMatch != "" && strings.Contains(strings.ToLower(ddsPath), cfg.BodyMatch)
	if baked {
		maxSize = 2048
	}
	key := ddsPath
	if baked {
		key += tupleKey(cfg.BodyFactors)
	}
	key += strconv.Itoa(maxSize)
	out := a.cachePath(ddsPath, key, ".png")
	if upToDate(out, ddsPath) {
		return out, nil
	}
	args := []string{ddsPath, "-resize", fmt.Sprintf("%dx%d>", maxSize, maxSize)}
	if baked {
		for i, channel := range []string{"R", "G", "B"} {
			args = append(args, "-channel", channel, "-evaluate", "multiply",
				fmt.Sprintf("%.4f", cfg.BodyFactors[i]))
		}
		args = append(args, "+channel")
	}
	args = append(args, "-strip", "PNG:"+out)
	if err := magick("texture", args...); err != nil {
		return "", err
	}
	return out, nil
}

// ToJPEG converts a DDS to a cached quality-85 JPEG with alpha dropped, for
// opaque materials where PNG's lossless alpha buys nothing.
func (a *Assets) ToJPEG(ddsPath string, maxSize int) (string, error) {
	out := a.cachePath(ddsPath, ddsPath+strconv.Itoa(maxSize), ".jpg")
	if upToDate(out, ddsPath) {
		return out, nil
	}
	err := magick("texture", ddsPath, "-resize", fmt.Sprintf("%dx%d>", maxSize, maxSize),
		"-alpha", "off", "-quality", "85", "-strip", "JPG:"+out)
	if err != nil {
		return "", err
	}
	return out, nil
}

// ToMaskPNG converts a DDS for an alpha-tested (MASK) material: alpha is
// thresholded at the material's cutoff, which is all MASK ever renders, and
// colour is palettised to 8 bits, about a quarter the size of a full PNG.
func (a *Assets) ToMaskPNG(ddsPath string, maxSize int, cutoff float64) (string, error) {
	threshold := fmt.Sprintf("%.1f%%", cutoff*100)
	out := a.cachePath(ddsPath, ddsPath+strconv.Itoa(maxSize)+"mask"+threshold, ".png")
	if upToDate(out, ddsPath) {
		return out, nil
	}
	err := magick("texture", ddsPath, "-resize", fmt.Sprintf("%dx%d>", maxSize, maxSize),
		"-channel", "A", "-threshold", threshold, "+channel", "-strip", "PNG8:"+out)
	if err != nil {
		return "", err
	}
	return out, nil
}

// cachePath names a converted image: the DDS stem plus a hash of everything
// that shaped the conversion. The extension keeps formats apart.
func (a *Assets) cachePath(ddsPath, key, ext string) string {
	stem := strings.TrimSuffix(filepath.Base(ddsPath), filepath.Ext(ddsPath))
	tag := fmt.Sprintf("%x", md5.Sum([]byte(key)))[:8]
	return filepath.Join(a.Cache, stem+"."+tag+ext)
}

// upToDate reports whether a converted image exists and is no older than the
// textures it came from, so re-baking a DDS in place reaches the next build.
func upToDate(out string, sources ...string) bool {
	converted, err := os.Stat(out)
	if err != nil {
		return false
	}
	for _, source := range sources {
		info, err := os.Stat(source)
		if err != nil || info.ModTime().After(converted.ModTime()) {
			return false
		}
	}
	return true
}

func (a *Assets) faceToPNG(cfg character.Config, ddsPath string) (string, error) {
	faceTint, err := a.FindTexture(cfg, cfg.FaceTint)
	if err != nil {
		return "", err
	}
	out := a.cachePath(cfg.HeadShape, ddsPath+faceTint, ".png")
	if upToDate(out, ddsPath, faceTint) {
		return out, nil
	}
	err = magick("face", ddsPath, "-resize", "2048x2048",
		"(", faceTint, "-alpha", "off", "-resize", "2048x2048", ")",
		"-compose", "multiply", "-composite", "-evaluate", "multiply", "2",
		"-strip", "PNG:"+out)
	if err != nil {
		return "", err
	}
	return out, nil
}

func magick(what string, args ...string) error {
	output, err := exec.Command("magick", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("magick %s: %w: %s", what, err, output)
	}
	return nil
}
