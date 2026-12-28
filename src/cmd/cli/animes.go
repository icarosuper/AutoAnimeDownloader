package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"AutoAnimeDownloader/src/internal/api"
	"AutoAnimeDownloader/src/internal/torrents"

	"github.com/urfave/cli/v2"
)

func animesCommand() *cli.Command {
	return &cli.Command{
		Name:  "animes",
		Usage: "List and manage animes",
		Description: "Without a subcommand, lists the tracked animes with the dashboard's filters and sort.\n" +
			"--account keeps the animes that account has in a download status and shows ITS progress\n" +
			"(episodes_watched / episodes_pending); with several accounts, the one furthest behind.",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{Name: "account", Usage: "Only this account's animes: `USER` or SOURCE:USER (anilist:alice, mal:alice); repeat for several"},
			&cli.StringFlag{Name: "name", Usage: "Only animes whose title (any of them: English, romaji, native, synonyms) contains `TEXT`"},
			&cli.BoolFlag{Name: "unwatched", Usage: "Hide animes whose released episodes are all watched (one with none released yet stays)"},
			&cli.BoolFlag{Name: "manual", Usage: "Only animes with manual episodes, which no automatic cleanup deletes; --account does not hide them"},
			&cli.StringFlag{Name: "type", Value: "all", Usage: "One of: " + strings.Join(animeTypes, ", ")},
			&cli.StringFlag{Name: "sort", Value: "last-download", Usage: "One of: name (A-Z), watched, last-download (both most first)"},
			&cli.BoolFlag{Name: "reverse", Usage: "Reverse the sort order"},
		},
		Action: handleAnimes,
		Subcommands: []*cli.Command{
			{
				Name:      "search",
				Usage:     "Search AniList for animes to add",
				ArgsUsage: "<query>",
				Action:    handleAnimesSearch,
			},
			{
				Name:      "candidates",
				Usage:     "List ranked whole-title torrent candidates for an anime",
				ArgsUsage: "<id>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "query", Usage: "Custom Nyaa search query"},
				},
				Action: handleAnimesCandidates,
			},
			{
				Name:      "candidate",
				Usage:     "Show the files and Nyaa page of one torrent candidate",
				ArgsUsage: "<id> <nyaa_id>",
				Description: "The detail panel of the web picker: the files inside the torrent and its Nyaa URL.\n" +
					"<nyaa_id> is the nyaa_id column of `animes candidates`. --json also carries the\n" +
					"description as HTML.",
				Action: handleAnimesCandidate,
			},
			{
				Name:      "add",
				Usage:     "Add a standalone anime by AniList media id",
				ArgsUsage: "<media_id>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "magnet", Usage: "Magnet URI (skips auto-pick)"},
					&cli.StringFlag{Name: "query", Usage: "With --magnet: the Nyaa query the magnet came from (same as candidates --query)"},
				},
				Action: handleAnimesAdd,
			},
			{
				Name:      "remove",
				Usage:     "Remove a standalone anime",
				ArgsUsage: "<id>",
				Flags: []cli.Flag{
					yesFlag(),
					&cli.BoolFlag{Name: "delete-episodes", Usage: "Also delete downloaded episodes"},
				},
				Action: handleAnimesRemove,
			},
			{
				Name:      "settings",
				Usage:     "Show or update anime settings",
				ArgsUsage: "<id> [progress <n>]",
				Action:    handleAnimesSettings,
			},
			{
				Name:      "debug",
				Usage:     "Run the search/match pipeline for one anime without downloading",
				ArgsUsage: "<id>",
				Description: "Same pass as the daemon's --debug-anime flag, run by the running daemon:\n" +
					"prints which episodes would be searched and how many magnets each found.\n" +
					"The full trace (AniList response, every Nyaa row, what matched) goes to the\n" +
					"daemon log — read it with `logs`. Can take minutes on a long series.",
				Action: handleAnimesDebug,
			},
			{
				Name:      "episodes",
				Usage:     "List episodes of an anime",
				ArgsUsage: "<id>",
				Action:    handleAnimesEpisodes,
			},
			{
				Name:      "download",
				Usage:     "Download an episode",
				ArgsUsage: "<id> <episode>",
				Action:    handleAnimesDownload,
			},
			{
				Name:      "redownload",
				Usage:     "Redownload one or more episodes",
				ArgsUsage: "<id> <episode> [<episode> ...]",
				Description: "With several episodes, one failing does not stop the others; the ones that\n" +
					"failed are listed and the command exits non-zero.",
				Flags:  []cli.Flag{yesFlag()},
				Action: handleAnimesRedownload,
			},
			{
				Name:      "delete",
				Usage:     "Delete one or more downloaded episodes",
				ArgsUsage: "<id> <episode> [<episode> ...]",
				Description: "Several episodes are deleted in one request, so a pack they share is freed.\n" +
					"If any of them is not downloaded, nothing is deleted.",
				Flags:  []cli.Flag{yesFlag()},
				Action: handleAnimesDelete,
			},
			{
				Name:      "release",
				Usage:     "Release an episode from manual management",
				ArgsUsage: "<id> <episode>",
				Action:    handleAnimesRelease,
			},
			{
				Name:      "replace",
				Usage:     "Replace an anime with a magnet",
				ArgsUsage: "<id>",
				Flags: []cli.Flag{
					yesFlag(),
					&cli.StringFlag{Name: "magnet", Usage: "Magnet URI"},
				},
				Action: handleAnimesReplace,
			},
			{
				Name:      "replace-episode",
				Usage:     "Replace an episode with a magnet",
				ArgsUsage: "<id> <episode>",
				Flags: []cli.Flag{
					yesFlag(),
					&cli.StringFlag{Name: "magnet", Usage: "Magnet URI"},
				},
				Action: handleAnimesReplaceEpisode,
			},
		},
	}
}

