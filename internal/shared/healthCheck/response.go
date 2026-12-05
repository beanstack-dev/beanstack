package healthCheck

type CheckResult struct {
	Status Status `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type Response struct {
	Status   Status                 `json:"status"`
	Services map[string]CheckResult `json:"services"`
}
