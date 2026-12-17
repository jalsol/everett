package crashpoint

import (
	"errors"
	"testing"
)

func TestMutationOutcomes(t *testing.T) {
	var seen []string
	Install(func(site, op string) { seen = append(seen, site+op) })
	defer Install(nil)
	fail := errors.New("failed")
	if err := Remove("a", func(string) error { return fail })("x"); err != fail {
		t.Fatal(err)
	}
	write := Write("b", func(data []byte) (int, error) { return len(data), nil })
	if n, err := write(nil); n != 0 || err != nil {
		t.Fatalf("empty write: %d %v", n, err)
	}
	if n, err := write([]byte("ok")); n != 2 || err != nil {
		t.Fatalf("write: %d %v", n, err)
	}
	if len(seen) != 1 || seen[0] != "bWrite" {
		t.Fatal(seen)
	}
}
