package skill

import (
	"fmt"
	"os"
	"path/filepath"
)

// SkillName is the skill directory name created under the skills root.
const SkillName = "brew-profiles"

// StubDescription is the frontmatter description used by both the full skill
// and the stub, so routing stays identical no matter which is installed.
const StubDescription = "Build, validate, and share BeanPounder espresso brew profiles (ESP32-S3 flow-profiling controller for espresso machines). Use when working with BeanPounder profile JSON, the bp tool, brew profiles, or QR profile transfer."

// StubTemplate returns a minimal SKILL.md that tells the agent to run `bp skill`
// for the full instructions. execPath is an absolute-path hint for when bp is
// not on PATH.
func StubTemplate(execPath string) []byte {
	run := "bp skill"
	if execPath != "" {
		run = fmt.Sprintf("bp skill   (or: %s skill, if bp is not on PATH)", execPath)
	}
	return []byte(fmt.Sprintf(`---
name: brew-profiles
description: %s
---

# BeanPounder brew profiles (stub)

This is a thin stub. Get the full instructions by running:

    %s

Follow those instructions: they cover the profile JSON schema, the bp commands
(validate / show / diff / convert / qr / new), the workflow with the user, and
cautions. The output always reflects the currently installed bp, so rebuilding
or reinstalling bp updates what agents receive.
`, StubDescription, run))
}

// InstallStub writes the stub skill to <skillRoot>/brew-profiles/SKILL.md,
// creating the subdirectory if needed, and returns the file path. skillRoot is
// the harness's skills root (e.g. ~/.pi/agent/skills). If an existing SKILL.md
// is a symlink, it is removed first so the stub does not write through to the
// link target.
func InstallStub(skillRoot, execPath string) (string, error) {
	if skillRoot == "" {
		return "", fmt.Errorf("empty skills directory")
	}
	target := filepath.Join(skillRoot, SkillName)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(target, "SKILL.md")
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(path); err != nil {
			return "", fmt.Errorf("remove symlink %s: %w", path, err)
		}
	}
	if err := os.WriteFile(path, StubTemplate(execPath), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
