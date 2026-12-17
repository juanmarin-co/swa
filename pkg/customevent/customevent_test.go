package customevent_test

import (
	"testing"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/pkg/customevent"
	"github.com/juanmarin-co/swa/pkg/event"
)

func TestDetail(t *testing.T) {
	rt := sobek.New()
	events, err := event.Install(rt)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := customevent.Install(sobek.New(), events); err == nil {
		t.Fatal("accepted an Event factory from a different runtime")
	}

	custom, err := customevent.Install(rt, events)
	if err != nil {
		t.Fatal(err)
	}

	detail := rt.NewObject()
	e := custom.New("ready", detail, event.Init{Bubbles: true})
	if err := rt.Set("e", e); err != nil {
		t.Fatal(err)
	}

	ok, err := rt.RunString(`
		e.detail.changed = true;
		e instanceof CustomEvent && e instanceof Event && e.type === 'ready' && e.bubbles &&
		new CustomEvent('empty').detail === null
	`)
	if err != nil || !ok.ToBoolean() || e.Get("detail") != detail || !detail.Get("changed").ToBoolean() {
		t.Fatalf("detail or prototype mismatch: %v, %v", ok, err)
	}
}
