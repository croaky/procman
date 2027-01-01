package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/croaky/is"
)

func TestMain(m *testing.M) {
	cmd := exec.Command("go", "build", "-o", "procman", ".")
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to build: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	os.Remove("procman")
	os.Remove("Procfile.dev")
	os.Exit(code)
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    []string
		wantErr bool
	}{
		{
			name:    "No arguments",
			args:    []string{"procman"},
			want:    nil,
			wantErr: true,
		},
		{
			name:    "Single process",
			args:    []string{"procman", "web"},
			want:    []string{"web"},
			wantErr: false,
		},
		{
			name:    "Multiple processes",
			args:    []string{"procman", "web,db,cache"},
			want:    []string{"web", "db", "cache"},
			wantErr: false,
		},
		{
			name:    "Extra whitespace",
			args:    []string{"procman", "web, db , cache "},
			want:    []string{"web", "db", "cache"},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := is.NewRelaxed(t)

			got, err := parseArgs(tt.args)

			if tt.wantErr {
				is.HasErr(err)
			} else {
				is.NoErr(err)
			}
			is.Eq(got, tt.want)
		})
	}
}

func TestParseProcfile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []procDef
		wantErr bool
	}{
		{
			name:    "Valid procfile",
			content: "web: npm start\nworker: npm run worker",
			want: []procDef{
				{name: "web", cmd: "npm start"},
				{name: "worker", cmd: "npm run worker"},
			},
			wantErr: false,
		},
		{
			name:    "Empty procfile",
			content: "",
			want:    nil,
			wantErr: true,
		},
		{
			name:    "Invalid format",
			content: "web npm start",
			want:    nil,
			wantErr: true,
		},
		{
			name:    "Duplicate names",
			content: "web: npm start\nweb: npm run something",
			want:    nil,
			wantErr: true,
		},
		{
			name:    "With watch patterns",
			content: "web: bundle exec ruby cmd/web.rb  # watch: lib/**/*.rb,ui/**/*.haml",
			want: []procDef{
				{name: "web", cmd: "bundle exec ruby cmd/web.rb", watchPatterns: []string{"lib/**/*.rb", "ui/**/*.haml"}},
			},
			wantErr: false,
		},
		{
			name:    "Watch patterns with a dot-slash prefix",
			content: "www: go run ./cmd/www  # watch: ./**/*.go,./ui/**/*.hml",
			want: []procDef{
				{name: "www", cmd: "go run ./cmd/www", watchPatterns: []string{"**/*.go", "ui/**/*.hml"}},
			},
			wantErr: false,
		},
		{
			name:    "Mixed with and without watch",
			content: "web: ruby web.rb  # watch: *.rb\nesbuild: bun build",
			want: []procDef{
				{name: "web", cmd: "ruby web.rb", watchPatterns: []string{"*.rb"}},
				{name: "esbuild", cmd: "bun build"},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := is.NewRelaxed(t)

			got, err := parseProcfile(strings.NewReader(tt.content))

			if tt.wantErr {
				is.HasErr(err)
			} else {
				is.NoErr(err)
			}
			is.Eq(got, tt.want)
		})
	}
}

func TestSetupProcesses(t *testing.T) {
	tests := []struct {
		name      string
		defs      []procDef
		procNames []string
		wantError bool
	}{
		{
			name: "Valid setup",
			defs: []procDef{
				{name: "web", cmd: "command1"},
				{name: "db", cmd: "command2"},
			},
			procNames: []string{"web", "db"},
			wantError: false,
		},
		{
			name: "Invalid process name",
			defs: []procDef{
				{name: "web", cmd: "command1"},
			},
			procNames: []string{"web", "api"},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := is.New(t)

			mgr := manager{output: &output{}}
			err := mgr.setupProcesses(tt.defs, tt.procNames)

			if tt.wantError {
				is.HasErr(err)
			} else {
				is.NoErr(err)
			}
		})
	}
}

