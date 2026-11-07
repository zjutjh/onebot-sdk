# 双端协议样本

这些 JSON 是按官方源码构造的离线回归输入，不是真实 QQ 抓包，也不代表在线接口已验证。

本次新增的 `compatibility_events.json` 和 NapCat `group_forward_id_only.json` 固定依据：

- NapCat 4.18.42，commit `9335843246e3b7a17944861f3ac8731a259732c2`。来源为 `packages/napcat-onebot/api/msg.ts`、消息配置和 `event/notice/`：数字/字符串媒体大小、默认关闭的转发内嵌、表情回应的 is_add、输入状态与消息扩展字段。
- SnowLuma 2.4.2，commit `f2ea3354f8bbe8672cbb4ae6a2b4e1fbeff44faf`。来源为 `packages/onebot/src/event-converter/`：auto_reply、自发私聊目标、表情回应 add/remove、邀请人、文件字段和精华消息 random。

`compatibility_events.json` 的顺序为临时私聊、群自发消息、回应添加、回应取消、输入状态、入群、精华通知、好友自发私聊。样本 QQ、资源标识、文本和 URL 均为测试值；发送者可选字段按已声明的字段并集补入，以校验 SDK 的类型承接，不表示每种现场消息都会包含全部字段。

其余样本继承自旧版本，原始构造时没有记录上游 commit；只用于维持历史回归契约，不作为最新版行为证据。不能用构造样本替代账号权限、发送效果、完整历史或分页方向的实机验证。
