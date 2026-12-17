package domexception_test

import (
	"os"
	"testing"

	"github.com/grafana/sobek"
	"github.com/juanmarin-co/swa/internal/wpt"
	"github.com/juanmarin-co/swa/pkg/domexception"
)

func TestWPT(t *testing.T) {
	const dir = "webidl/ecmascript-binding/es-exceptions/"
	wpt.Suite{
		Root:    os.DirFS("../../test/testdata/wpt"),
		Pattern: dir + "DOMException-*.any.js",
		ExpectedFailures: map[string]wpt.Expectation{
			dir + "DOMException-stack-accessor.any.js": {
				Reason: "Sobek provides stack as an own data property instead of an Error.prototype accessor.",
				Tests: []string{
					"DOMException instance does not have an own stack property",
					"Error.prototype.stack is an accessor property with correct attributes",
					"Error.prototype.stack getter works on DOMException instances",
					"Error.prototype.stack setter installs own data property on DOMException instances",
					"Error.prototype.stack setter ignores Error.prototype itself",
				},
			},
		},
		Install: func(rt *sobek.Runtime) error {
			_, err := domexception.Install(rt)
			return err
		},
	}.Run(t)
}

func run(t *testing.T, rt *sobek.Runtime, source string) sobek.Value {
	t.Helper()
	v, err := rt.RunString(source)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func install(t *testing.T, rt *sobek.Runtime) *domexception.Factory {
	t.Helper()
	f, err := domexception.Install(rt)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestExistingGlobal(t *testing.T) {
	rt := sobek.New()
	install(t, rt)
	original := rt.Get("DOMException")
	if _, err := domexception.Install(rt); err == nil || rt.Get("DOMException") != original {
		t.Fatal("duplicate installation should fail and keep the original constructor")
	}
	run(t, rt, `Object.defineProperty(globalThis, 'DOMException', {
		get() { throw new Error('must not invoke getter'); }, configurable: true
	})`)
	if _, err := domexception.Install(rt); err == nil {
		t.Fatal("installation replaced an accessor")
	}
}

func TestFactory(t *testing.T) {
	rt := sobek.New()
	f := install(t, rt)
	run(t, rt, `
		const original = DOMException;
		const isError = Error.isError;
		globalThis.DOMException = class Fake {};
		globalThis.Error = null;
		WeakMap.prototype.get = WeakMap.prototype.set = null;
	`)
	if err := rt.Set("abort", func(sobek.FunctionCall) sobek.Value {
		panic(f.New("Aborted", "AbortError"))
	}); err != nil {
		t.Fatal(err)
	}
	ok := run(t, rt, `
		try { abort() } catch (e) {
			e instanceof original && isError(e) && e.name === 'AbortError' &&
			e.message === 'Aborted' && e.code === original.ABORT_ERR
		}
	`)
	if !ok.ToBoolean() {
		t.Fatal("factory did not preserve the original DOMException")
	}
}

func TestBoundConstructor(t *testing.T) {
	rt := sobek.New()
	install(t, rt)
	ok := run(t, rt, `
		const Bound = DOMException.bind({}, 'cancelled');
		const e = new Bound('AbortError');
		e instanceof Bound && e instanceof DOMException && e.constructor === DOMException &&
		e.message === 'cancelled' && e.code === DOMException.ABORT_ERR
	`)
	if !ok.ToBoolean() {
		t.Fatal("bound construction did not preserve prototype or arguments")
	}
	for _, call := range []string{
		`DOMException.call(Object.create(DOMException.prototype))`,
		`Reflect.apply(DOMException, e, [])`,
		`Bound()`,
	} {
		if !run(t, rt, `try { `+call+`; false } catch (err) { err instanceof TypeError }`).ToBoolean() {
			t.Errorf("%s should throw TypeError", call)
		}
	}
}

func TestSubclass(t *testing.T) {
	rt := sobek.New()
	install(t, rt)
	ok := run(t, rt, `
		class Cancelled extends DOMException {}
		const e = new Cancelled('cancelled', 'AbortError');
		e instanceof Cancelled && e instanceof DOMException && e instanceof Error &&
		Error.isError(e) && e.code === DOMException.ABORT_ERR
	`)
	if !ok.ToBoolean() {
		t.Fatal("subclass did not retain its prototype or native error identity")
	}
}

func TestDOMStringConversion(t *testing.T) {
	rt := sobek.New()
	install(t, rt)
	ok := run(t, rt, `
		const e = new DOMException({toString() { return '\uD800'; }}, 42);
		e.message === '\uD800' && e.name === '42' && new DOMException('', '').code === 0
	`)
	if !ok.ToBoolean() {
		t.Fatal("DOMString conversion changed the input")
	}
	if !run(t, rt, `try { new DOMException(Symbol()); false } catch (e) { e instanceof TypeError }`).ToBoolean() {
		t.Fatal("Symbol should not convert to a DOMString")
	}
}
