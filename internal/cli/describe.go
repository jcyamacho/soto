package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/picker"
	"github.com/jcyamacho/soto/internal/workspace"
)

// shownChanges leaves room for the commits, and for the other worktrees of a
// group.
const shownChanges = 5

// describe reads a destination and returns what the picker shows about it.
func (a *app) describe(ctx context.Context, d destination) picker.Detail {
	// The picker draws on the terminal, also when standard output is a pipe.
	out := output{color: a.env.wantsColor()}
	path := out.render(span{config.Tilde(d.dir, a.env.Home), faint})

	if d.workspace == nil {
		content := a.workspaces.InspectWorktree(ctx, d.dir)
		lines := append([]string{out.worktreeTitle(out.worktreePlace(content.Branch), content), path}, out.contentLines(content)...)

		return picker.Detail{Branch: content.Branch, State: out.render(repositoryState(content)), Text: strings.Join(lines, "\n")}
	}

	status, contents := a.workspaces.Inspect(ctx, *d.workspace)

	var lines []string
	if d.workspace.Project.Group {
		lines = out.groupLines(*d.workspace, path, contents)
	} else {
		lines = append([]string{out.memberTitle(*d.workspace, d.workspace.Members[0], contents[0]), path}, out.contentLines(contents[0])...)
	}

	// An unreadable worktree shows the same reason in its own content.
	if status.Err != nil && status.State != workspace.StateUnreadable {
		lines = append(lines, "", out.render(span{status.Err.Error(), red}))
	}

	return picker.Detail{State: out.render(workspaceState(status.State)), Text: strings.Join(lines, "\n")}
}

// repositoryState is empty for a source repository without changes, because only
// workspaces wait for someone to finish them.
func repositoryState(content workspace.WorktreeContent) span {
	switch {
	case content.Err != nil:
		return workspaceState(workspace.StateUnreadable)
	case len(content.Changes) > 0:
		return workspaceState(workspace.StateDirty)
	}

	return span{}
}

func (o output) groupLines(ws workspace.Workspace, path string, contents []workspace.WorktreeContent) []string {
	lines := []string{o.worktreePlace(ws.Branch), path}

	for i, member := range ws.Members {
		lines = append(lines, "", o.memberTitle(ws, member, contents[i]))
		lines = append(lines, o.contentLines(contents[i])...)
	}

	return lines
}

// memberTitle names the worktree of a member of ws by what the reader does not
// know yet: the repository in a group, and the branch otherwise.
func (o output) memberTitle(ws workspace.Workspace, member workspace.Member, content workspace.WorktreeContent) string {
	name := o.worktreePlace(content.Branch)
	if ws.Project.Group {
		name = o.render(span{member.Repo.ID, bold})
	}

	if member.Worktree != workspace.WorktreePresent {
		return name + o.render(span{" · no worktree", red})
	}

	if ws.Project.Group && content.Err == nil && content.Branch != ws.Branch {
		return o.worktreeTitle(name, content) + o.render(span{" · ", red}) + o.worktreePlace(content.Branch)
	}

	return o.worktreeTitle(name, content)
}

func (o output) worktreeTitle(title string, content workspace.WorktreeContent) string {
	switch count := len(content.Changes); {
	case content.Err != nil:
		return title
	case count == 0:
		return title + " · no changes"
	case count == 1:
		return title + o.render(span{" · 1 change", yellow})
	default:
		return title + o.render(span{fmt.Sprintf(" · %d changes", count), yellow})
	}
}

// worktreePlace has the color that branches have in the rows of the picker.
func (o output) worktreePlace(branch string) string {
	if branch == "" {
		return "no branch"
	}

	return "on " + o.render(span{branch, cyan})
}

// contentLines lists the changes and the commits of a worktree, each after an
// empty line.
func (o output) contentLines(content workspace.WorktreeContent) []string {
	if content.Err != nil {
		return []string{"", o.render(span{content.Err.Error(), red})}
	}

	var lines []string

	if len(content.Changes) > 0 {
		lines = append(lines, "")
	}

	for _, change := range content.Changes[:min(shownChanges, len(content.Changes))] {
		// Git reports two characters for the kind of change, and then the path.
		lines = append(lines, o.render(span{change[:2], yellow})+change[2:])
	}

	if hidden := len(content.Changes) - shownChanges; hidden > 0 {
		lines = append(lines, o.render(span{fmt.Sprintf("   and %d more", hidden), faint}))
	}

	if len(content.Commits) > 0 {
		lines = append(lines, "")
	}

	for _, commit := range content.Commits {
		hash, subject, _ := strings.Cut(commit, " ")
		lines = append(lines, o.render(span{hash, faint})+" "+subject)
	}

	return lines
}
