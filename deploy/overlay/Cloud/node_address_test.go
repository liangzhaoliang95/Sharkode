package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalRelayAddress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "current")
	t.Setenv("SHARKODE_NODE_FILE", path)
	nodes := []privateNode{{ID: "local", Address: "1.1.1.1"}, {ID: "other", Address: "1.1.1.1"}}
	for _, v := range []string{"local 8.8.8.8", "local 192.168.1.2", "bad"} {
		if err := os.WriteFile(path, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
		refreshNodeAddress(nodes)
		if nodes[0].Address != "8.8.8.8" || nodes[1].Address != "1.1.1.1" {
			t.Fatal(nodes)
		}
	}
}
