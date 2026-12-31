package library

// Drop only the former built-ins, before resolving this computer's binary.
// Keep Applied so sync can withdraw its own agent entries as usual.
func (l *Library) removeRetiredServers() {
	for i := len(l.MCP) - 1; i >= 0; i-- {
		s := l.MCP[i]
		if s == nil || len(s.Args) != 2 || !ownServer(s) || s.Bridge != "" {
			continue
		}
		var kind string
		switch s.Name {
		case "magpie-image":
			kind = "image"
		case "magpie-web-search":
			kind = "search"
		case "magpie-artifacts":
			kind = "artifacts"
		case "magpie-sessions":
			kind = "sessions"
		default:
			continue
		}
		if s.Args[1] == kind {
			_ = removeServer(l, s.Name)
		}
	}
}
