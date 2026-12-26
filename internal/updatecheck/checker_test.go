package updatecheck

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestVersionComparison(t *testing.T) {
	t.Parallel()
	tests := []struct {
		left  string
		right string
		want  int
	}{
		{left: "1.2.3", right: "1.2.3", want: 0},
		{left: "v1.3.0", right: "1.2.9", want: 1},
		{left: "1.0.0-rc.2", right: "1.0.0-rc.10", want: -1},
		{left: "1.0.0-999999999999999999999999", right: "1.0.0-1000000000000000000000000", want: -1},
		{left: "1.0.0-rc.1", right: "1.0.0", want: -1},
		{left: "2.0.0+build.4", right: "2.0.0+build.9", want: 0},
	}
	for _, test := range tests {
		left, leftOK := parseVersion(test.left)
		right, rightOK := parseVersion(test.right)
		if !leftOK || !rightOK {
			t.Fatalf("parseVersion(%q, %q) failed", test.left, test.right)
		}
		if got := left.Compare(right); got != test.want {
			t.Errorf("%q.Compare(%q) = %d, want %d", test.left, test.right, got, test.want)
		}
	}
	for _, invalid := range []string{"", "dev", "1", "1.2", "01.2.3", "1.2.3-", "1.2.3-01", "1.2.3_bad", "1.2.3+", "1.2.3+bad_value"} {
		if _, ok := parseVersion(invalid); ok {
			t.Errorf("parseVersion(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestCheckerCachesAndRevalidatesLatestRelease(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-GitHub-Api-Version") == "" {
			t.Error("GitHub API headers were not sent")
		}
		w.Header().Set("ETag", `"release-1"`)
		if r.Header.Get("If-None-Match") == `"release-1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write([]byte(`[{"tag_name":"v1.4.0","name":"MagicHandy 1.4","published_at":"2026-08-01T12:00:00Z"}]`))
	}))
	t.Cleanup(server.Close)

	now := time.Date(2026, time.August, 2, 12, 0, 0, 0, time.UTC)
	checker := New(Options{
		CurrentVersion: "1.3.0",
		Endpoint:       server.URL,
		HTTPClient:     server.Client(),
		Clock:          func() time.Time { return now },
	})

	first := checker.Check(context.Background(), false)
	if first.State != StateAvailable || first.Latest == nil || first.Latest.Version != "1.4.0" {
		t.Fatalf("first status = %+v", first)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests after first check = %d, want 1", got)
	}
	second := checker.Check(context.Background(), false)
	if second.State != StateAvailable || requests.Load() != 1 {
		t.Fatalf("cached check = %+v, requests = %d", second, requests.Load())
	}
	now = now.Add(time.Minute)
	refreshed := checker.Check(context.Background(), true)
	if refreshed.State != StateAvailable || refreshed.CheckedAt != now || refreshed.Stale {
		t.Fatalf("revalidated status = %+v", refreshed)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests after refresh = %d, want 2", got)
	}
}

func TestCheckerHandlesDevelopmentNoReleaseAndFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  int
		body    string
		current string
		want    State
	}{
		{name: "development", status: http.StatusOK, body: `[{"tag_name":"v1.0.0"}]`, current: "dev", want: StateDevelopment},
		{name: "no release", status: http.StatusOK, body: `[]`, current: "1.0.0", want: StateNoRelease},
		{name: "missing endpoint", status: http.StatusNotFound, current: "1.0.0", want: StateError},
		{name: "rate limited", status: http.StatusForbidden, current: "1.0.0", want: StateError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			t.Cleanup(server.Close)
			status := New(Options{CurrentVersion: test.current, Endpoint: server.URL, HTTPClient: server.Client()}).Check(context.Background(), false)
			if status.State != test.want {
				t.Fatalf("state = %q, want %q (%+v)", status.State, test.want, status)
			}
		})
	}
}

func TestFailedRefreshRetainsLastResult(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`[{"tag_name":"v2.0.0"}]`))
	}))
	t.Cleanup(server.Close)
	checker := New(Options{CurrentVersion: "1.0.0", Endpoint: server.URL, HTTPClient: server.Client()})
	if got := checker.Check(context.Background(), false); got.State != StateAvailable {
		t.Fatalf("initial state = %+v", got)
	}
	fail.Store(true)
	got := checker.Check(context.Background(), true)
	if got.State != StateAvailable || !got.Stale || got.Message == "" {
		t.Fatalf("failed refresh = %+v", got)
	}
	if repeated := checker.Check(context.Background(), false); !repeated.Stale || requests.Load() != 2 {
		t.Fatalf("automatic retry was not throttled: status=%+v requests=%d", repeated, requests.Load())
	}
}

func TestCheckerSelectsNewerPrereleaseRegardlessOfGitHubOrder(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			{"tag_name":"v0.1.0-alpha.9","prerelease":true},
			{"tag_name":"v9.0.0-alpha.1","draft":true,"prerelease":true},
			{"tag_name":"not-semver","prerelease":true},
			{"tag_name":"v0.1.0-alpha.11","prerelease":false},
			{"tag_name":"v0.1.0-alpha.10","name":"MagicHandy v0.1.0-alpha.10","prerelease":true},
			{"tag_name":"v0.1.0-alpha.8","prerelease":true}
		]`))
	}))
	t.Cleanup(server.Close)

	status := New(Options{
		CurrentVersion: "0.1.0-alpha.9",
		Endpoint:       server.URL,
		HTTPClient:     server.Client(),
	}).Check(context.Background(), false)
	if status.State != StateAvailable || status.Latest == nil || status.Latest.Version != "0.1.0-alpha.10" {
		t.Fatalf("status = %+v, want alpha.10 available", status)
	}
}

