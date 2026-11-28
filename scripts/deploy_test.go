package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run the real shell scripts against a fake engine. Tests never call a daemon,
// open a network port, or use the developer's .env/database.
const fakeEngine = `#!/bin/sh
set -eu
printf '%s %s\n' "${0##*/}" "$*" >> "$CALL_LOG"
case "${1:-}" in info) if [ "${0##*/}" = docker ] && [ "${FAKE_DOCKER_DOWN:-}" = 1 ]; then exit 1; fi; exit 0 ;; esac
[ "$1" = compose ] || exit 2
shift
while [ "${1:-}" = -f ]; do shift 2; done
case "$*" in
 version) exit 0 ;;
 config*) [ "${FAKE_FAIL:-}" != config ] ;;
 build*) [ "${FAKE_FAIL:-}" != build ] ;;
 *pg_isready*) [ "${FAKE_FAIL:-}" != database ] ;;
 *pg_tables*) if [ "${FAKE_DB_EMPTY:-}" = 1 ]; then printf 'f\n'; else printf 't\n'; fi ;;
 *pg_dump*) printf 'fake database dump\n'; [ "${FAKE_FAIL:-}" != backup ] ;;
 *'run --rm --no-deps migrate'*) [ "${FAKE_FAIL:-}" != migrate ] ;;
 *'run --rm --no-deps bootstrap'*) [ "${FAKE_FAIL:-}" != bootstrap ] ;;
 *'caddy validate'*) [ "${FAKE_FAIL:-}" != caddy ] ;;
 *https:*) [ "${FAKE_FAIL:-}" != https ] ;;
 *healthz*) [ "${FAKE_FAIL:-}" != app ] ;;
 *) exit 0 ;;
esac
`

