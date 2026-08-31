package vip

import (
	"beanstack/api/agent/metadata"
	"beanstack/internal/metadata/config"
	"beanstack/internal/shared/logging"
	"encoding/json"
	"net/http"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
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

	agentMetadataApiConn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Errorf("failed to create grpc client: %s", err)
		http.Error(w, "claiming the vip failed", http.StatusInternalServerError)
		return
	}
	//goland:noinspection GoUnhandledErrorResult
	defer agentMetadataApiConn.Close()

	ifi := r.Context().Value("ifi").(uint32)

	metadataServiceClient := metadata.NewMetadataServiceClient(agentMetadataApiConn)
	claimed, err := metadataServiceClient.ClaimVip(r.Context(), &metadata.ClaimVipRequest{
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
