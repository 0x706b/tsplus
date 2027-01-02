package neoscripttest

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
)

func TestMain(m *testing.M) {
	if os.Getenv("NEOSCRIPT_SKIP_INTEGRATION") == "1" {
		if os.Getenv("NEOSCRIPT_REQUIRE_INTEGRATION") == "1" {
			fmt.Fprintln(os.Stderr, "NEOSCRIPT_SKIP_INTEGRATION conflicts with NEOSCRIPT_REQUIRE_INTEGRATION")
			os.Exit(1)
		}
		fmt.Println("SKIP neoscript integration: explicit NEOSCRIPT_SKIP_INTEGRATION=1")
		os.Exit(0)
	}
	if !bundled.Embedded {
		fmt.Fprintln(os.Stderr, "neoscript integration requires embedded libraries; use NEOSCRIPT_SKIP_INTEGRATION=1 only in noembed lanes")
		os.Exit(1)
	}
	if _, err := exec.LookPath("node"); err != nil {
		fmt.Fprintln(os.Stderr, "neoscript integration requires Node.js; use NEOSCRIPT_SKIP_INTEGRATION=1 only in standalone Go lanes")
		os.Exit(1)
	}
	os.Exit(m.Run())
}
