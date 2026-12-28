<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import Checkbox from "../components/ui/Checkbox.svelte";
  import {
    getConfig,
    updateConfig,
    testWebhook,
    previewWebhook,
    type Config,
    type RenderedWebhook,
    type WebhookPreset,
  } from "../lib/api/client.js";
  import Loading from "../components/Loading.svelte";
  import Input from "../components/Input.svelte";
  import { toast } from "../lib/stores/toast.js";
  import * as m from "../lib/i18n/messages.js";
  import { locale } from "../lib/stores/locale.js";
  import { setUnsaved, snapshot } from "../lib/stores/unsavedChanges.js";
  import { sourceOptions, toggleSource, type SourceOption } from "../lib/domain/webhookSources.js";
  import { accountLabel } from "../lib/utils/status.js";
  import { EVENT_GROUPS, MESSAGE_PRESET_EVENTS, eventLabel, groupLabel } from "../lib/domain/notificationEvents.js";

  $: T = $locale && {
    title: m.notifications_title(),
    subtitle: m.notifications_subtitle(),
    loading: m.notifications_loading(),
    sectionWebhooks: m.notifications_section_webhooks(),
    btnAdd: m.notifications_btn_add(),
    btnTest: m.notifications_btn_test(),
    btnPreview: m.notifications_btn_preview(),
    previewTitle: m.notifications_preview_title(),
    btnRemove: m.notifications_btn_remove(),
    btnConfirm: m.notifications_btn_confirm(),
    btnCancel: m.common_cancel(),
    btnSave: m.config_btn_save(),
    btnSaving: m.config_btn_saving(),
    labelName: m.notifications_label_name(),
    labelMethod: m.notifications_label_method(),
    labelUrl: m.notifications_label_url(),
    labelHeaders: m.notifications_label_headers(),
    labelBody: m.notifications_label_body(),
    presetLabel: m.notifications_preset_label(),
    btnEdit: m.notifications_btn_edit(),
    btnDuplicate: m.notifications_btn_duplicate(),
    sectionBatch: m.notifications_section_batch(),
    labelBatchWindow: m.notifications_label_batch_window(),
    hintBatchWindow: m.notifications_hint_batch_window(),
    labelEvents: m.notifications_label_events(),
    labelSources: m.notifications_label_sources(),
    hintSources: m.notifications_hint_sources(),
    sourceAll: m.notifications_source_all(),
    sourceStandalone: m.status_filter_standalone(),
  };

  // Source filter options come from the accounts in the config, plus whatever the open webhook
  // still points at that is no longer configured (so it can be unchecked).
  $: webhookSourceOptions = sourceOptions(
    fullConfig?.anilist_usernames ?? [],
    fullConfig?.mal_usernames ?? [],
    newWebhook.anime_sources ?? [],
  );

  function sourceLabel(opt: SourceOption): string {
    switch (opt.kind) {
      case 'account':
        return accountLabel(opt);
      case 'standalone':
        return (T && T.sourceStandalone) || '';
      default:
        return m.notifications_source_stale({ key: opt.key });
    }
  }

  // The checkboxes, under their group headings; an empty group isn't shown.
  $: eventGroups = $locale && EVENT_GROUPS.filter(g => g.events.length > 0).map(g => ({
    label: groupLabel(g.group),
    events: g.events.map(value => ({ value, label: eventLabel(value) })),
  }));

  const WEBHOOK_PRESETS: Record<string, WebhookPreset> = {
    ntfy:     { name: 'ntfy',     url: 'https://ntfy.sh/CHANGE_ME',                                    method: 'POST', headers: { Title: '{{title}}', Priority: 'default', Markdown: 'yes' }, body: '{{message}}',                                                                                                                                            events: [...MESSAGE_PRESET_EVENTS] },
    gotify:   { name: 'Gotify',   url: 'http://YOUR_GOTIFY_URL/message?token=CHANGE_ME',               method: 'POST', headers: { 'Content-Type': 'application/json' },               body: '{"title":"{{title}}","message":"{{message}}","priority":5,"extras":{"client::display":{"contentType":"text/markdown"}}}',                                                                                            events: [...MESSAGE_PRESET_EVENTS] },
    discord:  { name: 'Discord',  url: 'https://discord.com/api/webhooks/CHANGE_ME',                   method: 'POST', headers: { 'Content-Type': 'application/json' },               body: '{"content":"**{{title}}**\\n{{message}}"}',                                                                                                              events: [...MESSAGE_PRESET_EVENTS] },
    telegram: { name: 'Telegram', url: 'https://api.telegram.org/botCHANGE_TOKEN/sendMessage',         method: 'POST', headers: { 'Content-Type': 'application/json' },               body: '{"chat_id":"CHANGE_CHAT_ID","text":"*{{title}}*\\n{{message}}","parse_mode":"Markdown"}',                                                                events: [...MESSAGE_PRESET_EVENTS] },
    pushover: { name: 'Pushover', url: 'https://api.pushover.net/1/messages.json',                     method: 'POST', headers: { 'Content-Type': 'application/json' },               body: '{"token":"CHANGE_APP_TOKEN","user":"CHANGE_USER_KEY","title":"{{title}}","message":"{{message}}","html":1}',                                                      events: [...MESSAGE_PRESET_EVENTS] },
    slack:    { name: 'Slack',    url: 'https://hooks.slack.com/services/CHANGE_ME',                   method: 'POST', headers: { 'Content-Type': 'application/json' },               body: '{"text":"*{{title}}*\\n{{message}}"}',                                                                                                                   events: [...MESSAGE_PRESET_EVENTS] },
    apprise:  { name: 'Apprise',  url: 'http://YOUR_APPRISE_URL/notify/CHANGE_TAG',                    method: 'POST', headers: { 'Content-Type': 'application/json' },               body: '{"title":"{{title}}","body":"{{message}}","format":"markdown"}',                                                                                                             events: [...MESSAGE_PRESET_EVENTS] },
    // Not notifications: they trigger a library scan. Only on download_completed and episode_deleted —
    // there is nothing to scan when the episode was only detected or the download failed.
    // Jellyfin: not X-Emby-Token — Jellyfin 12 ships with legacy authorization off and answers it 401.
    jellyfin: { name: 'Jellyfin', url: 'http://YOUR_JELLYFIN_URL/Library/Refresh',                     method: 'POST', headers: { Authorization: 'MediaBrowser Token="CHANGE_API_KEY"' }, body: '',                                                                                                                                                      events: ['download_completed', 'episode_deleted'] },
    plex:     { name: 'Plex',     url: 'http://YOUR_PLEX_URL/library/sections/CHANGE_ID/refresh?X-Plex-Token=CHANGE_TOKEN', method: 'GET', headers: {},                                 body: '',                                                                                                                                                      events: ['download_completed', 'episode_deleted'] },
  };

  const bodyPlaceholder = '{"message":"{{message}}"}';
  const varsHint = 'Variables: {{title}}, {{message}}, {{anime_name}}, {{episode}}, {{reason}}, {{anime_id}}, {{torrent_hash}}, {{count}}, {{timestamp}}, {{version}}, {{url}}';

  let fullConfig: Config | null = null;
  let notifications: { webhooks: WebhookPreset[]; batch_window_seconds: number } = { webhooks: [], batch_window_seconds: 0 };
  let savedWebhookNames = new Set<string>();
  let loading = true;
  let saving = false;

  let showWebhookForm = false;
  let editingIndex: number | null = null;
  let newWebhook: WebhookPreset = { name: '', url: '', method: 'POST', headers: {}, body: '', events: [...MESSAGE_PRESET_EVENTS] };

  // Headers become a list of pairs WHILE the form is open, and only become
  // Record<string,string> again on Confirm. The object is no good for editing: renaming a
  // key in a Record is deleting and recreating the entry, and the row jumps place on every
  // keystroke. See decisions/087.
  let headerRows: { key: string; value: string }[] = [{ key: '', value: '' }];

  // The rendered form. Any edit makes it stale, so it is dropped instead of shown out of date.
  let preview: RenderedWebhook | null = null;
  $: newWebhook, headerRows, (preview = null);

  const toRows = (headers: Record<string, string>) =>
    Object.entries(headers).map(([key, value]) => ({ key, value }));

  // A nameless row is discarded: + adds an empty row, and leaving without filling it must
  // not save a "" header.
  const fromRows = (rows: { key: string; value: string }[]) =>
    Object.fromEntries(rows.filter(r => r.key.trim()).map(r => [r.key.trim(), r.value]));

  // Unsaved = the list differs from what was loaded/saved, OR the open form differs from what it
  // opened with (its edits are lost on leaving too). Compared by value, so undoing an edit — or
  // opening the form and touching nothing — is not dirty. The form is compared through `fromRows`,
  // the same shape Confirm would produce: a blank header row is not a change.
  let baseline = "";
  let formBaseline = "";
  const formSnapshot = (hook: WebhookPreset, rows: { key: string; value: string }[]) =>
    snapshot({ ...hook, headers: fromRows(rows) });

  $: listDirty = baseline !== "" && snapshot(notifications) !== baseline;
  $: formDirty = showWebhookForm && formSnapshot(newWebhook, headerRows) !== formBaseline;
  $: setUnsaved("notifications", listDirty || formDirty);
  onDestroy(() => setUnsaved("notifications", false));

  function resetForm() {
    newWebhook = { name: '', url: '', method: 'POST', headers: {}, body: '', events: [...MESSAGE_PRESET_EVENTS] };
    headerRows = [{ key: '', value: '' }];
    editingIndex = null;
    showWebhookForm = false;
  }

  function openNewForm() {
    showWebhookForm = true;
    formBaseline = formSnapshot(newWebhook, headerRows);
  }

  function applyPreset(key: string) {
    // The source filter isn't part of a preset: picking one keeps what was already chosen.
    newWebhook = { ...WEBHOOK_PRESETS[key], anime_sources: newWebhook.anime_sources };
    headerRows = toRows(WEBHOOK_PRESETS[key].headers);
  }

  // Deep copy into the form: editing the form must not touch the listed webhook until Confirm.
  function openForm(source: WebhookPreset) {
    newWebhook = { ...source, headers: { ...source.headers }, events: [...(source.events ?? [])], anime_sources: [...(source.anime_sources ?? [])] };
    headerRows = toRows(source.headers);
    showWebhookForm = true;
    formBaseline = formSnapshot(newWebhook, headerRows);
  }

  function editWebhook(index: number) {
    openForm(notifications.webhooks[index]);
    editingIndex = index;
  }

  // Opens the form as a NEW webhook with the source's settings; nothing joins the list until
  // Confirm, so Cancel leaves no stray copy behind.
  function duplicateWebhook(index: number) {
    const source = notifications.webhooks[index];
    openForm({ ...source, name: m.notifications_copy_name({ name: source.name }) });
    editingIndex = null;
  }

  // The name is the webhook's identity: the test endpoint fires the first webhook with that
  // name, so two with the same name would make Test hit the wrong one.
  $: nameTaken = notifications.webhooks.some((h, i) => i !== editingIndex && h.name.trim() === newWebhook.name.trim());

  function confirmWebhook() {
    if (!newWebhook.name || !newWebhook.url || nameTaken) return;
    const webhook = { ...newWebhook, headers: fromRows(headerRows) };
    if (editingIndex !== null) {
      notifications.webhooks = notifications.webhooks.map((h, i) => i === editingIndex ? webhook : h);
    } else {
      notifications.webhooks = [...notifications.webhooks, webhook];
    }
    resetForm();
  }

  function removeWebhook(index: number) {
    notifications.webhooks = notifications.webhooks.filter((_, i) => i !== index);
  }

  async function testWebhookHandler(name: string) {
    try {
      await testWebhook(name);
      toast.success(m.notifications_toast_test_ok({ name }));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : m.notifications_toast_test_err());
    }
  }

  async function previewWebhookHandler() {
    try {
      const rendered = await previewWebhook({ ...newWebhook, headers: fromRows(headerRows) });
      preview = rendered;
    } catch (e) {
      toast.error(e instanceof Error ? e.message : m.notifications_toast_preview_err());
    }
  }

  function addHeaderRow() {
    headerRows = [...headerRows, { key: '', value: '' }];
  }

  function removeHeaderRow(index: number) {
    headerRows = headerRows.filter((_, i) => i !== index);
  }

  async function loadNotifications() {
    loading = true;
    try {
      fullConfig = await getConfig();
      notifications = fullConfig.notifications ?? { webhooks: [], batch_window_seconds: 0 };
      savedWebhookNames = new Set(notifications.webhooks.map(h => h.name));
      baseline = snapshot(notifications);
    } finally {
      loading = false;
    }
  }

  async function saveNotifications() {
    if (!fullConfig) return;
    saving = true;
    try {
      await updateConfig({ ...fullConfig, notifications });
      fullConfig = await getConfig();
      notifications = fullConfig.notifications ?? { webhooks: [], batch_window_seconds: 0 };
      savedWebhookNames = new Set(notifications.webhooks.map(h => h.name));
      baseline = snapshot(notifications);
      toast.success(m.notifications_toast_saved());
    } catch (e) {
      toast.error(e instanceof Error ? e.message : m.notifications_toast_save_err());
    } finally {
      saving = false;
    }
  }

  onMount(loadNotifications);
