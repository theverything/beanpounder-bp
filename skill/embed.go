// Package skill embeds the agent instructions (SKILL.md) so `bp skill` can
// print them for any harness. This file is the canonical copy; harnesses can
// install a thin stub via `bp skill --install` that points agents here.
package skill

import _ "embed"

//go:embed SKILL.md
var Content []byte
