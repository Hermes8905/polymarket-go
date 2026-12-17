// 翻译自 packages/bindings/src/data/tokens.ts
//
// 裁剪说明：
//   - 保留 TokenModule 枚举及其校验/反序列化（被 bindings/data/portfolio.go PositionMetadata 依赖）
//   - 移除 TokenReference / TokenReferenceSchema / FetchTokenReferencesResponseSchema（未翻译 actions/tokens.ts，全仓零调用）
package data

import (
	"encoding/json"
	"fmt"
)

// TokenModule identifies the contract family that issued an outcome asset.
type TokenModule string

const (
	TokenModuleV1Ctf       TokenModule = "v1_ctf"
	TokenModuleBinary      TokenModule = "binary"
	TokenModuleNegRisk     TokenModule = "neg_risk"
	TokenModuleCombo       TokenModule = "combo"
	TokenModuleDirectional TokenModule = "directional"
)

// ParseTokenModule validates a TokenModule wire value.
func ParseTokenModule(value string) (TokenModule, error) {
	switch TokenModule(value) {
	case TokenModuleV1Ctf,
		TokenModuleBinary,
		TokenModuleNegRisk,
		TokenModuleCombo,
		TokenModuleDirectional:
		return TokenModule(value), nil
	default:
		return "", fmt.Errorf("invalid TokenModule: %q", value)
	}
}

// Validate checks that m is a known TokenModule.
func (m TokenModule) Validate() error {
	_, err := ParseTokenModule(string(m))
	return err
}

// UnmarshalJSON decodes and validates TokenModule.
func (m *TokenModule) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseTokenModule(raw)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}
