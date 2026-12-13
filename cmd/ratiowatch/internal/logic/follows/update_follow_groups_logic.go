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

type UpdateFollowGroupsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 编辑关注分组清单、上限阈值及执行 newapi 消失分组一键改绑
func NewUpdateFollowGroupsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateFollowGroupsLogic {
	return &UpdateFollowGroupsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateFollowGroupsLogic) UpdateFollowGroups(req *types.UpdateFollowGroupsReq) (resp *types.FollowSiteResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "update follow groups: missing actor")
	}
	site, err := l.svcCtx.Monitor.UpdateFollowGroups(l.ctx, actor.UserID, req.Id, monitor.UpdateFollowGroupsInput{
		Groups:  dto.FollowGroupInputs(req.Groups),
		Rebinds: dto.GroupRebindInputs(req.Rebinds),
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "update follow groups site %s user=%s", req.Id, actor.UserID)
	}
	return &types.FollowSiteResp{
		Site: dto.FollowedSite(*site),
	}, nil
}
