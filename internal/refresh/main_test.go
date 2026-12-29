package main

import (
	"context"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err, "fixture %s should be readable", name)
	return data
}

func TestFindCSVLink(t *testing.T) {
	t.Run("finds the CSV and skips the changelog", func(t *testing.T) {
		link, err := findCSVLink(readFixture(t, "landing.html"))
		require.NoError(t, err, "the landing page fixture should link to a CSV")
		require.Equal(t, "https://www.gleif.org/lei-data/code-lists/gleif-registration-authorities-list/2026-09-30_ra-list-v1.9.csv", link, "the CSV link should be found, not the changelog")
	})

	t.Run("no link", func(t *testing.T) {
		_, err := findCSVLink([]byte(`<a href="https://example.org/other.csv">other</a>`))
		require.ErrorIs(t, err, ErrNoCSVLink, "a page without a RA list link should return ErrNoCSVLink")
	})

	t.Run("rejects a link that spans lines", func(t *testing.T) {
		_, err := findCSVLink([]byte("<a href=\"https://example.org/ra-list\nvar x = 1 //.csv\">CSV</a>"))
		require.ErrorIs(t, err, ErrNoCSVLink, "a link with a line break would add code to the generated file")
	})
}

func TestParseCodes(t *testing.T) {
	t.Run("fixture with BOM, multi-line fields, and duplicates", func(t *testing.T) {
		codes, err := parseCodes(readFixture(t, "ra-list.csv"))
		require.NoError(t, err, "the RA list fixture should parse")
		require.Equal(t, []string{"RA000001", "RA000553", "RA777777"}, codes, "codes should be sorted and deduplicated, including placeholder codes")
	})

	testCases := []struct {
		name string
		csv  string
		err  error
	}{
		{
			name: "missing code column",
			csv:  "\"Name\",\"Country\"\n\"Foo\",\"US\"\n",
			err:  ErrNoCodeColumn,
		},
		{
			name: "empty file",
			csv:  "",
			err:  ErrNoCodeColumn,
		},
		{
			name: "header only",
			csv:  "\"Registration Authority Code\",\"Country\"\n",
			err:  ErrNoCodes,
		},
		{
			name: "code too short",
			csv:  "\"Registration Authority Code\"\n\"RA12\"\n",
			err:  ErrInvalidCode,
		},
		{
			name: "lowercase code",
			csv:  "\"Registration Authority Code\"\n\"ra000001\"\n",
			err:  ErrInvalidCode,
		},
		{
			name: "row without the code column",
			csv:  "\"Country\",\"Registration Authority Code\"\n\"US\"\n",
			err:  ErrInvalidCode,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseCodes([]byte(tc.csv))
			require.ErrorIs(t, err, tc.err, "parsing %q should fail with %v", tc.name, tc.err)
		})
	}
}

func TestRender(t *testing.T) {
	codes := []string{"RA000001", "RA000002", "RA000003", "RA000004", "RA000005", "RA000006", "RA000007", "RA000008", "RA000553"}
	content, err := render("https://example.org/ra.csv", "2026-12-28", codes)
	require.NoError(t, err, "the codes should render")

	require.Equal(t, "2026-12-28", retrievedDate(content), "the retrieved date should round-trip through the header")
	require.Equal(t, "", retrievedDate(nil), "a missing file should have no retrieved date")
	require.Contains(t, string(content), "// source: https://example.org/ra.csv\n", "the source should be recorded in the header")

	formatted, err := format.Source(content)
	require.NoError(t, err, "the output should be valid Go")
	require.Equal(t, string(formatted), string(content), "the output should already be gofmt formatted")

	file, err := parser.ParseFile(token.NewFileSet(), "authorities.gen.go", content, parser.ParseComments)
	require.NoError(t, err, "the output should parse")
	require.True(t, ast.IsGenerated(file), "Go tools should recognize the file as generated")
	require.Equal(t, "lei", file.Name.Name, "the file should belong to package lei")
	require.Nil(t, file.Doc, "the header should not become the package documentation")

	var written []string
	ast.Inspect(file, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok {
			written = append(written, strings.Trim(lit.Value, `"`))
		}
		return true
	})
	require.Equal(t, codes, written, "every code should be written once, in order")
}

