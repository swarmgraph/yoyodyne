package cli

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/artifacthome"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// documentTreeAt reads the project's document tree from Git at a commit, in
// every folder a document is filed in and the overview's one file, which is
// what the follow-ups for missing child links read
// (docs/designs/missing-child-links-reach-their-owner.md).
func documentTreeAt(parts components) doctree.AtCommit {
	cfg := parts.config
	var folders []string
	for _, home := range artifacthome.Homes(cfg) {
		folders = append(folders, home.Directory)
	}
	for _, folder := range []string{cfg.Product.PartsHome(), cfg.Product.GuidesHome()} {
		if !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return doctree.AtCommit{
		Git:     doccoverage.Git{Process: parts.runner, Directory: parts.repository},
		Root:    parts.repository,
		Folders: folders,
		Files:   []string{cfg.Product.OverviewPath()},
	}
}

// childLinkFollowUps writes the follow-ups for missing child links over the
// product's follow-ups, or nil where they cannot be kept, which writes none.
func childLinkFollowUps(parts components) *orchestrator.ChildLinkFollowUps {
	store, err := runstate.NewFollowUpStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return &orchestrator.ChildLinkFollowUps{FollowUps: store, Tree: documentTreeAt(parts)}
}

// conversationFollowUps is the product's follow-ups as a conversation reads
// them, or nil where they cannot be kept, which lets no revision through epic
// mode for its child links.
func conversationFollowUps(parts components) chat.FollowUps {
	store, err := runstate.NewFollowUpStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return store
}

// writeChildLinksAtStart writes, as a watch session starts, a follow-up for
// each link a parent is missing at the target branch's commit that never had
// one, and says on the session's log what it wrote or could not. A reading
// that fails stops nothing: the next document landing reads the whole tree.
func writeChildLinksAtStart(ctx context.Context, configPath string, stderr io.Writer) {
	parts, err := buildComponents(configPath)
	if err != nil {
		fmt.Fprintf(stderr, "this session could not read which parents are missing a link to a child: %v\n", err)
		return
	}
	written, err := childLinkFollowUps(parts).AtStart(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "this session could not read which parents are missing a link to a child: %v\n", err)
		return
	}
	if said := written.Says(); said != "" {
		fmt.Fprintf(stderr, "as this session started, the harness %s\n", said)
	}
}
