package vip

import (
	"beanstack/api/agent/metadata"
	"beanstack/internal/metadata/api/agentclient"
	"beanstack/internal/metadata/api/identity"
	"beanstack/internal/shared/logging"
	"encoding/json"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func claimFailure(err error) (int, string) {
	claimStatus, ok := status.FromError(err)
	if !ok {
		return http.StatusInternalServerError, "claiming the vip failed"
	}

	switch claimStatus.Code() {
	case codes.NotFound:
		return http.StatusNotFound, "vip not found"

	case codes.PermissionDenied:
		return http.StatusForbidden, "instance identity verification failed"

	case codes.Aborted:
		return http.StatusConflict, "the vip changed while claiming it, retry"

	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout, "claiming the vip took too long, retry"

	case codes.InvalidArgument:
		return http.StatusBadRequest, "the claim request is malformed"

	default:
		return http.StatusInternalServerError, "claiming the vip failed"
	}
}

type claimResponse struct {
	Address string `json:"address"`
	Taken   bool   `json:"taken"`
}

func HandleClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "claiming a vip requires POST", http.StatusMethodNotAllowed)

		return
	}

	client, err := agentclient.Dial()
	if err != nil {
		logging.Logger.Errorf("failed to create grpc client: %s", err)
		http.Error(w, "claiming the vip failed", http.StatusInternalServerError)

		return
	}
	defer logging.CloseAndLog(r.Context(), client, "agent connection")

	ifi := identity.InterfaceIndex(r.Context())

	claimed, err := client.ClaimVip(r.Context(), &metadata.ClaimVipRequest{
		InterfaceIndex: ifi,
		SerialNumber:   r.PathValue("serial"),
		Identifier:     r.PathValue("identifier"),
	})
	if err != nil {
		logging.Logger.Errorf("failed to claim vip: %s", err)
		claimStatus, message := claimFailure(err)
		http.Error(w, message, claimStatus)

		return
	}

	body, err := json.Marshal(claimResponse{
		Address: claimed.GetAddress(),
		Taken:   claimed.GetTaken(),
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
