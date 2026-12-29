// Command refresh downloads the GLEIF Registration Authorities List and writes
// its codes to authorities.gen.go as a sorted Go array. It is run with go
// generate from the repository root.
package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"go/format"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	// landingPage lists the current release of the list. The CSV link on it
	// changes with each release, so the refresh finds it on the page.
	landingPage = "https://www.gleif.org/en/lei-data/code-lists/gleif-registration-authorities-list"
	outputFile  = "authorities.gen.go"
	codeColumn  = "Registration Authority Code"
	retrieved   = "// retrieved: "
	userAgent   = "lei-refresh (+https://github.com/trisacrypto/lei)"
)

// fetchAttempts is the number of times a request is tried before giving up.
const fetchAttempts = 4

// retryDelay is the wait before the first retry; it doubles after each one. It
// is a variable so that tests do not have to wait.
var retryDelay = 2 * time.Second

// codesPerLine is the number of codes on each line of the generated array.
const codesPerLine = 8

// utf8BOM is the byte order mark that starts the GLEIF CSV.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

var (
	csvLinkPattern = regexp.MustCompile(`href="(https?://[^"\s]*ra-list[^"\s]*\.csv)"`)
	codePattern    = regexp.MustCompile(`^RA[0-9]{6}$`)
)

func main() {
	out := flag.String("out", outputFile, "path of the Go file to write")
	flag.Parse()

	if err := run(context.Background(), landingPage, *out, time.Now().UTC()); err != nil {
		fmt.Fprintf(os.Stderr, "refresh failed: %s\n", err)
		os.Exit(1)
	}
}

// run fetches the list from the landing page and writes the codes to out. The
// retrieved date in out only changes when the source or the codes change, so an
// unchanged list leaves the file byte for byte the same.
func run(ctx context.Context, landing, out string, now time.Time) error {
	page, err := fetch(ctx, landing)
	if err != nil {
		return err
	}

	source, err := findCSVLink(page)
	if err != nil {
		return err
	}

	body, err := fetch(ctx, source)
	if err != nil {
		return err
	}

	codes, err := parseCodes(body)
	if err != nil {
		return err
	}

	existing, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not read %s: %w", out, err)
	}

	// Render with the previous retrieval date first: if that matches the file on
	// disk, nothing has changed and the file is left alone.
	content, err := render(source, retrievedDate(existing), codes)
	if err != nil {
		return err
	}
	if bytes.Equal(content, existing) {
		log.Printf("%s is up to date with %d codes", out, len(codes))
		return nil
	}

	if content, err = render(source, now.Format(time.DateOnly), codes); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return fmt.Errorf("could not create the directory for %s: %w", out, err)
	}
	if err := os.WriteFile(out, content, 0o644); err != nil {
		return fmt.Errorf("could not write %s: %w", out, err)
	}

	log.Printf("wrote %d codes to %s from %s", len(codes), out, source)
	return nil
}

// fetch returns the body of a GET request to url, or an error for any status
// other than 200 OK. Failures that may be temporary are retried with a doubling
// delay: a request that gets no complete response, a 429, or a 5xx status.
func fetch(ctx context.Context, url string) ([]byte, error) {
	delay := retryDelay
	for attempt := 1; ; attempt++ {
		body, temporary, err := fetchOnce(ctx, url)
		if err == nil || !temporary || attempt == fetchAttempts {
			return body, err
		}

		log.Printf("attempt %d of %d failed, retrying in %s: %s", attempt, fetchAttempts, delay, err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
}

// fetchOnce makes a single request for [fetch], also reporting whether a
// failure is worth retrying.
//
// The client keeps cookies while it follows redirects. GLEIF has several
// servers, each redirecting to its own copy of a file, and uses a cookie to keep
// a client on one of them. Without it the redirects bounce between servers until
// the client gives up.
func fetchOnce(ctx context.Context, url string) (body []byte, temporary bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, fmt.Errorf("could not build request for %s: %w", url, err)
	}
	req.Header.Set("User-Agent", userAgent)

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, false, fmt.Errorf("could not create a cookie jar: %w", err)
	}

	client := &http.Client{Jar: jar, Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("could not fetch %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		temporary = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
		return nil, temporary, fmt.Errorf("%w %s from %s", ErrHTTPStatus, resp.Status, url)
	}

	if body, err = io.ReadAll(resp.Body); err != nil {
		return nil, true, fmt.Errorf("could not read %s: %w", url, err)
	}
	return body, false, nil
}

// findCSVLink returns the first link to a Registration Authorities CSV on the
// landing page.
func findCSVLink(page []byte) (string, error) {
	match := csvLinkPattern.FindSubmatch(page)
	if match == nil {
		return "", ErrNoCSVLink
	}
	return string(match[1]), nil
}

// parseCodes reads the GLEIF CSV and returns its Registration Authority codes,
// sorted and without duplicates. Every code must match the RA000000 format.
func parseCodes(body []byte) ([]string, error) {
	// The GLEIF file starts with a UTF-8 byte order mark, which would otherwise
	// become part of the first column name.
	body = bytes.TrimPrefix(body, utf8BOM)

	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("could not parse the GLEIF CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, ErrNoCodeColumn
	}

	col := -1
	for i, name := range rows[0] {
		if strings.TrimSpace(name) == codeColumn {
			col = i
			break
		}
	}
	if col < 0 {
		return nil, ErrNoCodeColumn
	}

	seen := make(map[string]struct{})
	codes := make([]string, 0, len(rows)-1)
	for n, row := range rows[1:] {
		if col >= len(row) {
			return nil, fmt.Errorf("%w: record %d has no code column", ErrInvalidCode, n+2)
		}

		code := strings.TrimSpace(row[col])
		if !codePattern.MatchString(code) {
			return nil, fmt.Errorf("%w %q in record %d", ErrInvalidCode, code, n+2)
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
	}

	if len(codes) == 0 {
		return nil, ErrNoCodes
	}
	slices.Sort(codes)
	return codes, nil
}

// render returns the contents of the generated Go file: a header that records
// the source and the retrieval date, then the codes in an array. The array
// length is left to the compiler.
func render(source, date string, codes []string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("// Code generated by go generate from the GLEIF Registration Authorities List. DO NOT EDIT.\n")
	fmt.Fprintf(&buf, "// source: %s\n%s%s\n\n", source, retrieved, date)
	buf.WriteString("package lei\n\n")
	buf.WriteString("// registrationAuthorities are the codes on the GLEIF list, sorted so that they\n")
	buf.WriteString("// can be searched.\n")
	buf.WriteString("var registrationAuthorities = [...]string{\n")
	for line := range slices.Chunk(codes, codesPerLine) {
		for _, code := range line {
			fmt.Fprintf(&buf, "%q,", code)
		}
		buf.WriteString("\n")
	}
	buf.WriteString("}\n")

	content, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("could not format the generated code: %w", err)
	}
	return content, nil
}

// retrievedDate returns the date recorded in an existing generated file, or an empty
// string if there is none.
func retrievedDate(data []byte) string {
	for line := range strings.SplitSeq(string(data), "\n") {
		if date, ok := strings.CutPrefix(line, retrieved); ok {
			return date
		}
	}
	return ""
}
