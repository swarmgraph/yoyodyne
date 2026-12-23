package director

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// DocumentTree is one factory's document tree, as `yoyo director documents`
// shows it. The tree is the factory's own `yoyo document tree` answer, taken
// as the factory gave it: the director reads no document itself, words
// nothing about one, and copies nothing into any other factory
// (docs/designs/director.md, section 13).
type DocumentTree struct {
	ID string `json:"id"`
	// Directory is where the factory's commands were run from, and Binary
	// and BinaryFrom what they were run with. They are shown, never kept.
	Directory  string `json:"directory,omitempty"`
	Binary     string `json:"binary,omitempty"`
	BinaryFrom string `json:"binary_from,omitempty"`
	// Unread is why the tree could not be read, where it could not; such a
	// factory is shown with the reason, and the others still show.
	Unread string `json:"unread,omitempty"`
	// EarlierHome marks a tree unread because the factory is still kept in
	// the earlier home, which is not a fault, so it is not shown as an error.
	EarlierHome bool `json:"earlier_home,omitempty"`
	// NoRepository marks a factory bound to no repository, which has no
	// documents to show; that is not a fault either.
	NoRepository bool      `json:"no_repository,omitempty"`
	ReadAt       time.Time `json:"read_at"`
	// Tree is the factory's whole `yoyo document tree --json` answer, in the
	// JSON form; Text is what the same command prints, in the text form.
	Tree json.RawMessage `json:"tree,omitempty"`
	Text string          `json:"-"`
}

// WhyNoRepository is what a factory bound to no repository is shown with by
// `yoyo director documents`.
const WhyNoRepository = "it is bound to no repository, so it has no documents to show"

// DocumentsReport is everything `yoyo director documents` shows.
type DocumentsReport struct {
	Home      string         `json:"home"`
	LeftOut   []string       `json:"left_out,omitempty"`
	Factories []DocumentTree `json:"factories"`
}

// Documents lists the projects, leaves out those the configuration names, and
// reads every other one's document tree through its own `yoyo document tree`,
// at most AtOnce at a time, each within TreeReadLimit, telling Still about any
// still being read. With asJSON each factory is asked for its tree's JSON
// form, and otherwise for the text it prints.
func (r Reader) Documents(ctx context.Context, load func(home string) (Config, error), asJSON bool) (DocumentsReport, error) {
	listing, err := r.Projects(ctx)
	if err != nil {
		return DocumentsReport{}, err
	}
	config, err := load(listing.Home)
	if err != nil {
		return DocumentsReport{}, err
	}
	covered, leftOut := Cover(listing, config)
	report := DocumentsReport{Home: listing.Home, LeftOut: leftOut, Factories: make([]DocumentTree, len(covered))}
	r.each(ids(covered), func(index int) {
		report.Factories[index] = r.DocumentTree(ctx, covered[index], asJSON)
	})
	return report, nil
}

// DocumentTree reads one factory's document tree through its own command,
// reached the one way Reach says.
func (r Reader) DocumentTree(ctx context.Context, project Project, asJSON bool) DocumentTree {
	tree := DocumentTree{ID: project.ID}
	reached, unreachable := r.Reach(project)
	tree.Directory, tree.Binary, tree.BinaryFrom = reached.Directory, reached.Binary, reached.BinaryFrom
	if reached.EarlierHome {
		tree.Unread, tree.EarlierHome, tree.ReadAt = WhyEarlierHomeTree, true, r.now()
		return tree
	}
	if unreachable != "" {
		tree.Unread, tree.ReadAt = unreachable, r.now()
		return tree
	}
	if project.Repository() == "" {
		// The documents are the repository's, so a factory bound to none has
		// none to show (docs/designs/director.md, section 13).
		tree.Unread, tree.NoRepository, tree.ReadAt = WhyNoRepository, true, r.now()
		return tree
	}
	args := []string{"document", "tree"}
	if asJSON {
		args = append(args, "--json")
	}
	out, err := r.Command(ctx, reached, r.treeLimit(), args...)
	tree.ReadAt = r.now()
	switch {
	case err != nil:
		tree.Unread = "its document tree command failed: " + err.Error()
		if strings.Contains(err.Error(), "exited with status 2") {
			// Exit status 2 is a command the factory's build does not take,
			// which is how a build from before `yoyo document tree` answers.
			tree.Unread += "; its build may be older than the `yoyo document tree` command"
		}
	case asJSON && !json.Valid(out):
		tree.Unread = "its document tree command answered with something that is not JSON"
	case asJSON:
		tree.Tree = json.RawMessage(out)
	case strings.TrimSpace(string(out)) == "":
		tree.Unread = "its document tree command printed nothing"
	default:
		tree.Text = string(out)
	}
	return tree
}

// Render is the report as `yoyo director documents` prints it: one block per
// factory, opening with its id, then when it was read and where from, then
// its tree byte for byte as its own `yoyo document tree` printed it, or the
// reason it could not be read.
func (r DocumentsReport) Render(zone *time.Location) string {
	var out strings.Builder
	out.WriteString("Each factory's document tree, as its own `yoyo document tree` prints it. The director only shows them: it changes no document and copies nothing between factories.\n")
	if len(r.LeftOut) > 0 {
		fmt.Fprintf(&out, "Left out by the director's configuration: %s.\n", strings.Join(r.LeftOut, ", "))
	}
	if len(r.Factories) == 0 {
		out.WriteString("\nNo factory on this machine is covered.\n")
		return out.String()
	}
	for _, factory := range r.Factories {
		switch {
		case factory.NoRepository:
			fmt.Fprintf(&out, "\n%s: no documents to show\n", factory.ID)
		case factory.Unread != "":
			fmt.Fprintf(&out, "\n%s: its document tree could not be read\n", factory.ID)
		default:
			fmt.Fprintf(&out, "\n%s:\n", factory.ID)
		}
		fmt.Fprintf(&out, "  read at %s\n", factory.ReadAt.In(zone).Format("2006-01-02 15:04:05 MST"))
		if factory.Directory != "" {
			out.WriteString("  from " + factory.Directory + "\n")
		}
		if factory.BinaryFrom == FromDirector {
			out.WriteString("  read with " + FromDirector + "\n")
		}
		if factory.EarlierHome || factory.NoRepository {
			out.WriteString("  because " + factory.Unread + "\n")
			continue
		}
		if factory.Unread != "" {
			out.WriteString("  error: " + factory.Unread + "\n")
			continue
		}
		// The tree is printed byte for byte as the factory printed it, so the
		// tree a person sees is the one the factory draws; only a newline the
		// factory did not end on is added, to keep the next block apart.
		out.WriteString("\n" + factory.Text)
		if !strings.HasSuffix(factory.Text, "\n") {
			out.WriteString("\n")
		}
	}
	return out.String()
}
