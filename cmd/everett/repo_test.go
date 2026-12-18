package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestAuthoredSelection(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFixture(t, "go.mod", "module example.org/shop\n\ngo 1.26.0\n")
	writeFixture(t, "server/main.go", `package main
 import "net/http"
 func init(){panic("must not execute")}
 func main(){http.ListenAndServe(":8080",nil)}`)
	for _, pkg := range []string{"a", "b"} {
		writeFixture(t, pkg+"/shop_test.go", "package "+pkg+`
 import tt "testing"
 func TestSame(t *tt.T){}
 func TestOther(t *tt.T){}
 func Testlower(t *tt.T){}
 `)
	}
	for _, args := range [][]string{{"discover", "./...", "--test", "TestSame"}, {"discover", "--test", "TestSame", "./..."}} {
		s, _ := dispatch(args)
		if s.ExitCode != 0 || len(s.Repository.Targets) != 2 || s.Repository.Targets[0].Project.Package != "example.org/shop/a" || s.Repository.Targets[1].Project.Package != "example.org/shop/b" {
			t.Fatalf("%+v", s)
		}
	}
	for _, args := range [][]string{{"fuzz", "./server"}, {"fuzz", "./...", "--test", "TestMissing"}, {"fuzz", "--test", "TestMissing", "--package", "./a"}} {
		s, _ := dispatch(args)
		if s.ExitCode != 2 || !strings.Contains(s.Error, "Add a Go test") {
			t.Fatalf("%+v", s)
		}
	}
	writeFixture(t, "old.json", `{"repo":{"version":1}}`)
	s, _ := dispatch([]string{"inspect", "old.json"})
	if !strings.Contains(s.Error, "original Everett") {
		t.Fatal(s.Error)
	}
}

func TestAuthoredHTTP(t *testing.T) {
	t.Chdir(t.TempDir())
	const mod = "module example.org/service\n\ngo 1.26.0\n"
	writeFixture(t, "go.mod", mod)
	writeFixture(t, "gosim.json", `{"schema":2,"features":["rt","net"],"simulation_os":"linux"}`)
	const source = `package service
 import ("testing";"net/http")
 type recorder struct{ http.ResponseWriter; code int }
 func (r *recorder) WriteHeader(code int){r.code=code}
 func TestSkip(t *testing.T){t.Skip("optional")}
 func TestHandler(t *testing.T){
 req,err:=http.NewRequest("POST","http://shop/orders",nil)
 if err!=nil{t.Fatal(err)}
 res:=new(recorder)
 handler:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(409)})
 handler.ServeHTTP(res,req)
 t.Cleanup(func(){if res.code!=201{t.Error("order rejected")}})
 }`
	writeFixture(t, "service_test.go", source)
	writeFixture(t, "broken/broken_test.go", `package broken
import "testing"
func TestBlocked(t *testing.T){missingDependency()}`)
	s, _ := dispatch([]string{"fuzz", "./...", "--runs", "4"})
	if s.ExitCode != 1 || len(s.Findings) != 1 || s.Repository.Targets[1].Status != "skipped" || s.Repository.Targets[2].Status != "blocked" || s.Findings[0].Signature.Detail == "" || !strings.Contains(s.Findings[0].Signature.Detail, "order rejected") {
		t.Fatal(renderExploration(s, "everett", true))
	}
	if data, _ := os.ReadFile("go.mod"); string(data) != mod {
		t.Fatal("modified go.mod")
	}
	if _, err := os.Stat("go.sum"); !os.IsNotExist(err) {
		t.Fatal("created go.sum")
	}
	replay := func(mode string, want int) {
		t.Helper()
		result, _ := dispatch([]string{"replay", "--mode", mode, s.Findings[0].Artifact})
		if result.ExitCode != want {
			t.Fatalf("%s replay: %+v", mode, result)
		}
	}
	replay("exact", 1)
	writeFixture(t, "service_test.go", strings.Replace(source, "409", "201", 1))
	replay("exact", 2)
	replay("regression", 0)
}

func TestUnsupportedGoVersion(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFixture(t, "go.mod", "module example.org/new\n\ngo 1.99.0\n")
	writeFixture(t, "new_test.go", "package new\nimport \"testing\"\nfunc TestNew(t *testing.T){}\n")
	s, _ := dispatch([]string{"discover", "./..."})
	if s.ExitCode != 2 || !strings.Contains(s.Error, "GoSim v0.9.2 supports Go 1.25 and 1.26") {
		t.Fatalf("%+v", s)
	}
}
