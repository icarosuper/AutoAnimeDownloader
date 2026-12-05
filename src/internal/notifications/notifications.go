package notifications

import (
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/logger"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Event int

const (
	NewEpisode Event = iota
	DownloadFailed
	DownloadCompleted
	EpisodeDeleted

	// Alert events: about the daemon or the library as a whole, not about one episode being fetched.
	// Their items carry Text (the line, verbatim) and their title comes from alertTitle. The system
	// ones carry AnimeID 0, which itemsFor lets through every source filter — a crash is not "from"
	// any account.
	LibraryMissing
	DaemonCrashed
	CheckFailing
	UpdateAvailable
	DiskLow
	EpisodeLimitReached
	EpisodeStuck
	SeasonComplete
	UnwatchedBacklog
	LeftoverFiles
	UntrackedFiles
)

// ReasonDownloadRejected is download_failed's {{reason}} when the torrent client refused every
// candidate; a dropped torrent carries its error text instead. "No torrent found" and "insufficient
// disk space" are no longer failures: they are waiting, reported by episode_stuck and disk_low.
const ReasonDownloadRejected = "torrent rejected"

// ReasonRecovered is check_failing's {{reason}} on the "back to normal" message; on the failing one
// it is the pass error code. One event key for both: subscribing to "checks are failing" without
// wanting "they're back" makes no sense.
const ReasonRecovered = "recovered"

// disk_low's two levels, as its {{reason}}.
const (
	DiskWarning = "warning"
	DiskBlocked = "blocked"
)

var reVar = regexp.MustCompile(`\{\{(\w+)\}\}`)

func eventString(e Event) string {
	switch e {
	case NewEpisode:
		return "new_episode"
	case DownloadFailed:
		return "download_failed"
	case DownloadCompleted:
		return "download_completed"
	case EpisodeDeleted:
		return "episode_deleted"
	case LibraryMissing:
		return "library_missing"
	case DaemonCrashed:
		return "daemon_crashed"
	case CheckFailing:
		return "check_failing"
	case UpdateAvailable:
		return "update_available"
	case DiskLow:
		return "disk_low"
	case EpisodeLimitReached:
		return "episode_limit_reached"
	case EpisodeStuck:
		return "episode_stuck"
	case SeasonComplete:
		return "season_complete"
	case UnwatchedBacklog:
		return "unwatched_backlog"
	case LeftoverFiles:
		return "leftover_files"
	case UntrackedFiles:
		return "untracked_files"
	}
	return ""
}

func interpolate(template string, vars map[string]string) string {
	return reVar.ReplaceAllStringFunc(template, func(match string) string {
		key := reVar.FindStringSubmatch(match)[1]
		return vars[key]
	})
}

// Episode is what one notification is about. AnimeID and TorrentHash are optional — zero when the
// caller does not have them (a "no torrent found" failure has no hash) — and reach the templates
// as {{anime_id}} / {{torrent_hash}}, blank when unknown.
//
// Text, when set, is the item's line in {{message}}, used verbatim: the alert events (a vanished
// library, a crash) are not "EP N of anime X" and don't go through the episode-run grouping. Their
// title comes from alertTitle. When AnimeName is set too, Text is the rest of the line AFTER the
// name (": EP 4 has been waiting…"): the line is the name followed by Text, so each dialect can
// bold the name without finding it inside a finished sentence (decisions/136).
//
// Bytes is the size of the files a leftover_files or untracked_files line is about. The digest's title is their sum,
// taken in alertTitle over the items a webhook actually gets: a total computed by the caller would
// count the animes a source-filtered webhook never sees.
//
// Version and URL are update_available's {{version}} and {{url}}, blank in every other event.
//
// PackSize > 1 turns the item into a whole batch pack of that many episodes: ONE event (one push,
// one Jellyfin scan), not N. A pack's text names only the anime and {{episode}} is blank — the
// variable is always a single number or nothing, never a range a template can't use as a number
// (decisions/124). Number is then the pack's first pending episode, kept only for ordering.
type Episode struct {
	AnimeID     int
	AnimeName   string
	Number      int
	PackSize    int
	Reason      string
	TorrentHash string
	Text        string
	Bytes       uint64
	Version     string
	URL         string
}

func (e Episode) isPack() bool { return e.PackSize > 1 }

func (e Episode) episodes() int {
	if e.isPack() {
		return e.PackSize
	}
	return 1
}

func episodeCount(items []Episode) int {
	total := 0
	for _, it := range items {
		total += it.episodes()
	}
	return total
}

// buildBatchVars builds the template variables for the items of a window. With a single item the
// result is identical to before batching — which is why turning batching on does not change the
// look of notifications for anyone who still receives them one at a time.
//
// With N > 1, `anime_name`, `episode`, `reason`, `anime_id` and `torrent_hash` stay EMPTY: there
// is no single value for them and sending the first item's would make the template lie about the
// other N-1. Whoever needs to identify the episodes uses `message` or `count`.
func buildBatchVars(event Event, items []Episode, f messageFormat) map[string]string {
	vars := map[string]string{
		"title":        batchTitle(event, items),
		"message":      formattedMessage(event, items, f),
		"anime_name":   "",
		"episode":      "",
		"reason":       "",
		"anime_id":     "",
		"torrent_hash": "",
		"count":        fmt.Sprintf("%d", episodeCount(items)),
		"quality":      "",
		"file_path":    "",
		"timestamp":    time.Now().Format("2006-01-02 15:04"),
		"version":      "",
		"url":          "",
	}

	if len(items) == 1 {
		vars["anime_name"] = items[0].AnimeName
		if !items[0].isPack() && items[0].Number != 0 {
			vars["episode"] = fmt.Sprintf("%d", items[0].Number)
		}
		vars["reason"] = items[0].Reason
		if items[0].AnimeID != 0 {
			vars["anime_id"] = fmt.Sprintf("%d", items[0].AnimeID)
		}
		vars["torrent_hash"] = items[0].TorrentHash
		vars["version"] = items[0].Version
		vars["url"] = items[0].URL
	}

	return vars
}

// nameMark wraps the anime name inside a line of markedLines, so formattedMessage can bold
// the name without guessing where it is; the plain dialect just drops it. A NUL byte never shows
// up in an anime name or a sentence.
const nameMark = "\x00"

func markName(name string) string {
	if name == "" {
		return ""
	}
	return nameMark + name + nameMark
}

// markedLines is {{message}}, one line per run of consecutive episodes of the same anime with the
// same reason, so 24 single-episode torrents completing are "Frieren EPs 1-24 downloaded
// successfully" instead of 24 lines. Episodes are sorted inside each anime before collapsing —
// organize finishes torrents in whatever order they complete, and 3, 1, 2 is still one run. A pack
// adds one line naming only the anime, once per anime however many packs it has in the window.
// Animes keep the order they first appeared in the window. The reason is part of the key: merging
// two failures with different reasons into one line would report only one of them. Each anime
// name is wrapped in nameMark; formattedMessage renders the lines in a preset's dialect.
func markedLines(event Event, items []Episode) []string {
	type groupKey struct {
		animeID int
		name    string // only when there is no id: an id already identifies the anime
		reason  string
		text    string // an alert line: its own group, printed as is
	}
	var order []groupKey
	groups := make(map[groupKey][]Episode)
	for _, it := range items {
		key := groupKey{animeID: it.AnimeID, reason: it.Reason, text: it.Text}
		if it.AnimeID == 0 {
			key.name = it.AnimeName
		}
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], it)
	}

	lines := make([]string, 0, len(items))
	for _, key := range order {
		if key.text != "" {
			lines = append(lines, markName(groups[key][0].AnimeName)+key.text)
			continue
		}
		group := groups[key]
		first := group[0]
		var numbers []int
		hasPack := false
		for _, it := range group {
			if it.isPack() {
				hasPack = true
			} else {
				numbers = append(numbers, it.Number)
			}
		}
		if hasPack {
			_, message := packStrings(markName(first.AnimeName), event, first.Reason)
			lines = append(lines, message)
		}
		if len(numbers) == 0 {
			continue
		}
		slices.Sort(numbers)
		numbers = slices.Compact(numbers)

		start := numbers[0]
		for i := 1; i <= len(numbers); i++ {
			if i < len(numbers) && numbers[i] == numbers[i-1]+1 {
				continue
			}
			_, message := eventStrings(markName(first.AnimeName), start, numbers[i-1], event, first.Reason)
			lines = append(lines, message)
			if i < len(numbers) {
				start = numbers[i]
			}
		}
	}
	return lines
}

