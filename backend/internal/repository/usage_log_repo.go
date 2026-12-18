package repository

import (
	"database/sql"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/ports"
	"strings"
	"sync"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	gocache "github.com/patrickmn/go-cache"
)

const rawUsageLogModelColumn = "model"

// rawUsageLogModelColumn preserves the exact stored usage_logs.model semantics for direct filters.
// Historical rows may contain upstream/billing model values, while newer rows store requested_model.
// Requested/upstream/mapping analytics must use resolveModelDimensionExpression instead.

// usageLogSuccessFilterUL 用于把"失败请求 usage log"（tokens=0、cost=0、不计费的占位记录）
// 从统计性聚合中排除，避免污染 Dashboard / 用量拆分等指标。
//
// schema 中没有 success bool 列；新增列要做迁移，风险大；这里用 actual_cost > 0 作为代理：
// 任何成功落账的请求都会产生 actual_cost（包括 token 计费、纯图片 token 计费、按次/按图计费），
// 反之 failed-request usage log 的 actual_cost 为 0。
// 早期版本用 4 项 token 和 > 0 判定会把"按次/按图计费"与"image_output_tokens 独立计费"的纯图片
// 请求误判为失败，导致这部分请求从用量统计里消失，故改用 actual_cost。
// 配合 `FROM usage_logs ul` JOIN 查询使用。
const usageLogSuccessFilterUL = "ul.actual_cost > 0"

// usageLogEffectivePlatformExpr 用于按"有效平台"维度聚合 usage_logs：
// 优先取请求实际走的分组 platform，若分组未设置 platform 再 fallback 到 account.platform。
// 配套要求查询里 LEFT JOIN groups g ON g.id = ul.group_id 与 LEFT JOIN accounts a ON a.id = ul.account_id。
const usageLogEffectivePlatformExpr = "COALESCE(NULLIF(g.platform,''), a.platform)"

// usageLogAccountCostExpr 是账号口径成本（上游成本统计）的统一 SQL 表达式。
// P0 起每次结算都会独立记录采购成本快照 purchase_cost；有快照时换算到售价币种后使用采购成本层结果，
// 历史行/缺少报价或缺少汇率无法换算的行回退旧公式，保证口径切换不影响存量统计。
const usageLogAccountCostExpr = `CASE
	WHEN purchase_cost IS NOT NULL AND (purchase_currency IS NULL OR pricing_currency IS NULL OR UPPER(purchase_currency) = UPPER(pricing_currency)) THEN purchase_cost
	WHEN purchase_cost IS NOT NULL AND UPPER(pricing_currency) = 'CNY' AND UPPER(purchase_currency) = 'USD' AND purchase_fx_rate > 0 THEN purchase_cost * purchase_fx_rate
	WHEN purchase_cost IS NOT NULL AND UPPER(pricing_currency) = 'USD' AND UPPER(purchase_currency) = 'CNY' AND purchase_fx_rate > 0 THEN purchase_cost / purchase_fx_rate
	ELSE COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)
END`

// usageLogAccountCostExprUL 是 usage_logs ul 别名场景下的账号成本表达式。
const usageLogAccountCostExprUL = `CASE
	WHEN ul.purchase_cost IS NOT NULL AND (ul.purchase_currency IS NULL OR ul.pricing_currency IS NULL OR UPPER(ul.purchase_currency) = UPPER(ul.pricing_currency)) THEN ul.purchase_cost
	WHEN ul.purchase_cost IS NOT NULL AND UPPER(ul.pricing_currency) = 'CNY' AND UPPER(ul.purchase_currency) = 'USD' AND ul.purchase_fx_rate > 0 THEN ul.purchase_cost * ul.purchase_fx_rate
	WHEN ul.purchase_cost IS NOT NULL AND UPPER(ul.pricing_currency) = 'USD' AND UPPER(ul.purchase_currency) = 'CNY' AND ul.purchase_fx_rate > 0 THEN ul.purchase_cost / ul.purchase_fx_rate
	ELSE COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)
END`

// dateFormatWhitelist 将 granularity 参数映射为 PostgreSQL TO_CHAR 格式字符串，防止外部输入直接拼入 SQL
var dateFormatWhitelist = map[string]string{
	"hour":  "YYYY-MM-DD HH24:00",
	"day":   "YYYY-MM-DD",
	"week":  "IYYY-IW",
	"month": "YYYY-MM",
}

// safeDateFormat 根据白名单获取 dateFormat，未匹配时返回默认值
func safeDateFormat(granularity string) string {
	if f, ok := dateFormatWhitelist[granularity]; ok {
		return f
	}
	return "YYYY-MM-DD"
}

