package hostsfile

import (
	"strings"
	"testing"
)

func TestApplyReplacesSiteManBlock(t *testing.T) {
	in := "127.0.0.1 localhost\n\n" + oldBegin + "\n127.0.0.1 a.test\n" + oldEnd + "\n"
	got := Apply(in, []string{"b.test"})
	if strings.Contains(got, "SiteMan") || strings.Contains(got, "a.test") || !strings.Contains(got, begin+"\n127.0.0.1 b.test\n"+end) {
		t.Fatalf("got:\n%s", got)
	}
}
