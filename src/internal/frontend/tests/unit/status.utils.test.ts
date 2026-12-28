import { describe, it, expect } from 'vitest'
import {
  filterAnimes,
  sortAnimes,
  computeNextCheckIn,
  formatBytes,
  breakdown,
  isAiringStatus,
  isFinishedStatus,
  encodeStatusView,
  decodeStatusView,
  DEFAULT_STATUS_VIEW,
  accountCounts,
  accountLabel,
  listAccounts,
  scopeToAccounts,
  accountKey,
  canonicalAccounts,
  parseAccountKey,
} from '../../src/lib/utils/status.js'
import type { AnimeInfo } from '../../src/lib/api/client.js'

function makeAnime(overrides: Partial<AnimeInfo> = {}): AnimeInfo {
  return {
    anime_id: 1,
    name: 'Test Anime',
    episodes_downloaded: 0,
    episodes_released: 12,
    episodes_watched: 0,
    episodes_pending: 12,
    total_episodes: 24,
    latest_episode_number: 1,
    last_download_date: '2026-01-01T00:00:00Z',
    cover_image: undefined,
    is_blacklisted: false,
    ...overrides,
  }
}

describe('filterAnimes', () => {
  it('returns all animes when search is empty and no filters are on', () => {
    const animes = [makeAnime({ name: 'Naruto' }), makeAnime({ name: 'Bleach' })]
    expect(filterAnimes(animes, '')).toHaveLength(2)
  })

  it('filters by name (case-insensitive)', () => {
    const animes = [makeAnime({ name: 'Naruto' }), makeAnime({ name: 'Bleach' })]
    expect(filterAnimes(animes, 'naru')).toHaveLength(1)
    expect(filterAnimes(animes, 'BLEACH')).toHaveLength(1)
    expect(filterAnimes(animes, 'xyz')).toHaveLength(0)
  })

  it('filters out fully-watched animes when unwatched is true', () => {
    const animes = [
      makeAnime({ name: 'Watched', episodes_watched: 12, episodes_released: 12 }),
      makeAnime({ name: 'Unwatched', episodes_watched: 3, episodes_released: 12 }),
      makeAnime({ name: 'No episodes', episodes_watched: 0, episodes_released: 0 }),
    ]
    const result = filterAnimes(animes, '', { unwatched: true })
    expect(result.map(a => a.name)).toEqual(['Unwatched', 'No episodes'])
  })

  it('combines search + unwatched', () => {
    const animes = [
      makeAnime({ name: 'Naruto done', episodes_watched: 12, episodes_released: 12 }),
      makeAnime({ name: 'Naruto ongoing', episodes_watched: 5, episodes_released: 12 }),
      makeAnime({ name: 'Bleach', episodes_watched: 5, episodes_released: 12 }),
    ]
    const result = filterAnimes(animes, 'naruto', { unwatched: true })
    expect(result).toHaveLength(1)
    expect(result[0].name).toBe('Naruto ongoing')
  })

  it('finds the anime by any alternative title (kanji, romaji, synonym)', () => {
    const animes = [
      makeAnime({ name: 'Attack on Titan', alt_names: ['Shingeki no Kyojin', '進撃の巨人', 'AoT'] }),
      makeAnime({ name: 'Bleach' }),
    ]
    for (const term of ['shingeki', '進撃', 'aot', 'Attack']) {
      expect(filterAnimes(animes, term).map(a => a.name)).toEqual(['Attack on Titan'])
    }
    expect(filterAnimes(animes, 'xyz')).toHaveLength(0)
  })

  it('ignores accent and character width in the term and the title', () => {
    const animes = [makeAnime({ name: 'Kimi no Na wa.', alt_names: ['Ｙｏｕｒ Ｎａｍｅ．', 'Poké'] })]
    expect(filterAnimes(animes, 'your name')).toHaveLength(1)
    expect(filterAnimes(animes, 'poke')).toHaveLength(1)
    expect(filterAnimes(animes, 'pokè')).toHaveLength(1)
  })

  it('keeps only standalone animes when type is standalone', () => {
    const animes = [
      makeAnime({ name: 'Standalone', is_standalone: true }),
      makeAnime({ name: 'From the list' }),
    ]
    expect(filterAnimes(animes, '', { type: 'standalone' }).map(a => a.name)).toEqual(['Standalone'])
    expect(filterAnimes(animes, '', { type: 'all' })).toHaveLength(2)
  })

  const typed = [
    makeAnime({ name: 'Airing', media_status: 'RELEASING' }),
    makeAnime({ name: 'Hiatus', media_status: 'HIATUS' }),
    makeAnime({ name: 'Finished', media_status: 'FINISHED' }),
    makeAnime({ name: 'Cancelled', media_status: 'CANCELLED' }),
    makeAnime({ name: 'Upcoming', media_status: 'NOT_YET_RELEASED' }),
    makeAnime({ name: 'Unknown' }),
    makeAnime({ name: 'Standalone airing', media_status: 'RELEASING', is_standalone: true }),
    makeAnime({ name: 'Blacklisted finished', media_status: 'FINISHED', is_blacklisted: true }),
  ]

  it('keeps airing and hiatus rows for type airing', () => {
    expect(filterAnimes(typed, '', { type: 'airing' }).map(a => a.name)).toEqual([
      'Airing',
      'Hiatus',
      'Standalone airing',
    ])
  })

  it('keeps finished and cancelled rows for type finished', () => {
    expect(filterAnimes(typed, '', { type: 'finished' }).map(a => a.name)).toEqual([
      'Finished',
      'Cancelled',
      'Blacklisted finished',
    ])
  })

  it('keeps blacklisted rows for type blacklisted', () => {
    expect(filterAnimes(typed, '', { type: 'blacklisted' }).map(a => a.name)).toEqual([
      'Blacklisted finished',
    ])
  })

  it('leaves NOT_YET_RELEASED and missing status out of airing and finished', () => {
    expect(filterAnimes(typed, '', { type: 'airing' }).map(a => a.name)).not.toContain('Upcoming')
    expect(filterAnimes(typed, '', { type: 'airing' }).map(a => a.name)).not.toContain('Unknown')
    expect(filterAnimes(typed, '', { type: 'finished' }).map(a => a.name)).not.toContain('Upcoming')
    expect(filterAnimes(typed, '', { type: 'finished' }).map(a => a.name)).not.toContain('Unknown')
    expect(filterAnimes(typed, '', { type: 'all' })).toHaveLength(typed.length)
  })

  it('combines unwatched with each type', () => {
    const animes = [
      makeAnime({ name: 'Airing watched', media_status: 'RELEASING', episodes_watched: 12, episodes_released: 12 }),
      makeAnime({ name: 'Airing unwatched', media_status: 'RELEASING', episodes_watched: 3, episodes_released: 12 }),
      makeAnime({ name: 'Finished unwatched', media_status: 'FINISHED', episodes_watched: 1, episodes_released: 12 }),
    ]
    expect(filterAnimes(animes, '', { unwatched: true, type: 'airing' }).map(a => a.name)).toEqual([
      'Airing unwatched',
    ])
    expect(filterAnimes(animes, '', { unwatched: true, type: 'finished' }).map(a => a.name)).toEqual([
      'Finished unwatched',
    ])
  })

  it('combines search, type and unwatched', () => {
    const animes = [
      makeAnime({ name: 'Beta airing', media_status: 'RELEASING', episodes_watched: 1, episodes_released: 8 }),
      makeAnime({ name: 'Beta leftover', media_status: 'FINISHED', episodes_watched: 1, episodes_released: 8 }),
      makeAnime({ name: 'Alpha airing', media_status: 'RELEASING', episodes_watched: 0, episodes_released: 5 }),
    ]
    expect(filterAnimes(animes, 'beta', { unwatched: true, type: 'airing' }).map(a => a.name)).toEqual([
      'Beta airing',
    ])
  })

  it('manual keeps only animes with manual episodes', () => {
    const animes = [makeAnime({ name: 'Locked', episodes_manual: 4 }), makeAnime({ name: 'Free' })]
    expect(filterAnimes(animes, '', { manual: true }).map(a => a.name)).toEqual(['Locked'])
  })

  it('counts a type bucket under the current search and unwatched', () => {
    const animes = [
      makeAnime({ name: 'Beta done', media_status: 'FINISHED', episodes_watched: 12, episodes_released: 12 }),
      makeAnime({ name: 'Beta leftover', media_status: 'FINISHED', episodes_watched: 1, episodes_released: 12 }),
      makeAnime({ name: 'Alpha leftover', media_status: 'FINISHED', episodes_watched: 0, episodes_released: 5 }),
    ]
    const opts = { unwatched: true, type: 'finished' as const }
    expect(filterAnimes(animes, 'beta', opts)).toHaveLength(1)
    expect(filterAnimes(animes, 'beta', opts)[0].name).toBe('Beta leftover')
  })
})

