package replay

import "time"

const (
	virtualLimit  = time.Second
	maxFrameBytes = 128 * 1024
	maxLogBytes   = 512 * 1024
	scenarioEnv   = "EVERETT_SCENARIO"
	eventTag      = "everett.replay"
	workerTestID  = "TestCollectorWorker"
)

type terminal struct {
	Identity Identity  `json:"identity"`
	Verdicts []Verdict `json:"verdicts,omitempty"`
	Frontier bool      `json:"frontier,omitempty"`
	Invalid  string    `json:"invalid,omitempty"`
}

type frame struct {
	Sequence int       `json:"sequence"`
	Record   *Record   `json:"record,omitempty"`
	Terminal *terminal `json:"terminal,omitempty"`
}
