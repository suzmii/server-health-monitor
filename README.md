# server-health-monitor

轻量级 Linux 服务器健康监测守护进程，定时检查内存和 CPU 负载，超过阈值时通过 [Gotify](https://gotify.net) 推送告警，并附带占用最高的进程列表。

纯 Go 标准库实现，零外部依赖，单二进制部署。

## 功能

- 读取 `/proc/meminfo` 获取内存使用率，读取 `/proc/loadavg` 获取 CPU 负载
- 超过阈值时向 Gotify 发送告警，消息中包含当前指标和 Top N 进程
- 告警滞回：同一事件只告警一次，指标恢复正常后才重新激活，避免消息轰炸
- 全环境变量配置，无配置文件
- 附带安全加固的 systemd unit

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `GOTIFY_TOKEN` | **必填** | Gotify 应用 token |
| `GOTIFY_URL` | `http://localhost` | Gotify 服务地址 |
| `CHECK_INTERVAL` | `30` | 检测间隔（秒） |
| `MEM_THRESHOLD` | `90` | 内存使用率告警阈值 (%) |
| `CPU_THRESHOLD` | `80` | CPU 负载告警阈值 (%) |
| `TOP_N` | `10` | 告警中包含的进程数 |

## 安装

### 1. 编译

```bash
make
```

如需交叉编译到 Linux 服务器：

```bash
GOOS=linux GOARCH=amd64 make
```

### 2. 修改 Gotify Token

编辑 `server-health-monitor.service`，将 `GOTIFY_TOKEN=your-token-here` 替换为实际 token，也可按需调整各阈值。

### 3. 安装并启动

```bash
sudo make install
```

此命令会自动完成：编译 → 安装二进制到 `/usr/local/bin` → 注册 systemd 服务 → 开机自启并立即运行。

### 4. 查看日志

```bash
journalctl -u server-health-monitor -f
```

## 卸载

```bash
sudo make uninstall
```

停止服务、禁用自启、删除二进制和 unit 文件。

## 告警示例

```
Memory: 94.2% (threshold: 90%)
CPU Load: 62.1% (threshold: 80%)

Top 10 processes by memory:
PID      COMMAND             %MEM    RSS
-------  ------------------  ------  ------
23141    java                12.3%   2.1G
892      mysqld              8.7%    1.5G
1023     node                5.2%    912.3M
```

## 工作原理

```
/proc/meminfo  ──→  内存使用率
/proc/loadavg  ──→  CPU 负载     ──→  超过阈值?  ──→  Gotify 告警
ps aux         ──→  Top N 进程
```

每次检测间隔由 `CHECK_INTERVAL` 控制。指标任一超阈值触发告警，两者均恢复正常后告警状态重置，期间不会重复推送。

## License

MIT
