package data

import (
	"fmt"
	"math/big"
	"testing"
)

func TestParseFetchApprovalsResponse(t *testing.T) {
	addr := "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	token := "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	spender := "0xcccccccccccccccccccccccccccccccccccccccc"
	maxUint := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))

	t.Run("preserves approved flag separately from max and parses exact uint256", func(t *testing.T) {
		raw := fmt.Sprintf(`{
			"data": {
				"address": %q,
				"chain_id": 137,
				"checked_at": "2026-09-25T12:00:00Z",
				"contracts": [
					{"token": %q, "spender": %q, "standard": "ERC20", "amount": "max", "approved": false},
					{"token": %q, "spender": %q, "standard": "ERC20", "amount": %q, "approved": true},
					{"token": %q, "spender": %q, "standard": "ERC1155", "approved": true}
				]
			}
		}`, addr, token, spender, token, spender, maxUint.String(), token, spender)

		snap, err := ParseFetchApprovalsResponse([]byte(raw))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(snap.Address) != addr || snap.ChainID != 137 || len(snap.Contracts) != 3 {
			t.Fatalf("unexpected snapshot: %+v", snap)
		}

		c0 := snap.Contracts[0]
		if c0.Standard == nil || *c0.Standard != ApprovalStandardErc20 || c0.Amount == nil || !c0.Amount.IsMax || c0.Approved == nil || *c0.Approved {
			t.Fatalf("unexpected row 0: %+v", c0)
		}
		c1 := snap.Contracts[1]
		if c1.Standard == nil || *c1.Standard != ApprovalStandardErc20 || c1.Amount == nil || c1.Amount.IsMax || c1.Amount.Value.Cmp(maxUint) != 0 || c1.Approved == nil || !*c1.Approved {
			t.Fatalf("unexpected row 1: %+v", c1)
		}
		c2 := snap.Contracts[2]
		if c2.Standard == nil || *c2.Standard != ApprovalStandardErc1155 || c2.Approved == nil || !*c2.Approved {
			t.Fatalf("unexpected row 2: %+v", c2)
		}
	})

	t.Run("degrades unknown or malformed rows without failing snapshot", func(t *testing.T) {
		overflow := new(big.Int).Add(maxUint, big.NewInt(1)).String()
		badAmounts := []string{
			`null`, `""`, `"-1"`, `"01"`, `"1.0"`, `"1e3"`, `"0x1"`, `" 1"`, `1`, fmt.Sprintf("%q", overflow),
		}
		for _, amt := range badAmounts {
			raw := fmt.Sprintf(`{
				"data": {
					"address": %q,
					"chain_id": 137,
					"contracts": [
						{"token": %q, "spender": %q, "standard": "ERC20", "amount": %s, "approved": false},
						{"token": %q, "spender": %q, "standard": "ERC721", "approved": "yes"},
						{"token": %q, "spender": %q, "standard": "ERC1155", "approved": "false"}
					]
				}
			}`, addr, token, spender, amt, token, spender, token, spender)

			snap, err := ParseFetchApprovalsResponse([]byte(raw))
			if err != nil {
				t.Fatalf("amount=%s: unexpected error: %v", amt, err)
			}
			for i, row := range snap.Contracts {
				if row.Standard != nil || row.Token != token || row.Spender != spender {
					t.Fatalf("amount=%s row[%d]: expected degraded unknown row, got %+v", amt, i, row)
				}
			}
		}
	})
}
