package main

import "regexp"

var dashScopeWorkspaceID = regexp.MustCompile(`^(llm|ws)-[a-z0-9-]+$`)

func validWorkspaceID(value string) bool {
	return dashScopeWorkspaceID.MatchString(value)
}
