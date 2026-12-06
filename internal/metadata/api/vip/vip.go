package vip

import (
	"beanstack/api/agent/metadata"
	"beanstack/internal/metadata/api/agentclient"
	"beanstack/internal/metadata/api/identity"
	"beanstack/internal/shared/logging"
	"encoding/json"
	"net/http"

	"connectrpc.com/connect"
)

func claimFailure(err error) (int, string) {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound:
		return http.StatusNotFound, "vip not found"

	case connect.CodePermissionDenied:
		return http.StatusForbidden, "instance identity verification failed"

	case connect.CodeAborted:
		return http.StatusConflict, "the vip changed while claiming it, retry"

	case connect.CodeDeadlineExceeded:
		return http.StatusGatewayTimeout, "claiming the vip took too long, retry"

	case connect.CodeInvalidArgument:
		return http.StatusBadRequest, "the claim request is malformed"

	default:
		return http.StatusInternalServerError, "claiming the vip failed"
	}
}

type claimResponse struct {
	Address string `json:"address"`
	Taken   bool   `json:"taken"`
}

type Handler struct {
	agentSocket string
}

func New(agentSocket string) *Handler {
	return &Handler{agentSocket: agentSocket}
}

func (h *Handler) HandleClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "claiming a vip requires POST", http.StatusMethodNotAllowed)

		return
	}

	client, err := agentclient.Dial(h.agentSocket)
	if err != nil {
		logging.Logger.Errorf("failed to create agent client: %s", err)
		http.Error(w, "claiming the vip failed", http.StatusInternalServerError)

		return
	}
	defer logging.CloseAndLog(r.Context(), client, "agent connection")

	ifi := identity.InterfaceIndex(r.Context())

	claimed, err := client.ClaimVip(r.Context(), connect.NewRequest(&metadata.ClaimVipRequest{
		InterfaceIndex: ifi,
		SerialNumber:   r.PathValue("serial"),
		Identifier:     r.PathValue("identifier"),
	}))
	if err != nil {
		logging.Logger.Errorf("failed to claim vip: %s", err)
		claimStatus, message := claimFailure(err)
		http.Error(w, message, claimStatus)

		return
	}

	body, err := json.Marshal(claimResponse{
		Address: claimed.Msg.GetAddress(),
		Taken:   claimed.Msg.GetTaken(),
	})
	if err != nil {
		logging.Logger.Errorf("failed to marshal response: %s", err)
		http.Error(w, "claiming the vip failed", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_, err = w.Write(body)
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
	}
}
