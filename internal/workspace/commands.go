package workspace

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

func (c Command) source(agent bool) string {
	if agent {
		return "mcp"
	}
	return "manual"
}

func cmpTime(a, b string) int {
	x, _ := time.Parse(time.RFC3339Nano, a)
	y, _ := time.Parse(time.RFC3339Nano, b)
	return x.Compare(y)
}

func (s *State) apply(c Command, agent bool) (Result, error) {
	switch c.Op {
	case "project", "settings", "reorder":
		if agent {
			return Result{}, errDenied
		}
		switch c.Op {
		case "project":
			return s.editProject(c)
		case "settings":
			return Result{}, s.configure(c.Settings)
		default:
			return Result{}, s.reorder(c.Order)
		}
	case "task", "progress", "verify", "plan", "delivery", "reminder":
	default:
		return Result{}, errors.New("workspace: unknown operation")
	}
	p, t, creating, err := s.resolve(c, agent)
	if err != nil {
		return Result{}, err
	}
	if agent {
		if err := s.validateAgent(c, p, creating); err != nil {
			return Result{}, err
		}
	}
	if c.EventID != "" {
		for i := len(s.Records) - 1; i >= 0; i-- {
			r := s.Records[i]
			if r.EventID == c.EventID && r.Source == c.source(agent) && r.ProjectID == p.ID {
				if r.TaskID != t.ID || r.Type != c.Op {
					return Result{}, errors.New("workspace: event identifier already used")
				}
				return Result{ProjectID: p.ID, TaskID: r.TaskID, Stage: t.Stage, Duplicate: true}, nil
			}
		}
	}
	main := t
	if t.ParentID != "" {
		main = s.task(t.ParentID)
		if main == nil || main.ProjectID != p.ID {
			return Result{}, errScope
		}
	}
	result := Result{ProjectID: p.ID, TaskID: t.ID, Unclassified: p.Unclassified}
	old := cmpTime(c.At, t.UpdatedAt) < 0
	switch c.Op {
	case "task", "progress":
		// Resolve the current template after permissions and retry checks.
		// Keep the expanded requirements on the task, so later edits to a
		// template do not change already recorded work.
		if c.Template != "" {
			items, ok := s.Settings.Templates[c.Template]
			if !ok {
				return Result{}, errors.New("workspace: unknown verification template")
			}
			var checks []string
			for _, item := range slices.Concat(items, c.Checks) {
				name := strings.TrimSpace(item)
				if name == "" || len(name) > 1024 {
					return Result{}, errors.New("workspace: empty or oversized name")
				}
				if !hasName(checks, name) {
					checks = append(checks, name)
				}
			}
			if len(checks) > 100 {
				return Result{}, errors.New("workspace: too many entries")
			}
			c.Checks = checks
		}
		if old {
			past := *t
			past.Checks = slices.Clone(t.Checks)
			if err := past.update(c, agent); err != nil {
				return Result{}, err
			}
		} else if err := t.update(c, agent); err != nil {
			return Result{}, err
		}
	case "plan":
		if agent {
			return Result{}, errDenied
		}
		main.PlanDate = c.PlanDate
		c.patch("dueDate", &main.DueDate, c.DueDate)
		result.TaskID, result.Stage = main.ID, main.Stage
		return result, nil
	case "verify":
		if item := t.check(c.Check); old && item != nil && cmpTime(item.At, c.At) > 0 {
			past := *t
			past.Checks = slices.Clone(t.Checks)
			if err := s.verify(&past, p, c, agent); err != nil {
				return Result{}, err
			}
		} else if err := s.verify(t, p, c, agent); err != nil {
			return Result{}, err
		}
	case "reminder":
		if agent || c.Paused == nil {
			return Result{}, errDenied
		}
		latest := s.latest(main.ID, c.Repo, c.Environment)
		if latest == nil {
			return Result{}, errors.New("workspace: missing delivery")
		}
		latest.Paused = *c.Paused
		result.Stage = main.Stage
		return result, nil
	case "delivery":
		if agent || c.SyncSource == "" && len(c.Clear) == 0 {
			c.SyncSource = c.source(agent)
		}
		if err := s.deliver(main, c); err != nil {
			return Result{}, err
		}
	}
	if !old {
		t.UpdatedAt = c.At
	}
	if cmpTime(c.At, p.UpdatedAt) > 0 {
		p.UpdatedAt = c.At
	}
	s.refresh(t, c.At)
	if t != main {
		if cmpTime(c.At, main.UpdatedAt) > 0 {
			main.UpdatedAt = c.At
		}
		s.refresh(main, c.At)
	}
	result.Stage = t.Stage
	record := Record{ID: uuid.NewString(), ProjectID: p.ID, TaskID: t.ID, ParentID: t.ParentID, Title: t.Title, Feature: t.Feature,
		Source: c.source(agent), Assistant: c.Assistant, SessionID: c.SessionID, EventID: c.EventID, Type: c.Op,
		At: c.At, Summary: c.Summary, Next: c.Next, Stage: main.Stage, Check: c.Check, Verdict: c.Verdict,
		Evidence: c.Evidence, AttachmentID: c.AttachmentID, DevDone: main.DevDone, DevTotal: main.DevTotal,
		VerifyDone: main.VerifyDone, VerifyTotal: main.VerifyTotal}
	if c.Op == "delivery" && record.Summary == "" {
		record.Summary = c.Repo + " · " + c.DeliveryStatus
	}
	if old {
		// Late reports do not rewrite newer progress or claim that today's
		// checks were already complete in an earlier reporting period.
		var before Record
		for _, r := range s.Records {
			if (r.TaskID == main.ID || r.ParentID == main.ID) && cmpTime(r.At, c.At) <= 0 && cmpTime(r.At, before.At) > 0 {
				before = r
			}
		}
		record.Stage = before.Stage
		record.DevDone, record.DevTotal = before.DevDone, before.DevTotal
		record.VerifyDone, record.VerifyTotal = before.VerifyDone, before.VerifyTotal
	}
	if agent && c.EventID == "" && c.Op != "verify" && c.Op != "delivery" && s.repeated(record) {
		result.Duplicate = true
		return result, nil
	}
	s.Records = append(s.Records, record)
	return result, nil
}

