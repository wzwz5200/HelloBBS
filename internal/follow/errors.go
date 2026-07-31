package follow

import "errors"

var ErrSelfFollow = errors.New("不能关注自己")
