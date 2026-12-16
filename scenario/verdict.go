package scenario

type Status string

const (
	Satisfied    Status = "satisfied"
	Violation    Status = "violation"
	Unexercised  Status = "unexercised"
	Inconclusive Status = "inconclusive"
)

type Verdict struct {
	Property string
	Status   Status
	Detail   string
}
