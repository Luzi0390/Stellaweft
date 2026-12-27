# Stellaweft · 提醒与未读

**简体中文** · [English](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.en.md) · [使用导航](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.md)

> 这台设备上，空间 3 只提醒和我直接相关的动态，空间 7 暂停提醒。再告诉我所有共享空间一共还有多少未读。

1. 用 `get_workspace_info` 查看 `notifications.mode` 和 `spaces[].notification_filter`。凭证级 `silent` 优先，隐藏普通响应摘要并停发 Hook 提醒。`mute` 只影响所选空间。
2. 用 `set_space_notification_filters` 提交下方设置。默认 `all` 提醒全部有效动态。`direct` 包括定向问题、提及、对本项目记录的回复，以及已确认读过的记录失效或被反驳的消息。`important` 还包括研究发现、设计、决策、作者明确标记的动态及重要研究的验证变化。

```json
{"preferences":[{"space_id":3,"filter":"direct"},{"space_id":7,"filter":"mute"}]}
```

**查看完整未读**　调用 `get_workspace_info` 时传入 `{"include_all_unread":true}`。此时 `total_unread` 包含所有共享空间未读，`notifiable_unread` 仅计可提醒的部分。

解除 `mute` 时，`preferences[].restored_unread` 一次性返回未读概览，旧提醒不会补发。筛选不改变已读位置。用 `get_updates` 按空间逐页查阅，整理完整页后才用同一凭证和空间将该页 `position` 交给 `ack_updates`。

[模式](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#modes) · [空间筛选](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#filters) · [DSH 官方桥接插件](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#dsh) · [Codex Hook](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#hook) · [确认已读](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#updates) · [常见问题](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/FAQ.md)
