---
id: developer-runs-and-local-services
kind: decision
title: No role the harness starts reaches a service the harness runs for itself, while a developer run's own tests keep their local servers
supports:
    - v1-goals
covers:
    - internal/execution/services.go
checked_at: e273419069bbe743dbfc3e1e33f4239a752a3aad
built: partly built
parent: developer-runs
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-08T22:10:06.617958Z
    reason: 'Reviewer finding, condition 5 of the architect''s design-corrections item (yoyodyne-ny8m): this section still said the standing rule would be recorded as an invariant next, but the invariant harness-services-are-out-of-every-session-reach has held it since December 7. The section now links it. No other section changes.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-08T22:10:06.617958Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5741, for document-5741.1 under the automatic approval policy
---
# No role the harness starts reaches a service the harness runs for itself, while a developer run's own tests keep their local servers

Part of: overview > developer-runs

## What was asked

The measurement of the tracker's server mode (yoyodyne-ifd.428.126.4.28) found two things, reported by its developer and its reviewer:

- every Claude Code developer run can connect to any port on this machine's own address, 127.0.0.1, including ports opened by programs outside the run, because the developer settings let a sandboxed command listen on that address (`allowLocalBinding`, in the Claude Code adapter);
- a run can read the harness's state folder, where a local server's password would be kept.

So any service on this machine, such as the dashboard or a tracker server, is protected only by its own password or token, and the token may be readable. Server mode was fast enough (median one item read 0.10 seconds, slowest listing 0.25 seconds, under load), so this decision alone settled whether its two parked pieces were ever released: setup installing dolt (yoyodyne-ifd.428.126.4.29) and the supervisor running bd's server (yoyodyne-ifd.428.126.4.30).

This decision was first made for developer runs only. The developer who built the folder (yoyodyne-ifd.428.126.4.33) then reported that a reviewer or a management role on Codex reads every file on the machine, so it could still read a password kept there. The same rule now covers every role.

The developer building the server (yoyodyne-ifd.428.126.4.30) then found which way of listening it has to use, and that dolt keeps a secret of its own. Both are recorded below.

This serves the goal that safety invariants hold whatever the configuration says. A role reaching programs the harness runs for itself is a gap in the boundary that keeps agents inside the harness.

## What was read, and what was not

Read at main caed7e958 for the first version: the item and the two reports it covers, [repository-confined writes](../designs/repository-confined-writes.md), and [one owner for each guarantee](../designs/one-owner-for-each-guarantee.md).

Read at main 1998757b3508 for the second version: the Codex adapter, `internal/backend/codex/backend.go`, whole.

Read for the third version, on November 25, 2026: the record of the run building the server, run-4a18e36656f4bd5a35ee0d8867b93e38. Its developer reported, from trying the real programs, that bd 1.1.2 can use a socket file but dolt 2.7.6 always opens its TCP port as well, and that dolt writes a secret for a local superuser in `.dolt/sql-server.info`, beside the data it serves, which passes the server's password check.

Read for the fourth version, at main e0e441e0, on December 7, 2026:

- `internal/backend/services.go` and the parts of both adapters that call it. Every session, whatever its role, is given the services folder to refuse. A session with no run folder finds it under the harness's state directory, and one that cannot find it is not started.
- `internal/backend/claudecode/services_test.go`. It shows the deny rules for every role other than the developer, fresh, resumed and as a helper with no tools. It also asks the installed Claude Code what it sends when a prompt names a file in the folder.
- `internal/beads/trackerserver.go`. The server's hold is empty, so the server is switched on. The check with the real dolt is recorded in [the real dolt check](../history/diagnoses/yoyodyne-real-dolt-check.md).
- How the dashboard keeps the token it checks, in `internal/dashboard/token.go`, and the opening comment of `internal/dashboard/server.go`.

Not read: the rest of the dashboard's code, and the code of the tracker server beyond its hold. The architect has not repeated the dolt trials.

