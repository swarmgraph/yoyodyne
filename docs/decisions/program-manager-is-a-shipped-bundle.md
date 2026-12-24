---
id: program-manager-is-a-shipped-bundle
kind: decision
title: The program manager ships as a Go role bundle, not as the first operator-defined bundle
covers:
    - internal/rolecapability
checked_at: 07fc28eb17eafae6d784653b77f38a4b7546e256
built: built
parent: configuration
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-03T15:01:02.199116Z
    reason: 'Design headers item (yoyodyne-ihd7.8): records the code this decision covers, the role and capability registry, listed at main c347c205b530. The decision has no subsections, so its whole text under the title is resent word for word; nothing it says changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-07T08:42:02.049049Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5318, for document-5318.1 under the automatic approval policy
---
# The program manager ships as a Go role bundle, not as the first operator-defined bundle

Part of: overview > configuration

**Decision.** The program manager is a sixth shipped role in the role-capability registry, with its bundle written in Go beside the five, and its instances are agents filling that role. It is not the first protected operator-defined bundle.

**Rejected.** Opening operator-defined bundles for it: authority-by-capability admits those only after the five roles reach behavioral parity through the registry, and parity has not been demonstrated; a first configurable bundle admitted ahead of that would be the escalation path the invariant `configuration-never-grants-authority` exists to refuse, arriving under a reason nobody would remember. A new orchestration for it beside the recurring-task machinery: that is the bespoke-per-specialist pattern the configurable-workflows design retires.

**Consequences.** Adding the role is a harness change touching the closed role-name set, the conversation authority table, the registry, the authority inventory, and the terms register together. The lane scope is a scope on existing tracker-action capabilities rather than a new primitive class. When operator-defined bundles do open, the program manager is the first shipped bundle to be re-expressed as one, which is what makes this decision reversible.

**Amended 2026-09-27 (yoyodyne-ifd.437.9).** The bundle gained `log.read`, a read-only bounded tool defined under the tool interface, in Go like the rest. The set stays fixed in code; what changed is that the first ability it gained arrived as a descriptor and a bundle row rather than as a design of its own, which is what the tool interface exists for.