func (s State) repeated(record Record) bool {
	for i := len(s.Records) - 1; i >= 0; i-- {
		r := s.Records[i]
		if r.TaskID == record.TaskID {
			day, _, _ := strings.Cut(r.At, "T")
			return r.Source == record.Source && r.Type == record.Type && r.Summary == record.Summary &&
				r.Next == record.Next && r.Stage == record.Stage && r.VerifyTotal == record.VerifyTotal &&
				r.VerifyDone == record.VerifyDone && r.DevDone == record.DevDone && r.DevTotal == record.DevTotal &&
				r.Assistant == record.Assistant && r.SessionID == record.SessionID &&
				r.Feature == record.Feature && strings.HasPrefix(record.At, day+"T")
		}
	}
	return false
}

func (s *State) resolve(c Command, agent bool) (*Project, *Task, bool, error) {
	if c.TaskID != "" {
		t := s.task(c.TaskID)
		if t == nil || (c.ParentID != "" && c.ParentID != t.ParentID) || (c.ProjectID != "" && c.ProjectID != t.ProjectID) {
			return nil, nil, false, errScope
		}
		p := s.project(t.ProjectID)
		if p == nil {
			return nil, nil, false, errScope
		}
		return p, t, false, nil
	}
	if c.Op != "task" || c.Title == "" {
		return nil, nil, false, errors.New("workspace: provide a task ID or create a titled task")
	}
	if c.ParentID != "" {
		parent := s.task(c.ParentID)
		if parent == nil || parent.ParentID != "" || (c.ProjectID != "" && c.ProjectID != parent.ProjectID) {
			return nil, nil, false, errScope
		}
		c.ProjectID = parent.ProjectID
		if c.Feature == "" {
			c.Feature = parent.Feature
		}
	}
	p, err := s.destination(c, agent)
	if err != nil {
		return nil, nil, false, err
	}
	// A title is only compared inside this project and parent. Explicit IDs
	// always win. Different goals in the same session remain separate.
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.ProjectID == p.ID && t.ParentID == c.ParentID && strings.EqualFold(t.Title, c.Title) &&
			strings.EqualFold(t.Feature, c.Feature) && t.Stage != "cancelled" {
			return p, t, false, nil
		}
	}
	s.Tasks = append(s.Tasks, Task{ID: uuid.NewString(), Title: c.Title, ProjectID: p.ID, ParentID: c.ParentID,
		Feature: c.Feature, Development: "planned", Stage: "planned", CreatedAt: c.At, UpdatedAt: c.At, Checks: []Check{}})
	return p, &s.Tasks[len(s.Tasks)-1], true, nil
}