Read for this version, at main 450bafb0, on December 8, 2026: where the failure accounts now live. The real dolt check moved to docs/history/diagnoses when the failure accounts were moved there, and the link above now points at it. The line on how the dashboard keeps its token had lost the file it named when an earlier write was masked as if it held a secret; it names that file again. Nothing in the decision changes.

## The decision

No session the harness starts for a role reaches a service the harness runs for itself: not by connecting to it, and not by reading the credential or the socket file it would need to connect. This covers a developer run, a reviewer, a conversation or recurring pass of any management role, and any helper session started on a role's behalf. The boundary is drawn at the harness's own services, not at every port on this machine.

1. **One folder holds what a service needs to be reached.** The harness keeps one folder under its state directory, `services/`, created with access for its owner only. Every socket file a harness service listens on, and every password or token a harness service checks, lives there and nowhere else. That includes a secret the service's own program makes for itself, whoever asked for it: if it opens the service, it is a credential. Where such a program insists on a place of its own, the harness makes that place lead into `services/` before the program starts, and does not start the program if it cannot.
2. **Every session refuses that folder.** For each provider, the settings the harness writes for every session deny reading any file under `services/` and deny connecting to any socket file under it. A session given no tools is not left out: Claude Code still reads a file whose path its prompt names, so the deny rules are written for that session too. This is a rule the adapter writes; no configuration removes it, and a provider that cannot hold a role to it does not fill that role until it can.
3. **A harness service listens in one of two ways, and no other.** Either it listens on a socket file in `services/`, which no session can open; or it listens on 127.0.0.1 only and refuses every connection without a credential kept only in `services/`. A socket file is preferred wherever the program can listen on one and on nothing else. A service listening on any other address, or on 127.0.0.1 with no credential, is a defect.
4. **A developer run's own tests keep their local servers.** The setting that lets a sandboxed command listen on 127.0.0.1 stays on for developer runs. A test that starts a server on a port the system chooses, and connects to it, works as before.
5. **Other programs the person runs on this machine are not the harness's to protect.** A database or web server the person started for their own work is reached or not as their own sandbox settings say. This decision covers what the harness itself starts.

## What is built and what is not

Built, at main e0e441e0:

- the folder, and its denial for developer runs (yoyodyne-ifd.428.126.4.33);
- the denial for every other role, on Codex and on Claude Code, including sessions with no tools and helper sessions (yoyodyne-ifd.435.98);
- the tracker's server, with its password and dolt's own secret in `services/`, switched on.

Not built:

- the dashboard. It listens on 127.0.0.1 and refuses reads without its token, but it keeps that token in its own folder under the product's state, not in `services/` (build piece 2);
- the list of every listener the harness opens (build piece 3).

## Why the boundary is drawn there

On macOS, the sandbox a run works in cannot tell a port the run's own test opened on 127.0.0.1 from a port another program opened. Both are connections to the same address, and the test's port is chosen by the system at the moment it starts. So refusing every connection to this machine's own address would also refuse every test that starts a local server, which this repository's tests and most projects' tests do.

What the sandbox can refuse reliably is a file path. A socket file is reached through its path, and a credential is read through its path, so a folder the sandbox denies keeps both out of reach whatever port numbers are in use.

**Why every role.** A reviewer or a management role has no more business with these services than a developer has. One that cannot connect can still read a password and repeat it in a review, a report or a note, where a later developer run would be handed it.

## Alternatives rejected

- **Turning off local listening for developer runs.** It closes the gap and breaks every test that starts a local server.
- **A separate network for each run.** Linux can give a run its own network with its own 127.0.0.1. macOS, where this harness runs today, cannot. It is recorded as a later strengthening for Linux, not as the answer.
- **A password alone, kept in the readable state folder.** That is the gap the measurement found.
- **A fixed range of ports for each run, with the sandbox allowing only those.** Tests that ask the system for any free port get one outside the range.
- **Leaving server mode parked for good.** It is fast enough, and the gap existed for the dashboard already, so refusing server mode would not have closed it.
- **Denying the folder to developer runs only, because other roles do not write code.** The password could still be read and passed on in what those roles write.
- **Leaving out sessions with no tools.** A prompt that names a file is enough for Claude Code to read it.
- **Holding every piece until the other roles were denied too.** A socket file needs no password, and moving the dashboard only narrows what is open, so neither had a reason to wait.
- **Counting only the password the supervisor creates as a credential.** Dolt's own secret opens the same server, and beside the store every run could read it.
- **Giving dolt a socket file and treating its port as unused.** The port is open whether or not the harness connects through it.