describe('isAiringStatus / isFinishedStatus', () => {
  it('treats RELEASING and HIATUS as airing', () => {
    expect(isAiringStatus('RELEASING')).toBe(true)
    expect(isAiringStatus('HIATUS')).toBe(true)
    expect(isAiringStatus('FINISHED')).toBe(false)
    expect(isAiringStatus(undefined)).toBe(false)
  })

  it('treats FINISHED and CANCELLED as finished', () => {
    expect(isFinishedStatus('FINISHED')).toBe(true)
    expect(isFinishedStatus('CANCELLED')).toBe(true)
    expect(isFinishedStatus('RELEASING')).toBe(false)
    expect(isFinishedStatus(undefined)).toBe(false)
  })
})

describe('encodeStatusView / decodeStatusView', () => {
  it('encodes a clean default view as an empty querystring', () => {
    expect(encodeStatusView(DEFAULT_STATUS_VIEW)).toBe('')
  })

  it('round-trips type, unwatched and search', () => {
    const view = { q: 'beta', unwatched: true, manual: true, type: 'airing' as const, accounts: [] }
    expect(encodeStatusView(view)).toBe('q=beta&unwatched=1&manual=1&type=airing')
    expect(decodeStatusView(encodeStatusView(view))).toEqual(view)
  })

  it('treats an unknown type as all and ignores leftover params', () => {
    expect(decodeStatusView('type=foo&extra=1')).toEqual(DEFAULT_STATUS_VIEW)
  })
  it('round-trips the selected accounts as repeated params', () => {
    const view = { ...DEFAULT_STATUS_VIEW, accounts: ['anilist:icaro', 'mal:icaro'] }
    expect(encodeStatusView(view)).toBe('account=anilist%3Aicaro&account=mal%3Aicaro')
    expect(decodeStatusView(encodeStatusView(view))).toEqual(view)
  })

  it('drops account params without a known source and repeated ones', () => {
    expect(decodeStatusView('account=icaro&account=kitsu:x&account=mal:a&account=mal:a').accounts).toEqual(['mal:a'])
  })
})