type fixture struct {
	root, script, calls, bin string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "project with spaces")
	for _, dir := range []string{"scripts", "fake-bin"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"deploy.sh", "common.sh", "backup.sh"} {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(root, "scripts", name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	content, err := os.ReadFile("../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".env", ".env.example"} {
		if err = os.WriteFile(filepath.Join(root, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	f := fixture{root, filepath.Join(root, "scripts", "deploy.sh"), filepath.Join(root, "calls"), filepath.Join(root, "fake-bin")}
	for _, name := range []string{"docker", "podman"} {
		if err = os.WriteFile(filepath.Join(f.bin, name), []byte(fakeEngine), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Readiness failures are deterministic and do not delay the test suite.
	if err = os.WriteFile(filepath.Join(f.bin, "sleep"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) run(t *testing.T, args []string, env ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{f.script}, args...)...)
	cmd.Dir = t.TempDir() // Scripts must work regardless of the caller's directory.
	cmd.Env = append(os.Environ(), "PATH="+f.bin+string(os.PathListSeparator)+os.Getenv("PATH"), "CALL_LOG="+f.calls, "CONTAINER_ENGINE=docker", "DEPLOY_TIMEOUT=2", "FAKE_FAIL=", "FAKE_DB_EMPTY=", "FAKE_DOCKER_DOWN=")
	cmd.Env = append(cmd.Env, env...)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func (f fixture) log(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(f.calls)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestDeployOrderAndBackup(t *testing.T) {
	f := newFixture(t)
	if out, err := f.run(t, []string{"local"}); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	log := f.log(t)
	previous := -1
	for _, marker := range []string{"build app", "up -d db", "stop app", "pg_dump", "run --rm --no-deps migrate", "run --rm --no-deps bootstrap", "up -d --no-deps --force-recreate app", "healthz"} {
		i := strings.Index(log, marker)
		if i <= previous {
			t.Fatalf("step %q out of order: %s", marker, log)
		}
		previous = i
	}
	files, _ := filepath.Glob(filepath.Join(f.root, "backups", "*.dump"))
	if len(files) != 1 {
		t.Fatalf("expected one backup: %v", files)
	}
	info, err := os.Stat(files[0])
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("backup permissions: %v %v", info, err)
	}
	if _, err = os.Stat(filepath.Join(f.root, ".local", "deploy.lock")); !os.IsNotExist(err) {
		t.Fatal("deployment lock not cleaned up")
	}
}

func TestDeployStopsOnFailure(t *testing.T) {
	for _, failure := range []struct{ stage, forbidden string }{
		{"config", "build app"}, {"build", "stop app"},
		{"caddy", "stop app"}, {"database", "stop app"},
		{"backup", "run --rm --no-deps migrate"},
		{"migrate", "run --rm --no-deps bootstrap"},
		{"bootstrap", "up -d --no-deps --force-recreate app"},
		{"app", "up -d --no-deps --force-recreate caddy"},
		{"https", "Deployment selesai."},
	} {
		t.Run(failure.stage, func(t *testing.T) {
			f := newFixture(t)
			out, err := f.run(t, []string{"production"}, "FAKE_FAIL="+failure.stage)
			if err == nil || strings.Contains(out+f.log(t), failure.forbidden) || strings.Contains(out, "Deployment selesai.") {
				t.Fatalf("unsafe continuation after %s: %v %s %s", failure.stage, err, out, f.log(t))
			}
			partials, _ := filepath.Glob(filepath.Join(f.root, "backups", "*.partial"))
			if len(partials) != 0 {
				t.Fatalf("partial backup retained: %v", partials)
			}
			if _, err = os.Stat(filepath.Join(f.root, ".local", "deploy.lock")); !os.IsNotExist(err) {
				t.Fatal("failed deployment retained its lock")
			}
		})
	}
}

func TestFreshProductionWithPodman(t *testing.T) {
	f := newFixture(t)
	if out, err := f.run(t, []string{"production"}, "CONTAINER_ENGINE=podman", "FAKE_DB_EMPTY=1"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	log := f.log(t)
	for _, marker := range []string{"podman compose -f compose.yaml -f compose.production.yaml", "caddy validate", "up -d --no-deps --force-recreate caddy", "https://"} {
		if !strings.Contains(log, marker) {
			t.Fatalf("missing %q: %s", marker, log)
		}
	}
	if strings.Contains(log, "docker ") || strings.Contains(log, "pg_dump") || strings.Contains(log, "down") {
		t.Fatalf("unexpected engine, backup, or volume operation: %s", log)
	}
}

func TestInitPreservesExistingEnvironment(t *testing.T) {
	f := newFixture(t)
	before, _ := os.ReadFile(filepath.Join(f.root, ".env"))
	if _, err := f.run(t, []string{"init"}); err == nil {
		t.Fatal("init overwrote an existing .env")
	}
	after, _ := os.ReadFile(filepath.Join(f.root, ".env"))
	if string(before) != string(after) || f.log(t) != "" {
		t.Fatal("existing environment changed or engine invoked")
	}
}

func TestAutoEngineFallbackAndBackupShortcut(t *testing.T) {
	f := newFixture(t)
	f.script = filepath.Join(f.root, "scripts", "backup.sh")
	if out, err := f.run(t, []string{"production"}, "CONTAINER_ENGINE=auto", "FAKE_DOCKER_DOWN=1"); err != nil {
		t.Fatalf("backup failed: %v %s", err, out)
	}
	log := f.log(t)
	if !strings.Contains(log, "podman compose -f compose.yaml -f compose.production.yaml exec -T db") || strings.Contains(log, "docker compose") || !strings.Contains(log, "pg_dump") {
		t.Fatalf("auto engine fallback failed: %s", log)
	}
}

func TestHelpAndInitWithoutEngine(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.root, ".env")); err != nil {
		t.Fatal(err)
	}
	if out, err := f.run(t, []string{"--help"}); err != nil || !strings.Contains(out, "Pemakaian") {
		t.Fatalf("help failed: %v %s", err, out)
	}
	// Deterministic random source verifies substitution and secret handling.
	if err := os.WriteFile(filepath.Join(f.bin, "openssl"), []byte("#!/bin/sh\ncase \"$3\" in 24) printf '0123456789abcdef0123456789abcdef0123456789abcdef\\n';; 16) printf 'fedcba9876543210fedcba9876543210\\n';; *) exit 1;; esac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	out, err := f.run(t, []string{"init"})
	if err != nil {
		t.Fatalf("init failed: %v %s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(f.root, ".env"))
	for _, secret := range []string{"0123456789abcdef0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"} {
		if !strings.Contains(string(b), secret) || strings.Contains(out, secret) {
			t.Fatal("secret missing from environment or exposed in output")
		}
	}
	info, err := os.Stat(filepath.Join(f.root, ".env"))
	if err != nil || info.Mode().Perm() != 0600 || f.log(t) != "" {
		t.Fatalf("init permissions/engine: %v %v", info, err)
	}
}

func TestExistingLockPreventsDeployment(t *testing.T) {
	f := newFixture(t)
	lock := filepath.Join(f.root, ".local", "deploy.lock")
	if err := os.MkdirAll(lock, 0700); err != nil {
		t.Fatal(err)
	}
	if out, err := f.run(t, []string{"local"}); err == nil || strings.Contains(f.log(t), "build app") {
		t.Fatalf("deployment ignored existing lock: %v %s", err, out)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatal("deployment removed another operation's lock")
	}
}