// Reorder only the requested subset, preserving every other task's slot.
func (s *State) reorder(ids []string) error {
	byID := make(map[string]Task, len(ids))
	for _, t := range s.Tasks {
		if t.ParentID == "" {
			byID[t.ID] = t
		}
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if wanted[id] || byID[id].ID == "" {
			return errScope
		}
		wanted[id] = true
	}
	n := 0
	for i, t := range s.Tasks {
		if wanted[t.ID] {
			s.Tasks[i] = byID[ids[n]]
			n++
		}
	}
	return nil
}

func (s *State) latest(task, repo, env string) *Delivery {
	var latest *Delivery
	for i := range s.Deliveries {
		d := &s.Deliveries[i]
		if d.TaskID == task && d.Repo == repo && d.Environment == env && (latest == nil || cmpTime(d.At, latest.At) >= 0) {
			latest = d
		}
	}
	return latest
}

func (s *State) deliver(t *Task, c Command) error {
	if c.Repo == "" {
		return errors.New("workspace: specify the repository")
	}
	before := s.latest(t.ID, c.Repo, c.Environment)
	// Clear is an explicit UI patch. Ordinary milestones are independent
	// snapshots so a new commit never inherits a previous pipeline.
	if len(c.Clear) > 0 && before != nil {
		if c.DeliveryStatus == "" {
			c.DeliveryStatus = before.Status
		}
		for _, field := range []struct {
			name  string
			value *string
			prior string
		}{
			{"branch", &c.Branch, before.Branch}, {"commit", &c.Commit, before.Commit}, {"mr", &c.MR, before.MR},
			{"mrUrl", &c.MRURL, before.MRURL}, {"pipelineUrl", &c.PipelineURL, before.PipelineURL},
			{"pipelineStatus", &c.PipelineStatus, before.PipelineStatus}, {"pipelineError", &c.PipelineError, before.PipelineError},
			{"syncSource", &c.SyncSource, before.SyncSource}, {"syncedAt", &c.SyncedAt, before.SyncedAt}, {"version", &c.Version, before.Version}, {"summary", &c.Summary, before.Summary},
		} {
			if *field.value == "" && !slices.Contains(c.Clear, field.name) {
				*field.value = field.prior
			}
		}
		if !slices.Contains(c.Clear, "dirty") {
			c.Dirty = c.Dirty || before.Dirty
		}
		if c.AheadCount == 0 && !slices.Contains(c.Clear, "aheadCount") {
			c.AheadCount = before.AheadCount
		}
	}
	switch c.DeliveryStatus {
	case "unknown", "committed", "uncommitted", "unpushed", "pushed", "pending", "merged", "deployed", "failed":
	default:
		return errors.New("workspace: invalid delivery status")
	}
	if c.DeliveryStatus == "deployed" && (c.Environment == "" || (c.Version == "" && c.Commit == "")) {
		return errors.New("workspace: include deployment environment and version or commit")
	}
	d := Delivery{ID: uuid.NewString(), ProjectID: t.ProjectID, TaskID: t.ID, At: c.At, Repo: c.Repo, Branch: c.Branch,
		Commit: c.Commit, MR: c.MR, MRURL: c.MRURL, PipelineURL: c.PipelineURL, PipelineStatus: c.PipelineStatus,
		PipelineError: c.PipelineError, SyncedAt: c.SyncedAt, SyncSource: c.SyncSource, AheadCount: c.AheadCount, Dirty: c.Dirty, Status: c.DeliveryStatus, Environment: c.Environment, Version: c.Version, Summary: c.Summary}
	if before != nil {
		d.Paused = before.Paused
	}
	if c.Paused != nil {
		d.Paused = *c.Paused
	}
	s.Deliveries = append(s.Deliveries, d)
	return nil
}
