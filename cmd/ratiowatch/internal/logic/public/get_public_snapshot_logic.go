package public

import (
	"context"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/apperr"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/pkg/dto"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetPublicSnapshotLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 按 8 位短码查询单次免 Key 查价永久快照
func NewGetPublicSnapshotLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPublicSnapshotLogic {
	return &GetPublicSnapshotLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetPublicSnapshotLogic) GetPublicSnapshot(req *types.GetPublicSnapshotReq) (resp *types.PublicSnapshotResp, err error) {
	out, err := l.svcCtx.PublicPool.GetSnapshot(l.ctx, req.Id)
	if err != nil {
		return nil, apperr.Client(l.Logger, err, "get public snapshot id=%s", req.Id)
	}
	return &types.PublicSnapshotResp{
		ShortId:        out.ShortID,
		Host:           out.Host,
		Protocol:       out.Protocol.String(),
		RatioPath:      out.RatioPath,
		GroupCount:     out.GroupCount,
		MinRatioMicros: out.MinRatioMicros,
		MaxRatioMicros: out.MaxRatioMicros,
		Groups:         dto.PreviewGroups(out.Groups),
		Status:         out.Status.String(),
		Indexable:      out.Indexable,
		ProbedAt:       dto.UnixTime(out.ProbedAt),
		CreatedAt:      dto.UnixTime(out.CreatedAt),
	}, nil
}
