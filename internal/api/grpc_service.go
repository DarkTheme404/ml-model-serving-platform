package api

import (
	"context"
	"fmt"
	"net"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/DarkTheme404/ml-model-serving-platform/internal/cache"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/config"
	"github.com/DarkTheme404/ml-model-serving-platform/internal/model"
)

// serviceDesc is the gRPC service descriptor for ModelService.
var serviceDesc = grpc.ServiceDesc{
	ServiceName: "mlplatform.v1.ModelService",
	HandlerType: (*ModelServiceServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Predict",
			Handler:    predictHandler,
		},
		{
			MethodName: "PredictAsync",
			Handler:    predictAsyncHandler,
		},
		{
			MethodName: "GetResult",
			Handler:    getResultHandler,
		},
		{
			MethodName: "GetModelInfo",
			Handler:    getModelInfoHandler,
		},
		{
			MethodName: "HealthCheck",
			Handler:    healthCheckHandler,
		},
	},
	Streams: []grpc.StreamDesc{},
}

// ModelServiceServer is the interface that the gRPC service must implement.
type ModelServiceServer interface {
	Predict(ctx context.Context, req *PredictRequest) (*PredictResponse, error)
	PredictAsync(ctx context.Context, req *PredictRequest) (*PredictTaskResponse, error)
	GetResult(ctx context.Context, req *GetResultRequest) (*PredictResponse, error)
	GetModelInfo(ctx context.Context, req *GetModelInfoRequest) (*ModelInfoResponse, error)
	HealthCheck(ctx context.Context, req *HealthCheckRequest) (*HealthCheckResponse, error)
}

func predictHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(PredictRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(ModelServiceServer).Predict(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/mlplatform.v1.ModelService/Predict",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(ModelServiceServer).Predict(ctx, req.(*PredictRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func predictAsyncHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(PredictRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(ModelServiceServer).PredictAsync(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/mlplatform.v1.ModelService/PredictAsync",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(ModelServiceServer).PredictAsync(ctx, req.(*PredictRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func getResultHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(GetResultRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(ModelServiceServer).GetResult(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/mlplatform.v1.ModelService/GetResult",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(ModelServiceServer).GetResult(ctx, req.(*GetResultRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func getModelInfoHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(GetModelInfoRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(ModelServiceServer).GetModelInfo(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/mlplatform.v1.ModelService/GetModelInfo",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(ModelServiceServer).GetModelInfo(ctx, req.(*GetModelInfoRequest))
	}
	return interceptor(ctx, req, info, handler)
}

func healthCheckHandler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	req := new(HealthCheckRequest)
	if err := dec(req); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(ModelServiceServer).HealthCheck(ctx, req)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: "/mlplatform.v1.ModelService/HealthCheck",
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(ModelServiceServer).HealthCheck(ctx, req.(*HealthCheckRequest))
	}
	return interceptor(ctx, req, info, handler)
}

// RegisterGRPCServer creates and starts a gRPC server with the ModelService registered.
func RegisterGRPCServer(
	ctx context.Context,
	cfg *config.Config,
	loader *model.Loader,
	redisCache *cache.PredictorCache,
	logger *zap.Logger,
) error {
	addr := fmt.Sprintf(":%d", cfg.Server.GRPCPort)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	grpcServer := grpc.NewServer(
		grpc.MaxRecvMsgSize(cfg.Server.MaxRecvMsgSize),
		grpc.MaxSendMsgSize(cfg.Server.MaxSendMsgSize),
	)

	apiServer := NewServer(loader, redisCache, logger)

	// Register ModelService.
	grpcServer.RegisterService(&serviceDesc, apiServer)

	// gRPC health check service.
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)

	// Reflection for grpcurl.
	reflection.Register(grpcServer)

	// Set health status.
	healthServer.SetServingStatus("mlplatform.v1.ModelService", grpc_health_v1.HealthCheckResponse_SERVING)

	go func() {
		<-ctx.Done()
		grpcServer.GracefulStop()
	}()

	logger.Info("gRPC server starting", zap.String("addr", addr))
	if err := grpcServer.Serve(lis); err != nil {
		return fmt.Errorf("gRPC serve: %w", err)
	}
	return nil
}

// Verify Server implements ModelServiceServer at compile time.
var _ ModelServiceServer = (*Server)(nil)
