package service

import (
	"context"
	"strings"
)

// 分组可用模型解析：/v1/models 与用户侧「此 Key 可用模型」共用这一份实现。
//
// 存在两份口径时，用户面板显示的模型和客户端实际拿到的模型会漂移——这正是本函数唯一化的
// 目的。任何新增的过滤/覆盖规则都必须加在这里，而不是在某个 handler 里。

// ResolveGroupAvailableModels 返回某分组对客户端暴露的模型清单。
// groupID 为 nil 时按平台聚合全部可调度账号（与 /v1/models 无分组上下文时一致）。
//
// 清单只等于账号 model_mapping 的并集，**不并入平台目录**。早先 OpenAI 组会无条件并上
// catalog（提交 adeb84db4，为让 Codex 客户端提前发现新家族），结果是把该组调不通的模型
// 也列了出来：组 49 映射 8 个模型却显示 23 个（运营实测反馈）。发现新模型应走 Codex
// 专用 manifest 通道，而不是让通用模型列表承担这个职责。
func (s *GatewayService) ResolveGroupAvailableModels(ctx context.Context, groupID *int64, platform string) []string {
	models, _, _ := s.ResolveGroupAvailableModelsScope(ctx, groupID, platform)
	return models
}

// ResolveGroupAvailableModelsScope 同 ResolveGroupAvailableModels，并报告：
//   - allowAll：组内存在没有任何 mapping 的可调度账号（这种账号对全部模型放行）
//   - hasAccounts：分组在指定平台下是否有可调度账号
//
// 调用方在清单为空时可据此区分「确实没有可服务的模型」与「该组接受全部模型」。
func (s *GatewayService) ResolveGroupAvailableModelsScope(ctx context.Context, groupID *int64, platform string) (models []string, allowAll bool, hasAccounts bool) {
	if s == nil {
		return nil, false, false
	}
	platform = strings.TrimSpace(platform)
	return s.GetAvailableModelsScope(ctx, groupID, platform)
}

// MergeModelIDs 合并两个模型 ID 列表，去重并按输入顺序保留。
func MergeModelIDs(primary, secondary []string) []string {
	seen := make(map[string]struct{}, len(primary)+len(secondary))
	merged := make([]string, 0, len(primary)+len(secondary))
	for _, models := range [][]string{primary, secondary} {
		for _, model := range models {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			if _, ok := seen[model]; ok {
				continue
			}
			seen[model] = struct{}{}
			merged = append(merged, model)
		}
	}
	return merged
}
