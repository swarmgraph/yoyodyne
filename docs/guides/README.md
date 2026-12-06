# docs/guides

**Purpose.** The guides: documents written for a person using or running the
product, such as how to set it up, run it, recover it, configure it and read
where things stand. Each guide's header names the code it covers, so the check
after each landing asks about a guide whose code changed, and runs are handed
the guides covering the code they touch. A guide supports no goal, because it
describes the product as built. Folders inside this one are allowed.

**Owner.** The architect. A developer whose change makes a guide untrue
corrects it in that same change, any section of it, and the reviewer judges
the correction with the rest of the change. Every other role proposes an
amendment to the architect rather than editing one.

**Editing by hand.** You may. Record the change in the guide's own revision
log under the architect, because a revision recorded under any other role is
reported every time the documents load.

This file is a directory index rather than a guide: it carries no identity
frontmatter, nothing refers to it by id, and the document loader skips it.
