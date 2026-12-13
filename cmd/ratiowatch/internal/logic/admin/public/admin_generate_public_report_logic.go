package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminGeneratePublicReportLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员一键生成或刷新指定月份月报草稿
func NewAdminGeneratePublicReportLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminGeneratePublicReportLogic {
	return &AdminGeneratePublicReportLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminGeneratePublicReportLogic) AdminGeneratePublicReport(req *types.AdminGeneratePublicReportReq) (resp *types.AdminPublicReportResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "admin generate report %s: missing actor", req.Month)
	}
	out, err := l.svcCtx.PublicPool.AdminGenerateReport(l.ctx, actor.UserID, req.Month)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin generate report month=%s operator=%s", req.Month, actor.UserID)
	}
	return &types.AdminPublicReportResp{
		Report: dto.AdminPublicReportItem(*out),
	}, nil
}
