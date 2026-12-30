---
id: what-the-reviewer-is-shown
kind: guide
title: What the reviewer is shown, and how its verdict is read
covers:
    - internal/review
    - internal/shadow
checked_at: 43885e2159413bc60849b6c9f4e31d1bf5550ff0
built: built
parent: independent-review
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:42:00.171026Z
    reason: 'Checked against the one landing since the guide was last checked (770a90da, December 25 at 14:39 PST, the agent tools key, yoyodyne-ifd.434.7): a reviewer is now told how to file a report only where it holds the reporting tool. The branch review section said what the reviewer noticed is always collected; it now says when it is not, and links to where the setting is described. Nothing else in the guide changed.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-26T07:42:00.171026Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7219, for document-7219.1 under the automatic approval policy
---
# What the reviewer is shown, and how its verdict is read

Part of: overview > independent-review

This guide is for an operator who wants to know what a change's independent reviewer judges and why a verdict came out as it did: the evidence it is handed beside the patch, how the patch is bounded and what it says about the files it leaves out, how its reply is read as a verdict, how a whole branch is reviewed with `yoyo review`, and how one reviewer is measured against another. What follows a verdict is in [how a run carries an approved item](running-an-item.md) and [landing an approved change](landing-a-change.md).

An independent reviewer —
its own provider invocation, which only reads and changes nothing — judges the change against
the work item, its design guidance and acceptance criteria, the goal it serves,
the relevant goals recorded on the item, the standing goals stated in the
delivered product intent, the invariants
delivered with it, and the check results. Every change is held to the standing
set whichever goal its item serves. A change that breaks a standing goal is
refused with a major finding naming the goal and the place it is broken, so the
developer repairs it within the item's grant; meeting the item's criteria does
not excuse the violation. The review summary names which standing goals were
checked and any evidence limitation. The change it is shown is measured
against the commit the run was cut from rather than against what happens to be
uncommitted, so work an earlier attempt already made — every attempt is
committed by the harness before the checks run, whether or not the run
publishes — is in the patch it judges. The evidence says that rather than
leaving it to be worked out: it names the base commit the
change is measured against and lists the commits already made for it, so a
reviewer never has to guess whether a branch's committed work is inside the
patch or behind it. The one
emptiness that follows from the same measurement is stated too: a
worktree carrying commits whose combined effect on the base is nothing is a
change made and then undone, and the evidence says so and lists them, because a
reviewer told only that the patch is empty concludes the harness lost the
evidence.