func TestReleaseSelectionRespectsChannelProgression(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.1.0-alpha.2", Prerelease: true},
		{TagName: "v1.0.0-beta.2", Prerelease: true},
		{TagName: "v1.0.0-rc.2", Prerelease: true},
		{TagName: "v1.0.0"},
	}
	tests := []struct {
		current string
		want    string
	}{
		{current: "1.0.0-alpha.1", want: "v1.1.0-alpha.2"},
		{current: "1.0.0-beta.1", want: "v1.0.0"},
		{current: "1.0.0-rc.1", want: "v1.0.0"},
		{current: "0.9.0", want: "v1.0.0"},
		{current: "dev", want: "v1.0.0"},
	}
	for _, test := range tests {
		selected, ok := selectRelease(test.current, releases)
		if !ok || selected.TagName != test.want {
			t.Errorf("selectRelease(%q) = %q, %t; want %q", test.current, selected.TagName, ok, test.want)
		}
	}
}

// The project moved from 0.1.0-alpha.N prereleases to 1.0.0: an alpha build
// must be offered the stable release, and the stable build must then stay on
// stable releases and not count the older alphas as updates.
func TestAlphaBuildsMoveToTheFirstStableRelease(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.0.0"},
		{TagName: "v0.1.0-alpha.94", Prerelease: true},
		{TagName: "v0.1.0-alpha.93", Prerelease: true},
	}
	for _, current := range []string{"0.1.0-alpha.11", "0.1.0-alpha.94"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.0.0" {
			t.Errorf("selectRelease(%q) = %q, %t; want v1.0.0", current, selected.TagName, ok)
		}
	}
	selected, ok := selectRelease("1.0.0", releases)
	if !ok || selected.TagName != "v1.0.0" {
		t.Fatalf("selectRelease(1.0.0) = %q, %t; want v1.0.0 itself", selected.TagName, ok)
	}
	status, err := compareRelease("1.0.0", selected.TagName, "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.0.0 against its own release = %+v, %v; want no update", status, err)
	}
}

// A stable build is offered the next minor release and never a prerelease,
// even one with a higher version.
func TestStableBuildsMoveToTheNextMinorRelease(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.2.0-beta.1", Prerelease: true},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
		{TagName: "v0.1.0-alpha.94", Prerelease: true},
	}
	selected, ok := selectRelease("1.0.0", releases)
	if !ok || selected.TagName != "v1.1.0" {
		t.Fatalf("selectRelease(1.0.0) = %q, %t; want v1.1.0", selected.TagName, ok)
	}
	status, err := compareRelease("1.0.0", selected.TagName, "", "", time.Unix(0, 0))
	if err != nil || status.State != StateAvailable {
		t.Fatalf("1.0.0 against v1.1.0 = %+v, %v; want an available update", status, err)
	}
}

