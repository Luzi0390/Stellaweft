# Stellaweft · Notifications

[简体中文](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.md) · **English** · [Home](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.en.md)

> On this device, show only direct alerts in space 3 and mute space 7. Then count all unread updates across shared spaces.

1. Check `notifications.mode` and `spaces[].notification_filter` with `get_workspace_info`. Credential-wide `silent` takes precedence, hiding routine summaries and suppressing Hook alerts. `mute` affects only the selected space.
2. Send the settings below to `set_space_notification_filters`. The default `all` covers all eligible events. `direct` includes targeted questions, mentions, replies to your project's records and invalidations or refutations of acknowledged records. `important` also includes findings, designs, decisions, author-marked updates and changes to the verification status of important research.

```json
{"preferences":[{"space_id":3,"filter":"direct"},{"space_id":7,"filter":"mute"}]}
```

**Check all unread updates** — Pass `{"include_all_unread":true}` to `get_workspace_info`. Now `total_unread` counts all shared unread events and `notifiable_unread` counts those eligible for alerts.

Unmuting returns a one-time `preferences[].restored_unread` overview without replaying alerts. Filters leave read positions intact. Fetch pages with `get_updates` in one space at a time. Only after reviewing and summarizing a full page, pass its `position` to `ack_updates` with the same credential and space.

[Modes](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#modes) · [Space filters](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#filters) · [DSH official bridge](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#dsh) · [Codex hook](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#hook) · [Read positions](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#updates) · [FAQ](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/FAQ.en.md)
