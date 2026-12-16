package collectorscenario

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/jalsol/everett/scenario"
)

// BatchRecords decodes the immutable peer evidence carried by an upload or
// acknowledgment event.
func BatchRecords(event scenario.Event) ([]string, error) {
	var records []string
	if err := json.Unmarshal([]byte(event.Fields["records"]), &records); err != nil {
		return nil, err
	}
	if len(records) == 0 || slices.Contains(records, "") {
		return nil, fmt.Errorf("invalid peer batch")
	}
	return records, nil
}

// PeerEvidence separates observed public outcomes from the expected delivery.
type PeerEvidence struct {
	Accepted          []string `json:"accepted"`
	FirstUploads      []string `json:"first_uploads"`
	FirstAcknowledged []string `json:"first_acknowledged"`
	ExpectedFollowUp  []string `json:"expected_follow_up"`
	FollowUpUploads   []string `json:"follow_up_uploads"`
}

// CheckPreservation uses only journaled public outcomes and peer observations.
// A successful closed window can contain zero upload events.
func CheckPreservation(state scenario.Observation) (scenario.Verdict, PeerEvidence) {
	var peer PeerEvidence
	v := scenario.Verdict{Property: Guarantee, Trigger: WindowClosed, Status: scenario.Inconclusive,
		Boundary: state.Boundary, At: state.At, Detail: "incomplete follow-up observation"}
	if state.Unavailable != "" || state.Boundary != uint64(len(state.Events)) {
		return v, peer
	}
	for i, event := range state.Events {
		if event.Sequence != uint64(i+1) {
			return v, peer
		}
	}

	var owed scenario.Obligations
	uploaded := []string{}
	var firstCompleted, probeJoined bool
	var opened, closed scenario.Event
	var evidence []uint64
	for _, event := range state.Events {
		if event.Kind == "join" && closed.Sequence != 0 &&
			event.Occurrence.Operation == closed.Occurrence.Operation {
			probeJoined = true
		}
		if event.Kind != "milestone" {
			continue
		}
		switch event.Occurrence.Name {
		case Accepted:
			record := event.Fields["record"]
			if opened.Sequence != 0 || record == "" {
				return v, peer
			}
			owed.Commit(record)
			peer.Accepted = append(peer.Accepted, record)
		case Uploaded, Acknowledged:
			records, err := BatchRecords(event)
			if err != nil {
				return v, peer
			}
			if opened.Sequence == 0 {
				if event.Occurrence.Name == Acknowledged {
					owed.Delivered(records)
					peer.FirstAcknowledged = append(peer.FirstAcknowledged, records...)
				} else {
					peer.FirstUploads = append(peer.FirstUploads, records...)
				}
			} else {
				if closed.Sequence != 0 || event.Occurrence.Operation != opened.Occurrence.Operation {
					return v, peer
				}
				if event.Occurrence.Name == Uploaded {
					uploaded = append(uploaded, records...)
				}
			}
		case Completed:
			firstCompleted = true
		case WindowOpened:
			if !firstCompleted || opened.Sequence != 0 {
				return v, peer
			}
			opened = event
			peer.ExpectedFollowUp = append([]string{}, owed.Pending()...)
		case WindowClosed:
			if opened.Sequence == 0 || closed.Sequence != 0 || event.Occurrence.Operation != opened.Occurrence.Operation {
				return v, peer
			}
			closed = event
		default:
			continue
		}
		evidence = append(evidence, event.Sequence)
	}
	if !probeJoined {
		return v, peer
	}

	peer.FollowUpUploads = uploaded
	v.TriggerSequence, v.Evidence = closed.Sequence, evidence
	for _, record := range peer.ExpectedFollowUp {
		if !slices.Contains(uploaded, record) {
			v.Affected = append(v.Affected, record)
		}
	}
	v.Status, v.Detail = scenario.Satisfied, "follow-up sync uploaded all records still owed"
	if len(v.Affected) != 0 {
		v.Status = scenario.Violation
		v.Detail = fmt.Sprintf("follow-up sync omitted accepted, unacknowledged records %v", v.Affected)
	}
	return v, peer
}
