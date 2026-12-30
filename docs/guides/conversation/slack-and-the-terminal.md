---
id: slack-and-the-terminal
kind: guide
title: The conversation from Slack and on a terminal
covers:
    - internal/chat
    - internal/console
    - internal/slack
checked_at: a1689268b2dcb69be2709686a95de185418e7cf0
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
    at: 2026-12-08T15:18:46.162052Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5666, for document-5666.1 under the automatic approval policy
---

# The conversation from Slack and on a terminal

Part of: overview > conversations

For an operator typing in `yoyo chat` or talking to the Lead Product Manager
from Slack. It answers which keys do what, how a long paste and a reply as it is
written are shown, how colour and marks are used, and what a Slack thread is.

## The same conversation from Slack

`yoyo chat` is not the only way into it. Where the
[Slack sink](../slack/slack-steering.md#asking-the-app-directly) is running, @-mentioning the
app in its channel reaches the same Lead Product Manager, and the answer comes back in
the thread you asked in and in the Lead Product Manager's own name.

It is the same conversation and not a copy of one. There is one durable record
per agent, and the terminal and the channel are two clients of it: the provider
session is resumed rather than restarted, the turns accumulate on one record, and
a proposal put to you in one client is decided in the other — `y` typed in the
channel approves what `yoyo chat` offered you, because the harness carries out a
decision the same way whichever client it arrived through. So a question you
asked before you left your desk is answered from a phone, and what was said there
is in front of you when you open `yoyo chat` again.

What is exclusive is a turn, [as it is everywhere](the-other-agents.md#talking-to-the-other-agents),
and that is what the two rules around it are for. The channel takes the
conversation when you say something and gives it back as soon as the answer is
in hand — the same span your own window holds it for, so neither client is ever
locked out for longer than one turn, and a `yoyo chat` waiting at its prompt
holds nothing against the channel at all. Where another turn holds the
conversation when your message arrives — the channel answering something else,
your terminal answering, or the harness delivering something to it — the message
is queued rather than refused, and the thread says so. It is passed on as soon
as that turn ends, in the order such messages arrived, even if the Slack app
restarts in between; the thread is told when it has been, and the answer follows
there as usual. And the channel's wait is bounded, at ten minutes unless the
Lead Product Manager's `time_limits.slack_turn` says otherwise, after which the
thread is told what happened: the wait running out, or the provider's own
reason, which for an exhausted usage limit is that limit in its own words. A turn that steers work
can wait on capacity for hours, and that is a thing you choose at a terminal
rather than something a channel does to you while you watch a thread.

While the harness's state is being moved to the new home, every message to the
conversation from Slack is queued, even one that finds the conversation free,
and its thread is told that it is passed on once the move is done. Nothing
leaves the queue until the move has ended; then the queued messages are passed
on in the order they arrived, each thread is told the move has ended and its
message has been passed on, and the answer follows there as usual. A message
typed at `yoyo chat`, at the prompt or with `--message`, is not kept: it is
refused with one line saying the state is being moved and to send it again
after the move, and nothing is said to the Lead Product Manager. The
commands that only read, such as `/status`, `/show` and `/backlog`, go on
answering, and so do `/help`, `/terminal-setup`, `/wait`, `/exit` and `/quit`.
Every other command, such as `/work`, `/hold`, `/stop` or `/refresh`, starts
something or records it, so it is refused the same way and changes nothing.
Questions, proposals and documents waiting on your decision stay waiting, and an
open conversation puts them to you once the move has ended.

Two things do not go to the Lead Product Manager from there. Where things stand is
answered without a turn: `@yoyodyne status` is the read model's own four lines
rather than something the Lead Product Manager was asked for. And the commands above
are refused with where to type them: they are your authority carried out by the
harness, so `@yoyodyne /backlog` is answered rather than read out to the Lead Product
Manager as a sentence, and costs nothing. Talking to it at all is held to the
same `direct-work` grant a thread reply is, because it admits work, reorders the
queue, and spends your money.

## What the conversation looks like on a terminal

On a terminal, the line you are composing has a region of its own at the bottom
of the screen and everything the harness writes goes above it. A reply, a
proposal, or a run that finishes never lands in the middle of a half-typed
sentence: what you have typed stays exactly as it is, and you carry on from
where you were. The conversation is written into the terminal's ordinary output
rather than an alternate screen, so scrollback, selection and copying, and
resizing keep working on it as they would on any other command's output. Editing
what you are composing uses the keys a shell's own line editor does:

- the arrow keys, home and end, and Ctrl-A and Ctrl-E for the start and end;
- Option or Alt held with the left and right arrows, or Alt-B and Alt-F, to move
  a word at a time;
- backspace and delete, and backspace with Option or Alt held, or Ctrl-W, to
  delete the word before the cursor;
- Ctrl-U to delete everything before the cursor, and Ctrl-K everything after it
  to the end of its line, or the newline at the end of one;
- Ctrl-Y to put back what those last deleted. Several deletions in a row are put
  back together, and what you deleted from one message can be put into the next.

Any other key is ignored rather than typed into the message. Tab is ignored too,
except while the list of commands a slash opens is showing, where it completes
the marked name (see the commands above).

Up and down move between the lines of a message of more than one line. On its
first line, up brings back the message you sent before it, and each further
press goes one message further back; down comes forward again, and past the last
message you sent brings back what you were writing, exactly as you left it. A
message brought back this way is edited and sent like any other, and a change
you make to one and then move away from is not kept. What up brings back is what
you typed at the prompt in this conversation, including in an earlier `yoyo
chat` you have since left: those messages are read back from the conversation's
own record when it opens. A command such as `/backlog` is brought back too for as
long as the conversation stays open, but is not recorded, so it is not there once
you open it again; and neither is anything said to the role some other way, by a
scheduled pass, by Slack, or with `yoyo chat -m`. A conversation started with
`--new` starts with nothing to bring back.

Return sends the message, and shift-return puts a newline in it, so what you say
can be more than one line. Whether shift-return reaches yoyo at all is the
terminal's decision rather than yoyo's: in a terminal's legacy mode return and
shift-return are the same byte, and a key that silently does nothing is worse
than one you were never offered. So the terminal is asked when the conversation
opens — the kitty keyboard protocol, or xterm's modifyOtherKeys — and where it
answers, shift-return inserts a newline. Where it does not, **alt-return** does,
and so does **ending a line with a backslash**, which asks the terminal for
nothing at all and works on a redirected stream too. `/help` says which of these
this terminal supports rather than listing all of them at you. Where shift-return
is not reported, `/help` also names `/terminal-setup`, which sets the terminal
itself up so that shift-return sends what alt-return sends — escape, then
return — and so adds a new line whatever the terminal will report. It says which
terminal it found and what it is about to change before changing it. In iTerm2
it adds shift-return to the global key bindings (Settings, then Keys, then Key
Bindings), and iTerm2 has to be quit and opened again to use it; in VS Code
(and VS Code Insiders) it adds a keybinding to the editor's `keybindings.json`
that applies only while the terminal has the focus, and VS Code reads it at once.
Running it again changes nothing more, and a binding you already put on
shift-return is left alone. Terminal.app cannot be told what to send for
shift-return, so there, as on any terminal it does not know, it names the
terminal and the keys that work instead; in Terminal.app alt-return is option
and return once Use Option as Meta key is ticked under Settings, Profiles,
Keyboard. A terminal that already reports shift-return is told there is nothing
to change. The price of the
backslash is that a message ending in one cannot be typed: the backslash is what
carries the line on. What you compose is drawn in the same region, over as many
rows as it has lines, and reaches the Lead Product Manager with its lines where you
put them. A message with more lines than your window has rows is drawn as the
part of it that fits — the end of it, where you are typing, or wherever you have
moved the cursor to — because a region drawn past the top of the window could no
longer be erased without taking the conversation above it. Only the drawing is
bounded: the message you send is all of it.

A long paste is shown in the prompt as one line naming it, such as
`[Pasted text #1 +42 lines]`, rather than drawn in full; one that is a single
line of more than a thousand characters is named by its characters instead. A
paste of three lines or fewer is shown as it is. You can type before and after
the label, the cursor steps over it as one character, backspace removes it
whole, and Ctrl-U or Ctrl-W cut it like anything else, for Ctrl-Y to put back.
Two pastes in one message are numbered in the order they were pasted. Only the
drawing is shortened: the message sent, the one recorded in the conversation,
and the one written above the prompt once it is sent all carry the whole of
what was pasted, where the label stood.

Esc and Ctrl-C work as they do in Claude Code. While a turn is being answered,
Esc stops it and puts you back at the prompt with the conversation intact; the
conversation's record says you stopped it, nothing the Lead Product Manager
asked for after that is carried out, and anything it had already done is
reported as usual. Ctrl-C stops a turn the same way, except that where you
have started typing beside the turn it clears that first, as it does at any
prompt, and a second press stops the turn. At the prompt, Ctrl-C
clears what you are typing — Ctrl-Y puts it back — and on an empty prompt it
says that pressing it again ends the conversation; a second press within two
seconds does. Anything else you type while a turn is being answered goes into
the line under it, described below. Esc on its own is told apart from the keys whose
sequences begin with the same byte by waiting a tenth of a second for anything
to follow it, so over a very slow connection an arrow key can occasionally
arrive as Esc. Ctrl-C is read as a key only while yoyo is reading the keyboard
— at the prompt and while a turn is being answered — and the rest of the time it
interrupts as it always did, so a wait for another process to finish its turn
still ends on it.

While a turn is being answered, the line below the conversation says what it is
doing: a spinner, the phase it has reached, and how long you have been waiting.
The phases are read off the same event stream the turn is already recording —
your message going out, the model thinking, the model writing its reply, the
harness carrying out tracker actions it asked for — and a provider that is
refusing requests is named as exactly that, with the attempt it is on, because a
turn that is slow because the service or your account is declining work is
telling you something worth knowing. Nothing arriving for twenty seconds stops
the animation: the line then says how long it has been quiet, because a display
that keeps moving through a stall looks like progress, and looking like progress
is worse than saying nothing. It ends by naming the key that stops the turn,
`esc to stop`. It is drawn above the line you are typing and erased when there
is a reply to read, so it is never in your way and never in the scrollback.

The line you type in stays open under it the whole time, so you can write your
next message while the answer is still arriving. Return sends it, but not yet:
it is shown under the account of the turn as `waiting to send:` and goes as your
next message the moment the answer has arrived, after anything you are asked to
decide about that answer. Until then it is still yours. Up on an empty line takes
the last waiting message back into the line, where you can change it and send it
again, or empty it, which withdraws it. Several can wait at once and go in the
order you sent them, each as its own message. A message still waiting when the
conversation ends is left on screen marked `not sent:`. Stopping the turn with
Esc leaves what is waiting as it was, so it goes once the stop has been said. A
command typed while a
turn is being answered runs at once and answers above the line: `/hold` holds
intake, `/stop` stops the run, `/directive` is in force, and `/status` reads the
harness, there and then. What a command writes into this conversation's own log
— the entry saying it was done, and the note the Lead Product Manager is told on
its next turn — is written the moment the answer has arrived, because the turn
numbers the log's entries as they arrive and an entry slipped in beside it would
take a number the turn is about to use. Four commands wait with the messages
instead, and say so when you send them: `/refresh`, because it replaces the
picture the answer is being written from; `/wait`, because it would stop you
typing until the run finished; and `/exit` and `/quit`, which end the
conversation once the answer has arrived. This is a terminal's: a
conversation held over a stream reads your next line once the answer is written,
as it always has.

A horizontal rule separates your turn from the answer to it, and colour tells
apart the things you have to act on rather than read past: a question the
Lead Product Manager asks you is orange, and a proposal awaiting your decision and
the harness's own answer to a command each have a colour of their own. A
proposal is framed as a card so a batch of them reads as several things rather
than one wall of text; the frame is decoration exactly as the rule is, and where
decoration is suppressed the same card is its heading with the body indented
under it. The states work is in are coloured too, and the same way wherever they
appear — running blue, blocked orange, done green, failed red — so `/status` is
read down its aligned columns rather than picked out of ragged prose. So is what
a report or a concern is asking for: something already wrong is red and bold,
a risk that has not cost anything yet is orange, and a note is left plain,
because a listing where every line is coloured has no emphasis left for the line
that matters. That one carries a mark as well as a colour — `!!` at the left
margin for critical and `!` for warning, in the column before the identifier —
so the pile can be scanned down its margin, and so the distinction is the one
thing here that survives a terminal which cannot be dressed at all. A concern is
marked the same way, by kind: work the Lead Product Manager says would cut against a
goal is the critical one, and the two that are questions about incomplete goals
or about its own judgement are warnings. Colour is
an addition to the text and never what carries the meaning — the question still
ends in a question mark, the proposal still says what it is proposing, the group
still says "blocked (2)" in words — so a transcript with the escapes stripped
out loses the decoration and nothing else. `NO_COLOR`, a terminal that reports
itself as `dumb`, and output that is not a terminal each suppress all of it
together — the colour, the rules, the cards, the reply shown as it forms, the
milestones a run reports, the bell and window title, and the cost line — because
every one of them writes an escape or depends on there being a moment at which
something unprompted can be written, and somebody who asked for an undecorated
conversation asked for all of it.

Anywhere else the same conversation is an ordinary stream of text. A pipe, a
file, a redirected terminal, and a terminal that reports itself as `dumb` get no
cursor control, no colour, and no rules at all: the same lines in the same order
a redirected conversation has always had, plus each phase of a turn said once as
a line of its own, with nothing in it that a clock decided — there is nothing to
animate or erase on a stream, and a transcript whose contents depended on how
long the provider took would not be one you could compare against another. For
the same reason a stream is shown the reply when it is finished rather than as
it forms, and a run it started is not watched at all: a stream has no moment
where you are waiting with the screen to yourself, so anything written between
two lines that are already buffered would make what the transcript holds depend
on timing. None of this reaches the recorded reply, the event stream, or
`--json` — it is how the conversation is shown and nothing more, so what is
recorded is identical either way.
