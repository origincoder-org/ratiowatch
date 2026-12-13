package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type AdminBatchSubmitPublicSitesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 管理员批量贴域名录入公开种子站并逐条实时探测
func NewAdminBatchSubmitPublicSitesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AdminBatchSubmitPublicSitesLogic {
	return &AdminBatchSubmitPublicSitesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *AdminBatchSubmitPublicSitesLogic) AdminBatchSubmitPublicSites(req *types.AdminBatchSubmitPublicSitesReq) (resp *types.AdminBatchSubmitPublicSitesResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "admin batch submit sites: missing actor")
	}
	out, err := l.svcCtx.PublicPool.AdminBatchSubmitSites(l.ctx, actor.UserID, publicpool.AdminBatchSubmitInput{
		Hosts:     req.Hosts,
		Protocol:  req.Protocol,
		RatioPath: req.RatioPath,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "admin batch submit sites operator=%s", actor.UserID)
	}
	results := make([]types.AdminBatchSubmitItem, 0, len(out.Results))
	for _, r := range out.Results {
		results = append(results, types.AdminBatchSubmitItem{
			Input:      r.Input,
			Host:       r.Host,
			SiteId:     r.SiteID,
			Protocol:   r.Protocol,
			GroupCount: r.GroupCount,
			Ok:         r.OK,
			Action:     r.Action,
			Error:      r.Error,
			RefCode:    r.RefCode,
		})
	}
	return &types.AdminBatchSubmitPublicSitesResp{
		Results:      results,
		CreatedCount: out.CreatedCount,
		UpdatedCount: out.UpdatedCount,
		FailedCount:  out.FailedCount,
	}, nil
}
