package workspace

import (
	"errors"
	"strings"
)

func (t *Task) check(name string) *Check {
	for i := range t.Checks {
		if strings.EqualFold(name, t.Checks[i].Name) {
			return &t.Checks[i]
		}
	}
	return nil
}

func (t *Task) require(name string) *Check {
	if current := t.check(name); current != nil {
		return current
	}
	t.Checks = append(t.Checks, Check{Name: name, Verdict: "pending"})
	t.SkipReason = ""
	return &t.Checks[len(t.Checks)-1]
}

func (t *Task) update(c Command, agent bool) error {
	if c.Title != "" && (!agent || t.Title == "") {
		t.Title = c.Title
	}
	if c.Stage != "" {
		switch c.Stage {
		case "planned", "analysis", "developing", "developed", "verifying", "cancelled":
		case "blocked":
			if c.Summary == "" {
				return errors.New("workspace: describe the blocker")
			}
			if t.Stage != "blocked" {
				t.PreviousStage = t.Stage
			}
		default:
			return errors.New("workspace: invalid development stage")
		}
		if c.Stage == "verifying" && (t.DevTotal == 0 || t.DevDone < t.DevTotal) {
			return errors.New("workspace: implementation still in progress")
		}
		if c.Stage != "blocked" {
			t.PreviousStage = ""
		}
		// When a completed implementation is reopened, only the checks
		// identified by the caller lose currency. With no reported scope,
		// require a fresh check instead of silently reusing old passes.
		if (c.Stage == "developing" || c.Stage == "analysis" || c.Stage == "planned") && t.DevDone > 0 {
			for i, item := range t.Checks {
				if item.Verdict == "pass" && (len(c.Checks) == 0 || hasName(c.Checks, item.Name)) {
					t.Checks[i] = Check{Name: item.Name, Verdict: "recheck", At: c.At, Source: item.Source}
				}
			}
			t.SkipReason = ""
		}
		t.Development = c.Stage
	}
	c.patch("feature", &t.Feature, c.Feature)
	c.patch("summary", &t.Summary, c.Summary)
	c.patch("next", &t.Next, c.Next)
	c.patch("dueDate", &t.DueDate, c.DueDate)
	c.patch("planDate", &t.PlanDate, c.PlanDate)
	for _, name := range c.Checks {
		t.require(name)
	}
	return nil
}

func hasName(names []string, v string) bool {
	for _, name := range names {
		if strings.EqualFold(name, v) {
			return true
		}
	}
	return false
}

func (s State) verify(t *Task, p *Project, c Command, agent bool) error {
	switch c.Verdict {
	case "pending", "pass", "fail", "recheck", "skip":
	default:
		return errors.New("workspace: invalid verification result")
	}
	if c.Evidence == "" && (c.Verdict == "skip" || ((agent || c.Verdict == "fail") && c.Verdict != "pending" && c.AttachmentID == "")) {
		return errors.New("workspace: include evidence or explain the verification outcome")
	}
	if c.Verdict == "skip" {
		if len(t.Checks) > 0 {
			return errors.New("workspace: required checks cannot be waived")
		}
		t.SkipReason = c.Evidence
		return nil
	}
	if c.Check == "" {
		return errors.New("workspace: name the check")
	}
	item := t.check(c.Check)
	if c.Verdict == "recheck" && item == nil {
		return errors.New("workspace: no previous check to revisit")
	}
	if item == nil {
		item = t.require(c.Check)
	}
	if c.Verdict == "pending" && item.Verdict != "pending" {
		return errors.New("workspace: use recheck to invalidate a previous result")
	}
	if agent && item.Source == "manual" && item.Verdict != "pending" {
		if err := s.permit(p, c, "manual"); err != nil {
			return err
		}
	}
	*item = Check{Name: item.Name, Verdict: c.Verdict, Evidence: c.Evidence, AttachmentID: c.AttachmentID, At: c.At, Source: c.source(agent)}
	return nil
}

// Recompute the child first and use each active child exactly once for the
// parent's progress. A standalone task counts itself. The parent owns any
// acceptance checks for the combined outcome in addition to child checks.
func (s *State) refresh(t *Task, at string) {
	was, previouslyDone := t.Stage, t.DevDone
	t.DevDone, t.DevTotal, t.VerifyDone, t.VerifyTotal = 0, 0, 0, 0
	failed, recheck, checking, started := false, false, false, false
	addChecks := func(v *Task) {
		for _, item := range v.Checks {
			t.VerifyTotal++
			switch item.Verdict {
			case "pass":
				t.VerifyDone++
			case "fail":
				failed = true
			case "recheck":
				recheck = true
			}
		}
	}
	if t.Development == "cancelled" {
		t.Stage, t.CompletedAt = "cancelled", ""
		return
	}
	addChecks(t)
	if t.ParentID == "" {
		for i := range s.Tasks {
			v := &s.Tasks[i]
			if v.ParentID != t.ID || v.Stage == "cancelled" {
				continue
			}
			t.DevTotal++
			t.DevDone += v.DevDone
			addChecks(v)
			started = started || v.Stage != "planned"
			checking = checking || v.Stage == "verifying"
		}
	}
	if t.DevTotal == 0 {
		t.DevTotal = 1
		if t.Development == "developed" || t.Development == "verifying" ||
			(t.Development == "blocked" && previouslyDone > 0) {
			t.DevDone = 1
		}
	}
	switch {
	case t.Development == "blocked":
		t.Stage = "blocked"
	case failed:
		t.Stage = "fix"
	case t.DevDone < t.DevTotal:
		t.Stage = "developing"
		if !started && t.DevDone == 0 && (t.Development == "planned" || t.Development == "analysis") {
			t.Stage = t.Development
		}
	case recheck:
		t.Stage = "recheck"
	case t.VerifyDone == t.VerifyTotal && (t.VerifyTotal > 0 || t.SkipReason != ""):
		t.Stage = "completed"
	case t.Development == "verifying" || checking:
		t.Stage = "verifying"
	default:
		t.Stage = "developed"
	}
	if t.Stage != "completed" {
		t.CompletedAt = ""
	} else if was != "completed" {
		t.CompletedAt = at
	}
}
