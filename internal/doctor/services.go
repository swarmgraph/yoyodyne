package doctor

// Whether each part the product declares could actually start.
//
// The services section says which parts of the product run together, and the
// configuration refuses what it can check from the file alone: a Slack service
// over reporting that is off, a dashboard bound outside loopback with a
// generated token. What it cannot check is whether the thing a service needs
// from outside the file is there — the two Slack tokens in their files, the
// dashboard's supplied token in the store the section names — and that is what
// is asked here, one finding per service, so an operator who enabled a part
// reads whether starting the product would start it or start it into a refusal.
//
// Every finding here is a warning and never a problem, for the reason every
// Slack finding is: a part that cannot start reports nothing or serves nothing,
// and no run is stopped by it. The remedy on each is the command that stores
// what is missing.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// checkServices reports each declared service: off, on with what it needs in
// place, or on with what it needs missing and the command that stores it.
func (d *diagnosis) checkServices(ctx context.Context, resolved config.Resolved) []Finding {
	services := resolved.Config.Services
	productID := resolved.Config.Product.ID
	findings := make([]Finding, 0, len(config.ServiceNames))
	for _, name := range config.ServiceNames {
		check := "service:" + string(name)
		if !services.Enabled(name) {
			findings = append(findings, Finding{
				Check:   check,
				Status:  StatusOK,
				Summary: fmt.Sprintf("the %s service is off", name),
				Detail:  fmt.Sprintf("set services.%s.enabled in %s to start it with the product", name, resolved.Path),
			})
			continue
		}
		switch name {
		case config.ServiceSlack:
			findings = append(findings, d.checkSlackService(ctx, productID))
		case config.ServiceDashboard:
			findings = append(findings, d.checkDashboardService(ctx, resolved, productID), dashboardServeFinding(resolved))
		default:
			// The scheduler and the maintenance pass need nothing beyond the
			// configuration that already loaded: an agent to run and a repository
			// to converge are checked above, and are checked whether or not either
			// of these is on.
			findings = append(findings, Finding{
				Check:   check,
				Status:  StatusOK,
				Summary: fmt.Sprintf("the %s service is on, and needs nothing this file does not already state", name),
			})
		}
	}
	return findings
}

// checkSlackService asks the one question the configuration could not: are
// this product's two tokens stored where the sink's launch reads them. It is
// the secrets check the Slack findings already make, read for a different
// purpose — there it says whether reporting can work, here whether the product
// can start this part — and it is asked of the same store the same way, so the
// two findings cannot disagree about one file.
func (d *diagnosis) checkSlackService(ctx context.Context, productID domain.ProductID) Finding {
	const check = "service:slack"
	secrets := d.checkSlackSecrets(ctx, productID)
	if secrets.Status == StatusOK {
		return Finding{
			Check:   check,
			Status:  StatusOK,
			Summary: "the slack service is on, and its tokens are stored",
			Detail:  secrets.Summary,
		}
	}
	return Finding{
		Check:   check,
		Status:  StatusWarning,
		Summary: "the slack service is on and its tokens are not stored, so starting the product would start a sink that refuses to run",
		Detail:  strings.TrimSpace(secrets.Summary + "; " + secrets.Detail),
		Remedy:  secrets.Remedy,
	}
}

// checkDashboardService asks whether the token the dashboard's entry names is
// where it says. A generated token needs nothing stored, so a loopback
// dashboard is healthy on the strength of the file; a supplied one is looked
// for in the store the entry names, and the query never produces the token —
// each file is read as the dashboard reads it, and nothing it holds is printed.
func (d *diagnosis) checkDashboardService(ctx context.Context, resolved config.Resolved, productID domain.ProductID) Finding {
	const check = "service:dashboard"
	entry := resolved.Config.Services.Dashboard
	address := fmt.Sprintf("%s:%d", entry.Bind, entry.Port)
	// Serving the one dashboard alone, the dashboard the supervisor starts
	// neither reads nor needs the stored token, so a store without it is
	// nothing to report (docs/designs/one-dashboard.md, section 5).
	if entry.EffectiveServe() == config.DashboardServeMachine {
		summary := "the dashboard service is on and serves the one dashboard alone, with no page of its own, so it needs no shared token"
		if entry.Token != config.DashboardTokenGenerated {
			summary = fmt.Sprintf("the dashboard service is on and serves the one dashboard alone, so it neither reads nor needs the token services.dashboard.token keeps in the %s", entry.Token)
		}
		return Finding{Check: check, Status: StatusOK, Summary: summary}
	}
	switch entry.Token {
	case config.DashboardTokenKeychain:
		return d.checkDashboardKeychainToken(ctx, resolved, productID, address)
	case config.DashboardTokenFile:
		return d.checkDashboardFileToken(productID, address)
	}
	return Finding{
		Check:   check,
		Status:  StatusOK,
		Summary: fmt.Sprintf("the dashboard service is on, at %s, with a token generated at each start", address),
	}
}