func TestSetupSignalHandling(t *testing.T) {
	is := is.New(t)

	mgr := manager{output: &output{}, procs: make([]*process, 2)}
	mgr.setupSignalHandling()

	is.NotNil(mgr.done)
	is.NotNil(mgr.interrupted)
}

func TestInit(t *testing.T) {
	is := is.New(t)

	out := &output{}
	procs := []*process{{name: "testProcess"}}

	out.init(procs)

	is.Eq(out.maxNameLength, len(procs[0].name))
	is.NotNil(out.pipes)
}

func TestWriteLine(t *testing.T) {
	is := is.New(t)

	out := &output{maxNameLength: 11} // Length of "testProcess"
	proc := &process{name: "testProcess", color: 31}

	// Capture standard output
	originalStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	out.writeLine(proc, []byte("Hello world"))

	w.Close()
	os.Stdout = originalStdout

	var buf bytes.Buffer
	_, err := buf.ReadFrom(r)
	is.NoErr(err)

	is.Eq(buf.String(), "\033[1;38;5;31mtestProcess \033[0m| Hello world\n")
}

func TestWriteErr(t *testing.T) {
	is := is.New(t)

	out := &output{maxNameLength: 11}
	proc := &process{name: "testProcess", color: 31}
	testErr := fmt.Errorf("test error")

	originalStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	out.writeErr(proc, testErr)

	w.Close()
	os.Stdout = originalStdout

	var buf bytes.Buffer
	_, err := buf.ReadFrom(r)
	is.NoErr(err)

	is.Eq(buf.String(), "\033[1;38;5;31mtestProcess \033[0m| \033[0;31mtest error\033[0m\n")
}

func TestMatchesPattern(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		path     string
		want     bool
	}{
		{
			name:     "Simple glob match",
			patterns: []string{"*.rb"},
			path:     "app.rb",
			want:     true,
		},
		{
			name:     "Simple glob no match",
			patterns: []string{"*.rb"},
			path:     "app.go",
			want:     false,
		},
		{
			name:     "Recursive glob match",
			patterns: []string{"lib/**/*.rb"},
			path:     "lib/models/user.rb",
			want:     true,
		},
		{
			name:     "Recursive glob no match wrong dir",
			patterns: []string{"lib/**/*.rb"},
			path:     "app/models/user.rb",
			want:     false,
		},
		{
			name:     "Multiple patterns first matches",
			patterns: []string{"*.rb", "*.haml"},
			path:     "view.haml",
			want:     true,
		},
		{
			name:     "Multiple patterns none match",
			patterns: []string{"*.rb", "*.haml"},
			path:     "style.css",
			want:     false,
		},
		{
			name:     "Directory pattern match",
			patterns: []string{"ui/**/*.haml"},
			path:     "ui/views/index.haml",
			want:     true,
		},
		{
			// A watch on "." names its files this way under inotify.
			name:     "Dot-slash prefix match",
			patterns: []string{"*.rb"},
			path:     "./app.rb",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := is.New(t)

			mgr := &manager{watchDir: ""} // empty means path is already relative
			got := mgr.matchPatterns(tt.patterns, mgr.relPath(tt.path))

			is.Eq(got, tt.want)
		})
	}
}