**Each check result carries what the check printed, not only whether it
passed.** Beside every check's pass or fail the reviewer is shown the last 4 KiB
of each of its streams, cut at a line, and every line of its retained output
containing something the item's done-conditions quote — the text between
backticks or quotation marks in the description's "Done means" paragraphs and
in the acceptance criteria, at most sixteen of them, compared with whitespace
collapsed so a quoted `=== RUN TestX` finds Go's `=== RUN   TestX`. Those lines
are at most forty per check and 512 bytes each, and a quoted pattern no line
contains is said to be absent rather than left out. Every quotation says it is
the check's own output and untrusted, because a check runs the change's code and
what it prints is the change's to choose; and every one that was cut says the
bound that cut it and that the whole is in the run's event log, which keeps
every line every check printed. A pass alone could not answer a criterion like
"the run quotes the test's run line". The check results together — the forge's,
this machine's, the run's record of checks that passed, the tests that failed
and then passed, and the environments' results — are held to the 64 KiB of the
review kept for them: past it the quoted output is left out oldest check first,
every check's command and result still shown, and each cut says how much it left
out and where the whole is ([checks and review
limits](../checks-and-review-limits.md#the-whole-copy-is-measured-before-the-checks)).

**A condition asking for a whole test suite to pass is met by the forge's or the
harness's own result**, and never by a run of the developer's. The reviewer is
told so above the evidence, with what runs on the change's commit, and says a
result that is not in yet is not in yet rather than counting it for or against
the change. [What meets such a
condition](../configuration/where-checks-run.md#what-meets-a-condition-that-asks-for-a-whole-suite-to-pass)
is the whole of the reading.

**What a reviewer is shown for a continued run** — a repair round, a grant
carried out on a preserved worktree, a run picked up after its process died —
is therefore the branch's whole diff against the run's recorded base, never the
tail above the commits earlier attempts made. A 3,000-line README reduction the
first attempt committed is in the patch the fourth review judges, whole, beside
whatever that round changed. The evidence names the base and the tip it was read
at — the commit the run was cut from and the branch's HEAD at the review, with
the uncommitted worktree above it — and the run's record and the item's notes
carry the same two commits as `review_base_commit` and `review_head_commit`
beside the reviewer's session and verdict, so what any verdict was judged
against reads back as two commits rather than being reconstructed from a patch
byte count. What is stated here is what a reviewer is actually
shown, so a verdict that says it covered less than the item asked for is a finding about the reviewer rather than
about the evidence.

**A file the item references is shown to the reviewer as that same base holds
it**, and its heading names the commit — `## Referenced file: docs/guide.md (at
base commit <id>)`, the same label on an excerpt and on a reference stated as
left out. The developer's context reads those files from the checkout when the
item is claimed, which is the base then; by the time a review is asked for,
anything else promoted meanwhile has moved the checkout on, and a document read
there beside a patch measured against the older base makes a correct change read
as a divergent one. The reviewer is told to judge against the labelled
copy and not to report a difference from a later revision it may know of. A path
the base does not hold — a document the change itself creates — is not carried as
a reference at the base commit; it can still appear in the patch and in the
candidate content described next.

Product intent is discovered by listing only the product specification folder
at the base commit (and the companion intent repository's folder where the
project configures one), as well as read at that commit, in both per-item and
branch reviews. The folder listing has no size limit, so a repository whose
whole listing is larger than the bound shown to a reviewer is reviewed exactly
as a small one is, and a candidate that adds files is never refused for the
repository's size. A goals document removed or renamed in the current checkout
still supplies the standing set. If the folder cannot be read whole, review
stops before invoking the reviewer and names the product folder that could not
be read; a partial listing cannot establish the whole set of documents.

**Repository evidence also names what the reviewed commit holds.** A committed
tree listing includes unchanged files and binary assets, so a path omitted from
the patch is not mistaken for a missing file. It is bounded to 20,000 paths and
128 KiB of quoted paths. Any cut is stated with a count, and a partial listing
proves presence only. Every finding claiming a repository path is missing names
it in `absent`; the harness normalizes that path and rejects the verdict if the
presence evidence contradicts it or either listing is incomplete. The change
listing also accounts for uncommitted additions and deletions; new-file,
omission, removal, and whole-content evidence is checked alongside it. A complete
HEAD listing cannot prove a path absent from a worktree whose changed-file listing
was cut, because an unlisted uncommitted addition may hold it. This check covers
the structured field;
the contract requires it for absence claims written in a finding's prose.

Whole text at the reviewed commit is supplied separately from references at the
base commit, for literal counts and content claims that a patch cannot settle.
Files cited by the acceptance criteria come first, followed by other item
references, then other changed files. Citations are matched against the committed
listing, so unchanged extensionless sources such as `Makefile`, `Dockerfile`,
`LICENSE`, and scripts/check are included too. A file the item names without
its folder, such as `store.go`, is looked for in the folders the item's other
paths name and then in the folders the change touches, and read from there; one
found in none of them is named to the reviewer as not found, with where it was
looked for. Up to 32 files share a 64 KiB content
budget. Each supplied file is whole and labelled with its commit; unreadable,
binary, oversized, and excluded content is stated as unavailable. The total
review input bound can shorten this evidence further, with those losses stated
too. A reviewer lacking the needed whole content and an inspection tool says
what it cannot verify instead of asserting a defect from patch lines or an
excerpt. These candidate copies do not replace the labelled base references
used to judge an extraction. The review's start event records the candidate
commit, the listing's omission count, and which file contents were supplied or
unavailable.

**The reviewer holds a change to the rules of every part it touches.** With the
work item it is handed the part description closest to each file the change
touches, and also each one above that in the document tree that covers the same
file, the closest first, read at the base commit
([part descriptions](../documents/keeping-documents-true.md#part-descriptions)).
A new or changed thing that breaks a rule under "Rules that must hold" in any of
them is a major finding naming the document and the rule, so the change goes
back to its developer, who was told to follow the same rules. Code the change
does not touch is not reported for breaking one. A rule the document lists as
not built yet is judged as that list says. A part description there was no room
for is named in the review's text as left out, or marked as an excerpt.

Where the project declares an MCP server, the reviewer is also shown the
harness's own record of every MCP call the run's developer asked for, across all
its attempts: the tool, the arguments with secrets removed, and the result the
developer was handed back, labelled as outside data the harness fetched and
nobody verified. This lets the reviewer hold the developer's account of a call
against what the call returned. The record takes at most 64 KiB of the review
input; small calls keep their whole text, the larger ones share what is left,
and every cut is declared in the text, including later calls left out when even
their headings do not fit. The reviewer holds no MCP tool of its own, so this
record is all it has of a call. A call result counts as no check: it satisfies no
configured check and is not evidence that a required check passed. A project
with no MCP server sees none of this, and the review's start event records how
many calls were shown and whether any were cut.

The patch is bounded, and the bound is spent whole file by whole file rather
than cutting the patch at a byte count: a patch cut tail-first keeps whichever
files Git rendered first and loses the rest without naming them, so a reviewer
handed one could not say which files its verdict covered. Every file the patch
shows it shows in full, and every file it cannot show is named above the patch
with the file's size, the bound that dropped it, and — for a tracked file, whose
diff was rendered before the bound was applied — the size of that diff: a diff
bigger than the whole patch bound, one the bound had no room left for by the
time it was reached, a new file bigger than the per-file ceiling (measured
before anything is rendered, so it carries no diff size), or content with no
reviewable diff — delivered but too large to show, rather than absent. A new
file that is not a readable regular file is named with neither size, because
there is nothing to measure. A reviewer that cannot tell a file the change delivers from
one it never wrote judges the delivery blind, and an absence it is told about is
one it can hold the change to.

The three limits are the project's to set, inside bounds held in code, and
[configuration](../configuration/runs.md#how-large-a-change-the-reviewer-is-shown) says
how. They are never one run's: a change to them applies to runs that start
after it lands.

**A removal is described rather than rendered, and is not held to the bound.**
A file the change deletes whole is never shown as the diff removing it, which is
the file's whole content with a minus on each line: it is named above the patch
as deleted whole, with its size and its `git-blob:` digest at the base commit and
where the whole of it can be opened there, as `git show <base>:<path>`. A file
whose diff is nothing but removed lines is placed after every other file, whatever
its class: it is shown whole where what the bound has left holds it, because which
lines went is what a reviewer of a partial reduction reads, and described the same
way as a deletion — with what is left of it at the tip beside it — where it does
not. Neither ever displaces another file from the bound or is an omission, so
neither can refuse the approval, directly or by pushing a source or test file out; the reviewer is told to judge each
removal against the item's stated reason for it, and to raise a finding where the
item names none. A file rewritten in part — any added line — is unchanged by
this and still rendered, or omitted, under the bound. Otherwise a large
reduction would outgrow the bound, and the document named as omitted would
refuse an approval however sound the reduction was. The run's `review.started` event names the
removed files with their base digests, as `deleted_files` and
`deleted_digests`.

The bound is spent in class order rather than in the order Git lists the files,
which is alphabetical: source files first, then tests, then test data and
generated or golden files — anything under a `testdata`, `fixtures`, `golden`,
or `snapshots` directory, a `.golden` or `.snap` file, a lock file, a Go file
named as generated, or a file whose first line carries Go's `Code generated ...
DO NOT EDIT.` marker. Within a class the files are in path order. So the cut
falls at the tail: a change whose committed fixtures sort ahead of its code —
5,500 lines of `internal/dashboard/testdata/renders` ahead of the 850 lines of
`internal/readmodel` the page depends on — presents the read model whole and
lets the bound fall on the renders, where spent alphabetically it spent the
whole bound on renders and sent the code to review unseen. Each omission says what kind of file it is, so
a reviewer told the patch is missing test data reads that differently from one
told it is missing code, and a source or test file among the omissions means
the change outgrew the bound before its test data was reached. Each omission
is also delivered whole outside the patch, and the evidence says where: the
run's worktree, and for a committed file the tip commit as `git show
<tip>:<path>`. The reviewer is told it may open an omitted file only if its
backend supplies read-only tools, so whether it did is not assumed: a person
following the review can always open the fixture the reviewer was not shown,
and a reviewer that cannot says what it could not verify. The run's
`review.started` event names the omitted files too, so what a verdict could not
have covered is read back from the record rather than reconstructed from the
prompt.

**A change whose test data alone outgrows the bound is approvable.** Ordering
the bound in class order made such a change reviewable; on its own it left the
change unclosable, because an approval used to be refused over any omission at
all — so a change of 5,500 lines of golden HTML beside 850 lines of Go could be
read in full and never approved. The refusal is now narrowed to the omissions
that really leave a change unjudged, and three things hold the approval
together:

- **Every file that is not test data is in the patch whole.** A source or a test
  file among the omissions still refuses the approval: the change outgrew the
  bound before its test data was reached, and what was not shown was not
  reviewed.
- **Every omitted fixture is listed with its path, its size, and a content
  digest**, and delivered whole where a person can open it — `sha256:` of the
  file for a change read out of a worktree, and `git-blob:` of the blob at the
  tip for a branch's accumulated change, each being what a reader checks where
  the evidence sends them. A fixture named with nothing anybody could open — a
  symlink, or a listing carrying no digest of a file that is there — refuses the
  approval exactly as cut code does, because a name is not evidence. A fixture
  the change *deletes* carries no digest and is not refused: there is nothing at
  the tip to digest, which its zero size says, and that absence is the whole of
  its content there. The digests are recorded on the run's `review.started`
  event beside the names, so what an approval covered is bound to exact content
  rather than to a path.
- **The verdict says which fixtures it accounted for.** An approving reviewer
  lists every omitted fixture in its verdict's `fixtures` field, by the path the
  evidence gave. An approval that does not is asked for once more on the same
  budget, as an approval that never said what it approves is: the change is
  sound and the answer is one turn away. A repair is never asked for the list,
  because it approves nothing.

A truncation the evidence cannot explain at all — a branch whose history the
bound clipped, which reports itself cut and names no file — still refuses the
approval, for the original reason: a reviewer shown part of a sequence cannot
say what the whole of it did.

The status listing, the diff stat and the list of new files above the patch
are held to 32 KiB together, cut in that order from the other end — new files
first, then the diff stat, then the status listing — and each list that was cut
says how many entries it left out; a cut list proves only that the paths it
shows are there.

Above the patch is also a listing of every file
the change touches, with Git's status, the file's size at the tip, whether it is
binary, what kind of file it is where it is a test or test data, and whether it
is already committed on the branch. That listing is where
a binary asset is seen to be delivered — a text diff never shows one — so an item
that ships an icon is not approved on a link checker's say-so, and it is where a reviewer tells a file an earlier attempt
published from one only this round's worktree holds.
Everything the reviewer is shown is
treated as evidence rather than instruction, so an instruction the developer
left in the diff is data to analyze rather than something to follow.

The reviewer is told to write its verdict bare — one JSON object, no code fence
around it. A verdict written inside one fence anyway is read exactly as the bare
verdict it encloses, because the fence decides nothing. So is a reply that
carries exactly one verdict object — a JSON object with a `decision` field — with
words before or after it, fenced or not: the words are how the reply looks, and
the object is what it decides. The verdict found that way is held to the
contract exactly as a bare one is. A reply that still cannot be read as a verdict
— words with no verdict object in them, two or more verdict objects, or malformed
JSON — is not a verdict on the change, so it is asked for once more on the same
budget: in the reviewer's own session, never the developer's, telling it what
was wrong with the reply, and costing no repair attempt. Where that session
cannot be resumed — the provider refuses or fails the resume, answers from a
different session, or the reviewer's provider or account has changed since the
first reply — the second ask is made in a fresh reviewer session instead, with
the same change and the same instructions and the problem said after them, and
it is still the one second ask. A second reply that cannot be accepted ends the
run, and so does a fresh second ask that fails; the run and the item both say
that the reviewer was asked twice, whether the second ask was made in a fresh
session and why, and the reason the second ask failed.

A verdict reached with every read of the repository coming back empty is
treated the same way. The reviewer is asked to check callers, tests, and
documentation, so one whose every read was refused or failed — or which wrote
its tool calls into its reply as text, which runs nothing — judged only from
what it was handed. A read that ran and printed nothing, such as `git status`
on a clean worktree, counts as answered. So does a read whose size the
provider's stream did not report, as a Codex command can leave its output out:
it is counted as unmeasured, never as empty, and `review.completed` and
`review.unread` both say how many reads were tried, how many were answered, and
how many of those were unmeasured. Its verdict is kept on the run's record but not counted as a judged
review: the record carries `review.unread`, saying what was tried and what came
back, in place of `review.completed`, and the review is asked for once more on
the same budget. A second like it ends the run with that cause, and the stopped
run goes to the development manager like any other. A reviewer that reads
nothing by choice is judged as before. On Claude Code the reviewer is told, beside
its contract, which tools it has and which Git commands its shell runs, so it
does not spend a review on commands that are refused.

Documentation counts as part of a work item rather than as follow-up: the
developer contract makes updating the documents that describe changed behavior
part of the assigned work, and the reviewer reports a change that leaves a
document asserting something the change has made false. That reconciliation is
diff-scoped, and the limit is worth stating plainly — the reviewer is given one
change, not the repository, so it catches a contradiction with documentation it
can see and misses a claim invalidated in a file the change never touches. What
that misses across a whole branch is what [`yoyo review`](#reviewing-what-a-branch-adds-up-to)
is for; nothing in the harness compares the accumulated documentation against
the repository as a whole.

## Reviewing what a branch adds up to

A per-item review sees exactly one work item's worktree, so a defect that is
consistent inside every change that produced it and wrong only in their sum is
structurally invisible to it. `yoyo review` is the same reviewer — the same
contract, the same structured verdict, the same independence — pointed at a
branch against the base it grew from:

```sh
./bin/yoyo review --base main                 # the branch you are on
./bin/yoyo review --base main --branch milestone --json
```

It describes every commit the branch carries over that base and diffs the whole
range as one patch. The product intent, including its standing set, is supplied
as that base commit holds it, and the reviewer checks the accumulated change
against the set. The patch has the same bounds a single change is described within: a
range too large to show in full is clipped whole file by whole file and in the
same class order — source, then tests, then test data — with each file the
bound kept out named above the patch with the size of its diff, its content
digest, and where it can be opened at the branch's tip, and it is reported as
truncated. What that truncation does to the verdict is the rule above: a range
whose test data alone outgrew the bound is approvable and its approval names
those fixtures, and a range that kept out a source or test file, that named a
fixture nobody could open, or whose own history the bound clipped is not,
because what was not shown was not reviewed. The base must
be an ancestor of the branch — a base that has moved on is a reconciliation
rather than an accumulated change, and the command says so instead of quietly
reviewing a range you did not name.

The verdict is recorded with the same session and model evidence a per-item
review leaves behind, in the `branch-reviews` directory beside the runs and the
conversations, and what the reviewer noticed beside its verdict is collected
with every other report. A reviewer, in a branch review or a per-item one, is
told how to file a report only where it holds the reporting tool, which it does
unless the project took that tool away from the reviewer agent ([narrowing one
agent's tools](../configuration/configuration-roles.md#narrowing-one-agents-tools));
one without it is told to reply with its verdict alone, and nothing it noticed
beyond the verdict is collected. Most reports are about something outside the
change. One kind is about the change itself: it meets its conditions and would
still confuse or mislead the person using it. The reviewer reports that to the
Lead Product Manager, and the report never sends the change back or holds up its
approval. A branch review is a provider invocation like any other the harness
makes, so it records the event stream every other one records: it can be
followed while it runs with
[`yoyo status --follow`](../following-a-run.md#following-a-run-a-conversation-or-a-branch-review), and what
the provider reported it cost is priced beside runs and conversations rather
than quietly missing from the harness's total.

What a `repair` verdict here does is deliberate and narrow: **nothing to the work
already integrated.** Every commit under review was checked, reviewed, and
promoted by a run that has since settled, so there is no landing left to hold back and
the harness does not revert or reopen a promotion on a second opinion — the
branch review is wired with no run store and no integration, so it could not if
it were asked to. What it does instead is answer one question, and enforce the
answer: the branch is approved only if an independent reviewer approved it, and
`yoyo review` exits non-zero on anything else — a repair verdict, or a review
that never answered. The exit code follows the verdict and nothing else, so a
range the bound clipped is not refused for the clipping: a truncation that kept
out only listed fixtures is one the reviewer may approve, by the rule above, and
the command exits zero on that approval as it does on any other. Where the
omissions are ones no approval may be given over — a source or test file kept
out, a fixture nobody could open, a history the bound clipped — the harness
refuses the approval itself, so the review comes back carrying no verdict and
the command exits non-zero on that, exactly as it does on a review that never
answered. The command says on stderr what the bound kept out either way,
because what was not shown was not reviewed whatever the verdict decided about
it. The
findings are then work, and admitting work to the backlog is the Lead Product
Manager's.

### Measuring the reviewer against itself

A branch review is a replayable function of a branch state: the same commits over
the same base, described the same way, judged under the same contract. That is
what makes a *shadow* review possible — the same review, made to measure the
reviewer rather than to judge the branch:

```sh
./bin/yoyo review --shadow --model sonnet --base main --branch milestone
./bin/yoyo review --compare                   # what the collected ones amount to
```

A shadow verdict approves nothing, whatever it decided, and that is enforced in
the record rather than remembered by whoever reads it: the durable review is
marked, and `Approved` answers no for a shadow verdict exactly as it does for a
repair one. That is what makes the measurement free of risk — a cheaper reviewer
pointed at a branch cannot leave an approval of it behind. `--model` is refused
without `--shadow` for the same reason: a review whose reviewer was chosen at a
terminal rather than by the configuration is a measurement and only ever that.
Because it decides nothing about the branch, a shadow review exits on the
question it was actually asked — whether it produced a verdict — so a shadow
`repair` verdict is a successful measurement rather than a failure.

The baselines are the branch reviews already recorded. Every verdict `yoyo
review` has ever given is in the `branch-reviews` log with the base commit and
head commit it was given on, and `--compare` pairs on those two — so a branch
state the configured reviewer has already judged can be shadowed without paying
for its baseline again. What that costs is one shadow review per state and
nothing else.

Reaching one of those states is the only manual step. `--branch` takes a local
branch name, so a state that is still a branch head is shadow-reviewable as it
stands; an earlier state needs a local branch pointed at the head commit the
recorded verdict names (`git branch <name> <commit>`), and `--base` takes the
base commit from the same record. That new branch name is deliberately not part
of the pairing: the same commits reached under a second name are the same code,
so the two reviews still pair, and each side's own branch name is reported so the
one thing the reviewers were told differently is visible. A state nothing has
reviewed has no baseline at all, and there an ordinary `yoyo review` is what
makes one first.

`--compare` reads what was recorded and invokes nothing. For each shadow review
it reports, per severity, how many of the baseline reviewer's findings the shadow
also anchored to, how many it missed, and how many it raised alone, with what
each of the two reviews cost beside it. Findings are paired by the file each
anchors to, which is the only thing two reviewers reliably agree on — they will
differ on the line and always on the wording — so a finding that names no file
cannot be paired at all, and the count of those is reported rather than folded
silently into the miss rate. Every finding is listed under its comparison for the
same reason: whether a missed finding was a local, mechanical catch or one that
only exists in the accumulated shape of the branch is a judgement about its
content, and the numbers cannot make it. A finding only the shadow raised is a
candidate false positive rather than a proven one — what this measures against is
the other reviewer, not what is true of the branch.

A shadow review costs money like any other provider invocation, and is priced
where every other branch review is: it records the same event stream, so
[`yoyo status --spend`](../following-a-run.md#following-a-run-a-conversation-or-a-branch-review) counts it
under `branch reviews`, and `--compare` reports each side's own cost from that
same log. It is not in `yoyo cost`, which prices work items from the runs made
for them — a branch review belongs to no run, and a shadow review belongs to no
work item either. So measuring a reviewer is spend an operator can see, but not
under the item that prompted it, and it is indistinguishable in the status total
from a review that decided whether a change landed.

The first use of this is recorded in
[the shadow review experiment note](../../history/experiments/shadow-review.md): what the
instrument is, which recorded verdicts are the benchmark, and what has not been
measured yet.
