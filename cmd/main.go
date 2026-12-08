package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	auto_release "github.com/joegasewicz/auto-release"
)

func main() {
	version := flag.String("version", "", "release version")

	flag.Parse()
	if *version == "" {
		log.Fatalf("Version is empty!")
	}

	now := time.Now()
	currentDateTime := now.Format("2006-01-02 15:04:05")
	fmt.Printf("Starting auto release at %s\n", currentDateTime)

	dockerComposeFiles := map[string]string{
		"infra/docker-compose.app.yaml": "web",
	}
	makefiles := map[string]map[string]string{
		"web/Makefile": {
			"build": "docker_build",
			"push":  "docker_push",
		},
	}
	autoRelease := &auto_release.AutoRelease{
		Makefiles:          makefiles,
		DockerComposeFiles: dockerComposeFiles,
		Version:            *version,
		Repo:               "joegasewicz/lankanote.com",
		AutoRelease:        true,
	}
	ar := auto_release.NewAutoRelease(autoRelease)
	if err := ar.Do(); err != nil {
		log.Fatalf("Error running auto release: %e\n", err)
	}

	currentDateTime = now.Format("2006-01-02 15:04:05")
	fmt.Printf("Successfully completed auto release at %s\n", currentDateTime)
}
