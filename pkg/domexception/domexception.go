// Package domexception installs the Web IDL DOMException interface in Sobek.
package domexception

import (
	"errors"
	"slices"

	"github.com/grafana/sobek"
)

// Factory creates DOMExceptions in the runtime passed to Install. Like its
// runtime, a Factory must only be used by one goroutine at a time.
type Factory struct {
	rt        *sobek.Runtime
	prototype *sobek.Object
	newError  sobek.Constructor

	// Keep the original values private and let the runtime collect them with
	// the exception. Capture the methods before user code can replace them.
	slots    *sobek.Object
	get, set sobek.Callable
}

type exception struct {
	message, name, code sobek.Value
}

// Install defines the global DOMException constructor. It returns an error
// rather than replacing an existing global property.
func Install(rt *sobek.Runtime) (*Factory, error) {
	global := rt.GlobalObject()
	if slices.Contains(global.GetOwnPropertyNames(), "DOMException") {
		return nil, errors.New("domexception: global DOMException already exists")
	}

	errorCtor := global.Get("Error")
	newError, ok := sobek.AssertConstructor(errorCtor)
	if !ok {
		return nil, errors.New("domexception: missing Error constructor")
	}
	slots, err := rt.New(global.Get("WeakMap"))
	if err != nil {
		return nil, err
	}
	get, getOK := sobek.AssertFunction(slots.Get("get"))
	set, setOK := sobek.AssertFunction(slots.Get("set"))
	if !getOK || !setOK {
		return nil, errors.New("domexception: missing WeakMap methods")
	}
	f := &Factory{rt: rt, newError: newError, slots: slots, get: get, set: set}
	ctor, err := f.constructor()
	if err != nil {
		return nil, err
	}
	f.prototype = ctor.Get("prototype").ToObject(rt)
	if err := f.prototype.SetPrototype(errorCtor.ToObject(rt).Get("prototype").ToObject(rt)); err != nil {
		return nil, err
	}
	if err := f.prototype.DefineDataPropertySymbol(sobek.SymToStringTag, rt.ToValue("DOMException"), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}
	if err := f.defineGetter("name", func(e *exception) sobek.Value { return e.name }); err != nil {
		return nil, err
	}
	if err := f.defineGetter("message", func(e *exception) sobek.Value { return e.message }); err != nil {
		return nil, err
	}
	if err := f.defineGetter("code", func(e *exception) sobek.Value { return e.code }); err != nil {
		return nil, err
	}
	for i, entry := range legacy {
		for _, target := range []*sobek.Object{ctor, f.prototype} {
			if err := target.DefineDataProperty(entry.constant, rt.ToValue(i+1), sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE); err != nil {
				return nil, err
			}
		}
	}
	if err := global.DefineDataProperty("DOMException", ctor, sobek.FLAG_TRUE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *Factory) defineGetter(name string, read func(*exception) sobek.Value) error {
	getter := f.rt.ToValue(func(call sobek.FunctionCall) sobek.Value {
		value, err := f.get(f.slots, call.This)
		if err != nil {
			panic(err)
		}
		e, ok := value.Export().(*exception)
		if !ok {
			panic(f.rt.NewTypeError("DOMException.%s called on an incompatible receiver", name))
		}
		return read(e)
	}).ToObject(f.rt)
	if err := getter.DefineDataProperty("name", f.rt.ToValue("get "+name), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return err
	}
	return f.prototype.DefineAccessorProperty(name, getter, nil, sobek.FLAG_TRUE, sobek.FLAG_TRUE)
}

func (f *Factory) constructor() (*sobek.Object, error) {
	rt := f.rt
	// Sobek can pass a nil NewTarget even for `new`. Bind a private receiver
	// that only ordinary calls see: construction ignores the bound receiver.
	plainCall := rt.NewObject()
	target := rt.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		if call.This == plainCall {
			panic(rt.NewTypeError("DOMException requires 'new'"))
		}
		message := f.domString(call.Argument(0), "")
		name := f.domString(call.Argument(1), "Error")
		return f.create(call.This.Prototype(), message, name)
	}).ToObject(rt)
	bind, ok := sobek.AssertFunction(target.Get("bind"))
	if !ok {
		return nil, errors.New("domexception: missing Function.prototype.bind")
	}
	bound, err := bind(target, plainCall)
	if err != nil {
		return nil, err
	}

	// Bound functions have no own prototype. Share the target's prototype
	// so subclassing and instanceof agree on the same object.
	ctor := bound.ToObject(rt)
	proto := target.Get("prototype").ToObject(rt)
	if err := ctor.DefineDataProperty("name", rt.ToValue("DOMException"), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}
	if err := ctor.DefineDataProperty("prototype", proto, sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}
	if err := proto.Set("constructor", ctor); err != nil {
		return nil, err
	}
	return ctor, nil
}

func (f *Factory) domString(value sobek.Value, fallback string) sobek.Value {
	if sobek.IsUndefined(value) {
		return f.rt.ToValue(fallback)
	}
	// Sobek's ToString can return a non-string primitive. Keep JS strings
	// intact because a Go string round trip would lose lone surrogates.
	switch v := value.ToString().(type) {
	case sobek.String:
		return v
	case *sobek.Symbol:
		panic(f.rt.NewTypeError("Cannot convert a Symbol value to a string"))
	default:
		return f.rt.ToValue(v.String())
	}
}

// New creates a DOMException using the original installation, even if a script
// has since replaced the global constructor. Both strings are used verbatim.
func (f *Factory) New(message, name string) *sobek.Object {
	return f.create(f.prototype, f.rt.ToValue(message), f.rt.ToValue(name))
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
	data := &exception{message: message, name: name, code: f.rt.ToValue(legacyCode(name.String()))}
	if _, err := f.set(f.slots, obj, f.rt.ToValue(data)); err != nil {
		panic(err)
	}
	return obj
}
