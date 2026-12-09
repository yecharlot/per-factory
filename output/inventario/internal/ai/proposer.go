package ai

// Optional PER-style AI modules: they SUGGEST structured proposals only.
// They never commit entity memory.

type Proposal struct {
	Entity     string            `json:"entity"`
	Transition string            `json:"transition"`
	Payload    map[string]string `json:"payload"`
}

type Proposer interface {
	Suggest(entity string, snapshot map[string]string, version uint64) ([]Proposal, error)
}

// Enabled modules from domain spec: ['stock_assistant']
var Enabled = []string{"stock_assistant"}

type NullProposer struct{}

func (NullProposer) Suggest(string, map[string]string, uint64) ([]Proposal, error) {
	return nil, nil
}
