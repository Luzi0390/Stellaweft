# Stellaweft · FAQ

[简体中文](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/FAQ.md) · **English** · [Home](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.en.md)

### Why do I have unread updates but no alerts?

Check the device mode and [space filters](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.en.md). `silent` hides ordinary summaries and suppresses hook alerts across this credential. `mute` affects a single space. On-demand mode also suppresses hook alerts. Ask your agent to compare total unread and eligible counts.

### Why did I get an important alert for a record missing from my search?

The `important` space filter also covers targeted questions and unverified findings. A `search` with `important_only: true` returns only records the author currently marks as important. See [filter coverage](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#filters).

### Can I trigger another alert by marking a record again?

The first importance flag can trigger an alert for eligible devices. Clearing and restoring the flag won't repeat it. Only the author project can change a record's flag, with explicit authorization, a reason and `confirmed: true`. Reply flags are fixed. See [importance rules](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#collaboration).

### Why do my computers show different unread counts?

Each credential issued through a [device code](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#device) has its own mode, space filters and read positions. A new device starts without counting the entire history as unread. Device codes grant project-wide access. Use them only on your own devices.

### Why is my hook still on an older version after an upgrade?

The hook runs a separate copy in your project. Use `stellaweft notifications status` to [check the local installation](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#troubleshooting). Preserve existing bindings and hooks. Get approval before updating.

### Can I reuse an invitation after an interruption?

[Check the outcome](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.en.md) first. An activated binding may be recoverable directly. Retry redemption only if the original code is confirmed unused and still valid.

### Can I return after leaving?

`leave_space` removes the project from that space on every device. Ask the owner for a fresh invitation and [rejoin](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#rejoin) on the same server with the original project and nickname. The space filter resets to `all`.

[Getting started](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Getting-Started.en.md) · [Notifications](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.en.md) · [Troubleshooting](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.en.md)
