package eventtarget_test

import (
	"errors"
	"fmt"
	"log"
	"os"
	"testing"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/wpt"
	"github.com/juanmarin-co/swa/pkg/abortcontroller"
	"github.com/juanmarin-co/swa/pkg/abortsignal"
	"github.com/juanmarin-co/swa/pkg/customevent"
	"github.com/juanmarin-co/swa/pkg/domexception"
	"github.com/juanmarin-co/swa/pkg/event"
	"github.com/juanmarin-co/swa/pkg/eventtarget"
)

func Example() {
	rt := sobek.New()
	events, err := event.Install(rt)
	if err != nil {
		log.Fatal(err)
	}

	exceptions, err := domexception.Install(rt)
	if err != nil {
		log.Fatal(err)
	}

	targets, err := eventtarget.Install(rt, events, exceptions)
	if err != nil {
		log.Fatal(err)
	}

	download := targets.New()
	if err := rt.Set("download", download); err != nil {
		log.Fatal(err)
	}

	if _, err := rt.RunString(`
		download.addEventListener("start", event => {
			event.preventDefault();
		}, { once: true });
	`); err != nil {
		log.Fatal(err)
	}

	for range 2 {
		request := events.New("start", event.Init{Cancelable: true})
		allowed, err := targets.DispatchEvent(download, request)
		if err != nil {
			log.Fatal(err)
		}

		fmt.Println("Download allowed:", allowed)
	}

	// Output:
	// Download allowed: false
	// Download allowed: true
}

func TestWPT(t *testing.T) {
	wpt.Suite{
		Root:    os.DirFS("../../test/testdata/wpt"),
		Pattern: "dom/events/*.*",
		Install: func(rt *sobek.Runtime) error {
			return installWPT(t, rt)
		},
		ExpectedFailures: map[string]wpt.Expectation{
			"Event-returnValue.html": {
				Reason: "This legacy initialization case needs document.createEvent.",
				Tests:  []string{"initEvent should unset returnValue."},
			},
			"Event-type.html": {
				Reason: "The uninitialized event must be created by document.createEvent.",
				Tests:  []string{"Event.type should initially be the empty string", "Event.type should be initialized by initEvent"},
			},
			"Event-dispatch-order-at-target.html": {
				Reason: "The standalone EventTarget is available, but not DOM nodes, Window or MessageChannel.",
				Tests: []string{
					"Listeners are invoked in correct order (AT_TARGET phase) on Element",
					"Listeners are invoked in correct order (AT_TARGET phase) on Window",
					"Listeners are invoked in correct order (AT_TARGET phase) on MessagePort",
					"Listeners are invoked in correct order (AT_TARGET phase) on Document",
				},
			},
			"Event-stopPropagation-cancel-bubbling.html": {
				Reason: "DOM nodes, Window (including postMessage) and MessageChannel are not installed.",
				Tests: []string{
					"stopPropagation in a capture handler on Element cancels bubble handlers on the same target",
					"stopPropagation in a capture handler on Window cancels bubble handlers on the same target",
					"stopPropagation in a capture handler on MessagePort cancels bubble handlers on the same target",
					"stopPropagation in a capture handler on Document cancels bubble handlers on the same target",
					"stopPropagation in a capture message handler on Window cancels bubble message handlers for postMessage()",
				},
			},
			"passive-by-default-non-node.html": {
				Reason: "The Performance API is not installed.",
				Tests:  []string{"wheel listeners on Performance are not passive by default"},
			},
		},
	}.Run(t)
}

func TestInstallRejectsInvalidExceptionFactory(t *testing.T) {
	rt := sobek.New()
	events, err := event.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	foreign, err := domexception.Install(sobek.New())
	if err != nil {
		t.Fatal(err)
	}

	for _, exceptions := range []*domexception.Factory{nil, foreign} {
		if _, err := eventtarget.Install(rt, events, exceptions); err == nil || rt.Get("EventTarget") != nil {
			t.Fatal("installed EventTarget without a DOMException factory from this runtime")
		}
	}
}

