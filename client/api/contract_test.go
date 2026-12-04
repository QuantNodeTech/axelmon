package api

import (
	"math/big"
	"os"
	"testing"
)

const testVerifier = "axelar1g92hckcernmgm60tm527njl6j2cxysm7zg6ulk"

// contract_poll.json is XRPL poll 39508 of 2026-12-04 as the voting verifier
// contract returns it: 25 of 25 voted "succeeded". axelarscan showed the same
// poll as expired with 6 votes.
func TestParseContractPoll(t *testing.T) {
	body, err := os.ReadFile("testdata/contract_poll.json")
	if err != nil {
		t.Fatal(err)
	}
	poll, err := ParseContractPoll(body)
	if err != nil {
		t.Fatal(err)
	}
	if !poll.Finished || poll.Quorum.Int64() != 17 || len(poll.Voted) != 25 || len(poll.Tallies) != 1 {
		t.Fatalf("unexpected poll: finished %v, quorum %v, %d participants, %d tallies",
			poll.Finished, poll.Quorum, len(poll.Voted), len(poll.Tallies))
	}
	if voted, participant := poll.HasVoted(testVerifier); !voted || !participant {
		t.Errorf("verifier: voted %v, participant %v", voted, participant)
	}
	if voted, participant := poll.HasVoted("axelar1nobody"); voted || participant {
		t.Errorf("stranger: voted %v, participant %v", voted, participant)
	}
	if !poll.Unanimous() {
		t.Error("poll with all votes on one option is not unanimous")
	}
}

func TestParseContractPollErrors(t *testing.T) {
	for _, body := range []string{
		`not json`,
		`{"code":2,"message":"poll not found"}`,
		`{"data":{"poll":{"quorum":"x","participation":{}}}}`,
	} {
		if _, err := ParseContractPoll([]byte(body)); err == nil {
			t.Errorf("no error for %s", body)
		}
	}
}

func TestUnanimous(t *testing.T) {
	tally := func(yes, no int64) map[string]*big.Int {
		return map[string]*big.Int{"SucceededOnChain": big.NewInt(yes), "NotFound": big.NewInt(no), "FailedOnChain": big.NewInt(0)}
	}
	cases := []struct {
		name string
		poll ContractPoll
		want bool
	}{
		{"all yes", ContractPoll{Finished: true, Quorum: big.NewInt(17), Tallies: []map[string]*big.Int{tally(25, 0)}}, true},
		{"all no", ContractPoll{Finished: true, Quorum: big.NewInt(17), Tallies: []map[string]*big.Int{tally(0, 20)}}, true},
		{"split", ContractPoll{Finished: true, Quorum: big.NewInt(17), Tallies: []map[string]*big.Int{tally(24, 1)}}, false},
		{"below quorum", ContractPoll{Finished: true, Quorum: big.NewInt(17), Tallies: []map[string]*big.Int{tally(6, 0)}}, false},
		{"one message split", ContractPoll{Finished: true, Quorum: big.NewInt(17), Tallies: []map[string]*big.Int{tally(25, 0), tally(20, 5)}}, false},
		{"open", ContractPoll{Quorum: big.NewInt(17), Tallies: []map[string]*big.Int{tally(25, 0)}}, false},
		{"no tallies", ContractPoll{Finished: true, Quorum: big.NewInt(17)}, false},
	}
	for _, c := range cases {
		if got := c.poll.Unanimous(); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
