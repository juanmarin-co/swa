// Package domexception installs the Web IDL DOMException interface in Sobek.
package domexception

import (
	"errors"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/webidl"
)

// Factory creates DOMExceptions in the runtime passed to Install. Like its
// runtime, a Factory must only be used by one goroutine at a time.
type Factory struct {
	rt        *sobek.Runtime
	prototype *sobek.Object
	newError  sobek.Constructor
	slots     *webidl.Slots[exception]
}

type exception struct {
	message, name, code sobek.Value
}

// Install defines the global DOMException constructor. It returns an error
// rather than replacing an existing global property.
func Install(rt *sobek.Runtime) (*Factory, error) {
	f := &Factory{rt: rt}
	b, err := webidl.NewBinding(rt, "DOMException", 0, nil, func(call sobek.ConstructorCall) *sobek.Object {
		message := f.domString(call.Argument(0), "")
		name := f.domString(call.Argument(1), "Error")

		return f.create(call.This.Prototype(), message, name)
	})
	if err != nil {
		return nil, err
	}

	errorCtor := rt.GlobalObject().Get("Error")
	newError, ok := sobek.AssertConstructor(errorCtor)
	if !ok {
		return nil, errors.New("domexception: missing Error constructor")
	}

	f.newError = newError
	f.slots, err = webidl.NewSlots[exception](rt)
	if err != nil {
		return nil, err
	}

	f.prototype = b.Prototype
	if err := f.prototype.SetPrototype(errorCtor.ToObject(rt).Get("prototype").ToObject(rt)); err != nil {
		return nil, err
	}

	b.Attribute("name", f.getter(func(e *exception) sobek.Value { return e.name }), nil)
	b.Attribute("message", f.getter(func(e *exception) sobek.Value { return e.message }), nil)
	b.Attribute("code", f.getter(func(e *exception) sobek.Value { return e.code }), nil)
	for i, entry := range legacy {
		b.Constant(entry.constant, i+1)
	}

	if err := b.Publish(); err != nil {
		return nil, err
	}

	return f, nil
}

// Runtime returns the runtime that owns this factory.
func (f *Factory) Runtime() *sobek.Runtime {
	return f.rt
}

// New creates a DOMException using the original installation, even if a script
// has since replaced the global constructor. Both strings are used verbatim.
func (f *Factory) New(message, name string) *sobek.Object {
	return f.create(f.prototype, f.rt.ToValue(message), f.rt.ToValue(name))
}

func (f *Factory) getter(read func(*exception) sobek.Value) webidl.Function {
	return func(call sobek.FunctionCall) sobek.Value {
		e := f.slots.Get(call.This)
		if e == nil {
			panic(f.rt.NewTypeError("Expected a DOMException"))
		}

		return read(e)
	}
}

func (f *Factory) domString(value sobek.Value, fallback string) sobek.Value {
	if sobek.IsUndefined(value) {
		return f.rt.ToValue(fallback)
	}

	return webidl.String(f.rt, value)
}

func (f *Factory) create(prototype *sobek.Object, message, name sobek.Value) *sobek.Object {
	// Inheriting Error.prototype alone would fail Error.isError and lose stack.
	obj, err := f.newError(nil)
	if err != nil {
		panic(err)
	}

	if err := obj.SetPrototype(prototype); err != nil {
		panic(err)
	}

	f.slots.Set(obj, &exception{message: message, name: name, code: f.rt.ToValue(legacyCode(name.String()))})
	return obj
}
