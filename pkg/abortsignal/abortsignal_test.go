package abortsignal_test

import (
	"os"
	"runtime"
	"testing"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/wpt"
	"github.com/juanmarin-co/swa/pkg/abortcontroller"
	"github.com/juanmarin-co/swa/pkg/abortsignal"
	"github.com/juanmarin-co/swa/pkg/domexception"
	"github.com/juanmarin-co/swa/pkg/event"
	"github.com/juanmarin-co/swa/pkg/eventtarget"
)

func TestWPT(t *testing.T) {
	const timeout = "AbortSignal.timeout requires host scheduling, which SWA does not provide."
	wpt.Suite{
		Root:    os.DirFS("../../test/testdata/wpt"),
		Pattern: "dom/abort/*.any.js",
		ExpectedFailures: map[string]wpt.Expectation{
			"timeout.any.js": {
				Reason: timeout,
				Tests: []string{
					"AbortSignal.timeout() returns a non-aborted signal",
					"Signal returned by AbortSignal.timeout() times out",
					"AbortSignal timeouts fire in order",
				},
			},
			"abort-signal-any.any.js": {
				Reason: timeout,
				Tests:  []string{"AbortSignal.any() works with signals returned by AbortSignal.timeout() (using AbortController)"},
			},
		},
		Install: func(rt *sobek.Runtime) error {
			_, _, err := install(t, rt)
			return err
		},
	}.Run(t)
}

func TestInstallRejectsInvalidExceptionFactory(t *testing.T) {
	rt := sobek.New()
	events, err := event.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	exceptions, err := domexception.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	targets, err := eventtarget.Install(rt, events, exceptions)
	if err != nil {
		t.Fatal(err)
	}

	foreign, err := domexception.Install(sobek.New())
	if err != nil {
		t.Fatal(err)
	}

	for _, exceptions := range []*domexception.Factory{nil, foreign} {
		if _, err := abortsignal.Install(rt, targets, exceptions); err == nil || rt.Get("AbortSignal") != nil {
			t.Fatal("installed AbortSignal without a DOMException factory from this runtime")
		}
	}
}

func TestAny(t *testing.T) {
	rt := sobek.New()
	signals, controllers, err := install(t, rt)
	if err != nil {
		t.Fatal(err)
	}

	c := controllers.New()
	combined, err := signals.Any(controllers.Signal(c))
	if err != nil {
		t.Fatal(err)
	}

	if err := rt.Set("combined", combined); err != nil {
		t.Fatal(err)
	}

	if _, err := rt.RunString(`
		if (!(combined instanceof EventTarget && combined instanceof AbortSignal)) {
			throw new Error('wrong prototype');
		}
		let observed;
		combined.onabort = () => { observed = combined.reason; };
	`); err != nil {
		t.Fatal(err)
	}

	reason := rt.NewObject()
	if err := controllers.Abort(c, reason); err != nil {
		t.Fatal(err)
	}

	if rt.Get("observed") != reason || signals.Abort(reason).Get("reason") != reason {
		t.Fatal("abort did not preserve reason identity")
	}

	if _, err := signals.Any(rt.NewObject()); err == nil {
		t.Fatal("accepted a non-signal")
	}
}

func TestAnyRetainsObservedSignals(t *testing.T) {
	rt := sobek.New()
	if _, _, err := install(t, rt); err != nil {
		t.Fatal(err)
	}

	if _, err := rt.RunString(`
		const c = new AbortController();
		let calls = 0;
		AbortSignal.any([c.signal]).onabort = () => { calls++; };
		AbortSignal.any([c.signal]).addEventListener('abort', () => { calls++; });
	`); err != nil {
		t.Fatal(err)
	}

	runtime.GC()
	calls, err := rt.RunString(`c.abort(); calls`)
	if err != nil || calls.ToInteger() != 2 {
		t.Fatalf("lost a pending abort listener: %v, %v", calls, err)
	}
}

func install(t *testing.T, rt *sobek.Runtime) (*abortsignal.Factory, *abortcontroller.Factory, error) {
	exceptions, err := domexception.Install(rt)
	if err != nil {
		return nil, nil, err
	}

	events, err := event.Install(rt)
	if err != nil {
		return nil, nil, err
	}

	targets, err := eventtarget.Install(rt, events, exceptions)
	if err != nil {
		return nil, nil, err
	}

	targets.OnListenerException = func(ex *sobek.Exception) {
		t.Errorf("uncaught listener exception: %v", ex)
	}

	signals, err := abortsignal.Install(rt, targets, exceptions)
	if err != nil {
		return nil, nil, err
	}

	controllers, err := abortcontroller.Install(rt, signals)
	return signals, controllers, err
}