func TestListenerIdentity(t *testing.T) {
	rt, events, targets := install(t)
	target := targets.New()
	ev := events.New("ping")
	calls := 0
	listener := rt.ToValue(func(call sobek.FunctionCall) sobek.Value {
		if call.This != target || call.Argument(0) != ev {
			t.Error("listener received a different target or event")
		}

		calls++
		return sobek.Undefined()
	})
	if err := targets.AddEventListener(target, "ping", listener); err != nil {
		t.Fatal(err)
	}

	if err := targets.AddEventListener(target, "ping", listener, eventtarget.Options{Capture: true, Once: true}); err != nil {
		t.Fatal(err)
	}

	for name, value := range map[string]sobek.Value{"target": target, "event": ev, "listener": listener} {
		if err := rt.Set(name, value); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := rt.RunString(`
		target.addEventListener("ping", listener);
		target.dispatchEvent(event);
		target.removeEventListener("ping", listener);
		target.dispatchEvent(event);
	`); err != nil || calls != 2 {
		t.Fatalf("got %d calls, want 2: %v", calls, err)
	}

	jsListener, err := rt.RunString(`
		const cb = e => { e.preventDefault(); };
		target.addEventListener("ping", cb);
		cb
	`)
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := targets.DispatchEvent(target, events.New("ping", event.Init{Cancelable: true})); err != nil || ok {
		t.Fatalf("JS did not cancel Go dispatch: %v, %v", ok, err)
	}

	if err := targets.RemoveEventListener(target, "ping", jsListener); err != nil {
		t.Fatal(err)
	}

	if ok, err := targets.DispatchEvent(target, events.New("ping", event.Init{Cancelable: true})); err != nil || !ok {
		t.Fatalf("listener survived removal: %v, %v", ok, err)
	}
}

func TestListenerException(t *testing.T) {
	rt, events, targets := install(t)
	target := targets.New()
	if err := rt.Set("target", target); err != nil {
		t.Fatal(err)
	}

	var exception *sobek.Exception
	targets.OnListenerException = func(ex *sobek.Exception) {
		exception = ex
	}
	_, err := rt.RunString(`
		const reason = new Error('listener failed');
		target.addEventListener('ping', () => { throw reason; });
	`)
	if err != nil {
		t.Fatal(err)
	}

	called := false
	listener := rt.ToValue(func() {
		called = true
		if exception == nil || exception.Value() != rt.Get("reason") {
			t.Error("the host did not receive the original exception before the next listener")
		}
	})
	if err := targets.AddEventListener(target, "ping", listener); err != nil {
		t.Fatal(err)
	}

	if ok, err := targets.DispatchEvent(target, events.New("ping")); err != nil || !ok || !called {
		t.Fatalf("listener exception broke dispatch: %v, %v", ok, err)
	}

	exception = nil
	if _, err := targets.DispatchEvent(target, rt.NewObject()); err == nil || exception != nil {
		t.Fatal("invalid dispatch should fail directly, not via the exception callback")
	}
}

// WPT dom/events/EventTarget-dispatchEvent.html tests the dispatch flag using
// document.createEvent and DOM nodes, which the standalone runtime lacks.
func TestRedispatchDuringDispatch(t *testing.T) {
	rt, _, _ := install(t)
	_, err := rt.RunString(`
		const target = new EventTarget();
		const event = new Event("ping");
		const errors = [];
		target.addEventListener("ping", () => {
			for (const receiver of [target, new EventTarget()]) {
				try {
					receiver.dispatchEvent(event);
				} catch (err) {
					errors.push(err);
				}
			}
		}, { once: true });

		target.dispatchEvent(event);
		if (errors.length !== 2) {
			throw new Error("Expected both redispatches to throw");
		}

		for (const err of errors) {
			if (!(err instanceof DOMException) || err.name !== "InvalidStateError") {
				throw err;
			}
		}
	`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestInvalidDispatch(t *testing.T) {
	_, events, targets := install(t)
	if _, err := targets.DispatchEvent(nil, events.New("ping")); err == nil {
		t.Fatal("accepted a nil target")
	}

	if _, err := targets.DispatchEvent(targets.New(), nil); err == nil {
		t.Fatal("accepted a nil event")
	}
}

func TestInterrupt(t *testing.T) {
	rt, _, targets := install(t)
	if err := rt.Set("interrupt", func() { rt.Interrupt("stop") }); err != nil {
		t.Fatal(err)
	}

	targets.OnListenerException = func(*sobek.Exception) { t.Error("reported an interrupt as a listener exception") }
	_, err := rt.RunString(`
		const target = new EventTarget();
		target.addEventListener("ping", () => { interrupt(); });
		target.dispatchEvent(new Event("ping"));
	`)

	if _, ok := errors.AsType[*sobek.InterruptedError](err); !ok {
		t.Fatalf("expected runtime interruption, got %v", err)
	}
}

func TestGlobalOptIn(t *testing.T) {
	rt, _, targets := install(t)
	if rt.Get("addEventListener") != nil {
		t.Fatal("global listeners enabled by default")
	}

	if err := targets.InstallGlobal(); err != nil {
		t.Fatal(err)
	}

	ok, err := rt.RunString(`
		let seen = false;
		addEventListener("ping", function(e) {
			seen = this === globalThis && e.target === globalThis;
		});
		dispatchEvent(new Event("ping"));
		seen
	`)
	if err != nil || !ok.ToBoolean() {
		t.Fatalf("global dispatch failed: %v, %v", ok, err)
	}

	if err := targets.InstallGlobal(); err == nil {
		t.Fatal("duplicate global installation succeeded")
	}
}

func install(t *testing.T) (*sobek.Runtime, *event.Factory, *eventtarget.Factory) {
	t.Helper()
	rt := sobek.New()
	exceptions, err := domexception.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	events, err := event.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	targets, err := eventtarget.Install(rt, events, exceptions)
	if err != nil {
		t.Fatal(err)
	}

	return rt, events, targets
}

func installWPT(t *testing.T, rt *sobek.Runtime) error {
	events, err := event.Install(rt)
	if err != nil {
		return err
	}

	if _, err := customevent.Install(rt, events); err != nil {
		return err
	}

	exceptions, err := domexception.Install(rt)
	if err != nil {
		return err
	}

	targets, err := eventtarget.Install(rt, events, exceptions)
	if err != nil {
		return err
	}

	// Some WPT listeners assert directly, outside testharness.step_func.
	targets.OnListenerException = func(ex *sobek.Exception) {
		t.Errorf("uncaught listener exception: %v", ex)
	}

	if err := targets.InstallGlobal(); err != nil {
		return err
	}

	signals, err := abortsignal.Install(rt, targets, exceptions)
	if err != nil {
		return err
	}

	_, err = abortcontroller.Install(rt, signals)
	return err
}
