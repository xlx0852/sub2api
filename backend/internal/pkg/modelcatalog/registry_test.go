package modelcatalog

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

// loadFallbackFixture 返回退役前的 fallback_pricing 快照（catalog v18）。
// 生产已清空该数据（Phase 4.2），数据完整性检查改用 fixture。
func mustResolveFixture(t *testing.T, key string) PriceEntry {
	t.Helper()
	entry, ok := resolveFixtureEntry(loadFallbackFixture(t), key)
	if !ok {
		t.Fatalf("%s missing from fixture", key)
	}
	return entry
}

// resolveFixtureEntry 沿 alias_of 链解析（与生产 ResolvePriceEntry 语义一致，max depth 8）。
func resolveFixtureEntry(entries map[string]PriceEntry, key string) (PriceEntry, bool) {
	seen := map[string]struct{}{}
	cur := key
	for i := 0; i < 8; i++ {
		if _, ok := seen[cur]; ok {
			return PriceEntry{}, false
		}
		seen[cur] = struct{}{}
		entry, ok := entries[cur]
		if !ok {
			return PriceEntry{}, false
		}
		if entry.AliasOf == "" {
			return entry, true
		}
		cur = entry.AliasOf
	}
	return PriceEntry{}, false
}

func loadFallbackFixture(t *testing.T) map[string]PriceEntry {
	t.Helper()
	raw, err := os.ReadFile("../../service/testdata/fallback_pricing_fixture.json")
	require.NoErrorf(t, err, "fixture: %v", err)
	var f struct {
		Entries map[string]PriceEntry `json:"entries"`
	}
	require.NoErrorf(t, json.Unmarshal(raw, &f), "fixture: %v", err)
	return f.Entries
}