// Both earlier stable builds are offered 1.2.0, and the newest build sees
// no update, even with a higher prerelease published.
func TestStableBuildsMoveToRelease120(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.3.0-beta.1", Prerelease: true},
		{TagName: "v1.2.0"},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
	}
	for _, current := range []string{"1.0.0", "1.1.0"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.2.0" {
			t.Fatalf("selectRelease(%s) = %q, %t; want v1.2.0", current, selected.TagName, ok)
		}
		status, err := compareRelease(current, selected.TagName, "", "", time.Unix(0, 0))
		if err != nil || status.State != StateAvailable {
			t.Fatalf("%s against v1.2.0 = %+v, %v; want an available update", current, status, err)
		}
	}
	status, err := compareRelease("1.2.0", "v1.2.0", "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.2.0 against v1.2.0 = %+v, %v; want no update", status, err)
	}
}

// Every earlier stable build is offered 1.3.0, and the newest build sees
// no update, even with a higher prerelease published.
func TestStableBuildsMoveToRelease130(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.4.0-beta.1", Prerelease: true},
		{TagName: "v1.3.0"},
		{TagName: "v1.2.0"},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
	}
	for _, current := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.3.0" {
			t.Fatalf("selectRelease(%s) = %q, %t; want v1.3.0", current, selected.TagName, ok)
		}
		status, err := compareRelease(current, selected.TagName, "", "", time.Unix(0, 0))
		if err != nil || status.State != StateAvailable {
			t.Fatalf("%s against v1.3.0 = %+v, %v; want an available update", current, status, err)
		}
	}
	status, err := compareRelease("1.3.0", "v1.3.0", "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.3.0 against v1.3.0 = %+v, %v; want no update", status, err)
	}
}

// Every earlier stable build is offered 1.3.1, and 1.3.1 sees no update,
// even with a higher prerelease published.
func TestStableBuildsMoveToRelease131(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.4.0-beta.1", Prerelease: true},
		{TagName: "v1.3.1"},
		{TagName: "v1.3.0"},
		{TagName: "v1.2.0"},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
	}
	for _, current := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.3.1" {
			t.Fatalf("selectRelease(%s) = %q, %t; want v1.3.1", current, selected.TagName, ok)
		}
		status, err := compareRelease(current, selected.TagName, "", "", time.Unix(0, 0))
		if err != nil || status.State != StateAvailable {
			t.Fatalf("%s against v1.3.1 = %+v, %v; want an available update", current, status, err)
		}
	}
	status, err := compareRelease("1.3.1", "v1.3.1", "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.3.1 against v1.3.1 = %+v, %v; want no update", status, err)
	}
}

// Every earlier stable build is offered 1.3.2, and 1.3.2 sees no update,
// even with a higher prerelease published.
func TestStableBuildsMoveToRelease132(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.4.0-beta.1", Prerelease: true},
		{TagName: "v1.3.2"},
		{TagName: "v1.3.1"},
		{TagName: "v1.3.0"},
		{TagName: "v1.2.0"},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
	}
	for _, current := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.3.1"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.3.2" {
			t.Fatalf("selectRelease(%s) = %q, %t; want v1.3.2", current, selected.TagName, ok)
		}
		status, err := compareRelease(current, selected.TagName, "", "", time.Unix(0, 0))
		if err != nil || status.State != StateAvailable {
			t.Fatalf("%s against v1.3.2 = %+v, %v; want an available update", current, status, err)
		}
	}
	status, err := compareRelease("1.3.2", "v1.3.2", "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.3.2 against v1.3.2 = %+v, %v; want no update", status, err)
	}
}

