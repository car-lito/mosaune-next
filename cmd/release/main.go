// Command release runs the publication checks of the CI (#2). It is not part
// of the image.
//
//	release require-absent  <repository> <tag>   exit 0 only if the registry clearly says absent
//	release require-present <repository> <tag>   exit 0 only if the registry clearly says present
//	release previous <version>                   reads git tags on stdin, prints the previous version ("" if first)
//	release check-page <url> <version> <created-with> [<previous>]
//
// Registry access: REGISTRY_BASE (default https://ghcr.io), REGISTRY_USER and
// REGISTRY_PASSWORD (optional). Any unclear registry answer exits 1.
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"mosaune/internal/release"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		return 1
	}
	if len(args) == 0 {
		return fail("usage : release require-absent|require-present|previous|check-page …")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 20 * time.Second}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "require-absent", "require-present":
		if len(rest) != 2 {
			return fail("usage : release %s <repository> <tag>", cmd)
		}
		reg := release.Registry{Base: env("REGISTRY_BASE", "https://ghcr.io"), User: os.Getenv("REGISTRY_USER"), Password: os.Getenv("REGISTRY_PASSWORD"), Client: client}
		state, err := reg.State(ctx, rest[0], rest[1])
		if err != nil {
			return fail("%s:%s : état indéterminé (%v) ; publication arrêtée.", rest[0], rest[1], err)
		}
		want := release.TagAbsent
		if cmd == "require-present" {
			want = release.TagPresent
		}
		fmt.Fprintf(stdout, "%s:%s : %s\n", rest[0], rest[1], state)
		if state != want {
			return fail("%s:%s : %s, attendu %s ; publication arrêtée.", rest[0], rest[1], state, want)
		}
		return 0
	case "previous":
		if len(rest) != 1 {
			return fail("usage : release previous <version> < tags")
		}
		var tags []string
		scan := bufio.NewScanner(stdin)
		for scan.Scan() {
			tags = append(tags, scan.Text())
		}
		if err := scan.Err(); err != nil {
			return fail("%v", err)
		}
		previous, err := release.Previous(rest[0], tags)
		if err != nil {
			return fail("%v", err)
		}
		fmt.Fprintln(stdout, previous)
		return 0
	case "check-page":
		if len(rest) != 3 && len(rest) != 4 {
			return fail("usage : release check-page <url> <version> <created-with> [<previous>]")
		}
		previous := ""
		if len(rest) == 4 {
			previous = rest[3]
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rest[0], nil)
		if err != nil {
			return fail("%v", err)
		}
		resp, err := client.Do(req)
		if err != nil {
			return fail("page injoignable : %v", err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil || resp.StatusCode != http.StatusOK {
			return fail("page : réponse %d", resp.StatusCode)
		}
		state, err := release.ReadPage(string(body))
		if err == nil {
			err = state.Expect(rest[1], rest[2], previous)
		}
		if err != nil {
			return fail("%v", err)
		}
		fmt.Fprintf(stdout, "page : version %s, créée avec %s, démarrage précédent %q\n", state.Version, state.CreatedWith, state.Previous)
		return 0
	default:
		return fail("commande inconnue %q", cmd)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
