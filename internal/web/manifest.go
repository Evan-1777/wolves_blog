package web

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// AdminManifest holds resolved Vite entry assets under dist-admin/.vite/manifest.json.
type AdminManifest struct {
	EntryJS  string
	EntryCSS []string
}

type viteManifestChunk struct {
	File    string   `json:"file"`
	IsEntry bool     `json:"isEntry"`
	CSS     []string `json:"css"`
}

// LoadAdminManifest parses Vite's manifest.json from dist-admin.
func LoadAdminManifest(adminFS fs.FS) (AdminManifest, error) {
	data, err := fs.ReadFile(adminFS, ".vite/manifest.json")
	if err != nil {
		return AdminManifest{}, fmt.Errorf("read admin manifest: %w", err)
	}
	var raw map[string]viteManifestChunk
	if err := json.Unmarshal(data, &raw); err != nil {
		return AdminManifest{}, fmt.Errorf("parse admin manifest: %w", err)
	}
	for _, chunk := range raw {
		if chunk.IsEntry {
			return AdminManifest{
				EntryJS:  strings.TrimPrefix(chunk.File, "./"),
				EntryCSS: chunk.CSS,
			}, nil
		}
	}
	return AdminManifest{}, fmt.Errorf("admin manifest has no entry chunk")
}
