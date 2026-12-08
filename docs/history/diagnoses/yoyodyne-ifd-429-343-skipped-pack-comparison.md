# yoyodyne-ifd.429.343: why the harness's run of the game-server plugin's check skipped the pack comparison

At 22:52 PST on November 27, 2026, the reviewer of the game-server plugin
project's work to stop shipping the crashing Tests shortcut (minecraft-0y6.2,
run-00df7396) reported that the harness's own run of the project's declared
check skipped the Bedrock pack's byte-for-byte comparison. This is the account
of where the setting that comparison needs should have come from, and why the
harness's run did not have it. All times are PST.

## What the records show

- **The check.** The project declares one check, `bash scripts/check-plugins.sh`,
  in `.yoyodyne/config.yaml`. That script runs
  `python3 scripts/check-bedrock-default-pack.py`, which compares the built pack
  with a known-good copy only when the environment variable
  `WORKSHOP_KNOWN_GOOD_BEDROCK_PACK` names one. When it is unset, the script still
  passes and says so: "no known-good copy given, byte comparison skipped".
- **The harness's run.** The run's event log records that line from the
  harness's run of the check at 22:51 PST, and the check passed.
- **The developer's run.** The developer's own evidence for the same change was
  `WORKSHOP_KNOWN_GOOD_BEDROCK_PACK=<scratch>/host-ios/known-good-1.2.0.mcpack bash scripts/check-plugins.sh`,
  followed by a `cmp` of the built pack against that copy. The copy was a backup
  of the installed pack in the developer run's own scratch directory, which no
  other process is given.
- **The project declares the setting nowhere.** Its configuration's checks
  list is the bare command, and nothing in the repository sets the variable or
  holds a known-good copy: the only mentions are the script itself and
  `blocks/README.md`, which tells a person to set it by hand.

## Where the fault lies

With the project's check, not the harness. A check is not given the harness's
own environment; it is given one built from a fixed list of variables, as
[the environment a check runs in](../guides/configuration/check-environment.md#the-environment-a-check-runs-in)
says, and the place a project sets anything else is the command itself, where
it is versioned with the project. The harness ran exactly the command the
project declares, and that command does not set the variable. Even a harness
that passed on its own environment would not have had it: the only value that
ever existed was a path inside one developer run's scratch directory.

The check also passes when it skips its strongest test. A check that treats a
missing input as "nothing to compare" cannot be told apart from one that
compared and matched, by the harness or by a reviewer reading its exit status.

## What the project should change

Either of these closes it; the first is simpler.

1. Pin the known-good pack in the check itself: record the SHA-256 of
   Workshop Blocks 1.2.0, which the developer's evidence gives as
   `4a21093afa3f3b86cad203aeef96d695c3d838e5c9fb606eec36a5b3b098a064`, in
   `scripts/check-bedrock-default-pack.py` and compare the built
   pack's digest with it whenever the variable is unset.
2. Or commit the known-good copy to the repository and declare the check as
   `WORKSHOP_KNOWN_GOOD_BEDROCK_PACK=<that path> bash scripts/check-plugins.sh`,
   and make the script fail, rather than pass, when the variable is unset.

The harness changes nothing for this.
