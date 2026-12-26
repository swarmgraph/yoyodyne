package execution

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The sample secrets below are made up, in the formats each provider issues,
// and every one is put together from pieces while the test runs: a sample
// written out whole is one the forge's secret scanner refuses a push over, so
// no file here may carry one.

// sampleKey is a made-up key: the prefix a provider gives one, then n letters
// from fill.
func sampleKey(prefix, fill string, n int) string {
	return prefix + strings.Repeat(fill, n/len(fill)+1)[:n]
}

// sampleJWT is a made-up JSON web token: a header and a payload that are each
// base64url JSON, and a signature.
func sampleJWT(payload string) string {
	return strings.Join([]string{"ey" + "JhbGciOiJSUzI1NiJ9", "ey" + "J" + payload, sampleKey("", "c2lnbmF0dXJl", 20)}, ".")
}

var (
	anthropicAPIKey     = sampleKey("sk-"+"ant-"+"api03-", "Q2xhdWRlS2V5", 60)
	anthropicInvalidKey = sampleKey("sk-"+"ant-"+"api03-", "SW52YWxpZA", 48)
	anthropicAccess     = sampleKey("sk-"+"ant-"+"oat01-", "T2F1dGhB", 48)
	anthropicRefresh    = sampleKey("sk-"+"ant-"+"ort01-", "UmVmcmVzaA", 48)
	anthropicSession    = sampleKey("sk-"+"ant-"+"sid01-", "U2Vzc2lvbg", 48)
	openAIProjectKey    = sampleKey("sk-"+"proj-", "T3BlbkFJ", 48)
	openAIKey           = sampleKey("sk-", "QWJjRGVm", 48)
	gitHubToken         = sampleKey("gh"+"p_", "R2l0SHVi", 36)
	gitHubFineGrained   = sampleKey("github"+"_pat_", "R2l0SHVi", 60)
	chatGPTAccessToken  = sampleJWT("zdWIiOiJ1c2VyLWV4YW1wbGUifQ")
	chatGPTIDToken      = sampleJWT("lbWFpbCI6ImV4YW1wbGUifQ")
	codexRefreshToken   = sampleKey("rt"+"_", "UmVmcmVzaA", 24)
	headerKey           = sampleKey("Example", "KeyNotGiven", 30)
	gatewayToken        = sampleKey("gateway-", "0a1b2c3d", 24)
	callbackToken       = sampleKey("", "QWNjZXNz", 24)
	accountID           = "6f1c0b3e-" + "9a2d-4e5f-8a7b-" + "1c2d3e4f5a6b"
	proxyCredentials    = "dXNlcjpl" + "eGFtcGxlLXBhc3N3b3Jk"
)

