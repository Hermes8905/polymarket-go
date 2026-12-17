// 翻译自 packages/client/src/rpc.ts
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/Hermes8905/polymarket-go/types"
)

// EthCallRequest specifies a read-only eth_call target and ABI-encoded calldata.
type EthCallRequest struct {
	To   types.EvmAddress `json:"to"`
	Data types.HexString  `json:"data"`
}

// EthEstimateGasRequest specifies parameters for eth_estimateGas.
type EthEstimateGasRequest struct {
	Data     *types.HexString
	From     *types.EvmAddress
	GasPrice *big.Int
	To       types.EvmAddress
	Value    *big.Int
}

// JsonRpcError represents a JSON-RPC 2.0 error object returned inside a response payload.
type JsonRpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Error implements the error interface so *JsonRpcError can serve as RequestRejectedError.Cause.
func (e *JsonRpcError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

type jsonRpcWireResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JsonRpcError   `json:"error,omitempty"`
	hasRes  bool
	hasErr  bool
	idVal   *int
}

func parseJsonRpcWireResponse(rawBytes []byte) (jsonRpcWireResponse, error) {
	trimmed := bytes.TrimSpace(rawBytes)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return jsonRpcWireResponse{}, errors.New("not a JSON object")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return jsonRpcWireResponse{}, err
	}

	verRaw, ok := fields["jsonrpc"]
	if !ok {
		return jsonRpcWireResponse{}, errors.New("missing jsonrpc")
	}
	var ver string
	if err := json.Unmarshal(verRaw, &ver); err != nil || ver != "2.0" {
		return jsonRpcWireResponse{}, errors.New("invalid jsonrpc version")
	}

	var out jsonRpcWireResponse
	out.JSONRPC = ver
	if idRaw, ok := fields["id"]; ok {
		out.ID = idRaw
		idTrimmed := bytes.TrimSpace(idRaw)
		if len(idTrimmed) > 0 && !bytes.Equal(idTrimmed, []byte("null")) {
			var n int
			if err := json.Unmarshal(idTrimmed, &n); err == nil {
				out.idVal = &n
			}
		}
	}

	if errRaw, ok := fields["error"]; ok {
		var errFields map[string]json.RawMessage
		if err := json.Unmarshal(errRaw, &errFields); err != nil || errFields == nil {
			return jsonRpcWireResponse{}, errors.New("invalid error object")
		}
		codeRaw, hasCode := errFields["code"]
		msgRaw, hasMsg := errFields["message"]
		if !hasCode || !hasMsg {
			return jsonRpcWireResponse{}, errors.New("invalid error object")
		}
		var codeFloat float64
		if err := json.Unmarshal(codeRaw, &codeFloat); err != nil {
			return jsonRpcWireResponse{}, errors.New("invalid error code")
		}
		var msg string
		if err := json.Unmarshal(msgRaw, &msg); err != nil {
			return jsonRpcWireResponse{}, errors.New("invalid error message")
		}
		rpcErr := &JsonRpcError{
			Code:    int(codeFloat),
			Message: msg,
		}
		if dataRaw, hasData := errFields["data"]; hasData {
			var decoded any
			if err := json.Unmarshal(dataRaw, &decoded); err == nil {
				rpcErr.Data = decoded
			}
		}
		out.Error = rpcErr
		out.hasErr = true
		return out, nil
	}

	if resRaw, ok := fields["result"]; ok {
		out.Result = resRaw
		out.hasRes = true
		return out, nil
	}

	return jsonRpcWireResponse{}, errors.New("missing result or error")
}

// JsonRpcClientConfig configures NewJsonRpcClient.
type JsonRpcClientConfig struct {
	Fetch Fetch
	URL   string
}

// JsonRpcClient executes eth_call, batched eth_call (with automatic 5xx split recovery),
// and eth_estimateGas requests against a JSON-RPC 2.0 EVM endpoint.
type JsonRpcClient struct {
	fetch Fetch
	url   string
}

// NewJsonRpcClient constructs a JsonRpcClient from config.
func NewJsonRpcClient(config JsonRpcClientConfig) *JsonRpcClient {
	return &JsonRpcClient{
		fetch: config.Fetch,
		url:   config.URL,
	}
}

