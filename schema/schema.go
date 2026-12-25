// Package schema embeds the BeanPounder brew profile JSON schema.
// This is the canonical copy; docs/SCHEMA.md documents the format.
package schema

import _ "embed"

//go:embed brew-profile.schema.json
var Bytes []byte
