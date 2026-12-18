package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/lib/pq"
)

// --- 模型注册表后台管理（models / model_aliases / model_prices） ---

// ListModelRegistry 返回模型清单（可按平台/关键字过滤），并带上已配价格行数。
func (r *channelRepository) ListModelRegistry(ctx context.Context, platform, search string) ([]domain.ModelRegistryEntry, error) {
	args := []any{}
	where := []string{"1=1"}
	if p := strings.TrimSpace(platform); p != "" {
		where = append(where, fmt.Sprintf("m.platform = $%d", len(args)+1))
		args = append(args, p)
	}
	if q := strings.TrimSpace(search); q != "" {
		where = append(where, fmt.Sprintf("(m.id ILIKE $%d OR m.display_name ILIKE $%d)", len(args)+1, len(args)+1))
		args = append(args, "%"+q+"%")
	}

	query := fmt.Sprintf(`
		SELECT m.id, m.platform, m.display_name, m.family, m.owned_by,
		       m.context_window, m.max_context_window, m.media, m.is_reasoning,
		       m.supported_reasoning_levels, m.default_reasoning_level,
		       m.enabled, m.retired, m.is_default_chat, m.is_default_test,
		       m.upstream_id, m.version, m.notes, m.official_price,
		       (SELECT count(*) FROM model_prices p WHERE p.model_id = m.id) AS price_rows
		FROM models m
		WHERE %s
		ORDER BY m.platform, m.id
		LIMIT 2000`, strings.Join(where, " AND "))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.ModelRegistryEntry
	for rows.Next() {
		var m domain.ModelRegistryEntry
		var ctxWin, maxCtx sql.NullInt64
		var media, supportedLevels, officialPrice []byte
		if err := rows.Scan(&m.ID, &m.Platform, &m.DisplayName, &m.Family, &m.OwnedBy,
			&ctxWin, &maxCtx, &media, &m.IsReasoning,
			&supportedLevels, &m.DefaultReasoningLevel,
			&m.Enabled, &m.Retired,
			&m.IsDefaultChat, &m.IsDefaultTest, &m.UpstreamID, &m.Version, &m.Notes,
			&officialPrice, &m.PriceRowCount); err != nil {
			return nil, fmt.Errorf("scan model: %w", err)
		}
		if ctxWin.Valid {
			v := int(ctxWin.Int64)
			m.ContextWindow = &v
		}
		if maxCtx.Valid {
			v := int(maxCtx.Int64)
			m.MaxContextWindow = &v
		}
		if len(media) > 0 {
			_ = json.Unmarshal(media, &m.Media)
		}
		m.SupportedReasoningLevels = decodeSupportedReasoningLevels(supportedLevels)
		m.OfficialPrice = decodeOfficialPrice(officialPrice)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate models: %w", err)
	}
	return out, nil
}

func decodeOfficialPrice(raw []byte) *domain.ModelOfficialPrice {
	if len(raw) == 0 {
		return nil
	}
	var p domain.ModelOfficialPrice
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil
	}
	if p.IsEmpty() {
		return nil
	}
	return &p
}

func decodeSupportedReasoningLevels(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var levels []string
	if err := json.Unmarshal(raw, &levels); err != nil {
		return []string{}
	}
	return levels
}

func encodeSupportedReasoningLevels(levels []string) []byte {
	if levels == nil {
		levels = []string{}
	}
	b, err := json.Marshal(levels)
	if err != nil {
		return []byte("[]")
	}
	return b
}

