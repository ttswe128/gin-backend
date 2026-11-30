//go:build parity

// Package parity is a functional comparison of the Gin backend with the Spring Boot reference.
// Run it through parity/run.sh, which starts both backends on fresh, identically seeded databases.
//
// For every request of the corpus it compares the status code, the Content-Type media type, the JSON
// body (as parsed JSON, so 79.5 equals 79.50 and key order is irrelevant), and the number of SQL
// statements PostgreSQL received for the request (log_statement=all). Finally it compares the products
// table of both databases. Wire-level details (headers, framing, connection handling) are not compared.
package parity

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type target struct {
	name, baseURL, dsn, container string
}

func targets(t *testing.T) (spring, gin target) {
	get := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set; run parity/run.sh", k)
		}
		return v
	}
	return target{"spring", get("PARITY_SPRING_URL"), get("PARITY_SPRING_DSN"), get("PARITY_SPRING_PG")},
		target{"gin", get("PARITY_GIN_URL"), get("PARITY_GIN_DSN"), get("PARITY_GIN_PG")}
}

type result struct {
	Status    int
	MediaType string
	Location  string
	Body      any // parsed JSON (numbers as json.Number values), nil when empty
	RawBody   string
	SQL       []string
}

func TestParity(t *testing.T) {
	spring, gin := targets(t)
	reqs := corpus()
	springRes := run(t, spring, reqs)
	ginRes := run(t, gin, reqs)

	writeOut(t, spring.name, reqs, springRes)
	writeOut(t, gin.name, reqs, ginRes)

	for i, r := range reqs {
		if diff := compare(r, springRes[i], ginRes[i]); diff != "" {
			t.Errorf("%s (%s %s): %s\n--- spring\n%s\n--- gin\n%s", r.Name, r.Method, r.Path, diff,
				springRes[i].describe(), ginRes[i].describe())
		}
	}

	ss, gs := tableState(t, spring), tableState(t, gin)
	if ss != gs {
		t.Errorf("final products table differs:\nspring: %s\ngin:    %s", ss, gs)
	}
}

// frameworkError reports responses whose detail text is produced by the framework itself (unknown route,
// unsupported method or media type). Only their status and title are compared.
func frameworkError(r result) bool {
	return r.Status == http.StatusMethodNotAllowed || r.Status == http.StatusUnsupportedMediaType ||
		(r.Status == http.StatusNotFound && title(r) == "Not Found")
}

func title(r result) any {
	if m, ok := r.Body.(map[string]any); ok {
		return m["title"]
	}
	return nil
}

func compare(req request, s, g result) string {
	switch {
	case s.Status != g.Status:
		return fmt.Sprintf("status %d vs %d", s.Status, g.Status)
	case s.MediaType != g.MediaType:
		return fmt.Sprintf("content type %q vs %q", s.MediaType, g.MediaType)
	case s.Location != g.Location:
		return fmt.Sprintf("Location %q vs %q", s.Location, g.Location)
	case len(s.SQL) != len(g.SQL):
		return fmt.Sprintf("%d vs %d SQL statements", len(s.SQL), len(g.SQL))
	case looseCases[req.Name] || frameworkError(s):
		if title(s) != title(g) {
			return fmt.Sprintf("title %v vs %v", title(s), title(g))
		}
	case !jsonEqual(s.Body, g.Body):
		return "body differs"
	}
	return ""
}

// jsonEqual compares parsed JSON, treating numbers by value. Problem bodies may carry "type":"about:blank"
// on one side only; RFC 9457 defines that as the default, so it is ignored.
func jsonEqual(a, b any) bool {
	return reflect.DeepEqual(canonical(a), canonical(b))
}

func canonical(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			if k == "type" && e == "about:blank" {
				continue
			}
			out[k] = canonical(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = canonical(e)
		}
		return out
	case json.Number:
		f, err := strconv.ParseFloat(string(x), 64)
		if err != nil {
			return string(x)
		}
		return f
	default:
		return v
	}
}

