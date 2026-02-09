package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"
	"os"
	"runtime"
	"syscall"

	"github.com/The127/ioc"
	"golang.org/x/sys/unix"
)

type NodeServiceServer struct {
	proto.UnimplementedNodeServiceServer
}

func NewNodeServiceServer() *NodeServiceServer {
	return &NodeServiceServer{}
}

func (s *NodeServiceServer) JoinCluster(ctx context.Context, req *proto.JoinClusterRequest) (*proto.JoinClusterResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	cfg, err := dbContext.Config().FirstOrNil(ctx, repositories.NewConfigFilter())
	if err != nil {
		return nil, fmt.Errorf("checking if cluster exists: %w", err)
	}

	if cfg == nil {
		cfg = repositories.NewConfig(
			req.GetControlPlaneAddress(),
			req.GetNodeConfig().GetVxlanPort(),
			req.GetNodeConfig().GetVxlanSourceAddress(),
		)
		dbContext.Config().Insert(cfg)
	} else {
		cfg.SetControlplaneAddress(req.GetControlPlaneAddress())
		cfg.SetVxlanPort(req.GetNodeConfig().GetVxlanPort())
		cfg.SetVxlanSourceAddress(req.GetNodeConfig().GetVxlanSourceAddress())
		dbContext.Config().Update(cfg)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	machineId, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return nil, fmt.Errorf("reading machine id: %w", err)
	}

	mi := &syscall.Sysinfo_t{}
	err = syscall.Sysinfo(mi)
	if err != nil {
		return nil, fmt.Errorf("getting ram: %w", err)
	}
	ramBytes := mi.Totalram * uint64(mi.Unit)

	var st syscall.Statfs_t
	err = syscall.Statfs("/", &st)
	if err != nil {
		return nil, fmt.Errorf("getting disk: %w", err)
	}

	diskBytes := st.Blocks * uint64(st.Bsize)

	var utsname unix.Utsname
	err = unix.Uname(&utsname)
	if err != nil {
		return nil, fmt.Errorf("getting arch: %w", err)
	}

	arch := unix.ByteSliceToString(utsname.Machine[:])

	return &proto.JoinClusterResponse{
		MachineId: string(machineId),
		Arch:      arch,
		MachineSpec: &types.MachineSpec{
			CpuCores:  uint32(runtime.NumCPU()),
			RamBytes:  ramBytes,
			DiskBytes: diskBytes,
		},
	}, nil
}

func (s *NodeServiceServer) ExecSql(ctx context.Context, req *types.SqlQuery) (*types.SqlResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	rows, err := dbFactory.GetDatabase().QueryRaw(ctx, req.Query)
	if err != nil {
		return makeErrorResponse(err), nil
	}
	defer rows.Close()

	response := &types.SqlResponseSuccess{}

	columns, err := rows.Columns()
	if err != nil {
		return makeErrorResponse(err), nil
	}

	response.Columns = columns

	for rows.Next() {
		values := make([]interface{}, len(columns))
		scanArgs := make([]interface{}, len(values))
		for i := range values {
			scanArgs[i] = &values[i]
		}

		err = rows.Scan(scanArgs...)
		if err != nil {
			return makeErrorResponse(err), nil
		}

		stringValues := make([]string, len(values))
		for i, v := range values {
			stringValues[i] = stringify(v)
		}

		response.Rows = append(response.Rows, &types.SqlRow{
			Row: stringValues,
		})
	}

	return &types.SqlResponse{
		Response: &types.SqlResponse_Success{
			Success: response,
		},
	}, nil
}

func stringify(v interface{}) string {
	if v == nil {
		return "NULL"
	}

	switch t := v.(type) {
	case []byte:
		return string(t)
	default:
		return fmt.Sprint(t)
	}
}

func makeErrorResponse(err error) *types.SqlResponse {
	return &types.SqlResponse{
		Response: &types.SqlResponse_Error{
			Error: &types.SqlResponseError{
				Message: err.Error(),
			},
		},
	}
}
