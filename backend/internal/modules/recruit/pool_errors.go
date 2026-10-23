package recruit

import (
	"errors"
	"net/http"
)

// The errors of the talent pool (M5). Like the others they are answered with a stable RECRUIT_* code that the
// frontend words in recruit.message.*; the Chinese message is the fallback. They join errorSpecs in init(), as the
// offer errors do (a code registered twice panics at start-up).
var (
	ErrNotInPool         = errors.New("该候选人不在储备人才库中")
	ErrPoolEditEmpty     = errors.New("没有需要修改的内容")
	ErrPoolStatusBlocked = errors.New("已进入待入职或已入职的候选人不能存入储备人才库，储备库中的候选人也不能改为待入职或已入职")
	ErrTargetJobClosed   = errors.New("目标职位已结束招聘，不能激活或推荐到该职位")
)

var poolErrorSpecs = map[error]errorSpec{
	ErrNotInPool:         {http.StatusBadRequest, "RECRUIT_NOT_IN_POOL"},
	ErrPoolEditEmpty:     {http.StatusBadRequest, "RECRUIT_POOL_EDIT_EMPTY"},
	ErrPoolStatusBlocked: {http.StatusConflict, "RECRUIT_POOL_STATUS_BLOCKED"},
	ErrTargetJobClosed:   {http.StatusConflict, "RECRUIT_TARGET_JOB_CLOSED"},
}

func init() {
	for err, spec := range poolErrorSpecs {
		if _, dup := errorSpecs[err]; dup {
			panic("recruit: error registered twice: " + err.Error())
		}
		errorSpecs[err] = spec
	}
}