func (d *diagnosis) checkDashboardKeychainToken(ctx context.Context, resolved config.Resolved, productID domain.ProductID, address string) Finding {
	const check = "service:dashboard"
	secret := dashboard.TokenSecret(productID)
	root, err := d.stateRootPath()
	if err != nil {
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: "the dashboard service is on and the state directory its token is kept under could not be found",
			Detail:  err.Error(),
			Remedy:  "export YOYODYNE_STATE_HOME=$HOME/.local/state/yoyodyne",
		}
	}
	// The remedy is the dashboard package's own, so what this prints and what
	// `yoyo dashboard` prints when it refuses to start for want of the file are
	// one command rather than two that have to be kept the same.
	if missing := d.missingSecrets(ctx, secret); len(missing) > 0 {
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: fmt.Sprintf("the dashboard service is on and its token is not stored in %s, so the dashboard refuses to start for want of it", d.secretFile(secret)),
			Detail:  fmt.Sprintf("services.dashboard.token is %q, which this build keeps as a file in the services folder readable by its owner alone rather than in the login keychain; the dashboard at %s reads it under a name that carries the product, so a sibling project's cannot stand in for it", config.DashboardTokenKeychain, address),
			Remedy:  dashboard.KeychainStoreCommand(root, productID),
		}
	}
	return Finding{
		Check:   check,
		Status:  StatusOK,
		Summary: fmt.Sprintf("the dashboard service is on, at %s, and its token is stored in %s", address, d.secretFile(secret)),
	}
}

func (d *diagnosis) checkDashboardFileToken(productID domain.ProductID, address string) Finding {
	const check = "service:dashboard"
	root, err := d.stateRootPath()
	if err != nil {
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: "the dashboard service is on and the state root its token file lives under could not be found",
			Detail:  err.Error(),
			Remedy:  "export YOYODYNE_STATE_HOME=$HOME/.local/state/yoyodyne",
		}
	}
	file := dashboard.TokenFile(root, productID)
	info, err := os.Stat(file)
	legacy := runstate.LegacyDashboardSecret(root, productID, dashboard.TokenFileName)
	_, legacyErr := os.Lstat(legacy)
	switch {
	case err != nil && legacyErr == nil:
		// An earlier build kept it in the product's state directory, which every
		// session the harness starts can read. The dashboard moves it into the
		// services folder as it next reads it; this says so rather than asking
		// for a new token the page would then have to be given.
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: "the dashboard service's token file is still where every session the harness starts can read it; the dashboard moves it into the harness's services folder when it next starts",
			Detail:  fmt.Sprintf("%s is to move to %s", legacy, file),
			Remedy:  fmt.Sprintf("(umask 077 && mkdir -p %s) && mv -f %s %s", shellQuote(filepath.Dir(file)), shellQuote(legacy), shellQuote(file)),
		}
	case err != nil:
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: "the dashboard service is on and its token file is not there, so the dashboard refuses to start for want of it",
			Detail:  fmt.Sprintf("the dashboard at %s reads its token from %s", address, file),
			Remedy:  dashboard.FileStoreCommand(file),
		}
	case info.Size() == 0:
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: "the dashboard service is on and its token file is empty",
			Detail:  file,
			Remedy:  dashboard.FileRewriteCommand(file),
		}
	case info.Mode().Perm()&0o077 != 0:
		return Finding{
			Check:   check,
			Status:  StatusWarning,
			Summary: "the dashboard service's token is readable by other users on this machine",
			Detail:  fmt.Sprintf("%s is mode %04o", file, info.Mode().Perm()),
			Remedy:  fmt.Sprintf("chmod 600 %s", shellQuote(file)),
		}
	}
	return Finding{
		Check:   check,
		Status:  StatusOK,
		Summary: fmt.Sprintf("the dashboard service is on, at %s, and its token is stored", address),
		Detail:  file,
	}
}

// dashboardServeFinding says whom the factory's dashboard serves, and why:
// the configuration's own choice, or the default, which is `machine` while
// the director runs the one dashboard for this machine home and `own`
// otherwise.
func dashboardServeFinding(resolved config.Resolved) Finding {
	const check = "service:dashboard:serve"
	entry := resolved.Config.Services.Dashboard
	serve := entry.EffectiveServe()
	var whom string
	switch serve {
	case config.DashboardServeMachine:
		whom = "the one dashboard alone, with no address of its own a browser is told"
	case config.DashboardServeBoth:
		whom = "its own page and the one dashboard"
	default:
		whom = "its own page alone"
	}
	var why string
	switch {
	case entry.ServeStated:
		why = fmt.Sprintf("as services.dashboard.serve is %q in %s", serve, resolved.Path)
	case entry.ServeTakenFromDirector():
		why = "by default, because the director runs the one dashboard for this machine home; state services.dashboard.serve: own to keep its own page"
	default:
		why = "by default, because the director does not run the one dashboard for this machine home; `yoyo director start` starts it"
	}
	return Finding{
		Check:   check,
		Status:  StatusOK,
		Summary: fmt.Sprintf("the dashboard serves %s (%s)", whom, serve),
		Detail:  why,
	}
}
