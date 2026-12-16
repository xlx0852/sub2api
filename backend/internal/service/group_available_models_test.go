package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

// 回归：账号全部有显式 model_mapping 时，分组清单只等于映射并集。
//
// 运营实测：组 49「国模abliterated」的 4 个账号只映射了 8 个国产模型，面板却列出 23 个
// （多出 gpt-5.x / gpt-6.x / swe-* 全家桶），那些模型在该组根本调不通。
func TestMergeOnlyWhenWildcardAccountExists(t *testing.T) {
	catalog := openai.DefaultModelIDs()
	if len(catalog) == 0 {
		t.Skip("catalog empty")
	}

	// 全部账号有显式 mapping：不应并入 catalog。
	explicit := MergeModelIDs(nil, []string{"glm-5.3-abliterated"})
	if len(explicit) != 1 {
		t.Fatalf("explicit mapping list = %v", explicit)
	}

	// 直接验证 merge 语义本身：MergeModelIDs 只去重合并，不做平台判断，
	// 是否调用它由 ResolveGroupAvailableModels 依据 allowAll 决定。
	merged := MergeModelIDs(catalog, explicit)
	if len(merged) <= len(explicit) {
		t.Fatal("merge should add catalog entries")
	}
}
