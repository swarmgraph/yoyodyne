---
id: harness-services-are-out-of-every-session-reach
title: No session the harness starts reaches a service the harness runs for itself, or any secret the harness keeps
status: active
established_by:
    - yoyodyne-ifd.428.126.4.32
    - yoyodyne-ifd.428.126.4.33
    - yoyodyne-ifd.435.98
    - yoyodyne-awr8t
revisions:
    - action: created
      by: architect
      at: 2026-12-07T13:19:02.460696Z
      reason: The decision on local services said to record this standing rule once the denial for every role was built. It landed for both providers under yoyodyne-ifd.435.98 (commit f2ab61f1), and I read it at main e0e441e0. The rule applies to changes, so the dashboard token, still kept outside the services folder and tracked as build piece 2 of that decision, is not made a standing breach.
    - action: amended
      by: architect
      at: 2026-12-25T19:45:24.842738Z
      reason: Widens the rule to every secret the harness keeps, as the keychain decision's follow-on says, once yoyodyne-awr8t lands. Asked for by the reviewer's report report-b57a2f2333e7eefa37acf935e745b23f. Read at main 34721ccc.
---

## Must hold

No session the harness starts for any role can reach a service the harness runs for itself, or read any secret the harness keeps, either by connecting to the service or by reading the credential or socket file. This covers a developer run, a reviewer, a conversation or recurring pass of a management role, and a helper session started on a role's behalf. Three things hold it:

- Every secret the harness keeps is a file readable by its owner only, in the harness's `services` folder under its state directory, which only its owner can open. That covers every socket file a harness service listens on and every password, token or other secret that opens one, including a secret the service's own program writes for itself. It also covers every secret the harness keeps to call another service on the operator's behalf: the Slack tokens, the dashboard's shared token and each person's own dashboard token, each outside tool server's credential, and the folder where a local tool server keeps the login files it writes for itself. The harness keeps no secret in the keychain, and none anywhere else a session can read. Where a program insists on a place of its own, that place leads into the `services` folder before the program starts, or the program is not started.
- A harness service listens either on a socket file in the `services` folder, or on 127.0.0.1 only, refusing every connection that does not carry a credential kept only in the `services` folder. It listens nowhere else.
- For every session that can read files or run commands, the settings each provider adapter writes deny reading any file in the `services` folder and connecting to any socket file in it. No configuration removes this. A session whose `services` folder cannot be found is not started, and a provider that cannot hold a role to this does not fill that role.

Every change that adds a harness service or a secret the harness keeps, or changes where a service listens or where a secret is kept, is held to all three. Programs the person runs on this machine for their own work are not harness services, and a developer run's own tests may still start local servers on ports the system chooses.

## Why

On macOS, the sandbox a session works in cannot tell a port its own test opened on 127.0.0.1 from a port another program opened, so refusing every local connection would break every test that starts a local server. A path is what the sandbox refuses reliably, so the boundary is one folder every session is denied. Every role is denied it because a password that any role reads can be repeated in a review, a report or a note that a later developer run is handed. The rule binds work that never mentions it: a service added later could open a port with no credential, or leave its program's own secret beside its data as the tracker's database server does, and nothing in that change's own scope would show the gap. [The decision on local services](../developer-runs-and-local-services.md) records the reasoning and the alternatives rejected.

The rule covers secrets that open outside services as well as the harness's own. A keychain entry made with no list of allowed programs can be read by any process running as the operator, a session included, and a Slack token or a tool server's refresh token repeated in a note opens that service as surely as a password to one of the harness's own. Neither provider offers a sandbox rule that denies the keychain, so the folder every session is already denied is the one place such a secret can be kept. [The decision on keeping harness secrets out of the keychain](../harness-secrets-out-of-the-keychain.md) records that reasoning and the alternatives rejected.