describe('scopeToAccounts', () => {
  const shared = makeAnime({
    anime_id: 1,
    episodes_watched: 0,
    episodes_pending: 10,
    accounts: [
      { source: 'anilist', username: 'a', episodes_watched: 8, episodes_pending: 2 },
      { source: 'anilist', username: 'b', episodes_watched: 0, episodes_pending: 10 },
      { source: 'mal', username: 'c', episodes_watched: 5, episodes_pending: 5 },
    ],
  })
  const onlyB = makeAnime({
    anime_id: 2,
    accounts: [{ source: 'anilist', username: 'b', episodes_watched: 3, episodes_pending: 1 }],
  })
  const standalone = makeAnime({ anime_id: 3, is_standalone: true })
  const all = [shared, onlyB, standalone]

  it('returns the list untouched with no selection', () => {
    expect(scopeToAccounts(all, [])).toBe(all)
  })

  it('keeps an anime ANY selected account tracks, and drops the ones with no account', () => {
    const ids = scopeToAccounts(all, [accountKey('anilist', 'a'), accountKey('anilist', 'b')]).map(x => x.anime_id)
    expect(ids).toEqual([1, 2])
  })

  it('projects watched/pending onto the selected account, not the combined lowest', () => {
    const [got] = scopeToAccounts(all, [accountKey('anilist', 'a')])
    expect(got.episodes_watched).toBe(8)
    expect(got.episodes_pending).toBe(2)
    expect(shared.episodes_watched).toBe(0) // the input is not mutated
  })

  it('takes the lowest progress among several selected accounts', () => {
    const [got] = scopeToAccounts([shared], [accountKey('anilist', 'a'), accountKey('mal', 'c')])
    expect(got.episodes_watched).toBe(5)
    expect(got.episodes_pending).toBe(5)
  })

  it('keepManual keeps an anime with manual episodes no selected account tracks', () => {
    const dropped = makeAnime({ anime_id: 4, episodes_manual: 12, episodes_watched: 2 })
    const manualShared = { ...shared, episodes_manual: 1 }
    const list = [manualShared, onlyB, dropped]
    const a = [accountKey('anilist', 'a')]
    expect(scopeToAccounts(list, a).map(x => x.anime_id)).toEqual([1])
    const got = scopeToAccounts(list, a, true)
    expect(got.map(x => [x.anime_id, x.episodes_watched])).toEqual([[1, 8], [4, 2]])
  })

  it('tells the same username apart by source', () => {
    expect(scopeToAccounts(all, [accountKey('mal', 'a')])).toEqual([])
  })
})

