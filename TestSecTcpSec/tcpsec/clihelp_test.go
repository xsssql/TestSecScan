package tcpsec

import "testing"

func TestIsHelpArg(t *testing.T) {
	for _, args := range [][]string{
		{"help"}, {"-h"}, {"-help"}, {"--help"}, {"/?"}, {"-controller", "x", "help"},
	} {
		if !IsHelpArg(args) {
			t.Fatalf("IsHelpArg(%v) = false, want true", args)
		}
	}
	for _, args := range [][]string{nil, {}, {"-controller", "1.2.3.4:8812"}, {"-token", "tss1_x"}} {
		if IsHelpArg(args) {
			t.Fatalf("IsHelpArg(%v) = true, want false", args)
		}
	}
}

func TestParseNodeCLI(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want NodeCLIOptions
	}{
		{"space form", []string{"-controller", "10.0.0.5:8812", "-token", "tss1_abc"}, NodeCLIOptions{"10.0.0.5:8812", "tss1_abc"}},
		{"equals form", []string{"--controller=10.0.0.5:8812", "--token=tss1_abc"}, NodeCLIOptions{"10.0.0.5:8812", "tss1_abc"}},
		{"only token", []string{"-token", " tss1_abc "}, NodeCLIOptions{"", "tss1_abc"}},
		{"legacy positional", []string{"10.0.0.5:8812"}, NodeCLIOptions{"10.0.0.5:8812", ""}},
		{"unknown args ignored", []string{"-tss-selfswap-x", "y", "-controller", "1.2.3.4:8812"}, NodeCLIOptions{"1.2.3.4:8812", ""}},
		{"missing value does not panic", []string{"-controller"}, NodeCLIOptions{"", ""}},
		{"last wins", []string{"-controller", "a:1", "-controller=b:2"}, NodeCLIOptions{"b:2", ""}},
	}
	for _, c := range cases {
		if got := ParseNodeCLI(c.args); got != c.want {
			t.Fatalf("%s: ParseNodeCLI(%v) = %+v, want %+v", c.name, c.args, got, c.want)
		}
	}
}
