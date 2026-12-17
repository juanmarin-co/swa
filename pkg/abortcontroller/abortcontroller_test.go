package abortcontroller_test

import (
	"testing"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/pkg/abortcontroller"
	"github.com/juanmarin-co/swa/pkg/abortsignal"
	"github.com/juanmarin-co/swa/pkg/domexception"
	"github.com/juanmarin-co/swa/pkg/event"
	"github.com/juanmarin-co/swa/pkg/eventtarget"
)

func TestAbortRemovesGoListener(t *testing.T) {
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

	signals, err := abortsignal.Install(rt, targets, exceptions)
	if err != nil {
		t.Fatal(err)
	}

	controllers, err := abortcontroller.Install(rt, signals)
	if err != nil {
		t.Fatal(err)
	}

	target := targets.New()
	controller := controllers.New()
	signal := controllers.Signal(controller)
	if err := rt.Set("controller", controller); err != nil {
		t.Fatal(err)
	}

	calls := 0
	callback := rt.ToValue(func() { calls++ })
	if err := targets.AddEventListener(target, "ping", callback, eventtarget.Options{Signal: signal}); err != nil {
		t.Fatal(err)
	}

	if _, err := targets.DispatchEvent(target, events.New("ping")); err != nil || calls != 1 {
		t.Fatalf("listener not registered: %v", err)
	}

	ok, err := rt.RunString(`
		const original = DOMException;
		globalThis.DOMException = null;
		controller.signal.addEventListener('abort', e => { e.stopImmediatePropagation(); });
		controller.abort();
		controller.signal.reason instanceof original && controller.signal.reason.name === 'AbortError'
	`)
	if err != nil || !ok.ToBoolean() {
		t.Fatalf("wrong default reason: %v, %v", ok, err)
	}

	if _, err := targets.DispatchEvent(target, events.New("ping")); err != nil || calls != 1 {
		t.Fatalf("listener survived cancellation: %d, %v", calls, err)
	}
}
