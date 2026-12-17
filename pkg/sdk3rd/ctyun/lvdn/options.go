package lvdn

import (
	common "qingyu-certdns/pkg/sdk3rd/ctyun/zz-shared-common"
)

func WithAkSk(ak, sk string) common.OptionsFunc {
	return common.WithAkSk(ak, sk)
}
