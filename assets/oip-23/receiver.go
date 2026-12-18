// This overlay adds a test entry point to go-cross v1.5.0's Istanbul core.
package core

import (
	"math/big"

	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/consensus/istanbul/protocols"
)

// OIP23Receiver starts at the prepared view and passes wire messages to the real handler.
func (c *Core) OIP23Receiver(set istanbul.ValidatorSet, proposal istanbul.Proposal, round *big.Int) func([]byte) (int, error) {
	view := &istanbul.View{Sequence: proposal.Number(), Round: round}
	c.valSet = set
	c.current = newRoundState(view, set, protocols.NewPreprepare(view.Sequence, round, proposal), nil, nil, nil, c.backend.HasBadProposal)
	c.state = StatePrepared
	return func(raw []byte) (int, error) {
		err := c.handleEncodedMsg(protocols.CommitCode, raw)
		return c.current.Commits.Size(), err
	}
}
