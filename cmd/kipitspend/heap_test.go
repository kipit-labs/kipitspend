package main

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
)

// The memory budgets of docs/design.md: TestOverviewHeap in every run; TestServerMemory, the whole server in a process
// of its own, with `make bench-memory` (Linux, /proc).

const (
	overviewHeap = 4 << 20  // what an overview of 10 000 entries may allocate
	restRSS      = 25 << 20 // the server after start-up
	importRSS    = 16 << 20 // 5 000 rows checked and stored, above rest
	bigRSS       = 40 << 20 // with 100 000 entries
	bigOverview  = 50 * time.Millisecond
)

// expenseOther is the id of the person's Other spending category.
func expenseOther(t *testing.T, c *client) string {
	t.Helper()
	for _, cat := range mustCategories(t, c) {
		if cat.Kind == "expense" && cat.Other {
			return cat.ID
		}
	}
	t.Fatal("no Other")
	return ""
}

// rows are n spending rows one a day back from today, n from first; amounts differ, so none is a duplicate.
func rows(first, n int) []map[string]any {
	out := make([]map[string]any, n)
	today := time.Now()
	for i := range out {
		k := first + i
		out[i] = map[string]any{"date": today.AddDate(0, 0, -k/14).Format(time.DateOnly), "kind": "expense", "amount": k + 1, "note": "shop"}
	}
	return out
}

// An overview of a person with 10 000 entries adds them up in SQL: what it allocates doesn't grow with them.
func TestOverviewHeap(t *testing.T) {
	app := newTestApp(t)
	ana := app.setUp(t)
	var me struct{ ID string }
	ana.do("GET", "/api/me", nil, &me)
	other := expenseOther(t, ana)
	es := make([]domain.Entry, 10_000)
	at := time.Now().UTC()
	for i, r := range rows(0, len(es)) {
		es[i] = domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: r["date"].(string), Amount: int64(i + 1), Currency: "EUR",
			HomeAmount: int64(i + 1), CategoryID: other, CreatedAt: at, UpdatedAt: at}
	}
	if err := app.st.AddEntries(t.Context(), me.ID, es); err != nil {
		t.Fatal(err)
	}
	want(t, "warm", ana.do("GET", ana.mine("/overview"), nil, nil), http.StatusOK)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	r := ana.do("GET", ana.mine("/overview"), nil, nil)
	runtime.ReadMemStats(&after)
	want(t, "overview", r, http.StatusOK)
	if got := after.TotalAlloc - before.TotalAlloc; got > overviewHeap {
		t.Fatalf("overview allocated %.1f MiB, budget %.1f", mib(got), mib(overviewHeap))
	}
}

func mib[N uint64 | int | float64](b N) float64 { return float64(b) / (1 << 20) }

// TestServerProcess is the server of TestServerMemory, in the process it starts: it writes its URL and serves.
func TestServerProcess(t *testing.T) {
	if os.Getenv("KIPITSPEND_SERVER_PROCESS") == "" {
		t.Skip("run by TestServerMemory")
	}
	st, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "kipitspend.db"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{SetupToken: setupToken, AppURL: "http://kipitspend.test", SecretKey: "memory secret key"}
	w, err := wire(t.Context(), cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("http://%s\n", ln.Addr())
	_ = http.Serve(ln, w.handler)
}

// rss is a process's resident memory, from /proc.
func rss(pid int) (float64, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), " kB"))
			return float64(kb) * 1024, err
		}
	}
	return 0, fmt.Errorf("no VmRSS")
}

// The server at rest, importing 5 000 rows, then holding 100 000 entries of one person (20 years of a busy life).
func TestServerMemory(t *testing.T) {
	if os.Getenv("KIPITSPEND_BENCH_MEMORY") == "" {
		t.Skip("make bench-memory")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerProcess$")
	cmd.Env = append(os.Environ(), "KIPITSPEND_SERVER_PROCESS=1")
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	url, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	app := &testApp{url: strings.TrimSpace(url)}
	measure := func(what string) float64 {
		t.Helper()
		r, err := rss(cmd.Process.Pid)
		if err != nil {
			t.Skip("no /proc: ", err)
		}
		t.Logf("%-20s RSS %5.1f MiB", what, mib(r))
		return r
	}

	rest := measure("at rest")
	if rest > restRSS {
		t.Errorf("at rest %.1f MiB RSS, budget %.1f", mib(rest), mib(restRSS))
	}
	ana := app.setUp(t)
	other := expenseOther(t, ana)
	add := func(first int) {
		rs := rows(first, 5000)
		for _, r := range rs {
			r["categoryId"] = other
		}
		var done struct{ Imported int }
		want(t, "import", ana.do("POST", ana.mine("/imports"), map[string]any{"rows": rs}, &done), http.StatusOK)
		if done.Imported != len(rs) {
			t.Fatalf("imported %d", done.Imported)
		}
	}
	add(0)
	if r := measure("5 000 rows imported"); r-rest > importRSS {
		t.Errorf("the import took %.1f MiB, budget %.1f", mib(r-rest), mib(importRSS))
	}
	for first := 5000; first < 100_000; first += 5000 {
		add(first)
	}
	for _, page := range []string{"/overview", "/year"} {
		want(t, "warm", ana.do("GET", ana.mine(page), nil, nil), http.StatusOK)
		start := time.Now()
		for range 10 {
			ana.do("GET", ana.mine(page), nil, nil)
		}
		took := time.Since(start) / 10
		t.Logf("%s of 100 000 entries: %v", page, took)
		if took > bigOverview {
			t.Errorf("%s took %v, budget %v", page, took, bigOverview)
		}
	}
	if r := measure("100 000 entries"); r > bigRSS {
		t.Errorf("%.1f MiB RSS, budget %.1f", mib(r), mib(bigRSS))
	}
}
