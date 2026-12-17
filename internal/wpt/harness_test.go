package wpt

import (
	"os"
	"testing"
	"testing/fstest"

	"github.com/grafana/sobek"
)

func TestSuiteScripts(t *testing.T) {
	harness, err := os.ReadFile("../../test/testdata/wpt/resources/testharness.js")
	if err != nil {
		t.Fatal(err)
	}

	files := fstest.MapFS{
		"resources/testharness.js": {Data: harness},
		"dom/example.html": {Data: []byte(`
			<script src="/resources/testharness.js"></script>
			<script src="/resources/testharnessreport.js">throw Error("external script");</script>
			<!-- <script>throw Error("comment");</script> -->
			<script type="application/json">{"data": true}</script>
			<script>
				let value = 1;
				test(() => assert_equals(value, 1), "first script");
				Promise.resolve().then(() => { value++; });
			</script>
			<div id="log"></div>
			<script id="second" type="text/javascript">
				test(() => assert_equals(value, 2), "second script");
				test(() => assert_unreached(), "known failure");
			</script>
		`)},
		"dom/example.any.js": {Data: []byte(`// META: title=Example
// META: script=./resources/helper.js

test(() => assert_equals(value, 42), "local helper");
`)},
		"dom/resources/helper.js": {Data: []byte(`const value = 42;`)},
	}

	Suite{
		Root:    files,
		Pattern: "dom/*.*",
		Install: func(*sobek.Runtime) error { return nil },
		ExpectedFailures: map[string]Expectation{
			"example.html": {
				Reason: "Verify that inline failures are checked against the HTML file.",
				Tests:  []string{"known failure"},
			},
		},
	}.Run(t)
}

func TestResultCheck(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		xfail  bool
		wantOK bool
	}{
		{"pass", 0, false, true},
		{"unexpected pass", 0, true, false},
		{"unexpected failure", 1, false, false},
		{"expected failure", 1, true, true},
		{"timeout", 2, true, false},
		{"not run", 3, true, false},
		{"unknown status", 99, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := result{name: tc.name, status: tc.status}
			if err := r.check(tc.xfail); (err == nil) != tc.wantOK {
				t.Fatalf("check(%v) = %v, want success: %v", tc.xfail, err, tc.wantOK)
			}
		})
	}
}