func run(t *testing.T, tg target, reqs []request) []result {
	ctx := context.Background()
	marker, err := pgx.Connect(ctx, tg.dsn)
	if err != nil {
		t.Fatalf("%s: connect marker session: %v", tg.name, err)
	}
	defer marker.Close(ctx)
	var markerPID int
	if err := marker.QueryRow(ctx, "select pg_backend_pid()").Scan(&markerPID); err != nil {
		t.Fatal(err)
	}
	mark := func(name string) {
		if _, err := marker.Exec(ctx, "SELECT 'PARITY-MARK "+name+"'"); err != nil {
			t.Fatal(err)
		}
	}

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       30 * time.Second,
	}
	results := make([]result, len(reqs))
	var generated []string
	for i, r := range reqs {
		mark(r.Name)
		var body io.Reader
		if r.ContentType != "" {
			body = strings.NewReader(r.Body)
		}
		req, err := http.NewRequest(r.Method, tg.baseURL+r.Path, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "application/json, application/problem+json")
		if r.ContentType != "" && r.ContentType != "-" {
			req.Header.Set("Content-Type", r.ContentType)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", tg.name, r.Name, err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		res := result{Status: resp.StatusCode, Location: resp.Header.Get("Location"), RawBody: string(b)}
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			res.MediaType, _, _ = mime.ParseMediaType(ct)
		}
		if res.Location != "" {
			generated = append(generated, res.Location[strings.LastIndex(res.Location, "/")+1:])
		}
		results[i] = res
	}
	mark("__end__")

	sqlByRequest := readSQL(t, tg, markerPID, len(reqs))
	gen := map[string]bool{}
	for _, g := range generated {
		gen[g] = true
	}
	replace := func(s string) string {
		return uuidRe.ReplaceAllStringFunc(s, func(u string) string {
			if gen[u] {
				return "<generated-id>"
			}
			return u
		})
	}
	for i := range results {
		r := &results[i]
		r.SQL = sqlByRequest[i]
		r.Location = replace(r.Location)
		r.RawBody = replace(r.RawBody)
		if r.RawBody != "" {
			dec := json.NewDecoder(strings.NewReader(r.RawBody))
			dec.UseNumber()
			if err := dec.Decode(&r.Body); err != nil {
				r.Body = r.RawBody // not JSON: compare as text
			}
		}
	}
	return results
}

var (
	uuidRe     = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	logLine    = regexp.MustCompile(`^\S+ \S+ \S+ \[(\d+)\] (LOG|DETAIL):  (.*)$`)
	execPrefix = regexp.MustCompile(`^(statement|execute [^:]+): ?`)
)

// readSQL splits the PostgreSQL statement log at the markers and returns, per request, the statements
// the backend sent. Connection-validation pings (pgjdbc isValid() "" / pgx "-- ping") are dropped: they
// depend on pool timing, not on request handling. Parameter (DETAIL) lines are not statements.
func readSQL(t *testing.T, tg target, markerPID, n int) [][]string {
	time.Sleep(500 * time.Millisecond)
	out, err := exec.Command("docker", "logs", tg.container).CombinedOutput()
	if err != nil {
		t.Fatalf("docker logs %s: %v", tg.container, err)
	}
	out = out[bytes.LastIndex(out, []byte("PARITY-MARK "+corpus()[0].Name+"'"))-200:]
	res := make([][]string, n)
	idx := -1
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		m := logLine.FindStringSubmatch(sc.Text())
		if m == nil || m[2] != "LOG" {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		if pid == markerPID {
			if strings.Contains(m[3], "PARITY-MARK ") {
				idx++
			}
			continue
		}
		if idx < 0 || idx >= n {
			continue
		}
		text := execPrefix.ReplaceAllString(m[3], "")
		if text == "" || text == "-- ping" || text == ";" {
			continue
		}
		res[idx] = append(res[idx], text)
	}
	return res
}

// tableState fingerprints the products table without the random IDs of created rows.
// Prices are compared by value (79.5 = 79.50) via the numeric type.
func tableState(t *testing.T, tg target) string {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, tg.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var count int64
	var content, seededIDs string
	err = conn.QueryRow(ctx, `
		select count(*),
		       md5(string_agg(category_id || '|' || name || '|' || price::numeric(12,2) || '|' || quantity, ',' order by category_id, name, price, quantity)),
		       md5(string_agg(id::text, ',' order by id) filter (where name like 'Product %'))
		from products`).Scan(&count, &content, &seededIDs)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("rows=%d content=%s seeded-ids=%s", count, content, seededIDs)
}

func (r result) describe() string {
	return fmt.Sprintf("status=%d type=%s location=%s\nbody=%s\nsql (%d):\n  %s",
		r.Status, r.MediaType, r.Location, r.RawBody, len(r.SQL), strings.Join(r.SQL, "\n  "))
}

// writeOut keeps every response and its SQL under parity/out/<backend>/ for inspection.
func writeOut(t *testing.T, name string, reqs []request, res []result) {
	dir := "out/" + name
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, r := range reqs {
		_ = os.WriteFile(dir+"/"+r.Name+".txt", []byte(res[i].describe()+"\n"), 0o644)
	}
}