// providerFailureOutput is what Claude Code and Codex print when they fail,
// sign-in and authentication failures first, each line carrying a secret the
// harness never held: none of these values is in its environment, so only the
// shapes can remove them.
func providerFailureOutput() []struct {
	name   string
	line   string
	secret string
	// kept is what a reader still needs from the line and has to survive.
	kept string
} {
	return []struct {
		name   string
		line   string
		secret string
		kept   string
	}{
		// Claude Code.
		{
			name:   "claude: API key in an environment echo",
			line:   "ANTHROPIC_API_KEY=" + anthropicAPIKey,
			secret: anthropicAPIKey,
			kept:   "ANTHROPIC_API_KEY=",
		},
		{
			name:   "claude: invalid API key echoed in an authentication error",
			line:   `API Error: 401 {"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key: ` + anthropicInvalidKey + `"},"request_id":"req_011CUa1b2c3d4e5f"}`,
			secret: anthropicInvalidKey,
			kept:   "authentication_error",
		},
		{
			name:   "claude: request headers dumped by the HTTP client",
			line:   `headers: { 'x-api-key': '` + headerKey + `', 'anthropic-version': '2023-06-01' }`,
			secret: headerKey,
			kept:   "anthropic-version",
		},
		{
			name:   "claude: OAuth access token in an authorization header",
			line:   `[DEBUG] POST https://api.anthropic.com/v1/messages "Authorization": "Bearer ` + anthropicAccess + `"`,
			secret: anthropicAccess,
			kept:   "Bearer",
		},
		{
			name:   "claude: OAuth refresh failing with the refresh token",
			line:   `OAuth token refresh failed: {"refresh_token":"` + anthropicRefresh + `","error":"invalid_grant"} · Please run /login`,
			secret: anthropicRefresh,
			kept:   "Please run /login",
		},
		{
			name:   "claude: session cookie",
			line:   "Cookie: sessionKey=" + anthropicSession + "; lastActiveOrg=0f1e2d3c",
			secret: anthropicSession,
			kept:   "Cookie:",
		},
		{
			name:   "claude: auth token in the environment-style setting",
			line:   "Invalid bearer token: ANTHROPIC_AUTH_TOKEN=" + gatewayToken,
			secret: gatewayToken,
			kept:   "Invalid bearer token",
		},
		// Codex.
		{
			name:   "codex: OpenAI project key",
			line:   "ERROR: unexpected status 401 Unauthorized: Incorrect API key provided: " + openAIProjectKey,
			secret: openAIProjectKey,
			kept:   "401 Unauthorized",
		},
		{
			name:   "codex: OpenAI key in an environment echo",
			line:   "OPENAI_API_KEY=" + openAIKey,
			secret: openAIKey,
			kept:   "OPENAI_API_KEY=",
		},
		{
			name:   "codex: ChatGPT access token as a bearer header",
			line:   "2026-11-05T15:04:05.000Z TRACE codex_core::client: request headers: authorization: Bearer " + chatGPTAccessToken,
			secret: chatGPTAccessToken,
			kept:   "request headers",
		},
		{
			name:   "codex: ChatGPT account id header",
			line:   `request headers: {"chatgpt-account-id": "` + accountID + `", "originator": "codex_cli_rs"}`,
			secret: accountID,
			kept:   "codex_cli_rs",
		},
		{
			name:   "codex: login tokens from its auth file",
			line:   `failed to refresh token: {"tokens":{"id_token":"` + chatGPTIDToken + `","refresh_token":"` + codexRefreshToken + `"}}`,
			secret: chatGPTIDToken,
			kept:   "failed to refresh token",
		},
		{
			name:   "codex: refresh token that is not a JWT",
			line:   `failed to refresh token: {"tokens":{"refresh_token":"` + codexRefreshToken + `"}}`,
			secret: codexRefreshToken,
			kept:   "failed to refresh token",
		},
		{
			name:   "codex: OAuth callback carrying a token in its query",
			line:   "Error logging in: callback http://localhost:1455/auth/callback?access_token=" + callbackToken + "&state=abc",
			secret: callbackToken,
			kept:   "Error logging in",
		},
		{
			name:   "codex: basic credentials for a proxy",
			line:   "stream error: Proxy-Authorization: Basic " + proxyCredentials,
			secret: proxyCredentials,
			kept:   "Proxy-Authorization: Basic",
		},
		// Either: a session's own tools.
		{
			name:   "a GitHub token a tool printed",
			line:   "fatal: Authentication failed for 'https://" + gitHubToken + "@github.com/example/repo.git/'",
			secret: gitHubToken,
			kept:   "Authentication failed",
		},
		{
			name:   "a fine-grained GitHub token a tool printed",
			line:   "gh: HTTP 401: Bad credentials, using " + gitHubFineGrained,
			secret: gitHubFineGrained,
			kept:   "Bad credentials",
		},
	}
}

func TestRedactorRemovesSecretsProvidersPrintWhenTheyFail(t *testing.T) {
	t.Parallel()

	for _, test := range providerFailureOutput() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := NewRedactor().WithSecretShapes().Redact(test.line)
			if strings.Contains(got, test.secret) {
				t.Fatalf("the secret survived redaction:\n%s", got)
			}
			if !strings.Contains(got, redactedMarker) {
				t.Fatalf("nothing says a secret was removed:\n%s", got)
			}
			if !strings.Contains(got, test.kept) {
				t.Fatalf("redaction removed %q, which a reader needs:\n%s", test.kept, got)
			}
		})
	}
}

// What providers print when they fail without a secret in it is what a reader
// of the failure needs, so redaction leaves it exactly as it was.
func TestRedactorLeavesOrdinaryFailureOutputAlone(t *testing.T) {
	t.Parallel()

	for _, line := range []string{
		"Invalid API key · Please run /login",
		"OAuth token has expired. Please obtain a new token or refresh your existing token.",
		"No conversation found with session ID: 01a106a4-5b6c-4d7e-8f90-a1b2c3d4e5f6",
		"Your access token could not be refreshed because your refresh token was already used. Please log out and sign in again.",
		`ERROR: unexpected status 401 Unauthorized: {"error":{"message":"Incorrect API key provided: sk-proj-********************abcd.","code":"invalid_api_key"}}`,
		`{"type":"result","session_id":"8198e890-0145-412b-a89a-d77e30f778d1","usage":{"input_tokens":1234,"output_tokens":56},"apiKeySource":"none"}`,
		"stream disconnected before completion: error sending request for url (https://chatgpt.com/backend-api/codex/responses)",
		`"api_key": null, "token": "short"`,
		"merge commit 412243ec3f0a9b1c2d3e4f5a6b7c8d9e0f1a2b3c",
	} {
		if got := NewRedactor().WithSecretShapes().Redact(line); got != line {
			t.Errorf("Redact() changed output with no secret in it:\n got %s\nwant %s", got, line)
		}
	}
}

