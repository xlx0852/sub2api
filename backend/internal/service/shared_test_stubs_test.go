//go:build unit

package service

// 共享测试桩：原先定义在已删除的 antigravity 测试文件中
// （openspec: remove-antigravity-platform），但被其它测试复用，故保留于此。

import "time"

type tempUnschedCall struct {
	accountID int64
	until     time.Time
	reason    string
}

type setErrorCall struct {
	accountID int64
	reason    string
}
