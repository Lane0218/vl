# Agent 上下文

让编程 Agent 读取你在 VL 中打开的文件、选区或 Diff。选区包含未保存的改动。如果当前版本没有 `vl skill` 命令，请从源码构建 VL，并把构建产物所在的目录加入 Agent 的 `PATH`。[从源码构建](INSTALL.md#从源码构建)

## 安装 Skill

把这条提示词发给你的 Agent。

```text
请运行 `vl skill`，把输出安装为用户级 `vl-context` skill。以后我问起 vl 里的当前文件、选中的代码或正在看的 diff 时，请用它读取上下文。
```

## 读取实时上下文

用 VL 打开项目，选中一段代码，再让 Agent 解释这段代码。Skill 会运行 `vl context --json`，读取对应工作区的实时上下文。[上下文内容和工作区匹配规则](CLI.md#读取编辑器上下文)