func handleAnimes(c *cli.Context) error {
	view := animesView{
		name:      c.String("name"),
		unwatched: c.Bool("unwatched"),
		manual:    c.Bool("manual"),
		typ:       c.String("type"),
		reverse:   c.Bool("reverse"),
	}
	if !slices.Contains(animeTypes, view.typ) {
		return fmt.Errorf("invalid --type %q; one of: %s", view.typ, strings.Join(animeTypes, ", "))
	}
	sortKey, ok := animeSortKeys[c.String("sort")]
	if !ok {
		return fmt.Errorf("invalid --sort %q; one of: name, watched, last-download", c.String("sort"))
	}
	view.sortKey = sortKey

	client := getClient()
	if values := c.StringSlice("account"); len(values) > 0 {
		config, err := client.GetConfig()
		if err != nil {
			return mapClientError(err)
		}
		view.accounts, err = resolveAccounts(values, configuredAccounts(config.AnilistUsernames, config.MALUsernames))
		if err != nil {
			return err
		}
	}

	animes, failed, err := client.GetAnimes()
	if err != nil {
		return mapClientError(err)
	}
	// A failed account carries no anime, so filtering by it would print an empty list that reads
	// as "this account has nothing". That is an error; without that account picked it's a warning.
	var failedPicked []string
	for _, key := range failed {
		if slices.Contains(view.accounts, key) {
			failedPicked = append(failedPicked, key)
		}
	}
	if len(failedPicked) > 0 {
		return &cliError{exitCode: 1, code: "ACCOUNT_LIST_UNAVAILABLE", message: fmt.Sprintf(
			"the list of %s could not be fetched (AniList/MAL down or rate-limited); try again later",
			strings.Join(failedPicked, ", "))}
	}
	if len(failed) > 0 && !outputJSON {
		fmt.Fprintf(os.Stderr, "Warning: the list of %s could not be fetched; its animes with nothing downloaded are missing\n",
			strings.Join(failed, ", "))
	}
	animes = filterAnimes(scopeToAccounts(animes, view.accounts, view.manual), view)
	sortAnimes(animes, view.sortKey, view.reverse)
	return printValue(animes, "No animes found")
}

func handleAnimesSearch(c *cli.Context) error {
	if err := requireArgs(c, 1, "animes search <query>"); err != nil {
		return err
	}
	results, err := getClient().SearchAniList(c.Args().Get(0))
	if err != nil {
		return mapClientError(err)
	}
	return printValue(results, "No results")
}

func handleAnimesCandidates(c *cli.Context) error {
	if err := requireArgs(c, 1, "animes candidates <id>"); err != nil {
		return err
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return err
	}
	candidates, err := getClient().GetTorrentCandidates(id, c.String("query"))
	if err != nil {
		return mapClientError(err)
	}
	return printValue(candidates, "No candidates")
}

func handleAnimesCandidate(c *cli.Context) error {
	if err := requireArgs(c, 2, "animes candidate <id> <nyaa_id>"); err != nil {
		return err
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return err
	}
	nyaaID, err := parsePositiveInt(c.Args().Get(1), "nyaa_id")
	if err != nil {
		return err
	}
	detail, err := getClient().GetTorrentCandidateDetail(id, nyaaID)
	if err != nil {
		return mapClientError(err)
	}
	if outputJSON {
		outputJSONResponse(detail)
		return nil
	}
	fmt.Println(detail.NyaaURL)
	return writeSliceTable(detail.Files, "No files listed")
}

