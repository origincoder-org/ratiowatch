package follows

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

type ProbeFollowLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 手动立即触发单站探测并覆盖更新当日快照
func NewProbeFollowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ProbeFollowLogic {
	return &ProbeFollowLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ProbeFollowLogic) ProbeFollow(req *types.ProbeFollowReq) (resp *types.ProbeFollowResp, err error) {
	actor, ok := request.ActorFrom(l.ctx)
	if !ok || actor.UserID == "" {
		return nil, apperr.Reject(l.Logger, bizerr.Unauthorized, "probe follow: missing actor")
	}
	out, err := l.svcCtx.Monitor.ProbeSite(l.ctx, actor.UserID, req.Id, domain.ProbeTriggerManual)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "probe follow site %s user=%s", req.Id, actor.UserID)
	}
	return &types.ProbeFollowResp{
		Site:            dto.FollowedSite(out.Site),
		GroupCount:      out.GroupCount,
		AlertsTriggered: out.AlertsTriggered,
		ProbedAt:        dto.UnixTime(out.ProbedAt),
	}, nil
}
