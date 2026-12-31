---
id: deciding-from-the-dashboard-page
kind: guide
title: 'Deciding from the dashboard page: approving, declining and asking'
covers:
    - internal/dashboard/acts.go
    - internal/dashboard/token.go
    - internal/readmodel/decisions.go
checked_at: b35f6b71b59b9e36db705badde95b44ba0568118
built: built
parent: dashboard
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-29T14:11:14.909558Z
    reason: 'The guide to reading the dashboard page is about to be within a few hundred bytes of its size limit. Its largest section, on deciding from the page, moves here with its rules kept, checked against main at 5ebfc5d8f. Three things are corrected: every page carries the button for a different token, acts are refused while the state is being moved, and a document''s own page takes the same decisions. The old section is cut to a short pointer once this is on main.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-29T14:11:14.909558Z
    reason: confirmed by the harness in conversation chat-9d9484cd7aea0c4b6a0840a04d6c2330, turn 87, for document-87.1 under the automatic approval policy
---
Part of: overview > dashboard

This guide is for an operator who wants to approve, decline, answer, or ask about something on the dashboard rather than at the command line. It answers which decisions the page puts to you, what each button does and how it is recorded, how a document is decided only as you saw it, how to set up a token of your own, which grant each decision needs, and what the page refuses. What the rest of the main page shows is in [reading the dashboard page](reading-the-dashboard-page.md), and starting the dashboard is in [running the dashboard](running-the-dashboard.md).

## What the page puts to you

What the attention line names as yours, and a verb approves, declines, or
answers, is put to you on the page one thing at a time. Who owns each entry is
the line's answer and never the page's: the page lists only the line's own
entries that are waiting on you, opened into the records they carry. Today there
are three kinds:

- **A document waiting for your approval.** A document an owning role wrote in
  its conversation, under an approval policy that is not automatic, waits there
  until somebody approves or declines it, and the line carries it as a
  `document-approval` entry: `document document-41.1, a revision of
  v1-non-goals ("V1 non-goals") written by the Lead Product Manager in
  conversation chat-…, waits for the operator's approval, since …`, under
  `Needs a human` on `yoyo status` as well as on the page. Where the ownership
  registry says it waits on you — a document that states the product's
  intent: the brief, the goals, the non-goals, the operating rules — it is on
  the page's list. It is decided by `yoyo chat --message "approve
  document-41.1"` (`yoyo agent chat <agent> --message` for another agent's),
  which the page's buttons carry out.
- **A change proposed to a document**, where the line names you: a change to
  the brief or the goals that changes their intent or does not say. It is
  decided by `yoyo amendment approve` and `decline`, and where its owner
  argued it on a recurring pass the page shows what the owner recommended.
