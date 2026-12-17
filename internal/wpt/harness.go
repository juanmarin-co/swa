// Package wpt runs upstream testharness.js suites in Sobek's JavaScript shell.
package wpt

import (
	"fmt"
	"io/fs"
	"maps"
	"testing"
	"time"

	"github.com/grafana/sobek"
)

// Suite runs each matching test script in a fresh runtime. Paths are relative
// to the WPT root. No browser globals other than self are supplied.
type Suite struct {
	Root             fs.FS
	Pattern          string
	ExpectedFailures map[string]Expectation // keyed by WPT file path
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
	expected := maps.Clone(s.ExpectedFailures)
	harness := s.compile(t, "resources/testharness.js")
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
			for _, r := range s.execute(t, harness, s.compile(t, file)) {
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

func (s Suite) compile(t *testing.T, file string) *sobek.Program {
	t.Helper()
	source, err := fs.ReadFile(s.Root, file)
	if err != nil {
		t.Fatal(err)
	}
	program, err := sobek.Compile(file, string(source), false)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func (s Suite) execute(t *testing.T, harness, script *sobek.Program) []result {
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
	if _, err := rt.RunProgram(script); err != nil {
		t.Fatal(err)
	}
	call("done")
	if len(results) == 0 {
		t.Fatal("WPT did not complete or did not report any tests")
	}
	return results
}