// watchTree makes a tree under a temporary directory, changes to it,
// and returns its directories in the order it made them.
func watchTree(t testing.TB, width int) []string {
	t.Chdir(t.TempDir())
	dirs := []string{"."}
	for i := range width {
		for j := range width {
			dir := filepath.Join(fmt.Sprintf("d%d", i), fmt.Sprintf("e%d", j))
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "a.go"), nil, 0644); err != nil {
				t.Fatal(err)
			}
			if j == 0 {
				dirs = append(dirs, filepath.Dir(dir))
			}
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func TestWatchDirs(t *testing.T) {
	is := is.New(t)

	tree := watchTree(t, 2)
	for _, dir := range []string{"tmp/cache/deep", "d0/node_modules/a/b", ".git/a/b"} {
		is.NoErr(os.MkdirAll(dir, 0755))
		is.NoErr(os.WriteFile(filepath.Join(dir, "a.go"), nil, 0644))
	}
	procs := []*process{
		{name: "web", watchPatterns: []string{"**/*.go", "**/*.hml"}},
		{name: "worker", watchPatterns: []string{"d0/**/*.go"}},
	}
	got := watchDirs(procs, &ignoreRules{rules: []ignoreRule{{pattern: "tmp"}}})

	want := map[string]bool{}
	for _, d := range tree {
		want[d] = true
	}
	is.Eq(got, want)
}

func TestWatchDirsKeepsRoot(t *testing.T) {
	for _, rule := range []string{".*", "*", "/*"} {
		t.Run(rule, func(t *testing.T) {
			is := is.New(t)

			t.Chdir(t.TempDir())
			is.NoErr(os.MkdirAll("lib", 0755))
			is.NoErr(os.MkdirAll(".cache", 0755))
			is.NoErr(os.WriteFile(".gitignore", []byte(rule+"\n!lib\n"), 0644))
			ig, err := loadIgnoreRules(".gitignore")
			is.NoErr(err)

			// No file matches yet, so only the walk can find lib.
			procs := []*process{{name: "web", watchPatterns: []string{"**/*.go"}}}
			is.Eq(watchDirs(procs, ig), map[string]bool{".": true, "lib": true})
		})
	}
}

func TestWatchDirsLiteralPrefix(t *testing.T) {
	is := is.New(t)

	t.Chdir(t.TempDir())
	for _, dir := range []string{"tmp/cache/tmp/x", "node_modules/a"} {
		is.NoErr(os.MkdirAll(dir, 0755))
		is.NoErr(os.WriteFile(filepath.Join(dir, "a.go"), nil, 0644))
	}

	// The pattern names tmp/cache, so the tmp rule does not apply above
	// it. node_modules is pruned even when the pattern names it.
	procs := []*process{
		{name: "web", watchPatterns: []string{"tmp/cache/**/*.go", "node_modules/a/*.go"}},
	}
	got := watchDirs(procs, &ignoreRules{rules: []ignoreRule{{pattern: "tmp"}}})

	is.Eq(got, map[string]bool{"tmp/cache": true})
}

func BenchmarkWatchDirs(b *testing.B) {
	watchTree(b, 10)
	procs := []*process{
		{name: "web", watchPatterns: []string{"**/*.go", "**/*.hml"}},
		{name: "css", watchPatterns: []string{"**/*.scss"}},
	}
	ignore := &ignoreRules{}
	b.ReportAllocs()
	for b.Loop() {
		watchDirs(procs, ignore)
	}
}

// benchProcfile is a Procfile.dev of the size a Rails app has.
const benchProcfile = `clock: bundle exec ruby cmd/clock.rb  # watch: lib/**/*.rb,cmd/clock.rb
esbuild: bun run buildwatch
queues: bundle exec ruby cmd/queues.rb  # watch: lib/**/*.rb,cmd/queues.rb
web: bundle exec ruby cmd/web.rb  # watch: lib/**/*.rb,ui/**/*.haml,cmd/web.rb

css: bun run tailwind --watch
postgres: postgres -D tmp/db -p 5432
redis: redis-server --port 6379 --save ""
mail: mailpit --smtp 127.0.0.1:1025
worker-high: bundle exec ruby cmd/worker.rb high  # watch: lib/**/*.rb
worker-low: bundle exec ruby cmd/worker.rb low  # watch: lib/**/*.rb
`

func BenchmarkParseProcfile(b *testing.B) {
	b.SetBytes(int64(len(benchProcfile)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := parseProcfile(strings.NewReader(benchProcfile)); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkWriteLine measures the path every line of process output
// takes. It sends os.Stdout to the null device for the run.
func BenchmarkWriteLine(b *testing.B) {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer null.Close()
	stdout := os.Stdout
	os.Stdout = null
	defer func() { os.Stdout = stdout }()

	proc := &process{name: "web", color: 42}
	out := &output{}
	out.init([]*process{proc, {name: "worker-high"}})
	line := []byte(`[67296] - Worker 1 (PID: 67331) booted in 0.9s, phase: 0 GET /assets/app.css 200`)
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	for b.Loop() {
		out.writeLine(proc, line)
	}
}

func BenchmarkIgnoreRulesSkip(b *testing.B) {
	path := filepath.Join(b.TempDir(), ".gitignore")
	gitignore := "# deps\n/vendor/bundle\nnode_modules/\n\n# build\n/public/assets\n/public/packs\n" +
		"dist/\ncoverage/\n*.log\n/tmp\n!/tmp/.keep\n/log\n.DS_Store\n/storage\n.env*\n"
	if err := os.WriteFile(path, []byte(gitignore), 0644); err != nil {
		b.Fatal(err)
	}
	ig, err := loadIgnoreRules(path)
	if err != nil {
		b.Fatal(err)
	}
	paths := []string{
		"lib", "lib/models", "lib/models/concerns", "ui/views/admin",
		"public/assets", "tmp", "vendor/bundle", "cmd",
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, p := range paths {
			ig.skip(p)
		}
	}
}

// BenchmarkMatchEvent measures the work the watch loop does for each
// file event: it makes the path relative, then matches each process.
func BenchmarkMatchEvent(b *testing.B) {
	defs, err := parseProcfile(strings.NewReader(benchProcfile))
	if err != nil {
		b.Fatal(err)
	}
	mgr := &manager{watchDir: "/Users/dev/src/app"}
	for _, d := range defs {
		if len(d.watchPatterns) > 0 {
			mgr.watched = append(mgr.watched, &process{name: d.name, watchPatterns: d.watchPatterns})
		}
	}
	events := []string{
		"/Users/dev/src/app/lib/models/user.rb",
		"/Users/dev/src/app/ui/views/admin/index.haml",
		"/Users/dev/src/app/public/assets/app.css",
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, e := range events {
			rel := mgr.relPath(e)
			for _, proc := range mgr.watched {
				mgr.matchPatterns(proc.watchPatterns, rel)
			}
		}
	}
}

func TestIgnoreRulesSkip(t *testing.T) {
	tests := []struct {
		name      string
		gitignore string
		path      string
		want      bool
	}{
		{
			name: ".git is always pruned",
			path: ".git",
			want: true,
		},
		{
			name: "node_modules is pruned unnamed",
			path: "node_modules",
			want: true,
		},
		{
			name: "nested node_modules is pruned",
			path: "ui/node_modules",
			want: true,
		},
		{
			name:      "source is kept",
			gitignore: "tmp\n",
			path:      "lib/models",
			want:      false,
		},
		{
			name:      "unanchored rule matches any segment",
			gitignore: "tmp\n",
			path:      "lib/tmp",
			want:      true,
		},
		{
			name:      "anchored rule matches only at root",
			gitignore: "/tmp\n",
			path:      "lib/tmp",
			want:      false,
		},
		{
			name:      "negation re-includes",
			gitignore: "build\n!build/keep\n",
			path:      "build/keep",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := is.New(t)

			path := filepath.Join(t.TempDir(), ".gitignore")
			if tt.gitignore != "" {
				is.NoErr(os.WriteFile(path, []byte(tt.gitignore), 0644))
			}

			ig, err := loadIgnoreRules(path)
			is.NoErr(err)
			is.Eq(ig.skip(tt.path), tt.want)
		})
	}
}

func TestProcmanIntegration(t *testing.T) {
	is := is.New(t)

	content := "echo: echo 'hello'\nsleep: sleep 10"
	is.NoErr(os.WriteFile("Procfile.dev", []byte(content), 0644))
	defer os.Remove("Procfile.dev")

	cmd := exec.Command("./procman", "echo,sleep")
	is.NoErr(cmd.Start())

	time.Sleep(1 * time.Second)

	is.NoErr(cmd.Process.Signal(os.Interrupt))
	is.NoErr(cmd.Wait())
}

func TestRestartOnFileChange(t *testing.T) {
	is := is.New(t)

	dir := t.TempDir()
	procfile := "echo: echo run; sleep 5  # watch: *.rb\n"
	is.NoErr(os.WriteFile(filepath.Join(dir, "Procfile.dev"), []byte(procfile), 0644))
	// Create an initial .rb file so the watcher has something to watch
	is.NoErr(os.WriteFile(filepath.Join(dir, "init.rb"), []byte(""), 0644))

	cwd, err := os.Getwd()
	is.NoErr(err)
	exe := filepath.Join(cwd, "procman")
	cmd := exec.Command(exe, "echo")
	cmd.Dir = dir
	stdout, err := cmd.StdoutPipe()
	is.NoErr(err)
	is.NoErr(cmd.Start())
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}()

	sc := bufio.NewScanner(stdout)
	watching := make(chan struct{})
	restarted := make(chan struct{})
	var mu sync.Mutex
	var lines []string
	seen := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(lines, "\n")
	}
	go func() {
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			lines = append(lines, line)
			mu.Unlock()
			if strings.Contains(line, "watching ") {
				close(watching)
			}
			if strings.Contains(line, "restarting...") {
				close(restarted)
				return
			}
		}
		_ = sc.Err()
	}()

	// Wait for the watch to exist before writing. A write that lands
	// first produces no event and nothing writes again, so a sleep here
	// is a guess at how long a loaded box takes to walk the tree, and
	// the test fails for the one reason it is not looking for.
	select {
	case <-watching:
	case <-time.After(10 * time.Second):
		t.Fatalf("timeout waiting for watcher setup; procman said:\n%s", seen())
	}

	// Trigger a change by modifying the existing file
	is.NoErr(os.WriteFile(filepath.Join(dir, "init.rb"), []byte("puts :x\n"), 0644))

	select {
	case <-restarted:
	case <-time.After(10 * time.Second):
		t.Fatalf("timeout waiting for restart; procman said:\n%s", seen())
	}
}

