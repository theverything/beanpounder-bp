package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStubTemplate(t *testing.T) {
	s := string(StubTemplate("/usr/local/bin/bp"))
	for _, marker := range []string{
		"name: brew-profiles",
		StubDescription,
		"bp skill",
		"/usr/local/bin/bp skill",
	} {
		if !strings.Contains(s, marker) {
			t.Errorf("stub missing %q", marker)
		}
	}
}

func TestInstallStubCreatesFile(t *testing.T) {
	root := t.TempDir() // skills root
	path, err := InstallStub(root, "/bin/bp")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, SkillName, "SKILL.md")
	if path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
	// the subdirectory must have been created
	fi, err := os.Lstat(filepath.Join(root, SkillName))
	if err != nil {
		t.Fatal(err)
	}
	if !fi.IsDir() {
		t.Error("skill subdirectory was not created")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "bp skill") {
		t.Error("installed stub does not mention bp skill")
	}
	fi, err = os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		t.Error("installed file should be a regular file")
	}
}

func TestInstallStubReplacesSymlinkWithoutWritingThrough(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, SkillName)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "canonical.md")
	if err := os.WriteFile(target, []byte("original content"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(targetDir, "SKILL.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	path, err := InstallStub(root, "/bin/bp")
	if err != nil {
		t.Fatal(err)
	}
	if path != link {
		t.Errorf("unexpected path %s", path)
	}

	// The symlink target must be untouched.
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original content" {
		t.Error("symlink target was overwritten — install wrote through the link")
	}

	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		t.Error("SKILL.md should no longer be a symlink")
	}
	stub, err := os.ReadFile(link)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stub), "bp skill") {
		t.Error("installed file is not the stub")
	}
}

func TestInstallStubEmptyDir(t *testing.T) {
	if _, err := InstallStub("", "/bin/bp"); err == nil {
		t.Error("expected error for empty dir")
	}
}