// TestRunKeepsDateWhenUnchanged runs the refresh against a local server. A run
// that finds the same codes leaves the file untouched, including its retrieved
// date, so the CI check does not fail on every day. A change to the codes
// updates the date, and a bad download leaves the file as it was.
func TestRunKeepsDateWhenUnchanged(t *testing.T) {
	csvBody := readFixture(t, "ra-list.csv")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/landing":
			fmt.Fprintf(w, `<a href="%s/ra-list-test.csv">CSV</a>`, srv.URL)
		case "/ra-list-test.csv":
			w.Write(csvBody)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "authorities.gen.go")
	first := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	require.NoError(t, run(context.Background(), srv.URL+"/landing", out, first), "the first refresh should succeed")

	written, err := os.ReadFile(out)
	require.NoError(t, err, "the first refresh should write the generated file")
	require.Equal(t, "2026-12-28", retrievedDate(written), "the first refresh should record today's date")

	later := first.AddDate(0, 0, 3)
	require.NoError(t, run(context.Background(), srv.URL+"/landing", out, later), "a refresh with unchanged codes should succeed")
	unchanged, err := os.ReadFile(out)
	require.NoError(t, err, "the generated file should still be readable")
	require.Equal(t, string(written), string(unchanged), "a refresh with unchanged codes should leave the file byte for byte the same")

	csvBody = []byte("\"Registration Authority Code\"\n\"RA000002\"\n")
	require.NoError(t, run(context.Background(), srv.URL+"/landing", out, later), "a refresh with new codes should succeed")
	changed, err := os.ReadFile(out)
	require.NoError(t, err, "the generated file should still be readable")
	require.Contains(t, string(changed), `"RA000002"`, "new codes should be written")
	require.Equal(t, "2026-12-31", retrievedDate(changed), "new codes should update the date")

	for name, body := range map[string]string{"malformed": "\"Registration Authority Code\"\n\"oops\"\n", "empty": ""} {
		csvBody = []byte(body)
		require.Error(t, run(context.Background(), srv.URL+"/landing", out, later), "a %s download should fail", name)
		kept, err := os.ReadFile(out)
		require.NoError(t, err, "the generated file should survive a %s download", name)
		require.Equal(t, string(changed), string(kept), "a %s download should leave the file untouched", name)
	}

	require.ErrorIs(t, run(context.Background(), srv.URL+"/missing", out, later), ErrHTTPStatus, "a failed download should fail")
	kept, err := os.ReadFile(out)
	require.NoError(t, err, "the generated file should survive a failed download")
	require.Equal(t, string(changed), string(kept), "a failed download should leave the file untouched")
}

func TestFetch(t *testing.T) {
	// Retries should not slow the tests down.
	delay := retryDelay
	retryDelay = time.Millisecond
	t.Cleanup(func() { retryDelay = delay })

	// Each request without the cookie is redirected again, as happens when GLEIF
	// requests move between servers.
	t.Run("keeps cookies across redirects", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := r.Cookie("server"); err != nil {
				http.SetCookie(w, &http.Cookie{Name: "server", Value: "a", Path: "/"})
				http.Redirect(w, r, "/file", http.StatusTemporaryRedirect)
				return
			}
			fmt.Fprint(w, "content")
		}))
		defer srv.Close()

		body, err := fetch(context.Background(), srv.URL+"/file")
		require.NoError(t, err, "the redirect should end once the cookie is sent back")
		require.Equal(t, "content", string(body), "the body should be returned")
	})

	testCases := []struct {
		name     string
		statuses []int
		requests int
		err      error
	}{
		{
			name:     "recovers from temporary failures",
			statuses: []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusOK},
			requests: 3,
		},
		{
			name:     "gives up after the last attempt",
			statuses: []int{http.StatusBadGateway},
			requests: fetchAttempts,
			err:      ErrHTTPStatus,
		},
		{
			name:     "does not retry a missing file",
			statuses: []int{http.StatusNotFound},
			requests: 1,
			err:      ErrHTTPStatus,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// The last status repeats for any further requests.
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statuses[min(requests, len(tc.statuses)-1)])
				requests++
			}))
			defer srv.Close()

			_, err := fetch(context.Background(), srv.URL)

			require.ErrorIs(t, err, tc.err, "the result of the fetch should match")
			require.Equal(t, tc.requests, requests, "the number of requests should match")
		})
	}

	t.Run("stops waiting when the context ends", func(t *testing.T) {
		retryDelay = time.Hour
		defer func() { retryDelay = time.Millisecond }()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			cancel()
		}))
		defer srv.Close()

		_, err := fetch(ctx, srv.URL)
		require.ErrorIs(t, err, context.Canceled, "a canceled context should end the retries")
	})
}
