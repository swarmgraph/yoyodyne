package doctor

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// upToDateCheck is the finding on whether the target branch's protection
// requires a pull request to be up to date before GitHub merges it.
const upToDateCheck = "forge-up-to-date"

// checkUpToDate reports whether the target branch's protection on GitHub
// requires branches to be up to date before merging ("The forge's own guard"
// in docs/designs/merge-queue-landing-through-github.md). The harness reads the
// target and asks for a merge straight after; only this setting stops another
// merge landing in between, so a missing one is reported whether or not
// execution.merge_queue is on. It is a repository setting only a person
// changes, so this only reads it and says what to turn on; nothing here or
// anywhere in the harness changes it. A project the harness publishes nothing
// for lands nothing through GitHub, and GitHub is not asked.
func (d *diagnosis) checkUpToDate(ctx context.Context, resolved config.Resolved, repository string) Finding {
	if !HarnessPublishes(resolved.Config.Approvals.Publishing) {
		return Finding{
			Check:   upToDateCheck,
			Status:  StatusOK,
			Summary: "the harness lands nothing through GitHub for this project, so the target branch's protection is not asked about",
			Detail:  fmt.Sprintf("approvals.publishing is %s", resolved.Config.Approvals.Publishing),
		}
	}
	branch := ""
	if result, err := d.run(ctx, repository, "git", "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil && result.Status == execution.ProcessSucceeded {
		branch = strings.TrimSpace(result.Stdout)
	}
	if branch == "" {
		return Finding{
			Check:   upToDateCheck,
			Status:  StatusWarning,
			Summary: "the target branch could not be told from the repository's checkout, so whether GitHub requires branches to be up to date with it before merging was not asked",
			Remedy:  fmt.Sprintf("git -C %s switch <the target branch>, then run yoyo doctor again", shellQuote(repository)),
		}
	}
	forge := publish.GitHub{Runner: d.env.Runner, Dir: repository, Remote: resolved.Config.Execution.Remote, PushRemote: resolved.Config.Execution.PushRemote}
	requirement, err := forge.UpToDateRequired(ctx, branch)
	remedy := fmt.Sprintf("a person with administrator rights on the repository turns on \"Require branches to be up to date before merging\" in the rule protecting %s on GitHub (Settings, then Branches or Rules); the harness never changes repository settings", branch)
	if err != nil {
		return Finding{
			Check:   upToDateCheck,
			Status:  StatusWarning,
			Summary: fmt.Sprintf("whether GitHub requires branches to be up to date with %s before merging could not be read", branch),
			Detail:  err.Error(),
			Remedy:  "check the setting by hand: " + remedy,
		}
	}
	if !requirement.Required {
		return Finding{
			Check:  upToDateCheck,
			Status: StatusWarning,
			Summary: fmt.Sprintf("GitHub does not require branches to be up to date with %s before merging, so a merge that lands between the harness reading %s and its own merge is not stopped by GitHub",
				branch, branch),
			Detail: "the merge queue still rebuilds a candidate whenever it sees the target move, and reports a landing that differs from the candidate it checked; this setting closes the moment between its reading and its merge",
			Remedy: remedy,
		}
	}
	return Finding{
		Check:   upToDateCheck,
		Status:  StatusOK,
		Summary: fmt.Sprintf("GitHub requires branches to be up to date with %s before merging", branch),
		Detail:  "required by the " + requirement.By,
	}
}
