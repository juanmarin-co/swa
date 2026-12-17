# Sobek Web APIs (SWA)

SWA brings Web APIs to [Sobek](https://github.com/grafana/sobek), a JavaScript engine written in Go. You can use the same APIs from your Go application and the JavaScript it runs, without starting a browser.

## Getting started

Each API comes in a separate Go package, so you can choose what to make available in each runtime. For example, to enable `DOMException`, import [`github.com/juanmarin-co/swa/pkg/domexception`](pkg/domexception) and call `Install` before running your scripts:

```go
rt := sobek.New()
domExceptionFactory, err := domexception.Install(rt)
if err != nil {
	log.Fatal(err)
}
```

In Go, you can use the factory returned by `Install` to create an exception and pass it to JavaScript:

```go
reason := domExceptionFactory.New("Download cancelled", "AbortError")
if err := rt.Set("reason", reason); err != nil {
	log.Fatal(err)
}
```

Your scripts can use that exception or create their own with the same API, without importing anything from SWA:

```js
reason instanceof DOMException; // true
reason.name; // "AbortError"

const timeout = new DOMException("Download timed out", "TimeoutError");
```

## Events

With [`Event`](pkg/event) and [`EventTarget`](pkg/eventtarget) installed, your scripts can send and listen for events:

```js
const app = new EventTarget();
let ready = false;

app.addEventListener("ready", () => {
  ready = true;
});

app.dispatchEvent(new Event("ready"));
ready; // true
```

## Compatibility

SWA is in early development. We use [Web Platform Tests](https://web-platform-tests.org/), the same test suite browser developers use, to check how closely SWA matches browser behavior.
