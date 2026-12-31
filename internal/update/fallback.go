package update

import "context"

// No release source is available, including when an old settings file
// explicitly selected GitHub.
func fallsBack(context.Context) bool { return false }
func githubOnly() bool               { return false }
