# Gemini 拼车合并说明

## 基线

本分支从 `origin/main` 的 `77124dbc73d108550778bfd35bbc85272885c420` 开发。2026-12-14 只读核对的海上列车运行版本为 `0.2.29-monas.4`，镜像标签、程序版本和发布记录均指向 `b923041c15e12f5a7ecccf6ccf9c18c92ff6c631`。该生产提交无法从当时的 origin 获取。以下差异已确认，其他差异需要在取得生产源码后用 Git 比对。

1. 以包含生产提交的分支为合并目标，保留原始 `256_carpool_manual_boosts.sql` 及其对应前后端实现。线上记录的迁移校验和为 `7814e6f07f375bcdccd19bd0ca0179b5d514a5695ec72755e2a29f6db1de9e28`。本分支新增 `257_gemini_carpool.sql`，未重建第 256 号迁移。
2. 重点核对 `carpool_terms.boost_granted`、`carpool_operations.go`、`carpool_queries.go`、`carpool_service.go`、管理端 API 和 `CarpoolView.vue`。保留生产的发加油卡、已发放数、剩余次数及流水逻辑。将发卡接口沿用到两种产品，按当前产品和合约 ID 核对目标。用同一用户的两张卡验证给其中一张发卡后，另一张卡的剩余次数不变。
3. 合并后在隔离数据库按 256 → 257 的顺序演练，核对历史账单、加油次数和余额。旧程序按单用户单绑定和单档位编码读取数据，无法正确处理新表中的双绑定。回滚需使用兼容两种产品的版本或恢复迁移前备份。

## 产品与接口

- GPT 保留 `scope_id=1`，Gemini 使用 `scope_id=2`。原 GPT 接口省略参数时保持原行为。管理员进入 `/admin/gemini-carpool`，在用户管理中选择 Gemini 拼车月卡，关联启用的 Gemini 标准分组。不会修改分组本身的计费类型。
- Gemini 的 4、3、2 人车首次复制 GPT 同档最新版本的价格、周额度和加油参数。后续独立保存。车次配置可单独调整首页开关、试点状态和文案。现有合约使用开通时的快照。
- `GET /api/v1/user/carpool/details` 保留 GPT 投影。有 Gemini 绑定或历史的用户额外返回 `gemini` 对象。用户选择的产品决定仪表盘加油目标。网关按实际密钥所属分组和持久绑定选择账本。
- Gemini 支持周期自然补额、管理员登记重置及官方重置。OpenAI 专属的账号观察扫描仅用于 GPT。

## 验证范围

Windows 本地 PostgreSQL 15 使用独立测试库与合成数据，测试环境通过 Go overlay 替代容器启动。`TestCarpoolGeminiAndGPTIndependent` 覆盖同用户双卡、零钱包认证、扣款、加油重试、重置、调价和续费。`TestCarpoolGeminiMigrationSeedsLiveTiersOnce` 覆盖旧表升级和重复执行。浏览器以模拟 API 验证编译出的页面。尚未合并生产手动加油源码，未向真实 Gemini 上游发起付费调用，未发布。
