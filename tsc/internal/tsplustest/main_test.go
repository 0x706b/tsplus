package tsplustest

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
)

func TestMain(m *testing.M) {
	if os.Getenv("TSPLUS_SKIP_INTEGRATION") == "1" {
		if os.Getenv("TSPLUS_REQUIRE_INTEGRATION") == "1" {
			fmt.Fprintln(os.Stderr, "TSPLUS_SKIP_INTEGRATION conflicts with TSPLUS_REQUIRE_INTEGRATION")
			os.Exit(1)
		}
		fmt.Println("SKIP ts-plus integration: explicit TSPLUS_SKIP_INTEGRATION=1")
		os.Exit(0)
	}
	if !bundled.Embedded {
		fmt.Fprintln(os.Stderr, "ts-plus integration requires embedded libraries; use TSPLUS_SKIP_INTEGRATION=1 only in noembed lanes")
		os.Exit(1)
	}
	if _, err := exec.LookPath("node"); err != nil {
		fmt.Fprintln(os.Stderr, "ts-plus integration requires Node.js; use TSPLUS_SKIP_INTEGRATION=1 only in standalone Go lanes")
		os.Exit(1)
	}
	os.Exit(m.Run())
}
