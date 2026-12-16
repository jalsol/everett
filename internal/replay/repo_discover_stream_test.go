//go:build !sim && unix

package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverRepositoryStreamsLargePackageListing(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/large\n\ngo 1.26.12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const packageCount = 8
	var listing bytes.Buffer
	for index := 0; index < packageCount; index++ {
		name := fmt.Sprintf("p%d", index)
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte("package "+name+"\n\nfunc Run() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		entry, err := json.Marshal(map[string]any{
			"Dir": dir, "ImportPath": "example.com/large/" + name, "Name": name,
			"GoFiles": []string{"p.go"},
			"Module": map[string]string{
				"Path": "example.com/large", "Dir": root, "GoMod": filepath.Join(root, "go.mod"),
			},
			"Padding": strings.Repeat("x", 100*1024),
		})
		if err != nil {
			t.Fatal(err)
		}
		listing.Write(entry)
		listing.WriteByte('\n')
	}
	if listing.Len() <= maxLogBytes {
		t.Fatalf("test listing is only %d bytes", listing.Len())
	}
	listingPath := filepath.Join(root, "listing.json")
	if err := os.WriteFile(listingPath, listing.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	shim := filepath.Join(bin, "go")
	if err := os.WriteFile(shim, []byte("#!/bin/sh\nexec cat \"$EVERETT_TEST_LISTING\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EVERETT_TEST_LISTING", listingPath)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Chdir(root)
	inventory, err := DiscoverRepository(context.Background(), "./...")
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Packages) != packageCount {
		t.Fatalf("discovered %d packages, want %d", len(inventory.Packages), packageCount)
	}
	var components int
	for _, target := range inventory.Targets {
		if target.Origin == RepoComponent {
			components++
		}
	}
	if components != packageCount {
		t.Fatalf("discovered %d component targets, want %d", components, packageCount)
	}
}

func TestDecodeRepoListReportsMalformedInput(t *testing.T) {
	listing := `{"ImportPath":"example.com/one"}` + "\n" + `{"ImportPath":`
	listed, err := decodeRepoList(strings.NewReader(listing))
	if err == nil {
		t.Fatalf("malformed listing was accepted: %+v", listed)
	}
	if len(listed) != 1 {
		t.Fatalf("decoded %d packages before the error, want 1", len(listed))
	}
}
