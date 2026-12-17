# A byte boundary

Run in an empty temporary directory with a current Everett CLI on PATH.
The deliberately faulty encoder promises to preserve counters from 0 to 511.
Compare decoded output with the original value, independent of how it is stored.

```sh
export GOTOOLCHAIN=go1.26.12 GOWORK=off
go mod init example.org/counter
go get github.com/jalsol/everett/scenario@v0.2.0
cat > counter_test.go <<'GO'
package counter

import (
    "context"
    "fmt"
    "testing"

    "github.com/jalsol/everett/scenario"
)

func encode(n int) int { return int(byte(n)) }

func TestCounter(t *testing.T) {
    scenario.RunWorkload(t, scenario.Workload{
        Properties: []scenario.Property{{ID: "preserved", Kind: scenario.Always}},
        Run: func(_ context.Context, w *scenario.WorkloadContext) error {
            n := w.Int(0, 511)
            got := encode(n)
            if n > 255 {
                w.Coverage("above-byte")
            }
            w.Always("preserved", got == n, fmt.Sprintf("input=%d output=%d", n, got))
            return nil
        },
    })
}
GO
go test .
everett discover . --format text
everett fuzz . --test TestCounter --runs 20 --wall 60s --format text
```

Native execution checks zero. A value above 255 should expose truncation.
Expect exit 1 on confirmation. Copy the reported exact replay command before
editing. For a regression exercise, change only the conversion to uint16 and
replay the same artifact in regression mode. Keep the original input range.
