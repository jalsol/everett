package scenario

import (
	"fmt"
	"maps"
	"slices"
)

type Snapshot struct {
	Component string
	View      string
	Revision  uint64
	Records   []string
	Values    map[string]int64
}

type SnapshotReader func() (Snapshot, error)

type View struct {
	Component string
	Name      string
}

type EvidenceRequirement struct {
	Views []View
}

func copySnapshot(snapshot Snapshot) Snapshot {
	snapshot.Records = slices.Clone(snapshot.Records)
	snapshot.Values = maps.Clone(snapshot.Values)
	return snapshot
}

// Require returns the requested views in declaration order. Multiple views
// of a component must share a revision. Cross-component reads must have been
// made under the caller's single coordination boundary.
func (o Observation) Require(required EvidenceRequirement) ([]Snapshot, error) {
	if len(required.Views) != 0 && o.Unavailable != "" {
		return nil, fmt.Errorf("%w: %s", ErrInconclusive, o.Unavailable)
	}
	revisions := make(map[string]uint64)
	var selected []Snapshot
	for _, view := range required.Views {
		index := slices.IndexFunc(o.Snapshots, func(s Snapshot) bool {
			return s.Component == view.Component && s.View == view.Name
		})
		if index == -1 {
			return nil, fmt.Errorf("%w: missing view %s/%s", ErrInconclusive, view.Component, view.Name)
		}
		snapshot := o.Snapshots[index]
		for _, other := range o.Snapshots[index+1:] {
			if other.Component == snapshot.Component && other.View == snapshot.View {
				return nil, fmt.Errorf("%w: repeated view %s/%s", ErrInconclusive, view.Component, view.Name)
			}
		}
		if revision, found := revisions[view.Component]; found && revision != snapshot.Revision {
			return nil, fmt.Errorf("%w: mixed revisions for %s", ErrInconclusive, view.Component)
		}
		revisions[view.Component] = snapshot.Revision
		selected = append(selected, copySnapshot(snapshot))
	}
	if len(revisions) > 1 && !o.Coordinated {
		return nil, fmt.Errorf("%w: cross-component read requires coordination", ErrInconclusive)
	}
	return selected, nil
}