func handleAnimesAdd(c *cli.Context) error {
	if err := requireArgs(c, 1, "animes add <media_id>"); err != nil {
		return err
	}
	mediaID, err := parsePositiveInt(c.Args().Get(0), "media_id")
	if err != nil {
		return err
	}
	req := api.StandaloneAnimeRequest{MediaID: mediaID}
	if magnet := c.String("magnet"); magnet != "" {
		req.Magnet = magnet
		if cand := candidateForMagnet(mediaID, c.String("query"), magnet); cand != nil {
			req.Name, req.NyaaID, req.SizeBytes = cand.Name, cand.NyaaID, cand.SizeBytes
		}
	}
	added, err := getClient().AddStandaloneAnime(req)
	if err != nil {
		return mapClientError(err)
	}
	return printValue(added, "")
}

// candidateForMagnet finds the picker row a magnet came from, so `add --magnet` sends the same
// name / nyaa_id / size_bytes the web picker sends. Without them the daemon cannot read the episode
// range of a pack whose name carries none (decisions/084) and records no episode for it: the
// torrent downloads but never reaches the library. Best effort — a magnet from elsewhere, or a
// failed lookup, still adds with the magnet alone.
func candidateForMagnet(mediaID int, query, magnet string) *api.TorrentCandidate {
	hash, err := torrents.InfoHash(magnet)
	if err != nil {
		return nil
	}
	resp, err := getClient().GetTorrentCandidates(mediaID, query)
	if err != nil || resp == nil {
		return nil
	}
	for i := range resp.Items {
		if h, err := torrents.InfoHash(resp.Items[i].Magnet); err == nil && h == hash {
			return &resp.Items[i]
		}
	}
	return nil
}

func handleAnimesRemove(c *cli.Context) error {
	if err := requireYes(c, "--delete-episodes"); err != nil {
		return err
	}
	if err := requireArgs(c, 1, "animes remove <id> --yes"); err != nil {
		return err
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return err
	}
	if err := mapClientError(getClient().RemoveStandaloneAnime(id, c.Bool("delete-episodes"))); err != nil {
		return err
	}
	return printMessage("Standalone anime removed", "Standalone anime removed")
}

func handleAnimesSettings(c *cli.Context) error {
	switch {
	case c.NArg() == 1:
		id, err := parsePositiveInt(c.Args().Get(0), "id")
		if err != nil {
			return err
		}
		settings, err := getClient().GetAnimeSettings(id)
		if err != nil {
			return mapClientError(err)
		}
		return printValue(settings, "")
	case c.NArg() == 3 && c.Args().Get(1) == "progress":
		id, err := parsePositiveInt(c.Args().Get(0), "id")
		if err != nil {
			return err
		}
		progress, err := parseNonNegativeInt(c.Args().Get(2), "progress")
		if err != nil {
			return err
		}
		if err := mapClientError(getClient().UpdateAnimeSettings(id, progress)); err != nil {
			return err
		}
		return printMessage(fmt.Sprintf("Progress set to %d", progress), "Progress updated")
	default:
		return fmt.Errorf("usage: animes settings <id> [progress <n>]")
	}
}

func handleAnimesEpisodes(c *cli.Context) error {
	if err := requireArgs(c, 1, "animes episodes <id>"); err != nil {
		return err
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return err
	}
	detail, err := getClient().GetAnimeEpisodes(id)
	if err != nil {
		return mapClientError(err)
	}
	if outputJSON {
		outputJSONResponse(detail)
		return nil
	}
	if err := writeSliceTable(detail.Episodes, "No episodes found"); err != nil {
		return err
	}
	// The anime page's "on lists" panel: every configured account that has it, in any status.
	if len(detail.Accounts) > 0 {
		fmt.Println("\nOn lists:")
		return writeSliceTable(detail.Accounts, "")
	}
	return nil
}

func handleAnimesDebug(c *cli.Context) error {
	if err := requireArgs(c, 1, "animes debug <id>"); err != nil {
		return err
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return err
	}
	summary, err := getClient().RunAnimeDebug(id)
	if err != nil {
		return mapClientError(err)
	}
	if outputJSON {
		outputJSONResponse(summary)
		return nil
	}
	fmt.Printf("%s (%d)\n", summary.AnimeName, summary.AnimeID)
	return writeSliceTable(summary.Episodes, "No episodes selected")
}

func handleAnimesDownload(c *cli.Context) error {
	id, ep, err := animeEpisodeArgs(c, "animes download <id> <episode>")
	if err != nil {
		return err
	}
	if err := mapClientError(getClient().DownloadEpisode(id, ep)); err != nil {
		return err
	}
	return printMessage("Episode download started", "Episode download started")
}

