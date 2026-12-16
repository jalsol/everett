// Package testprotocol carries a single schedule between Everett and a Go test.
package testprotocol

const (
	RequestEnv  = "EVERETT_TEST_REQUEST"
	ResponseEnv = "EVERETT_TEST_RESPONSE"
	MaxActions  = 128
)

type Request struct {
	Choices  []string
	Frontier bool
}

type Step struct {
	Options []string
	Chosen  string
}

type Response struct {
	Test     string
	Steps    []Step
	Frontier bool
	Invalid  string
	Failed   bool
	Failure  string
}
