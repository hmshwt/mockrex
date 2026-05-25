package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// findGoFiles finds all Go source files in a directory (excluding test files)
func findGoFiles(dir string) ([]string, error) {
	var goFiles []string

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		// Skip directories and non-Go files
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}

		// Skip test files and generated files
		if strings.HasSuffix(entry.Name(), "_test.go") || strings.HasPrefix(entry.Name(), "gen_") {
			continue
		}

		goFiles = append(goFiles, filepath.Join(dir, entry.Name()))
	}

	return goFiles, nil
}

// findGoFilesIncludingTests finds all Go source files including test files
func findGoFilesIncludingTests(dir string) ([]string, error) {
	var goFiles []string

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		// Skip directories and non-Go files
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}

		// Only skip generated files (but include test files)
		if strings.HasPrefix(entry.Name(), "gen_") {
			continue
		}

		goFiles = append(goFiles, filepath.Join(dir, entry.Name()))
	}

	return goFiles, nil
}

// fileContainsInterface checks if a file contains an interface definition
func fileContainsInterface(filePath, interfaceName string) (bool, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return false, err
	}

	// Look for "interface Name {" pattern
	interfacePattern := fmt.Sprintf("type %s interface", interfaceName)
	return strings.Contains(string(content), interfacePattern), nil
}

// fileHasGenerateComment checks if a file already has a go:generate comment
func fileHasGenerateComment(filePath, generateComment string) (bool, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return false, err
	}

	return strings.Contains(string(content), generateComment), nil
}

// insertGenerateComment inserts a go:generate comment into a file
func insertGenerateComment(filePath, comment string) error {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")

	// Find the position after package declaration
	insertPos := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			insertPos = i + 1

			// Skip existing comments and blank lines after package declaration
			for insertPos < len(lines) {
				nextLine := strings.TrimSpace(lines[insertPos])
				if nextLine == "" || strings.HasPrefix(nextLine, "//") {
					insertPos++
				} else {
					break
				}
			}

			// Insert the comment with a blank line for separation
			var newLines []string
			newLines = append(newLines, lines[:insertPos]...)
			newLines = append(newLines, "")
			newLines = append(newLines, comment)
			newLines = append(newLines, lines[insertPos:]...)

			// Write back to file
			newContent := strings.Join(newLines, "\n")
			return os.WriteFile(filePath, []byte(newContent), 0644)
		}
	}

	// If no package declaration found, insert at the beginning
	var newLines []string
	newLines = append(newLines, comment)
	newLines = append(newLines, lines...)
	newContent := strings.Join(newLines, "\n")
	return os.WriteFile(filePath, []byte(newContent), 0644)
}
