package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRequestedGoToolchain(t *testing.T) {
	module := filepath.Join(t.TempDir(), "go.mod")
	for _, test := range []struct {
		setting, directives, want string
		pathOnly                  bool
	}{
		{"local", "go 1.26", "go1.23.5", false},
		{"go1.24.1", "go 1.26", "go1.24.1", false},
		{"auto", "go 1.23", "go1.23.5", false},
		{"path", "go 1.24", "go1.24.0", true},
		{"auto", "go 1.24\r\ntoolchain go1.26.10 // installed\r", "go1.26.10", false},
		{"go1.26.10+auto", "go 1.24\ntoolchain go1.25.3", "go1.26.10", false},
		{"go1.24.2+path", "go 1.25.2\ntoolchain go1.24.7", "go1.25.2", true},
		{"local+auto", "go 1.26\ntoolchain default", "go1.23.5", false},
	} {
		if err := os.WriteFile(module, []byte("module test.example\n"+test.directives+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got, pathOnly, err := requestedGo(test.setting, "go1.23.5", module)
		if err != nil || got != test.want || pathOnly != test.pathOnly {
			t.Errorf("%+v: got %q, path-only %t, %v", test, got, pathOnly, err)
		}
	}
	for _, setting := range []string{"go1.24.1+invalid", "go1.24.1-x/other", "go1.24.1-x\\other", "invalid+auto"} {
		if _, _, err := requestedGo(setting, "go1.23.5", module); err == nil {
			t.Errorf("accepted %q", setting)
		}
	}
}

func TestGoToolchainOfflineSelection(t *testing.T) {
	// Exercise the real launcher's persisted setting without touching go env -w.
	root := t.TempDir()
	settings := filepath.Join(root, "goenv")
	if err := os.WriteFile(settings, []byte("GOTOOLCHAIN=go1.99.42\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOENV", settings)
	t.Setenv("GOTOOLCHAIN", "")
	t.Setenv("GOMODCACHE", filepath.Join(root, "empty-cache"))
	t.Setenv("GOPROXY", "off")
	if err := configureGoToolchain(); err == nil || !strings.Contains(err.Error(), "go1.99.42 is unavailable locally") {
		t.Fatalf("missing persisted toolchain: %v", err)
	}
	if _, err := os.Stat(os.Getenv("GOMODCACHE")); !os.IsNotExist(err) {
		t.Fatalf("unexpected download cache creation: %v", err)
	}
	t.Setenv("GOTOOLCHAIN", "local")
	if err := configureGoToolchain(); err != nil {
		t.Fatal(err)
	}
}

func TestGoToolchainCacheAndPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX executable scripts")
	}
	cache := t.TempDir()
	t.Setenv("GOMODCACHE", cache)
	t.Setenv("GOTOOLCHAIN", "go1.99.43")
	t.Setenv("GOOS", "js")
	t.Setenv("GOARCH", "wasm")
	t.Setenv("GOROOT", os.Getenv("GOROOT"))
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	launcher, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	local, err := inspectGo(launcher, false)
	if err != nil {
		t.Fatal(err)
	}
	writeGo := func(path, root, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(goInstallation{GOVERSION: name, GOROOT: root})
		if err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\n[ \"$GOTOOLCHAIN\" = local ] && [ \"$GOPROXY\" = off ] && [ \"$GOSUMDB\" = off ] || exit 1\ncat <<'JSON'\n" + string(data) + "\nJSON\n"
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	name := "go1.99.43"
	root := filepath.Join(cache, "golang.org", "toolchain@v0.0.1-"+name+"."+local.GOHOSTOS+"-"+local.GOHOSTARCH)
	cached := filepath.Join(root, "bin", "go")
	writeGo(cached, root, name)
	if _, err := local.findInstalled(name, true); err == nil {
		t.Fatal("path mode used the module cache")
	}
	if err := configureGoToolchain(); err != nil {
		t.Fatal(err)
	}
	if got, err := exec.LookPath("go"); err != nil || got != cached || os.Getenv("GOTOOLCHAIN") != "local" || os.Getenv("GOROOT") != root {
		t.Fatalf("selected Go = %q, GOROOT = %q, %v", got, os.Getenv("GOROOT"), err)
	}
	alternate := t.TempDir()
	writeGo(filepath.Join(alternate, "bin", "go"), alternate, name)
	writeGo(filepath.Join(bin, name), alternate, name)
	if got, err := local.findInstalled(name, false); err != nil || got != alternate {
		t.Fatalf("PATH precedence: %q, %v", got, err)
	}
	writeGo(filepath.Join(bin, name), alternate, "go1.99.44")
	if _, err := local.findInstalled(name, false); err == nil || !strings.Contains(err.Error(), "expected Go toolchain") {
		t.Fatalf("wrong installed version: %v", err)
	}
}
