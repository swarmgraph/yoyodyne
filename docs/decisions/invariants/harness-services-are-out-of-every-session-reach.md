---
id: harness-services-are-out-of-every-session-reach
title: No session the harness starts reaches a service the harness runs for itself
status: active
established_by:
    - yoyodyne-ifd.428.126.4.32
    - yoyodyne-ifd.428.126.4.33
    - yoyodyne-ifd.435.98
revisions:
    - action: created
      by: architect
      at: 2026-12-07T13:19:02.460696Z
      reason: The decision on local services said to record this standing rule once the denial for every role was built. It landed for both providers under yoyodyne-ifd.435.98 (commit f2ab61f1), and I read it at main e0e441e0. The rule applies to changes, so the dashboard token, still kept outside the services folder and tracked as build piece 2 of that decision, is not made a standing breach.
---

## Must hold

No session the harness starts for any role can reach a service the harness runs for itself, either by connecting to it or by reading the credential or socket file it would need to connect. This covers a developer run, a reviewer, a conversation or recurring pass of a management role, and a helper session started on a role's behalf. Three things hold it:

- Every socket file a harness service listens on, and every password, token or other secret that opens one, lives in the harness's `services` folder under its state directory, which only its owner can open. That includes a secret the service's own program writes for itself. Where such a program insists on a place of its own, that place leads into the `services` folder before the program starts, or the program is not started.
- A harness service listens either on a socket file in the `services` folder, or on 127.0.0.1 only, refusing every connection that does not carry a credential kept only in the `services` folder. It listens nowhere else.
- For every session that can read files or run commands, the settings each provider adapter writes deny reading any file in the `services` folder and connecting to any socket file in it. No configuration removes this. A session whose `services` folder cannot be found is not started, and a provider that cannot hold a role to this does not fill that role.

Every change that adds a harness service, or changes where one listens or where its secret is kept, is held to all three. Programs the person runs on this machine for their own work are not harness services, and a developer run's own tests may still start local servers on ports the system chooses.

## Why

On macOS, the sandbox a session works in cannot tell a port its own test opened on 127.0.0.1 from a port another program opened, so refusing every local connection would break every test that starts a local server. A path is what the sandbox refuses reliably, so the boundary is one folder every session is denied. Every role is denied it because a password that any role reads can be repeated in a review, a report or a note that a later developer run is handed. The rule binds work that never mentions it: a service added later could open a port with no credential, or leave its program's own secret beside its data as the tracker's database server does, and nothing in that change's own scope would show the gap. [The decision on local services](../developer-runs-and-local-services.md) records the reasoning and the alternatives rejected.
