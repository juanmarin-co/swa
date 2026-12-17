# Sobek Web APIs

SWA brings Web APIs to JavaScript programs running in embedded Sobek runtimes.

## Language

### Events and cancellation

**Event**:
A notification of a particular type dispatched to an **EventTarget**.
_Avoid_: Message

**CustomEvent**:
An **Event** that carries an application-provided value in its `detail` property.
_Avoid_: Custom message

**EventTarget**:
An object on which listeners can be registered to receive an **Event** of a given type. A standalone target has no parent to which the event can propagate.
_Avoid_: Event emitter

**AbortSignal**:
An **EventTarget** that represents a request to stop an operation. Once aborted, it retains the first abort reason.
_Avoid_: Cancellation token

**AbortController**:
An object that can abort its associated **AbortSignal** with an optional reason.
_Avoid_: Cancellation source

### Exceptions

**DOMException**:
An exception defined by Web IDL that represents a Web API failure. Its name identifies the kind of failure, and its message describes what happened.
_Avoid_: DOM error

**Legacy exception code**:
A historical numeric identifier associated with the original name of a **DOMException**. Names without an assigned code have a value of zero.
_Avoid_: Error number

### Conformance

**Expected WPT failure**:
A specific Web Platform Tests case known to fail because of a documented conformance gap. The case still runs, and a passing result signals that the expectation needs review.
_Avoid_: Skipped test, ignored test