// URL returns the configured JSON-RPC endpoint URL.
func (c *JsonRpcClient) URL() string {
	return c.url
}

var rpcHexStringRegex = regexp.MustCompile(`^0x[a-fA-F0-9]*$`)

// EthCall performs a single JSON-RPC eth_call at the "latest" block tag.
func (c *JsonRpcClient) EthCall(
	ctx context.Context,
	request EthCallRequest,
	options ...RequestOptions,
) (types.HexString, error) {
	opts := mergeRpcRequestOptions(ctx, options)
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_call",
		"params": []any{
			map[string]any{
				"to":   request.To,
				"data": request.Data,
			},
			"latest",
		},
	}

	resp, err := c.post(payload, opts)
	if err != nil {
		return "", err
	}
	if resp.hasErr {
		return "", NewRequestRejectedError(
			fmt.Sprintf("JSON-RPC eth_call failed: %s", resp.Error.Message),
			RequestRejectedErrorOptions{
				Cause:  resp.Error,
				Status: http.StatusOK,
			},
		)
	}
	return expectRpcHexResult(resp.Result, "eth_call")
}

// EthCallBatch executes multiple eth_call requests in a JSON-RPC batch,
// recursively splitting batches in half when the endpoint returns HTTP >= 500.
func (c *JsonRpcClient) EthCallBatch(
	ctx context.Context,
	requests []EthCallRequest,
	options ...RequestOptions,
) ([]types.HexString, error) {
	if len(requests) == 0 {
		return []types.HexString{}, nil
	}
	opts := mergeRpcRequestOptions(ctx, options)
	return c.ethCallBatchWithSplit(requests, opts)
}

// EthEstimateGas executes eth_estimateGas and decodes the hex quantity into *big.Int.
func (c *JsonRpcClient) EthEstimateGas(
	ctx context.Context,
	request EthEstimateGasRequest,
	options ...RequestOptions,
) (*big.Int, error) {
	opts := mergeRpcRequestOptions(ctx, options)
	call := map[string]string{
		"to": string(request.To),
	}
	if request.Data != nil {
		call["data"] = string(*request.Data)
	}
	if request.From != nil {
		call["from"] = string(*request.From)
	}
	if request.GasPrice != nil {
		call["gasPrice"] = toRpcQuantity(request.GasPrice)
	}
	if request.Value != nil {
		call["value"] = toRpcQuantity(request.Value)
	}

	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_estimateGas",
		"params":  []any{call},
	}

	resp, err := c.post(payload, opts)
	if err != nil {
		return nil, err
	}
	if resp.hasErr {
		return nil, NewRequestRejectedError(
			fmt.Sprintf("JSON-RPC eth_estimateGas failed: %s", resp.Error.Message),
			RequestRejectedErrorOptions{
				Cause:  resp.Error,
				Status: http.StatusOK,
			},
		)
	}

	hexVal, err := expectRpcHexResult(resp.Result, "eth_estimateGas")
	if err != nil {
		return nil, err
	}
	parsed, err := parseJSBigInt(string(hexVal))
	if err != nil {
		return nil, NewUnexpectedResponseError("Expected JSON-RPC eth_estimateGas result to be a hex string", err)
	}
	return parsed, nil
}

func (c *JsonRpcClient) ethCallBatchWithSplit(
	requests []EthCallRequest,
	opts RequestOptions,
) ([]types.HexString, error) {
	if len(requests) == 1 {
		res, err := c.EthCall(opts.Context, requests[0], opts)
		if err != nil {
			return nil, err
		}
		return []types.HexString{res}, nil
	}

	results, err := c.postEthCallBatch(requests, opts)
	if err == nil {
		return results, nil
	}

	var rejected *RequestRejectedError
	if !errors.As(err, &rejected) || rejected.Status < http.StatusInternalServerError {
		return nil, err
	}

	midpoint := (len(requests) + 1) / 2
	var (
		left     []types.HexString
		right    []types.HexString
		leftErr  error
		rightErr error
		wg       sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		left, leftErr = c.ethCallBatchWithSplit(requests[:midpoint], opts)
	}()
	go func() {
		defer wg.Done()
		right, rightErr = c.ethCallBatchWithSplit(requests[midpoint:], opts)
	}()
	wg.Wait()

	if leftErr != nil {
		return nil, leftErr
	}
	if rightErr != nil {
		return nil, rightErr
	}
	out := make([]types.HexString, 0, len(left)+len(right))
	out = append(out, left...)
	out = append(out, right...)
	return out, nil
}

