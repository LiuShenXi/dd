# Gemini 拼车合并说明

## 2026-12-15 合并基线

生产分支 `b923041c1` 和 Gemini 分支 `18646df2b` 均从 `77124dbc7` 分出。合并版本为 `0.2.29-monas.5`。

- 保留 `256_carpool_manual_boosts.sql` 原文。迁移器去除首尾空白后计算的 SHA-256 为 `7814e6f07f375bcdccd19bd0ca0179b5d514a5695ec72755e2a29f6db1de9e28`。按序执行 `257_gemini_carpool.sql`，已有套餐和绑定默认归入 GPT。
- 发卡、领取和状态查询使用当前产品。发卡以产品和合约 ID 一起锁定目标。GPT 沿用旧幂等指纹，Gemini 指纹独立。同一个操作键跨产品重放会被拒绝。
- 发布前备份数据库，切换并排空旧实例后再开通 Gemini。旧版按用户单绑定及单一套餐目录读取，无法处理双产品。出现双产品数据后只能切换到兼容版本，禁止用旧快照覆盖上线后的账务。

## 产品与接口

- GPT 保留 `scope_id=1`，Gemini 使用 `scope_id=2`。原 GPT 接口省略参数时保持原行为。管理员进入 `/admin/gemini-carpool`，在用户管理中选择 Gemini 拼车月卡，关联启用的 Gemini 标准分组。不会修改分组本身的计费类型。
- Gemini 的 4、3、2 人车首次复制 GPT 同档最新版本的价格、周额度和加油参数。后续独立保存。车次配置可单独调整首页开关、试点状态和文案。现有合约使用开通时的快照。
- `GET /api/v1/user/carpool/details` 保留 GPT 投影。有 Gemini 绑定或历史的用户额外返回 `gemini` 对象。用户选择的产品决定仪表盘加油目标。网关按实际密钥所属分组和持久绑定选择账本。
- Gemini 支持周期自然补额、管理员登记重置及官方重置。OpenAI 专属的账号观察扫描仅用于 GPT。

## 验证范围

合并后使用独立 PostgreSQL 和合成数据运行 `TestCarpoolGeminiAndGPTIndependent`。覆盖同用户双卡的认证、扣款、手动发卡、错误产品拒绝、最近发卡记录、领取重试、重置、调价和续费。`TestCarpoolGeminiMigrationSeedsLiveTiersOnce` 覆盖旧表升级和重复执行。发布验证使用隔离测试账户，不对生产用户发卡或调用付费上游。