func TestRestartSingleWatchedProcess(t *testing.T) {
	is := is.New(t)

	out := &output{}
	proc := &process{
		name:          "web",
		cmdStr:        "sleep 30",
		color:         2,
		output:        out,
		watchPatterns: []string{"*.rb"},
	}
	mgr := &manager{output: out, procs: []*process{proc}}
	out.init(mgr.procs)
	mgr.setupSignalHandling()
	go mgr.waitForExit()

	is.NoErr(mgr.runProcess(proc))
	proc.mu.Lock()
	firstPID := proc.cmd.Process.Pid
	proc.mu.Unlock()

	mgr.restart(proc)

	// allDone stays open because the replacement process is running.
	select {
	case <-mgr.allDone:
		t.Fatal("allDone closed during single-process restart")
	default:
	}

	proc.mu.Lock()
	is.NotNil(proc.cmd)
	secondPID := proc.cmd.Process.Pid
	proc.mu.Unlock()
	is.True(secondPID != firstPID)

	mgr.triggerDone()
	mgr.wait()
}

func TestRestartAbortsOnShutdown(t *testing.T) {
	is := is.New(t)

	out := &output{}
	proc := &process{
		name:          "web",
		cmdStr:        "sleep 30",
		color:         2,
		output:        out,
		watchPatterns: []string{"*.rb"},
	}
	mgr := &manager{output: out, procs: []*process{proc}}
	out.init(mgr.procs)
	mgr.setupSignalHandling()
	go mgr.waitForExit()

	is.NoErr(mgr.runProcess(proc))

	var wg sync.WaitGroup
	wg.Go(func() {
		mgr.restart(proc)
	})
	mgr.triggerDone()

	wg.Wait()
	mgr.wait()

	proc.mu.Lock()
	cmd := proc.cmd
	proc.mu.Unlock()
	is.True(cmd == nil)
}

