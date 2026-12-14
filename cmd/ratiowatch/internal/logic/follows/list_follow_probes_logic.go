package follows

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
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
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "list follow probes: missing actor")
	}
	out, err := l.svcCtx.Monitor.ListFollowProbes(l.ctx, actor.UserID, req.Id, monitor.ListFollowProbesQuery{
		Success:  req.Success,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "list follow probes site=%s user=%s", req.Id, actor.UserID)
	}
	return &types.ListFollowProbesResp{
		SiteId:     out.SiteID,
		SiteHost:   out.SiteHost,
		SiteRemark: out.SiteRemark,
		Items:      dto.ProbeLogs(out.Items),
		Total:      out.Total,
		Page:       out.Page,
		PageSize:   out.PageSize,
	}, nil
}
