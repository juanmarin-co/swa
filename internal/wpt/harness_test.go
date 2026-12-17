package wpt

import "testing"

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