- **A question a role stopped to ask you**, a `concern` on the line. It is
  answered rather than approved or declined, so the pop-up offers the answers
  the role listed and a box for your own words
  ([answering a question](#answering-a-question)).

Where one of the product's documents waits for you, the entry's reason names
the document — "a change to the operating rules that the Lead Product Manager
could not approve as consistent with intent, so it waits for the operator to
decide" — rather than calling every one a change to the fundamental goals.

These are not on the page's list:

- A document waiting only because its kind's approval setting asks for a
  person stays on the line as its owning role's.
- A document confirmed for publication, or held for sending, is not waiting on
  anybody's approval, so it is not on the line either, except that one
  confirmed and waiting for a person to put it in place is on the line.
- A revision the harness holds back while another copy of the same document is
  still being published is confirmed, or put to you, once that copy lands or is
  handed back. A revision the Lead Product Manager marked consistent with
  intent is then approved as hers.
- An ordinary proposed change is the owning role's to move, as its entry on the
  line says.
- Work an agent proposed in a conversation is not on the line naming you.
- Anything on the line that no verb approves, declines, or answers — a hold, a
  directive, a step only a person can take — stays where it was.

The standing carries the list under `standing.operator_decisions`, read from
the same derivation the line is built from, and while anything is on it
Waiting on you offers a button that opens the window on it.

## Reading a decision and deciding it

That button opens a pop-up headed by what sort of decision it is, with
`1 of 3` and when the standing was read under the heading, and the decision
whole under it: what it is, then [what changes, its before and after, what
approving and declining lead to, and why it is
yours](what-waits-on-you.md#what-each-decision-says), then the document or the
work, the change, or the whole document, why, why it waits
on you where the proposal says, what the owning role recommended where it
argued about a proposed change, who raised it, the authority it is decided
under, and its id. **Previous** and **Next** move between them. Each of these
decisions on the summary's **Needs your decision** also carries **Read it whole
and decide**, which opens the pop-up at it, so the whole text is a press away
without `yoyo chat`. Under them:

- **Approve** decides it at once, with one press.
- **Decline** asks for a reason and declines it with **Decline it**. The
  pop-up asks for the reason as optional where the record takes a decline
  without one; a proposed change's record keeps why it was turned down and
  refuses a decline without one, so for those the pop-up says the reason is
  needed beside the box, and the refusal says so if it is left empty.
- **Ask first** asks for your question and sends it with **Send the
  question** to the conversation of the role that raised the decision, as
  `yoyo agent chat <agent> --message` would — or to the Lead Product Manager's
  where that role has no conversation here — naming what it is about, and
  decides nothing. The answer takes a turn, so it is sent in the background:
  what comes back at once says whose conversation it went to and the command
  that reads the answer there, and the decision stays where it was.

While a press is being sent, the buttons of that decision are off, dashed and
grey, and the one you pressed says **(sending…)** after its words. Pressing
again sends nothing more. Where it was refused, or it is not known whether it
was taken, the buttons come back and what you wrote is still there. Another
decision opened meanwhile has working buttons of its own. Opening the first one
again still shows it being sent, or says how a press the window had left came
out.

What came of each press is said at the foot of the window, in the verb's own
words, and says whether it was recorded. A decision carried out leaves the list
at once. The line stays when the page reads again, and beside the words saying
that nothing else waits after the last decision, until you close the window or
take another act.

## What you type is kept

A reason, a question or an answer you have begun is kept in this browser, for
that decision alone, whether it is about a document, a proposed change or a
role's question. It is still there after a press that failed, after the page
reads again, after you close the window, and after a reload, and the box it was
in opens again. It goes once what you sent was taken, or once the decision no
longer waits.

The page reads what waits on you every ten seconds, and never closes the window
or moves you in it. Two things it says while a decision is open:

- **The text changed.** The new text takes the place of the old, what you wrote
  stays, and nothing is sent until you press again.
- **It no longer waits**, because it was decided or answered somewhere else, or
  withdrawn. It stays open with its buttons off, and what you wrote stays until
  you leave it. Nothing was sent.

## Answering a question

**Answer it** on a question's entry in Waiting on you opens the window on it,
and so does the button that opens the window on the list. The window shows the
question, the role that asks it, what it is about, the work item it names where
it names one, since when it has waited, what your answer lets go ahead, and why
it asks. Under them:

- **Your answer** lists the answers the role offered. Choose one.
- **Your own words** is always there. Writing in it chooses *In my own words*.
  A number typed alone that matches an offered answer chooses that answer, as it
  does at the command line.
- A line under the box says what will be sent, such as `This sends answer 2:
  “Leave it out of scope”.` Read it before you press.
- **Send this answer** sends it, with one press. Pressed with nothing chosen or
  written, it says so and sends nothing.
- **Ask first** asks the role about the question, and leaves the question open.

The role is given your answer as your own words, by the same code and with the
same record as `yoyo chat --message "answer c3.1 …"`, which also records that it
was given on the dashboard. An answer starts no turn: the role is told at its
next turn, and nothing changes until then. The window says what you answered and
that this is what happens next. The question stays in view until you move on or
close the window, and is gone the next time you open it.

An answer is refused, with nothing sent, where the question was already
answered, where it reads differently from what the page showed, or where the
role's conversation is taking a turn: send it again once the turn has ended. It
never reaches the role twice.

Where your token may not answer, the window shows the question and its choices
with what is needed: your own dashboard token, and permission to decide what the
product is for, which is the `own-intent` grant. It shows no button that would
be refused. On a document's own page a question can be asked about, and is
answered from the main page.

A document's own page takes the same decisions, by the same rules, from
[its list of what waits on you](reading-a-document-page.md#what-waits-on-you).
That page also sends questions about one passage, and edits to it, which decide
nothing and need the `own-intent` grant, and records [your judgment of whether a
passage holds](reading-a-document-page.md#whether-a-passage-has-been-checked), as
`yoyo document judge` does.

## When the answer is lost

The dashboard can take what you sent and stop before it answers. The page then
says that it is not known whether it was taken, and what it knows of why. It
says that nothing was done only where the dashboard gave a refusal with its
reason. What you wrote stays in its box either way.

- **After a decision or an answer**, the page reads the list of what waits on
  you again. One that was recorded leaves the list. One still there can be taken
  again, because a decision already taken is refused.
- **After a question**, look in the conversation it was put to before you send
  it again. The page names the command that shows it: `yoyo chat` for the Lead
  Product Manager's, or `yoyo agent chat <agent>` for another role's.
- **After a judgment of a passage**, open the panel saying how it is checked
  again. It shows the judgment if it was recorded.

## How a decision is recorded

A decision is recorded exactly as the verb typed at the command line records
it, as the operator's: the amendment log's decision by the operator under the
owner's authority, or, for a document, the conversation's own record of the
approval, which records your approval in the document. Nothing the page does is
something the command line cannot.

An approved document then goes where the same approval at the command line
sends it. Where a reviewed run can carry it, the page starts that run straight
away, as `yoyo chat --message "approve …"` does, and says so: nothing is written
into your checkout, `yoyo status` shows the run until it merges, and the owning
role's conversation says how it went. Where no run can carry it, the approval
writes it into the checkout. The run takes as long as its checks and review do,
so the page does not wait for it, and the conversation stays held until it has
finished. A document whose conversation is taking a turn right now is refused
with the reason, saying to decide again once the turn has ended, rather than
holding the page for minutes.

## A decision is taken only as the page showed it

Every decision and answer carries a digest of the text shown, and is refused
where what waits now reads differently.

A document's number, such as `document-1.1`, is unique only among the documents
one conversation holds, so the number alone could name a document you never saw.
A new conversation started with `--new` takes over the documents still waiting,
each under the number and the conversation it was written in, so a decision
sent from a page that showed one before the change still reaches it. **Approve** and **Decline** on a document send the conversation it was shown
from and the digest, beside its number. A question's number is the same kind, so
an answer sends both too. When a poll finds a
different document waiting under the same number, from a new conversation or
with other text, the pop-up is redrawn with what now waits, so what you press is
what you read. And an act sent from a view that was already out of date is
refused, naming which of the two changed and saying to look at the document
again, with nothing decided, nothing written, and nothing sent to a reviewed
run. The conversation checks this again while it holds its record, so a document
that changed between the page's check and the decision is refused the same way.

## Setting up a token of your own

**Only a person acts, never a token.** The token the dashboard prints or reads
from `services.dashboard.token` reads everything and resolves to nobody, so a
tab holding it is told, when the pop-up opens, that it reads only, and every
act from it is refused in words that name the act you tried, such as
"cannot approve", say it needs your own dashboard token, and say what to do
rather than naming a configuration key. Judging a passage and asking about one
are refused the same way. Beside that reason, and beside any refusal
the token caused — a person without the grant included — the pop-up offers
**Use a different token**, which clears the stored token and asks for
another. Every page of the dashboard carries the same button in its header
whenever it holds a token, so switching never waits for a refusal. The token
entered is stored in place of the old one, and every request from then on
carries it.

To act, bind a token of your own in the configuration's
[operators mapping](configuration/agents.md#operators). Your entry there needs
three things:

- `git_email`, the address you commit with;
- `dashboard_token`, which says where your token is kept and is one of two
  words, `keychain` or `file`; it is never the token itself;
- `grants`, the list of what you may decide: `own-intent`, `direct-work` and
  `decide-amendments` for an operator who decides everything the page offers.

Then put the token where that word says:

- For `keychain`, paste the token into its file, readable by you alone:
  `(umask 077 && mkdir -p <state root>/services/secrets && cat >
  <state root>/services/secrets/yoyo-dashboard.<product id>.<name>)`.
- For `file` there is nothing to do. Where
  `<state root>/services/dashboard-<product id>/dashboard.<name>.token`, in the
  harness's services folder, is not there, the dashboard creates it with a
  fresh token, readable and writable by the user the harness runs as alone, and
  says in its log where it is; paste the token in that file into the page. A
  token file that is there is never replaced or rotated, so one you wrote
  yourself is the one read.

`yoyo dashboard` reads each person's token as it starts and says, in a line per
person, which were bound and which could not be read, with the command that
stores a missing one. It reads them all again every ten seconds while it runs,
so a token stored after it started is accepted and one changed or removed is
refused without a restart ([who the dashboard accepts is applied while it
runs](running-the-dashboard.md#the-dashboard-under-the-product)).

A token shorter than sixty-four characters, the shared token itself, or a token
two people bound binds nobody. For now only the operator binds a token: a
`dashboard_token` on the entry of anybody who does not hold `own-intent`, which
one human at most may hold, is refused when the configuration loads.

Sign in on the page with your own token and the pop-up says the session is
yours. Your token reads everything the shared one does, travels only as a
bearer header, and pays the same cost of being sent over plain HTTP. A
configuration carrying `dashboard_token` or `decide-amendments` is refused whole
by a build from before them, so every running part of the product needs
restarting onto a build that has them; `yoyo config validate` and `yoyo doctor`
name any that cannot read it.

## Which grant each decision needs

A person acts only where they hold the grant the decision needs:

- `own-intent` for a document, proposed work, a role's question, or a judgment of
  whether a document's passage holds;
- `decide-amendments` for a proposed change, with `own-intent` beside it for a
  change to a document the Lead Product Manager owns.

Asking first is held to the same grant as deciding, because it is the first
half of deciding. A person without it is refused in words that say which
permission is missing and what to do, and not the grant's name:

- `own-intent` reads as permission to decide what this product is for;
- `decide-amendments` reads as permission to decide changes proposed to this
  product's documents.

## What the page refuses

Each of these is refused with a one-line reason, carries the content security
policy, reflects nothing of the request, and does nothing:

- an act from a session with no token, or one nobody bound, or from the shared
  token;
- an act by a person without the grant;
- any act while the harness's state is being moved to its new home, or while
  whether it is being moved cannot be read; the refusal says to try again after
  the move, or in a few minutes;
- an act on a decision no longer waiting, decided since the page last read, or
  on a proposed change the line gives to its owning role, as not waiting on you;
- a judgment of evidence the document no longer names, of a passage whose words
  changed since the page showed them, or without your own words;
- an act on a document or a question no longer waiting under the conversation it
  was shown from, or an act on anything whose text changed since the page showed
  it, or sent without the digest, and the conversation where there is one, that
  it was shown with;
- an empty answer, an answer to anything but a question, or an approve or
  decline of a question;
- an act of a kind, a verdict, or a field the page does not take, or sent as
  anything but JSON;
- an act sent to any other path, or with any method but `POST` to
  `/api/acts/decide` and `/api/acts/ask`;
- an act from a foreign `Host` or `Origin`.

The rest of what a person does at the command line — releasing intake,
resuming, resolving a directive, recording a step only a person takes,
activating a role — is still to come to the page, each as an item of its own.
