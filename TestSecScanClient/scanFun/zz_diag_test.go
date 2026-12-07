package scanFun

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestDiagRunHostGoPocs(t *testing.T) {
	orig := conf.GConf.POC.GoPoc
	defer func() { conf.GConf.POC.GoPoc = orig }()
	conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{
		"vuln-x": {VulnIde: "vuln-x", ScanCategory: "host", Enabled: true,
			Tags: []string{"comp-smb"}, GoSource: "package main\n\nimport \"scan\"\n\nfunc main() { scan.Log(\"diag-fired\") }\n"},
	}
	matched := hostGoPocsForService("smb")
	t.Logf("matched=%d", len(matched))
	task := conf.NewWebScanTaskConfig{TaskIde: "t-diag", SourceUUID: "n1", TaskName: "diag"}
	runHostGoPocs(task, "127.0.0.1", 1, "smb")
}
