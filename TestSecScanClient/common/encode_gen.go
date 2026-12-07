package common

import (
	"fmt"
	"os"

	"golang.org/x/text/encoding/charmap"
)

type tableDef struct {
	Name string
	Enc  *charmap.Charmap
}

// 编码表生成初始化函数
func testMain() {
	tables := []tableDef{
		{"windows1250Table", charmap.Windows1250},
		{"windows1251Table", charmap.Windows1251},
		{"windows1252Table", charmap.Windows1252},
		{"windows1253Table", charmap.Windows1253},
		{"windows1254Table", charmap.Windows1254},
		{"windows1255Table", charmap.Windows1255},
		{"windows1256Table", charmap.Windows1256},
		{"windows1257Table", charmap.Windows1257},
		{"windows1258Table", charmap.Windows1258},

		{"iso88591Table", charmap.ISO8859_1},
		{"iso88592Table", charmap.ISO8859_2},
		{"iso88593Table", charmap.ISO8859_3},
		{"iso88594Table", charmap.ISO8859_4},
		{"iso88595Table", charmap.ISO8859_5},
		{"iso88596Table", charmap.ISO8859_6},
		{"iso88597Table", charmap.ISO8859_7},
		{"iso88598Table", charmap.ISO8859_8},
		{"iso88599Table", charmap.ISO8859_9},
		{"iso885910Table", charmap.ISO8859_10},
		{"iso885913Table", charmap.ISO8859_13},
		{"iso885914Table", charmap.ISO8859_14},
		{"iso885915Table", charmap.ISO8859_15},

		{"koi8rTable", charmap.KOI8R},
		{"koi8uTable", charmap.KOI8U},
		{"ibm866Table", charmap.CodePage866},
	}

	f, _ := os.Create("charset_tables.go")
	defer f.Close()

	fmt.Fprintln(f, "package tool")

	for _, t := range tables {
		fmt.Fprintf(f, "var %s = []rune{\n", t.Name)

		for i := 0x80; i <= 0xFF; i++ { // 从 0x00 开始，保证 256 个元素
			decoder := t.Enc.NewDecoder() // 放在循环外
			b := []byte{byte(i)}
			out, err := decoder.Bytes(b)

			if err != nil || len(out) == 0 {
				fmt.Fprintln(f, "0x0000, // Error/Unmapped")
				continue
			}

			r := []rune(string(out))[0]
			// 0xFFFD 是 Go 在解码失败时的默认替换符
			if r == '\uFFFD' && i != 0xFD { // 排除原本就是 0xFD 的情况（如果该编码有的话）
				fmt.Fprintf(f, "0xFFFD, // Undefined at 0x%02X\n", i)
			} else {
				fmt.Fprintf(f, "0x%04X,\n", r)
			}
		}
		fmt.Fprintln(f, "}")
	}
}
