package director

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// WaitsOnFactoryMarker is how an item declares that it is held behind an item
// in another factory: a line of its description opening with the marker, then
// the other factory's name as ParseName reads it, a colon, and the item there
// (docs/designs/director.md, section 8). It is read from the description only,
// never from the notes, where the harness writes its own records.
const WaitsOnFactoryMarker = "waits-on-factory:"

// ItemLiveLimit is how long a pick waits for another factory to answer
// `yoyo item live`. A pick stands still while it waits, so its limit is the
// short one (docs/designs/director.md, section 12).
const ItemLiveLimit = 30 * time.Second

// FactoryWait is one waits-on-factory marker: the other factory's name as the
// item wrote it, and the item there. Problem says why the marker cannot be
// acted on, where it cannot: a marker nobody can read holds the item as surely
// as one naming an item that is not live.
type FactoryWait struct {
	Factory string
	Item    string
	Problem string
}

// WaitsOnFactory reads every waits-on-factory marker in an item's description.
// The marker has to open a line, after whatever a Markdown bullet, quote or
// emphasis put in front of it, so a sentence discussing the marker declares
// nothing.
func WaitsOnFactory(description string) []FactoryWait {
	var found []FactoryWait
	for _, line := range strings.Split(description, "\n") {
		trimmed := strings.TrimLeft(strings.TrimSpace(line), "-*>#` \t")
		if len(trimmed) < len(WaitsOnFactoryMarker) || !strings.EqualFold(trimmed[:len(WaitsOnFactoryMarker)], WaitsOnFactoryMarker) {
			continue
		}
		declared := strings.Trim(strings.TrimSpace(trimmed[len(WaitsOnFactoryMarker):]), "`'\"*_()[]. ")
		factory, item, separated := strings.Cut(declared, ":")
		wait := FactoryWait{Factory: strings.TrimSpace(factory), Item: strings.TrimSpace(item)}
		switch {
		case !separated || wait.Factory == "" || wait.Item == "" || strings.ContainsAny(wait.Item, " \t"):
			wait.Problem = fmt.Sprintf("its description's marker %q does not read as %s <factory>:<item>, so which item it waits on is not known", declared, WaitsOnFactoryMarker)
		default:
			if _, err := ParseName(wait.Factory); err != nil {
				wait.Problem = fmt.Sprintf("it waits on %s in %s, which cannot be asked: %v", wait.Item, wait.Factory, err)
			}
		}
		found = append(found, wait)
	}
	return found
}

// Live is another factory's answer about one of its items, as a pick reads it:
// whether the item is live, and in words why the item waiting on it is or is
// not held. Why never carries a path on this machine, because a pick keeps it.
type Live struct {
	Live bool
	Why  string
	// Answer is the factory's own answer, such as not_landed or live, and
	// empty where it gave none that could be read.
	Answer string
}

// SlowLiveReason is the reason an item is held for when the factory it waits on
// did not answer within limit.
func SlowLiveReason(factory, item string, limit time.Duration) string {
	return fmt.Sprintf("%s did not say within %s whether %s is live", factory, limitWords(limit), item)
}

// AskLive asks the factory named factory whether its item is live, through its
// own `yoyo item live --json`, reached the one way Reach says, and gives the
// whole question LiveLimit, ItemLiveLimit where left zero. Anything but the
// factory answering live leaves the item that waits on it held: a factory that
// cannot be listed, reached, or read, or one that does not answer in time,
// never releases it.
func (r Reader) AskLive(ctx context.Context, factory, item string) Live {
	limit := r.LiveLimit
	if limit <= 0 {
		limit = ItemLiveLimit
	}
	held := func(format string, args ...any) Live {
		return Live{Why: withoutPaths(fmt.Sprintf(format, args...))}
	}
	projectID, err := ParseName(factory)
	if err != nil {
		return held("%s cannot be asked whether %s is live: %v", factory, item, err)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	r.Limit = limit
	listing, err := r.Projects(ctx)
	if ctx.Err() != nil {
		return Live{Why: SlowLiveReason(factory, item, limit)}
	}
	if err != nil {
		return held("%s cannot be read, so whether %s is live is not known: %v", factory, item, err)
	}
	var project *Project
	for index := range listing.Projects {
		if listing.Projects[index].ID == projectID {
			project = &listing.Projects[index]
		}
	}
	if project == nil {
		return held("%s is not a factory on this machine: `yoyo project list` names no project %s, so whether %s is live is not known", factory, projectID, item)
	}
	reached, unreachable := r.Reach(*project)
	if unreachable != "" {
		return held("%s cannot be read, so whether %s is live is not known: %s", factory, item, unreachable)
	}
	out, runErr := r.Command(ctx, reached, limit, "item", "live", item, "--json")
	if ctx.Err() != nil {
		return Live{Why: SlowLiveReason(factory, item, limit)}
	}
	var answer struct {
		Answer string `json:"answer"`
		Words  string `json:"words"`
		Detail string `json:"detail"`
		Error  string `json:"error"`
	}
	decodeErr := json.Unmarshal(out, &answer)
	if runErr != nil || answer.Error != "" {
		why := ""
		if runErr != nil {
			why = runErr.Error()
		}
		if answer.Error != "" {
			why = strings.TrimPrefix(why+": "+answer.Error, ": ")
		}
		return held("%s could not say whether %s is live: its `yoyo item live` failed: %s", factory, item, why)
	}
	if decodeErr != nil {
		return held("%s could not say whether %s is live: its `yoyo item live --json` answer could not be read: %v", factory, item, decodeErr)
	}
	if answer.Answer == "live" {
		return Live{Live: true, Answer: answer.Answer, Why: withoutPaths(fmt.Sprintf("%s says %s is live", factory, item))}
	}
	words := answer.Words
	if words == "" {
		words = answer.Answer
	}
	if words == "" {
		return held("%s could not say whether %s is live: its answer named no state", factory, item)
	}
	said := fmt.Sprintf("%s says %s is %s", factory, item, words)
	if detail := strings.TrimSpace(answer.Detail); detail != "" {
		said += ": " + detail
	}
	live := held("%s", said)
	live.Answer = answer.Answer
	return live
}

// limitWords is a time limit as a person reads it.
func limitWords(limit time.Duration) string {
	if limit%time.Second == 0 {
		seconds := int(limit / time.Second)
		if seconds == 1 {
			return "1 second"
		}
		return fmt.Sprintf("%d seconds", seconds)
	}
	return limit.String()
}

// pathPattern is an absolute path in a sentence: a slash opening a word.
var pathPattern = regexp.MustCompile(`(^|[\s"'(=])/[^\s"')]+`)

// withoutPaths is a reason with every path on this machine taken out and the
// whole of it on one line. What a pick keeps names a factory and never holds
// its binary, its configuration or anything else that means nothing on another
// machine and goes stale on this one (docs/designs/director.md, section 12).
func withoutPaths(reason string) string {
	reason = pathPattern.ReplaceAllString(reason, "${1}(a path on this machine)")
	return strings.Join(strings.Fields(reason), " ")
}

// NotAsked is the answer for an item whose pick has nothing wired to ask the
// other factory with: the item stays held, because only an answer of live
// releases it.
func NotAsked(factory, item string) Live {
	return Live{Why: fmt.Sprintf("%s was not asked whether %s is live, because nothing was wired to ask another factory", factory, item)}
}