func encodeOfficialPrice(p *domain.ModelOfficialPrice) []byte {
	if p == nil || p.IsEmpty() {
		return []byte("{}")
	}
	b, err := json.Marshal(p)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// UpsertModelRegistry（写入语义见 service 层）；created=false 表示更新。
func (r *channelRepository) UpsertModelRegistry(ctx context.Context, m *domain.ModelRegistryEntry, expectedVersion int64) (int64, error) {
	if m == nil || strings.TrimSpace(m.ID) == "" {
		return 0, fmt.Errorf("model id is required")
	}
	media, err := json.Marshal(m.Media)
	if err != nil {
		return 0, fmt.Errorf("marshal media: %w", err)
	}
	supportedLevels := encodeSupportedReasoningLevels(m.SupportedReasoningLevels)
	var ctxWin, maxCtx any
	if m.ContextWindow != nil {
		ctxWin = *m.ContextWindow
	}
	if m.MaxContextWindow != nil {
		maxCtx = *m.MaxContextWindow
	}

	var version int64
	// OfficialPrice == nil 表示请求未携带官方价（老客户端/局部更新），保留数据库原值；
	// 非 nil（含空对象 {}）才覆盖。这样旧脚本更新模型元信息时不会误清官方价。
	officialJSON := encodeOfficialPrice(m.OfficialPrice)
	hasOfficial := m.OfficialPrice != nil
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin upsert model: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	err = tx.QueryRowContext(ctx, `
		INSERT INTO models (id, platform, display_name, family, owned_by, context_window,
		                    max_context_window, media, is_reasoning,
		                    supported_reasoning_levels, default_reasoning_level,
		                    enabled, retired,
		                    is_default_chat, is_default_test, upstream_id, notes, official_price)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10::jsonb,$11,$12,$13,$14,$15,$16,$17,$18::jsonb)
		ON CONFLICT (id) DO UPDATE SET
		    platform = EXCLUDED.platform,
		    display_name = EXCLUDED.display_name,
		    family = EXCLUDED.family,
		    owned_by = EXCLUDED.owned_by,
		    context_window = EXCLUDED.context_window,
		    max_context_window = EXCLUDED.max_context_window,
		    media = EXCLUDED.media,
		    is_reasoning = EXCLUDED.is_reasoning,
		    supported_reasoning_levels = EXCLUDED.supported_reasoning_levels,
		    default_reasoning_level = EXCLUDED.default_reasoning_level,
		    enabled = EXCLUDED.enabled,
		    retired = EXCLUDED.retired,
		    is_default_chat = EXCLUDED.is_default_chat,
		    is_default_test = EXCLUDED.is_default_test,
		    upstream_id = EXCLUDED.upstream_id,
		    notes = EXCLUDED.notes,
		    official_price = CASE WHEN $20 THEN EXCLUDED.official_price ELSE models.official_price END,
		    version = models.version + 1,
		    updated_at = NOW()
		WHERE $19 = 0 OR models.version = $19
		RETURNING version`,
		m.ID, m.Platform, m.DisplayName, m.Family, m.OwnedBy, ctxWin, maxCtx, media,
		m.IsReasoning, supportedLevels, m.DefaultReasoningLevel,
		m.Enabled, m.Retired, m.IsDefaultChat, m.IsDefaultTest,
		m.UpstreamID, m.Notes, officialJSON, expectedVersion, hasOfficial).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errVersionConflict
	}
	if err != nil {
		return 0, fmt.Errorf("upsert model: %w", err)
	}

	// 官方价是 official 模式卖价的派生基准：模型保存后同步重算该模型所有 official 行的有效售价列，
	// 保证计费路径读取的价格列与官方价 × 倍率始终一致。
	if m.OfficialPrice != nil && !m.OfficialPrice.IsEmpty() {
		if _, err := tx.ExecContext(ctx, `
			UPDATE model_prices p
			SET billing_mode = COALESCE(NULLIF(o.official_price->>'billing_mode', ''), p.billing_mode),
			    currency = COALESCE(NULLIF(o.official_price->>'currency', ''), p.currency),
			    input_price = NULLIF(o.official_price->>'input_price', '')::numeric * p.price_multiplier,
			    output_price = NULLIF(o.official_price->>'output_price', '')::numeric * p.price_multiplier,
			    cache_write_price = NULLIF(o.official_price->>'cache_write_price', '')::numeric * p.price_multiplier,
			    cache_read_price = NULLIF(o.official_price->>'cache_read_price', '')::numeric * p.price_multiplier,
			    input_price_priority = NULLIF(o.official_price->>'input_price_priority', '')::numeric * p.price_multiplier,
			    output_price_priority = NULLIF(o.official_price->>'output_price_priority', '')::numeric * p.price_multiplier,
			    image_output_price = NULLIF(o.official_price->>'image_output_price', '')::numeric * p.price_multiplier,
			    per_request_price = NULLIF(o.official_price->>'per_request_price', '')::numeric * p.price_multiplier,
			    version = p.version + 1,
			    updated_at = NOW()
			FROM models o
			WHERE o.id = p.model_id AND p.model_id = $1 AND p.price_mode = 'official'`, m.ID); err != nil {
			return 0, fmt.Errorf("recompute official model prices: %w", err)
		}
	}
	// 清空官方价时，已有的 official 行降级为 manual（保留当前售价列，不改变客户扣费）。
	if m.OfficialPrice != nil && m.OfficialPrice.IsEmpty() {
		if _, err := tx.ExecContext(ctx, `
			UPDATE model_prices
			SET price_mode = 'manual', version = version + 1, updated_at = NOW()
			WHERE model_id = $1 AND price_mode = 'official'`, m.ID); err != nil {
			return 0, fmt.Errorf("downgrade official model prices: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit upsert model: %w", err)
	}
	return version, nil
}

// DeleteModelRegistry 删除模型主表行；model_aliases / model_prices 由外键 ON DELETE CASCADE 清理。
func (r *channelRepository) DeleteModelRegistry(ctx context.Context, modelID string) error {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return domain.ErrModelRegistryNotFound
	}
	result, err := r.db.ExecContext(ctx, `DELETE FROM models WHERE id = $1`, modelID)
	if err != nil {
		return fmt.Errorf("delete model registry: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrModelRegistryNotFound
	}
	return nil
}

// ModelRegistryReferences 返回仍在引用该模型的配置项，供删除前护栏使用。
func (r *channelRepository) ModelRegistryReferences(ctx context.Context, modelID string) ([]domain.ModelReference, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, nil
	}
	var refs []domain.ModelReference

	// 账号 model_mapping / compact_model_mapping：key 是请求模型，value 是上游模型。
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name FROM accounts
		WHERE deleted_at IS NULL
		  AND (
		    EXISTS (SELECT 1 FROM jsonb_each_text(coalesce(credentials->'model_mapping','{}'::jsonb)) e WHERE e.key = $1 OR e.value = $1)
		    OR EXISTS (SELECT 1 FROM jsonb_each_text(coalesce(credentials->'compact_model_mapping','{}'::jsonb)) e WHERE e.key = $1 OR e.value = $1)
		  )
		ORDER BY id`, modelID)
	if err != nil {
		return nil, fmt.Errorf("check account model mapping references: %w", err)
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan account model mapping reference: %w", err)
		}
		refs = append(refs, domain.ModelReference{Kind: "account_mapping", Ref: fmt.Sprintf("account #%d (%s)", id, name)})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	// 渠道 model_mapping：platform -> {source: target}
	rows, err = r.db.QueryContext(ctx, `
		SELECT id, name FROM channels
		WHERE EXISTS (
		  SELECT 1 FROM jsonb_each(coalesce(model_mapping,'{}'::jsonb)) p,
		                jsonb_each_text(CASE WHEN jsonb_typeof(p.value)='object' THEN p.value ELSE '{}'::jsonb END) e
		  WHERE e.key = $1 OR e.value = $1
		)
		ORDER BY id`, modelID)
	if err != nil {
		return nil, fmt.Errorf("check channel model mapping references: %w", err)
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan channel model mapping reference: %w", err)
		}
		refs = append(refs, domain.ModelReference{Kind: "channel_mapping", Ref: fmt.Sprintf("channel #%d (%s)", id, name)})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	// 渠道模型定价（models 数组，支持末尾通配符）
	rows, err = r.db.QueryContext(ctx, `
		SELECT c.id, c.name, p.models
		FROM channel_model_pricing p
		JOIN channels c ON c.id = p.channel_id
		ORDER BY c.id, p.id`)
	if err != nil {
		return nil, fmt.Errorf("check channel model pricing references: %w", err)
	}
	seenChannel := map[int64]struct{}{}
	for rows.Next() {
		var id int64
		var name string
		var modelsRaw []byte
		if err := rows.Scan(&id, &name, &modelsRaw); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan channel model pricing reference: %w", err)
		}
		var models []string
		if json.Unmarshal(modelsRaw, &models) != nil {
			continue
		}
		for _, m := range models {
			if matchedModelPattern(m, modelID) {
				if _, ok := seenChannel[id]; !ok {
					seenChannel[id] = struct{}{}
					refs = append(refs, domain.ModelReference{Kind: "channel_pricing", Ref: fmt.Sprintf("channel #%d (%s)", id, name)})
				}
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	// 分组路由 / 默认模型 / messages 调度映射
	rows, err = r.db.QueryContext(ctx, `
		SELECT id, name, coalesce(default_mapped_model,''), coalesce(model_routing,'{}'::jsonb), coalesce(messages_dispatch_model_config,'{}'::jsonb)
		FROM groups WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("check group model references: %w", err)
	}
	for rows.Next() {
		var id int64
		var name, defaultMapped string
		var routingRaw, dispatchRaw []byte
		if err := rows.Scan(&id, &name, &defaultMapped, &routingRaw, &dispatchRaw); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan group model reference: %w", err)
		}
		matched := strings.TrimSpace(defaultMapped) == modelID
		if !matched {
			var routing map[string][]int64
			if json.Unmarshal(routingRaw, &routing) == nil {
				for pattern := range routing {
					if matchedModelPattern(pattern, modelID) {
						matched = true
						break
					}
				}
			}
		}
		if !matched {
			var dispatch domain.OpenAIMessagesDispatchModelConfig
			if json.Unmarshal(dispatchRaw, &dispatch) == nil {
				for _, v := range []string{dispatch.OpusMappedModel, dispatch.SonnetMappedModel, dispatch.HaikuMappedModel} {
					if strings.TrimSpace(v) == modelID {
						matched = true
						break
					}
				}
				if !matched {
					for k, v := range dispatch.ExactModelMappings {
						if strings.TrimSpace(k) == modelID || strings.TrimSpace(v) == modelID {
							matched = true
							break
						}
					}
				}
			}
		}
		if matched {
			refs = append(refs, domain.ModelReference{Kind: "group_routing", Ref: fmt.Sprintf("group #%d (%s)", id, name)})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	// 定时诊断计划
	rows, err = r.db.QueryContext(ctx, `
		SELECT plan.id, plan.account_id FROM scheduled_test_plans plan
		WHERE plan.model_id = $1 ORDER BY plan.id`, modelID)
	if err != nil {
		return nil, fmt.Errorf("check scheduled test plan references: %w", err)
	}
	for rows.Next() {
		var planID, accountID int64
		if err := rows.Scan(&planID, &accountID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan scheduled test plan reference: %w", err)
		}
		refs = append(refs, domain.ModelReference{Kind: "scheduled_test", Ref: fmt.Sprintf("scheduled test plan #%d (account #%d)", planID, accountID)})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	return refs, nil
}

// matchedModelPattern 判断模型模式（精确或末尾 * 通配符，大小写不敏感）是否命中 modelID。
func matchedModelPattern(pattern, modelID string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	modelID = strings.ToLower(strings.TrimSpace(modelID))
	if pattern == "" || modelID == "" {
		return false
	}
	if pattern == modelID {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(modelID, strings.TrimSuffix(pattern, "*"))
	}
	return false
}

// GetModelReasoningConfig 返回模型注册表里的推理档位配置；未登记时返回 (nil, nil)。
func (r *channelRepository) GetModelReasoningConfig(ctx context.Context, modelID string) (*domain.ModelReasoningConfig, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, nil
	}
	var cfg domain.ModelReasoningConfig
	var supported []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT id, supported_reasoning_levels, default_reasoning_level
		FROM models WHERE id = $1`, modelID).
		Scan(&cfg.ModelID, &supported, &cfg.DefaultReasoningLevel)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get model reasoning config %s: %w", modelID, err)
	}
	cfg.SupportedReasoningLevels = decodeSupportedReasoningLevels(supported)
	return &cfg, nil
}

// ListModelAliases 返回某模型的别名。
func (r *channelRepository) ListModelAliases(ctx context.Context, modelID string) ([]domain.ModelAliasEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT alias, platform, model_id, kind FROM model_aliases
		WHERE model_id = $1 ORDER BY kind, alias`, modelID)
	if err != nil {
		return nil, fmt.Errorf("list aliases: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.ModelAliasEntry
	for rows.Next() {
		var a domain.ModelAliasEntry
		if err := rows.Scan(&a.Alias, &a.Platform, &a.ModelID, &a.Kind); err != nil {
			return nil, fmt.Errorf("scan alias: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LookupModelAliasTarget 返回别名（kind=alias）指向的目标模型 ID；未命中返回 "", nil。
func (r *channelRepository) LookupModelAliasTarget(ctx context.Context, alias string) (string, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return "", nil
	}
	var target string
	err := r.db.QueryRowContext(ctx, `
		SELECT model_id FROM model_aliases
		WHERE alias = $1 AND kind = 'alias'
		ORDER BY platform = '' ASC, platform
		LIMIT 1`, alias).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("lookup model alias %s: %w", alias, err)
	}
	return target, nil
}

// AliasConflict 报告该 alias 是否已指向别的模型。
func (r *channelRepository) AliasConflict(ctx context.Context, alias, platform, modelID string) (string, error) {
	var existing string
	err := r.db.QueryRowContext(ctx, `
		SELECT model_id FROM model_aliases WHERE alias = $1 AND platform = $2`,
		strings.TrimSpace(alias), strings.TrimSpace(platform)).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("check alias: %w", err)
	}
	if existing != modelID {
		return existing, nil
	}
	return "", nil
}

// ReplaceModelAliases 用给定集合替换该模型的别名（只动本模型的别名）。
func (r *channelRepository) ReplaceModelAliases(ctx context.Context, modelID string, aliases []domain.ModelAliasEntry) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM model_aliases WHERE model_id = $1`, modelID); err != nil {
		return fmt.Errorf("clear aliases: %w", err)
	}
	for _, a := range aliases {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO model_aliases (alias, platform, model_id, kind)
			VALUES ($1,$2,$3,$4)
			ON CONFLICT (alias, platform) DO UPDATE SET model_id = EXCLUDED.model_id, kind = EXCLUDED.kind`,
			strings.TrimSpace(a.Alias), strings.TrimSpace(a.Platform), modelID, a.Kind); err != nil {
			return fmt.Errorf("insert alias: %w", err)
		}
	}
	return tx.Commit()
}

