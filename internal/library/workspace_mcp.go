package library

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/gateway"
)

const (
	workspaceName  = "better-workspace"
	guideBegin     = "<!-- better-workspace:mcp-guide:begin -->"
	guideEnd       = "<!-- better-workspace:mcp-guide:end -->"
	workspaceGuide = guideBegin + "\n有项目目录和明确目标时，先用 workspace_track（路由中为 better-workspace__workspace_track）query，复用 taskId。仅开工、进展、阻塞、验证和交付时记录变化。只报实测结果，不传密钥或对话。闲聊、无目录、用户要求跳过或拒绝时不记录。失败不阻塞工作，补交沿用 eventId 和原 at（RFC3339）。\n" + guideEnd
)

type WorkspaceSetup struct {
	Agents            []string `json:"agents"`
	ApplyInstructions bool     `json:"applyInstructions"`
	EnableHub         bool     `json:"enableHub"`
}

type WorkspaceAgent struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Installed         bool   `json:"installed"`
	MCPConnected      bool   `json:"mcpConnected"`
	InstructionSynced bool   `json:"instructionSynced"`
}

type WorkspaceStatus struct {
	Enabled            bool             `json:"enabled"`
	HubEnabled         bool             `json:"hubEnabled"`
	ServerName         string           `json:"serverName"`
	HTTPEndpoint       string           `json:"httpEndpoint"`
	StdioCommand       string           `json:"stdioCommand"`
	StdioArgs          []string         `json:"stdioArgs"`
	InstructionSnippet string           `json:"instructionSnippet"`
	InstructionApplied bool             `json:"instructionApplied"`
	Agents             []WorkspaceAgent `json:"agents"`
}

func workspaceTargets(s *Server) []*Target {
	return slices.DeleteFunc(Targets(), func(t *Target) bool {
		return t.Agent.WSL != "" || t.Gone || t.MCP == nil || t.MCP.supports(s) != nil
	})
}

// ReadWorkspaceMCP inspects the actual entries, without running Library
// reconciliation or starting a connection to an agent.
func ReadWorkspaceMCP(enabled bool) (WorkspaceStatus, error) {
	_, spec, err := filledServer(workspaceName, nil, true)
	if err != nil {
		return WorkspaceStatus{}, err
	}
	l, err := loadLocked()
	if err != nil {
		return WorkspaceStatus{}, err
	}
	out := WorkspaceStatus{Enabled: enabled, HubEnabled: l.MCPHub, ServerName: workspaceName,
		HTTPEndpoint: "http://127.0.0.1:" + gateway.Port() + gateway.WorkspaceMCPPath, StdioCommand: spec.Command, StdioArgs: spec.Args, InstructionSnippet: workspaceGuide, Agents: []WorkspaceAgent{}}
	guide := l.instrSet(workspaceName)
	out.InstructionApplied = guide != nil && guide.On && strings.Contains(setText(l.textPath(guide.ID)), workspaceGuide)
	s := l.server(workspaceName)
	for _, t := range workspaceTargets(&spec) {
		id := t.Agent.ID
		a := WorkspaceAgent{ID: id, Name: t.Agent.Name, Installed: true}
		if out.InstructionApplied && guide.gives(id) && slices.Contains(l.Instructions.Agents, id) && t.Instructions != "" {
			_, part, _, ok := split(instrText(t))
			a.InstructionSynced = ok && strings.Contains(part, workspaceGuide) && (t.Override == "" || readText(t.Override) == "")
		}
		a.MCPConnected = l.workspaceConnected(t, s)
		out.Agents = append(out.Agents, a)
	}
	return out, nil
}

func (l *Library) workspaceConnected(t *Target, s *Server) bool {
	id := t.Agent.ID
	if s == nil || !isWorkspace(s) || s.Hidden || !slices.Contains(s.Agents, id) || slices.Contains(s.DisabledTools, "workspace_track") {
		return false
	}
	entries, err := t.MCP.entries()
	if err != nil {
		return false
	}
	applied := l.applied(id)
	if slices.Contains(applied.MCP, s.Name) {
		if direct, ok := t.MCP.decode(s.Name, entries[s.Name]); ok && isWorkspace(direct) && direct.Command == s.Command {
			return true
		}
	}
	if !l.MCPHub || !inHub(s, id) || !slices.Contains(applied.MCP, HubEntry) {
		return false
	}
	hub, ok := t.MCP.decode(HubEntry, entries[HubEntry])
	if !ok {
		return false
	}
	return hub.URL == strings.TrimRight(gatewayOf(t), "/")+gateway.HubMCPPath+url.PathEscape(hubID(t)) ||
		hub.Command == s.Command && slices.Equal(hub.Args, []string{"mcp", "hub", hubID(t)})
}