func TestEmbeddedCatalogLoads(t *testing.T) {
	t.Parallel()

	if err := Load(nil); err != nil {
		t.Fatalf("Load: %v", err)
	}
	c := Get()
	if c == nil || c.Version < 1 {
		t.Fatalf("expected catalog version >= 1")
	}
	if len(OpenAIModels()) == 0 {
		t.Fatalf("expected openai models")
	}
	if len(AnthropicModels()) == 0 {
		t.Fatalf("expected anthropic models")
	}
	if len(GrokModels()) == 0 {
		t.Fatalf("expected grok models")
	}
	if GrokDefaultChatModel() == "" {
		t.Fatalf("expected grok default chat model")
	}
	if m := AntigravityDefaultMapping(); len(m) == 0 {
		t.Fatalf("expected antigravity mapping")
	}
	if GrokDefaultChatModel() != "grok-4.7" {
		t.Fatalf("GrokDefaultChatModel() = %q, want grok-4.7", GrokDefaultChatModel())
	}
	entry, ok := loadFallbackFixture(t)["grok-4.7"]
	if !ok || entry.InputCostPerToken != 2e-6 || entry.OutputCostPerToken != 6e-6 || entry.CacheReadInputTokenCost != 0.5e-6 {
		t.Fatalf("expected official grok-4.7 fallback pricing, got %+v ok=%v", entry, ok)
	}
	if entry.LongContextInputTokenThreshold != 200000 || entry.LongContextInputCostMultiplier != 2 || entry.LongContextOutputCostMultiplier != 2 {
		t.Fatalf("expected grok-4.7 long-context pricing, got %+v", entry)
	}
	if entry.InputCostPerTokenPriority != 4e-6 || entry.OutputCostPerTokenPriority != 12e-6 || entry.CacheReadInputTokenCostPriority != 1e-6 {
		t.Fatalf("expected grok-4.7 priority pricing, got %+v", entry)
	}
	entry, ok = loadFallbackFixture(t)["grok-4.5"]
	if !ok || entry.InputCostPerToken <= 0 {
		t.Fatalf("expected grok-4.5 fallback pricing, got %+v ok=%v", entry, ok)
	}
	entry, ok = loadFallbackFixture(t)["grok-4.6"]
	if !ok || entry.InputCostPerToken != 2e-6 || entry.OutputCostPerToken != 6e-6 || entry.CacheReadInputTokenCost != 0.5e-6 {
		t.Fatalf("expected official grok-4.6 fallback pricing, got %+v ok=%v", entry, ok)
	}
	if entry.LongContextInputTokenThreshold != 200000 || entry.LongContextInputCostMultiplier != 2 || entry.LongContextOutputCostMultiplier != 2 {
		t.Fatalf("expected grok-4.6 long-context pricing, got %+v", entry)
	}
	deepseek := Get().Platforms["deepseek"]
	if deepseek.DefaultChatModel != "deepseek-v4-pro" || len(deepseek.Models) != 5 || deepseek.Models[0].ID != "deepseek-flash" {
		t.Fatalf("expected current DeepSeek V4 catalog, got %+v", deepseek)
	}
	vision, ok := deepseek.DefaultMapping["deepseek-v4-flash-vision-exp"]
	if !ok || vision != "deepseek-v4-flash-vision-exp" || !deepseek.Models[4].Media["image_input"] {
		t.Fatalf("expected DeepSeek V4 Flash Vision Exp catalog mapping/media, got %+v", deepseek)
	}
	entry, ok = loadFallbackFixture(t)["deepseek-v4-flash-vision-exp"]
	if !ok || entry.InputCostPerToken != 2e-6 || entry.OutputCostPerToken != 8e-6 {
		t.Fatalf("expected DeepSeek V4 Flash Vision Exp pricing, got %+v ok=%v", entry, ok)
	}
	entry = mustResolveFixture(t, "deepseek-v4-pro")
	if !ok || entry.Currency != "CNY" || entry.InputCostPerToken != 9e-6 || entry.OutputCostPerToken != 27e-6 || entry.CacheReadInputTokenCost != 0.30e-6 {
		t.Fatalf("expected official deepseek-v4-pro fallback pricing, got %+v ok=%v", entry, ok)
	}
	// alias chain
	entry = mustResolveFixture(t, "gpt-5.5")
	if !ok || entry.InputCostPerToken <= 0 {
		t.Fatalf("expected gpt-5.5 alias pricing, got %+v ok=%v", entry, ok)
	}
	entry = mustResolveFixture(t, "gpt-6-astra")
	if !ok || entry.InputCostPerToken != 1e-5 || entry.OutputCostPerToken != 5e-5 {
		t.Fatalf("expected gpt-6-astra fallback pricing, got %+v ok=%v", entry, ok)
	}
	entry = mustResolveFixture(t, "swe-2-high")
	if !ok || entry.InputCostPerToken != 3e-6 || entry.OutputCostPerToken != 15e-6 || entry.CacheReadInputTokenCost != 0.30e-6 {
		t.Fatalf("expected swe-2-high list pricing, got %+v ok=%v", entry, ok)
	}
	for _, id := range []string{"swe-2-medium", "swe-2-max"} {
		entry = mustResolveFixture(t, id)
		if !ok || entry.InputCostPerToken != 3e-6 || entry.OutputCostPerToken != 15e-6 {
			t.Fatalf("expected %s to alias swe-2 list pricing, got %+v ok=%v", id, entry, ok)
		}
	}
	models := OpenAIModels()
	foundAstra := false
	for _, model := range models {
		if model.ID == "gpt-6-astra" {
			foundAstra = true
			break
		}
	}
	if !foundAstra {
		t.Fatalf("expected gpt-6-astra in OpenAI catalog")
	}
	astra := Get().Platforms["openai"].Models[0]
	if astra.ID != "gpt-6-astra" || astra.MaxContextWindow != 872000 || len(astra.SupportedReasoningLevels) != 6 || !astra.UseResponsesLite {
		t.Fatalf("expected official Astra capability metadata, got %+v", astra)
	}
	if !IsOpenAIRetired("gpt-5.2") {
		t.Fatalf("expected gpt-5.2 retired")
	}
}

// OpenAI 已把 Sol 迭代到 gpt-6.1-sol：目录必须暴露它，且不能动到 gpt-6-sol 自身，
// 否则请求会落到 default_test_model 上按别的模型计费。
func TestOpenAICatalogIncludesGPT61Sol(t *testing.T) {
	var found *ModelEntry
	for _, model := range OpenAIModels() {
		if model.ID == "gpt-6.1-sol" {
			found = &model
			break
		}
	}
	if found == nil {
		t.Fatalf("expected gpt-6.1-sol in OpenAI catalog")
	}
	if found.DisplayName != "GPT-6.1 Sol" {
		t.Fatalf("gpt-6.1-sol display name = %q, want %q", found.DisplayName, "GPT-6.1 Sol")
	}
	if !found.UseResponsesLite {
		t.Fatalf("gpt-6.1-sol must keep use_responses_lite like the rest of the GPT-6 family")
	}

	sol, ok := loadFallbackFixture(t)["gpt-6-sol"]
	if !ok || sol.InputCostPerToken != 2e-06 || sol.CacheReadInputTokenCost != 2e-07 {
		t.Fatalf("gpt-6-sol entry changed unexpectedly: %+v ok=%v", sol, ok)
	}
}

