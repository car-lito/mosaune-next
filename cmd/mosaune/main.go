// Command mosaune starts the Mosaune kernel.
//
// Configuration comes from flags or environment variables:
//
//	-addr     MOSAUNE_ADDR      listening address (default 127.0.0.1:47841)
//	-data     MOSAUNE_DATA_DIR  data folder (default ./data)
//	-media    MOSAUNE_MEDIA_DIR media folder, read-only (default none)
//	-tz       TZ                time zone, "Europe/Paris" (default: the system's, UTC in the image)
//
// The extensions built into this image are listed in extensions.go; the
// kernel installs only those chosen on its page.
//
// -version prints the build and exits. -healthcheck asks the running server
// for /healthz on the configured port and exits 0 or 1; the image uses it,
// since it contains no shell or HTTP client.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mosaune/internal/core"
	"mosaune/internal/extension"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("mosaune", flag.ContinueOnError)
	addr := flags.String("addr", env("MOSAUNE_ADDR", "127.0.0.1:47841"), "listening address")
	data := flags.String("data", env("MOSAUNE_DATA_DIR", "data"), "data folder")
	mediaDir := flags.String("media", env("MOSAUNE_MEDIA_DIR", ""), "media folder, read-only")
	tz := flags.String("tz", env("TZ", ""), "time zone, by its IANA name")
	showVersion := flags.Bool("version", false, "print the version and exit")
	health := flags.Bool("healthcheck", false, "check the running server and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	build := core.Current()
	if *showVersion {
		fmt.Println(build.Version)
		return 0
	}
	if *health {
		return healthcheck(*addr)
	}

	started := time.Now()
	zone, zoneProblem := timeZone(*tz)
	if zoneProblem != "" {
		log.Print(zoneProblem)
	}
	if err := os.MkdirAll(*data, 0o700); err != nil {
		log.Printf("dossier de données : %v", err)
	}
	volume := core.OpenInstance(*data, build.Version, started)
	if volume.Problem != "" {
		log.Print(volume.Problem)
	}
	media := core.OpenMedia(*mediaDir)
	defer media.Close()
	if media.Problem != "" {
		log.Print(media.Problem)
	}
	var extensions *core.Extensions
	if volume.Instance != nil {
		// Extensions write to the volume: without a usable volume the kernel
		// page opens alone and shows the problem.
		extensions = core.OpenExtensionsIn(zone, *data, media.FS, builtIn())
		defer extensions.Close()
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           (&core.Server{Build: build, Volume: volume, Media: media, Extensions: extensions, Started: started, Zone: zone, ZoneProblem: zoneProblem}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	log.Printf("Mosaune %s écoute sur %s", build.Version, *addr)
	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
			return 1
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			log.Print(err)
			return 1
		}
	}
	return 0
}

// timeZone reads the time zone asked. An unknown one is said on the home page
// and in the log, and the times are those of UTC.
func timeZone(name string) (extension.Zone, string) {
	zone, err := extension.ParseZone(name)
	if err != nil {
		return zone, fmt.Sprintf("Le fuseau horaire demandé (TZ=%.60q) n’existe pas : l’heure affichée est celle d’UTC. Utiliser un nom comme Europe/Paris.", name)
	}
	return zone, ""
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// healthcheck reaches the local server on the configured port, whatever
// interface it listens on.
func healthcheck(addr string) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