func handleAnimesRedownload(c *cli.Context) error {
	if err := requireYes(c); err != nil {
		return err
	}
	id, episodes, err := animeEpisodesArgs(c, "animes redownload <id> <episode> [<episode> ...] --yes")
	if err != nil {
		return err
	}
	client := getClient()
	if len(episodes) == 1 {
		if err := mapClientError(client.RedownloadEpisode(id, episodes[0])); err != nil {
			return err
		}
		return printMessage("Episode redownload started", "Episode redownload started")
	}

	result, err := client.BatchRedownloadEpisodes(id, episodes)
	if err != nil {
		return mapClientError(err)
	}
	if outputJSON {
		outputJSONResponse(result)
	} else {
		fmt.Printf("Redownload started: %v\n", result.Redownloaded)
		for _, f := range result.Failed {
			fmt.Printf("Failed: episode %d: %s\n", f.Episode, f.Error)
		}
	}
	if len(result.Failed) > 0 {
		return fmt.Errorf("%d of %d episodes failed to redownload", len(result.Failed), len(result.Failed)+len(result.Redownloaded))
	}
	return nil
}

func handleAnimesDelete(c *cli.Context) error {
	if err := requireYes(c); err != nil {
		return err
	}
	id, episodes, err := animeEpisodesArgs(c, "animes delete <id> <episode> [<episode> ...] --yes")
	if err != nil {
		return err
	}
	client := getClient()
	if len(episodes) == 1 {
		if err := mapClientError(client.DeleteEpisode(id, episodes[0])); err != nil {
			return err
		}
		return printMessage("Episode deleted", "Episode deleted")
	}
	if err := mapClientError(client.BatchDeleteEpisodes(id, episodes)); err != nil {
		return err
	}
	return printMessage(fmt.Sprintf("%d episodes deleted", len(episodes)), "Episodes deleted")
}

func handleAnimesRelease(c *cli.Context) error {
	id, ep, err := animeEpisodeArgs(c, "animes release <id> <episode>")
	if err != nil {
		return err
	}
	if err := mapClientError(getClient().ReleaseEpisode(id, ep)); err != nil {
		return err
	}
	return printMessage("Episode released", "Episode released")
}

func handleAnimesReplace(c *cli.Context) error {
	if err := requireYes(c); err != nil {
		return err
	}
	if err := requireArgs(c, 1, "animes replace <id> --magnet URI --yes"); err != nil {
		return err
	}
	magnet := c.String("magnet")
	if magnet == "" {
		return fmt.Errorf("usage: animes replace <id> --magnet URI --yes")
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return err
	}
	if err := mapClientError(getClient().ReplaceAnime(id, magnet)); err != nil {
		return err
	}
	return printMessage("Anime replacement started", "Anime replacement started")
}

func handleAnimesReplaceEpisode(c *cli.Context) error {
	if err := requireYes(c); err != nil {
		return err
	}
	id, ep, err := animeEpisodeArgs(c, "animes replace-episode <id> <episode> --magnet URI --yes")
	if err != nil {
		return err
	}
	magnet := c.String("magnet")
	if magnet == "" {
		return fmt.Errorf("usage: animes replace-episode <id> <episode> --magnet URI --yes")
	}
	if err := mapClientError(getClient().ReplaceEpisode(id, ep, magnet)); err != nil {
		return err
	}
	return printMessage("Episode replacement started", "Episode replacement started")
}

func animeEpisodeArgs(c *cli.Context, usage string) (int, int, error) {
	if err := requireArgs(c, 2, usage); err != nil {
		return 0, 0, err
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return 0, 0, err
	}
	ep, err := parsePositiveInt(c.Args().Get(1), "episode")
	if err != nil {
		return 0, 0, err
	}
	return id, ep, nil
}

// animeEpisodesArgs is animeEpisodeArgs for commands that take one or more episodes.
func animeEpisodesArgs(c *cli.Context, usage string) (int, []int, error) {
	if c.NArg() < 2 {
		return 0, nil, fmt.Errorf("usage: %s", usage)
	}
	id, err := parsePositiveInt(c.Args().Get(0), "id")
	if err != nil {
		return 0, nil, err
	}
	episodes := make([]int, 0, c.NArg()-1)
	for _, arg := range c.Args().Slice()[1:] {
		ep, err := parsePositiveInt(arg, "episode")
		if err != nil {
			return 0, nil, err
		}
		episodes = append(episodes, ep)
	}
	return id, episodes, nil
}

func parseNonNegativeInt(s, name string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid %s %q", name, s)
	}
	return n, nil
}
