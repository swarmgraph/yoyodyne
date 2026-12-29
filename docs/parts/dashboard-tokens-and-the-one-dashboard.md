---
id: dashboard-tokens-and-the-one-dashboard
kind: part
title: Dashboard tokens, readiness, and serving the one dashboard
built: built
parent: dashboard
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-27T11:28:27.952015Z
    reason: The dashboard part description has 10 bytes left under its size limit (report from the developer of the owner document page piece on real records and search, yoyodyne-5hiji.5), and the owner document page epic (yoyodyne-k6p43) has to add to it. This child takes the last three rules, the token-store and supervisor connections, the serve paragraph and four traps, word for word. It lists no code until the parent's next revision drops those four files, because a file may be covered by only one part description. Resent with the undefined compound word reworded.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-27T11:28:27.952015Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7327, for document-7327.1 under the automatic approval policy
---
Part of: overview > dashboard

## What the part does

This is the part of the dashboard that decides who may reach it and when it starts answering: where its tokens are kept, how the supervisor confirms a new dashboard is ready before stopping the old one, and how it serves the one dashboard, the director's single page for every factory on the machine.

The server, its readings, the operator's three acts and the rules every request is held to are in [the dashboard part](dashboard.md). The text below was the last three rules of that part, its two connections on token stores and the supervisor, its paragraph on whom it serves, and four of its traps, until December 27, 2026. It moved here because that part had 10 bytes left under its size limit, and the owner document page work (yoyodyne-k6p43) has to add to it. The wording is unchanged. It was read from the code files in the dashboard folder for readiness, the token, sharing the port between builds, and the one dashboard, as the dashboard part says.

This part lists no code yet, because a code file may be covered by only one part description. The dashboard part's next revision drops `internal/dashboard/token.go`, `internal/dashboard/readiness.go`, `internal/dashboard/listen_shared.go` and `internal/dashboard/machine.go` from what it covers and links here, and the revision of this part after that lists them.

The setting `services.dashboard.serve` says whom it serves: `own`, its own port only; `machine`, the one dashboard only; `both`, the two at once. Unstated, it is `machine` while the director runs the one dashboard, else `own`.

## Rules that must hold

1. A dashboard the supervisor starts serves only its health answer until the supervisor's readiness request is accepted, carrying the shared token under `own` and `both`, and under `machine`, which publishes none, the one dashboard's secret on that port. A token that cannot be published safely, or a secret that cannot be kept safely, is the file owner's to settle and is not retried: the dashboard never becomes ready and never says either anywhere else.
2. Where it serves the one dashboard, it listens on a second port on 127.0.0.1 that the operating system chooses, and answers there only a request whose bearer token is the secret this process made at its start. A restart makes a new secret. That port holds Host to its own address and refuses any request carrying an Origin header.
3. On that port the secret resolves to nobody. A person is named only by the `X-Yoyodyne-Person` header, which is believed only beside the secret and ignored on the dashboard's own port. The name is checked against this factory's own operators settings and grants; a name it does not know, or no name, acts on nothing. An act through the one dashboard is recorded on this factory's own records, naming the person, the namespace they were known by, and that it came through the one dashboard.

## What it connects to

- **The designs.** [The one dashboard design](../designs/one-dashboard.md) says how one process of the director's serves every factory on the machine at one address and passes each factory's pages and acts to that factory's own dashboard. [The dashboard design](../designs/dashboard-design.md#how-it-runs) says how the dashboard runs under the supervisor.
- **The guide.** [Running the dashboard](../guides/running-the-dashboard.md#serving-the-one-dashboard) says how to choose whom it serves, how the one dashboard finds its port, and how the supervisor starts and confirms it.
- **Token stores.** A supplied token is read from one of two files in the harness's services folder, which no session the harness starts can read; `keychain` names the one beside the Slack tokens, which earlier builds kept in the login keychain. Under the default, the token is generated at each start and printed once. A refusal to read a stored token names the command that stores one, and the doctor check prints the same remedy. The secret for the one dashboard is published in the dashboard's folder under the same services folder.
- **The supervisor.** A supervised dashboard listens on a second loopback port the system chooses, answering only health and readiness; under serve: machine it opens none, publishes no shared token, and is confirmed on its one-dashboard port with that secret. A new build's dashboard starts while the old one holds the configured port; both share it by a system option only sockets asking for it get, and the second port reaches only the new one, so the supervisor confirms it before stopping the old.

## Where its code is

The dashboard folder under the code folder: the token file holds where a supplied token is stored and how it is read; the readiness file holds the health answer, the readiness request and the second port; `listen_shared.go` holds how a new dashboard binds the port the old one still holds; the machine file holds the port for the one dashboard, its secret, and the forwarded person. The pages folder under it holds the one list of the pages a browser may open without a token, which the factory's dashboard serves its pages from and the one dashboard reads before it sends a request on.

## How to test it

Run the Go tests for the dashboard folder, as [the dashboard part](dashboard.md#how-to-test-it) says; its tests on readiness and on serving the one dashboard cover this part.

## Known traps

- The readiness port is always on 127.0.0.1, whatever loopback address the dashboard binds.
- Where the stored shared token cannot be read, the server accepts no shared token at all until it can be read again: a token taken out of its store stops working at once.
- A person refused binding (too short a token, the shared token, or a token another person holds) is left unbound, and the reason is returned by name to the process that bound them.
- A secret read from before the dashboard's last restart opens nothing; the one dashboard has to ask `yoyo dashboard address` again.
