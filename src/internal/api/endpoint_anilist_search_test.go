package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"AutoAnimeDownloader/src/internal/anilist"
)

// captureSearchQuery returns the SearchMedia query body sent to AniList. The other queries
// (user list, customLists) respond empty — the guard is not the subject here.
func captureSearchQuery(sent *string) func() {
	return anilist.MockAniListDo(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		payload := emptyListJSON
		if strings.Contains(string(body), "SearchMedia") {
			*sent = string(body)
			payload = `{"data":{"Page":{"media":[]}}}`
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(payload)),
		}, nil
	})
}

func getSearch(t *testing.T, url string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rec := httptest.NewRecorder()
	handleAniListSearch(standaloneServer(&mockFileManager{}))(rec, req)
	return rec
}

// TestHandleAniListSearch_HidesUnreleased: the filter has to REACH the query. A test that only
// looked at status 200 would pass with the filter gone.
func TestHandleAniListSearch_HidesUnreleased(t *testing.T) {
	var sent string
	defer captureSearchQuery(&sent)()

	rec := getSearch(t, "/api/v1/anilist/search?q=one")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(sent, "status_not: NOT_YET_RELEASED") {
		t.Fatalf("the query must hide unreleased titles: %s", sent)
	}
}

// TestHandleAniListSearch_ShortTermSkipsAniList: under 3 characters nothing leaves the machine,
// and an invalid parameter alongside it is not 400 either — the empty list comes before any
// validation.
func TestHandleAniListSearch_ShortTermSkipsAniList(t *testing.T) {
	var sent string
	defer captureSearchQuery(&sent)()

	rec := getSearch(t, "/api/v1/anilist/search?q=on")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if sent != "" {
		t.Fatalf("a short term must not hit AniList, sent: %s", sent)
	}
}
