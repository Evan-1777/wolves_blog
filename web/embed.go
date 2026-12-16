package webassets

import "embed"

//go:embed all:dist-public all:dist-admin
var Assets embed.FS