// messageFormat is the dialect a preset's service renders {{message}} in (decisions/136). The
// formatted ones put the anime names in bold and, with more than one line, each line behind a
// bullet — a digest of seven animes read as one wall of text on the phone. Everything outside the
// name is escaped for the dialect, so "#I'm Looking For a Zombie" is not a heading and a path with
// underscores is not italics.
type messageFormat struct {
	name      string
	escape    func(string) string
	boldOpen  string
	boldClose string
	bullet    string
	// noBold lists the characters a bold name can't hold in this dialect (Telegram's legacy
	// Markdown has no escaping inside an entity): such a name goes out escaped and not bold.
	noBold string
}

// htmlEscape is the escaping of Slack's mrkdwn and of HTML: only &, < and >, as entities. Not
// html.EscapeString: Slack doesn't decode the &#39; it would make of every apostrophe.
var htmlEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// backslashEscaper escapes each of chars with a backslash.
func backslashEscaper(chars string) func(string) string {
	var pairs []string
	for _, r := range chars {
		pairs = append(pairs, string(r), `\`+string(r))
	}
	return strings.NewReplacer(pairs...).Replace
}

var (
	formatPlain    = messageFormat{name: "plain", escape: func(s string) string { return s }}
	formatMarkdown = messageFormat{
		name: "markdown", escape: backslashEscaper("\\`*_[]<>#~|"),
		boldOpen: "**", boldClose: "**", bullet: "- ",
	}
	// Slack's mrkdwn: *bold* and no list syntax.
	formatSlack = messageFormat{
		name: "slack", escape: htmlEscape,
		boldOpen: "*", boldClose: "*", bullet: "• ", noBold: "*",
	}
	formatTelegramMarkdown = messageFormat{
		name: "telegram markdown", escape: backslashEscaper("_*`["),
		boldOpen: "*", boldClose: "*", bullet: "• ", noBold: "_*`[",
	}
	formatTelegramMarkdownV2 = messageFormat{
		name: "telegram markdownv2", escape: backslashEscaper("_*[]()~`>#+-=|{}.!\\"),
		boldOpen: "*", boldClose: "*", bullet: "• ",
	}
	formatHTML = messageFormat{
		name: "html", escape: htmlEscape,
		boldOpen: "<b>", boldClose: "</b>", bullet: "• ",
	}
)

// formattedMessage renders {{message}} in the given dialect.
func formattedMessage(event Event, items []Episode, f messageFormat) string {
	lines := markedLines(event, items)
	for i, line := range lines {
		var b strings.Builder
		if len(lines) > 1 {
			b.WriteString(f.bullet)
		}
		// markedLines wraps each name in a pair of nameMark: the odd parts are the names.
		for j, part := range strings.Split(line, nameMark) {
			if j%2 == 1 && !strings.ContainsAny(part, f.noBold) {
				b.WriteString(f.boldOpen)
				b.WriteString(f.escape(part))
				b.WriteString(f.boldClose)
			} else {
				b.WriteString(f.escape(part))
			}
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// presetFormat reads the dialect off what the request already tells its service — the preset's
// own switch where the service has one, its webhook URL where the service always renders. No
// sign means plain text: asterisks would show up as is in a service that does not render them.
//   - ntfy: a Markdown / X-Markdown / md header set to yes, true or 1, or Content-Type text/markdown
//   - Telegram: the body's "parse_mode" (Markdown, MarkdownV2 or HTML)
//   - Pushover: "html": 1 in the body
//   - Gotify: "contentType": "text/markdown" in the body's extras; Apprise: "format": "markdown"
//   - Discord and Slack: their webhook URL (both always render)
// reDiscordWebhookPath matches /api/webhooks/ and the versioned /api/v10/webhooks/.
var reDiscordWebhookPath = regexp.MustCompile(`^/api/(v\d+/)?webhooks/`)

func presetFormat(preset files.WebhookPreset) messageFormat {
	for k, v := range preset.Headers {
		value := strings.ToLower(strings.TrimSpace(v))
		switch strings.ToLower(k) {
		case "x-markdown", "markdown", "md":
			if value == "yes" || value == "true" || value == "1" {
				return formatMarkdown
			}
		case "content-type":
			if strings.Contains(value, "text/markdown") {
				return formatMarkdown
			}
		}
	}

	// Telegram takes parse_mode in a JSON body, a form body or the URL's query.
	body := strings.ToLower(strings.Join(strings.Fields(preset.Body), ""))
	switch params := body + " " + strings.ToLower(preset.URL); {
	case strings.Contains(params, `"parse_mode":"markdownv2"`), strings.Contains(params, "parse_mode=markdownv2"):
		return formatTelegramMarkdownV2
	case strings.Contains(params, `"parse_mode":"markdown"`), strings.Contains(params, "parse_mode=markdown"):
		return formatTelegramMarkdown
	case strings.Contains(params, `"parse_mode":"html"`), strings.Contains(params, "parse_mode=html"):
		return formatHTML
	case strings.Contains(body, `"html":1`), strings.Contains(body, `"html":"1"`):
		return formatHTML
	case strings.Contains(body, `"contenttype":"text/markdown"`), strings.Contains(body, `"format":"markdown"`),
		strings.Contains(body, `"markdown":true`): // ntfy's JSON publishing
		return formatMarkdown
	}

	if u, err := url.Parse(preset.URL); err == nil {
		host := strings.ToLower(u.Hostname())
		switch {
		case (host == "discord.com" || host == "discordapp.com" || strings.HasSuffix(host, ".discord.com")) &&
			reDiscordWebhookPath.MatchString(u.Path):
			return formatMarkdown
		// Only incoming webhooks render mrkdwn: Workflow Builder's /triggers/ and /workflows/ hand
		// the text to plain-text steps.
		case host == "hooks.slack.com" && strings.HasPrefix(u.Path, "/services/"):
			return formatSlack
		}
	}
	return formatPlain
}

func batchTitle(event Event, items []Episode) string {
	if isAlert(event) {
		return alertTitle(event, items)
	}
	if len(items) == 1 {
		if items[0].isPack() {
			title, _ := packStrings(items[0].AnimeName, event, items[0].Reason)
			return title
		}
		title, _ := eventStrings(items[0].AnimeName, items[0].Number, items[0].Number, event, items[0].Reason)
		return title
	}
	// Counts episodes, not items: one item can be a whole pack.
	count := episodeCount(items)
	switch event {
	case NewEpisode:
		return fmt.Sprintf("%d new episodes detected", count)
	case DownloadFailed:
		return fmt.Sprintf("%d episodes failed to download", count)
	case DownloadCompleted:
		return fmt.Sprintf("%d episodes downloaded", count)
	case EpisodeDeleted:
		return fmt.Sprintf("%d episodes deleted", count)
	}
	return ""
}

// isAlert reports whether the event is one of the alert events, whose items are lines of Text.
func isAlert(event Event) bool {
	return event >= LibraryMissing
}

// alertTitle is the title of an alert event's notification. It doesn't name a count of episodes:
// an alert item is a line about the library or the daemon, and a window of two of them is still
// one problem to look at.
func alertTitle(event Event, items []Episode) string {
	switch event {
	case LibraryMissing:
		return "Library folder is gone"
	case DaemonCrashed:
		return "AutoAnimeDownloader crashed"
	case CheckFailing:
		// The latest item wins: a window holding both the failure and the recovery ends recovered.
		if items[len(items)-1].Reason == ReasonRecovered {
			return "Checks are back to normal"
		}
		return "Checks are failing"
	case UpdateAvailable:
		return "Update available"
	case DiskLow:
		for _, it := range items {
			if it.Reason == DiskBlocked {
				return "Downloads stopped: disk full"
			}
		}
		return "Disk almost full"
	case EpisodeLimitReached:
		if len(items) > 1 {
			return fmt.Sprintf("%d animes hit the episode limit", len(items))
		}
		return "Episode limit reached"
	case EpisodeStuck:
		if n := episodeCount(items); n > 1 {
			return fmt.Sprintf("%d episodes are not downloading", n)
		}
		return "Episode is not downloading"
	case SeasonComplete:
		if len(items) > 1 {
			return fmt.Sprintf("%d animes ready to binge", len(items))
		}
		return "Ready to binge"
	case UnwatchedBacklog:
		if len(items) > 1 {
			return fmt.Sprintf("%d animes waiting for you to watch", len(items))
		}
		return "Waiting for you to watch"
	case LeftoverFiles:
		var total uint64
		for _, it := range items {
			total += it.Bytes
		}
		return Gigabytes(total) + " of watched anime still on disk"
	case UntrackedFiles:
		// A system alert: no source filter drops its lines, so this is the whole finding.
		var total uint64
		for _, it := range items {
			total += it.Bytes
		}
		return Gigabytes(total) + " on disk the daemon no longer tracks"
	}
	return ""
}

// GiB is the unit of min_free_disk_gb. The daemon's disk checks and the sizes the notifications
// print both use it, so the threshold a message names is the one the check applied.
const GiB = 1 << 30

// Gigabytes is a size in GiB, the unit min_free_disk_gb is in, written as GB like the config screen.
func Gigabytes(bytes uint64) string {
	return fmt.Sprintf("%.1f GB", float64(bytes)/float64(GiB))
}

func failureReason(reason string) string {
	if reason == "" {
		return "all attempts failed"
	}
	return reason
}

// eventStrings returns the title and the message line for episodes first..last of one anime;
// first == last is a single episode.
func eventStrings(animeName string, first, last int, event Event, reason string) (title, message string) {
	episodes := fmt.Sprintf("EP %d", first)
	if last != first {
		episodes = fmt.Sprintf("EPs %d-%d", first, last)
	}
	switch event {
	case NewEpisode:
		if last != first {
			return "New episodes detected",
				fmt.Sprintf("%s %s detected, starting download", animeName, episodes)
		}
		return "New episode detected",
			fmt.Sprintf("%s %s detected, starting download", animeName, episodes)
	case DownloadFailed:
		return "Download failed",
			fmt.Sprintf("%s %s failed: %s", animeName, episodes, failureReason(reason))
	case DownloadCompleted:
		return "Download completed",
			fmt.Sprintf("%s %s downloaded successfully", animeName, episodes)
	case EpisodeDeleted:
		if last != first {
			return "Episodes deleted",
				fmt.Sprintf("%s %s were removed from the library", animeName, episodes)
		}
		return "Episode deleted",
			fmt.Sprintf("%s %s was removed from the library", animeName, episodes)
	case EpisodeStuck:
		// The title comes from alertTitle; the reason already carries how long ("for 2 days").
		return "", fmt.Sprintf("%s %s: %s", animeName, episodes, reason)
	}
	return "", ""
}

// packStrings is eventStrings for a batch pack: the text names the anime only, no episode numbers —
// a pack is "Frieren", whatever range its name claims and whichever of its episodes were pending.
func packStrings(animeName string, event Event, reason string) (title, message string) {
	switch event {
	case NewEpisode:
		return "New episodes detected",
			fmt.Sprintf("New episodes of %s detected, starting download", animeName)
	case DownloadFailed:
		return "Download failed",
			fmt.Sprintf("%s failed: %s", animeName, failureReason(reason))
	case DownloadCompleted:
		return "Download completed",
			fmt.Sprintf("%s downloaded successfully", animeName)
	case EpisodeDeleted:
		return "Episodes deleted",
			fmt.Sprintf("Episodes of %s were removed from the library", animeName)
	}
	return "", ""
}

// jsonEscape returns the value ready to be pasted INSIDE a JSON string (without the outer
// quotes). An anime name with quotes, a backslash, or the batching \n would break the body of
// presets that embed {{message}} in JSON (Discord, Slack, Telegram, Gotify, Pushover, Apprise):
// the service would answer 400 and the notification would vanish with no explanation in the log.
func jsonEscape(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil { // json.Marshal of a string does not fail; if it did, the raw value beats nothing
		return value
	}
	return string(encoded[1 : len(encoded)-1])
}

// escapeVarsForJSON applies jsonEscape to every variable. Used only on the body, and only when
// the preset declares itself JSON: the URL has its own escaping rules and a plain-text body
// (ntfy's is raw `{{message}}`) must receive a real \n.
func escapeVarsForJSON(vars map[string]string) map[string]string {
	escaped := make(map[string]string, len(vars))
	for k, v := range vars {
		escaped[k] = jsonEscape(v)
	}
	return escaped
}

// escapeVarsForDialect escapes every variable but {{message}} (already rendered in the dialect by
// formattedMessage) for the preset's dialect. Body only, like the JSON escaping: the body is what
// the service parses as Markdown or HTML — a Telegram MarkdownV2 body `*{{title}}*` refuses the
// "." of "3.5 GB of watched anime still on disk" — while ntfy's title travels in a plain header
// where an escape would show up as a backslash.
func escapeVarsForDialect(vars map[string]string, f messageFormat) map[string]string {
	escaped := make(map[string]string, len(vars))
	for k, v := range vars {
		if k != "message" {
			v = f.escape(v)
		}
		escaped[k] = v
	}
	return escaped
}

func presetIsJSON(preset files.WebhookPreset) bool {
	for k, v := range preset.Headers {
		if strings.EqualFold(k, "Content-Type") && strings.Contains(strings.ToLower(v), "json") {
			return true
		}
	}
	return false
}

// RenderedWebhook is a preset with its variables filled in: exactly what fireWebhook sends, and
// what PreviewWebhook shows.
type RenderedWebhook struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

func renderWebhook(preset files.WebhookPreset, vars map[string]string) RenderedWebhook {
	bodyVars := escapeVarsForDialect(vars, presetFormat(preset))
	if presetIsJSON(preset) {
		bodyVars = escapeVarsForJSON(bodyVars)
	}
	headers := make(map[string]string, len(preset.Headers))
	for k, v := range preset.Headers {
		// A header with \n makes net/http reject the whole request. ntfy uses
		// `Title: {{title}}`, and nothing stops someone from putting {{message}} in a header.
		headers[k] = strings.NewReplacer("\n", " ", "\r", " ").Replace(interpolate(v, vars))
	}
	return RenderedWebhook{
		Method:  preset.Method,
		URL:     interpolate(preset.URL, vars),
		Headers: headers,
		Body:    interpolate(preset.Body, bodyVars),
	}
}

// PreviewWebhook renders a preset with the same sample variables as the test fire, without sending
// anything. The preset does not have to be saved: the UI previews the form as it is being edited.
func PreviewWebhook(preset files.WebhookPreset) RenderedWebhook {
	return renderWebhook(preset, testVars(preset))
}

// fireWebhook fires a preset and returns what went wrong. Automatic delivery ignores the
// return (the log already records it); the "Test" button needs it, or it would report success
// while the service refused the token — see decisions/086.
func fireWebhook(preset files.WebhookPreset, vars map[string]string) error {
	rendered := renderWebhook(preset, vars)

	req, err := http.NewRequest(rendered.Method, rendered.URL, strings.NewReader(rendered.Body))
	if err != nil {
		err = redactURLError(err)
		logger.Logger.Error().Err(err).Str("webhook", preset.Name).Msg("Failed to build webhook request")
		return err
	}
	for k, v := range rendered.Headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		err = redactURLError(err)
		logger.Logger.Error().Err(err).Str("webhook", preset.Name).Msg("Webhook request failed")
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		logger.Logger.Warn().
			Str("webhook", preset.Name).
			Int("status", resp.StatusCode).
			Msg("Webhook returned error status")
		return fmt.Errorf("webhook %q returned status %d", preset.Name, resp.StatusCode)
	}
	return nil
}

// redactURLError cuts the URL inside a net/http error down to scheme and host. *url.Error prints
// the whole URL, and a webhook URL carries its credential: in the path (Discord, Slack) or as the
// path (Telegram's bot<token>). Unredacted, a failed fire wrote the token to daemon.log and to the
// Test button's toast.
func redactURLError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	redacted := *urlErr
	redacted.URL = redactWebhookURL(urlErr.URL)
	return &redacted
}

func redactWebhookURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "<webhook url>"
	}
	return parsed.Scheme + "://" + parsed.Host + "/<redacted>"
}

