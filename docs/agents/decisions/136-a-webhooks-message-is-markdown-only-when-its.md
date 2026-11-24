# 136. A webhook's message is formatted in the dialect the request already tells its service, and plain without a sign

**Location:** `src/internal/notifications/notifications.go` — `presetFormat` reads the dialect,
`formattedMessage` renders it with a `messageFormat` (`formatPlain`, `formatMarkdown`,
`formatSlack`, `formatTelegramMarkdown`, `formatTelegramMarkdownV2`, `formatHTML`), `markedLines`
wraps each anime name in a NUL `nameMark` that the plain dialect drops; `buildBatchVars` takes the
preset's format, so `fireBatch` and the Test button build `{{message}}` once per preset. The alert
lines of `src/internal/daemon/health.go` put only the text after the name in `Episode.Text`. The built-in presets in `Notifications.svelte` carry the switches. Pinned
by `TestMarkdownMessage`, `TestFormattedMessage_Dialects`, `TestPresetFormat`,
`TestFireBatch_MarkdownOnlyForMarkdownPresets`, `TestTestVars_EscapedForTheDialect` (the Test button escapes its message the same way).

**What it looks like:** sniffing headers, the body and the URL host to decide the body's format, and
a NUL byte inside the lines. Why not always send Markdown, or add a `format` field to the preset?

**Why it's right:** the 30-day `unwatched_backlog` digest reached ntfy (Android) as one wall of
seven sentences; bullets and bold anime names fix it, but each service renders a different dialect
or none:

| Service | Sign read | Dialect |
|---|---|---|
| ntfy | `Markdown`/`X-Markdown`/`md` header = yes/true/1, `Content-Type: text/markdown`, or `"markdown": true` in a JSON body | Markdown |
| Telegram | `parse_mode` in a JSON body, a form body or the URL query: `Markdown` / `MarkdownV2` / `HTML` | `*bold*`, `• ` bullets / same with V2 escaping / `<b>` |
| Pushover | body `"html": 1` | `<b>`, `• ` bullets |
| Gotify | body extras `"contentType": "text/markdown"` | Markdown |
| Apprise | body `"format": "markdown"` | Markdown |
| Discord | URL `discord.com/api/webhooks/` or `/api/v<N>/webhooks/` (always renders) | Markdown |
| Slack | URL `hooks.slack.com/services/` (incoming webhooks render mrkdwn; Workflow Builder's `/triggers/` don't) | `*bold*`, `• ` bullets |

The service already needs the switch to render anything (ntfy ignores Markdown without the header,
Telegram without `parse_mode`), so the switch is the preset saying "I render this" — the same move
as JSON escaping only when the preset declares JSON
([#47](047-notifications-are-grouped-by-window-and-the-body.md)). An existing webhook opts in by
adding its service's switch; Discord, Slack and the Telegram preset (which always had
`parse_mode: Markdown`) get it with no edit. The NUL marker lets the renderer bold exactly the name
and escape the rest (`#I'm Looking For a Zombie` would be a heading, `/media/my_anime` italics —
and in Telegram an unescaped `_` is a 400 and a lost notification); the name's position differs per
sentence ("New episodes of X detected"). An alert about an anime carries the name in `AnimeName` and
only the rest of its line in `Text` (`": EP 4 has been waiting…"`); the line is the name followed by
`Text`, so no sentence has to be searched for the name. Telegram's legacy
Markdown cannot escape inside bold, so a name with `_*`[` goes out escaped and not bold.

The other variables (`{{title}}`, `{{anime_name}}`, `{{reason}}`…) are escaped for the dialect too,
**in the body only** (`escapeVarsForDialect`, before the JSON escaping): Telegram MarkdownV2 refuses
the "." of the title "3.5 GB of watched anime still on disk" in `*{{title}}*`, while ntfy's title
travels in a plain header where an escape would show as a backslash.

The ntfy Android notification shade shows the plain text (ntfy strips the Markdown); the formatting
shows in the app. Accepted: the shade is still readable, one line per anime.

**Don't "fix" by:**
- One dialect for every preset: generic webhooks show raw `**`; Slack and Telegram use `*single*`
  for bold; Pushover renders HTML, not Markdown.
- A `format` field on the preset: every existing webhook would need it set, and the service's own
  switch still has to be in the request for it to render — two things to keep in sync.
- Putting the name back inside an alert's `Text`: the line would show the name twice, and the
  bold would need the name found again inside a finished sentence.
- Dropping the escaping: a name with `#`, `*` or `_` breaks the line, and in Telegram fails the send.
