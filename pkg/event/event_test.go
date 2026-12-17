package event_test

import (
	"testing"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/pkg/event"
)

func TestFactory(t *testing.T) {
	rt := sobek.New()
	events, err := event.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := event.Install(rt); err == nil {
		t.Fatal("duplicate installation succeeded")
	}

	if _, err := rt.RunString(`const Original = Event; globalThis.Event = null;`); err != nil {
		t.Fatal(err)
	}

	e := events.New("send", event.Init{Cancelable: true})
	if err := rt.Set("e", e); err != nil {
		t.Fatal(err)
	}

	ok, err := rt.RunString(`
		class Derived extends Original {}
		const derived = new Derived('x');
		e.preventDefault();
		e instanceof Original && e.type === 'send' && e.defaultPrevented && !e.isTrusted &&
		derived instanceof Derived && derived instanceof Original && derived.type === 'x'
	`)
	if err != nil || !ok.ToBoolean() {
		t.Fatalf("unexpected event identity or state: %v, %v", ok, err)
	}
}

func TestExistingGlobal(t *testing.T) {
	rt := sobek.New()
	if _, err := rt.RunString(`Object.defineProperty(globalThis, 'Event', {
		get() { throw new Error('must not invoke getter'); }, configurable: true
	})`); err != nil {
		t.Fatal(err)
	}

	if _, err := event.Install(rt); err == nil {
		t.Fatal("overwrote existing global")
	}
}