func (c *JsonRpcClient) postEthCallBatch(
	requests []EthCallRequest,
	opts RequestOptions,
) ([]types.HexString, error) {
	batchPayload := make([]map[string]any, len(requests))
	for i, req := range requests {
		batchPayload[i] = map[string]any{
			"jsonrpc": "2.0",
			"id":      i + 1,
			"method":  "eth_call",
			"params": []any{
				map[string]any{
					"to":   req.To,
					"data": req.Data,
				},
				"latest",
			},
		}
	}

	responses, err := c.postBatch(batchPayload, opts)
	if err != nil {
		return nil, err
	}

	responsesByID := make(map[int]jsonRpcWireResponse, len(responses))
	for _, resp := range responses {
		if resp.hasErr && resp.idVal == nil {
			return nil, NewRequestRejectedError(
				fmt.Sprintf("JSON-RPC eth_call failed: %s", resp.Error.Message),
				RequestRejectedErrorOptions{
					Cause:  resp.Error,
					Status: http.StatusOK,
				},
			)
		}
		if resp.idVal != nil {
			responsesByID[*resp.idVal] = resp
		}
	}

	out := make([]types.HexString, len(requests))
	for i := range requests {
		id := i + 1
		resp, ok := responsesByID[id]
		if !ok {
			return nil, NewUnexpectedResponseError("Expected JSON-RPC batch response for every request")
		}
		if resp.hasErr {
			return nil, NewRequestRejectedError(
				fmt.Sprintf("JSON-RPC eth_call failed: %s", resp.Error.Message),
				RequestRejectedErrorOptions{
					Cause:  resp.Error,
					Status: http.StatusOK,
				},
			)
		}
		hexVal, err := expectRpcHexResult(resp.Result, "eth_call")
		if err != nil {
			return nil, err
		}
		out[i] = hexVal
	}
	return out, nil
}

func (c *JsonRpcClient) post(payload any, opts RequestOptions) (jsonRpcWireResponse, error) {
	bodyBytes, err := c.doPost(payload, opts)
	if err != nil {
		return jsonRpcWireResponse{}, err
	}
	var generic any
	if err := json.Unmarshal(bodyBytes, &generic); err != nil {
		return jsonRpcWireResponse{}, NewUnexpectedResponseError("Expected JSON-RPC response body to be JSON", err)
	}
	parsed, err := parseJsonRpcWireResponse(bodyBytes)
	if err != nil {
		return jsonRpcWireResponse{}, NewUnexpectedResponseError("Unexpected JSON-RPC response shape", err)
	}
	return parsed, nil
}

