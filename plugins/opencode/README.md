# Niptuck for OpenCode

Point at part of your running app in Chrome, describe a tweak, and the OpenCode session that
claimed the page makes the change, with any model.

## Install

Add the plugin to your global `opencode.json`, following the releases within a major version:

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "plugins": ["github:joelmoss/niptuck#semver:^2::path:plugins/opencode"]
}
```

Then, in a session working on your app, run `/niptuck <your app's URL>`. The first run downloads
the `niptuck` binary. Load the Chrome extension as its warning says.

The plugin registers Niptuck's MCP server (`niptuck`), records your session's edits so each tweak
can be undone, allows Niptuck's own tools (`niptuck_*`) without asking unless a rule of yours
denies them, and adds `/niptuck`. See the [docs](https://developwithstyle.com/niptuck/docs/).
