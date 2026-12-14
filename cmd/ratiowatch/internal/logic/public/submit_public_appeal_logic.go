package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/logx"
)

type SubmitPublicAppealLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 提交站点数据异议、申请下架或官方自证申诉
func NewSubmitPublicAppealLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SubmitPublicAppealLogic {
	return &SubmitPublicAppealLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SubmitPublicAppealLogic) SubmitPublicAppeal(req *types.SubmitPublicAppealReq) (resp *types.SubmitPublicAppealResp, err error) {
	clientIP := ""
	if info, infoErr := request.InfoFrom(l.ctx); infoErr == nil && info.IP.IsValid() {
		clientIP = info.IP.String()
	}
	out, err := l.svcCtx.PublicPool.SubmitAppeal(l.ctx, publicpool.SubmitAppealInput{
		Host:           req.Host,
		AppealType:     req.AppealType,
		Reason:         req.Reason,
		Contact:        req.Contact,
		TurnstileToken: req.TurnstileToken,
		ClientIP:       clientIP,
	})
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "submit public appeal host=%s type=%s", req.Host, req.AppealType)
	}
	return &types.SubmitPublicAppealResp{
		Id:         out.ID,
		Host:       out.Host,
		AppealType: out.AppealType.String(),
		Status:     out.Status.String(),
		CreatedAt:  dto.UnixTime(out.CreatedAt),
	}, nil
}