func TestSignalSkipsReapedProcess(t *testing.T) {
	is := is.New(t)

	out := &output{}
	proc := &process{
		name:          "web",
		cmdStr:        "true",
		color:         2,
		output:        out,
		watchPatterns: []string{"*.rb"},
	}
	mgr := &manager{output: out, procs: []*process{proc}}
	out.init(mgr.procs)
	mgr.setupSignalHandling()

	is.NoErr(mgr.runProcess(proc))
	proc.mu.Lock()
	cmdDone := proc.cmdDone
	proc.mu.Unlock()
	<-cmdDone

	proc.mu.Lock()
	is.True(proc.cmd == nil)
	proc.mu.Unlock()

	// Signaling a reaped process produces no error output.
	originalStdout := os.Stdout
	r, w, err := os.Pipe()
	is.NoErr(err)
	os.Stdout = w

	proc.interrupt()
	proc.kill()

	w.Close()
	os.Stdout = originalStdout

	var buf bytes.Buffer
	_, err = buf.ReadFrom(r)
	is.NoErr(err)
	is.Eq(buf.String(), "")

	mgr.wait()
}

// stubbornMember is a command whose shell exits on SIGINT while its
// child ignores SIGINT and SIGHUP. It writes the child PID to member.
const stubbornMember = "trap '' INT HUP; sleep 30 & trap - INT; " +
	"echo $! > member.tmp; mv member.tmp member; wait"

