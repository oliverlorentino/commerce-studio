# Commerce Studio

个人商品研发工作台。一个项目包含市场证据、候选规格、供应商报价、单件利润、设计版本与打样记录。首次启动会创建三个可编辑的示例项目。示例中的报价、成本和交期用于试算。

## 本地与云端运行

需要 Go 1.25.5 或更新版本、可用的 C 编译器与 CGO、Node.js 22.12 或更新版本。请在仓库根目录运行。

```sh
npm ci --prefix web
npm run build --prefix web
go test ./...
go vet ./...
go build -o studio ./cmd/studio
./studio
```

默认使用 127.0.0.1 的 3000 端口。Go 服务同时提供前端和同源 API。单用户部署依赖上游访问认证，例如仅所有者可访问的 Codex Cloud 预览。在这种环境中将 STUDIO_ADDR 设置为 0.0.0.0:3000。多个访问者将共享同一工作区。

SQLite 在 data/studio.db 中存储项目与上传文件。部署迁移前停止进程并备份 data 目录，或执行 SQLite 在线备份。更换云端运行环境时需恢复该目录。

## 项目助手

可通过安全凭据配置 OPENAI_API_KEY，或在项目助手内为当前页面临时输入密钥。后者随请求发送到同源后端，刷新页面后清除。仅在受信任的 HTTPS 工作区使用。项目问答和联网搜索使用 Responses API，概念图使用 Images API。调用会产生 API 费用。发送聊天时会提交项目资料和最近四组消息，生成图片时提交设计说明。聊天记录与保存的设计引用存放在本工作区。

## 结构与数据约定

- cmd/studio 负责服务启动和示例初始化。
- internal/domain 定义商品约束、设计版本规则和单件经济模型。金额按美元分存储，百分比使用基点。目标成本上限向下取整，最低售价向上取整。
- internal/application 通过仓储接口协调写入和版本校验。internal/storage 用 SQLite WAL 存储项目快照，在更新时以修订号条件写入。版本冲突返回 409。
- internal/transport 处理 HTTP 与上传边界。internal/ai 封装 OpenAI 调用。
- web/src 提供 React 与 TypeScript 界面。设计和打样页按需加载 Three.js 与 ZIP 工具。模型在浏览器处理，支持内嵌资源的 GLB 和 STL，文件上限 24 MiB。

## 验证路径

打开宠物纪念摆件，选择供应链与成本，修改售价并保存。进入设计空间，调整高度或为底座增加英文浮雕，另存一个版本。打样页选择该版本并导出 ZIP。GLB 使用米和 Y 向上，STL 使用毫米和 Z 向上。附加底座、文字及主体以独立几何体组合。供应商需要核实接触面、连接强度、材料及壁厚。打样说明包含设计备注，导出前请检查内容。
