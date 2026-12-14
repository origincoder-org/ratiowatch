package follows

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/zeromicro/go-zero/core/logx"
)

type ListFollowProbesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 分页查询单站历史探测日志
func NewListFollowProbesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListFollowProbesLogic {
	return &ListFollowProbesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListFollowProbesLogic) ListFollowProbes(req *types.ListFollowProbesReq) (resp *types.ListFollowProbesResp, err error) {
	return nil, bizerr.NotImplemented // Not implemented yet (尚未实现)
}
