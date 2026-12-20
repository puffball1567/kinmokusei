package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/project"
)

// Pin Go once, before starting any compiler or LSP goroutines. Subsequent Go
// commands run in different module directories, always with GOTOOLCHAIN=local.
// Only the keika process and its children see these environment changes.
func configureGoToolchain() error {
	launcher, err := exec.LookPath("go")
	if err != nil {
		// Commands that don't actually use Go can still run without it.
		return nil
	}
	setting := os.Getenv("GOTOOLCHAIN")
	if setting == "" {
		// This exact query is handled by the launcher without switching Go.
		query := exec.Command(launcher, "env", "GOTOOLCHAIN")
		data, err := query.Output()
		if err != nil {
			return fmt.Errorf("cannot read go env GOTOOLCHAIN: %w", err)
		}
		setting = strings.TrimSpace(string(data))
	}
	if setting != "" && setting != "local" {
		local, err := inspectGo(launcher, false)
		if err != nil {
			return err
		}
		name, pathOnly, err := requestedGo(setting, local.GOVERSION, local.GOMOD)
		if err != nil {
			return err
		}
		if name != local.GOVERSION {
			root, err := local.findInstalled(name, pathOnly)
			if err != nil {
				return err
			}
			if err := os.Setenv("GOROOT", root); err != nil {
				return err
			}
			if err := os.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
				return err
			}
		}
	}
	return os.Setenv("GOTOOLCHAIN", "local")
}

type goInstallation struct {
	GOVERSION, GOROOT, GOHOSTOS, GOHOSTARCH, GOMODCACHE, GOMOD string
}

func inspectGo(command string, switched bool) (goInstallation, error) {
	var info goInstallation
	query := exec.Command(command, "env", "-json", "GOVERSION", "GOROOT", "GOHOSTOS", "GOHOSTARCH", "GOMODCACHE", "GOMOD")
	query.Env = project.OfflineEnvironment(os.Environ())
	if switched {
		// An inherited GOROOT belongs to the original launcher.
		query.Env = append(query.Env, "GOROOT=")
	}
	data, err := query.Output()
	if err != nil {
		return info, fmt.Errorf("cannot inspect Go toolchain %q: %w", command, err)
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("invalid go env from %q: %w", command, err)
	}
	return info, nil
}

// Auto and path modes consult the launch module once. Never let a temporary
// generated go.mod or a dependency's toolchain directive change the selection.
func requestedGo(setting, local, module string) (string, bool, error) {
	name, mode, suffix := strings.Cut(setting, "+")
	if !suffix && (name == "auto" || name == "path") {
		name, mode = "local", name
	}
	if suffix && mode != "auto" && mode != "path" {
		return "", false, fmt.Errorf("invalid GOTOOLCHAIN %q", setting)
	}
	if name != "local" && !validToolchainName(name) {
		return "", false, fmt.Errorf("invalid GOTOOLCHAIN %q", setting)
	}
	if name == "local" {
		name = local
	}
	if mode != "" && module != "" && module != os.DevNull {
		data, err := os.ReadFile(module)
		if err != nil {
			return "", false, err
		}
		// Read only the two selection directives. A newer module may have
		// syntax unknown to the compiler's version of x/mod.
		if tool := toolchainDirective.FindSubmatch(data); tool != nil {
			if string(tool[1]) == "default" {
				return name, mode == "path", nil
			}
			if version.Compare(string(tool[1]), name) > 0 {
				name = string(tool[1])
			}
		}
		if minimum := goDirective.FindSubmatch(data); minimum != nil && version.Compare("go"+string(minimum[1]), name) > 0 {
			name = "go" + string(minimum[1])
			if version.Lang(name) == name && version.Compare(name, "go1.21") >= 0 {
				name += ".0"
			}
		}
	}
	return name, mode == "path", nil
}

var (
	goToolchainName    = regexp.MustCompile(`^go[0-9][a-zA-Z0-9._-]*$`)
	toolchainDirective = regexp.MustCompile(`(?m)^[ \t]*toolchain[ \t]+([^\s/]+)[ \t]*(?://.*)?\r?$`)
	goDirective        = regexp.MustCompile(`(?m)^[ \t]*go[ \t]+([^\s/]+)[ \t]*(?://.*)?\r?$`)
)

func validToolchainName(name string) bool {
	return goToolchainName.MatchString(name) && version.IsValid(name)
}

func (local goInstallation) findInstalled(name string, pathOnly bool) (string, error) {
	if !validToolchainName(name) {
		return "", fmt.Errorf("invalid Go toolchain name %q", name)
	}
	command, err := exec.LookPath(name)
	if errors.Is(err, exec.ErrNotFound) && !pathOnly && filepath.IsAbs(local.GOMODCACHE) {
		// Toolchain modules are distributions for the host, even when
		// compiling for js/wasm. Only use an already unpacked installation.
		dir := "toolchain@v0.0.1-" + name + "." + local.GOHOSTOS + "-" + local.GOHOSTARCH
		command, err = exec.LookPath(filepath.Join(local.GOMODCACHE, "golang.org", dir, "bin", "go"))
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("Go toolchain %s is unavailable locally; install it on PATH or select an installed GOTOOLCHAIN (keika does not download Go)", name)
	}
	if err != nil {
		return "", fmt.Errorf("cannot locate Go toolchain %s: %w", name, err)
	}
	info, err := inspectGo(command, true)
	if err != nil {
		return "", err
	}
	if info.GOVERSION != name || !filepath.IsAbs(info.GOROOT) || strings.ContainsRune(info.GOROOT, os.PathListSeparator) {
		return "", fmt.Errorf("expected Go toolchain %s, found %q at %q", name, info.GOVERSION, info.GOROOT)
	}
	if _, err := exec.LookPath(filepath.Join(info.GOROOT, "bin", "go")); err != nil {
		return "", fmt.Errorf("incomplete Go toolchain %s: %w", name, err)
	}
	return info.GOROOT, nil
}