// SetupWorkspaceMCP uses the market's executable resolution and distribution
// transaction for both the first install and subsequent selections.
func SetupWorkspaceMCP(req WorkspaceSetup) error {
	if req.Agents == nil {
		return errors.New("workspace: agents must be an explicit list")
	}
	_, spec, err := filledServer(workspaceName, nil, true)
	if err != nil {
		return err
	}
	spec.Agents = slices.Compact(slices.Sorted(slices.Values(req.Agents)))
	if err := spec.check(); err != nil {
		return err
	}
	all := workspaceTargets(&spec)
	var readers []string
	for _, id := range spec.Agents {
		i := slices.IndexFunc(all, func(t *Target) bool { return t.Agent.ID == id })
		if i < 0 {
			return fmt.Errorf("workspace: unavailable local MCP agent %q", id)
		}
		if all[i].Instructions != "" {
			readers = append(readers, id)
		}
	}
	if ids, changed := alike(spec.Agents, twinGroups(all, "mcp")); changed {
		return fmt.Errorf("workspace: select all agents sharing this MCP file: %s", strings.Join(ids, ", "))
	}
	res, err := changeMCP(func(l *Library) error {
		if req.ApplyInstructions {
			for _, t := range all {
				if t.Instructions == "" || !slices.Contains(readers, t.Agent.ID) {
					continue
				}
				for _, other := range all {
					if other.Instructions != "" && t.Field == other.Field && !slices.Contains(readers, other.Agent.ID) && l.instrFile(t.Instructions) == l.instrFile(other.Instructions) {
						return fmt.Errorf("workspace: %s and %s share an instruction file", t.Agent.ID, other.Agent.ID)
					}
				}
			}
			if _, err := l.workspaceGuideText(); err != nil {
				return err
			}
		}
		if old := l.server(workspaceName); old != nil {
			if !isWorkspace(old) || old.Remote() {
				return errors.New("workspace: server name already in use")
			}
			old.Command, old.Args, old.Agents = spec.Command, spec.Args, spec.Agents
			old.Hidden, old.Paused = false, nil
		} else if len(spec.Agents) > 0 {
			if name := l.haveServer(&spec); name != "" {
				return fmt.Errorf("workspace: already installed as %s", name)
			}
			l.MCP = append(l.MCP, &spec)
		}
		if req.EnableHub {
			l.MCPHub = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := workspaceProblems(res, spec.Agents); err != nil {
		return err
	}
	if !req.ApplyInstructions {
		return nil
	}
	res, err = changeInstructions(func(l *Library) error {
		text, err := l.workspaceGuideText()
		if err != nil {
			return err
		}
		g := l.instrSet(workspaceName)
		if g == nil {
			l.Instructions.Sets = append(l.Instructions.Sets, InstrSet{ID: workspaceName, Name: "Better Workspace"})
			g = l.instrSet(workspaceName)
		}
		g.On, g.Picked, g.Agents = true, true, readers
		for _, id := range readers {
			l.Instructions.Agents = set(l.Instructions.Agents, id, true)
		}
		return l.putText(l.textPath(g.ID), text)
	})
	if err != nil {
		return err
	}
	return workspaceProblems(res, readers)
}

func workspaceProblems(res *Result, agents []string) error {
	for _, p := range res.Problems {
		if slices.Contains(agents, p.Agent) && (p.What == "instructions" || p.What == "mcp" || p.What == "mcp:"+workspaceName || p.What == "mcp:"+HubEntry) {
			return fmt.Errorf("%s: %s", p.Agent, p.Error)
		}
	}
	return nil
}

func (l *Library) workspaceGuideText() (string, error) {
	if l.managed(workspaceName) {
		return "", errManaged
	}
	b, err := os.ReadFile(setPath(workspaceName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	old := string(b)
	before, rest, found := strings.Cut(old, guideBegin)
	_, after, end := strings.Cut(rest, guideEnd)
	if !found && !strings.Contains(old, guideEnd) {
		return strings.TrimSpace(old + "\n\n" + workspaceGuide), nil
	}
	if !end || strings.Count(old, guideBegin) != 1 || strings.Count(old, guideEnd) != 1 {
		return "", errors.New("workspace: invalid guide markers")
	}
	return before + workspaceGuide + after, nil
}