func (c *JsonRpcClient) postBatch(payload any, opts RequestOptions) ([]jsonRpcWireResponse, error) {
	bodyBytes, err := c.doPost(payload, opts)
	if err != nil {
		return nil, err
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal(bodyBytes, &rawItems); err != nil {
		// Distinguish invalid JSON from valid non-array JSON (e.g. object/primitive).
		var anyJSON any
		if jsonErr := json.Unmarshal(bodyBytes, &anyJSON); jsonErr != nil {
			return nil, NewUnexpectedResponseError("Expected JSON-RPC response body to be JSON", jsonErr)
		}
		return nil, NewUnexpectedResponseError("Unexpected JSON-RPC response shape")
	}
	if rawItems == nil {
		return nil, NewUnexpectedResponseError("Unexpected JSON-RPC response shape")
	}
	out := make([]jsonRpcWireResponse, len(rawItems))
	for i, item := range rawItems {
		parsed, err := parseJsonRpcWireResponse(item)
		if err != nil {
			return nil, NewUnexpectedResponseError("Unexpected JSON-RPC response shape", err)
		}
		out[i] = parsed
	}
	return out, nil
}

func (c *JsonRpcClient) doPost(payload any, opts RequestOptions) ([]byte, error) {
	parentCtx := opts.Context
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	if err := AssertNotAborted(parentCtx); err != nil {
		return nil, err
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return nil, TransportErrorFromError(err)
	}

	reqCtx := parentCtx
	var cancel context.CancelFunc
	if !opts.DisableTimeout {
		timeout := DefaultRequestTimeout
		if opts.Timeout != nil {
			timeout = *opts.Timeout
		}
		if timeout > 0 {
			reqCtx, cancel = context.WithTimeout(parentCtx, timeout)
			defer cancel()
		}
	}

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, TransportErrorFromError(err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	fetchFn := c.fetch
	if fetchFn == nil {
		httpClient := &http.Client{}
		fetchFn = httpClient.Do
	}

	resp, err := WithAbort(parentCtx, func() (*http.Response, error) {
		return fetchFn(httpReq)
	})
	if err != nil {
		var aborted *RequestAbortedError
		if errors.As(err, &aborted) {
			return nil, aborted
		}
		if parentCtx.Err() != nil {
			return nil, NewRequestAbortedError("Request aborted", context.Cause(parentCtx))
		}
		return nil, TransportErrorFromError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, NewRequestRejectedError(
			fmt.Sprintf("JSON-RPC request to %s failed with status %d", c.url, resp.StatusCode),
			RequestRejectedErrorOptions{Status: resp.StatusCode},
		)
	}

	bodyBytes, err := WithAbort(parentCtx, func() ([]byte, error) {
		return io.ReadAll(resp.Body)
	})
	if err != nil {
		var aborted *RequestAbortedError
		if errors.As(err, &aborted) {
			return nil, aborted
		}
		if parentCtx.Err() != nil {
			return nil, NewRequestAbortedError("Request aborted", context.Cause(parentCtx))
		}
		return nil, NewUnexpectedResponseError("Expected JSON-RPC response body to be JSON", err)
	}
	return bodyBytes, nil
}

// IsJsonRpcContractRevert reports whether err is a JSON-RPC contract execution revert error
// (matching isJsonRpcContractRevert in packages/client/src/rpc.ts:332-357).
func IsJsonRpcContractRevert(err error) bool {
	if err == nil {
		return false
	}
	var rejected *RequestRejectedError
	if !errors.As(err, &rejected) {
		return false
	}
	var rpcErr *JsonRpcError
	if !errors.As(rejected.Cause, &rpcErr) || rpcErr == nil {
		return false
	}

	switch rpcErr.Code {
	case 3, -32000, -32003, -32015, -32603:
	default:
		return false
	}

	msg := strings.ToLower(rpcErr.Message + " " + stringifyJsonRpcErrorData(rpcErr.Data))
	return strings.Contains(msg, "execution reverted") ||
		strings.Contains(msg, "revert") ||
		strings.Contains(msg, "invalid opcode")
}

func expectRpcHexResult(raw json.RawMessage, method string) (types.HexString, error) {
	if len(raw) == 0 {
		return "", NewUnexpectedResponseError(fmt.Sprintf("Expected JSON-RPC %s result to be a hex string", method))
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", NewUnexpectedResponseError(fmt.Sprintf("Expected JSON-RPC %s result to be a hex string", method), err)
	}
	if !rpcHexStringRegex.MatchString(s) {
		return "", NewUnexpectedResponseError(fmt.Sprintf("Expected JSON-RPC %s result to be a hex string", method))
	}
	return types.HexString(s), nil
}

func toRpcQuantity(value *big.Int) string {
	if value == nil {
		return "0x0"
	}
	return "0x" + value.Text(16)
}

func stringifyJsonRpcErrorData(data any) string {
	if data == nil {
		return ""
	}
	if s, ok := data.(string); ok {
		return s
	}
	b, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	return string(b)
}

func mergeRpcRequestOptions(ctx context.Context, options []RequestOptions) RequestOptions {
	var opts RequestOptions
	if len(options) > 0 {
		opts = options[0]
	}
	if opts.Context == nil {
		opts.Context = ctx
	}
	return opts
}
