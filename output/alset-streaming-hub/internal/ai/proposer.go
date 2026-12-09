package ai

type Proposal struct {
	Entity     string            `json:"entity"`
	Transition string            `json:"transition"`
	Payload    map[string]string `json:"payload"`
}

type Proposer interface {
	Suggest(entity string, snapshot map[string]string, version uint64) ([]Proposal, error)
}

var Enabled = []string{"stream_assistant"}

type NullProposer struct{}

func (NullProposer) Suggest(string, map[string]string, uint64) ([]Proposal, error) {
	return nil, nil
}
