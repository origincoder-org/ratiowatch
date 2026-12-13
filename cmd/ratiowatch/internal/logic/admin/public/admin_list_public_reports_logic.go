package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminListPublicReportsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员查询全部月度调价观察报告
func NewAdminListPublicReportsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminListPublicReportsLogic {
	return &AdminListPublicReportsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminListPublicReportsLogic) AdminListPublicReports() (resp *types.AdminListPublicReportsResp, err error) {
	rows, err := l.svcCtx.PublicPool.AdminListReports(l.ctx)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin list public reports")
	}
	items := make([]types.AdminPublicReportItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.AdminPublicReportItem(r))
	}
	return &types.AdminListPublicReportsResp{
		Items: items,
	}, nil
}
