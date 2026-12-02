package setup

import "testing"

func TestWithSystemd(t *testing.T) {
	cases := map[string]string{
		"":                                       "[boot]\nsystemd=true\n",
		"[network]\ngenerateHosts=false\n":       "[network]\ngenerateHosts=false\n\n[boot]\nsystemd=true\n",
		"[boot]\ncommand=x\n":                    "[boot]\nsystemd=true\ncommand=x\n",
		"[boot]\nsystemd = false\n[user]\na=b\n": "[boot]\nsystemd=true\n[user]\na=b\n",
		"[user]\nsystemd=false\n":                "[user]\nsystemd=false\n\n[boot]\nsystemd=true\n",
	}
	for in, want := range cases {
		if got := withSystemd(in); got != want {
			t.Errorf("withSystemd(%q) = %q, want %q", in, got, want)
		}
	}
}
