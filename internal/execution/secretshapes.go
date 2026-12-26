package execution

import (
	"regexp"
	"strings"
)

// RedactedMarker is what every redaction leaves in place of the secret. It is
// exported so a caller holding text a role wrote can tell the role where a
// value was replaced, rather than letting the change pass silently.
const RedactedMarker = "[REDACTED]"

const redactedMarker = RedactedMarker

// secretShape is one kind of secret recognized by how it looks rather than by
// its value. keep is the replacement template: it keeps whatever names the
// secret, such as a header's name, and puts the marker where the value was.
//
// ordinary, where it is set, is asked about the pattern's second group, the
// value, and a match whose value it accepts is left as it was.
type secretShape struct {
	pattern  *regexp.Regexp
	keep     string
	ordinary func(value string) bool
}

// find returns the submatch indexes of every match of the shape in text that
// is a secret, leaving out any whose value is ordinary.
func (s secretShape) find(text string) [][]int {
	matches := s.pattern.FindAllStringSubmatchIndex(text, -1)
	if s.ordinary == nil {
		return matches
	}
	kept := matches[:0]
	for _, match := range matches {
		if len(match) >= 6 && match[4] >= 0 && s.ordinary(text[match[4]:match[5]]) {
			continue
		}
		kept = append(kept, match)
	}
	return kept
}

// replace puts the marker in place of every secret of this shape in text.
func (s secretShape) replace(text string) string {
	matches := s.find(text)
	if len(matches) == 0 {
		return text
	}
	out := make([]byte, 0, len(text))
	last := 0
	for _, match := range matches {
		out = append(out, text[last:match[0]]...)
		out = s.pattern.ExpandString(out, s.keep, text, match)
		last = match[1]
	}
	return string(append(out, text[last:]...))
}

// ordinaryWord reports a value made only of lowercase letters, in one word or
// several joined by single hyphens, underscores, or dots: keychain, file,
// macos-keychain. That is how a configuration value naming a store, a mode, or
// a kind of thing reads, and documents and examples have to be able to show
// one, such as "credential: keychain", exactly as written. A token, key, or
// generated password is not one: of random strings eight characters long, one
// in a thousand is all lowercase letters with no digit or capital, and fewer
// the longer they are. It is asked only after a name that says where or how a
// credential is kept (namedCredentialShape). After a name that says its value
// is the secret, such as password or token, no value is ordinary, so a password
// a person chose as lowercase words alone is still removed.
func ordinaryWord(value string) bool {
	if value == "" {
		return false
	}
	separated := true
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			separated = false
		case r == '-' || r == '_' || r == '.':
			if separated {
				return false
			}
			separated = true
		default:
			return false
		}
	}
	return !separated
}

// notSecretValue reports a value after a secret's name that cannot be the
// secret itself: a placeholder or a path to a file. Text a role writes names
// files and shows the form of a header, and a document that came back with
// either replaced would no longer say what its writer wrote.
func notSecretValue(value string) bool {
	return placeholder(value) || filePath(value)
}

// placeholder reports a value that stands for a secret rather than being one:
// the marker itself, a name in angle brackets such as <token> or <secret>, an
// ellipsis, a token's well-known prefix followed by an ellipsis such as
// xoxb-... (elidedPrefix), or a reference to an environment variable such as
// $GITHUB_TOKEN or ${TOKEN}. No token, key, or password is written with angle
// brackets around it or as a dollar sign before capitals.
func placeholder(value string) bool {
	if elidedPrefix(value) {
		return true
	}
	value = strings.TrimRight(value, ".:)")
	switch {
	case value == redactedMarker, value == "…", value == "...":
		return true
	case strings.HasPrefix(value, "<") && strings.HasSuffix(value, ">"):
		return len(value) > 2 && placeholderName(value[1:len(value)-1], true)
	case strings.HasPrefix(value, "${") && strings.HasSuffix(value, "}"):
		return len(value) > 3 && placeholderName(value[2:len(value)-1], false)
	case strings.HasPrefix(value, "$"):
		return len(value) > 1 && placeholderName(value[1:], false)
	}
	return false
}

// elidedPrefix reports a value that is only the start of a token followed by
// an ellipsis, as a document shows the form of one: xoxb-..., xapp-…, sk-...,
// ghp_.... What comes before the ellipsis is at most sixteen letters, hyphens
// and underscores, which is a prefix that names a kind of token and never the
// token itself: every token, key, and generated password carries digits or is
// far longer. A value with a digit before its ellipsis, such as a real token
// cut short in an error message, is not one of these and is still removed.
func elidedPrefix(value string) bool {
	value = strings.TrimRight(value, ":)")
	var prefix string
	switch {
	case strings.HasSuffix(value, "..."):
		prefix = strings.TrimRight(value, ".")
	case strings.HasSuffix(value, "…"):
		prefix = strings.TrimRight(strings.TrimSuffix(value, "…"), ".")
	default:
		return false
	}
	if prefix == "" || len(prefix) > 16 {
		return false
	}
	for _, r := range prefix {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// headerSchemeWord reports a value that is only the name of a scheme an
// authorization header carries, which is never itself a credential.
func headerSchemeWord(value string) bool {
	switch strings.ToLower(value) {
	case "bearer", "basic", "token", "digest":
		return true
	}
	return false
}

// placeholderName reports a placeholder's name: letters, digits, and the joining
// characters of a name. A name in angle brackets may be in any case and joined
// by hyphens or dots; an environment variable's is capitals, digits, and
// underscores, as the shell's convention for them is.
func placeholderName(name string, bracketed bool) bool {
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
		case bracketed && (r >= 'a' && r <= 'z' || r == '-' || r == '.'):
		default:
			return false
		}
	}
	return true
}

