package scenario

import (
	"context"
	"errors"
	"testing"
)

func TestEvidenceConsistency(t *testing.T) {
	r := New("collector")
	records := []string{"B"}
	values := map[string]int64{"depth": 1}
	first := Snapshot{Component: "queue", View: "records", Revision: 2, Records: records}
	second := Snapshot{Component: "queue", View: "depth", Revision: 3, Values: values}
	read := func(snapshot Snapshot) SnapshotReader { return func() (Snapshot, error) { return snapshot, nil } }
	require := EvidenceRequirement{Views: []View{{"queue", "records"}, {"queue", "depth"}}}
	for _, o := range []Observation{
		r.Observe(read(first), read(second)),
		r.Observe(read(first)),
		r.Observe(func() (Snapshot, error) { return Snapshot{}, errors.New("offline") }),
	} {
		if _, err := o.Require(require); !errors.Is(err, ErrInconclusive) {
			t.Fatalf("inconsistent or missing read: %v", err)
		}
	}
	second.Component = "peer"
	require.Views[1].Component = "peer"
	if _, err := r.Observe(read(first), read(second)).Require(require); !errors.Is(err, ErrInconclusive) {
		t.Fatalf("uncoordinated cross-component read: %v", err)
	}
	coordinated := r.ObserveCoordinated(func() ([]Snapshot, error) { return []Snapshot{first, second}, nil })
	records[0] = "changed"
	values["depth"] = 4
	selected, err := coordinated.Require(require)
	if err != nil || selected[0].Records[0] != "B" || selected[1].Values["depth"] != 1 {
		t.Fatalf("mutable coordinated snapshot: %+v, %v", selected, err)
	}
}

func TestImmutableEventFields(t *testing.T) {
	r := New("collector")
	fields := map[string]string{"record": "B"}
	if err := r.Register("commit", Action{Run: func(_ context.Context, op *Operation, _ string) error {
		if err := op.EmitFields("committed", fields); err != nil {
			return err
		}
		fields["record"] = "changed"
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	op, err := r.Start("commit", "")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := r.Join(t.Context(), op); err != nil || result.Err != nil {
		t.Fatalf("join: %+v, %v", result, err)
	}
	event, err := r.Await(t.Context(), op, "committed", 1)
	if err != nil || event.Fields["record"] != "B" {
		t.Fatalf("event evidence: %+v, %v", event, err)
	}
	event.Fields["record"] = "changed again"
	if got := r.Observe().Events[1].Fields["record"]; got != "B" {
		t.Fatalf("journal was changed to %q", got)
	}
}
