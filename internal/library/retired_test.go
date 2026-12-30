package library

import "testing"

func TestRetiredBuiltinsLeaveUserServersAlone(t *testing.T) {
	for name, kind := range map[string]string{"magpie-image": "image", "magpie-web-search": "search", "magpie-artifacts": "artifacts", "magpie-sessions": "sessions"} {
		for _, tc := range []struct {
			cmd, transport, name string
			args                 []string
			gone                 bool
		}{
			{"magpie", "stdio", name, []string{"mcp", kind}, true},
			{"C:\\Tools\\magpie.exe", "stdio", name, []string{"mcp", kind}, true},
			{"custom", "stdio", name, []string{"mcp", kind}, false},
			{"magpie", "stdio", "my-own", []string{"mcp", kind}, false},
			{"magpie", "http", name, []string{"mcp", kind}, false},
			{"magpie", "stdio", name, []string{"mcp", "browser"}, false},
		} {
			l := Library{MCP: []*Server{{Name: tc.name, Transport: tc.transport, Command: tc.cmd, Args: tc.args}}}
			l.removeRetiredServers()
			l.removeRetiredServers()
			if (len(l.MCP) == 0) != tc.gone {
				t.Errorf("unexpected withdrawal for %+v", tc)
			}
		}
	}
}
