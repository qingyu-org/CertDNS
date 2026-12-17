//go:build tester

package tester

import (
	"qingyu-certdns/pkg/core/internal/testing"
)

func InitArgs(prefix string) testing.ArgsParser {
	return testing.InitArgs(prefix)
}
