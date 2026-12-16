//go:build !sim

package replay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstrumentRepoFileWrapsStandardHTTPAndExits(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	source := `package main

import (
	"log"
	"net"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("GET /default", func(w http.ResponseWriter, r *http.Request) {})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /explicit", func(w http.ResponseWriter, r *http.Request) {})
	mux.Handle("GET /handler", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	server := &http.Server{Addr: ":8080", Handler: mux}
	_ = server.ListenAndServe()
	_ = http.ListenAndServe(":8081", mux)
	_, _ = net.Listen("tcp", ":8082")
	if false {
		os.Exit(1)
		log.Fatal("failed")
		log.Fatalf("failed %d", 1)
	}
}
`
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := instrumentRepoFile(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	instrumented := string(data)
	for _, want := range []string{
		`everettRepoWrapFunc("GET /default"`,
		`everettRepoWrapFunc("POST /explicit"`,
		`everettRepoWrapHandler("GET /handler"`,
		`everettRepoListenServer(server)`,
		`everettRepoListenAndServe(":8081"`,
		`everettRepoNetListen("tcp"`,
		`everettRepoExit(1)`,
		`everettRepoFatal("failed")`,
		`everettRepoFatalf("failed %d", 1)`,
		`var _ = os.Exit`,
		`var _ = log.Fatal`,
	} {
		if want == "" {
			continue
		}
		if !strings.Contains(instrumented, want) {
			t.Fatalf("instrumented source lacks %q:\n%s", want, instrumented)
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
