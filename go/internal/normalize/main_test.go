package normalize

import (
	"os"
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
)

func TestMain(m *testing.M) {
	golden.UseUTC()
	os.Exit(m.Run())
}
