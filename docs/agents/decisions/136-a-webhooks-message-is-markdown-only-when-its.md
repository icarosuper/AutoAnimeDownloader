# 136. A webhook's message is Markdown only when its preset declares Markdown in a header

**Location:** `src/internal/notifications/notifications.go` — `presetIsMarkdown` decides per
preset, `markdownMessage` renders, `markedLines` wraps each anime name in a NUL `nameMark` that
`batchLines` strips for the plain text; `fireBatch` swaps `{{message}}` per preset. Pinned by
`TestMarkdownMessage`, `TestPresetIsMarkdown`, `TestFireBatch_MarkdownOnlyForMarkdownPresets`.

**What it looks like:** a header sniff deciding the body's format, and a NUL byte inside the lines.
Why not always send Markdown, or add a `{{message_markdown}}` variable?

**Why it's right:** the 30-day `unwatched_backlog` digest reached ntfy (Android) as one wall of
seven sentences; bullets and bold names fix it, but only a service that renders Markdown can show
them. ntfy renders a plain-text body as Markdown only when the request carries `Markdown: yes`
(Android app since v1.17.8), so that header is already the preset saying "I render it" — the same
move as JSON escaping only when the preset declares JSON
([#47](047-notifications-are-grouped-by-window-and-the-body.md)). The ntfy built-in preset ships with
the header; an existing ntfy webhook opts in by adding it, nothing else changes. The NUL marker
lets the renderer bold exactly the name: the rest of the line is escaped (`#I'm Looking For a
Zombie` would be a heading, `/media/my_anime` italics), and the name's own position differs per
sentence ("New episodes of X detected"). Alert lines come as finished `Text`; the daemon starts
every anime alert with the name, so a prefix match on `AnimeName` finds it.

**Don't "fix" by:**
- Markdown for every preset: generic webhooks and Pushover/Gotify/Apprise show raw `**`; Slack
  and Telegram (legacy `Markdown`) use `*single*` for bold and would show `**` too.
- A separate `{{message_markdown}}` variable: every existing ntfy webhook would need its body
  edited, and the header still has to be there for ntfy to render it.
- Dropping the escaping: an anime name with `#`, `*` or `_` breaks the formatting of the line.
