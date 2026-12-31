package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Preserve local blockers even when an older PR on this branch has merged.
func review(d *Delivery, state string, merged bool) error {
	if d.Status != "pushed" {
		return nil
	}
	switch strings.ToLower(state) {
	case "merged":
		d.Status = "merged"
	case "open", "opened":
		d.Status = "pending"
	case "closed", "locked":
	default:
		if !merged {
			return errors.New("无法确认合并状态")
		}
	}
	if merged {
		d.Status = "merged"
	}
	return nil
}

func pipelineState(state string) string {
	switch strings.ToLower(state) {
	case "success", "passed", "neutral", "skipped":
		return "passed"
	case "failure", "failed", "error", "cancelled", "canceled", "timed_out", "action_required", "startup_failure", "stale":
		return "failed"
	case "queued", "pending", "in_progress", "running", "created", "preparing", "waiting", "waiting_for_resource", "requested", "scheduled", "manual":
		return "running"
	}
	return "unknown"
}

type pullRequest struct {
	Number                           int
	URL, State, MergedAt, HeadRefOID string
	StatusCheckRollup                []struct{ Name, Context, Status, Conclusion, State, DetailsURL, TargetURL string }
}

func (c checkout) github(d *Delivery) error {
	raw, err := c.run("gh", "pr", "list", "--head", d.Branch, "--state", "all", "--limit", "5", "--json", "number,url,state,mergedAt,statusCheckRollup,headRefOid")
	if err != nil {
		return err
	}
	var prs []pullRequest
	if json.Unmarshal([]byte(raw), &prs) != nil || prs == nil {
		return errors.New("gh 返回了无效的 PR 列表")
	}
	d.SyncSource = "github"
	if len(prs) == 0 {
		return nil
	}
	pr := prs[0]
	for _, r := range prs {
		if r.Number > pr.Number {
			pr = r
		}
	}
	if pr.Number <= 0 {
		return errors.New("gh 返回了无效的 PR 编号")
	}
	if pr.HeadRefOID != "" && !strings.HasPrefix(pr.HeadRefOID, d.Commit) {
		return nil
	}
	d.MR, d.MRURL = fmt.Sprintf("#%d", pr.Number), pr.URL
	if err := review(d, pr.State, pr.MergedAt != ""); err != nil {
		return err
	}
	priority := map[string]int{"failed": 4, "running": 3, "unknown": 2, "passed": 1}
	var failures []string
	for _, check := range pr.StatusCheckRollup {
		state := check.Conclusion
		if state == "" {
			state = check.State
		}
		if state == "" {
			state = check.Status
		}
		result := pipelineState(state)
		if result == "failed" && len(failures) < 4 {
			name := check.Name
			if name == "" {
				name = check.Context
			}
			if name == "" {
				name = state
			}
			failures = append(failures, name)
		}
		if priority[result] > priority[d.PipelineStatus] {
			d.PipelineStatus = result
			d.PipelineURL = check.DetailsURL
			if d.PipelineURL == "" {
				d.PipelineURL = check.TargetURL
			}
		}
	}
	if d.PipelineStatus == "" {
		d.PipelineStatus = "unknown"
	}
	d.PipelineError = strings.Join(failures, ", ")
	return validateRemote(d)
}

type mergeRequest struct {
	IID        int    `json:"iid"`
	URL        string `json:"web_url"`
	State, SHA string
	Pipeline   *struct {
		Status  string
		URL     string `json:"web_url"`
		Failure string `json:"failure_reason"`
		SHA     string
	} `json:"head_pipeline"`
}

func (c checkout) gitlab(d *Delivery) error {
	raw, err := c.run("glab", "mr", "list", "--source-branch", d.Branch, "--all", "--output", "json")
	if err != nil {
		return err
	}
	var mrs []mergeRequest
	if json.Unmarshal([]byte(raw), &mrs) != nil || mrs == nil {
		return errors.New("glab 返回了无效的 MR 列表")
	}
	d.SyncSource = "gitlab"
	if len(mrs) == 0 {
		return nil
	}
	mr := mrs[0]
	for _, r := range mrs {
		if r.IID > mr.IID {
			mr = r
		}
	}
	if mr.IID <= 0 {
		return errors.New("glab 返回了无效的 MR 编号")
	}
	// GitLab's list endpoint often omits head_pipeline. The single MR
	// response has it even when the list gives only the summary.
	if mr.Pipeline == nil {
		raw, err = c.run("glab", "mr", "view", strconv.Itoa(mr.IID), "--output", "json")
		if err != nil {
			return err
		}
		var detail mergeRequest
		if json.Unmarshal([]byte(raw), &detail) != nil || detail.IID != mr.IID {
			return errors.New("glab 返回了无效的 MR 详情")
		}
		mr = detail
	}
	if mr.SHA != "" && !strings.HasPrefix(mr.SHA, d.Commit) {
		return nil
	}
	d.MR, d.MRURL = fmt.Sprintf("!%d", mr.IID), mr.URL
	if err := review(d, mr.State, false); err != nil {
		return err
	}
	d.PipelineStatus = "unknown"
	if p := mr.Pipeline; p != nil && (p.SHA == "" || strings.HasPrefix(p.SHA, d.Commit)) {
		d.PipelineStatus, d.PipelineURL = pipelineState(p.Status), p.URL
		if d.PipelineStatus == "failed" {
			d.PipelineError = p.Failure
			if d.PipelineError == "" {
				d.PipelineError = "GitLab 流水线失败"
			}
		}
	}
	return validateRemote(d)
}

func validateRemote(d *Delivery) error {
	c := Command{MRURL: d.MRURL, PipelineURL: d.PipelineURL, PipelineError: excerpt(strings.Join(strings.Fields(d.PipelineError), " "), 240)}
	if err := c.normalize(); err != nil {
		return err
	}
	d.MRURL, d.PipelineURL, d.PipelineError = c.MRURL, c.PipelineURL, c.PipelineError
	return nil
}
