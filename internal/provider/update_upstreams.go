package provider

import (
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/update"
)

// updateUpstreams are the Remote magpies switched on, in the order they
// were added, each address once.
func updateUpstreams() []update.Upstream {
	var out []update.Upstream
	for _, p := range sharedAll() {
		if !p.IsRemoteMagpie() || p.Off {
			continue
		}
		key := p.Key
		for _, k := range p.Keys {
			if key == "" && !k.Off {
				key = k.Key
			}
		}
		first := p.Anthropic
		for _, u := range []string{p.Chat, p.Responses} {
			if first == "" {
				first = u
			}
		}
		for _, a := range append([]string{first}, p.Addresses...) {
			if a = strings.TrimSpace(a); a == "" {
				continue
			}
			root := magpieRoot(a)
			if !slices.ContainsFunc(out, func(u update.Upstream) bool { return strings.EqualFold(u.Root, root) }) {
				out = append(out, update.Upstream{Root: root, Key: key})
			}
		}
	}
	return out
}
