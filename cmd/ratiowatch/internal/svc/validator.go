package svc

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
)

const reasonTag = "reason"

type requestValidator struct {
	v *validator.Validate
}

// Validate runs `.api` validate tags during httpx.Parse and wraps the first failing field
// in a client-facing bizerr naming the wire field while preserving the raw rule for logs
// (在 httpx.Parse 期间执行 .api 的 validate 标签，将首个不合格字段包装为对外 bizerr，同时在日志保留具体规则)
func (rv requestValidator) Validate(_ *http.Request, data any) error {
	trimReasons(reflect.ValueOf(data))
	err := rv.v.Struct(data)
	var ve validator.ValidationErrors
	if errors.As(err, &ve) && len(ve) > 0 {
		if ve[0].Tag() == reasonTag {
			return fmt.Errorf("%w: %w", bizerr.ReasonRequired, err)
		}
		if ve[0].Tag() == "max" && ve[0].Kind() == reflect.String {
			return fmt.Errorf("%w: %w", bizerr.InvalidFieldTooLong(ve[0].Field(), ve[0].Param()), err)
		}
		return fmt.Errorf("%w: %w", bizerr.InvalidField(ve[0].Field()), err)
	}
	return err
}

func trimReasons(v reflect.Value) {
	for v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	t := v.Type()
	for i := range t.NumField() {
		f, fv := t.Field(i), v.Field(i)
		if f.Type.Kind() != reflect.String || !fv.CanSet() || !slices.Contains(strings.Split(f.Tag.Get("validate"), ","), reasonTag) {
			continue
		}
		fv.SetString(strings.TrimSpace(fv.String()))
	}
}

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(wireName)
	_ = v.RegisterValidation(reasonTag, func(fl validator.FieldLevel) bool {
		return strings.TrimSpace(fl.Field().String()) != ""
	})
	return v
}

func wireName(f reflect.StructField) string {
	for _, key := range []string{"json", "form", "path", "header"} {
		if name, _, _ := strings.Cut(f.Tag.Get(key), ","); name != "" && name != "-" {
			return name
		}
	}
	return f.Name
}
