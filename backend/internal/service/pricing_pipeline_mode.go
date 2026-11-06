package service

// groupIDValue 把可空分组 id 折成 int64（nil → 0）。
func groupIDValue(id *int64) int64 {
	if id == nil || *id <= 0 {
		return 0
	}
	return *id
}