// memberPID waits for the command to write the member file.
func memberPID(t *testing.T) int {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if b, err := os.ReadFile("member"); err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove("member"); err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout waiting for member PID")
	return 0
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("process %d is still alive", pid)
}

func TestGroupMemberKilledOnRestartAndShutdown(t *testing.T) {
	is := is.New(t)
	t.Chdir(t.TempDir())

	out := &output{}
	proc := &process{name: "web", cmdStr: stubbornMember, output: out, watchPatterns: []string{"*.rb"}}
	mgr := &manager{output: out, procs: []*process{proc}}
	out.init(mgr.procs)
	mgr.setupSignalHandling()
	go mgr.waitForExit()

	is.NoErr(mgr.runProcess(proc))
	first := memberPID(t)

	mgr.restart(proc)
	waitGone(t, first)
	second := memberPID(t)

	mgr.triggerDone()
	mgr.wait()
	waitGone(t, second)
}

func TestGroupMemberKilledWhenLeaderExits(t *testing.T) {
	is := is.New(t)
	t.Chdir(t.TempDir())

	out := &output{}
	proc := &process{
		name:          "web",
		cmdStr:        "trap '' INT HUP; sleep 30 & echo $! > member.tmp; mv member.tmp member",
		output:        out,
		watchPatterns: []string{"*.rb"},
	}
	mgr := &manager{output: out, procs: []*process{proc}}
	out.init(mgr.procs)
	mgr.setupSignalHandling()

	is.NoErr(mgr.runProcess(proc))
	pid := memberPID(t)
	mgr.wait()
	waitGone(t, pid)
}

func TestRunProcessReturnsStartError(t *testing.T) {
	is := is.New(t)

	out := &output{}
	proc := &process{
		name:   "bad",
		cmdStr: "echo \x00",
		color:  2,
		output: out,
	}
	mgr := &manager{output: out, procs: []*process{proc}}
	out.init(mgr.procs)
	mgr.setupSignalHandling()

	err := mgr.runProcess(proc)
	is.HasErr(err)
	proc.mu.Lock()
	is.True(proc.cmd == nil)
	proc.mu.Unlock()
}

