package app

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"bharvest.io/axelmon/client/api"
)

func TestCountVotesAndLegacy(t *testing.T) {
	now := time.Now()
	records := []api.Record{
		// Everybody voted no and the poll failed: agreement.
		{ID: "1", Created: now, Failed: true, Participants: []string{"axelar1a", "axelar1b", "axelar1c"},
			Entries: map[string]api.Entry{"axelar1a": {}, "axelar1b": {}, "axelar1c": {}}},
		// We voted no against a yes majority.
		{ID: "2", Created: now, Success: true, Participants: []string{"axelar1a", "axelar1b", "axelar1c"},
			Entries: map[string]api.Entry{"axelar1a": {}, "axelar1b": {Value: true}, "axelar1c": {Value: true}}},
		// We did not vote.
		{ID: "3", Created: now, Success: true, Participants: []string{"axelar1a", "axelar1b", "axelar1c"},
			Entries: map[string]api.Entry{"axelar1b": {Value: true}, "axelar1c": {Value: true}}},
		// Still open: not counted.
		{ID: "4", Created: now, Participants: []string{"axelar1a", "axelar1b", "axelar1c"},
			Entries: map[string]api.Entry{"axelar1b": {Value: true}}},
	}

	counts := countVotes(records, "axelar1a", "axelar1a")
	want := map[api.VoteResult]int{api.VoteAgreed: 1, api.VoteMinority: 1, api.VoteNotVoted: 1}
	for _, r := range api.VoteResults {
		if counts[r] != want[r] {
			t.Errorf("%s: got %d, want %d", r, counts[r], want[r])
		}
	}

	// The legacy count calls both "no" votes missed and cannot see the absent vote.
	legacy := legacyVotes(records)["axelar1a"]
	if legacy.MissedCnt != 2 || legacy.TotalCnt != 2 {
		t.Errorf("legacy: got %d / %d, want 2 / 2", legacy.MissedCnt, legacy.TotalCnt)
	}
}

func TestCheckWindow(t *testing.T) {
	c := &Config{}
	if got := c.checkWindow(); got != 10*24*time.Hour {
		t.Errorf("default: got %v", got)
	}
	c.PollingVote.CheckPeriodDays = 1
	if got := c.checkWindow(); got != 24*time.Hour {
		t.Errorf("days: got %v", got)
	}
	c.PollingVote.CheckPeriodHours = 6
	if got := c.checkWindow(); got != 6*time.Hour {
		t.Errorf("hours: got %v", got)
	}
}

func TestConfirmNotVoted(t *testing.T) {
	now := time.Now()
	participants := []string{"axelar1a", "axelar1b", "axelar1c"}
	others := map[string]api.Entry{"axelar1b": {Value: true}, "axelar1c": {Value: true}}
	records := []api.Record{
		// axelarscan missed our vote; the poll was unanimous on chain.
		{ID: "1", PollID: "1", ContractAddress: "c", Created: now, Expired: true, Participants: participants, Entries: map[string]api.Entry{}},
		// axelarscan missed our vote; the poll was split on chain.
		{ID: "2", PollID: "2", ContractAddress: "c", Created: now, Success: true, Participants: participants, Entries: others},
		// We really did not vote.
		{ID: "3", PollID: "3", ContractAddress: "c", Created: now, Success: true, Participants: participants, Entries: others},
		// The contract cannot be read: stays not_voted.
		{ID: "4", PollID: "4", ContractAddress: "c", Created: now, Success: true, Participants: participants, Entries: others},
		// No contract address in the record: stays not_voted, no lookup.
		{ID: "5", PollID: "5", Created: now, Success: true, Participants: participants, Entries: others},
		// We voted according to axelarscan: no lookup.
		{ID: "6", PollID: "6", ContractAddress: "c", Created: now, Success: true, Participants: participants,
			Entries: map[string]api.Entry{"axelar1a": {Value: true}, "axelar1b": {Value: true}, "axelar1c": {Value: true}}},
	}
	tally := func(yes, no int64) []map[string]*big.Int {
		return []map[string]*big.Int{{"SucceededOnChain": big.NewInt(yes), "NotFound": big.NewInt(no)}}
	}
	var asked []string
	lookup := func(contract string, pollID string) (api.ContractPoll, error) {
		asked = append(asked, pollID)
		switch pollID {
		case "1":
			return api.ContractPoll{Finished: true, Quorum: big.NewInt(2), Tallies: tally(3, 0), Voted: map[string]bool{"axelar1a": true}}, nil
		case "2":
			return api.ContractPoll{Finished: true, Quorum: big.NewInt(2), Tallies: tally(2, 1), Voted: map[string]bool{"axelar1a": true}}, nil
		case "3":
			return api.ContractPoll{Finished: true, Quorum: big.NewInt(2), Tallies: tally(2, 0), Voted: map[string]bool{"axelar1a": false}}, nil
		}
		return api.ContractPoll{}, errors.New("node down")
	}

	counts := countVotes(records, "axelar1a", "axelar1a")
	if counts[api.VoteNotVoted] != 5 || counts[api.VoteAgreed] != 1 {
		t.Fatalf("before: %v", counts)
	}
	confirmNotVoted(records, counts, lookup, "axelar1a", "axelar1a")
	want := map[api.VoteResult]int{api.VoteAgreed: 2, api.VoteUndecided: 1, api.VoteNotVoted: 3}
	for _, r := range api.VoteResults {
		if counts[r] != want[r] {
			t.Errorf("%s: got %d, want %d", r, counts[r], want[r])
		}
	}
	if len(asked) != 4 {
		t.Errorf("lookups: got %v, want polls 1 to 4", asked)
	}
}