// OpenAI 在 2026-11-17 发布 GPT-6.2 Astra/Sol，2026-10-26 发布 GPT-6.1 Terra。
// 三者必须作为独立条目出现，且不能顶掉既有的 GPT-6 条目。
func TestOpenAICatalogIncludesGPT62AndTerra(t *testing.T) {
	if err := Load(nil); err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := map[string]string{
		"gpt-6.2-astra": "GPT-6.2 Astra",
		"gpt-6.2-sol":   "GPT-6.2 Sol",
		"gpt-6.1-terra": "GPT-6.1 Terra",
	}
	models := OpenAIModels()
	for id, display := range want {
		var found *ModelEntry
		for i := range models {
			if models[i].ID == id {
				found = &models[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("expected %s in OpenAI catalog", id)
		}
		if found.DisplayName != display {
			t.Fatalf("%s display name = %q, want %q", id, found.DisplayName, display)
		}
		if found.OwnedBy != "openai" {
			t.Fatalf("%s owned_by = %q, want openai", id, found.OwnedBy)
		}
		if !found.Media["image_input"] {
			t.Fatalf("%s must declare image input like the rest of the GPT-6 family", id)
		}
	}

	// 既有条目保持原样，且仍在目录里。
	for _, id := range []string{"gpt-6-astra", "gpt-6-sol", "gpt-6.1-sol", "gpt-6-luna"} {
		found := false
		for _, model := range models {
			if model.ID == id {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected existing %s to stay in the catalog", id)
		}
	}

	// 三个新条目各自出现在 UI preset 里，供管理端直接选用。
	presets := map[string]bool{}
	for _, preset := range Get().UIPresets["openai"] {
		presets[preset.From] = true
	}
	for id := range want {
		if !presets[id] {
			t.Fatalf("expected a ui preset for %s", id)
		}
	}
}

func TestKimiCatalogIncludesK31ProWithoutReplacingCodingIDs(t *testing.T) {
	models := KimiModels()
	got := make([]string, 0, len(models))
	for _, model := range models {
		got = append(got, model.ID)
	}
	want := []string{"kimi-k3.1-pro", "k3", "k3-256k", "kimi-for-coding", "kimi-for-coding-highspeed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("KimiModels() = %v, want %v", got, want)
	}

	var k31 *ModelEntry
	for i := range models {
		if models[i].ID == "kimi-k3.1-pro" {
			k31 = &models[i]
			break
		}
	}
	if k31 == nil {
		t.Fatal("kimi-k3.1-pro missing from KimiModels()")
	}
	if k31.DisplayName != "Kimi K3.1 Pro" || k31.Family != "kimi-k3" || !k31.IsReasoning {
		t.Fatalf("kimi-k3.1-pro metadata = %+v", *k31)
	}
	if k31.ContextWindow != 1048576 || k31.MaxContextWindow != 1048576 {
		t.Fatalf("kimi-k3.1-pro context = %d/%d", k31.ContextWindow, k31.MaxContextWindow)
	}
	if !k31.Media["image"] || !k31.Media["video"] {
		t.Fatalf("kimi-k3.1-pro media = %+v, want image and video", k31.Media)
	}

	catalog := Get()
	kimi := catalog.Platforms["kimi"]
	if kimi.DefaultMapping["kimi-k3.1-pro"] != "kimi-k3.1-pro" {
		t.Fatalf("Kimi default mapping = %+v", kimi.DefaultMapping)
	}
	if kimi.Aliases["kimi3.1"] != "kimi-k3.1-pro" {
		t.Fatalf("Kimi aliases = %+v", kimi.Aliases)
	}
	var presetFound bool
	for _, preset := range catalog.UIPresets["kimi"] {
		if preset.Label == "Kimi K3.1 Pro" && preset.From == "kimi-k3.1-pro" && preset.To == "kimi-k3.1-pro" {
			presetFound = true
			break
		}
	}
	if !presetFound {
		t.Fatalf("Kimi UI presets missing Kimi K3.1 Pro: %+v", catalog.UIPresets["kimi"])
	}

	if KimiDefaultTestModel() != "k3" {
		t.Fatalf("KimiDefaultTestModel() = %q, want k3", KimiDefaultTestModel())
	}
}