// appendRawUsageLogModelWhereCondition keeps direct model filters on the raw model column for backward
// compatibility with historical rows. Requested/upstream analytics must use
// resolveModelDimensionExpression instead.
func appendRawUsageLogModelWhereCondition(conditions []string, args []any, model string) ([]string, []any) {
	if strings.TrimSpace(model) == "" {
		return conditions, args
	}
	conditions = append(conditions, fmt.Sprintf("%s = $%d", rawUsageLogModelColumn, len(args)+1))
	args = append(args, model)
	return conditions, args
}

func appendUsageLogBillingModeWhereCondition(conditions []string, args []any, billingMode string) ([]string, []any) {
	return appendUsageLogBillingModeWhereConditionWithAlias(conditions, args, billingMode, "")
}

func appendUsageLogBillingModeWhereConditionWithAlias(conditions []string, args []any, billingMode string, alias string) ([]string, []any) {
	mode := strings.TrimSpace(billingMode)
	if mode == "" {
		return conditions, args
	}
	column := func(name string) string {
		if alias == "" {
			return name
		}
		return alias + "." + name
	}
	placeholder := fmt.Sprintf("$%d", len(args)+1)
	switch domain.BillingMode(mode) {
	case domain.BillingModeImage:
		conditions = append(conditions, fmt.Sprintf("(%s = %s OR COALESCE(%s, 0) > 0)", column("billing_mode"), placeholder, column("image_count")))
	case domain.BillingModeToken:
		conditions = append(conditions, fmt.Sprintf("(%s = %s OR ((%s IS NULL OR %s = '') AND COALESCE(%s, 0) <= 0))", column("billing_mode"), placeholder, column("billing_mode"), column("billing_mode"), column("image_count")))
	default:
		conditions = append(conditions, fmt.Sprintf("%s = %s", column("billing_mode"), placeholder))
	}
	args = append(args, mode)
	return conditions, args
}

func appendUsageLogBillingModeQueryFilter(query string, args []any, billingMode string, alias string) (string, []any) {
	conditions, args := appendUsageLogBillingModeWhereConditionWithAlias(nil, args, billingMode, alias)
	if len(conditions) == 0 {
		return query, args
	}
	return query + " AND " + conditions[0], args
}

func appendUsageLogModelWhereCondition(conditions []string, args []any, model string, source string) ([]string, []any) {
	if strings.TrimSpace(source) == "" {
		return appendRawUsageLogModelWhereCondition(conditions, args, model)
	}
	if strings.TrimSpace(model) == "" {
		return conditions, args
	}
	conditions = append(conditions, fmt.Sprintf("%s = $%d", resolveModelDimensionExpression(source), len(args)+1))
	args = append(args, model)
	return conditions, args
}

// appendRawUsageLogModelQueryFilter keeps direct model filters on the raw model column for backward
// compatibility with historical rows. Requested/upstream analytics must use
// resolveModelDimensionExpression instead.
func appendRawUsageLogModelQueryFilter(query string, args []any, model string) (string, []any) {
	if strings.TrimSpace(model) == "" {
		return query, args
	}
	query += fmt.Sprintf(" AND %s = $%d", rawUsageLogModelColumn, len(args)+1)
	args = append(args, model)
	return query, args
}

func appendUsageLogModelQueryFilter(query string, args []any, model string, source string) (string, []any) {
	if strings.TrimSpace(source) == "" {
		return appendRawUsageLogModelQueryFilter(query, args, model)
	}
	if strings.TrimSpace(model) == "" {
		return query, args
	}
	query += fmt.Sprintf(" AND %s = $%d", resolveModelDimensionExpression(source), len(args)+1)
	args = append(args, model)
	return query, args
}

type usageLogRepository struct {
	client *dbent.Client
	sql    sqlExecutor
	db     *sql.DB

	createBatchOnce     sync.Once
	createBatchCh       chan usageLogCreateRequest
	bestEffortBatchOnce sync.Once
	bestEffortBatchCh   chan usageLogBestEffortRequest
	bestEffortRecent    *gocache.Cache
}

func NewUsageLogRepository(client *dbent.Client, sqlDB *sql.DB) ports.UsageLogRepository {
	return newUsageLogRepositoryWithSQL(client, sqlDB)
}

func newUsageLogRepositoryWithSQL(client *dbent.Client, sqlq sqlExecutor) *usageLogRepository {
	// 使用 scanSingleRow 替代 QueryRowContext，保证 ent.Tx 作为 sqlExecutor 可用。
	repo := &usageLogRepository{client: client, sql: sqlq}
	if db, ok := sqlq.(*sql.DB); ok {
		repo.db = db
	}
	repo.bestEffortRecent = gocache.New(usageLogBestEffortRecentTTL, time.Minute)
	return repo
}

