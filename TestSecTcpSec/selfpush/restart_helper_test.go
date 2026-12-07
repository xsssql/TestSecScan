package selfpush

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLaunchRestartHelperCarriesParentAndTarget(t *testing.T) {
	old := DefaultSpawn
	t.Cleanup(func() { DefaultSpawn = old })

	var gotExe string
	var gotArgs []string
	var gotLog string
	DefaultSpawn = func(exe string, args []string, logPath string) error {
		gotExe, gotArgs, gotLog = exe, args, logPath
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	logPath := DefaultLogPath(exe)
	if err := LaunchRestartHelper(exe, []string{"serve", "--debug"}, logPath); err != nil {
		t.Fatalf("LaunchRestartHelper 失败：%v", err)
	}
	if gotExe == "" || !strings.Contains(strings.ToLower(gotExe), "restart-helper") {
		t.Fatalf("helper 应复制到临时目录并以 restart-helper 命名，实际 %q", gotExe)
	}
	if len(gotArgs) != 2 || gotArgs[0] != RestartHelperFlag {
		t.Fatalf("helper 参数不正确：%v", gotArgs)
	}
	if gotLog != logPath {
		t.Fatalf("日志路径应透传：want %q got %q", logPath, gotLog)
	}
	raw, err := base64.StdEncoding.DecodeString(gotArgs[1])
	if err != nil {
		t.Fatalf("payload 不是合法 base64：%v", err)
	}
	var p restartHelperPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.ParentPID != os.Getpid() {
		t.Fatalf("ParentPID 应为当前进程：want %d got %d", os.Getpid(), p.ParentPID)
	}
	if p.Exe != exe {
		t.Fatalf("目标 exe 不正确：want %q got %q", exe, p.Exe)
	}
	if len(p.Args) != 2 || p.Args[0] != "serve" || p.Args[1] != "--debug" {
		t.Fatalf("原始参数未透传：%v", p.Args)
	}
}

func TestRunRestartHelperAppliesPendingAndSpawns(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "TestSecController")
	if err := os.WriteFile(exe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	newBody := []byte("new-binary")
	paths := PathsFor(exe)
	if err := os.WriteFile(paths.New, newBody, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256HexForTest(newBody)
	if err := writeMeta(exe, &Meta{
		Component: ComponentController, Version: "1.4.6", SHA256: sum, Size: int64(len(newBody)),
		PushedAt: time.Now().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	old := DefaultSpawn
	t.Cleanup(func() { DefaultSpawn = old })
	var spawned string
	DefaultSpawn = func(p string, args []string, logPath string) error {
		spawned = p
		return nil
	}

	payload, _ := json.Marshal(restartHelperPayload{
		ParentPID: 0, Exe: exe, Args: []string{"serve"}, LogPath: filepath.Join(dir, "restart.log"),
	})
	if !RunRestartHelper([]string{RestartHelperFlag, base64.StdEncoding.EncodeToString(payload)}) {
		t.Fatal("helper 模式应返回 true")
	}
	if spawned != exe {
		t.Fatalf("应拉起目标 exe，实际 %q", spawned)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(newBody) {
		t.Fatalf("待应用包未替换：%q", string(got))
	}
}

func sha256HexForTest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
