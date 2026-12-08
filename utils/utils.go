package utils

import (
	"bufio"
	"errors"
	"os"
	"os/user"
	"strings"
)

func GetDiffBetweenLists(arr1, arr2 []string) (onlyIn1, onlyIn2 []string) {
	onlyIn1 = make([]string, 0)
	onlyIn2 = make([]string, 0)

	set1 := make(map[string]struct{}, len(arr1))
	set2 := make(map[string]struct{}, len(arr2))

	for _, v := range arr1 {
		set1[v] = struct{}{}
	}

	for _, v := range arr2 {
		set2[v] = struct{}{}
	}

	for _, v := range arr1 {
		if _, exists := set2[v]; !exists {
			onlyIn1 = append(onlyIn1, v)
		}
	}

	for _, v := range arr2 {
		if _, exists := set1[v]; !exists {
			onlyIn2 = append(onlyIn2, v)
		}
	}

	return onlyIn1, onlyIn2
}

func GetIntersectionOfLists(arr1, arr2 []string) (intersect []string) {
	set := make(map[string]struct{}, len(arr1))
	for _, v := range arr1 {
		set[v] = struct{}{}
	}

	for _, v := range arr2 {
		if _, exists := set[v]; exists {
			intersect = append(intersect, v)
		}
	}

	return intersect
}

func IsLocalhost(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

func GetUserHomeDir() (string, error) {
	var userHomeDir string
	homeDirLookupErr := ""

	currentUser, err := user.Current()
	if err != nil {
		homeDirLookupErr = err.Error()
	} else {
		userHomeDir = currentUser.HomeDir
	}
	if userHomeDir == "" {
		dir, err := os.UserHomeDir()
		if err != nil {
			homeDirLookupErr += err.Error()
		} else {
			userHomeDir = dir
		}
	}
	if userHomeDir == "" {
		return "", errors.New("Could not determine the current user's home directory: " + homeDirLookupErr)
	}
	return userHomeDir, nil
}

// ReadFileLines reads and returns a file as lines. It drops empty lines.
func ReadFileLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func WriteFileLines(path string, lines []string, perms os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perms)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for _, line := range lines {
		if _, err := writer.WriteString(line + "\n"); err != nil {
			return err
		}
	}
	return writer.Flush()
}
