//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

// sparkShadowRepoStub 是 AccountRepository 的内存测试桩，
// 仅用于已存在的历史账号。
// 嵌入 mockAccountRepoForGemini（由 gemini_multiplatform_test.go 提供所有 stub 方法），
// 并覆盖测试所需的核心方法。
type sparkShadowRepoStub struct {
	mockAccountRepoForGemini
	nextID   int64
	accounts map[int64]*Account
	groupsOf map[int64][]int64 // accountID → []groupIDs
}

func newSparkShadowRepoStub() *sparkShadowRepoStub {
	return &sparkShadowRepoStub{
		nextID:   0,
		accounts: make(map[int64]*Account),
		groupsOf: make(map[int64][]int64),
		mockAccountRepoForGemini: mockAccountRepoForGemini{
			accountsByID: make(map[int64]*Account),
		},
	}
}

func (s *sparkShadowRepoStub) Create(_ context.Context, account *Account) error {
	s.nextID++
	account.ID = s.nextID
	cp := *account
	s.accounts[account.ID] = &cp
	s.mockAccountRepoForGemini.accountsByID[account.ID] = &cp
	return nil
}

func (s *sparkShadowRepoStub) GetByID(_ context.Context, id int64) (*Account, error) {
	acc, ok := s.accounts[id]
	if !ok {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

func (s *sparkShadowRepoStub) ListShadowsByParent(_ context.Context, parentID int64) ([]*Account, error) {
	var result []*Account
	for _, acc := range s.accounts {
		if acc.ParentAccountID != nil && *acc.ParentAccountID == parentID && acc.QuotaDimension == QuotaDimensionSpark {
			cp := *acc
			result = append(result, &cp)
		}
	}
	return result, nil
}

func (s *sparkShadowRepoStub) BindGroups(_ context.Context, accountID int64, groupIDs []int64) error {
	s.groupsOf[accountID] = append(s.groupsOf[accountID], groupIDs...)
	return nil
}

func (s *sparkShadowRepoStub) ListSchedulableByGroupID(_ context.Context, groupID int64) ([]Account, error) {
	var result []Account
	for accID, groups := range s.groupsOf {
		for _, gid := range groups {
			if gid == groupID {
				if acc, ok := s.accounts[accID]; ok {
					result = append(result, *acc)
				}
				break
			}
		}
	}
	return result, nil
}

// ListWithFilters は mockAccountRepoForGemini にないが AccountRepository が要求する。
// 親の mockAccountRepoForGemini の nil 実装が継承されるため、ここでは省略可。

// ── 追加 stub（AccountRepository に必要な残りのメソッド）──────────────────
func (s *sparkShadowRepoStub) ExistsByID(_ context.Context, id int64) (bool, error) {
	_, ok := s.accounts[id]
	return ok, nil
}
func (s *sparkShadowRepoStub) Update(_ context.Context, account *Account) error {
	if _, ok := s.accounts[account.ID]; !ok {
		return ErrAccountNotFound
	}
	cp := *account
	s.accounts[account.ID] = &cp
	s.mockAccountRepoForGemini.accountsByID[account.ID] = &cp
	return nil
}

func (s *sparkShadowRepoStub) Delete(_ context.Context, id int64) error {
	delete(s.accounts, id)
	delete(s.mockAccountRepoForGemini.accountsByID, id)
	return nil
}
func (s *sparkShadowRepoStub) BatchUpdateLastUsed(_ context.Context, _ map[int64]time.Time) error {
	return nil
}
func (s *sparkShadowRepoStub) ListByGroup(_ context.Context, _ int64) ([]Account, error) {
	return nil, nil
}
func (s *sparkShadowRepoStub) ListWithFilters(_ context.Context, _ pagination.PaginationParams, _, _, _, _ string, _ int64) ([]Account, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

// TestPersistAccountCredentials_SkipsShadow 验证外审第6轮 P1:凭据写入唯一汇聚点
// persistAccountCredentials 对 spark 影子早返 no-op,任何上游路径都无法把凭据落到影子行。
func TestPersistAccountCredentials_SkipsShadow(t *testing.T) {
	ctx := context.Background()
	repo := newSparkShadowRepoStub()
	parentID := int64(1)
	shadow := &Account{
		Name: "shadow", Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Status: StatusActive, Credentials: map[string]any{},
		ParentAccountID: &parentID, QuotaDimension: QuotaDimensionSpark,
	}
	require.NoError(t, repo.Create(ctx, shadow)) // 回填 shadow.ID,使「漏判则 Update 成功」可被检出

	err := persistAccountCredentials(ctx, repo, shadow, map[string]any{"access_token": "LEAK", "refresh_token": "LEAK"})
	require.NoError(t, err)
	require.Empty(t, shadow.Credentials, "影子凭据不可被写入(传入对象)")
	require.Empty(t, repo.accounts[shadow.ID].Credentials, "影子凭据不可被写入(仓储)")
}

func TestHistoricalShadowCannotRejoinSupply(t *testing.T) {
	parentID := int64(42)
	shadow := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive,
		Schedulable: true, ParentAccountID: &parentID, QuotaDimension: QuotaDimensionSpark}
	require.Error(t, shadow.RetiredSupplyError())
	require.False(t, shadow.IsSchedulable())
}

// TestPersistOpenAI429PlanType_SkipsShadow 验证外审第7轮 P1:429 plan_type 同步走 BulkUpdate 直写
// (不经 persistAccountCredentials),必须对影子早返,否则会把 plan_type 写进影子 credentials。
func TestPersistOpenAI429PlanType_SkipsShadow(t *testing.T) {
	ctx := context.Background()
	body := []byte(`{"error":{"type":"usage_limit_reached","plan_type":"pro"}}`)
	parentID := int64(1)

	t.Run("shadow_skipped", func(t *testing.T) {
		repo := newSparkShadowRepoStub()
		shadow := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{}, ParentAccountID: &parentID}
		persistOpenAI429PlanType(ctx, repo, shadow, body)
		require.Empty(t, shadow.Credentials, "影子不可被写入 plan_type 凭据")
	})

	t.Run("normal_account_writes", func(t *testing.T) {
		repo := newSparkShadowRepoStub()
		normal := &Account{ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{}}
		persistOpenAI429PlanType(ctx, repo, normal, body)
		require.Equal(t, "pro", normal.Credentials["plan_type"], "普通账号应写入 plan_type(反向对照,证明 body 有效、写路径通)")
	})
}

// updateExtraSpyRepo 记录 UpdateExtra 是否被调用,用于验证影子 codex_* 快照守卫。
type updateExtraSpyRepo struct {
	*sparkShadowRepoStub
	updateExtraCalled bool
}

func (r *updateExtraSpyRepo) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	r.updateExtraCalled = true
	return nil
}

