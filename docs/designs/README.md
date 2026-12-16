# docs/designs

**Purpose.** The designs and specifications: how what the goals ask for gets
built. A design serves the intent upstream of it and never revises it, so a
design that has outgrown its goal is an amendment to propose rather than a goal
to reinterpret.

**Owner.** The architect. It is the only role that changes a document filed
here. Every other role proposes an amendment and waits for the owner to decide
rather than editing one, and `yoyo amendment list` is what is waiting.

**One design per subject.** Where several designs covered one subject, they
were merged into one design for it, and the older ones moved to the history
folder, `docs/history/designs`. These are the merged designs:

- Epic mode: [the epic mode design](epic-mode-design.md), on naming epics,
  the one decision on what may start, what joins an epic, checking the whole
  epic, what an epic costs, and when roles run while epic mode is on.
- Stopped runs: [the stopped runs design](stopped-runs-design.md), on why a
  run stops, what is waited out, the development manager's decisions on a
  stopped run, and how the harness carries them out.
- The merge queue: [the merge queue design](merge-queue-design.md), on
  admission, the order changes land in, candidates and their checks, landing,
  and approved changes that no longer merge.
- Checks: [the checks design](checks-design.md), on which checks run where,
  when a check waits, and when one may be narrowed to the change or kept from an
  earlier run.
- The dashboard: [the dashboard design](dashboard-design.md), on the one read
  model every surface shows, and the local page that shows it and takes only the
  operator's own decisions.
- Ownership: [who owns what, and when it reaches the
  operator](ownership-and-the-operator.md), on who moves each waiting thing
  next, and the closed list of reasons the operator is named for.

**Editing by hand.** You may, and nothing here refuses it — you are the
operator, and these documents are yours. Two things follow rather than nothing.
Record the change in the document's own revision log under the architect: a
revision recorded under any other role is reported as unauthorized every time
the artifacts load, which is something to look at rather than a refusal. And
whatever downstream traced to what you changed is reported by `yoyo stale`
until its own owner revises it. Then say what you changed in `yoyo agent chat
architect`, because a conversation that is already open is working from these
documents as they read when it opened.

This file is a directory index rather than an artifact: it carries no identity
frontmatter, nothing refers to it by id, and artifact governance skips it.
`yoyo init` writes it and `yoyo doctor` reports it missing, so editing it is
safe and deleting it is noticed.