describe('sortAnimes', () => {
  const a = makeAnime({ name: 'Aaa', episodes_watched: 1, last_download_date: '2026-01-03T00:00:00Z' })
  const b = makeAnime({ name: 'Bbb', episodes_watched: 3, last_download_date: '2026-01-01T00:00:00Z' })
  const c = makeAnime({ name: 'Ccc', episodes_watched: 2, last_download_date: '2026-01-02T00:00:00Z' })

  it('sorts by name asc', () => {
    const result = sortAnimes([c, a, b], 'name', 'asc')
    expect(result.map(x => x.name)).toEqual(['Aaa', 'Bbb', 'Ccc'])
  })

  it('sorts by name desc', () => {
    const result = sortAnimes([a, c, b], 'name', 'desc')
    expect(result.map(x => x.name)).toEqual(['Ccc', 'Bbb', 'Aaa'])
  })

  it('sorts by episodes_watched asc', () => {
    const result = sortAnimes([b, c, a], 'episodes_watched', 'asc')
    expect(result.map(x => x.episodes_watched)).toEqual([1, 2, 3])
  })

  it('sorts by last_download_date desc (newest first)', () => {
    const result = sortAnimes([b, c, a], 'last_download_date', 'desc')
    expect(result[0].name).toBe('Aaa') // 2026-01-03 is newest
    expect(result[2].name).toBe('Bbb') // 2026-01-01 is oldest
  })

  it('does not mutate the input array', () => {
    const input = [b, a]
    sortAnimes(input, 'name', 'asc')
    expect(input[0].name).toBe('Bbb')
  })
})

describe('computeNextCheckIn', () => {
  const now = new Date('2026-01-01T01:00:00Z').getTime()

  it('returns null when status is stopped', () => {
    expect(computeNextCheckIn('2026-01-01T00:00:00Z', 60, 'stopped', now)).toBeNull()
  })

  it('returns null when lastCheck is empty', () => {
    expect(computeNextCheckIn('', 60, 'running', now)).toBeNull()
  })

  it('returns null when lastCheck is before 2010', () => {
    expect(computeNextCheckIn('2009-01-01T00:00:00Z', 60, 'running', now)).toBeNull()
  })

  it('returns "soon" when next check is overdue', () => {
    // last check was 1h ago, interval is 30min → overdue
    expect(computeNextCheckIn('2026-01-01T00:00:00Z', 30, 'running', now)).toBe('soon')
  })

  it('returns remaining time as "Xm Ys"', () => {
    // last check 10 minutes ago, interval 60 → 50 minutes left
    const lastCheck = new Date('2026-01-01T00:50:00Z').toISOString()
    const result = computeNextCheckIn(lastCheck, 60, 'running', now)
    expect(result).toBe('50m 0s')
  })

  it('returns remaining time as "Xs" when under 1 minute', () => {
    // last check 59m 30s ago, interval 60 → 30s left
    const lastCheck = new Date(now - (59 * 60 + 30) * 1000).toISOString()
    const result = computeNextCheckIn(lastCheck, 60, 'running', now)
    expect(result).toBe('30s')
  })
})

describe('formatBytes', () => {
  it('formats bytes as GB with one decimal', () => {
    expect(formatBytes(500_107_862_016)).toBe('465.8 GB')
  })

  it('returns 0.0 GB for zero', () => {
    expect(formatBytes(0)).toBe('0.0 GB')
  })
})


