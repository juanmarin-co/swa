package webidl

import (
	"errors"
	"slices"

	"github.com/grafana/sobek"
)

type Function = func(sobek.FunctionCall) sobek.Value

// Binding builds a Web IDL interface before exposing it to JavaScript.
type Binding struct {
	Runtime                *sobek.Runtime
	Constructor, Prototype *sobek.Object
	name                   string
	err                    error
}

func NewBinding(rt *sobek.Runtime, name string, length int, parent *Binding, create func(sobek.ConstructorCall) *sobek.Object) (*Binding, error) {
	ctor, err := constructor(rt, name, length, create)
	if err != nil {
		return nil, err
	}

	proto := ctor.Get("prototype").ToObject(rt)
	if parent != nil {
		if err := proto.SetPrototype(parent.Prototype); err != nil {
			return nil, err
		}

		if err := ctor.SetPrototype(parent.Constructor); err != nil {
			return nil, err
		}
	}

	return &Binding{Runtime: rt, name: name, Constructor: ctor, Prototype: proto}, nil
}

// In reports whether the supplied base interface belongs to rt.
func (b *Binding) In(rt *sobek.Runtime) bool {
	return b != nil && b.Runtime == rt
}

func (b *Binding) Publish() error {
	if b.err != nil {
		return b.err
	}

	return b.Runtime.GlobalObject().DefineDataProperty(b.name, b.Constructor, sobek.FLAG_TRUE, sobek.FLAG_TRUE, sobek.FLAG_FALSE)
}

// Constant exposes a read-only constant on both the interface and its prototype.
func (b *Binding) Constant(name string, value int) {
	for _, obj := range []*sobek.Object{b.Constructor, b.Prototype} {
		b.check(obj.DefineDataProperty(name, b.Runtime.ToValue(value), sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE))
	}
}

func (b *Binding) Method(obj *sobek.Object, name string, length int, fn Function) sobek.Callable {
	value := b.Function(name, length, fn)
	b.check(obj.DefineDataProperty(name, value, sobek.FLAG_TRUE, sobek.FLAG_TRUE, sobek.FLAG_TRUE))
	call, _ := sobek.AssertFunction(value)

	return call
}

func (b *Binding) Attribute(name string, get, set Function) {
	getter := b.Function("get "+name, 0, get)
	var setter sobek.Value
	if set != nil {
		setter = b.Function("set "+name, 1, set)
	}

	b.check(b.Prototype.DefineAccessorProperty(name, getter, setter, sobek.FLAG_TRUE, sobek.FLAG_TRUE))
}

func (b *Binding) Function(name string, length int, fn Function) *sobek.Object {
	obj := b.Runtime.ToValue(fn).ToObject(b.Runtime)
	b.check(obj.DefineDataProperty("name", b.Runtime.ToValue(name), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE))
	b.check(obj.DefineDataProperty("length", b.Runtime.ToValue(length), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE))

	return obj
}

func (b *Binding) check(err error) {
	if b.err == nil {
		b.err = err
	}
}

func constructor(rt *sobek.Runtime, name string, length int, create func(sobek.ConstructorCall) *sobek.Object) (*sobek.Object, error) {
	if slices.Contains(rt.GlobalObject().GetOwnPropertyNames(), name) {
		return nil, errors.New("global " + name + " already exists")
	}

	// Sobek can pass a nil NewTarget even for `new`. Bind a private receiver
	// that only ordinary calls see: construction ignores the bound receiver.
	plainCall := rt.NewObject()
	target := rt.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		if call.This == plainCall {
			panic(rt.NewTypeError("%s requires 'new'", name))
		}

		return create(call)
	}).ToObject(rt)
	bind, ok := sobek.AssertFunction(target.Get("bind"))
	if !ok {
		return nil, errors.New("missing Function.prototype.bind")
	}

	bound, err := bind(target, plainCall)
	if err != nil {
		return nil, err
	}

	// Bound functions have no own prototype. Share the target's prototype
	// so subclassing and instanceof agree on the same object.
	ctor := bound.ToObject(rt)
	proto := target.Get("prototype").ToObject(rt)
	if err := ctor.DefineDataProperty("name", rt.ToValue(name), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}

	if err := ctor.DefineDataProperty("length", rt.ToValue(length), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}

	if err := ctor.DefineDataProperty("prototype", proto, sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}

	if err := proto.Set("constructor", ctor); err != nil {
		return nil, err
	}

	if err := proto.DefineDataPropertySymbol(sobek.SymToStringTag, rt.ToValue(name), sobek.FLAG_FALSE, sobek.FLAG_TRUE, sobek.FLAG_FALSE); err != nil {
		return nil, err
	}

	return ctor, nil
}