## What became of the two parked server mode pieces

Both were released once build piece 1 had landed. The supervisor running bd's server (yoyodyne-ifd.428.126.4.30) carries these conditions:

- dolt 2.7.6 cannot listen on a socket file alone, so the server takes the password condition: it listens on 127.0.0.1 only, with a password the supervisor creates, readable by its owner only, in `services/`, and refuses every connection without it;
- the secret dolt writes for its local superuser is kept in `services/` too, by making the place dolt writes it lead there before dolt starts, and a test with the real dolt shows that no secret is left under the store;
- the server was not switched on until build piece 5 had landed for both providers. It has, and the server's hold in `internal/beads/trackerserver.go` is now empty. Setting a reason there again turns the server off on every machine;
- the harness reaches the server only through its tracker client, and developer runs still never run the tracker's command.

A later dolt that can listen on a socket file and nothing else may move to that instead, under point 3 of the decision, with the same care for any secret it writes.

Setup installing dolt (yoyodyne-ifd.428.126.4.29) needs nothing more from this decision.

## Build pieces

Each is bounded and verified on its own. Turning them into work items and their dependencies is the development manager's; their order is the Lead Product Manager's.

1. **The folder and the denial for developer runs.** Built (yoyodyne-ifd.428.126.4.33). The live check that a developer run is refused is a separate item (yoyodyne-ifd.428.126.4.38).
2. **The dashboard.** Not built. The dashboard already listens on 127.0.0.1 and refuses reads without its token. The piece moves the stored token into `services/`, and fixes any act on the operator's behalf that a request without the token can take.
3. **A list of every listener the harness opens.** Not built. A check in `make test` lists each file, not a test, that opens a network listener or a socket file. The list is kept in the repository and may only shrink: a file added to it fails the check unless the change also names, in the list, which of the two ways in point 3 it uses. This is the same kind of check [one owner for each guarantee](../designs/one-owner-for-each-guarantee.md) uses.
4. **Server mode's conditions.** Carried by the supervisor running bd's server (yoyodyne-ifd.428.126.4.30), as written above. Built.
5. **The denial for every other role.** Built (yoyodyne-ifd.435.98). Both adapters find the services folder for every session, from the run folder where there is one and the harness's state directory where there is not, and do not start a session whose folder cannot be found. Tests on each provider show the denial for a developer, a reviewer, a management conversation and a helper session. One test asks the installed Claude Code and shows that a session with no tools sends nothing from a file in the folder that its prompt names.

## What a reviewer can check

- No harness service listens anywhere but a socket file in `services/` or 127.0.0.1 with a credential kept only in `services/`.
- No secret that opens a harness service, including one its program writes for itself, is a file anywhere but `services/`.
- The settings written for every session, on every provider and of every role, including a session with no tools, deny reading and connecting under `services/`.
- A session whose services folder cannot be found is not started.
- A developer run's own test that starts a local server on a port the system chooses still passes.
- Once piece 3 lands, the list of listeners only shrinks.

## A standing rule to follow

A service added later, by a change that never mentions this decision, could open a port with no credential, or leave its secret outside the `services` folder. That is the case a standing rule exists for. The rule is recorded as the invariant [no session the harness starts reaches a service the harness runs for itself](invariants/harness-services-are-out-of-every-session-reach.md), worded from what was built for every role once build piece 5 landed. Every change is held to it, whether or not the change mentions this decision. The dashboard token, still kept outside the `services` folder until build piece 2 lands, is work this decision tracks rather than a breach of that rule.