func TestWatchDirsSkipsSymlinks(t *testing.T) {
	is := is.New(t)

	outside := t.TempDir()
	is.NoErr(os.WriteFile(filepath.Join(outside, "out.go"), nil, 0644))

	root := t.TempDir()
	t.Chdir(root)
	is.NoErr(os.MkdirAll("sub", 0755))
	is.NoErr(os.WriteFile(filepath.Join("sub", "a.go"), nil, 0644))
	// Symlink cycles and links outside the project must not be followed.
	is.NoErr(os.Symlink("..", filepath.Join("sub", "loop1")))
	is.NoErr(os.Symlink("..", filepath.Join("sub", "loop2")))
	is.NoErr(os.Symlink(outside, "ext"))

	procs := []*process{
		{name: "web", watchPatterns: []string{"**/*.go", "ext/*.go"}},
	}
	got := watchDirs(procs, &ignoreRules{})

	want := map[string]bool{".": true, "sub": true}
	is.Eq(got, want)
}

func TestIgnoreRulesLiteralBraces(t *testing.T) {
	is := is.New(t)

	path := filepath.Join(t.TempDir(), ".gitignore")
	manyBraces := strings.Repeat("{a,b}", 30)
	is.NoErr(os.WriteFile(path, []byte(manyBraces+"\n{x,y}\n"), 0644))

	ig, err := loadIgnoreRules(path)
	is.NoErr(err)

	is.Eq(ig.skip("x"), false)
	is.Eq(ig.skip("{x,y}"), true)
	is.Eq(ig.skip(strings.Repeat("a", 30)), false)
	is.Eq(ig.skip(manyBraces), true)
}

func TestLoadIgnoreRulesRejectsNonRegular(t *testing.T) {
	is := is.New(t)

	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	is.NoErr(syscall.Mkfifo(fifo, 0600))

	ig, err := loadIgnoreRules(fifo)
	is.HasErr(err)
	is.Eq(ig.skip(".git"), true)

	devLink := filepath.Join(dir, "devlink")
	is.NoErr(os.Symlink("/dev/zero", devLink))

	ig, err = loadIgnoreRules(devLink)
	is.HasErr(err)
	is.Eq(ig.skip("node_modules"), true)
}

func TestPipeOutputLongLine(t *testing.T) {
	is := is.New(t)

	out := &output{}
	proc := &process{name: "web", color: 2, output: out}
	out.init([]*process{proc})

	pr, pw, err := os.Pipe()
	is.NoErr(err)
	defer pr.Close()

	outR, outW, err := os.Pipe()
	is.NoErr(err)
	defer outR.Close()

	originalStdout := os.Stdout
	os.Stdout = outW
	defer func() { os.Stdout = originalStdout }()

	out.pipeOutput(proc, pr)

	const longLen = 200 << 10
	writeDone := make(chan error, 1)
	go func() {
		payload := make([]byte, 0, longLen+len("\nafter long line\n"))
		payload = append(payload, bytes.Repeat([]byte("a"), longLen)...)
		payload = append(payload, "\nafter long line\n"...)
		_, werr := pw.Write(payload)
		if cerr := pw.Close(); werr == nil {
			werr = cerr
		}
		writeDone <- werr
	}()

	seenAfter := make(chan struct{})
	var gotA int
	var gotErr error
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		reader := bufio.NewReaderSize(outR, maxLineBytes*2)
		for {
			line, err := reader.ReadString('\n')
			if len(line) > 0 {
				if _, body, ok := strings.Cut(line, "| "); ok {
					body = strings.TrimSuffix(body, "\n")
					if body == "after long line" {
						close(seenAfter)
						return
					}
					gotA += strings.Count(body, "a")
				}
			}
			if err != nil {
				gotErr = err
				return
			}
		}
	}()

	select {
	case err := <-writeDone:
		is.NoErr(err)
	case <-time.After(5 * time.Second):
		t.Fatal("writer blocked on long line")
	}

	select {
	case <-seenAfter:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for line after long line")
	}

	// Lock out.mutex to synchronize with the last writeLine call before
	// restoring os.Stdout and inspecting out.buf.
	out.mutex.Lock()
	bufCap := cap(out.buf)
	out.mutex.Unlock()

	is.NoErr(outW.Close())
	<-readDone
	is.NoErr(gotErr)
	is.Eq(gotA, longLen)
	is.True(bufCap <= maxLineBytes*2)
}
