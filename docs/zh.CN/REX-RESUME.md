# Rex 工作区恢复

在支持 OSC 7577 的 Rex Server 中，Server 重启后，VL 可以在原来的分屏重新打开当前工作区，恢复已保存的标签页、侧栏视图和文件位置。恢复时使用已保存的偏好和默认启动选项。

在 Rex 的 `init.lua` 中添加下面的规则，允许恢复家目录下的工作区。如果项目放在其他位置，把 `~` 换成项目的上级目录。

```lua
rex.set("resume.trust.vl", {
  command = { "vl", rex.match.under("~") },
})
```

确认 shell 的 `PATH` 中有 `vl`，再运行 `rex config reload` 应用配置。[Rex 恢复规则](https://www.superlogical.com/rex/docs/customize/resume-rules#adding-a-rule)
