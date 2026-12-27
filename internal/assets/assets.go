// Package assets embeds the default templates and static files into the binary.
package assets

import "embed"

//go:embed templates static styles
var FS embed.FS
