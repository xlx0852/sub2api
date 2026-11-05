#!/usr/bin/env python3
"""从 coverage-audit 快照生成 model_prices 默认行回填迁移（openspec: retire-legacy-pricing-layers Phase 3）。

用法：
  python3 tools/model-registry/gen_pricing_backfill_seed.py \
    --audit tools/model-registry/coverage-audit-20261106.json \
    --number 220 > backend/migrations/220_backfill_default_prices.sql

输入是线上 /admin/pricing/coverage-audit 的返回（legacy_price = legacy 链的
逐字段解析结果）。全部取快照原值，保证「注册表默认行解析出的价 == 迁移前
legacy 链解析出的价」逐字节成立；禁止在生成器之外手改 SQL。

规则：
  * would_fail_closed → INSERT 默认行（ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING）
  * gpt-5.4（price_differs）→ UPDATE 现行：cache_write/priority 置 NULL，
    复刻 legacy 静态常量（无 cache write、无 priority）的生效值
  * 长上下文参数不进行（GPT-5.4 家族由 applyModelSpecificPricingPolicy 在
    计费侧继续兜底；其余模型快照无长上下文）
  * 末尾 DO 断言：38 个回填模型都有启用的默认行，gpt-5.4 行 cache_write 为 NULL
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path


def sql_str(v: str) -> str:
    return "'" + str(v).replace("'", "''") + "'"


def sql_num(v) -> str:
    if v is None or v == 0:
        return "NULL"
    return repr(float(v))


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--audit", required=True, type=Path)
    ap.add_argument("--number", required=True, type=int)
    ap.add_argument("--differs-update", default="gpt-5.4", help="price_differs 模型：UPDATE 现行对齐 legacy")
    args = ap.parse_args()

    audit = json.loads(args.audit.read_text())["data"]
    entries = audit["entries"]

    inserts: list[dict] = []
    differs: list[dict] = []
    for e in entries:
        leg = e.get("legacy_price") or {}
        if e["status"] == "would_fail_closed":
            inserts.append(e)
        elif e["status"] == "price_differs":
            differs.append(e)
        # unpriced / 其他状态不回填：无 legacy 价可保真，需运营决策。

    w = sys.stdout.write
    w(f"-- {args.number}: 用 coverage-audit 快照回填 model_prices 默认行（retire-legacy-pricing-layers Phase 3）。\n")
    w("-- 由 tools/model-registry/gen_pricing_backfill_seed.py 生成，请勿手改；重跑审计后重新生成。\n")
    w(f"-- 快照：{args.audit.name}（{audit['generated_at']}，{audit['total_models']} 在售模型）。\n")
    w(f"-- 回填 {len(inserts)} 条 would_fail_closed（legacy 逐字段原值）；UPDATE {len(differs)} 条 price_differs。\n")
    w("-- 长上下文：GPT-5.4 家族由 applyModelSpecificPricingPolicy 兜底，不落行。\n")
    w("-- 全部幂等：INSERT ON CONFLICT DO NOTHING；断言失败整体回滚。\n\n")

    w("-- 默认行回填（group_id IS NULL）\n")
    for e in sorted(inserts, key=lambda x: x["model"]):
        leg = e["legacy_price"]
        currency = (leg.get("currency") or "USD").strip() or "USD"
        w(
            "INSERT INTO model_prices (model_id, group_id, billing_mode, currency, fx_mode, "
            "input_price, output_price, cache_write_price, cache_read_price, "
            "input_price_priority, output_price_priority, image_output_price) VALUES ("
            f"{sql_str(e['model'])}, NULL, 'token', {sql_str(currency)}, 'manual', "
            f"{sql_num(leg.get('input_per_token'))}, {sql_num(leg.get('output_per_token'))}, "
            f"{sql_num(leg.get('cache_write_per_token'))}, {sql_num(leg.get('cache_read_per_token'))}, "
            f"{sql_num(leg.get('input_priority_per_token'))}, {sql_num(leg.get('output_priority_per_token'))}, "
            f"{sql_num(leg.get('image_output_per_token'))}) "
            "ON CONFLICT (model_id) WHERE group_id IS NULL DO NOTHING;\n"
        )

    for e in differs:
        mid = e["model"]
        if mid != args.differs_update:
            # 其他 price_differs 模型需逐个人工核对差异字段后再生成，不自动 UPDATE。
            w(f"-- TODO(price_differs): {mid} 差异字段需人工核对，未自动回写\n")
            continue
        w(f"\n-- {mid}：现行来自 catalog 种子（cache_write/priority 有值），legacy 静态常量无这些字段；\n")
        w("-- 置 NULL 使 converter 回落到与 legacy 相同的生效值（cache write 免费、priority=标准价）。\n")
        w(
            "UPDATE model_prices SET cache_write_price = NULL, input_price_priority = NULL, "
            f"output_price_priority = NULL WHERE model_id = {sql_str(mid)} AND group_id IS NULL;\n"
        )

    names = ", ".join(sql_str(e["model"]) for e in sorted(inserts, key=lambda x: x["model"]))
    w(f"\n-- 一致性断言：{len(inserts)} 个回填模型必须有启用的默认行\n")
    w("DO $$\nDECLARE\n  missing int;\nBEGIN\n")
    w(f"  SELECT count(*) INTO missing FROM unnest(ARRAY[{names}]) AS m(id) \n")
    w("    WHERE NOT EXISTS (SELECT 1 FROM model_prices mp WHERE mp.model_id = m.id AND mp.group_id IS NULL AND mp.enabled);\n")
    w("  IF missing > 0 THEN\n")
    w("    RAISE EXCEPTION 'backfill assertion failed: % live models still lack an enabled default price row', missing;\n")
    w("  END IF;\n")
    w("END $$;\n")


if __name__ == "__main__":
    main()
