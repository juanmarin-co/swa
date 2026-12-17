// Package event installs the DOM Event interface in Sobek.
package event

import (
	"time"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/events"
	"github.com/juanmarin-co/swa/internal/webidl"
)

const atTarget = 2

// Init holds optional event flags. Both default to false.
type Init struct {
	Bubbles, Cancelable bool
}

type access = events.Access[events.EventHooks]

// Factory creates events in the runtime passed to Install.
type Factory struct {
	access
	rt        *sobek.Runtime
	prototype *sobek.Object
	slots     *webidl.Slots[state]
	origin    time.Time
	isTrusted *sobek.Object
}

type state struct {
	Init
	events.Dispatch
	timestamp float64
}

// Install defines the global Event constructor.
func Install(rt *sobek.Runtime) (*Factory, error) {
	f := &Factory{rt: rt, origin: time.Now()}
	b, err := webidl.NewBinding(rt, "Event", 1, nil, f.construct)
	if err != nil {
		return nil, err
	}

	f.prototype = b.Prototype
	f.slots, err = webidl.NewSlots[state](rt)
	if err != nil {
		return nil, err
	}

	for i, name := range []string{"NONE", "CAPTURING_PHASE", "AT_TARGET", "BUBBLING_PHASE"} {
		b.Constant(name, i)
	}

	f.attributes(b)
	f.methods(b)
	if err := b.Publish(); err != nil {
		return nil, err
	}

	hooks := events.Of(f)
	hooks.Binding = b
	hooks.Construct = f.construct
	hooks.State = func(value sobek.Value) *events.Dispatch {
		return &f.require(value).Dispatch
	}

	return f, nil
}

// New creates an untrusted Event with optional initialization flags.
func (f *Factory) New(kind string, init ...Init) *sobek.Object {
	var flags Init
	if len(init) > 0 {
		flags = init[0]
	}

	return f.create(f.rt.CreateObject(f.prototype), f.rt.ToValue(kind), flags)
}

func (f *Factory) construct(call sobek.ConstructorCall) *sobek.Object {
	if len(call.Arguments) == 0 {
		panic(f.rt.NewTypeError("Missing event type"))
	}

	kind := webidl.String(f.rt, call.Argument(0))
	options := webidl.Dictionary(f.rt, call.Argument(1))
	init := Init{
		Bubbles:    webidl.Member(options, "bubbles").ToBoolean(),
		Cancelable: webidl.Member(options, "cancelable").ToBoolean(),
	}

	return f.create(call.This, kind, init)
}

func (f *Factory) create(obj *sobek.Object, kind sobek.Value, init Init) *sobek.Object {
	f.slots.Set(obj, &state{
		Init:      init,
		Kind:      kind,
		Target:    sobek.Null(),
		timestamp: float64(time.Since(f.origin)) / float64(time.Millisecond),
	})
	if err := obj.DefineAccessorProperty("isTrusted", f.isTrusted, nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE); err != nil {
		panic(err)
	}

	return obj
}

func (f *Factory) require(obj sobek.Value) *state {
	e := f.slots.Get(obj)
	if e == nil {
		panic(f.rt.NewTypeError("Expected an Event"))
	}

	return e
}

func (f *Factory) attributes(b *webidl.Binding) {
	get := func(read func(*state) any) webidl.Function {
		return func(call sobek.FunctionCall) sobek.Value {
			return f.rt.ToValue(read(f.require(call.This)))
		}
	}

	f.isTrusted = b.Function("get isTrusted", 0, get(func(e *state) any { return e.Trusted }))
	b.Attribute("type", get(func(e *state) any { return e.Kind }), nil)
	b.Attribute("bubbles", get(func(e *state) any { return e.Bubbles }), nil)
	b.Attribute("cancelable", get(func(e *state) any { return e.Cancelable }), nil)
	b.Attribute("timeStamp", get(func(e *state) any { return e.timestamp }), nil)
	b.Attribute("target", get(func(e *state) any { return e.Target }), nil)
	b.Attribute("srcElement", get(func(e *state) any { return e.Target }), nil)
	b.Attribute("currentTarget", get(func(e *state) any {
		if e.Dispatching {
			return e.Target
		}

		return sobek.Null()
	}), nil)
	b.Attribute("eventPhase", get(func(e *state) any {
		if e.Dispatching {
			return atTarget
		}

		return 0
	}), nil)
	b.Attribute("defaultPrevented", get(func(e *state) any { return e.Canceled }), nil)
	b.Attribute("returnValue", get(func(e *state) any { return !e.Canceled }), func(call sobek.FunctionCall) sobek.Value {
		e := f.require(call.This)
		if !call.Argument(0).ToBoolean() {
			e.preventDefault()
		}

		return sobek.Undefined()
	})
}

func (f *Factory) methods(b *webidl.Binding) {
	b.Method(b.Prototype, "composedPath", 0, func(call sobek.FunctionCall) sobek.Value {
		e := f.require(call.This)
		if e.Dispatching {
			return f.rt.NewArray(e.Target)
		}

		return f.rt.NewArray()
	})
	b.Method(b.Prototype, "preventDefault", 0, func(call sobek.FunctionCall) sobek.Value {
		f.require(call.This).preventDefault()
		return sobek.Undefined()
	})
	b.Method(b.Prototype, "stopPropagation", 0, func(call sobek.FunctionCall) sobek.Value {
		f.require(call.This).Stopped = true
		return sobek.Undefined()
	})
	b.Method(b.Prototype, "stopImmediatePropagation", 0, func(call sobek.FunctionCall) sobek.Value {
		e := f.require(call.This)
		e.Stopped, e.Immediate = true, true

		return sobek.Undefined()
	})
	b.Method(b.Prototype, "initEvent", 1, func(call sobek.FunctionCall) sobek.Value {
		e := f.require(call.This)
		if len(call.Arguments) == 0 {
			panic(f.rt.NewTypeError("Missing event type"))
		}

		kind := webidl.String(f.rt, call.Argument(0))
		if !e.Dispatching {
			e.Dispatch = events.Dispatch{Kind: kind, Target: sobek.Null()}
			e.Bubbles, e.Cancelable = call.Argument(1).ToBoolean(), call.Argument(2).ToBoolean()
		}

		return sobek.Undefined()
	})
}

func (e *state) preventDefault() {
	if e.Cancelable && !e.Passive {
		e.Canceled = true
	}
}
