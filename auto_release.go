package auto_release

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// Image so we can track which images have been built and pushed.
type Image struct {
	Makefile          string
	OriginalImageName string
	NewImageName      string
	Built             bool
	Pushed            bool
	Skip              bool
}

type AutoRelease struct {
	Makefiles          map[string]map[string]string
	DockerComposeFiles map[string]string
	Version            string
	Images             map[string]*Image
	Repo               string
	AutoRelease        bool
}

type MakefileCommand struct {
	Error    error
	Makefile string
	Command  string
}

func NewAutoRelease(ar *AutoRelease) *AutoRelease {
	return &AutoRelease{
		Makefiles:          ar.Makefiles,
		DockerComposeFiles: ar.DockerComposeFiles,
		Version:            ar.Version,
		Images:             make(map[string]*Image),
		Repo:               ar.Repo,
		AutoRelease:        ar.AutoRelease,
	}
}

func (ar *AutoRelease) Do() error {
	var err error

	releaseMsg := fmt.Sprintf("Starting release for %s", ar.Version)
	log.Printf("%s\n", releaseMsg)

	if err = ar.updateDockerComposeFiles(); err != nil {
		return err
	}
	if err = ar.updateMakefiles(); err != nil {
		return err
	}
	if err = ar.runCommandsOfType("build"); err != nil {
		return err
	}
	if err = ar.runCommandsOfType("push"); err != nil {
		return err
	}
	if err = ar.validateRegistryDockerContainers(); err != nil {
		return err
	}
	if ar.AutoRelease {
		if err = ar.createGithubRelease(); err != nil {
			return err
		}
	}
	if err = ar.cleanUp(); err != nil {
		return err
	}
	return err
}

func (ar *AutoRelease) createErr(method string, err error) error {
	msg := fmt.Sprintf("Error in %s", method)
	if err != nil {
		return errors.New(msg)
	}
	errMsg := err.Error()
	newErrMsg := fmt.Sprintf("%s: %s", msg, errMsg)
	return errors.New(newErrMsg)
}

// updateDockerComposeFiles Updates the docker-compose file_utils with the latest
// release version. If an image is already updated, then it adds the image name to
// an ignored list for logging later.
func (ar *AutoRelease) updateDockerComposeFiles() error {
	for composeFile, service := range ar.DockerComposeFiles {
		data, err := os.ReadFile(composeFile)
		if err != nil {
			return ar.createErr("updateDockerComposeFiles()", err)
		}
		var compose map[string]any
		if err := yaml.Unmarshal(data, &compose); err != nil {
			return ar.createErr("updateDockerComposeFiles()", err)
		}
		services, ok := compose["services"].(map[string]any)
		if !ok {
			err := errors.New("error getting services from unmarshaled yaml map")
			return ar.createErr("updateDockerComposeFiles()", err)
		}
		config, ok := services[service].(map[string]any)
		if !ok {
			err := errors.New("error getting service from unmarshaled yaml map")
			return ar.createErr("updateDockerComposeFiles()", err)
		}

		// e.g. .....-v0.1.3
		before := config["image"].(string)
		i := strings.LastIndex(before, "-")
		if i != -1 {
			before = before[:i]
		}
		withNewVersion := fmt.Sprintf("%s-%s", before, ar.Version)
		ar.Images[withNewVersion] = &Image{
			OriginalImageName: config["image"].(string),
			NewImageName:      withNewVersion,
			Built:             false,
			Pushed:            false,
		}
		// Check if an image has already been updated
		if config["image"].(string) == withNewVersion {
			ar.Images[withNewVersion].Skip = true
			log.Printf("Ignoring %s image in %s as it's already been updated!\n", service, composeFile)
			return nil
		}
		log.Printf("Updating %s image in %s\n", service, composeFile)
		config["image"] = withNewVersion
		// Update current docker-compose yaml file
		updated, err := yaml.Marshal(compose)
		if err != nil {
			err := errors.New("error marshalling to docker-compose file")
			return ar.createErr("updateDockerComposeFiles()", err)
		}
		if err := os.WriteFile(composeFile, updated, 0o644); err != nil {
			err := errors.New("error writing to docker-compose file")
			return ar.createErr("updateDockerComposeFiles()", err)
		}

	}
	return nil
}