// SourceStandalone is the WebhookPreset.AnimeSources key of the standalone animes.
const SourceStandalone = "standalone"

// AccountSource is the WebhookPreset.AnimeSources key of a list account — the same "<source>:<user>"
// the dashboard user filter puts in its URL, so one account is spelled the same everywhere.
func AccountSource(source, username string) string {
	return source + ":" + username
}

// SourceResolver answers, for each anime id, its sources: the keys of the configured accounts
// known to have it on their list plus SourceStandalone when it is tracked as standalone. An id
// missing from the map is UNKNOWN, and an unknown anime reaches every filtered webhook (fail-open):
// a spare push beats a lost download_completed whose library scan never runs. It is resolved at
// fire time, not stored on the episode record, so records written before the filter existed work
// too (decisions/126). It must not block: Flush runs it on shutdown.
type SourceResolver func(cfg *files.Config, animeIDs []int) map[int][]string

var (
	resolverMu     sync.RWMutex
	sourceResolver SourceResolver
)

// SetSourceResolver wires the resolver. The daemon sets it at boot (it needs AniList and the
// standalone file, which this package doesn't know); without one every anime is unknown, so every
// filtered webhook gets everything.
func SetSourceResolver(r SourceResolver) {
	resolverMu.Lock()
	defer resolverMu.Unlock()
	sourceResolver = r
}

