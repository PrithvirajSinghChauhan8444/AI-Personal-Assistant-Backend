// Package config holds embedded static help text for the TUI adapter.
package config

import _ "embed"

//go:embed help.md
var HelpMarkdown string
