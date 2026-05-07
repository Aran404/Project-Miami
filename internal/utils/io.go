package utils

import (
	"bufio"
	"errors"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

var (
	mutexes = make(map[string]*sync.Mutex)
)

func getMutex(filepath string) *sync.Mutex {
	mutex, ok := mutexes[filepath]
	if !ok {
		mutex = &sync.Mutex{}
		mutexes[filepath] = mutex
	}
	return mutex
}

// AppendLine appends a line to the given file, using a mutex for thread safety.
func AppendLine(filepath, line string) error {
	filepath = FindAbsolutePath(filepath)
	mutex := getMutex(filepath)
	mutex.Lock()
	defer mutex.Unlock()

	file, err := os.OpenFile(filepath, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(line + "\n")
	return err
}

// ReadLines reads all lines from the specified file and returns them.
func ReadLines(path string) []string {
	var lines []string
	file, err := os.Open(path)
	if err != nil {
		LogPanic(GetStackTrace(), "%v", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	return lines
}

// DestroyFile clears the contents of the specified file.
func DestroyFile(filepath string) {
	filepath = FindAbsolutePath(filepath)
	mutex := getMutex(filepath)
	mutex.Lock()
	defer mutex.Unlock()

	file, err := os.OpenFile(filepath, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0600)
	if err != nil {
		LogPanic(GetStackTrace(), "%v", err)
	}
	defer file.Close()
}

// DeleteLine removes all lines from the file that contain the specified substring.
func DeleteLine(filepath, substr string) {
	filepath = FindAbsolutePath(filepath)
	mutex := getMutex(filepath)
	mutex.Lock()
	defer mutex.Unlock()

	lines := ReadLines(filepath)
	file, err := os.OpenFile(filepath, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0600)
	if err != nil {
		LogPanic(GetStackTrace(), "%v", err)
	}
	defer file.Close()

	for _, line := range lines {
		if !strings.Contains(line, substr) {
			file.WriteString(line + "\n")
		}
	}
}

// ArrayContains returns true if any string in the array contains the given substring.
func ArrayContains(arr []string, substr string) bool {
	substr = strings.ToLower(substr)
	for _, s := range arr {
		if strings.Contains(substr, strings.ToLower(s)) {
			return true
		}
	}
	return false
}

func ArrayContainsIdx(arr []string, substr string) int {
	for i, s := range arr {
		if strings.Contains(substr, s) {
			return i
		}
	}
	return -1
}

// RemoveDupes removes duplicate strings from a slice.
func RemoveDupes(input []string) (result []string) {
	seen := make(map[string]struct{})
	for _, item := range input {
		if _, ok := seen[item]; !ok {
			result = append(result, item)
			seen[item] = struct{}{}
		}
	}
	return
}

// RemoveFromArray removes the first string from the array (by pointer) that contains the specified substring.
func RemoveFromArray(arr *[]string, substr string) {
	for i, s := range *arr {
		if strings.Contains(s, substr) {
			*arr = append((*arr)[:i], (*arr)[i+1:]...)
			return
		}
	}
}

// GetAllFiles returns all directory entries (files and folders) at the specified path.
func GetAllFiles(path string) []os.DirEntry {
	entries, err := os.ReadDir(path)
	if err != nil {
		LogPanic(GetStackTrace(), "Could not get files from: %v, Error: %v", path, err.Error())
	}
	return entries
}

// ShuffleArray randomly shuffles the elements of a string slice.
func ShuffleArray(arr *[]string) {
	s := *arr
	for i := range s {
		j := rand.Intn(i + 1)
		s[i], s[j] = s[j], s[i]
	}
}

func AddFloat64(val *float64, delta float64) float64 {
	for {
		old := *val
		newVal := old + delta
		if atomic.CompareAndSwapUint64(
			(*uint64)(unsafe.Pointer(val)),
			math.Float64bits(old),
			math.Float64bits(newVal),
		) {
			return newVal
		}
	}
}

func FindFileInDir(startDir, fileName string) (string, error) {
	var found string
	matchByRelPath := strings.ContainsRune(fileName, filepath.Separator) || strings.ContainsRune(fileName, '/')
	targetRel := filepath.FromSlash(fileName)
	err := filepath.WalkDir(startDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}

		if !d.IsDir() {
			if matchByRelPath {
				rel, relErr := filepath.Rel(startDir, path)
				if relErr == nil && rel == targetRel {
					found = path
					return filepath.SkipAll
				}
			} else if d.Name() == fileName {
				found = path
				return filepath.SkipAll
			}
		}
		return nil
	})

	if err != nil {
		return "", err
	}
	if found == "" {
		return "", errors.New(fileName + " not found")
	}
	return found, nil
}

func FindProjectRoot(start string) (string, error) {
	dir := start
	for {
		if exists(filepath.Join(dir, "go.mod")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", errors.New("project root not found")
}

func FindAbsolutePath(fileName string) string {
	cwd, err := os.Getwd()
	if err != nil {
		LogPanic(GetStackTrace(), "Could not get working directory: %v", err)
	}

	root, err := FindProjectRoot(cwd)
	if err != nil {
		LogPanic(GetStackTrace(), "Could not find project root: %v", err)
	}

	path, err := FindFileInDir(root, fileName)
	if err != nil {
		LogPanic(GetStackTrace(), "Error finding %s: %v", fileName, err)
	}

	return path
}
