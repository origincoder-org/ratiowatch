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
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminUpdatePublicReportLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员发布或撤回指定月份月报
func NewAdminUpdatePublicReportLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminUpdatePublicReportLogic {
	return &AdminUpdatePublicReportLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminUpdatePublicReportLogic) AdminUpdatePublicReport(req *types.AdminUpdatePublicReportReq) (resp *types.AdminPublicReportResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "admin update report %s: missing actor", req.Month)
	}
	out, err := l.svcCtx.PublicPool.AdminUpdateReportStatus(l.ctx, actor.UserID, req.Month, domain.PublicReportStatus(req.Status))
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin update report month=%s status=%d operator=%s", req.Month, req.Status, actor.UserID)
	}
	return &types.AdminPublicReportResp{
		Report: dto.AdminPublicReportItem(*out),
	}, nil
}
