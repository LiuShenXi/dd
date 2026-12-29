# 海上列车主机磁盘维护

## 发布镜像

主机只需安装本目录的 `Dockerfile.runtime` 和 `scripts/runtime_image.py`，保留二者相对路径。源码构建入口 `scripts/build-release.py` 使用同一套打包逻辑。使用已核实来源的发行包时，先校验归档和构建回执，在独立目录准备 `sub2api`、`carpool-release`、`resources/`。用回执中的版本、完整 Git 提交和源文件摘要赋值，再指定一个未占用的标签和新回执路径。

```sh
python3 -B /opt/sub2api2/blue-green/scripts/runtime_image.py \
  --package-dir "$PACKAGE" --version "$VERSION" --revision "$REVISION" \
  --source-sha256 "$SOURCE_SHA256" --tag "$NEW_TAG" --receipt "$NEW_RECEIPT"
```

固定校验本地 R0 镜像 ID、平台与层数，从中提取系统依赖和入口。最终镜像从空文件系统创建。旧包里的 Dockerfile 不参与构建。打标签前检查 4 至 5 层、体积小于 550 MB、程序哈希、默认入口、运行身份和 PostgreSQL 18 客户端。
升级系统依赖时需重新核验固定源和构建检查。打包后仍须做隔离测试、备份和 [蓝绿发布](HOST_RELEASE.md)。持续保留当前槽、已停槽、最近三个完整版本、固定源和控制器引用。回退旧版本前还需核实[体验卡额度兼容性](../../docs/operations/gpt-trial-week-card.md)。

## 发布预算与清理范围

根分区日常使用率目标为 `df` 显示不超过 75%。备份和上传前先检查 `df -Pm /`，并在主机脚本目录执行 `python3 -B -c 'import runtime_image as r; r.check_capacity()'`。安装在 `/opt/sub2api2/blue-green` 的打包器会在构建前再次检查。按扣除系统保留块的口径，预留 1536 MiB 后若预计超过 84%，停止本次构建，保持当前服务不变。此预算基于已观察的约 1 GiB 单次发布增长，不能约束其他业务的写入。遇到空间不足先检查增长来源，切勿跳过发布前备份。

### 每日解压副本和日志维护

每天 UTC 03:23 起随机延迟最多 10 分钟执行一次。部署锁被占用、交接未完成、槽位身份异常时不处理发布文件。排除挂载、软链接、硬链接、打开的文件、最近三个归档版本及不足一天的归档。仅在归档中同时找到两个程序，且各自 SHA-256 与解压文件相同时删除这两个解压副本。归档提供校验单时同时校验整包。

校验单允许仅列出 `runtime.tar.gz`，也允许同时列出 `inputs.json` 和 `srcsha`。逐项比对，缺项、重复、异常路径和校验不通过的归档保留并报错。其余归档仍独立核验。

New API 的文件日志限于 `/opt/new-api/logs` 和其 blue、green 子目录下的 `oneapi-时间戳.log`。系统 logrotate 每天检查 128 MiB 阈值，每个文件最多三个压缩副本。应用不需要重启，copytruncate 在复制与截断间有很短的日志丢失窗口。独立日任务清理超过 14 天且没有打开的匹配日志。journald 持久化预算 384 MiB，日任务清理归档日志，活跃日志可以使实际占用暂时超出预算。容器引擎自己的日志与数据卷不在此任务范围内。

### 每半小时检查海上列车发布产物

`seatrain-retention.timer` 每小时第 13、43 分钟触发，随机延迟最多 60 秒。检测到发布单元运行、打包进行中、控制器繁忙或交接未完成时推迟。各项删除前均须重新核验。任务不重启服务，不修改控制器记录，不清理其他项目。

- **数据备份采用 3+1。** 仅针对标准发布目录、成功交接且有完整校验清单的发布。按每组数据文件最后写入时间排序，保留最近三组，再从其余备份中保留最新且已满七天的一组。每次选取时都重新计算。若一直高频发布，较早的恢复点可能持续保留超过七天。尚无符合条件的第四组时不删除。额外保护在用和已停槽位、缺少成功回执及非标准历史目录。
- 仅允许清理 `postgres.dump`、`redis.rdb` 和 `data-without-logs.tar.gz`。对全部候选及保留组先验证 SHA-256，再在控制器锁内核对文件身份、打开状态、槽位和保留集合。校验失败则中止。保留原始 `backup.sha256` 和发布回执作为审计记录，旧清单不代表文件仍在。恢复前先确认文件存在且摘要有效。每次发布仍需在切流前制作并校验完整备份。线上数据库、应用数据目录、Redis 和程序归档不参与该轮换。
- **镜像**仅处理已退役、无人引用、具有成功发布回执且程序归档核验通过的标准版本标签。保留最近三次成功发布、所有容器引用、当前配置和控制器有效引用、固定来源镜像。控制器的 `stopped_processes` 保留旧进程身份防止复用。按标签逐项删除，不强制、不连带清理父镜像。保留全部运行包和审计文件。
- **构建缓存**仅处理明确可回收、非共享、不可变的海上列车 COPY 步骤。按 BuildKit 完整记录 ID 重新筛选再处理。禁止全局清理或直接操作容器引擎的数据目录。
- **解压副本**在以上步骤完成后，若根分区仍达到 75%，提前执行一次每日任务中的程序副本校验与回收。复用磁盘告警的取整口径、发布锁、归档校验、24 小时和最近三版保护。原每日任务照常运行。该检查不缩短备份或日志保留期，不会自动删除其他服务的镜像。没有合格副本时允许高于目标，需检查其他增长来源。升级时先安装同目录的 `disk_alert.py` 与新版 `host_space.py`，再更新服务单元并运行 `systemctl daemon-reload`。

## 检查与停用

磁盘按 `df` 的根分区可用块口径，每五分钟检查一次。80% 对应 P1，85% 对应 P0，低于 80% 自动结案。事件进入运维后台与主机日志，仅维护来源为 `seatrain.disk_alert` 且挂载点为 `/` 的专属事件。没有外发通知。

```sh
cd /opt/sub2api2/blue-green/scripts
python3 -B host_space.py releases
python3 -B host_space.py releases --min-used-percent 75
python3 -B host_space.py logs
python3 -B host_backups.py
python3 -B host_artifacts.py images
python3 -B host_artifacts.py cache
python3 -B disk_alert.py
systemctl list-timers 'seatrain-*'
journalctl -u seatrain-retention.service -u seatrain-space.service -u seatrain-disk-alert.service -n 30
```

以上 Python 命令均为预演。定时服务使用 `--apply`。安装时将 `host_space.py`、`host_artifacts.py`、`host_backups.py`、`runtime_image.py`、`disk_alert.py` 放在上述主机脚本目录，将 `systemd/seatrain-*.service` 和对应计时器放到 `/etc/systemd/system/`。日志配置分别为 `/etc/systemd/journald.conf.d/95-seatrain-disk.conf` 和 `/etc/logrotate.d/seatrain-new-api`，仓库模板见本目录下的 `systemd/`。

停用时执行 `systemctl disable --now seatrain-retention.timer seatrain-space.timer seatrain-disk-alert.timer`，确认在途任务已退出。按需移走以上两个日志配置文件并重新加载相关配置。旧版解压程序可从对应的保留归档中恢复。已删除的旧数据副本和历史日志不能通过停用任务恢复。
