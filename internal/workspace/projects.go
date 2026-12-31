package workspace

import (
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"
)

func (s *State) project(id string) *Project {
	for i := range s.Projects {
		if s.Projects[i].ID == id {
			return &s.Projects[i]
		}
	}
	return nil
}

func (s *State) task(id string) *Task {
	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			return &s.Tasks[i]
		}
	}
	return nil
}

func (cmd Command) projectName() string {
	if cmd.Project != "" {
		return cmd.Project
	}
	base := path.Base(dirKey(cmd.Directory))
	if base == "." || base == "/" || strings.Contains(base, ":") {
		return ""
	}
	raw := strings.TrimRight(strings.ReplaceAll(cmd.Directory, "\\", "/"), "/")
	if name := path.Base(raw); name != "." && name != ".." {
		return name
	}
	return base
}

func (p Project) matches(name string) bool {
	if name == "" {
		return false
	}
	if strings.EqualFold(p.Name, name) {
		return true
	}
	for _, alias := range p.Aliases {
		if strings.EqualFold(alias, name) {
			return true
		}
	}
	return false
}

// Prefer stable assignments. With several project roots the nearest parent
// wins; weaker clues never break a tie between equally strong matches.
func (s *State) matchProject(c Command) (*Project, bool) {
	if c.SessionID != "" && c.Directory == "" {
		// A session spanning several unrelated projects is not proof of
		// which one should receive a new objective.
		var linked *Project
		for i := len(s.Records) - 1; i >= 0; i-- {
			r := s.Records[i]
			if r.SessionID != c.SessionID || r.Assistant != c.Assistant || r.Source != "mcp" {
				continue
			}
			if linked != nil && linked.ID != r.ProjectID {
				return nil, true
			}
			linked = s.project(r.ProjectID)
		}
		if linked != nil && (c.Project == "" || linked.matches(c.Project)) {
			return linked, false
		}
		if c.Op == "task" {
			return nil, false
		}
	}
	name := c.projectName()
	var chosen *Project
	high := 0
	ambiguous := false
	for i := range s.Projects {
		p := &s.Projects[i]
		score := 0
		switch {
		case containsDir(p.Directory, c.Directory):
			score = 10 + len(dirKey(p.Directory))
		case p.Unclassified:
			continue
		case c.Repo != "" && strings.EqualFold(c.Repo, p.Repo):
			score = 2
		case p.matches(name):
			score = 1
		}
		if score > high {
			chosen, high, ambiguous = p, score, false
		} else if score > 0 && score == high {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil, true
	}
	return chosen, false
}

func (s *State) query(c Command, agent bool) (Result, error) {
	var p *Project
	var ambiguous bool
	switch {
	case c.TaskID != "":
		t := s.task(c.TaskID)
		if t == nil || (c.ProjectID != "" && t.ProjectID != c.ProjectID) {
			return Result{}, errScope
		}
		p = s.project(t.ProjectID)
	case c.ProjectID != "":
		p = s.project(c.ProjectID)
	case c.Directory != "" || c.Project != "" || c.SessionID != "":
		p, ambiguous = s.matchProject(c)
	default:
		return Result{}, errScope
	}
	if p == nil && (c.TaskID != "" || c.ProjectID != "") {
		return Result{}, errScope
	}
	if agent {
		if err := s.permit(p, c, "query"); err != nil {
			return Result{}, err
		}
	}
	out := Result{Unclassified: ambiguous}
	if c.IncludeTemplates {
		out.Templates = s.Settings.Templates
	}
	if p == nil {
		return out, nil
	}
	out.ProjectID, out.Unclassified = p.ID, p.Unclassified
	for _, t := range s.Tasks {
		if t.ProjectID != p.ID || (c.TaskID != "" && c.TaskID != t.ID) || (c.ParentID != "" && c.ParentID != t.ParentID) ||
			(c.Title != "" && !strings.Contains(strings.ToLower(t.Title), strings.ToLower(c.Title))) {
			continue
		}
		if agent {
			// Compact handoff: no historical evidence, attachment IDs or
			// full logs are returned when merely looking up an objective.
			t.SkipReason = "" // A waiver reason is also verification evidence.
			t.Checks = slices.Clone(t.Checks)
			for i := range t.Checks {
				t.Checks[i] = Check{Name: t.Checks[i].Name, Verdict: t.Checks[i].Verdict}
			}
			t.Summary = excerpt(t.Summary, 300)
			t.Next = excerpt(t.Next, 200)
		}
		out.Tasks = append(out.Tasks, t)
		if c.TaskID != "" {
			out.TaskID, out.Stage = t.ID, t.Stage
		}
	}
	slices.SortStableFunc(out.Tasks, func(a, b Task) int { return cmpTime(b.UpdatedAt, a.UpdatedAt) })
	if len(out.Tasks) > 8 {
		out.Tasks = out.Tasks[:8]
	}
	return out, nil
}

func excerpt(s string, limit int) string {
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

func (s *State) newProject(c Command, unassigned bool) *Project {
	name := c.projectName()
	if unassigned {
		name = "待归类 · " + name
	}
	p := Project{ID: uuid.NewString(), Name: name, Directory: c.Directory, Repo: c.Repo, Unclassified: unassigned,
		Tags: []string{}, Aliases: []string{}, CreatedAt: c.At, UpdatedAt: c.At}
	s.Projects = append(s.Projects, p)
	return &s.Projects[len(s.Projects)-1]
}

func (s *State) editProject(c Command) (Result, error) {
	if !validPermissions(c.Permissions) {
		return Result{}, errors.New("workspace: invalid permissions")
	}
	for _, p := range s.Projects {
		if c.Directory != "" && dirKey(p.Directory) == dirKey(c.Directory) && p.ID != c.ProjectID {
			return Result{}, errors.New("workspace: directory already assigned")
		}
	}
	p := s.project(c.ProjectID)
	if c.ProjectID == "" {
		if c.projectName() == "" {
			return Result{}, errors.New("workspace: enter a project name")
		}
		p = s.newProject(c, false)
	}
	if p == nil {
		return Result{}, errScope
	}
	if c.Project != "" {
		p.Name = c.Project
		p.Unclassified = false
	}
	c.patch("directory", &p.Directory, c.Directory)
	c.patch("group", &p.Group, c.Group)
	c.patch("deliveryTemplate", &p.DeliveryTemplate, c.DeliveryTemplate)
	if c.Environments != nil || slices.Contains(c.Clear, "environments") {
		p.Environments = c.Environments
	}
	c.patch("repo", &p.Repo, c.Repo)
	if c.Aliases != nil {
		p.Aliases = c.Aliases
	}
	if c.Tags != nil {
		p.Tags = c.Tags
	}
	if c.Permissions != nil {
		p.Permissions = c.Permissions
	}
	if c.Archived != nil {
		p.Archived = *c.Archived
	}
	if c.Pinned != nil {
		p.Pinned = *c.Pinned
	}
	if c.Favorite != nil {
		p.Favorite = *c.Favorite
	}
	p.UpdatedAt = c.At
	return Result{ProjectID: p.ID}, nil
}

// Creating a task can also establish a project. No filesystem access is
// needed. Unassigned work keeps its directory so it can be corrected later.
func (s *State) destination(c Command, agent bool) (*Project, error) {
	if c.ProjectID != "" {
		p := s.project(c.ProjectID)
		if p == nil {
			return nil, errScope
		}
		return p, nil
	}
	p, ambiguous := s.matchProject(c)
	if p != nil {
		if agent && c.Directory == "" && c.SessionID == "" {
			return nil, errScope
		}
		return p, nil
	}
	if (agent && c.Directory == "") || c.projectName() == "" {
		return nil, errScope
	}
	if agent {
		if err := s.validateAgent(c, nil, true); err != nil {
			return nil, err
		}
	}
	return s.newProject(c, ambiguous), nil
}
