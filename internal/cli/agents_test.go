package cli

import "testing"

// The watcher command an agent runs names the binary as one word for a POSIX
// shell (bash, which omp runs on every platform): a backslash or space is
// quoted, never left for the shell to strip or split.
func TestShellWordKeepsTheBinaryPathOneWord(t *testing.T) {
	for _, c := range []struct{ path, goos, want string }{
		{"/Users/joel/.local/state/niptuck/bin/2.1.0/niptuck", "darwin", "/Users/joel/.local/state/niptuck/bin/2.1.0/niptuck"},
		{"/Users/joel/Application Support/niptuck", "darwin", "'/Users/joel/Application Support/niptuck'"},
		{`/home/jo\e/niptuck`, "linux", `'/home/jo\e/niptuck'`},
		{"/home/o'brien dev/niptuck", "linux", `'/home/o'\''brien dev/niptuck'`},
		{`C:\Users\joel\.local\state\niptuck\bin\2.1.0\niptuck.exe`, "windows", "C:/Users/joel/.local/state/niptuck/bin/2.1.0/niptuck.exe"},
		{`C:\Users\Joel Moss\niptuck.exe`, "windows", "'C:/Users/Joel Moss/niptuck.exe'"},
	} {
		if got := shellWord(c.path, c.goos); got != c.want {
			t.Errorf("shellWord(%q, %s) = %s, want %s", c.path, c.goos, got, c.want)
		}
	}
}
