package nocloud

import (
	"beanstack/api/agent/metadata"
	"beanstack/internal/metadata/api/agentclient"
	"beanstack/internal/metadata/api/identity"
	"beanstack/internal/shared/logging"
	"net/http"

	"connectrpc.com/connect"
)

type Handler struct {
	agentSocket string
}

func New(agentSocket string) *Handler {
	return &Handler{agentSocket: agentSocket}
}

func (h *Handler) fetchMetadata(r *http.Request) (*metadata.GetMetadataResponse, error) {
	client, err := agentclient.Dial(h.agentSocket)
	if err != nil {
		logging.Logger.Errorf("failed to create agent client: %s", err)
		return nil, err
	}
	defer logging.CloseAndLog(r.Context(), client, "agent connection")

	ifi := identity.InterfaceIndex(r.Context())

	instanceMetadata, err := client.GetMetadata(r.Context(), connect.NewRequest(&metadata.GetMetadataRequest{
		InterfaceIndex: ifi,
		SerialNumber:   r.PathValue("serial"),
	}))
	if err != nil {
		logging.Logger.Errorf("failed to get metadata: %s", err)
		return nil, err
	}

	return instanceMetadata.Msg, nil
}

func (h *Handler) HandleMetaData(w http.ResponseWriter, r *http.Request) {
	instanceMetadata, err := h.fetchMetadata(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetMeta()

	_, err = w.Write([]byte(responseContent)) //nolint:gosec // Served as text/plain to a guest, never rendered as html.
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}
}

func (h *Handler) HandleVendorData(w http.ResponseWriter, r *http.Request) {
	instanceMetadata, err := h.fetchMetadata(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetVendor()

	_, err = w.Write([]byte(responseContent)) //nolint:gosec // Served as text/plain to a guest, never rendered as html.
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}
}

func (h *Handler) HandleUserData(w http.ResponseWriter, r *http.Request) {
	instanceMetadata, err := h.fetchMetadata(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetUser()

	_, err = w.Write([]byte(responseContent)) //nolint:gosec // Served as text/plain to a guest, never rendered as html.
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}
}

func (h *Handler) HandleNetworkConfig(w http.ResponseWriter, r *http.Request) {
	instanceMetadata, err := h.fetchMetadata(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetNetwork()

	_, err = w.Write([]byte(responseContent)) //nolint:gosec // Served as text/plain to a guest, never rendered as html.
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}
}
