package bridge

import "testing"

func TestValidToken(t *testing.T) {
	for _, id := range []string{NewToken(), "nt_abcdefghij234567"} {
		if !ValidToken(id) {
			t.Errorf("rejected %q", id)
		}
	}
	for _, id := range []string{
		"", "nt_", "abcdefghij234567", "nt_abcdefghij23456", "nt_abcdefghij2345677",
		"nt_Abcdefghij234567", "nt_abcdefghij234568", "nt_abcdefghij234567\n",
	} {
		if ValidToken(id) {
			t.Errorf("accepted %q", id)
		}
	}
}
