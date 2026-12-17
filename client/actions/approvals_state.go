// 翻译自 packages/client/src/actions/approvals-state.ts
package actions

import (
	"strings"

	"github.com/Hermes8905/polymarket-go/bindings/data"
	"github.com/Hermes8905/polymarket-go/client"
	"github.com/Hermes8905/polymarket-go/types"
)

// ResolveIndexedTradingApprovals resolves SDK-owned trading approval requirements against
// an indexed approval snapshot. Only rows matching a required (token, spender) pair are
// evaluated; unrelated rows in the snapshot are ignored.
func ResolveIndexedTradingApprovals(
	snapshot data.ApprovalsSnapshot,
	wallet types.EvmAddress,
	chainID int64,
	required TradingApprovalRequirements,
) (TradingApprovalRequirements, error) {
	if !strings.EqualFold(string(snapshot.Address), string(wallet)) || snapshot.ChainID != chainID {
		return TradingApprovalRequirements{}, client.NewUnexpectedResponseError(
			"Approval snapshot does not match the requested wallet and chain",
		)
	}

	findApproval := func(token, spender types.EvmAddress) (data.ApprovalContract, error) {
		var matches []data.ApprovalContract
		for _, row := range snapshot.Contracts {
			if strings.EqualFold(row.Token, string(token)) && strings.EqualFold(row.Spender, string(spender)) {
				matches = append(matches, row)
			}
		}
		if len(matches) != 1 {
			return data.ApprovalContract{}, client.NewUnexpectedResponseError(
				"Expected exactly one approval row for each required token and spender",
			)
		}
		return matches[0], nil
	}

	missingErc20 := make([]Erc20TradingApproval, 0)
	for _, approval := range required.Erc20 {
		row, err := findApproval(approval.TokenAddress, approval.SpenderAddress)
		if err != nil {
			return TradingApprovalRequirements{}, err
		}
		if row.Standard == nil || *row.Standard != data.ApprovalStandardErc20 || row.Approved == nil || row.Amount == nil {
			return TradingApprovalRequirements{}, client.NewUnexpectedResponseError("Expected an ERC-20 approval row")
		}
		// Persistent rows report "max" even when unapproved. Exact rows may report
		// a positive finite allowance as approved, below our requirement.
		if !*row.Approved || (!row.Amount.IsMax && row.Amount.Value.Cmp(approval.Amount) < 0) {
			missingErc20 = append(missingErc20, approval)
		}
	}

	missingErc1155 := make([]Erc1155TradingApproval, 0)
	for _, approval := range required.Erc1155 {
		row, err := findApproval(approval.TokenAddress, approval.OperatorAddress)
		if err != nil {
			return TradingApprovalRequirements{}, err
		}
		if row.Standard == nil || *row.Standard != data.ApprovalStandardErc1155 || row.Approved == nil {
			return TradingApprovalRequirements{}, client.NewUnexpectedResponseError("Expected an ERC-1155 approval row")
		}
		if !*row.Approved {
			missingErc1155 = append(missingErc1155, approval)
		}
	}

	return TradingApprovalRequirements{
		Erc20:   missingErc20,
		Erc1155: missingErc1155,
	}, nil
}