// A value the redactor was given and a secret found by its shape are both
// removed from one line, and a value already replaced is not replaced again.
func TestRedactorRemovesGivenValuesAndShapesTogether(t *testing.T) {
	t.Parallel()

	got := NewRedactor("given-secret-value").WithSecretShapes().Redact("given-secret-value Authorization: Bearer given-secret-value " + anthropicAPIKey)
	want := "[REDACTED] Authorization: Bearer [REDACTED] [REDACTED]"
	if got != want {
		t.Fatalf("Redact() = %q, want %q", got, want)
	}
}

// The process runner applies the shapes to what a process writes to standard
// error, which is where the last lines on a failed run's tracker notes are taken
// from, with no secret value given to it at all.
func TestProcessRunnerRedactsSecretsAProviderPrintsToStandardError(t *testing.T) {
	t.Parallel()

	output := providerFailureOutput()
	var lines []string
	for _, test := range output {
		lines = append(lines, test.line)
	}
	command := helperCommand("stderr-lines", strings.Join(lines, "\n"))
	command.Redactor = NewRedactor().WithSecretShapes()
	result, err := (OSProcessRunner{}).Run(context.Background(), command, nil)
	if err != nil || result.Status != ProcessFailed {
		t.Fatalf("Run = %#v, %v", result, err)
	}
	for _, test := range output {
		if strings.Contains(result.Stderr, test.secret) {
			t.Errorf("%s: the secret reached the process result's standard error:\n%s", test.name, result.Stderr)
		}
	}
	if strings.Count(result.Stderr, redactedMarker) < len(output) {
		t.Fatalf("standard error does not carry every line, redacted:\n%s", result.Stderr)
	}
}

// A Redactor is applied to every line of a provider's JSON output, not only to
// standard error, and one line that is no longer JSON fails the whole provider
// call. So text a session reads that holds a credential-looking value right
// before a quote, which arrives with that quote escaped, is redacted without
// taking the escape with it, and a line carrying a provider's failure output is
// still JSON once the secret in it is gone.
func TestRedactorKeepsAProviderStreamLineValidJSON(t *testing.T) {
	t.Parallel()

	streamLine := func(t *testing.T, text string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"content": []map[string]any{{"type": "tool_result", "content": text}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}

	for _, text := range []string{
		`env := []string{"GH_TOKEN=fixture-token"}`,
		`curl -H "Authorization: Bearer abcdefgh12" https://api.github.com/user`,
		`curl -H "Authorization: Bearer $TOKEN" -H "x-api-key: $ANTHROPIC_API_KEY"`,
		`{"api_key":"abcdefgh12345678","password":"hunter2hunter2"}`,
		"OPENAI_API_KEY=\"abcdefgh12345678\"\tnext\u0026more",
	} {
		line := streamLine(t, text)
		got := NewRedactor().WithSecretShapes().Redact(line)
		if !json.Valid([]byte(got)) {
			t.Errorf("redaction left a stream line that is not JSON:\n before %s\n  after %s", line, got)
		}
	}

	for _, test := range providerFailureOutput() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := NewRedactor().WithSecretShapes().Redact(streamLine(t, test.line))
			if !json.Valid([]byte(got)) {
				t.Fatalf("redaction left a stream line that is not JSON:\n%s", got)
			}
			var decoded struct {
				Message struct {
					Content []struct {
						Content string `json:"content"`
					} `json:"content"`
				} `json:"message"`
			}
			if err := json.Unmarshal([]byte(got), &decoded); err != nil {
				t.Fatal(err)
			}
			if text := decoded.Message.Content[0].Content; strings.Contains(text, test.secret) {
				t.Fatalf("the secret survived redaction of the escaped line:\n%s", text)
			}
		})
	}
}

