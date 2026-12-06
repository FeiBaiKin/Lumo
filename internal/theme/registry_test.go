package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func writeMinimalTheme(t *testing.T, root, name string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "templates"), 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := "name: " + name + "\nlabel: " + name + "\nversion: 1.0.0\n"
	if err := os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte(manifest), 0o640); err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range RequiredTemplates() {
		if err := os.WriteFile(filepath.Join(dir, "templates", tmpl), []byte("<p>"+name+":"+tmpl+"</p>"), 0o640); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExternalThemesSwitchAndDeleteInk(t *testing.T) {
	root := t.TempDir()
	writeMinimalTheme(t, root, "ink")
	writeMinimalTheme(t, root, "plain")

	reg := NewRegistry(&RegistryOptions{Root: root})
	if err := reg.LoadInstalled(); err != nil {
		t.Fatalf("加载外部主题失败: %v", err)
	}
	if got := reg.EnsureActive(); got != "ink" {
		t.Fatalf("默认应优先激活 ink，实际 %q", got)
	}
	if err := reg.Activate("plain"); err != nil {
		t.Fatalf("切换到 plain 失败: %v", err)
	}
	if err := Remove(root, "ink"); err != nil {
		t.Fatalf("删除磁盘上的 ink 失败: %v", err)
	}
	reg.Unload("ink")
	if _, ok := reg.Get("ink"); ok {
		t.Fatal("卸载后 ink 不应仍在注册表中")
	}
	if reg.ActiveName() != "plain" {
		t.Fatalf("当前启用主题应仍为 plain，实际 %q", reg.ActiveName())
	}
}
