package relayer

// TxType matches Polymarket Relayer's transaction type.
type TxType string

const (
	TxTypeSafe TxType = "SAFE"
)

// Transaction is a raw contract call for the Polymarket Relayer API.
type Transaction struct {
	To    string `json:"to"`
	Data  string `json:"data"`
	Value string `json:"value"`
}

// Relayer states.
const (
	StateConfirmed = "STATE_CONFIRMED"
	StateFailed    = "STATE_FAILED"
	StateInvalid   = "STATE_INVALID"
)

// SubmitRequest is the POST /submit JSON body.
type SubmitRequest struct {
	From            string                `json:"from"`
	To              string                `json:"to"`
	ProxyWallet     string                `json:"proxyWallet"`
	Data            string                `json:"data"`
	Nonce           string                `json:"nonce"`
	Signature       string                `json:"signature"`
	SignatureParams SubmitSignatureParams `json:"signatureParams"`
	Type            string                `json:"type"`
}

type SubmitSignatureParams struct {
	GasPrice       string `json:"gasPrice"`
	Operation      string `json:"operation,omitempty"`
	SafeTxnGas     string `json:"safeTxnGas,omitempty"`
	BaseGas        string `json:"baseGas,omitempty"`
	GasToken       string `json:"gasToken,omitempty"`
	RefundReceiver string `json:"refundReceiver,omitempty"`
}

// SubmitResponse from POST /submit.
type SubmitResponse struct {
	TransactionID string `json:"transactionID"`
	State         string `json:"state"`
}

// TransactionStatus from GET /transaction.
type TransactionStatus struct {
	TransactionHash string `json:"transactionHash"`
	State           string `json:"state"`
}

// ExecutionResult from Execute/ExecuteAndWait.
type ExecutionResult struct {
	TransactionID   string
	TransactionHash string
	State           string
}
