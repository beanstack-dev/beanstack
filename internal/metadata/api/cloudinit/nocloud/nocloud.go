package nocloud

import (
	"beanstack/api/agent/metadata"
	"beanstack/internal/metadata/config"
	"beanstack/internal/shared/logging"
	"net/http"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func HandleMetaData(w http.ResponseWriter, r *http.Request) {
	agentMetadataApiConn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Errorf("failed to create grpc client: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	metadataServiceClient := metadata.NewMetadataServiceClient(agentMetadataApiConn)
	instanceMetadata, err := metadataServiceClient.GetMetadata(r.Context(), &metadata.GetMetadataRequest{
		// TODO: identify the instance
	})
	if err != nil {
		logging.Logger.Errorf("failed to get metadata: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetMeta()
	_, err = w.Write([]byte(responseContent))
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func HandleVendorData(w http.ResponseWriter, r *http.Request) {
	agentMetadataApiConn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Errorf("failed to create grpc client: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	metadataServiceClient := metadata.NewMetadataServiceClient(agentMetadataApiConn)
	instanceMetadata, err := metadataServiceClient.GetMetadata(r.Context(), &metadata.GetMetadataRequest{
		// TODO: identify the instance
	})
	if err != nil {
		logging.Logger.Errorf("failed to get metadata: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetVendor()
	_, err = w.Write([]byte(responseContent))
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func HandleUserData(w http.ResponseWriter, r *http.Request) {
	agentMetadataApiConn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Errorf("failed to create grpc client: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	metadataServiceClient := metadata.NewMetadataServiceClient(agentMetadataApiConn)
	instanceMetadata, err := metadataServiceClient.GetMetadata(r.Context(), &metadata.GetMetadataRequest{
		// TODO: identify the instance
	})
	if err != nil {
		logging.Logger.Errorf("failed to get metadata: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetUser()
	_, err = w.Write([]byte(responseContent))
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

func HandleNetworkConfig(w http.ResponseWriter, r *http.Request) {
	agentMetadataApiConn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Errorf("failed to create grpc client: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	metadataServiceClient := metadata.NewMetadataServiceClient(agentMetadataApiConn)
	instanceMetadata, err := metadataServiceClient.GetMetadata(r.Context(), &metadata.GetMetadataRequest{
		// TODO: identify the instance
	})
	if err != nil {
		logging.Logger.Errorf("failed to get metadata: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	responseContent := instanceMetadata.GetCloudInit().GetNetwork()
	_, err = w.Write([]byte(responseContent))
	if err != nil {
		logging.Logger.Errorf("failed to write response: %s", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}
