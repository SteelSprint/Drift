# writing

## spec_writing

These are the rules for the shape of a spec: how to hold rigor and readability
together, how to lay the hierarchy out, and how to divide the work between prose
and requirements. The rules for the prose itself are in
[the writing style](./writing.drift.md#spec_writing_style).

A spec is a human-readable description of the software. It is rigorous about
the contract it fixes and easy to read, and rigor alone is not readable: a spec
that pours every rule into one place is precise and unreadable at the same
time.

Layering holds the two together. A specification hierarchy descends from intent
to implementation, and each layer is complete at its own level of abstraction,
so a reader stops at the layer that answers their question and descends only
for detail. The same idea repeats inside one spec: an opening that states the
problem and the chosen design, the defined terms the reader needs, and then the
requirements that state the rules exhaustively. The reader meets the reason
before the detail, and neither hides the other.

Prose and rules do different jobs, and a spec needs both. The prose carries the
why: the problem, the design, the alternative that was rejected and the failure
it has, because a reader accepts a rule more readily when they can see what it
replaces. The requirements carry the precision, in a form a reader can check
one clause at a time.

## spec_writing_style

These are the rules for the prose of a spec, once its shape is settled: how to
write each word, each sentence, and each citation.

The word and the sentence carry as much weight as the paragraph, and here the
style is strict. A reader most needs to know who does what and when, so the
active voice and the present tense answer that need directly. A reader who meets
two words for one idea has to work out whether they mean the same thing, so one
term names one concept and the spec defines it on first use. A phrase such as "a
short while" reads smoothly and tells the reader nothing, so the spec gives the
figure instead. A word such as "until now" or "previously" has no place at all,
because a spec describes the design as it stands and its history is not the
design ([the present state](./writing.drift.md#specs_describe_current_state)).

A sentence may be long, because a reason needs its subordinate clause and the
clause is part of the claim. The test is not length but ambiguity: a sentence
must make one claim and must not be misread. A sentence that only decorates the
argument is removed, and a rule that repeats another spec's rule is removed too,
because [the layer must not contradict or duplicate itself](./writing.drift.md#specs_are_consistent).

A citation is part of a sentence, not a footnote, and prose is
[the one notation where a spec cites another spec](../principles.drift.md#link_notation).
Link another spec into the prose where the reasoning needs it, as a hyperlink
with meaningful text, so the reference makes a claim in place. A trailing list
of references does no work, because a reader learns nothing from a name that
sits outside the argument, and a list also rots as the specs change. Keep a bare
"see" line for the rare case where a reader genuinely needs a pointer that the
prose cannot carry.

A heading and a lead-in are prose too, and each one carries the same duty as a
sentence: it
[describes the content it introduces](./writing.drift.md#labels_describe_content),
so a reader who sees only the label can predict what follows.

A spec written this way serves the
[human reader and the AI writer](../principles.drift.md#human_reader_ai_writer)
alike, and it keeps faith with the
[human oversight](../principles.drift.md#human_oversight_ai_implementer) that
put the intent into words in the first place.

## glossary_convention

One term names one concept, and the term is defined in one place. The project's
glossary holds those definitions, and a reader who meets a domain word can find
it there instead of guessing from context. A spec uses a defined term, or it
defines the term on first use when the glossary does not yet have it.

A new term enters the glossary in the same change that first needs it, so the
vocabulary grows with the specs and never runs ahead of them. Because the
glossary is the single definition, a spec links to a term rather than restating
it, which keeps one meaning attached to one name as the layer grows. The rule
matters most for
[an AI writer](../principles.drift.md#human_reader_ai_writer), which cannot
infer the intended sense of a word that a human would read from tone.

The converse rule, that one idea must not carry two names, belongs with
[consistency](./writing.drift.md#specs_are_consistent); this principle owns the
other direction, that every domain word resolves to exactly one definition.

## labels_describe_content

A label lets a reader predict what follows. A heading, a lead-in, or a sentence
that introduces something must name the thing itself, so a reader who sees only
the label knows what the item is about. A label that names an activity or a time
fails the test: it tells a reader that something happened, and nothing about the
items it introduces, which is [LLM talk](../glossary.drift.md#llm_talk). The
failure is easy to miss, because the label is confident and grammatical and the
reader learns its meaning only after reading past it.

## specs_are_consistent

The spec layer is one description, so it must not contradict itself. Two specs
that touch the same behavior must say the same thing, and where they sit close
together they must be written to be crisply distinct, so a reader can tell
which one governs.

The links between specs form a directed acyclic graph, so intent flows one way,
from a spec to the specs that cite it. A back-reference is therefore not a
formatting problem but a structural one: when one seems necessary, the model is
wrong. The fix is structural, and there are three of them. Extract the shared
statement into a higher spec that both cite; merge the two specs if they are
one concept; or move the statement to the higher spec. Naming a spec in plain
text to dodge the cycle is a workaround, not a fix, and it hides the defect
instead of repairing it.

Consistency matters more for an AI writer than for a human: a human can hold
two readings and ask which is meant, while an AI writer may quietly pick one
and implement it. A pair of specs that seem to conflict is a defect to fix, not
a subtlety to tolerate. The stakes are high because the spec is the
[authority](../principles.drift.md#specs_are_truth), and the writer is an
[AI that can err](../principles.drift.md#ai_writer_safety).

## specs_describe_current_state

A spec describes the system as it stands. It is a plain descriptor of the
current problem and the current solution, and it is not a history of how the
code arrived there, so a word such as "until now" or "previously" describes
something the reader did not ask about. The reason for a rule is different: a
reader needs to see the problem the rule answers, and that problem is a property
of the design as it is, so it is stated in the present like everything else.