// UpsertModelPrice 写入一条价格行（group_id 为空 = 平台默认价）。
func (r *channelRepository) UpsertModelPrice(ctx context.Context, row *domain.ModelPriceRow) error {
	if row == nil || strings.TrimSpace(row.ModelID) == "" {
		return fmt.Errorf("model id is required")
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, cost_id,
		                          fx_rate, markup_pct, input_price, output_price, cache_write_price,
		                          cache_read_price, input_price_priority, output_price_priority,
		                          image_output_price, per_request_price, context_tiers, image_tiers, enabled,
		                          price_mode, price_multiplier)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,COALESCE($17::jsonb,'[]'::jsonb),COALESCE($18::jsonb,'[]'::jsonb),$19,$20,$21)
		ON CONFLICT (model_id, group_id) WHERE group_id IS NOT NULL DO UPDATE SET
		    billing_mode = EXCLUDED.billing_mode, currency = EXCLUDED.currency,
		    fx_mode = EXCLUDED.fx_mode, cost_id = EXCLUDED.cost_id, fx_rate = EXCLUDED.fx_rate,
		    markup_pct = EXCLUDED.markup_pct, input_price = EXCLUDED.input_price,
		    output_price = EXCLUDED.output_price, cache_write_price = EXCLUDED.cache_write_price,
		    cache_read_price = EXCLUDED.cache_read_price,
		    input_price_priority = EXCLUDED.input_price_priority,
		    output_price_priority = EXCLUDED.output_price_priority,
		    image_output_price = EXCLUDED.image_output_price,
		    per_request_price = EXCLUDED.per_request_price,
		    context_tiers = COALESCE($17::jsonb, model_prices.context_tiers),
		    image_tiers = COALESCE($18::jsonb, model_prices.image_tiers),
		    price_mode = EXCLUDED.price_mode, price_multiplier = EXCLUDED.price_multiplier,
		    enabled = EXCLUDED.enabled, version = model_prices.version + 1, updated_at = NOW()`,
		row.ModelID, row.GroupID, row.BillingMode, row.Currency, row.FxMode, row.CostID,
		row.FxRate, row.MarkupPct, row.InputPrice, row.OutputPrice, row.CacheWritePrice,
		row.CacheReadPrice, row.InputPricePriority, row.OutputPricePriority,
		row.ImageOutputPrice, row.PerRequestPrice, nullableJSON(row.ContextTiers), nullableJSON(row.ImageTiers),
		row.Enabled, normalizePriceMode(row.PriceMode), normalizePriceMultiplier(row.PriceMultiplier))
	if err != nil {
		// 默认价（group_id 为空）走部分唯一索引，单独处理
		if strings.Contains(err.Error(), "model_prices_one_default_per_model") {
			_, err = r.db.ExecContext(ctx, `
				UPDATE model_prices SET billing_mode = $2, currency = $3, fx_mode = $4, cost_id = $5,
				    fx_rate = $6, markup_pct = $7, input_price = $8, output_price = $9,
				    cache_write_price = $10, cache_read_price = $11, input_price_priority = $12,
				    output_price_priority = $13, image_output_price = $14, per_request_price = $15,
				    context_tiers = COALESCE($16::jsonb, context_tiers), image_tiers = COALESCE($17::jsonb, image_tiers),
				    price_mode = $19, price_multiplier = $20,
				    enabled = $18, version = version + 1, updated_at = NOW()
				WHERE model_id = $1 AND group_id IS NULL`,
				row.ModelID, row.BillingMode, row.Currency, row.FxMode, row.CostID, row.FxRate,
				row.MarkupPct, row.InputPrice, row.OutputPrice, row.CacheWritePrice, row.CacheReadPrice,
				row.InputPricePriority, row.OutputPricePriority, row.ImageOutputPrice,
				row.PerRequestPrice, nullableJSON(row.ContextTiers), nullableJSON(row.ImageTiers), row.Enabled,
				normalizePriceMode(row.PriceMode), normalizePriceMultiplier(row.PriceMultiplier))
		}
		if err != nil {
			return fmt.Errorf("upsert model price: %w", err)
		}
	}
	return nil
}

func normalizePriceMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "official") {
		return "official"
	}
	return "manual"
}

func normalizePriceMultiplier(v float64) float64 {
	if v <= 0 {
		return 1
	}
	return v
}

// DeleteModelPrice 删除一条价格行（groupID 为空表示默认价）。
func (r *channelRepository) DeleteModelPrice(ctx context.Context, modelID string, groupID *int64) error {
	if groupID == nil {
		_, err := r.db.ExecContext(ctx, `DELETE FROM model_prices WHERE model_id = $1 AND group_id IS NULL`, modelID)
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM model_prices WHERE model_id = $1 AND group_id = $2`, modelID, *groupID)
	return err
}