// A credential name followed by an escaped line break or tab, as in a YAML file
// a session reads where "authorization:" or "password:" ends its line, has the
// value after the break removed, and the stream line still decodes: the
// backslash of the escape is never taken without the letter after it, which
// would leave `\[REDACTED]`, not a JSON escape, and fail the whole provider call.
// An escaped quote after the name still has the value removed too.
func TestRedactorMasksAValueAfterAnEscapedLineBreakAndKeepsTheLineJSON(t *testing.T) {
	t.Parallel()

	secret := sampleKey("", "TGluZUJyZWFr", 24)
	streamLine := func(t *testing.T, text string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"content": []map[string]any{{"type": "tool_result", "content": text}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}

	type textCase struct {
		name string
		text string
		// masked says the secret is in the text and has to be gone afterwards.
		masked bool
	}
	var cases []textCase
	for _, key := range []string{"authorization", "Proxy-Authorization", "password", "token", "api_key", "OPENAI_API_KEY", "client_secret"} {
		for _, brk := range []string{"\n", "\t", "\r", "\r\n", "\n    ", " \n\t"} {
			cases = append(cases,
				textCase{name: key + " then a break before the value", text: "headers:\n  " + key + ":" + brk + secret + "\nnext: line", masked: true},
				textCase{name: key + " then a break and a quoted value", text: key + ":" + brk + `"` + secret + `"`, masked: true},
				textCase{name: key + " ending its line before a list", text: "auth:\n  " + key + ":" + brk + "  - name: x\n  - y", masked: false},
				textCase{name: key + " ending the text", text: key + ":" + brk, masked: false},
			)
		}
	}
	cases = append(cases,
		textCase{name: "authorization header with an escaped quote", text: `authorization: "Bearer ` + secret + `"`, masked: true},
		textCase{name: "quoted authorization name and value", text: `{"authorization": "Bearer ` + secret + `"}`, masked: true},
		textCase{name: "quoted password name and value", text: `{"password":"` + secret + `"}`, masked: true},
		textCase{name: "authorization scheme then a break", text: "authorization: Bearer\n" + secret, masked: true},
		textCase{name: "escaped backslash after the name", text: `token:\` + secret, masked: false},
		textCase{name: "escaped backslash then n after the name", text: `password:\n` + secret, masked: false},
	)

	for _, test := range cases {
		line := streamLine(t, test.text)
		got := NewRedactor().WithSecretShapes().Redact(line)
		if !json.Valid([]byte(got)) {
			t.Errorf("%s: redaction left a stream line that is not JSON:\n before %s\n  after %s", test.name, line, got)
			continue
		}
		var decoded struct {
			Message struct {
				Content []struct {
					Content string `json:"content"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(got), &decoded); err != nil {
			t.Errorf("%s: %v", test.name, err)
			continue
		}
		text := decoded.Message.Content[0].Content
		if test.masked && strings.Contains(text, secret) {
			t.Errorf("%s: the secret survived redaction:\n%s", test.name, text)
		}
		if test.masked && !strings.Contains(text, redactedMarker) {
			t.Errorf("%s: nothing says a secret was removed:\n%s", test.name, text)
		}
	}
}

// A provider key, a JSON web token, or a GitHub token that begins a line of a
// tool's output arrives on the raw stream line right after an escaped break or
// tab, which ends in a letter, so there is no word boundary before it. Each is
// still removed, the escape is kept whole so the line still decodes, and a word
// that merely ends in n, r, or t right before the same prefix is left alone.
func TestRedactorMasksPrefixedSecretsAfterAnEscapedLineBreak(t *testing.T) {
	t.Parallel()

	streamLine := func(t *testing.T, text string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"content": []map[string]any{{"type": "tool_result", "content": text}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	decode := func(t *testing.T, line string) string {
		t.Helper()
		var decoded struct {
			Message struct {
				Content []struct {
					Content string `json:"content"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &decoded); err != nil {
			t.Fatalf("redaction left a stream line that is not JSON: %v\n%s", err, line)
		}
		return decoded.Message.Content[0].Content
	}

	secrets := []struct {
		name   string
		secret string
	}{
		{"Anthropic API key", anthropicAPIKey},
		{"OpenAI key", openAIKey},
		{"OpenAI project key", openAIProjectKey},
		{"JSON web token", chatGPTAccessToken},
		{"GitHub token", gitHubToken},
		{"fine-grained GitHub token", gitHubFineGrained},
	}
	for _, test := range secrets {
		for brk, escape := range map[string]string{"\n": `\n`, "\r": `\r`, "\t": `\t`, "\r\n": `\n`} {
			text := "output:" + brk + test.secret + brk + "next line"
			line := streamLine(t, text)
			if !strings.Contains(line, escape+test.secret) {
				t.Fatalf("%s: the stream line does not put the escape right before the secret:\n%s", test.name, line)
			}
			got := decode(t, NewRedactor().WithSecretShapes().Redact(line))
			if strings.Contains(got, test.secret) {
				t.Errorf("%s after %q: the secret survived redaction:\n%q", test.name, brk, got)
			}
			if want := "output:" + brk + redactedMarker + brk + "next line"; got != want {
				t.Errorf("%s after %q: Redact() decoded to %q, want %q", test.name, brk, got, want)
			}
		}
	}

	// The same prefixes straight after a word ending in n, r, or t, with no
	// escape in between, are part of that word and are not secrets.
	for _, text := range []string{
		"tasksn" + "sk-" + strings.Repeat("a", 24),
		"return" + "sk-" + strings.Repeat("A1b2", 6),
		"filter" + "eyJ" + "hbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2Vy.c2lnbmF0dXJl",
		"commit" + "gh" + "p_" + strings.Repeat("Ab1", 12),
		"partn" + "github" + "_pat_" + strings.Repeat("Ab1", 12),
	} {
		line := streamLine(t, text)
		if got := NewRedactor().WithSecretShapes().Redact(line); got != line {
			t.Errorf("Redact() changed a word that only looks like a secret:\n got %s\nwant %s", got, line)
		}
	}
}

// A bearer token, or a named credential, that begins a line of a tool's output
// arrives on the raw stream line right after an escaped break or tab, where
// there is no word boundary. Each is removed there as it is at the start of the
// text and in ordinary text, the scheme or name and the escape are kept so the
// line still decodes, and a word that merely ends in "bearer" is left alone.
func TestRedactorMasksBearerTokensAndNamedCredentialsAfterAnEscapedLineBreak(t *testing.T) {
	t.Parallel()

	streamLine := func(t *testing.T, text string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"content": []map[string]any{{"type": "tool_result", "content": text}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	decode := func(t *testing.T, line string) string {
		t.Helper()
		var decoded struct {
			Message struct {
				Content []struct {
					Content string `json:"content"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &decoded); err != nil {
			t.Fatalf("redaction left a stream line that is not JSON: %v\n%s", err, line)
		}
		return decoded.Message.Content[0].Content
	}

	token := sampleKey("", "QmVhcmVyTGluZQ", 32) + "4Tz9"
	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		for brk, escape := range map[string]string{"\n": `\n`, "\r": `\r`, "\t": `\t`, "\r\n": `\n`} {
			cases := map[string]struct{ text, want string }{
				"after an escaped line break": {
					text: "output:" + brk + scheme + " " + token + brk + "next line",
					want: "output:" + brk + scheme + " " + redactedMarker + brk + "next line",
				},
				"at the start of the stream": {
					text: scheme + " " + token + brk + "next line",
					want: scheme + " " + redactedMarker + brk + "next line",
				},
				"in ordinary text": {
					text: "sent " + scheme + " " + token + " to the API" + brk,
					want: "sent " + scheme + " " + redactedMarker + " to the API" + brk,
				},
				"across an escaped line break after the scheme": {
					text: "output:" + brk + scheme + brk + token,
					want: "output:" + brk + scheme + brk + redactedMarker,
				},
			}
			for name, test := range cases {
				line := streamLine(t, test.text)
				if name == "after an escaped line break" && !strings.Contains(line, escape+scheme) {
					t.Fatalf("the stream line does not put the escape right before the scheme:\n%s", line)
				}
				got := decode(t, NewRedactor().WithSecretShapes().Redact(line))
				if got != test.want {
					t.Errorf("%s %s after %q: Redact() decoded to %q, want %q", scheme, name, brk, got, test.want)
				}
				// The same text outside a stream line, as standard error carries it.
				if got := NewRedactor().WithSecretShapes().Redact(test.text); got != test.want {
					t.Errorf("%s %s after %q, raw: Redact() = %q, want %q", scheme, name, brk, got, test.want)
				}
			}
		}
	}

	// A whole bearer token after an escaped line break is found as one too.
	line := streamLine(t, "output:\nBearer "+token)
	if found := FindCompleteSecrets(line); len(found) != 1 || found[0].Kind != SecretBearerToken || line[found[0].Start:found[0].End] != token {
		t.Errorf("FindCompleteSecrets(%s) = %v, want the bearer token", line, found)
	}

	// A named credential that begins a line of the text.
	secret := sampleKey("", "TmFtZWRMaW5l", 24)
	for _, name := range []string{"password", "token", "api_key", "client_secret"} {
		for _, brk := range []string{"\n", "\r", "\t"} {
			text := "config:" + brk + name + ": " + secret + brk + "next: line"
			want := "config:" + brk + name + ": " + redactedMarker + brk + "next: line"
			if got := decode(t, NewRedactor().WithSecretShapes().Redact(streamLine(t, text))); got != want {
				t.Errorf("%s after %q: Redact() decoded to %q, want %q", name, brk, got, want)
			}
		}
	}

	// A word that ends in "bearer", or an escape-like pair that is not one,
	// is not the start of a bearer token.
	for _, text := range []string{
		"unbearer " + token,
		"forbearer " + token,
		`C:\Nbearer ` + token,
		"keychain\ncredential: keychain",
	} {
		line := streamLine(t, text)
		if got := NewRedactor().WithSecretShapes().Redact(line); got != line {
			t.Errorf("Redact() changed text that holds no bearer token:\n got %s\nwant %s", got, line)
		}
	}
}

// A redactor that did not ask for the shapes, such as the empty one Git and the
// tracker run with, leaves secret-shaped text exactly as it was: what they print
// is data the harness reads back, and a rewritten file, diff, or note is no
// longer what was stored.
func TestRedactorWithoutShapesLeavesSecretShapedTextAlone(t *testing.T) {
	t.Parallel()

	output := providerFailureOutput()
	for _, test := range output {
		for _, redactor := range []Redactor{{}, NewRedactor(), NewRedactor("a-value-not-in-the-line")} {
			if got := redactor.Redact(test.line); got != test.line {
				t.Errorf("%s: a redactor without shapes changed the line:\n got %s\nwant %s", test.name, got, test.line)
			}
		}
	}

	var lines []string
	for _, test := range output {
		lines = append(lines, test.line)
	}
	want := strings.Join(lines, "\n") + "\n"
	command := helperCommand("stderr-lines", strings.Join(lines, "\n"))
	command.Redactor = NewRedactor()
	result, err := (OSProcessRunner{}).Run(context.Background(), command, nil)
	if err != nil || result.Status != ProcessFailed {
		t.Fatalf("Run = %#v, %v", result, err)
	}
	if result.Stderr != want {
		t.Fatalf("a process run with an empty redactor did not return its output byte for byte:\n got %q\nwant %q", result.Stderr, want)
	}
}

// A configuration value that names a store, a mode, or a kind of thing is an
// ordinary word, not a credential, so a line showing one reaches whoever reads
// it exactly as written: in a file a session reads from the repository, and in
// a document a role writes in its reply, both of which pass through these
// shapes inside a provider's JSON output.
func TestRedactorLeavesAnOrdinaryConfigurationValueAsWritten(t *testing.T) {
	t.Parallel()

	streamLine := func(t *testing.T, text string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{
			"type":    "user",
			"message": map[string]any{"content": []map[string]any{{"type": "tool_result", "content": text}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}

	for _, text := range []string{
		"      credential: keychain           # or file; never a path",
		"credential: keychain",
		"credentials: macos-keychain",
		`{"credential": "keychain"}`,
		"servers:\n  slack:\n    credential:\n      keychain\n",
		"credentials: environment.variable",
		"account_id: personal-account",
		`{"aws_credentials": "shared-file"}`,
	} {
		for _, line := range []string{text, streamLine(t, text)} {
			redactor := NewRedactor().WithSecretShapes()
			if got := redactor.Redact(line); got != line {
				t.Errorf("Redact() changed an ordinary configuration value:\n got %s\nwant %s", got, line)
			}
			if spans := redactor.Spans(line); len(spans) != 0 {
				t.Errorf("Spans(%q) = %v, want none", line, spans)
			}
		}
	}
}

// A name that says its value is the secret leaves nothing else the value could
// be, so after password, passwd, secret, token, or api_key, and the other names
// of that kind, a value of lowercase words is removed like any other: the
// exception for ordinary words is only for names that say where or how a
// credential is kept.
func TestRedactorRemovesOrdinaryWordsAfterANameThatSaysItsValueIsTheSecret(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		line, secret, kept string
	}{
		{line: "password: correct-horse-battery", secret: "correct-horse-battery", kept: "password: "},
		{line: "passwd=lowercasewords", secret: "lowercasewords", kept: "passwd="},
		{line: "secret: placeholder_value", secret: "placeholder_value", kept: "secret: "},
		{line: "token: placeholder_value", secret: "placeholder_value", kept: "token: "},
		{line: "api_key: environment.variable", secret: "environment.variable", kept: "api_key: "},
		{line: "DB_PASSWORD=opensesame", secret: "opensesame", kept: "DB_PASSWORD="},
		{line: `{"refresh_token": "ordinarywords"}`, secret: "ordinarywords", kept: `{"refresh_token": "`},
		{line: "client_secret:\n  keychain-only\n", secret: "keychain-only", kept: "client_secret:"},
		{line: "credential: keychain\npassword: keychain", secret: "password: keychain", kept: "credential: keychain\npassword: "},
	} {
		for _, line := range []string{test.line, mustJSONString(t, test.line)} {
			redactor := NewRedactor().WithSecretShapes()
			got := redactor.Redact(line)
			if strings.Contains(got, test.secret) || !strings.Contains(got, redactedMarker) {
				t.Errorf("Redact(%q) = %q, want the value after the name removed", line, got)
			}
			if line == test.line && !strings.Contains(got, test.kept) {
				t.Errorf("Redact(%q) = %q, want %q kept", line, got, test.kept)
			}
			if spans := redactor.Spans(line); len(spans) == 0 {
				t.Errorf("Spans(%q) = none, want the value after the name", line)
			}
		}
	}
}

// mustJSONString is text as it appears quoted inside a provider's JSON output.
func mustJSONString(t *testing.T, text string) string {
	t.Helper()
	quoted, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return string(quoted)
}

// Leaving ordinary words alone does not let a real credential through: a
// value with a digit, a capital, or a symbol in it, as every generated token,
// key, and password has, is still removed.
func TestRedactorStillRemovesACredentialBesideAnOrdinaryValue(t *testing.T) {
	t.Parallel()

	secret := sampleKey("", "S2V5Y2hhaW4", 24)
	for _, test := range []struct {
		line, secret, kept string
	}{
		{line: "credential: keychain\ntoken: " + secret, secret: secret, kept: "credential: keychain"},
		{line: "password: hunter2hunter2", secret: "hunter2hunter2"},
		{line: "credential: Keychainpass", secret: "Keychainpass"},
		{line: "secret: lower-case-then.9", secret: "lower-case-then.9"},
		{line: "api_key: double--hyphen", secret: "double--hyphen"},
		{line: "client_secret: trailing-hyphen-", secret: "trailing-hyphen-"},
	} {
		got := NewRedactor().WithSecretShapes().Redact(test.line)
		if strings.Contains(got, test.secret) || !strings.Contains(got, redactedMarker) {
			t.Errorf("the credential survived redaction:\n%s", got)
		}
		if !strings.Contains(got, test.kept) {
			t.Errorf("redaction removed %q:\n%s", test.kept, got)
		}
	}
}

// A path to a file in the repository is never a secret, whatever words its
// names carry, so a document line naming one reaches whoever reads it exactly
// as written: on its own, after a name such as token or secret, in backticks,
// and quoted inside a provider's JSON output. The first line is the one a
// published decision lost, "How the dashboard keeps its token: [REDACTED]".
func TestRedactorLeavesARepositoryPathAsWritten(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"How the dashboard keeps its token: internal/dashboard/token.go",
		"How the dashboard keeps its token: `internal/dashboard/token.go`, and the server.",
		"internal/dashboard/token.go",
		"the token: internal/dashboard/token.go.",
		"secret: internal/secrets/secret_key.go",
		"api_key: ./config/api-keys/README.md",
		"private_key: docs/decisions/harness-secrets-out-of-the-keychain.md",
		"password=internal/password/check",
		"credentials: internal/backend/credentials.go",
		`{"token": "internal/dashboard/token.go"}`,
		"token:\n  internal/dashboard/token.go\n",
	} {
		for _, line := range []string{text, mustJSONString(t, text)} {
			redactor := NewRedactor().WithSecretShapes()
			if got := redactor.Redact(line); got != line {
				t.Errorf("Redact() changed a repository path:\n got %s\nwant %s", got, line)
			}
			if spans := redactor.Spans(line); len(spans) != 0 {
				t.Errorf("Spans(%q) = %v, want none", line, spans)
			}
		}
	}
}

// A document that shows the form of a header, with a placeholder where the
// value goes, is not carrying a secret, so the line passes through as written
// with its punctuation whole: the closing backtick of the second line below is
// what a published guide lost, with its placeholder, to "[REDACTED],".
func TestRedactorLeavesAHeaderShownWithAPlaceholderAsWritten(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"a tool sends it as `Authorization: Bearer <token>` to /api/standing",
		"That port answers only a request carrying, as `Authorization: Bearer <secret>`, the secret",
		"`Authorization: Bearer [REDACTED]`",
		"Authorization: Bearer <token>",
		"Authorization: Bearer ${DASHBOARD_TOKEN}",
		"Authorization: Bearer $GITHUB_TOKEN.",
		"Authorization: Basic <base64-credentials>",
		"token: <dashboard-token>",
		"client_secret: ${CLIENT_SECRET}",
		`{"Authorization": "Bearer <token>"}`,
	} {
		for _, line := range []string{text, mustJSONString(t, text)} {
			redactor := NewRedactor().WithSecretShapes()
			if got := redactor.Redact(line); got != line {
				t.Errorf("Redact() changed a header shown with a placeholder:\n got %s\nwant %s", got, line)
			}
		}
	}
}

// Leaving paths and placeholders alone lets no real value through: a token in
// backticks, a key carrying slashes as base64 does, and a bearer token in a
// header are still removed, and the punctuation around them is kept.
func TestRedactorStillRemovesARealValueBesideAPathOrPlaceholder(t *testing.T) {
	t.Parallel()

	token := sampleKey("", "QmVhcmVyVG9r", 40)
	slashed := sampleKey("wJal", "rXUtnFEMI/K7MDENG/", 36)
	for _, test := range []struct {
		line, secret, want string
	}{
		{line: "as `Authorization: Bearer " + token + "`, the secret", secret: token, want: "as `Authorization: Bearer [REDACTED]`, the secret"},
		{line: "token: `" + token + "`", secret: token, want: "token: `[REDACTED]`"},
		{line: "aws_secret_access_key=" + slashed, secret: slashed, want: "aws_secret_access_key=[REDACTED]"},
		{line: "secret: " + slashed + "/key.go", secret: slashed, want: "secret: [REDACTED]"},
		{line: "token: internal/dashboard/token.go\npassword: hunter2hunter2", secret: "hunter2hunter2", want: "token: internal/dashboard/token.go\npassword: [REDACTED]"},
		{line: "token: <" + token + "!>", secret: token, want: "token: [REDACTED]"},
		{line: "token: $lowercase" + token, secret: token, want: "token: [REDACTED]"},
	} {
		got := NewRedactor().WithSecretShapes().Redact(test.line)
		if strings.Contains(got, test.secret) || got != test.want {
			t.Errorf("Redact(%q)\n got %q\nwant %q", test.line, got, test.want)
		}
	}
}

// A document shows the form of a token by its well-known prefix and an
// ellipsis, as the Slack guide does with xoxb-... and xapp-.... That prefix
// names a kind of token and is never one, so it is left as written, in plain
// text and inside a JSON string, after any name that says its value is a
// secret.
func TestRedactorLeavesATokenPrefixShownWithAnEllipsisAsWritten(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"export SLACK_BOT_TOKEN=xoxb-...   # this process's environment, and nowhere else",
		"export SLACK_APP_TOKEN=xapp-...",
		"SLACK_APP_TOKEN=xapp-…",
		"api_key: sk-...",
		"GITHUB_TOKEN=ghp_....",
		"(token: xoxp-...)",
	} {
		for _, line := range []string{text, mustJSONString(t, text)} {
			if got := NewRedactor().WithSecretShapes().Redact(line); got != line {
				t.Errorf("Redact() changed a token prefix shown with an ellipsis:\n got %s\nwant %s", got, line)
			}
		}
	}
}

// Leaving a bare prefix alone lets no real token through: a token with digits
// before an ellipsis, as an error message cuts one short, a long run of
// letters before one, and a whole token are still removed.
func TestRedactorStillRemovesATokenCutShortWithAnEllipsis(t *testing.T) {
	t.Parallel()

	// The token-shaped values are built from pieces so the source never holds
	// a whole one, which a forge's secret scanning would refuse.
	prefix := "xo" + "xb"
	for _, test := range []struct{ line, secret string }{
		{line: "SLACK_BOT_TOKEN=" + prefix + "-2468013579-AbCdEf...", secret: "2468013579"},
		{line: "SLACK_BOT_TOKEN=" + prefix + "AbCdEfGhIjKlMnOpQr...", secret: "AbCdEfGhIjKlMnOpQr"},
		{line: "SLACK_BOT_TOKEN=" + prefix + "-2468013579-AbCdEfGhIjKlMn", secret: "AbCdEfGhIjKlMn"},
	} {
		got := NewRedactor().WithSecretShapes().Redact(test.line)
		if strings.Contains(got, test.secret) || !strings.Contains(got, redactedMarker) {
			t.Errorf("Redact(%q) = %q, want the token removed", test.line, got)
		}
	}
}