describe('breakdown', () => {
  // The bug: episodes_downloaded counts files on disk NOW and drops when the daemon prunes
  // watched ones (watched_episodes_to_keep), so released - episodes_downloaded painted yellow
  // ("still to download") an episode that had already been downloaded and watched.
  it('watched and pruned from disk does not become a yellow segment', () => {
    const a = makeAnime({
      episodes_watched: 5,
      episodes_downloaded: 5, // 5 on disk, but they are eps 6-10; 1-5 were pruned
      episodes_released: 10,
      episodes_pending: 0,
      total_episodes: 13,
    })
    expect(breakdown(a)).toEqual({ watched: 5, downloaded: 10, released: 10, total: 13 })
  })

  it('an episode actually missing stays in the yellow segment', () => {
    const a = makeAnime({
      episodes_watched: 0,
      episodes_downloaded: 5,
      episodes_released: 8,
      episodes_pending: 3,
      total_episodes: 12,
    })
    expect(breakdown(a)).toEqual({ watched: 0, downloaded: 5, released: 8, total: 12 })
  })

  it('with no announced total the denominator becomes episodes_released', () => {
    const a = makeAnime({
      episodes_watched: 2,
      episodes_released: 4,
      episodes_pending: 1,
      total_episodes: 0,
    })
    expect(breakdown(a)).toEqual({ watched: 2, downloaded: 3, released: 4, total: 4 })
  })

  it('AniList progress above released does not produce a negative segment', () => {
    const a = makeAnime({
      episodes_watched: 9,
      episodes_downloaded: 0,
      episodes_released: 7,
      episodes_pending: 0,
      total_episodes: 12,
    })
    const b = breakdown(a)
    expect(b).toEqual({ watched: 9, downloaded: 9, released: 9, total: 12 })
    expect(b.downloaded - b.watched).toBeGreaterThanOrEqual(0)
    expect(b.released - b.downloaded).toBeGreaterThanOrEqual(0)
  })
})

describe('listAccounts / accountLabel', () => {
  it('names the service only when the username is on both', () => {
    const accs = listAccounts(['alice'], ['alice', 'carol'])
    expect(accs.map(a => a.key)).toEqual(['anilist:alice', 'mal:alice', 'mal:carol'])
    expect(accs.map(accountLabel)).toEqual(['alice (AniList)', 'alice (MAL)', 'carol'])
  })
})

describe('accountCounts', () => {
  const acc = (username: string, watched: number, pending: number) => ({
    source: 'anilist' as const, username, episodes_watched: watched, episodes_pending: pending,
  })
  const base = {
    episodes_downloaded: 0, total_episodes: 12, latest_episode_number: 1, last_download_date: '',
    episodes_released: 12, episodes_watched: 0, episodes_pending: 0,
  }
  const animes = [
    { ...base, anime_id: 1, name: 'Shared', accounts: [acc('alice', 12, 0), acc('bob', 2, 10)] },
    { ...base, anime_id: 2, name: 'Bob only', accounts: [acc('bob', 1, 11)] },
    { ...base, anime_id: 3, name: 'Nobody', episodes_manual: 2 },
  ]

  it('matches scoping to each account alone', () => {
    for (const opts of [{}, { unwatched: true }, { manual: true }]) {
      const counts = accountCounts(animes, ['anilist:alice', 'anilist:bob'], '', opts)
      for (const key of ['anilist:alice', 'anilist:bob']) {
        expect(counts[key]).toBe(filterAnimes(scopeToAccounts(animes, [key], 'manual' in opts), '', opts).length)
      }
    }
    expect(accountCounts(animes, ['anilist:alice', 'anilist:bob'], '', { unwatched: true })).toEqual({
      'anilist:alice': 0,
      'anilist:bob': 2,
    })
  })
})

describe('canonicalAccounts', () => {
  const configured = ['anilist:Alice', 'mal:bob']
  it('matches the username in any case and returns the configured spelling', () => {
    expect(canonicalAccounts(['anilist:alice', 'mal:BOB'], configured)).toEqual(['anilist:Alice', 'mal:bob'])
  })
  it('needs the exact source and drops what the config lacks', () => {
    expect(canonicalAccounts(['mal:alice', 'anilist:gone', 'nope'], configured)).toEqual([])
  })
  it('collapses two spellings of the same account', () => {
    expect(canonicalAccounts(['anilist:alice', 'anilist:ALICE'], configured)).toEqual(['anilist:Alice'])
  })
})

describe('parseAccountKey', () => {
  it('splits at the first colon only', () => {
    expect(parseAccountKey('mal:a:b')).toEqual({ source: 'mal', username: 'a:b' })
    expect(parseAccountKey('other:a')).toBeNull()
  })
})
