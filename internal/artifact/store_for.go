package artifact

import (
	"path"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// StoreFor assembles the artifact store a product configuration describes. It
// is the one place the configuration's homes become a store, shared by the
// commands and by the repository tests, so a home added to the configuration
// cannot be read by one and silently unknown to the other.
//
// What it assembles is the five artifact homes, the parts and guides folders
// among them, the overview's one file, the history folder retired documents
// are moved into, and the invariants directory excluded from them because its files carry the
// identity scheme this one was modeled on rather than this one. The homes are read in the repository the
// product's intent is kept in — the companion intent repository where the
// configuration names one, and repositoryRoot otherwise (config.Product.IntentRoot).
func StoreFor(repositoryRoot string, product config.Product) Store {
	return Store{
		RepositoryRoot:  product.IntentRoot(repositoryRoot),
		CompanionIntent: product.HasIntentRepository(),
		Homes:           []string{product.Specifications, product.Designs, product.Decisions, product.PartsHome(), product.GuidesHome()},
		Excluded:        []string{product.Invariants},
		Overview:        product.OverviewPath(),
		History:         product.HistoryHome(),
		// Which home each kind is filed in, which the list above cannot say: three
		// directories in configuration order do not tell anything which of them a
		// design belongs in. It is read by the write path, where a role has to be
		// told where its own documents go and a document filed in another kind's
		// home has to be refused — "somewhere among the homes" is not an answer
		// either of those can use.
		KindHomes: map[Kind]string{
			KindBrief:         product.Specifications,
			KindGoals:         product.Specifications,
			KindNonGoals:      product.Specifications,
			KindRules:         product.Specifications,
			KindDesign:        product.Designs,
			KindSpecification: product.Designs,
			KindDecision:      product.Decisions,
			KindPart:          product.PartsHome(),
			KindGuide:         product.GuidesHome(),
			// The overview is one file outside every home, filed in the folder
			// that holds it (overview.go).
			KindOverview: path.Dir(product.OverviewPath()),
			// An invariant is filed in its own directory rather than in an artifact
			// home, and that directory is also the invariants store this one writes
			// an invariant through (invariantStore).
			KindInvariant: product.Invariants,
		},
	}
}

// PolicyOf is what a project's configuration requires the operator's approval
// of.
func PolicyOf(approvals config.Approvals, product config.Product) Policy {
	return Policy{Brief: approvals.Brief, Goals: approvals.Goals, Designs: approvals.Designs, SpecificationsHome: product.Specifications}
}
