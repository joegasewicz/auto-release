package auto_release

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// UpdateFirstLine Updates the first line of text in a file
// at position with token.
// If the returned result is "", originalImageName, nil then the version has already been updated.
func UpdateFirstLine(path, version, tokenStart, tokenEnd string) (string, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer file.Close()
	var currentVersion string
	var originalImageName string
	scanner := bufio.NewScanner(file)
	if scanner.Scan() {

		firstLine := scanner.Text()
		originalImageName = firstLine
		i := strings.LastIndex(firstLine, tokenEnd)
		if i != -1 {
			currentVersion = firstLine[i+len(tokenEnd):]
			firstLine = firstLine[:i]
		}
		originalImageName = strings.SplitAfter(originalImageName, tokenStart)[1]
		if currentVersion == version {
			return "", originalImageName, nil
		}
		updatedTextLine := fmt.Sprintf("%s-%s", firstLine, version)

		// Replace the line of text
		contents, err := os.ReadFile(path)
		if err != nil {
			return "", originalImageName, err
		}

		text := string(contents)
		replacement := updatedTextLine
		if newline := strings.IndexByte(text, '\n'); newline >= 0 {
			replacement += text[newline:]
		}

		if err := os.WriteFile(path, []byte(replacement), 0644); err != nil {
			return "", originalImageName, err
		}
		return updatedTextLine, originalImageName, nil

	}
	if err := scanner.Err(); err != nil {
		return "", originalImageName, err
	}
	return "", originalImageName, fmt.Errorf("%s is empty")
}