func (ar *AutoRelease) updateMakefiles() error {
	for makefile, _ := range ar.Makefiles {
		updatedTextLine, originalVersion, err := UpdateFirstLine(makefile, ar.Version, "IMG_NAME=", "-")

		if err != nil {
			return err
		}
		for image, _ := range ar.Images {
			if image == updatedTextLine || image == originalVersion {
				ar.Images[image].Makefile = makefile
			}
		}
		if updatedTextLine == "" {
			log.Printf("Skipped updating Makefile: %s as it's already updated!", makefile)
		} else {
			// Update containers with the makefile name so we can track which container is being built & pushed later

			log.Printf("Successfully updated Makefile: %s with new image name:\n\t-%s", makefile, updatedTextLine)
		}
	}
	return nil
}

func (ar *AutoRelease) runCommandsOfType(commandType string) error {
	var wg sync.WaitGroup
	ch := make(chan *MakefileCommand, len(ar.Makefiles))
	wg.Add(len(ar.Makefiles))
	log.Printf("%sing docker containers...", commandType)
	for makefile, commands := range ar.Makefiles {
		go ar.runCommand(makefile, commands[commandType], commandType, &wg, ch)
	}
	for range len(ar.Makefiles) {
		mc := <-ch
		if mc.Error != nil {
			log.Printf("Error running make command: %e\nMake sure the Docker kernel is running!\n", mc.Error)
		} else {

			log.Printf("Successfully ran Makefile (%s) command: %s", mc.Makefile, mc.Command)
		}
	}
	wg.Wait()
	return nil
}

func (ar *AutoRelease) runCommand(
	makefile, command, commandType string,
	wg *sync.WaitGroup,
	ch chan *MakefileCommand,
) {
	defer wg.Done()
	cmd := exec.Command("make", command)
	cmd.Dir = filepath.Dir(makefile)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stdout

	makefileCommand := &MakefileCommand{
		Makefile: makefile,
		Command:  command,
	}
	if err := cmd.Run(); err != nil {
		makefileCommand.Error = err
		return
	}
	for i, image := range ar.Images {
		if image.Makefile == makefile {
			if commandType == "build" {
				ar.Images[i].Built = true
			}
			if commandType == "push" {
				ar.Images[i].Pushed = true
			}
		}
	}
	ch <- makefileCommand
}

func (ar AutoRelease) validateRegistryDockerContainers() error {
	log.Printf("Validating all images have been pushed successfully")
	var imageName string
	for _, image := range ar.Images {
		if image.NewImageName == "" {
			imageName = image.OriginalImageName
		} else {
			imageName = image.NewImageName
		}
		cmd := exec.Command("docker", "buildx", "imagetools", "inspect", imageName)
		output, err := cmd.CombinedOutput()
		if err != nil {
			log.Printf("Error checking if image %s exists in Docker Registry!", imageName)
		}
		log.Printf("From Docker Registry::\n- %s", output)
	}
	return nil
}

// createGithubRelease Only updates a release in Github if all updated images have
// been pushed.
func (ar *AutoRelease) createGithubRelease() error {
	for _, image := range ar.Images {
		if image.Built == false {
			return fmt.Errorf("Error: Skipped updating github with latest release as\n" +
				"there are some images that have not been built!")
		}
		if image.Pushed == false {
			return fmt.Errorf("Error: Skipped updating github with latest release as\n" +
				"there are some images that have not been pushed!")
		}
	}
	cmd := exec.Command(
		"gh",
		"release",
		"create",
		ar.Version,
		"--repo",
		ar.Repo,
		"--generate-notes",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Error creating new github release!")
	}
	log.Printf(
		"Successfully published new release to Github %s:\n%s",
		ar.Version,
		output,
	)
	return nil
}

// cleanUp Removes all locally built images
func (ar *AutoRelease) cleanUp() error {
	for _, image := range ar.Images {
		if !image.Built {
			continue
		}
		if image.NewImageName == "" {
			cmd := exec.Command("docker", "image", "rm", image.NewImageName)
			output, err := cmd.CombinedOutput()
			if err != nil {
				log.Printf("Error running docker rm: %e", err)
			} else {
				log.Printf("Successfully removed images: %s:\n%s", image, output)
			}
		} else {
			cmd := exec.Command("docker", "image", "rm", image.OriginalImageName)
			output, err := cmd.CombinedOutput()
			if err != nil {
				log.Printf("Error running docker rm: %e", err)
				continue
			}
			log.Printf("Successfully removed images: %s:\n%s", image, output)
			output, err = cmd.CombinedOutput()
		}
	}
	return nil
}
