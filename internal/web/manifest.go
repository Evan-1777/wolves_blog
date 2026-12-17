package web

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// ViteManifest holds resolved Vite entry assets under .vite/manifest.json.
type ViteManifest struct {
	EntryJS  string
	EntryCSS []string
}

// AdminManifest aliases ViteManifest for existing callers.
type AdminManifest = ViteManifest

type viteManifestChunk struct {
	File    string   `json:"file"`
	IsEntry bool     `json:"isEntry"`
	CSS     []string `json:"css"`
}

// LoadViteManifest parses Vite's .vite/manifest.json from a built dist filesystem.
func LoadViteManifest(assetFS fs.FS) (ViteManifest, error) {
	data, err := fs.ReadFile(assetFS, ".vite/manifest.json")
	if err != nil {
		return ViteManifest{}, fmt.Errorf("read vite manifest: %w", err)
	}
	var raw map[string]viteManifestChunk
	if err := json.Unmarshal(data, &raw); err != nil {
		return ViteManifest{}, fmt.Errorf("parse vite manifest: %w", err)
	}
	var entry viteManifestChunk
	var hasEntry bool
	for _, chunk := range raw {
		if chunk.IsEntry {
			entry = chunk
			hasEntry = true
			break
		}
	}
	if !hasEntry {
		return ViteManifest{}, fmt.Errorf("vite manifest has no entry chunk")
	}
	css := make([]string, 0, len(entry.CSS)+1)
	seen := make(map[string]struct{}, len(entry.CSS)+1)
	for _, item := range entry.CSS {
		clean := strings.TrimPrefix(item, "./")
		if clean == "" {
			continue
		}
		if _, exists := seen[clean]; !exists {
			seen[clean] = struct{}{}
			css = append(css, clean)
		}
	}
	// With cssCodeSplit: false, Vite emits CSS under "style.css" rather than on the entry chunk.
	if styleChunk, ok := raw["style.css"]; ok {
		clean := strings.TrimPrefix(styleChunk.File, "./")
		if clean != "" {
			if _, exists := seen[clean]; !exists {
				css = append(css, clean)
			}
		}
	}
	return ViteManifest{
		EntryJS:  strings.TrimPrefix(entry.File, "./"),
		EntryCSS: css,
	}, nil
}

// LoadAdminManifest parses Vite's manifest.json from dist-admin.
func LoadAdminManifest(adminFS fs.FS) (AdminManifest, error) {
	return LoadViteManifest(adminFS)
}
