<!-- d~start(+docwhy, :docs.chapter_01_why_drift_exists) -->

# Why drift exists

[&larr; Index](index.md) | [Getting started &rarr;](02-getting-started.md)

Every project has rules. "The title must not be empty." "Rate limits apply
per user, not per IP." "All API responses include a request ID." Some rules
are in the documentation. Others are in code comments. Many are only in the
heads of the maintainers.

A human engineer keeps these rules in mind while writing code. The engineer
sometimes forgets a rule, but code review finds the miss. At human writing
speed, the system works.

LLM coding agents changed the equation. An agent writes code in a volume
and at a speed that human review cannot match. An agent does not know your
project's implicit rules. It uses the patterns from its training. Those
patterns may not match your project. When an agent adds a feature, it also
adds assumptions, side effects, and new rules that you did not ask for.


## The problem: spec drift

Every line of agent-written code is a guess about what your project must
do. Most guesses are correct. Some are not. The wrong guesses are the
problem. They are not bugs (tests find bugs). They encode a different
understanding of the project's rules than you have.

This gap between the rules and the code is **spec drift**. Spec drift grows
in silence. Each agent edit adds a small drift. After hundreds of edits, the
code is far from the intent. You find the drift weeks later, or never.

## Why normal review fails

Three methods should catch drift. Each method struggles at agent volume.

**Code review** works when a human reads every diff. At hundreds of files
per pull request, the reviewer skims. The drift passes.

**Testing** checks behavior, not intent. A test confirms that the code does
X. It does not confirm that X is the correct rule. An agent that adds a
minimum length of three characters to a title field writes passing tests.
But the rule was "must not be empty". The test passes. The drift is real.

**Documentation** holds the rules. But documentation does not enforce
itself. An agent does not read the documentation before it edits code, unless
you tell it to. Even then, the agent uses its own reading.

## Drift: a sync layer between specs and code

The idea is simple. Drift is a sync layer between your specs and your code.
Your agent writes both. Drift keeps them aligned.

A spec is compressed intent: a short rule in plain English, in a Markdown
file. A marker is a comment that wraps the code for one spec. When one side
changes, Drift derives a **closure** (the set of specs and markers that the
change touches) and shows it for review.

The agent reads the closure. It checks whether the code still matches the
spec, then fixes the side that is wrong. You prompt. The agent writes the
specs and the code. Drift keeps them in sync.

This sync makes the agent more accurate (it checks its work against the
specs before it reports done) and more agile (it moves fast, because Drift
catches misalignment). Drift does not slow the agent down. It makes the
agent stronger.

The next chapters show this in practice.


## Try it yourself

<!-- d~start(+docwhy_ex, :docs.chapter_01_why_drift_exists) -->

**Goal:** Think of a recent pull request where an LLM agent added code that
broke an implicit rule in your project. Name the rule. Write the spec text
that would have caught the break.

**Check:** The spec is one or two sentences. It is specific enough that a
scanner that compares it to the agent's code would flag the drift.

<!-- d~end(+docwhy_ex) -->

---

<!-- d~start(+docnav1, :docs.page_navigation) -->
[&larr; Index](index.md) | [Getting started &rarr;](02-getting-started.md)
<!-- d~end(+docnav1) -->


<!-- d~end(+docwhy) -->