func buildWhere(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}
	return "WHERE " + strings.Join(conditions, " AND ")
}

func appendRequestTypeOrStreamWhereCondition(conditions []string, args []any, requestType *int16, stream *bool) ([]string, []any) {
	if requestType != nil {
		condition, conditionArgs := buildRequestTypeFilterCondition(len(args)+1, *requestType)
		conditions = append(conditions, condition)
		args = append(args, conditionArgs...)
		return conditions, args
	}
	if stream != nil {
		conditions = append(conditions, fmt.Sprintf("stream = $%d", len(args)+1))
		args = append(args, *stream)
	}
	return conditions, args
}

func appendRequestTypeOrStreamQueryFilter(query string, args []any, requestType *int16, stream *bool) (string, []any) {
	if requestType != nil {
		condition, conditionArgs := buildRequestTypeFilterCondition(len(args)+1, *requestType)
		query += " AND " + condition
		args = append(args, conditionArgs...)
		return query, args
	}
	if stream != nil {
		query += fmt.Sprintf(" AND stream = $%d", len(args)+1)
		args = append(args, *stream)
	}
	return query, args
}

// buildRequestTypeFilterCondition 在 request_type 过滤时兼容 legacy 字段，避免历史数据漏查。
func buildRequestTypeFilterCondition(startArgIndex int, requestType int16) (string, []any) {
	return buildRequestTypeFilterConditionWithColumns(startArgIndex, requestType, "request_type", "stream", "openai_ws_mode")
}

func buildRequestTypeFilterConditionWithColumns(startArgIndex int, requestType int16, requestTypeColumn, streamColumn, openAIWSModeColumn string) (string, []any) {
	normalized := domain.RequestTypeFromInt16(requestType)
	requestTypeArg := int16(normalized)
	requestTypeColumn = strings.TrimSpace(requestTypeColumn)
	if requestTypeColumn == "" {
		requestTypeColumn = "request_type"
	}
	streamColumn = strings.TrimSpace(streamColumn)
	if streamColumn == "" {
		streamColumn = "stream"
	}
	openAIWSModeColumn = strings.TrimSpace(openAIWSModeColumn)
	switch normalized {
	case domain.RequestTypeSync:
		legacy := fmt.Sprintf("%s = %d AND %s = FALSE", requestTypeColumn, int16(domain.RequestTypeUnknown), streamColumn)
		if openAIWSModeColumn != "" {
			legacy += fmt.Sprintf(" AND %s = FALSE", openAIWSModeColumn)
		}
		return fmt.Sprintf("(%s = $%d OR (%s))", requestTypeColumn, startArgIndex, legacy), []any{requestTypeArg}
	case domain.RequestTypeStream:
		legacy := fmt.Sprintf("%s = %d AND %s = TRUE", requestTypeColumn, int16(domain.RequestTypeUnknown), streamColumn)
		if openAIWSModeColumn != "" {
			legacy += fmt.Sprintf(" AND %s = FALSE", openAIWSModeColumn)
		}
		return fmt.Sprintf("(%s = $%d OR (%s))", requestTypeColumn, startArgIndex, legacy), []any{requestTypeArg}
	case domain.RequestTypeWSV2:
		if openAIWSModeColumn == "" {
			return fmt.Sprintf("%s = $%d", requestTypeColumn, startArgIndex), []any{requestTypeArg}
		}
		return fmt.Sprintf("(%s = $%d OR (%s = %d AND %s = TRUE))", requestTypeColumn, startArgIndex, requestTypeColumn, int16(domain.RequestTypeUnknown), openAIWSModeColumn), []any{requestTypeArg}
	default:
		return fmt.Sprintf("%s = $%d", requestTypeColumn, startArgIndex), []any{requestTypeArg}
	}
}

// buildRequestTypeFilterConditionWithAlias keeps trend queries compatible with
// the shared column-aware filter while allowing callers to pass a SQL alias.
func buildRequestTypeFilterConditionWithAlias(startArgIndex int, requestType int16, alias string) (string, []any) {
	prefix := ""
	if alias = strings.TrimSpace(alias); alias != "" {
		prefix = alias + "."
	}
	return buildRequestTypeFilterConditionWithColumns(
		startArgIndex,
		requestType,
		prefix+"request_type",
		prefix+"stream",
		prefix+"openai_ws_mode",
	)
}
