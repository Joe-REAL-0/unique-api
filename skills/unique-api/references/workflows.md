# 操作流程

## 添加渠道

确认用户提供的上游地址、类型、模型和密钥环境变量。用无密钥的配置文件，如 `{"type":1,"name":"demo","base_url":"https://provider.example","models":"demo-chat"}`。运行 `uapi channel create --file channel.json --key-env UPSTREAM_KEY --dry-run`。核对后去掉 `--dry-run` 并记录返回 ID。创建后保持禁用。

有探测授权时先发现模型，按需通过 `channel update ID --file ...` 更新 `models`。用 `channel test` 实测，检查上游结果。只有在授权启用且测试通过后才执行 `uapi channel enable ID --yes`，再读回状态。

## 为虚拟模型增加备用候选

先执行 `uapi virtual get open-code` 和 `uapi channel get 2`，确认渠道已启用、模型已注册且候选未重复。执行 `uapi virtual add open-code --channel 2 --model demo-chat --dry-run`，核对其他路由与候选顺序。去掉 `--dry-run` 执行已批准的变更，然后用 `uapi virtual inspect open-code` 验证。调整顺序用 `reorder` 加同一候选参数和从 1 开始的 `--position`。

## 排查转发异常

先检查实例、`doctor`、虚拟模型候选及最近日志。区分禁用、模型未注册、从未探测、最近探测失败与转发后被移出可用池。获得费用授权后可用 `uapi virtual probe open-code --channel 2 --model demo-chat --allow-cost` 定位单个候选。手动探测记录与实时转发池分开。端到端测试可能探测全部候选。
