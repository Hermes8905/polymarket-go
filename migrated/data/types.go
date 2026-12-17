package data

// Position represents a wallet's holding in a single Polymarket outcome token,
// mapped from the Data API v2 GET /v2/positions response.
type Position struct {
	TokenID      string
	ConditionID  string
	Size         string
	AvgPrice     string
	CurrentValue string
	CashPnl      string
	CurPrice     string
	Redeemable   bool
	Title        string
	Outcome      string
	OutcomeIndex int32
	EndDate      string
	NegativeRisk bool
}

// PositionsRequest specifies query filters for GET /v2/positions.
type PositionsRequest struct {
	User          string
	SizeThreshold *string
}
