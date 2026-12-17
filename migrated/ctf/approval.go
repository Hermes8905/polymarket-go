package ctf

import (
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const setApprovalForAllABI = `[{"inputs":[{"name":"operator","type":"address"},{"name":"approved","type":"bool"}],"name":"setApprovalForAll","outputs":[],"stateMutability":"nonpayable","type":"function"}]`

// BuildSetApprovalForAllCalldata encodes ERC-1155
// ConditionalTokens.setApprovalForAll(address operator, bool approved)
// (selector 0xa22cb465).
func BuildSetApprovalForAllCalldata(operator common.Address, approved bool) ([]byte, error) {
	if operator == (common.Address{}) {
		return nil, fmt.Errorf("operator address must not be zero")
	}

	parsedABI, err := abi.JSON(strings.NewReader(setApprovalForAllABI))
	if err != nil {
		return nil, fmt.Errorf("parse setApprovalForAll ABI: %w", err)
	}

	return parsedABI.Pack("setApprovalForAll", operator, approved)
}
