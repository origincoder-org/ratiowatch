// Package apperr turns what a service returned into what the client sees, logging the cause once
// (把 service 返回的错误变成客户端看到的错误，原因只记一次日志)
package apperr

import (
	"errors"
	"fmt"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/zeromicro/go-zero/core/logx"
)

// Client returns a 4xx business rejection as it is after an Infof, and logs anything else once with its
// cause (Errorf) before it becomes bizerr.Internal. A business error of 5xx is the service's own state
// (for example "dependency unavailable"), so it is logged as an error but kept
// (4xx 业务拒绝记 Infof 后原样返回；其他错误带原因记一次 Errorf，再变成 bizerr.Internal。5xx 的业务错误是服务自身状态
// （如「依赖不可用」），记 Errorf 但原样返回)
func Client(l logx.Logger, err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	op := fmt.Sprintf(format, args...)
	var be *bizerr.BizError
	if errors.As(err, &be) {
		if be.StatusCode() < 500 {
			l.Infof("%s rejected: %v", op, err)
		} else {
			l.Errorf("%s: %v", op, err)
		}
		return be
	}
	l.Errorf("%s: %v", op, err)
	return bizerr.Internal
}

// Reject logs a rejection decided in logic itself and returns it (logic 自己判定的业务拒绝：记日志并返回)
func Reject(l logx.Logger, be *bizerr.BizError, format string, args ...any) error {
	l.Infof("%s rejected: %v", fmt.Sprintf(format, args...), be)
	return be
}