func resolveSources(cfg *files.Config, items []Episode) map[int][]string {
	resolverMu.RLock()
	r := sourceResolver
	resolverMu.RUnlock()
	if r == nil {
		return nil
	}
	var ids []int
	for _, it := range items {
		if it.AnimeID != 0 && !slices.Contains(ids, it.AnimeID) {
			ids = append(ids, it.AnimeID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return r(cfg, ids)
}

// itemsFor keeps the items a preset wants: all of them when it has no AnimeSources, otherwise those
// whose anime has at least one of the preset's sources (OR), plus those whose anime is unknown
// (fail-open — see SourceResolver).
func itemsFor(preset files.WebhookPreset, items []Episode, sources map[int][]string) []Episode {
	if len(preset.AnimeSources) == 0 {
		return items
	}
	var kept []Episode
	for _, it := range items {
		known, ok := sources[it.AnimeID]
		if !ok || it.AnimeID == 0 || slices.ContainsFunc(known, func(s string) bool { return slices.Contains(preset.AnimeSources, s) }) {
			kept = append(kept, it)
		}
	}
	return kept
}

// batch accumulates the items of one event's window. The timer is stored with it so Flush can
// cancel it: without that, the shutdown flush and the timer would race on the same queue.
type batch struct {
	items []Episode
	timer *time.Timer
	cfg   *files.Config
}

var (
	batchMu      sync.Mutex
	pendingBatch = make(map[Event]*batch)
)

// Notify fires webhooks subscribed to the given event in background goroutines.
// No-op if cfg is nil or has no webhooks.
//
// With cfg.Notifications.BatchWindowSeconds > 0 the event enters a per-event-type queue and
// leaves with the others of the same window, as a single webhook. A library backfill fires one
// DownloadCompleted per torrent (77 in a real case) and services such as ntfy.sh answer 429
// past a certain volume — see decisions/047.
func Notify(cfg *files.Config, event Event, it Episode) {
	NotifyAll(cfg, event, []Episode{it})
}

// NotifyAll delivers several items of one event at once. With batching off each item is its own
// webhook, as it always was — a deletion of two animes is two pushes, each with its {{anime_id}}
// and {{torrent_hash}} filled. What makes a pack one push and one Jellyfin/Plex scan is that the
// caller hands it as ONE item (PackSize), not that its items share a call (decisions/124).
// With a batch window the items join the window like any other. An alert event's items are one
// webhook either way: they come from a single evaluation, not from N separate occurrences.
func NotifyAll(cfg *files.Config, event Event, items []Episode) {
	if cfg == nil || len(cfg.Notifications.Webhooks) == 0 || len(items) == 0 {
		return
	}

	window := time.Duration(cfg.Notifications.BatchWindowSeconds) * time.Second
	if window <= 0 {
		// An alert's items come from ONE evaluation (three stuck episodes of a pass, the animes at
		// the limit): they are one push even with batching off.
		if isAlert(event) {
			fireBatch(event, items, cfg, false)
			return
		}
		for _, it := range items {
			fireBatch(event, []Episode{it}, cfg, false)
		}
		return
	}

	batchMu.Lock()
	defer batchMu.Unlock()

	if b, ok := pendingBatch[event]; ok {
		b.items = append(b.items, items...)
		// The window's webhooks (and accounts, for the source filter) are those of the last config
		// seen: if the user edited the presets mid-window, the latest one wins.
		b.cfg = cfg
		return
	}

	b := &batch{items: slices.Clone(items), cfg: cfg}
	pendingBatch[event] = b
	b.timer = time.AfterFunc(window, func() { flushEvent(event, false) })
}

// Flush fires everything currently waiting in a window and ONLY returns once the requests have
// finished. Called on daemon shutdown: without it a whole window of notifications would die
// with the process — and firing in a goroutine on shutdown would be the same as not firing,
// because the process exits before they run.
func Flush() {
	batchMu.Lock()
	events := make([]Event, 0, len(pendingBatch))
	for event := range pendingBatch {
		events = append(events, event)
	}
	batchMu.Unlock()

	for _, event := range events {
		flushEvent(event, true)
	}
}

func flushEvent(event Event, wait bool) {
	batchMu.Lock()
	b, ok := pendingBatch[event]
	if !ok {
		batchMu.Unlock()
		return
	}
	delete(pendingBatch, event)
	if b.timer != nil {
		b.timer.Stop()
	}
	batchMu.Unlock()

	fireBatch(event, b.items, b.cfg, wait)
}

// fireBatch sends the items to every preset subscribed to the event. A preset filtered by source
// gets only its share of the items, with the template variables built from that share — a window
// of 3 completions where 1 is the filtered account's reads as that 1, not as "3 episodes".
// The sources are looked up here, at fire time, not stored on the record (decisions/126).
//
// Without wait it returns at once: with batching off this runs on the verification pass's
// goroutine, and the requests themselves take up to the client timeout.
func fireBatch(event Event, items []Episode, cfg *files.Config, wait bool) {
	if len(items) == 0 || cfg == nil {
		return
	}
	eventStr := eventString(event)
	var presets []files.WebhookPreset
	filtered := false
	for _, preset := range cfg.Notifications.Webhooks {
		if slices.Contains(preset.Events, eventStr) {
			presets = append(presets, preset)
			filtered = filtered || len(preset.AnimeSources) > 0
		}
	}
	if len(presets) == 0 {
		return
	}

	send := func() {
		// Only asked when some preset filters: an install with no filter never pays the lookup.
		var sources map[int][]string
		if filtered {
			sources = resolveSources(cfg, items)
		}
		var wg sync.WaitGroup
		for _, preset := range presets {
			mine := itemsFor(preset, items, sources)
			if len(mine) == 0 {
				continue
			}
			vars := buildBatchVars(event, mine, presetFormat(preset))
			wg.Add(1)
			go func(p files.WebhookPreset) {
				defer wg.Done()
				fireWebhook(p, vars)
			}(preset)
		}
		wg.Wait()
	}
	if wait {
		send()
	} else {
		go send()
	}
}

// ErrWebhookNotFound distinguishes "this preset does not exist" (404) from "the preset exists
// and delivery failed" (502). Without the distinction the handler would return 404 for a token
// the service refused.
var ErrWebhookNotFound = errors.New("webhook not found")

// sampleEpisode fills the variables of a test fire, so a template using any of them shows
// something instead of a blank.
var sampleEpisode = Episode{
	AnimeID:     154587,
	AnimeName:   "Test Anime",
	Number:      5,
	TorrentHash: strings.Repeat("0", 40),
}

// testVars are the variables of a test fire and of the preview: the sample episode fills every
// variable, but {{title}} and {{message}} say it is a test — a real-looking "EP 5 downloaded
// successfully" on the phone reads as a download that happened.
//
// The message is escaped for the preset's dialect like a real one: a Telegram MarkdownV2 preset
// refuses a bare "." and the Test button would report a failure real sends don't have (decisions/086).
func testVars(preset files.WebhookPreset) map[string]string {
	f := presetFormat(preset)
	vars := buildBatchVars(DownloadCompleted, []Episode{sampleEpisode}, f)
	vars["title"] = "Test notification"
	vars["message"] = f.escape("This is a test notification from AutoAnimeDownloader. If you can see it, this webhook works.")
	return vars
}

// FireTestWebhook fires one named webhook with sample variables. Returns ErrWebhookNotFound if the
// preset does not exist, or the delivery error if the service refused it.
func FireTestWebhook(cfg *files.Config, name string) error {
	for _, preset := range cfg.Notifications.Webhooks {
		if preset.Name == name {
			return fireWebhook(preset, testVars(preset))
		}
	}
	return fmt.Errorf("%w: %q", ErrWebhookNotFound, name)
}
