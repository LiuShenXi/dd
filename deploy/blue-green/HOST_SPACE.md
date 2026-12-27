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

## 清理范围

每天 UTC 03:23 起随机延迟最多 10 分钟执行一次。部署锁被占用、交接未完成、槽位身份异常时不处理发布文件。排除挂载、软链接、硬链接、打开的文件、最近三个归档版本及不足一天的归档。仅在归档中同时找到两个程序，且各自 SHA-256 与解压文件相同时删除这两个解压副本。归档提供校验单时同时校验整包。

保留全部海上列车数据库、应用、Redis 备份、压缩包和审计回执，包含超过七天的文件。当前没有按年龄删除或转存备份的任务。磁盘告警持续时，先盘点增长，再另行决定备份归档方案。禁止整目录删除及全局容器清理，已停槽的容器身份仍供控制器使用。

New API 的文件日志限于 `/opt/new-api/logs` 和其 blue、green 子目录下的 `oneapi-时间戳.log`。系统 logrotate 每天检查 128 MiB 阈值，每个文件最多三个压缩副本。应用不需要重启，copytruncate 在复制与截断间有很短的日志丢失窗口。独立日任务清理超过 14 天且没有打开的匹配日志。journald 持久化预算 384 MiB，日任务清理归档日志，活跃日志可以使实际占用暂时超出预算。容器引擎自己的日志与数据卷不在此任务范围内。

## 检查与停用

磁盘按 `df` 的根分区可用块口径，每五分钟检查一次。80% 对应 P1，90% 对应 P0，低于 80% 自动结案。事件进入运维后台与主机日志，仅维护来源为 `seatrain.disk_alert` 且挂载点为 `/` 的专属事件。没有外发通知。

```sh
cd /opt/sub2api2/blue-green/scripts
python3 -B host_space.py releases
python3 -B host_space.py logs
python3 -B disk_alert.py
systemctl list-timers 'seatrain-*'
journalctl -u seatrain-space.service -u seatrain-disk-alert.service -n 30
```

以上三个脚本命令均为预演。定时服务使用 `--apply`。安装时将 `host_space.py`、`disk_alert.py` 放在上述主机脚本目录，将 `systemd/seatrain-*.service` 和对应计时器放到 `/etc/systemd/system/`。日志配置分别为 `/etc/systemd/journald.conf.d/95-seatrain-disk.conf` 和 `/etc/logrotate.d/seatrain-new-api`，仓库模板见本目录下的 `systemd/`。

停用时执行 `systemctl disable --now seatrain-space.timer seatrain-disk-alert.timer`，确认在途任务已退出。按需移走以上两个日志配置文件并重新加载相关配置。旧版解压程序可从对应的保留归档中恢复。已过期的历史日志不能恢复。
