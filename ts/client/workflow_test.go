package client

import (
	"context"
	"errors"
	"testing"

	"github.com/Hermes8905/polymarket-go/ts/bindings"
	"github.com/Hermes8905/polymarket-go/ts/types"
)

type stubTxHandle struct {
	waitCalled bool
}

func (h *stubTxHandle) TransactionHash() *types.TxHash         { return nil }
func (h *stubTxHandle) TransactionID() *bindings.TransactionId { return nil }
func (h *stubTxHandle) Wait(context.Context) (TransactionOutcome, error) {
	h.waitCalled = true
	return TransactionOutcome{}, nil
}

type stubSigner struct {
	address       types.EvmAddress
	typedDataSig  types.EvmSignature
	messageSig    types.EvmSignature
	txHandle      TransactionHandle
	sendErr       error
	signTypedErr  error
	sendCalls     int
	typedCalls    int
	messageCalls  int
	lastTxRequest *SignerTransactionRequest
}

func (s *stubSigner) GetAddress(context.Context) (types.EvmAddress, error) {
	return s.address, nil
}

func (s *stubSigner) SignTypedData(context.Context, TypedDataPayload) (types.EvmSignature, error) {
	s.typedCalls++
	if s.signTypedErr != nil {
		return "", s.signTypedErr
	}
	return s.typedDataSig, nil
}

func (s *stubSigner) SignMessage(context.Context, types.HexString) (types.EvmSignature, error) {
	s.messageCalls++
	return s.messageSig, nil
}

func (s *stubSigner) SendTransaction(_ context.Context, req SignerTransactionRequest) (TransactionHandle, error) {
	s.sendCalls++
	r := req
	s.lastTxRequest = &r
	if s.sendErr != nil {
		return nil, s.sendErr
	}
	return s.txHandle, nil
}

func TestWorkflowCompletion(t *testing.T) {
	// Source: packages/client/src/workflow.test.ts:12-49.
	data := types.HexString("0x1234")
	txReq := NewSignerTransactionRequest(137, TransactionCall{
		To:   ProductionProtocolV2Router,
		Data: data,
	})

	kinds := []WorkflowRequestKind{
		WorkflowKindSendConvertTransaction,
		WorkflowKindSendHorizontalSplitTransaction,
		WorkflowKindSendHorizontalMergeTransaction,
	}

	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			handle := &stubTxHandle{}
			signer := &stubSigner{txHandle: handle}

			got, err := CompleteWith(context.Background(), signer, func(ctx context.Context, dispatch WorkflowDispatch) (TransactionHandle, error) {
				res, err := dispatch(ctx, NewTransactionWorkflowRequest(kind, txReq))
				if err != nil {
					return nil, err
				}
				return ExpectTransactionHandle(res.Transaction)
			})
			if err != nil {
				t.Fatalf("CompleteWith error: %v", err)
			}
			if got != handle {
				t.Fatalf("returned handle mismatch")
			}
			if signer.sendCalls != 1 || handle.waitCalled || signer.typedCalls != 0 || signer.messageCalls != 0 {
				t.Fatalf("unexpected call counts: send=%d wait=%v typed=%d msg=%d",
					signer.sendCalls, handle.waitCalled, signer.typedCalls, signer.messageCalls)
			}

			signer.sendErr = NewSigningError("Wallet rejected transaction")
			_, err = CompleteWith(context.Background(), signer, func(ctx context.Context, dispatch WorkflowDispatch) (TransactionHandle, error) {
				res, err := dispatch(ctx, NewTransactionWorkflowRequest(kind, txReq))
				if err != nil {
					return nil, err
				}
				return ExpectTransactionHandle(res.Transaction)
			})
			var signingErr *SigningError
			if !errors.As(err, &signingErr) || !CompleteWithErrorGuard.IsError(err) {
				t.Fatalf("expected SigningError, got %v", err)
			}
		})
	}
}
