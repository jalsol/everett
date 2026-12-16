package scenario

// Input methods are replaced by the decision tape when a worker request is active.

func (r *workloadRun) inputInt(minimum, maximum int) int { return minimum }

func (r *workloadRun) inputChoice(options []string) string { return options[0] }

func (r *workloadRun) inputBytes(maxBytes int) []byte { return nil }
