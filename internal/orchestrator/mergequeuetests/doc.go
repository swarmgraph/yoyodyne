// Package mergequeuetests holds the orchestrator's tests of the harness's merge
// queue: the worker verifying a candidate, the promoter landing one, a change
// handed back to its run, a stage another process cut short taken up again,
// a candidate's pull request kept a draft until the harness merges it, an
// entry the queue released without landing, the driver working a queue in
// passes, and the subjects from admission to waiting on GitHub's checks.
// They reach nothing unexported in package orchestrator, so they run as a test
// binary of their own rather than inside the package's
// (docs/history/diagnoses/yoyodyne-ifd-429-12-orchestrator-binary-under-load.md).
//
// The package has no code of its own; everything here is a test.
package mergequeuetests
