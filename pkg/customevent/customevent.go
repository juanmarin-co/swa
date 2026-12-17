// Package customevent installs the DOM CustomEvent interface in Sobek.
package customevent

import (
	"errors"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/events"
	"github.com/juanmarin-co/swa/internal/webidl"
	"github.com/juanmarin-co/swa/pkg/event"
)

// Factory creates events with an application-provided detail value.
type Factory struct {
	base      *event.Factory
	prototype *sobek.Object
	slots     *webidl.Slots[state]
}

type state struct {
	detail sobek.Value
}

// Install defines CustomEvent as a subclass of the supplied Event interface.
func Install(rt *sobek.Runtime, base *event.Factory) (*Factory, error) {
	if base == nil || !events.Of(base).Binding.In(rt) {
		return nil, errors.New("customevent: expected an Event factory from this runtime")
	}

	slots, err := webidl.NewSlots[state](rt)
	if err != nil {
		return nil, err
	}

	parent := events.Of(base)
	b, err := webidl.NewBinding(rt, "CustomEvent", 1, parent.Binding, func(call sobek.ConstructorCall) *sobek.Object {
		obj := parent.Construct(call)
		options, _ := call.Argument(1).(*sobek.Object)
		slots.Set(obj, newState(webidl.Member(options, "detail")))

		return obj
	})
	if err != nil {
		return nil, err
	}

	b.Attribute("detail", func(call sobek.FunctionCall) sobek.Value {
		e := slots.Get(call.This)
		if e == nil {
			panic(rt.NewTypeError("Expected a CustomEvent"))
		}

		return e.detail
	}, nil)
	if err := b.Publish(); err != nil {
		return nil, err
	}

	return &Factory{base: base, prototype: b.Prototype, slots: slots}, nil
}

// New creates a CustomEvent, preserving the identity of detail.
func (f *Factory) New(kind string, detail sobek.Value, init ...event.Init) *sobek.Object {
	obj := f.base.New(kind, init...)
	if err := obj.SetPrototype(f.prototype); err != nil {
		panic(err)
	}

	f.slots.Set(obj, newState(detail))
	return obj
}

func newState(detail sobek.Value) *state {
	if detail == nil || sobek.IsUndefined(detail) {
		detail = sobek.Null()
	}

	return &state{detail: detail}
}
