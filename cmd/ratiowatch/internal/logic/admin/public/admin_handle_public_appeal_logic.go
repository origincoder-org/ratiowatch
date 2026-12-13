package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminHandlePublicAppealLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员处理申诉单（采纳并屏蔽时同事务置站点 status=30）
func NewAdminHandlePublicAppealLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminHandlePublicAppealLogic {
	return &AdminHandlePublicAppealLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminHandlePublicAppealLogic) AdminHandlePublicAppeal(req *types.AdminHandlePublicAppealReq) (resp *types.AdminPublicAppealResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "admin handle appeal %s: missing actor", req.Id)
	}
	out, err := l.svcCtx.PublicPool.AdminHandleAppeal(l.ctx, actor.UserID, req.Id, publicpool.AdminHandleAppealInput{
		Status:     domain.PublicAppealStatus(req.Status),
		HandleNote: req.HandleNote,
		BlockSite:  req.BlockSite,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin handle appeal id=%s operator=%s", req.Id, actor.UserID)
	}
	return &types.AdminPublicAppealResp{
		Appeal: dto.AdminPublicAppealItem(*out),
	}, nil
}
