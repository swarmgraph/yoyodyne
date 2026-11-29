package runstate

// A merge queue candidate's review made a second time on another model
// (execution.reviewer_models.shadow_merge_queue).
//
// The shadow review is recorded beside the review that counts and decides
// nothing: nothing that judges, lands, hands back or holds a candidate reads
// it, and it is never review evidence for the candidate. It is what a trial of
// moving the merge queue's review onto a cheaper model is read from, so the
// development manager can see whether the cheaper reviewer sends back the
// changes the counting reviewer sends back.
//
// It is deliberately left out of a generation's validation and of the rules on
// what a later write may change: a shadow record that is malformed or missing
// must never make a generation unreadable or refuse a write the queue needs.
// The worker bounds its text as it records it instead.

import (
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// MergeQueueShadowReview is one candidate's shadow review.
type MergeQueueShadowReview struct {
	// Binding is the generation the shadow reviewed, as its counting review
	// names it.
	Binding    string     `json:"binding"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// Model is the model the shadow was asked to review on, and ResolvedModel
	// what the provider reported serving.
	Model         string `json:"model"`
	ResolvedModel string `json:"resolved_model,omitempty"`
	// Provider and AccountAlias are what the shadow was made on, which is what
	// the counting review was made on.
	Provider     domain.Backend `json:"provider,omitempty"`
	AccountAlias string         `json:"account_alias,omitempty"`
	// Decision is the shadow's verdict, in the review package's words, and empty
	// where it reached none; Problem then says why.
	Decision string    `json:"decision,omitempty"`
	Summary  string    `json:"summary,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
	Problem  string    `json:"problem,omitempty"`
	// Sessions are the provider sessions the shadow ran in. Each line it wrote to
	// the cost log names one of them and is marked as a comparison, which is how
	// its cost is read back as the shadow's own.
	Sessions []string `json:"sessions,omitempty"`
}

// Reached reports a shadow review that reached a verdict.
func (s *MergeQueueShadowReview) Reached() bool {
	return s != nil && s.FinishedAt != nil && s.Decision != "" && s.Problem == ""
}
