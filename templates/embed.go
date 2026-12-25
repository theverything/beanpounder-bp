// Package templates embeds known-good example profiles for `bp new`.
package templates

import (
	"embed"
	"fmt"
	"path"
	"sort"
	"strings"
)

//go:embed *.json
var files embed.FS

// Names returns the sorted template names (filename without .json).
func Names() []string {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(names)
	return names
}

// Get returns the JSON bytes for a template name.
func Get(name string) ([]byte, error) {
	name = path.Base(name)
	name = strings.TrimSuffix(name, ".json") + ".json"
	data, err := files.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("no template %q (have: %s)", name, strings.Join(Names(), ", "))
	}
	return data, nil
}
