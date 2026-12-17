// Package wpt runs upstream testharness.js suites in Sobek's JavaScript shell.
package wpt

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/grafana/sobek"
	"golang.org/x/net/html"
)

// Suite runs each matching JS or HTML file in a fresh runtime. Pattern is
// relative to the WPT root. No browser globals other than self are supplied.
type Suite struct {
	Root             fs.FS
	Pattern          string
	ExpectedFailures map[string]Expectation // filenames relative to Pattern's directory
	Install          func(*sobek.Runtime) error
}

// Expectation groups tests in one file that fail for the same reason.
type Expectation struct {
	Reason string
	Tests  []string
}

type result struct {
	name, message string
	status        int
}

func (s Suite) Run(t *testing.T) {
	t.Helper()

	files, err := fs.Glob(s.Root, s.Pattern)
	if err != nil {
		t.Fatal(err)
	}

	if len(files) == 0 {
		t.Fatalf("no WPT files match %q", s.Pattern)
	}

	const harnessPath = "resources/testharness.js"
	harness, err := sobek.Compile(harnessPath, s.read(t, harnessPath), false)
	if err != nil {
		t.Fatal(err)
	}

	dir, _ := path.Split(s.Pattern)
	expected := make(map[string]Expectation, len(s.ExpectedFailures))
	for name, e := range s.ExpectedFailures {
		expected[path.Join(dir, name)] = e
	}

	var passed, xfailed int
	for _, file := range files {
		e := expected[file]
		delete(expected, file)

		t.Run(file, func(t *testing.T) {
			pending := make(map[string]bool)
			for _, name := range e.Tests {
				if pending[name] || e.Reason == "" || name == "" {
					t.Fatalf("invalid or duplicate expectation for %q", name)
				}

				pending[name] = true
			}

			for _, r := range s.execute(t, harness, file) {
				xfail := pending[r.name]
				delete(pending, r.name)

				t.Run(r.name, func(t *testing.T) {
					if err := r.check(xfail); err != nil {
						t.Fatal(err)
					}

					if xfail {
						t.Logf("XFAIL: %s\n%s", e.Reason, r.message)
						xfailed++
					} else {
						passed++
					}
				})
			}

			for name := range pending {
				t.Errorf("missing expected WPT case %q", name)
			}
		})
	}

	for file := range expected {
		t.Errorf("missing expected WPT file %q", file)
	}

	t.Logf("WPT: %d passed, %d expected failures", passed, xfailed)
}

func (r result) check(xfail bool) error {
	// Only testharness.js FAIL may be expected, never TIMEOUT or NOTRUN.
	switch r.status {
	case 0: // PASS
		if xfail {
			return fmt.Errorf("XPASS: review the expected failure for %q", r.name)
		}
	case 1: // FAIL
		if !xfail {
			return fmt.Errorf("FAIL: %s", r.message)
		}
	default:
		return fmt.Errorf("unexpected WPT status %d: %s", r.status, r.message)
	}

	return nil
}

func (s Suite) execute(t *testing.T, harness *sobek.Program, file string) []result {
	t.Helper()

	rt := sobek.New()
	timer := time.AfterFunc(10*time.Second, func() { rt.Interrupt("WPT timeout") })
	defer timer.Stop()

	if err := rt.Set("self", rt.GlobalObject()); err != nil {
		t.Fatal(err)
	}

	if err := s.Install(rt); err != nil {
		t.Fatal(err)
	}

	if _, err := rt.RunProgram(harness); err != nil {
		t.Fatal(err)
	}

	call := func(name string, args ...sobek.Value) {
		t.Helper()

		fn, ok := sobek.AssertFunction(rt.Get(name))
		if !ok {
			t.Fatalf("missing WPT harness function %q", name)
		}

		if _, err := fn(sobek.Undefined(), args...); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	// Sobek drains microtasks after each script. Hold completion open until
	// the test file has registered all its cases, including nested tests.
	call("setup", rt.ToValue(map[string]bool{"explicit_done": true}))
	var results []result
	call("add_completion_callback", rt.ToValue(func(tests []*sobek.Object, status *sobek.Object) {
		if !status.Get("status").StrictEquals(status.Get("OK")) {
			t.Errorf("WPT harness error: %s", status.Get("message"))
		}

		for _, test := range tests {
			results = append(results, result{
				name:    test.Get("name").String(),
				status:  int(test.Get("status").ToInteger()),
				message: test.Get("message").String(),
			})
		}
	}))

	s.runScripts(t, rt, file)
	call("done")

	if len(results) == 0 {
		t.Fatal("WPT did not complete or did not report any tests")
	}

	return results
}

func (s Suite) runScripts(t *testing.T, rt *sobek.Runtime, file string) {
	t.Helper()

	run := func(name, source string) {
		t.Helper()

		if _, err := rt.RunScript(name, source); err != nil {
			t.Fatal(err)
		}
	}

	source := s.read(t, file)
	if path.Ext(file) == ".html" {
		z := html.NewTokenizer(strings.NewReader(source))
		for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
			if kind != html.StartTagToken || !isInlineScript(z.Token()) {
				continue
			}

			// The tokenizer emits script contents as a single raw text token.
			var script string
			kind = z.Next()
			if kind == html.TextToken {
				script = string(z.Text())
				kind = z.Next()
			}

			if kind != html.EndTagToken {
				t.Fatalf("%s: unclosed inline script", file)
			}

			run(file, script)
		}

		if err := z.Err(); err != io.EOF {
			t.Fatalf("%s: %v", file, err)
		}

		return
	}

	for line := range strings.Lines(source) {
		meta, ok := strings.CutPrefix(line, "// META: ")
		if !ok {
			break
		}

		ref, ok := strings.CutPrefix(strings.TrimSpace(meta), "script=")
		if !ok {
			continue
		}

		local, ok := strings.CutPrefix(ref, "./")
		if !ok || !fs.ValidPath(local) {
			t.Fatalf("%s: unsupported META script %q", file, ref)
		}

		helper := path.Join(path.Dir(file), local)
		run(helper, s.read(t, helper))
	}

	run(file, source)
}

func isInlineScript(tag html.Token) bool {
	if tag.Data != "script" {
		return false
	}

	var scriptType string
	for _, attr := range tag.Attr {
		switch attr.Key {
		case "src":
			// The harness is already installed and its browser UI isn't needed.
			return false
		case "type":
			scriptType = strings.ToLower(strings.TrimSpace(attr.Val))
		}
	}

	switch scriptType {
	case "", "text/javascript", "application/javascript", "text/ecmascript", "application/ecmascript":
		return true
	default:
		return false
	}
}

func (s Suite) read(t *testing.T, file string) string {
	t.Helper()

	source, err := fs.ReadFile(s.Root, file)
	if err != nil {
		t.Fatal(err)
	}

	return string(source)
}