// Every earlier stable build is offered 1.4.0, and 1.4.0 sees no update,
// even with a higher prerelease published.
func TestStableBuildsMoveToRelease140(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.5.0-beta.1", Prerelease: true},
		{TagName: "v1.4.0"},
		{TagName: "v1.3.2"},
		{TagName: "v1.3.1"},
		{TagName: "v1.3.0"},
		{TagName: "v1.2.0"},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
	}
	for _, current := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.3.1", "1.3.2"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.4.0" {
			t.Fatalf("selectRelease(%s) = %q, %t; want v1.4.0", current, selected.TagName, ok)
		}
		status, err := compareRelease(current, selected.TagName, "", "", time.Unix(0, 0))
		if err != nil || status.State != StateAvailable {
			t.Fatalf("%s against v1.4.0 = %+v, %v; want an available update", current, status, err)
		}
	}
	status, err := compareRelease("1.4.0", "v1.4.0", "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.4.0 against v1.4.0 = %+v, %v; want no update", status, err)
	}
}

// Every earlier stable build is offered 1.5.0, and 1.5.0 sees no update,
// even with a higher prerelease published.
func TestStableBuildsMoveToRelease150(t *testing.T) {
	t.Parallel()
	releases := []githubRelease{
		{TagName: "v1.6.0-beta.1", Prerelease: true},
		{TagName: "v1.5.0"},
		{TagName: "v1.4.0"},
		{TagName: "v1.3.2"},
		{TagName: "v1.3.1"},
		{TagName: "v1.3.0"},
		{TagName: "v1.2.0"},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
	}
	for _, current := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.3.1", "1.3.2", "1.4.0"} {
		selected, ok := selectRelease(current, releases)
		if !ok || selected.TagName != "v1.5.0" {
			t.Fatalf("selectRelease(%s) = %q, %t; want v1.5.0", current, selected.TagName, ok)
		}
		status, err := compareRelease(current, selected.TagName, "", "", time.Unix(0, 0))
		if err != nil || status.State != StateAvailable {
			t.Fatalf("%s against v1.5.0 = %+v, %v; want an available update", current, status, err)
		}
	}
	status, err := compareRelease("1.5.0", "v1.5.0", "", "", time.Unix(0, 0))
	if err != nil || status.State == StateAvailable {
		t.Fatalf("1.5.0 against v1.5.0 = %+v, %v; want no update", status, err)
	}
}

func TestCheckerFollowsReleasePagesForStableChannel(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Query().Get("page") == "2" {
			_ = json.NewEncoder(w).Encode([]githubRelease{{TagName: "v1.0.0"}})
			return
		}
		page := make([]githubRelease, releasePageSize)
		for index := range page {
			page[index] = githubRelease{TagName: "v2.0.0-alpha.1", Prerelease: true}
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(server.Close)

	status := New(Options{
		CurrentVersion: "0.9.0",
		Endpoint:       server.URL,
		HTTPClient:     server.Client(),
	}).Check(context.Background(), false)
	if status.State != StateAvailable || status.Latest == nil || status.Latest.Version != "1.0.0" {
		t.Fatalf("status = %+v, want paginated stable release", status)
	}
	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2", requests.Load())
	}
}

func TestReleaseSelectionAdvancesAlphaOrdinal(t *testing.T) {
	t.Parallel()
	selected, ok := selectRelease("0.1.0-alpha.10", []githubRelease{
		{TagName: "v0.1.0-alpha.11", Prerelease: true},
	})
	if !ok || selected.TagName != "v0.1.0-alpha.11" {
		t.Fatalf("selection = %q, %t; want alpha.11", selected.TagName, ok)
	}
}

func TestInitialFailureIsTemporarilyCached(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	now := time.Date(2026, time.August, 2, 12, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	checker := New(Options{
		CurrentVersion: "1.0.0",
		Endpoint:       server.URL,
		HTTPClient:     server.Client(),
		Clock:          func() time.Time { return now },
	})

	if got := checker.Check(context.Background(), false); got.State != StateError {
		t.Fatalf("initial state = %+v", got)
	}
	if got := checker.Check(context.Background(), false); got.State != StateError || requests.Load() != 1 {
		t.Fatalf("cached failure = %+v, requests = %d", got, requests.Load())
	}
	now = now.Add(defaultFailureTTL + time.Second)
	_ = checker.Check(context.Background(), false)
	if requests.Load() != 2 {
		t.Fatalf("requests after retry window = %d, want 2", requests.Load())
	}
}
