package replay

import (
	"strings"
	"testing"
)

func TestRepoUncaughtPanicClassifiesOrigin(t *testing.T) {
	for _, test := range []struct {
		name      string
		log       string
		value     string
		simulator bool
	}{
		{
			name:      "simulator unsupported reflect",
			log:       `{"level":"ERROR","msg":"uncaught panic","panic":"gosim reflect: reflected channel operations are unsupported","traceback":["goroutine 19 [running]:","translated/github.com/neria-cloud/gosim/internal_/compat/shims/testing.tRunner.func1.2()","  testing.go:802","panic({0x1, 0x2})","  runtime/panic.go:860","translated/github.com/neria-cloud/gosim/internal_/compat/shims/reflect.wrapType({0x1, 0x2})","  reflect/type.go:92","translated/example.org/app.TestBoom()","  app_test.go:10"]}`,
			value:     "gosim reflect: reflected channel operations are unsupported",
			simulator: true,
		},
		{
			name:      "simulator runtime frame",
			log:       `{"level":"ERROR","msg":"uncaught panic","panic":"runtime error: invalid memory address or nil pointer dereference","traceback":["goroutine 19 [running]:","panic({0x1, 0x2})","  runtime/panic.go:860","github.com/neria-cloud/gosim/rt/runtime.Chan[...].Len(0x1)","  chan.go:382","translated/example.org/app.TestGroup()","  app_test.go:13"]}`,
			value:     "runtime error: invalid memory address or nil pointer dereference",
			simulator: true,
		},
		{
			name:      "application panic",
			log:       `{"level":"ERROR","msg":"uncaught panic","panic":"boom from test","traceback":["goroutine 19 [running]:","panic({0x1, 0x2})","  runtime/panic.go:860","translated/example.org/app.TestBoom()","  app_test.go:10"]}`,
			value:     "boom from test",
			simulator: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, simulator, ok := repoUncaughtPanic([]byte(test.log + "\n"))
			if !ok || value != test.value || simulator != test.simulator {
				t.Fatalf("got %q, simulator=%v, ok=%v", value, simulator, ok)
			}
		})
	}
	if _, _, ok := repoUncaughtPanic([]byte(strings.Join([]string{"not json", `{"msg":"other"}`}, "\n"))); ok {
		t.Fatal("found a panic without an uncaught panic record")
	}
}
