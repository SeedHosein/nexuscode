package pathmatch

import "testing"

func TestMatchBasics(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"*.go", "main.go", true},
		{"*.go", "src/main.go", false}, // '*' stays within one segment
		{"src/*.go", "src/main.go", true},
		{"src/**/*.go", "src/main.go", true},
		{"src/**/*.go", "src/a/b/main.go", true},
		{"src/**/*.go", "other/main.go", false},
		{"**/main.go", "a/b/main.go", true},
		{"**/main.go", "main.go", true},
		{"**", "a/b/c", true},
		{"docs/{api,internal}/**", "docs/api/x.md", true},
		{"docs/{api,internal}/**", "docs/other/x.md", false},
		{"test[0-9].txt", "test1.txt", true},
		{"test[0-9].txt", "testa.txt", false},
		{"test[!0-9].txt", "testa.txt", true},
		{"?.go", "a.go", true},
		{"?.go", "ab.go", false},
		{"a/b", "a/b", true},
		{"a/b", "a/b/c", false},
	}
	for _, tc := range cases {
		if got := Match(tc.pattern, tc.name); got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.pattern, tc.name, got, tc.want)
		}
	}
}

func TestMatchAny(t *testing.T) {
	pats := []string{".env", ".env.*", "*.pem", "src/**"}
	if !MatchAny(pats, ".env.local") {
		t.Error(".env.local should match .env.*")
	}
	if !MatchAny(pats, "src/x/y.go") {
		t.Error("src/x/y.go should match src/**")
	}
	if MatchAny(pats, "README.md") {
		t.Error("README.md should not match")
	}
}
