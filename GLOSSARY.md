# Sobek Web APIs

SWA brings Web APIs to JavaScript programs running in embedded Sobek runtimes.

## Language

**DOMException**:
An exception defined by Web IDL that represents a Web API failure. Its name identifies the kind of failure, and its message describes what happened.
_Avoid_: DOM error

**Legacy exception code**:
A historical numeric identifier associated with the original name of a **DOMException**. Names without an assigned code have a value of zero.
_Avoid_: Error number

**Expected WPT failure**:
A specific Web Platform Tests case known to fail because of a documented conformance gap. The case still runs, and a passing result signals that the expectation needs review.
_Avoid_: Skipped test, ignored test
