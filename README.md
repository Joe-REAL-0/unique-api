<div align="center">

# Unique API

_✨ 专为个人打造的轻便大模型中转站，全局单令牌搞定一切 ✨_

</div>

<p align="center">
  <a href="https://github.com/Joe-REAL-0/unique-api">
    <img src="https://img.shields.io/github/stars/Joe-REAL-0/unique-api?style=social" alt="github stars">
  </a>
</p>

## 项目简介

**Unique API** 是一个 fork 自 [one-api](https://github.com/songquanpeng/one-api) 的大模型中转站项目。它的主要目标是开发一个适用于个人用途、操作方便且易于部署的轻量化中转站。

本项目的核心特色是**化繁为简**：全局仅使用一个令牌（Token）进行 WebUI 鉴权和大模型调用等所有功能，省去了多租户和复杂权限管理的烦恼。

项目地址：[https://github.com/Joe-REAL-0/unique-api](https://github.com/Joe-REAL-0/unique-api)

## 功能特性

1. **轻量化设计**：剥离复杂的商用级多用户功能，专注个人单机场景。
2. **全局单令牌**：使用唯一的令牌进行系统管理、Web 控制台登录以及所有大模型的 API 调用。
3. **极简部署**：一键运行，开箱即用，无需复杂的数据库配置即可快速搭建属于个人的模型网关。
4. **多模型支持**：继承了 one-api 强大的多渠道分发能力，支持对接 OpenAI, Anthropic, Gemini, 以及诸多国内大模型服务商。
5. **完全兼容**：对下游完全兼容 OpenAI 的标准 API 格式，可无缝接入诸如 ChatGPT-Next-Web 等客户端生态。

## 部署

使用 Docker 一键部署：

```shell
docker run --name unique-api -d --restart always -p 3000:3000 -e TZ=Asia/Shanghai -v /your/data/path:/data justsong/one-api
```
*(注：请将镜像名替换为 Unique API 实际提供的镜像名，这里暂作参考)*

## 使用方法

无需预设 `API_TOKEN`。首次启动时，服务自动生成随机令牌，保存到启动工作目录的 `.api-token`。从同一目录重启会复用该文件。日志只提示文件位置，不显示令牌。

在启动目录用 PowerShell 执行 `Get-Content .\.api-token`，或在 Linux/macOS 执行 `cat .api-token`。Docker 容器内的路径为 `/data/.api-token`，请持久化 `/data`。

同一个令牌用于登录管理后台和配置客户端的 `OPENAI_API_KEY`，请勿分享。环境变量或 `.env` 中指定的非空 `API_TOKEN` 优先，不会覆盖已生成的文件。若要重新生成，先停服、取消手动配置并删除 `.api-token`，再启动服务并更新客户端。

### AI/自动化 CLI

仓库提供独立 `uapi` 程序。构建：`go build -o uapi ./cmd/uapi`（Windows 输出名改为 `uapi.exe`）。发布工作流提供 Windows、macOS、Linux 的 amd64/arm64 二进制和 SHA-256 文件。

先显式配置目标：`uapi config init local --url http://localhost:3000 --token-file .api-token`，之后执行 `uapi config use local`。设置任何 `UAPI_AGENT_*_TOKEN` 后，服务会要求所有管理端点（包括 UI）使用 Agent 凭据，未配置对应 scope 的操作均拒绝；只能改用剩余环境变量配置管理员令牌，或移除所有 Agent token 来恢复普通令牌。Read 只读，Probe 允许可能计费的验证，Write 可修改且能新增候选但不能删除路由，Dangerous 允许删除路由或批量替换。将专用凭据给自动化，并按实际任务只授予所需级别。

使用 `uapi schema` 发现命令和风险；默认先运行只读检查。修改前看 `--dry-run`，确认后才用 `--yes`。`--allow-cost` 才会启动可能产生上游费用的探测或对话。日志/统计仅反映实际保留的记录，不代表未记录请求。`uapi virtual export --file routes.json` 会写入版本；`virtual apply` 拒绝过期导出，冲突后先重新导出并复核。配置仍需在服务端数据库可用时才能修改。

完整命令、权限和安全流程见 [Agent Skill](skills/unique-api/SKILL.md)。

### 给 OpenCode 配置虚拟模型

1. 在默认主题的「管理渠道」中添加各个上游，填写地址、密钥和该渠道提供的模型。若配置了渠道模型映射，探测和转发都使用映射后的上游名称。
2. 打开「虚拟模型」，添加 `open-code`。逐行选择渠道和模型，按优先级从高到低排列，保存全部。一个渠道可以提供多个不同的候选模型。
3. 在 OpenCode 中添加 OpenAI 兼容的提供商，Base URL 填 `http://localhost:3000/v1`（按部署地址修改），API Key 填本服务的令牌，模型名填 `open-code`。使用 Chat Completions 接口。

配置后，`GET /v1/models` 只列出虚拟模型。仍可按原名直接调用普通模型；同名时优先使用虚拟模型。删除所有虚拟模型并保存即可恢复原列表。也可以使用[虚拟模型管理 API](docs/API.md#虚拟模型)。

每个虚拟模型首次收到请求或连续空闲满一小时后，会并发检查所有启用的候选。每个候选依次检查上游模型列表、TCP 连接，再发送一条不含历史消息或系统提示的 `ping`。探测可能产生费用。支持提供模型列表和聊天接口的 OpenAI 兼容渠道，以及原生 Anthropic、Gemini、Ollama 渠道。无法查询列表或找不到模型的候选不会参与转发。

每次请求刷新该虚拟模型的空闲计时。转发按配置顺序选择可用候选，失败后将其移出当前可用列表并切换到下一项。列表耗尽时，每个请求最多再做一轮完整探测和转发；仍无可用候选则返回 HTTP 503（`virtual_model_unavailable`）。流式输出开始后不再切换，以免拼接两段回答。可用列表仅保存在当前进程内，重启后会重新探测。

## 注意

本项目基于 MIT 协议开源。
