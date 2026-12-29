package main

import "testing"

func TestMergeEnv(t *testing.T) {
	base := []string{"A=1", "B=2", "PATH=a;b"}
	got := mergeEnv(base, []string{"b=9", "ELECTRON_RUN_AS_NODE=", "D=4", "path=c"})
	want := []string{"A=1", "b=9", "path=c", "D=4"} // 保留 extra 里的写法，位置沿用 base 中首次出现的顺序
	if len(got) != len(want) {
		t.Fatalf("got %q want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	// base 里本来没有的变量：KEY= 不应新增
	if out := mergeEnv(nil, []string{"X="}); len(out) != 0 {
		t.Fatalf("empty value should delete/no-op, got %q", out)
	}
}
