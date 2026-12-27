package main

import "testing"

func TestValidWorkspaceID(t *testing.T) {
	for _, value := range []string{"llm-dobj3rfklp2nl3if", "ws-example-123"} {
		if !validWorkspaceID(value) {
			t.Fatalf("expected valid workspace ID: %s", value)
		}
	}
	for _, value := range []string{"dobj3rfklp2nl3if", "llm_abc", "https://llm-example"} {
		if validWorkspaceID(value) {
			t.Fatalf("expected invalid workspace ID: %s", value)
		}
	}
}
