package api

import (
	"beanstack/api/osmanager"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"github.com/The127/ioc"
	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, dp *ioc.DependencyProvider, bootstrapDone chan struct{}) error {
	//tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			interceptors.UnaryValidationInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			interceptors.StreamValidationInterceptor(),
			grpcprometheus.StreamServerInterceptor,
		),
		//grpc.Creds(credentials.NewTLS(tlsConfigProvider.ServerConfig())),
	)
	reflection.Register(grpcServer)
	grpcprometheus.Register(grpcServer)
	grpcprometheus.EnableHandlingTimeHistogram()

	//if bootstrapDone != nil {
	//	osmanager.RegisterBootstrapServiceServer(grpcServer, NewBootstrapServiceServer(config.C.NodeConfigPath, bootstrapDone))
	//} else {
	osmanager.RegisterOsServiceServer(grpcServer, NewOsServiceServer())
	osmanager.RegisterDebugServiceServer(grpcServer, NewDebugServiceServer())
	osmanager.RegisterMachineServiceServer(grpcServer, NewMachineServiceServer())
	osmanager.RegisterComponentServiceServer(grpcServer, NewComponentServiceServer())
	//}

	network.GrpcServe(ctx, grpcServer, "os-manager", listener)

	return nil
}