</script>

<div class="max-w-2xl mx-auto">
  <div class="mb-6">
    <h1 class="text-2xl font-bold text-heading">{T && T.title}</h1>
    <p class="text-subtle text-sm mt-1">{T && T.subtitle}</p>
  </div>

  {#if loading}
    <Loading />
  {:else}
    <div class="flex flex-col gap-6">
      <div class="flex flex-col rounded-card border border-default bg-sunken">
        <div class="flex flex-col gap-4 p-5">
          <h2 class="text-sm font-semibold text-subtle uppercase tracking-wider">{T && T.sectionBatch}</h2>

          <Input
            id="batch_window_seconds"
            label={T && T.labelBatchWindow || ""}
            subtitle={T && T.hintBatchWindow || ""}
            type="number"
            bind:value={notifications.batch_window_seconds}
            min="0"
          />
        </div>
      </div>

      <div class="flex flex-col rounded-card border border-default bg-sunken">
        <div class="flex flex-col gap-4 p-5">
          <h2 class="text-sm font-semibold text-subtle uppercase tracking-wider">{T && T.sectionWebhooks}</h2>

          {#if notifications.webhooks.length > 0}
            <div class="flex flex-col gap-2">
              {#each notifications.webhooks as hook, i}
                <div class="flex items-center justify-between gap-2 px-3 py-2 rounded-md bg-card border border-default">
                  <div class="flex-1 min-w-0">
                    <span class="text-sm font-medium text-heading">{hook.name}</span>
                    <span class="text-xs text-subtle ml-2 truncate">{hook.url.length > 50 ? hook.url.slice(0, 50) + '…' : hook.url}</span>
                  </div>
                  <div class="flex gap-2 shrink-0">
                    {#if savedWebhookNames.has(hook.name)}
                      <button
                        type="button"
                        on:click={() => testWebhookHandler(hook.name)}
                        class="inline-flex items-center px-2 py-1 rounded text-xs border border-default text-body hover:bg-control transition-colors"
                      >
                        {T && T.btnTest}
                      </button>
                    {/if}
                    <button
                      type="button"
                      on:click={() => editWebhook(i)}
                      class="inline-flex items-center px-2 py-1 rounded text-xs border border-default text-body hover:bg-control transition-colors"
                    >
                      {T && T.btnEdit}
                    </button>
                    <button
                      type="button"
                      on:click={() => duplicateWebhook(i)}
                      class="inline-flex items-center px-2 py-1 rounded text-xs border border-default text-body hover:bg-control transition-colors"
                    >
                      {T && T.btnDuplicate}
                    </button>
                    <button
                      type="button"
                      on:click={() => removeWebhook(i)}
                      class="inline-flex items-center px-2 py-1 rounded text-xs border border-danger-tint/28 text-danger hover:bg-danger-tint/12 transition-colors"
                    >
                      {T && T.btnRemove}
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}

          {#if !showWebhookForm}
            <button
              type="button"
              on:click={openNewForm}
              class="inline-flex items-center gap-1 px-3 py-2 rounded-md border border-dashed border-default text-body hover:bg-control text-sm transition-colors w-fit"
            >
              + {T && T.btnAdd}
            </button>
          {:else}
            <div class="flex flex-col gap-3 p-4 rounded-md border border-default bg-card">
              <div>
                <p class="text-xs text-subtle mb-2">{T && T.presetLabel}</p>
                <div class="flex flex-wrap gap-2">
                  {#each Object.keys(WEBHOOK_PRESETS) as key}
                    <button
                      type="button"
                      on:click={() => applyPreset(key)}
                      class="px-3 py-1 rounded-full text-xs border border-default text-body hover:bg-control transition-colors"
                    >
                      {WEBHOOK_PRESETS[key].name}
                    </button>
                  {/each}
                </div>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div class="flex flex-col gap-1">
                  <label for="webhook-name" class="text-xs font-medium text-heading">{T && T.labelName}</label>
                  <input
                    id="webhook-name"
                    type="text"
                    bind:value={newWebhook.name}
                    placeholder="e.g. ntfy"
                    aria-invalid={nameTaken}
                    aria-describedby={nameTaken ? 'webhook-name-error' : undefined}
                    class="block rounded-md border-default bg-control text-heading shadow-sm focus:border-accent text-sm px-3 py-2"
                  />
                  {#if nameTaken}
                    <p id="webhook-name-error" class="text-xs text-danger">{$locale && m.notifications_err_name_taken({ name: newWebhook.name.trim() })}</p>
                  {/if}
                </div>
                <div class="flex flex-col gap-1">
                  <label for="webhook-method" class="text-xs font-medium text-heading">{T && T.labelMethod}</label>
                  <select
                    id="webhook-method"
                    bind:value={newWebhook.method}
                    class="block rounded-md border-default bg-control text-heading shadow-sm focus:border-accent text-sm px-3 py-2"
                  >
                    <option>POST</option>
                    <option>GET</option>
                    <option>PUT</option>
                  </select>
                </div>
              </div>

              <div class="flex flex-col gap-1">
                <label for="webhook-url" class="text-xs font-medium text-heading">{T && T.labelUrl}</label>
                <input
                  id="webhook-url"
                  type="text"
                  bind:value={newWebhook.url}
                  placeholder="https://ntfy.sh/my-topic"
                  class="block w-full rounded-md border-default bg-control text-heading shadow-sm focus:border-accent text-sm px-3 py-2"
                />
              </div>

              <div class="flex flex-col gap-2" role="group" aria-labelledby="webhook-headers-label">
                <span id="webhook-headers-label" class="text-xs font-medium text-heading">{T && T.labelHeaders}</span>
                {#each headerRows as row, i}
                  <div class="flex gap-2">
                    <input
                      type="text"
                      bind:value={row.key}
                      placeholder="Header"
                      aria-label="Header {i + 1}"
                      class="flex-1 rounded-md border-default bg-control text-heading text-xs px-2 py-1.5"
                    />
                    <input
                      type="text"
                      bind:value={row.value}
                      placeholder="Value"
                      aria-label="Value {i + 1}"
                      class="flex-1 rounded-md border-default bg-control text-heading text-xs px-2 py-1.5"
                    />
                    <button
                      type="button"
                      on:click={() => removeHeaderRow(i)}
                      class="px-2 py-1 text-xs text-subtle hover:text-danger"
                      aria-label="{T && T.labelHeaders}: {row.key}"
                    >✕</button>
                  </div>
                {/each}
                <button
                  type="button"
                  on:click={addHeaderRow}
                  class="self-start px-2 py-1 rounded border border-default text-xs text-body hover:bg-control"
                >+</button>
              </div>

              <div class="flex flex-col gap-1">
                <label for="webhook-body" class="text-xs font-medium text-heading">{T && T.labelBody}</label>
                <textarea
                  id="webhook-body"
                  bind:value={newWebhook.body}
                  rows="3"
                  placeholder={bodyPlaceholder}
                  class="block w-full rounded-md border-default bg-control text-heading shadow-sm focus:border-accent text-sm px-3 py-2 font-mono"
                ></textarea>
                <p class="text-xs text-subtle">{varsHint}</p>
              </div>

              <div class="flex flex-col gap-2">
                <span id="webhook-events-label" class="text-xs font-medium text-heading">{T && T.labelEvents}</span>
                <div class="flex flex-col gap-3" role="group" aria-labelledby="webhook-events-label">
                  {#each eventGroups || [] as group}
                    <div class="flex flex-col gap-1">
                      <span class="text-xs text-subtle">{group.label}</span>
                      {#each group.events as ev}
                        <Checkbox
                          label={ev.label || ""}
                          checked={newWebhook.events.includes(ev.value)}
                          onchange={(e) => {
                            if (e.currentTarget.checked) {
                              newWebhook.events = [...newWebhook.events, ev.value];
                            } else {
                              newWebhook.events = newWebhook.events.filter(v => v !== ev.value);
                            }
                          }}
                        />
                      {/each}
                    </div>
                  {/each}
                </div>
              </div>

              <!-- Which animes: none checked = every anime ("All" checked and locked — pick an
                   account to narrow it; unchecking the last one goes back to all). OR between
                   the checked ones. -->
              <div class="flex flex-col gap-2">
                <span id="webhook-sources-label" class="text-xs font-medium text-heading">{T && T.labelSources}</span>
                <div class="flex flex-col gap-1" role="group" aria-labelledby="webhook-sources-label">
                  <Checkbox
                    label={(T && T.sourceAll) || ""}
                    checked={!newWebhook.anime_sources?.length}
                    disabled={!newWebhook.anime_sources?.length}
                    onchange={() => (newWebhook.anime_sources = [])}
                  />
                  {#each webhookSourceOptions as opt (opt.key)}
                    <Checkbox
                      label={sourceLabel(opt)}
                      checked={newWebhook.anime_sources?.includes(opt.key) ?? false}
                      onchange={(e) => {
                        newWebhook.anime_sources = toggleSource(newWebhook.anime_sources, opt.key, e.currentTarget.checked);
                      }}
                    />
                  {/each}
                </div>
                <p class="text-xs text-subtle">{T && T.hintSources}</p>
              </div>

              <div class="flex gap-2">
                <button
                  type="button"
                  on:click={confirmWebhook}
                  disabled={!newWebhook.name || !newWebhook.url || nameTaken}
                  class="inline-flex items-center px-3 py-2 rounded-md bg-accent text-on-accent hover:opacity-90 text-sm font-medium transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {T && T.btnConfirm}
                </button>
                <button
                  type="button"
                  on:click={previewWebhookHandler}
                  class="inline-flex items-center px-3 py-2 rounded-md border border-default text-body hover:bg-control text-sm transition-colors"
                >
                  {T && T.btnPreview}
                </button>
                <button
                  type="button"
                  on:click={resetForm}
                  class="inline-flex items-center px-3 py-2 rounded-md border border-default text-body hover:bg-control text-sm transition-colors"
                >
                  {T && T.btnCancel}
                </button>
              </div>

              {#if preview}
                <div class="flex flex-col gap-2 rounded-md border border-default p-3" data-testid="webhook-preview">
                  <span class="text-xs font-medium text-heading">{T && T.previewTitle}</span>
                  <code class="text-xs font-mono break-all text-body">{preview.method} {preview.url}</code>
                  {#each Object.entries(preview.headers) as [key, value]}
                    <code class="text-xs font-mono break-all text-subtle">{key}: {value}</code>
                  {/each}
                  {#if preview.body}
                    <pre class="text-xs font-mono whitespace-pre-wrap break-all bg-control rounded p-2 text-body">{preview.body}</pre>
                  {/if}
                </div>
              {/if}
            </div>
          {/if}
        </div>
      </div>

      <div class="flex justify-end pt-2">
        <button
          type="button"
          on:click={saveNotifications}
          disabled={saving}
          class="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-accent text-on-accent hover:opacity-90 font-medium text-sm transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {saving ? (T && T.btnSaving) : (T && T.btnSave)}
        </button>
      </div>
    </div>
  {/if}
</div>