// TestPersistOpenAICodexSnapshot_SkipsShadow 验证外审第7轮 P1:影子 codex_* 仅由 QueryUsage
// (/wham/usage bengalfox)更新,不能被 429 路径的 x-codex-* 全局头快照污染。
func TestPersistOpenAICodexSnapshot_SkipsShadow(t *testing.T) {
	headers := http.Header{}
	headers.Set("x-codex-primary-used-percent", "50")
	parentID := int64(1)

	t.Run("shadow_skipped", func(t *testing.T) {
		spy := &updateExtraSpyRepo{sparkShadowRepoStub: newSparkShadowRepoStub()}
		s := &RateLimitService{accountRepo: spy}
		shadow := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, ParentAccountID: &parentID}
		s.persistOpenAICodexSnapshot(context.Background(), shadow, headers)
		require.False(t, spy.updateExtraCalled, "影子不应写 codex_* 头快照")
	})

	t.Run("normal_account_writes", func(t *testing.T) {
		spy := &updateExtraSpyRepo{sparkShadowRepoStub: newSparkShadowRepoStub()}
		s := &RateLimitService{accountRepo: spy}
		normal := &Account{ID: 9, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		s.persistOpenAICodexSnapshot(context.Background(), normal, headers)
		require.True(t, spy.updateExtraCalled, "普通账号应写 codex_* 头快照(反向对照)")
	})
}

func TestDeleteAccount_CascadeToShadow(t *testing.T) {
	ctx := context.Background()
	repo := newSparkShadowRepoStub()
	svc := &adminServiceImpl{accountRepo: repo}

	parent := &Account{
		Name:        "cascade-parent",
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Credentials: map[string]any{"chatgpt_account_id": "org-cascade"},
	}
	require.NoError(t, repo.Create(ctx, parent))

	shadow := &Account{Name: "cascade-shadow", Platform: PlatformOpenAI, Type: AccountTypeOAuth, ParentAccountID: &parent.ID, QuotaDimension: QuotaDimensionSpark}
	require.NoError(t, repo.Create(ctx, shadow))
	shadowID := shadow.ID

	// Both accounts exist before delete.
	_, ok := repo.accounts[parent.ID]
	require.True(t, ok)
	_, ok = repo.accounts[shadowID]
	require.True(t, ok)

	require.NoError(t, svc.DeleteAccount(ctx, parent.ID))

	// Parent is gone.
	_, ok = repo.accounts[parent.ID]
	require.False(t, ok, "parent account should be deleted")
	// Shadow is also gone (cascade).
	_, ok = repo.accounts[shadowID]
	require.False(t, ok, "shadow account should be cascade-deleted")
}
