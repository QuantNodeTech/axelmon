package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"time"
)

// A ContractPoll is one poll as its voting verifier contract reports it. The
// chain is the authority on who voted; axelarscan is an index of it and can
// miss transactions.
type ContractPoll struct {
	Finished bool
	Quorum   *big.Int
	// Tallies holds, for every message of the poll, the weight behind each
	// vote option.
	Tallies []map[string]*big.Int
	// Voted says for every participant whether its vote is on chain.
	Voted map[string]bool
}

// HasVoted reports whether the account's vote is on chain. participant is
// false when the contract does not list the account for this poll.
func (p ContractPoll) HasVoted(account string) (voted, participant bool) {
	voted, participant = p.Voted[account]
	return voted, participant
}

// Unanimous reports whether every vote of the poll went to the same option
// and that option reached the quorum, for every message. The contract does
// not say how a single account voted, but in a unanimous poll every voter
// voted with the majority.
func (p ContractPoll) Unanimous() bool {
	if !p.Finished || p.Quorum == nil || p.Quorum.Sign() <= 0 || len(p.Tallies) == 0 {
		return false
	}
	for _, tally := range p.Tallies {
		options := 0
		reached := false
		for _, weight := range tally {
			if weight.Sign() == 0 {
				continue
			}
			options++
			reached = weight.Cmp(p.Quorum) >= 0
		}
		if options != 1 || !reached {
			return false
		}
	}
	return true
}

// ParseContractPoll decodes the answer of the `poll` query of a voting
// verifier contract, as the REST API wraps it.
func ParseContractPoll(body []byte) (ContractPoll, error) {
	var res struct {
		Data struct {
			Poll *struct {
				Quorum        string              `json:"quorum"`
				Finished      bool                `json:"finished"`
				Tallies       []map[string]string `json:"tallies"`
				Participation map[string]struct {
					Voted bool `json:"voted"`
				} `json:"participation"`
			} `json:"poll"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return ContractPoll{}, fmt.Errorf("failed to unmarshal contract poll: %w", err)
	}
	if res.Data.Poll == nil || res.Data.Poll.Participation == nil {
		return ContractPoll{}, fmt.Errorf("contract answer has no poll")
	}

	poll := ContractPoll{
		Finished: res.Data.Poll.Finished,
		Voted:    make(map[string]bool, len(res.Data.Poll.Participation)),
	}
	quorum, ok := new(big.Int).SetString(res.Data.Poll.Quorum, 10)
	if !ok {
		return ContractPoll{}, fmt.Errorf("contract poll has no readable quorum: %q", res.Data.Poll.Quorum)
	}
	poll.Quorum = quorum
	for _, raw := range res.Data.Poll.Tallies {
		tally := make(map[string]*big.Int, len(raw))
		for option, value := range raw {
			weight, ok := new(big.Int).SetString(value, 10)
			if !ok {
				return ContractPoll{}, fmt.Errorf("contract poll has an unreadable tally: %q", value)
			}
			tally[option] = weight
		}
		poll.Tallies = append(poll.Tallies, tally)
	}
	for account, p := range res.Data.Poll.Participation {
		poll.Voted[account] = p.Voted
	}
	return poll, nil
}

// GetContractPoll reads one poll from its voting verifier contract through
// the REST API of the Axelar node.
func (c *Client) GetContractPoll(contract string, pollID string) (ContractPoll, error) {
	query, err := json.Marshal(map[string]any{"poll": map[string]string{"poll_id": pollID}})
	if err != nil {
		return ContractPoll{}, err
	}
	url := fmt.Sprintf("%s/cosmwasm/wasm/v1/contract/%s/smart/%s",
		c.axelar, contract, base64.URLEncoding.EncodeToString(query))

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return ContractPoll{}, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ContractPoll{}, fmt.Errorf("failed to read response body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return ContractPoll{}, fmt.Errorf("non-200 response from the node API: %s", resp.Status)
	}
	return ParseContractPoll(body)
}
