package backend

import (
	"fmt"
	"net/url"
	"strings"
)

// CodexSettings is the project's `codex` section: the skills and instruction
// files a Codex role is given beside its prompt, and how a Codex run reaches
// its model. Nothing in the account's own Codex settings reaches a run, so what
// a person once declared there for their own use of Codex has to be declared
// here instead (internal/backend/codex/context.go).
type CodexSettings struct {
	NamedContext `yaml:",inline"`
	// ModelProvider is how a Codex run reaches its model where that is not
	// Codex's own OpenAI service. Absent is Codex's own.
	ModelProvider *CodexModelProvider `yaml:"model_provider,omitempty" json:"model_provider,omitempty"`
}

// CodexModelProvider is one model service a Codex run is sent to, in the words
// Codex's own `model_providers` table uses. It carries no credential and names
// no variable that holds one: a run's environment never carries a credential,
// so a service that needs a key is reached through the account's own login
// (RequiresOpenAIAuth) or not at all. It selects where requests go and grants
// no tool, sandbox, or approval.
type CodexModelProvider struct {
	// Name is what Codex shows for the service.
	Name string `yaml:"name" json:"name"`
	// BaseURL is the address requests are sent to.
	BaseURL string `yaml:"base_url" json:"base_url"`
	// WireAPI is the protocol the service speaks, `responses` or `chat`.
	// Empty is Codex's own default.
	WireAPI string `yaml:"wire_api,omitempty" json:"wire_api,omitempty"`
	// RequiresOpenAIAuth sends the account's own Codex login with each request.
	RequiresOpenAIAuth bool `yaml:"requires_openai_auth,omitempty" json:"requires_openai_auth,omitempty"`
}

// CodexModelProviderID is the key the harness gives the declared service in
// the settings it writes for a run. It is fixed, so no name a person chose in
// their own settings can be selected by it.
const CodexModelProviderID = "yoyodyne"

// Problems is what is wrong with a declared service, each naming the key.
func (p *CodexModelProvider) Problems(section string) []string {
	if p == nil {
		return nil
	}
	var problems []string
	if strings.TrimSpace(p.Name) == "" {
		problems = append(problems, section+".model_provider.name is empty")
	}
	if parsed, err := url.Parse(strings.TrimSpace(p.BaseURL)); err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		problems = append(problems, fmt.Sprintf("%s.model_provider.base_url %q is not an http or https address", section, p.BaseURL))
	}
	switch p.WireAPI {
	case "", "responses", "chat":
	default:
		problems = append(problems, fmt.Sprintf("%s.model_provider.wire_api %q is neither responses nor chat", section, p.WireAPI))
	}
	return problems
}
