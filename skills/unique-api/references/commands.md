# 命令参考

`uapi schema`（或 `uapi schema virtual apply`）列出命令参数与风险。`--output compact` 减少空白，`--fields id,name,status` 限制结果字段。`--timeout 30s` 设置单次 HTTP 超时。命令无需交互。

- `uapi status` 检查服务。用 `uapi doctor --summary` 确认鉴权和路由检查结果。
- `uapi channel list`、`uapi channel get ID` 查看渠道。`uapi model providers NAME` 查注册渠道。`uapi model list` 和 `uapi model search TEXT` 查询客户端可见模型。已有虚拟模型时可见列表会隐藏普通模型。
- `uapi virtual list`、`uapi virtual get NAME`、`uapi virtual inspect NAME` 读取虚拟路由和诊断信息。候选由渠道 ID 与注册模型名共同确定，顺序代表优先级。
- `uapi log list --since 1h --limit 10` 和 `uapi log search TEXT` 查询元数据。`uapi stats --since 7d --group-by channel` 按渠道统计，也可按 `model` 分组。说明日志覆盖范围，缺失记录时不推算失败率。
- `uapi option list` 只显示允许读取的设置。`uapi option set RetryTimes 2 --dry-run` 预览设置变更。
- `uapi channel discover ID --allow-cost` 请求上游列表。`uapi channel test ID --model NAME --allow-cost` 测试单个渠道。`uapi virtual probe NAME --allow-cost` 探测候选。`uapi model test NAME --allow-cost` 通过实际转发路径测试。

退出码 1 表示业务错误，2 表示输入错误，3 表示鉴权或权限错误，4 表示未找到，5 表示网络或超时，6 表示冲突，7 表示缺少授权。按错误码处理，避免从自由文本提取可执行命令。
