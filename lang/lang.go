// Package lang embeds the server-side translations: en, nl, fy, de, fr.
package lang

import "embed"

// FS holds <code>.json for every language.
//
//go:embed *.json
var FS embed.FS
