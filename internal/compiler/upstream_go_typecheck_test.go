package compiler

import (
	goast "go/ast"
	goimporter "go/importer"
	goparser "go/parser"
	gotoken "go/token"
	gotypes "go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type upstreamGoTypeCase struct {
	name, goBody, kmBody string
	// Go diagnostic wording can vary by toolchain. Separate alternatives with a newline.
	goError, kmError string
}

type upstreamGoTypeGroup struct {
	upstream, topic, goSetup, kmSetup string
	goVersion                         string
	cases                             []upstreamGoTypeCase
	prepareKM                         func(t *testing.T, root string)
}

func runUpstreamGoTypeChecks(t *testing.T, groups []upstreamGoTypeGroup) {
	t.Helper()
	for _, group := range groups {
		name := group.upstream
		if group.topic != "" {
			name += "/" + group.topic
		}
		t.Run(name, func(t *testing.T) {
			for _, test := range group.cases {
				t.Run(test.name, func(t *testing.T) {
					goSource := "package baseline\n" + group.goSetup + "\nfunc probe() {\n" + test.goBody + "\n}\n"
					kmSource := group.kmSetup + "\nfunction probe():void{\n" + test.kmBody + "\n}\n"
					checkUpstreamGoTypeCase(t, goSource, kmSource, test.goError, test.kmError, group.goVersion, group.prepareKM)
				})
			}
		})
	}
}

func checkUpstreamGoTypeCase(t *testing.T, goSource, kmSource, goError, kmError, goVersion string, prepareKM func(t *testing.T, root string)) {
	t.Helper()
	if (goError == "") != (kmError == "") {
		t.Fatal("a parity case must expect acceptance or rejection in both languages")
	}
	set := gotoken.NewFileSet()
	file, err := goparser.ParseFile(set, "baseline.go", goSource, 0)
	if err != nil {
		t.Fatalf("parse handwritten Go: %v", err)
	}
	var goMessages []string
	if goVersion == "" {
		goVersion = "go1.23"
	}
	config := gotypes.Config{
		GoVersion: goVersion,
		Importer:  goimporter.Default(),
		Error: func(err error) {
			goMessages = append(goMessages, err.Error())
		},
	}
	_, _ = config.Check("baseline", set, []*goast.File{file}, nil)
	if goError == "" {
		if len(goMessages) != 0 {
			t.Fatalf("Go rejected a valid case: %v", goMessages)
		}
	} else {
		line := markedUpstreamErrorLine(t, goSource)
		prefix := "baseline.go:" + strconv.Itoa(line) + ":"
		// A duplicate case includes a second diagnostic at the original
		// label. Check that location too, without allowing unrelated errors.
		const firstCase = "// previous-case"
		if strings.Contains(goSource, firstCase) {
			previous := markedUpstreamLine(t, goSource, firstCase)
			if len(goMessages) != 2 || !strings.HasPrefix(goMessages[1], "baseline.go:"+strconv.Itoa(previous)+":") || !strings.Contains(goMessages[1], "previous case") {
				t.Fatalf("Go errors = %v, want previous case on line %d", goMessages, previous)
			}
			goMessages = goMessages[:1]
		}
		if len(goMessages) != 1 || !strings.HasPrefix(goMessages[0], prefix) {
			t.Fatalf("Go errors = %v, want %q on line %d", goMessages, goError, line)
		}
		if !slices.ContainsFunc(strings.Split(goError, "\n"), func(want string) bool {
			return strings.Contains(goMessages[0], want)
		}) {
			t.Fatalf("Go errors = %v, want %q on line %d", goMessages, goError, line)
		}
	}

	root := t.TempDir()
	if prepareKM != nil {
		prepareKM(t, root)
	}
	path := filepath.Join(root, "baseline.km")
	if err := os.WriteFile(path, []byte(kmSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if kmError == "" {
		_, diagnostics, err := EmitGo([]string{path}, "baseline")
		if err != nil || len(diagnostics) != 0 {
			t.Fatalf("Kinmokusei rejected a valid case: %v %v", err, diagnostics)
		}
		return
	}

	result, err := CheckFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	line := markedUpstreamErrorLine(t, kmSource)
	matched := false
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Span.Start.Line != line {
			t.Fatalf("Kinmokusei diagnostic outside the marked line %d: %v", line, diagnostic)
		}
		matched = matched || strings.Contains(diagnostic.Message, kmError)
	}
	if !matched {
		t.Fatalf("Kinmokusei diagnostics = %v, want %q on line %d", result.Diagnostics, kmError, line)
	}
}

func markedUpstreamErrorLine(t *testing.T, source string) int {
	t.Helper()
	return markedUpstreamLine(t, source, "// want-error")
}

func markedUpstreamLine(t *testing.T, source, marker string) int {
	t.Helper()
	if strings.Count(source, marker) != 1 {
		t.Fatalf("expected one %s marker in %s", marker, source)
	}
	return strings.Count(source[:strings.Index(source, marker)], "\n") + 1
}
