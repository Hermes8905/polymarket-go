// 翻译自 packages/types/src/refinements.ts
package types

func defaultMessage(fallback string, message ...string) string {
	if len(message) > 0 && message[0] != "" {
		return message[0]
	}
	return fallback
}

// ExpectPresent refines a pointer value to a non-nil value or returns an *InvariantError.
func ExpectPresent[T any](value *T, message ...string) (T, error) {
	var zero T
	if err := Invariant(value != nil, defaultMessage("Expected value to be present", message...)); err != nil {
		return zero, err
	}
	return *value, nil
}

// ExpectNonEmptyArray refines a slice to a NonEmptyArray or returns an *InvariantError when empty.
func ExpectNonEmptyArray[T any](value []T, message ...string) (NonEmptyArray[T], error) {
	if err := Invariant(len(value) > 0, defaultMessage("Expected a non-empty array", message...)); err != nil {
		return nil, err
	}
	return NonEmptyArray[T](value), nil
}

// ExpectHexString refines a string to a HexString or returns an *InvariantError when invalid.
func ExpectHexString(value string, message ...string) (HexString, error) {
	if err := Invariant(IsHexString(value), defaultMessage("Expected a hex string", message...)); err != nil {
		return "", err
	}
	return HexString(value), nil
}

// ExpectPrivateKey refines a string to a PrivateKey or returns an *InvariantError when invalid.
func ExpectPrivateKey(value string, message ...string) (PrivateKey, error) {
	if err := Invariant(IsPrivateKey(value), defaultMessage("Expected a private key", message...)); err != nil {
		return "", err
	}
	return PrivateKey(value), nil
}

// ExpectEvmAddress refines a string to an EvmAddress or returns an *InvariantError when invalid.
func ExpectEvmAddress(value string, message ...string) (EvmAddress, error) {
	if err := Invariant(IsHexString(value) && len(value) == 42, defaultMessage("Expected an EVM address", message...)); err != nil {
		return "", err
	}
	return EvmAddress(value), nil
}

// ExpectEvmSignature refines a string to an EvmSignature or returns an *InvariantError when invalid.
func ExpectEvmSignature(value string, message ...string) (EvmSignature, error) {
	if err := Invariant(IsHexString(value) && len(value) == 132, defaultMessage("Expected an EVM signature", message...)); err != nil {
		return "", err
	}
	return EvmSignature(value), nil
}

// ExpectErc1271Signature refines a string to an Erc1271Signature or returns an *InvariantError when invalid.
func ExpectErc1271Signature(value string, message ...string) (Erc1271Signature, error) {
	if err := Invariant(IsHexString(value), defaultMessage("Expected an ERC-1271 signature payload", message...)); err != nil {
		return "", err
	}
	return Erc1271Signature(value), nil
}

// ExpectSessionSignerSignature refines a string to a SessionSignerSignature or returns an *InvariantError when invalid.
func ExpectSessionSignerSignature(value string, message ...string) (SessionSignerSignature, error) {
	if err := Invariant(IsHexString(value), defaultMessage("Expected a session-signer signature envelope", message...)); err != nil {
		return "", err
	}
	return SessionSignerSignature(value), nil
}

// ExpectTxHash refines a string to a TxHash or returns an *InvariantError when invalid.
func ExpectTxHash(value string, message ...string) (TxHash, error) {
	if err := Invariant(IsHexString(value) && len(value) == 66, defaultMessage("Expected a transaction hash", message...)); err != nil {
		return "", err
	}
	return TxHash(value), nil
}