var errVersionConflict = errors.New("version conflict")

// nullableJSON 供价格行 upsert 保留已有分层配置：未携带（nil/空）时传 NULL，
// INSERT 端 COALESCE 成空数组、冲突更新端 COALESCE 保留 model_prices 原值，
// 避免后台只改售价时把 context_tiers / image_tiers 清空。
func nullableJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

// ListModelPrices 返回某模型的全部价格行（默认价 + 各组价）。
func (r *channelRepository) ListModelPrices(ctx context.Context, modelID string) ([]domain.ModelPriceRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, model_id, group_id, billing_mode, currency, fx_mode, cost_id, fx_rate, markup_pct,
		       input_price, output_price, cache_write_price, cache_read_price,
		       input_price_priority, output_price_priority, image_output_price, per_request_price,
		       context_tiers, image_tiers, enabled, version, price_mode, price_multiplier
		FROM model_prices WHERE model_id = $1
		ORDER BY group_id NULLS FIRST`, modelID)
	if err != nil {
		return nil, fmt.Errorf("list model prices: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.ModelPriceRow
	for rows.Next() {
		var row domain.ModelPriceRow
		var group sql.NullInt64
		if err := rows.Scan(&row.ID, &row.ModelID, &group, &row.BillingMode, &row.Currency, &row.FxMode,
			&row.CostID, &row.FxRate, &row.MarkupPct, &row.InputPrice, &row.OutputPrice,
			&row.CacheWritePrice, &row.CacheReadPrice, &row.InputPricePriority, &row.OutputPricePriority,
			&row.ImageOutputPrice, &row.PerRequestPrice, &row.ContextTiers, &row.ImageTiers,
			&row.Enabled, &row.Version, &row.PriceMode, &row.PriceMultiplier); err != nil {
			return nil, fmt.Errorf("scan model price: %w", err)
		}
		if group.Valid {
			v := group.Int64
			row.GroupID = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListPricedModelsWithoutSupply 返回有启用价格、但没有任何 active+schedulable 账号
// 在 model_mapping 中声明的模型。platform 为空的 price-only 兼容 id 不返回（它们本就不直接供给）。
func (r *channelRepository) ListPricedModelsWithoutSupply(ctx context.Context) ([]domain.SupplyGapRow, error) {
	rows, err := r.db.QueryContext(ctx, `
		WITH priced AS (
			SELECT DISTINCT model_id FROM model_prices WHERE enabled
		),
		supplied AS (
			SELECT DISTINCT k AS model_id
			FROM accounts a, jsonb_object_keys(coalesce(a.credentials->'model_mapping','{}'::jsonb)) k
			WHERE a.deleted_at IS NULL AND a.status = 'active' AND a.schedulable
		)
		SELECT m.id, m.platform,
		       EXISTS(SELECT 1 FROM model_aliases a WHERE a.model_id = m.id) AS alias_target,
		       to_char((SELECT max(u.created_at) FROM usage_logs u WHERE u.model = m.id), 'YYYY-MM-DD') AS last_used
		FROM models m
		JOIN priced p ON p.model_id = m.id
		LEFT JOIN supplied s ON s.model_id = m.id
		WHERE s.model_id IS NULL
		  AND trim(coalesce(m.platform,'')) <> ''
		  AND m.enabled AND NOT m.retired
		ORDER BY m.platform, m.id`)
	if err != nil {
		return nil, fmt.Errorf("list priced models without supply: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.SupplyGapRow
	for rows.Next() {
		var row domain.SupplyGapRow
		var lastUsed sql.NullString
		if err := rows.Scan(&row.ModelID, &row.Platform, &row.AliasTarget, &lastUsed); err != nil {
			return nil, fmt.Errorf("scan supply gap: %w", err)
		}
		if lastUsed.Valid {
			v := lastUsed.String
			row.LastUsedAt = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListAllModelPrices 返回全部价格行（默认价 + 分组价），附带模型与分组元信息。
// search 非空时按模型 id / 显示名 / 分组名做大小写不敏感子串过滤。
func (r *channelRepository) ListAllModelPrices(ctx context.Context, search string, groupID *int64) ([]domain.ModelPriceListItem, error) {
	args := []any{}
	conds := []string{"1=1"}
	if q := strings.TrimSpace(search); q != "" {
		args = append(args, "%"+q+"%")
		conds = append(conds, fmt.Sprintf("(p.model_id ILIKE $%d OR m.display_name ILIKE $%d OR COALESCE(g.name, '') ILIKE $%d)", len(args), len(args), len(args)))
	}
	if groupID != nil && *groupID > 0 {
		args = append(args, *groupID)
		conds = append(conds, fmt.Sprintf("p.group_id = $%d", len(args)))
	}
	where := strings.Join(conds, " AND ")
	query := `
		SELECT p.id, p.model_id, p.group_id, p.billing_mode, p.currency, p.fx_mode, p.cost_id,
		       p.fx_rate, p.markup_pct, p.input_price, p.output_price, p.cache_write_price,
		       p.cache_read_price, p.input_price_priority, p.output_price_priority,
		       p.image_output_price, p.per_request_price, p.context_tiers, p.image_tiers,
		       p.enabled, p.version, p.price_mode, p.price_multiplier,
		       COALESCE(g.name, ''), m.platform, m.display_name, m.family, m.enabled, m.retired,
		       m.context_window, m.official_price
		FROM model_prices p
		JOIN models m ON m.id = p.model_id
		LEFT JOIN groups g ON g.id = p.group_id
		WHERE ` + where + `
		ORDER BY m.platform, p.model_id, p.group_id NULLS FIRST`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list all model prices: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.ModelPriceListItem
	for rows.Next() {
		var item domain.ModelPriceListItem
		var group sql.NullInt64
		var ctxWin sql.NullInt64
		var officialPrice []byte
		if err := rows.Scan(
			&item.ID, &item.ModelID, &group, &item.BillingMode, &item.Currency, &item.FxMode, &item.CostID,
			&item.FxRate, &item.MarkupPct, &item.InputPrice, &item.OutputPrice, &item.CacheWritePrice,
			&item.CacheReadPrice, &item.InputPricePriority, &item.OutputPricePriority,
			&item.ImageOutputPrice, &item.PerRequestPrice, &item.ContextTiers, &item.ImageTiers,
			&item.Enabled, &item.Version, &item.PriceMode, &item.PriceMultiplier,
			&item.GroupName, &item.ModelPlatform, &item.ModelDisplay, &item.ModelFamily,
			&item.ModelEnabled, &item.ModelRetired, &ctxWin, &officialPrice,
		); err != nil {
			return nil, fmt.Errorf("scan model price item: %w", err)
		}
		if group.Valid {
			v := group.Int64
			item.GroupID = &v
		}
		if ctxWin.Valid {
			v := int(ctxWin.Int64)
			item.ModelContextWin = &v
		}
		item.ModelOfficialPrice = decodeOfficialPrice(officialPrice)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model prices: %w", err)
	}
	return out, nil
}

// ListGroupModelPriceStats 汇总各组在 model_prices 里的专属价行（分组列表"售价来源"展示用）。
func (r *channelRepository) ListGroupModelPriceStats(ctx context.Context, groupIDs []int64) (map[int64]domain.GroupModelPriceStat, error) {
	out := make(map[int64]domain.GroupModelPriceStat, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.group_id, p.model_id, p.input_price, p.output_price, p.currency, p.fx_mode,
		       p.price_mode, p.price_multiplier
		FROM model_prices p
		WHERE p.group_id = ANY($1) AND p.enabled
		ORDER BY p.group_id, p.model_id`, pq.Array(groupIDs))
	if err != nil {
		return nil, fmt.Errorf("list group model price stats: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var groupID int64
		var modelID, currency, fxMode, priceMode string
		var priceMultiplier float64
		var inputPrice, outputPrice *float64
		if err := rows.Scan(&groupID, &modelID, &inputPrice, &outputPrice, &currency, &fxMode, &priceMode, &priceMultiplier); err != nil {
			return nil, fmt.Errorf("scan group model price stat: %w", err)
		}
		stat := out[groupID]
		stat.GroupID = groupID
		stat.Count++
		if len(stat.SampleModels) < 3 {
			stat.SampleModels = append(stat.SampleModels, modelID)
		}
		if stat.ExampleModel == "" && inputPrice != nil {
			stat.ExampleModel = modelID
			stat.ExampleInput = inputPrice
			stat.ExampleOutput = outputPrice
			stat.ExampleCurrency = currency
			stat.ExampleFxMode = fxMode
			stat.ExamplePriceMode = priceMode
			stat.ExampleMultiplier = priceMultiplier
		}
		out[groupID] = stat
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate group model price stats: %w", err)
	}
	return out, nil
}
