package director

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// TellLimit is how long one way of telling the operator may take.
const TellLimit = 15 * time.Second

// Teller tells the operator one line: as a desktop notification from the
// watch's own process where Desktop is set, and posted to the Slack incoming
// webhook the director's configuration gives, where it gives one. Neither
// asks a provider anything, so the operator is told even when every
// factory's provider login has lapsed.
type Teller struct {
	// Desktop is whether this machine shows desktop notifications, which is
	// macOS.
	Desktop bool
	Run     Run
	Client  *http.Client
}

// Tell tells the line every way it can, and reports whether any way told it
// and what went wrong with each that did not. A webhook's address is the
// operator's credential, so nothing it reports names it.
func (t Teller) Tell(ctx context.Context, config Config, line string) (bool, []string) {
	var told bool
	var problems []string
	if t.Desktop {
		// The line goes to the script as an argument rather than inside it, so
		// nothing in a factory's id can be read as AppleScript.
		_, err := t.Run(ctx, "osascript", []string{
			"-e", "on run argv",
			"-e", `display notification (item 1 of argv) with title "Yoyodyne director"`,
			"-e", "end run",
			line,
		}, "", TellLimit)
		if err != nil {
			problems = append(problems, "the desktop notification could not be shown: "+err.Error())
		} else {
			told = true
		}
	}
	if config.SlackWebhook != "" {
		if err := t.post(ctx, config.SlackWebhook, line); err != nil {
			problems = append(problems, "the line could not be posted to the Slack webhook in the director's configuration: "+err.Error())
		} else {
			told = true
		}
	}
	if !t.Desktop && config.SlackWebhook == "" {
		problems = append(problems, "this machine shows no desktop notifications and the director's configuration gives no Slack webhook, so there is nowhere to tell the operator")
	}
	return told, problems
}

func (t Teller) post(ctx context.Context, webhook, line string) error {
	body, err := json.Marshal(map[string]string{"text": line})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, TellLimit)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook, bytes.NewReader(body))
	if err != nil {
		// The parse error quotes the address, so it is not passed on.
		return errors.New("its address could not be read")
	}
	request.Header.Set("Content-Type", "application/json")
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: TellLimit}
	}
	response, err := client.Do(request)
	if err != nil {
		// Every error from the client quotes the address it was asked for.
		if ctx.Err() != nil {
			return fmt.Errorf("Slack did not answer within %s", TellLimit)
		}
		return errors.New("Slack could not be reached")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("Slack answered %s", response.Status)
	}
	return nil
}