// filePath reports a value that is a path to a file or folder, such as
// internal/dashboard/token.go or docs/guides, wherever a word like token, secret
// or key appears in its names. It has at least one slash between names, each
// of letters, digits, dots, hyphens, and underscores, and either every name is
// lowercase or the last one ends in an extension such as .go or .md. A key that
// carries slashes, such as a cloud provider's secret access key, is base64:
// mixed case with no dot, so it is neither, and is still removed. A leading
// "./" or "/", and punctuation ending a sentence after it, are allowed.
func filePath(value string) bool {
	value = strings.TrimRight(value, ".:)")
	value = strings.TrimPrefix(value, "./")
	value = strings.TrimPrefix(value, "/")
	names := strings.Split(value, "/")
	if len(names) < 2 {
		return false
	}
	lowercase := true
	for _, name := range names {
		if name == "" {
			return false
		}
		for _, r := range name {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			case r >= 'A' && r <= 'Z':
				lowercase = false
			default:
				return false
			}
		}
	}
	return lowercase || fileExtension(names[len(names)-1])
}

// fileExtension reports a name ending in a dot and one to eight letters and
// digits, at least one of them a letter, after something before the dot.
func fileExtension(name string) bool {
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 || len(name)-dot-1 < 1 || len(name)-dot-1 > 8 {
		return false
	}
	letter := false
	for _, r := range name[dot+1:] {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return letter
}

// secretShapes are the secrets a provider can print that the harness never
// held. A Redactor's values come from the harness's own environment, but Claude
// Code and Codex keep their logins in stores of their own — the keychain,
// ~/.codex/auth.json — so an API key, an OAuth access or refresh token, or a
// request's authorization header that one of them prints when it fails is a
// value no Redactor was given. The last lines a failed session wrote to
// standard error go onto the item's tracker notes, which are published with the
// repository, so these are removed by shape wherever a Redactor asks for it
// (WithSecretShapes): the provider adapters' output, and the failure text the
// pipeline writes onto those notes.
//
// Each shape is specific enough that ordinary output survives it: a session id,
// a commit, or a token count is not one. The value class of each excludes
// brackets, so a value already replaced is never replaced again, and excludes
// the backslash: a Redactor is applied to every line of a provider's JSON
// output as well as to standard error, and a value that took the backslash of
// an escaped quote with it would leave the line unreadable JSON, which fails the
// whole provider call. A name may be followed by an escaped quote for the same
// reason, so a field quoted inside a JSON string is still recognized.
//
// For the same reason a backslash is only ever taken as the whole of an escape:
// one before a quote, or an escaped line break or tab (\n, \r, \t) between a
// name and its value, as in a YAML file a session reads where "password:" ends
// its line. Taking a backslash alone would leave it before the marker, and
// `\[` is not a JSON escape. Skipping escaped line breaks also means a value on
// the line after its name is still found and removed.
//
// The shapes recognized by a prefix alone begin where shapeStart says.
var secretShapes = []secretShape{credentialHeaderShape, bearerShape, namedSecretShape, namedCredentialShape, providerKeyShape, webTokenShape, gitHubTokenShape}

var (
	// An authorization header, in any of the forms a client prints one: HTTP,
	// JSON, a JavaScript object, or an environment-style assignment. The scheme
	// is kept so a reader can still tell a bearer token from basic credentials,
	// and a value already replaced is matched as itself so the scheme is not
	// taken for the value. A value that only stands for one, such as
	// `Authorization: Bearer <token>` in a document, is left (placeholder), and
	// so is a scheme taken as the value because what follows it is no value,
	// as where JSON writes that placeholder's brackets as escapes.
	credentialHeaderShape = secretShape{
		pattern:  regexp.MustCompile(`(?i)((?:proxy-)?authorization(?:\\?["'])?\s*[:=](?:\s|\\[nrt])*` + openingQuote + `(?:(?:bearer|basic|token|digest)(?:\s|\\[nrt])+)?)(\[REDACTED\]|[^\s"',;\\\[\]` + "`" + `]+)`),
		keep:     "${1}" + redactedMarker,
		ordinary: func(value string) bool { return placeholder(value) || headerSchemeWord(value) },
	}
	// A bearer token wherever it appears without its header. It begins where
	// shapeStart says, so one that begins a line of the text is found after the
	// escaped line break, and the token may follow its scheme across one too.
	// Only the scheme ignores case, so the escape is never read as \N, \R or \T.
	bearerShape = secretShape{
		pattern: regexp.MustCompile(`(` + shapeStart + `(?i:bearer)(?:\s|\\[nrt])+)[A-Za-z0-9._~+/=-]{8,}`),
		keep:    "${1}" + redactedMarker,
	}
	// A field whose name says its value is a secret: an API key, any token, a
	// secret, a password, a cookie or session key. The name may carry a prefix —
	// x-api-key, OPENAI_API_KEY, refresh_token — and is kept; the last word of it
	// decides which of the two named shapes it is. A value shorter than eight
	// characters, such as null or a count, is not a credential and is left. Any
	// longer value is removed whatever it looks like, ordinary lowercase words
	// included: a name that says its value is the secret leaves nothing else the
	// value could be, so "password: correct-horse-battery" is masked. The two
	// exceptions are values that cannot be a secret: a placeholder standing for
	// one, and a path to a file, as in "its token: internal/dashboard/token.go"
	// (notSecretValue).
	namedSecretShape = secretShape{
		pattern:  regexp.MustCompile(namedFieldStart + `(?:api[_-]?key|access[_-]?key|secret[_-]?key|private[_-]?key|token|secret|password|passwd|session[_-]?key|cookie)` + namedFieldEnd),
		keep:     "${1}" + redactedMarker,
		ordinary: notSecretValue,
	}
	// A field whose name says where or how a credential is kept, or which
	// account a ChatGPT login is bound to, rather than that its value is the
	// secret: credential, credentials, account_id. Its value is removed on the
	// same terms as above, except that an ordinary lowercase word such as the
	// store in "credential: keychain" is left (ordinaryWord), so documents and
	// examples can show one as written.
	namedCredentialShape = secretShape{
		pattern:  regexp.MustCompile(namedFieldStart + `(?:credentials?|account[_-]?id)` + namedFieldEnd),
		keep:     "${1}" + redactedMarker,
		ordinary: func(value string) bool { return ordinaryWord(value) || notSecretValue(value) },
	}
	// Anthropic keys and tokens: API keys (sk-ant-api03-), OAuth access and
	// refresh tokens (sk-ant-oat01-, sk-ant-ort01-), and session keys
	// (sk-ant-sid01-). OpenAI keys: sk-, sk-proj-, sk-svcacct-.
	providerKeyShape = secretShape{
		pattern: regexp.MustCompile(shapeStart + `sk-[A-Za-z0-9_-]{20,}`),
		keep:    "${1}" + redactedMarker,
	}
	// A JSON web token, which is what a ChatGPT login's access and id tokens
	// are: three base64url parts, the first two of them JSON objects.
	webTokenShape = secretShape{
		pattern: regexp.MustCompile(shapeStart + `eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
		keep:    "${1}" + redactedMarker,
	}
	// GitHub tokens, which a session's own tools can print.
	gitHubTokenShape = secretShape{
		pattern: regexp.MustCompile(shapeStart + `(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,})`),
		keep:    "${1}" + redactedMarker,
	}
)

// shapeStart is where a shape recognized by its prefix alone — a provider key,
// a JSON web token, a GitHub token, a bearer token — may begin: the start of the text, a
// character that cannot be part of a word, or an escaped line break or tab
// (\n, \r, \t). A word boundary alone is not enough: on a raw stream line a
// secret that begins a line of the text follows the letter of the escape, as
// in `\nsk-…`, where there is no boundary. It is the first group of each such
// pattern and is kept in front of the marker, so the escape survives whole and
// the line is still JSON. A word that merely ends in n, r, or t right before
// the prefix is not an escape and does not start one.
const shapeStart = `(^|[^A-Za-z0-9_]|\\[nrt])`

// namedFieldStart and namedFieldEnd surround the names of the two named shapes
// (namedSecretShape, namedCredentialShape): the name begins where a word may
// begin, or after an escaped line break or tab as a prefix shape does
// (shapeStart), so a field on the second line of text quoted in JSON is found.
// Only the escape's letter is matched in its own case, so \N, \R or \T is never
// read as an escape; that start is not a group of its own, because the value
// has to stay the second group for ordinary to be asked about it. The name
// may carry a prefix of words joined by underscores or hyphens, and
// it is followed by an optional quote, a colon or an equals sign, and any
// spacing or escaped line break before the value's optional opening quote.
// Everything up to the value is the first group and is kept; the value of eight
// characters or more is the second.
const (
	namedFieldStart = `(?i)((?:^|[^A-Za-z0-9]|\\(?-i:[nrt]))(?:[A-Za-z0-9]+[_-])*`
	namedFieldEnd   = `(?:\\?["'])?\s*[:=](?:\s|\\[nrt])*` + openingQuote + `)([^\s"',;&\\\[\]` + "`" + `]{8,})`
)

// openingQuote is the quote a value may open with after its name: a quote,
// escaped or not, or a backtick, as a document puts a value in code. No value
// class takes a backtick, so the closing one is never taken with the value and
// the document's punctuation is kept whole.
const openingQuote = `(?:\\?["']|` + "`" + `)?`

// redactSecretShapes replaces every secret recognized by its shape.
func redactSecretShapes(value string) string {
	for _, shape := range secretShapes {
		value = shape.replace(value)
	}
	return value
}
