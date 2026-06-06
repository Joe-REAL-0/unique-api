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

部署完成后，使用系统配置好的唯一令牌即可。
无论是用来登录后台管理系统，还是配置给客户端作为 `OPENAI_API_KEY`，只需这一个 Token。

## 注意

本项目基于 MIT 协议开源。
