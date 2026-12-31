---
id: proposals-and-the-backlog
kind: guide
title: Proposals, and keeping the backlog true
covers:
    - internal/chat
    - internal/admission
    - internal/backlogrepair
checked_at: 05873d5efb9b8eb2d99bc251f31bb0408c57d626
built: built
parent: conversations
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-06T23:30:00Z
    reason: moved from docs/conversation.md into the guides folder and split by reader, so no file is over about 60 KB
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:41:17.438807Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5674, for document-5674.1 under the automatic approval policy
---

# Proposals, and keeping the backlog true

Part of: overview > conversations

For an operator deciding what the Lead Product Manager proposes. It answers how
a proposal reaches you and how you decide it, how backlog state that stopped
being true is repaired, and how to ask one question without opening a
conversation.

## Proposals, and deciding them

The Lead Product Manager can propose a Beads work item instead of creating one, when
the decision is yours rather than its. What becomes of a proposal is
[`approvals.work_items`](../configuration/goals.md#what-reaches-the-queue) to decide,
and until you say otherwise every one of them is put to you: shown as a numbered
card with its reasoning, and created only after an answer that approves it by
name. A proposal you left undecided is named when the conversation ends, and a
created item records the conversation, the turn, and the rationale it came from.
A proposal the harness cannot read is reported and the conversation carries on.

**The Lead Product Manager can take back a proposal of her own.** Until you
decide one, a proposal she made is hers to withdraw, with the `withdraw` tracker
action naming it exactly as it was listed and saying why:

```text
{"action":"withdraw","proposal":"4.1","reason":"the admission was mine to make; the duplicate guard's fallback proposed it"}
```

**A single message decides a proposal too, and it is the same decision.** A
`--message` invocation has nobody standing at a prompt, so it creates nothing and
prints what is awaiting you, named by its own identifier; the next message
decides it. `yoyo chat --message "approve 3.1"` creates the item, and
`yoyo chat --message "decline 3.1 <reason>"` turns it down with your words kept
as the reason. A bare `y` works where exactly one proposal is waiting and no
question is, which is the same rule a prompt answers by; with a question waiting
beside it the `y` is refused with both named, because
[a message answers a question by naming it](#answering-a-question-from-a-single-message)
and must never answer one thing by deciding another. A document the
conversation wrote and whose policy requires your confirmation is decided the
same way and only by name —
`approve document-4.1`, `decline document-4.1 <reason>` — and a bare `y` never
decides one; see [writing a document from a
conversation](../documents/writing-a-document.md).

**Two shapes decide, and everything else is speech.** A message decides when it
names a proposal by its identifier — `approve 3.1`, `decline 3.1 too vague` —
or when it is nothing but decision words: `y`, `no`, `decline all`, `approve 1,3`.
A bare `y` or `no` decides only where exactly one proposal is waiting; with
several waiting it is refused, and nothing is declined that you did not name.
Anything else is said to the Lead Product Manager and leaves every proposal exactly
where it was, including a reply that happens to open with one of those words:
`no, let's look at the resolver instead` is a sentence, not a decline. That is
narrower than the prompt, deliberately. A prompt has just asked you, so the words
after your verb can only be about the question; a message has not, and the
proposal it would decide may be hours and several messages old. `decline 2 too
vague` is speech for the same reason — a bare number is a position in a listing
rather than a name, so name the proposal to decline it with a reason. An
undecided proposal outlives the process that proposed it, so the invocation that
made it and the one that decides it are two different commands, hours apart if
you like.

**Set `work_items: automatic` to move that approval up to your goals** — approve
what the product should do, then watch it happen. Work that traces to a goal you
approved then goes into the queue without asking you, and you are told afterwards
what went in, with the goal that let it through. It holds only where the goal
actually resolves and the document stating it is approved as it now stands, so a
project that has just opted in still asks about everything until its first
`yoyo artifact approve`. Everything short of that is still put to you, with why
you are being asked printed on the card. A created item records which of the two
it was, because an item claiming an approval you never gave is the one record
this arrangement cannot afford.

**Or keep your approval and carve one class out of it.**
[`approvals.work_item_exemptions`](../configuration/goals.md#what-reaches-the-queue)
lists classes of work the approval of each item is not asking about, and there is one:
`diagnosis`, work that only reads what is already there and produces findings
rather than a change. It is empty until you write it, the Lead Product Manager is told
about a class only where you have exempted it, and work admitted under one still
names a goal the repository records. It is for the operator who wants to be asked
before the product changes and does not want to be asked before something counts
what is already in the repository. It narrows that per-item question and nothing
else: under `work_items: automatic` there is no per-item question left to narrow,
so an exempt class is admitted on the approved goal every other item is admitted
on.

Proposals are put to you one at a time, in order, each as its own question. The
header says how many are waiting, and each card is followed by what deciding it
unblocks and a question that says where it stands among them:

```text
The Lead Product Manager proposes 2 work item(s), asked one at a time. Nothing is created unless you approve it.

╭─ 1 · proposal 4.1 · Pause on a usage limit ───────────────────────────────────
│ Wait for the limit to reset and resume the same run.
│ why: you said capacity is not failure.
│ goal: run development nearly autonomously.
╰──────────────────────────────────────────────────────────────────────────────
Approving proposal 4.1 creates the work item "Pause on a usage limit", so it can be started; declining it records why, and nothing is created.
create 4.1 (1 of 2)? [y approves it; n <reason> declines it; ask <question> asks the Lead Product Manager about it first; anything else leaves it waiting]
```

One answer decides the one proposal it was asked about, and nothing else:

- **`y`, `yes` or `approve`** creates it. The approval is recorded before the
  creation it authorized.
- **`n`, `no` or `decline`, with your reason after it if you like,** turns it
  down. The record keeps the whole of what you typed as the reason, down to the
  word you turned it down with.
- **`ask` followed by your question, or anything ending in a question mark,**
  decides nothing. The asking stops there, your question is the next thing said
  to the role that made the proposal, naming the proposal and saying it is still
  undecided, and once it has answered that proposal and every one after it are
  put to you again, in order.
- **Anything else, including an empty answer,** decides nothing either. The
  proposal is left waiting, nothing is approved or declined, the harness says
  so, and it is put to you again after your next message. An answer the harness
  does not recognise never declines anything.

The one thing not put to you again is a proposal the tracker refused to create:
it stays undecided and is named when the conversation ends, because asking you
the same question until the tracker recovers is not asking you anything.

Work reaches the queue only with a goal named against it, and the goal has to be
one you approved. Every proposal, and every item the Lead Product Manager admits
itself where [`approvals.work_items`](../configuration/goals.md#what-reaches-the-queue)
lets it, says which goal it serves in the words your goals document states it in;
the harness resolves that against the goals it reads from `docs/product` and
refuses an admission — or a proposal, before you are asked about it — that names
anything they do not state. So what an item says it is for is checked rather
than asserted, and the check is on the goal rather than on the fact that a
sentence was typed into the field. Wording is compared with case, spacing, and
trailing punctuation folded; nothing else is guessed at, so a paraphrase is
refused with the goals named rather than accepted as near enough. What a
proposal is placed against is checked the same way: a parent or dependency the
tracker does not hold proposes nothing at all, rather than becoming an approval
that fails after you have given it.

```text
{"action":"create","kind":"bug","title":"…","description":"…","goal":"…","reason":"…"}
{"action":"update","id":"…","kind":"feature","reason":"…"}
{"items":[{"kind":"feature","title":"…","description":"…","goal":"…","rationale":"…"}]}
```

### Backlog state that has stopped being true

Three things about admitted work go stale on their own, and correcting them is
the Lead Product Manager's rather than a person's. A status is written when work stops
and is never rewritten when what stopped it clears, so an item whose blocker
landed reads as blocked forever. A dependency records that one item waits for
another and goes on recording it after that other item closes. And an attribution
stops resolving: an item that recorded its goal in the document's words rather
than by [the goal's identity](../documents/goals-and-staleness.md#goals-and-what-work-serves-them) names
words nobody states once the document is reworded, an item whose goal was retired
or removed names a goal that is no longer active whichever way it named it, and an
item whose notes were replaced carries nothing where the tracker witnesses that
it once did. Re-wording a goal an item named by its identity is deliberately not
among them — leaving that item attributed is what the identity is for — so what
is corrected here is the attribution the goals cannot resolve rather than every
item an amendment touched. None of them is a decision anybody owes, and every one
of them used to wait for somebody to notice.

`repair` corrects one of the three, and `state` says which: `status` clears a
blocked status where every link the item records is one the tracker says is
finished, `dependency` retires a link on work the tracker holds as closed, and
`attribution` re-attributes an item whose recorded goal no longer resolves. The
staleness is the harness's judgement rather than the Lead Product Manager's assertion
— it reads the item, the admitted queue, the goals, and the work behind any link
the queue does not account for, all as the act runs, and refuses the correction
where they still say the old state is right, so a repair asked for over a listing
that has moved changes nothing. Absence is never the evidence: the admitted work
is what is open and what is blocked, so a blocker a run is working on right now
is in neither listing, and a status is not cleared because a link's item could
not be found. A goal a re-attribution names is resolved against the goals before
anything is written, exactly as an admission's is. Each act records on the item what was changed, what made the old state
stale, and the reason given, and a survey lists what is stale alongside the queue
so the pass that corrects it is the pass that was already looking.

None of this takes work out of the backlog. A repair is state hygiene and never a
decision: work that should leave is closed or retired in the open, exactly as
before.

An item also carries the tracker's own labels, and they are how an admission
practice is written where it can be checked. Under the reliability directive,
every item admitted under it, every bug, and every stall or mistake fix carries
a `reliability` label, and a
[developer slot that prefers the label](../configuration/scheduling.md#a-developer-slot-that-prefers-a-label)
pulls that work first. `labels` on a creation applies them in the same write as
the admission, so the item never exists unlabelled, and `label` puts one on an
item already in the queue with `add` or takes one off with `remove`, one label
per action, with the reason recorded on the item. A child created under a
labelled parent inherits the parent's labels.

An item also says whether it is to be started at all. Work you still want and do
not want picked up yet — deferred by a scope decision, waiting on something
outside the harness — is **parked**, with `park`, and the reason you give is what
the item then says about itself. A parked item keeps its place in your order and
is never selected however far the queue drains; it is listed as parked wherever
the queue is shown, so you can see what you parked rather than inferring it; and
`unpark` puts it back. `parked` on a creation admits work already parked, which
matters because a creation's identifier does not reach the Lead Product Manager until
its next turn.

Work it will not attach to a goal is not proposed and not quietly dropped
either — it stops and asks you, and the three cases stay apart because you
answer them differently. Work it can find no goal for is usually a sign the
goals are incomplete, so it asks which goal it should serve. Work that would cut
against a goal is a conflict it puts to you rather than proposing with a caveat.
Work that fits the goals as written and that it judges to be against what the
product is for is an opinion it states and can be wrong about, because you can
overrule an opinion it voiced and cannot overrule one it kept to itself. Each
question waits for your answer before the conversation moves on, what you say
reaches it on your next message, and a question you leave unanswered is named
when the conversation ends rather than passing for agreement.

A conflict or a judgement names the goal it is about, and that goal is checked
before you are asked anything. The Lead Product Manager names it the way it
names the goal work serves: by its identifier, such as `[nearly-autonomous]`,
or in the full words its goals document states it in, on one line of at most
400 bytes, which is the bound a goal named by its words is held to. A question
naming a goal the goals documents do not state never reaches you: the harness
refuses the whole concern block, hands the refusal back to the Lead Product
Manager saying which goal it could not find, and carries out the rest of the
reply, so it can raise the question again naming the goal as it is recorded.

A question may also name the one work item it is about. That is the only thing
that ties it to the item: nothing reads an item out of the question's words. A
question naming an item the tracker does not hold is refused and handed back the
same way.

Where the answer is one of a few, the question arrives as those few. The answers
are listed under it and you pick one with the cursor keys, and the last of them
is always your own words — for the answer nobody listed, or for the question you
want to ask back. Where the terminal cannot do better, which is a pipe, a
redirected conversation, and anything that reports itself as `dumb`, the same
answers are the same numbered list and you type the number instead of moving a
marker; typing anything else there is that answer, so a numbered prompt never
costs you a sentence you had already written. What is recorded either way is the
answer itself, in the words it was offered in, and that is what reaches the
Lead Product Manager. Offering answers never narrows what you may say, which is why
your own words are on every list there is. `--message` has nobody standing at a
prompt, so it prints the questions with the answers that were on offer, named by
their own identifiers, and proposes nothing; the answer arrives as its own
message.

### Answering a question from a single message

A question outlives the process that asked it, exactly as a proposal does, so
the invocation that
raised it and the one that answers it are two different commands.
`yoyo chat --message "answer c3.1 the goal stands"` answers concern `c3.1` with
your words, and `yoyo chat --message "answer c3.1 2"` answers it with the second
of the answers it offered, recorded in the words it was offered in; the
`answer` in front is optional, because the identifier is the thing nobody types
by accident. A bare `yes` or `no` answers the question where it is the only
thing the conversation is waiting on, which is the same rule a lone proposal is
approved by. Anything else is said to the Lead Product Manager and leaves the
question open, so a sentence about the question reaches it as a sentence and
the question is still listed for you to answer. The dashboard takes the same
answers [from its page](../deciding-from-the-dashboard-page.md#answering-a-question).

What a message must never do is answer one thing by deciding another. A
question and a proposal can be waiting at the same time — a turn can raise a
concern and propose an item in the same breath. So when a question is waiting and more than one thing is, a message that
names nothing is refused with the list of what is waiting and how to name each
— `answer c3.1 …` for the question, `approve 3.1` or `decline 3.1 …` for the
proposal — and is applied to none of them and said to nobody. Naming what you
mean is what gets through: `answer c3.1 …` answers the question with the
proposal left exactly where it was, and `approve 3.1` decides the proposal with
the question still open. A batch of proposals with no question beside it keeps
the grammar below, since `decline all` and `approve 1,3` can only be about
proposals.

An interactive `yoyo chat` puts a question still waiting from an earlier
process to you as it opens, before anything else, for the reason it puts an
undecided proposal: a question nobody was ever shown would otherwise be named
as unanswered at the end of a conversation it was never asked in.
