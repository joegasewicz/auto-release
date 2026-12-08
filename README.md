# Auto Release
Tool to update, build &amp; push docker images.

### Features

- Update Docker image version suffixes in Docker Compose files and Makefiles.
- Build and push Docker images using configurable Make targets.
- Check pushed image tags in the registry using Docker Buildx.
- When `AutoRelease` is enabled, publish a GitHub release with generated
  release notes after all tracked images are built and pushed. If the
  version tag does not already exist, GitHub CLI creates it.
- Runs Ansible **TODO**

### Usage
In `cmd/main.go`, set the Compose file path, service name, Makefile path,
build and push targets, and GitHub repository for your project. File paths
are relative to the directory where you run the command.

The Makefile must start with an `IMG_NAME=` assignment that matches the
Compose service's `image` value. The release tool replaces the version
suffix after the last hyphen in both values.

Make sure `make` and Docker with Buildx are available and Docker is
authenticated to your registry. If `AutoRelease` is enabled, authenticate
the GitHub CLI (`gh`) as well.

Run from the project root:

```sh
go run ./cmd -version v0.1.3
```


### Example
```go
package main

import (
	"flag"
	"log"

	"github.com/joegasewicz/auto-release"
)

func main() {
	version := flag.String("version", "", "release version")
	flag.Parse()
	if *version == "" {
		log.Fatalf("Version is empty!")
	}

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
		Repo:               "joegasewicz/joestechblog.com",
		AutoRelease:        true,
	}
	ar := auto_release.NewAutoRelease(autoRelease)
	if err := ar.Do(); err != nil {
		log.Fatalf("Error running auto release: %e\n", err)
	}
}
```

### Agents
AI agents may offer advice only. The developer applies all repository changes manually. See [AGENTS.md](AGENTS.md).
