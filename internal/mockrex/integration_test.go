package mockrex_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// copyDir recursively copies a directory tree from src to dst.
func copyDir(t *testing.T, src, dst string) {
	t.Helper()

	src = filepath.Clean(src)
	dst = filepath.Clean(dst)

	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(dstPath, info.Mode())
		}

		// Copy file
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		return os.WriteFile(dstPath, data, info.Mode())
	})

	if err != nil {
		t.Fatalf("failed to copy directory: %v", err)
	}
}

// compareFiles compares two files and returns true if they are identical.
func compareFiles(t *testing.T, file1, file2 string) bool {
	t.Helper()

	data1, err := os.ReadFile(file1)
	if err != nil {
		t.Fatalf("failed to read file %s: %v", file1, err)
	}

	data2, err := os.ReadFile(file2)
	if err != nil {
		t.Fatalf("failed to read file %s: %v", file2, err)
	}

	return bytes.Equal(data1, data2)
}

// runMockrex runs the mockrex CLI on the target directory.
func runMockrex(t *testing.T, targetDir string) {
	t.Helper()

	// Get the root directory to build mockrex
	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	// Build the mockrex binary first
	mockrexBinPath := filepath.Join(rootDir, "..", "..", "build", "mockrex")
	buildCmd := exec.Command("go", "build", "-o", mockrexBinPath, filepath.Join(rootDir, "..", "..", "cmd", "mockrex"))
	if output, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build mockrex: %v\n%s", err, output)
	}

	// Run mockrex
	cmd := exec.Command(mockrexBinPath)
	cmd.Dir = targetDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to run mockrex: %v\n%s", err, output)
	}
}

// TestGeneratorIntegration tests the complete mockrex workflow using the full testdata/mockapp.
// This is a golden file test - it runs mockrex on a copy of testdata/mockapp and compares
// the output against the committed golden files.
func TestGeneratorIntegration(t *testing.T) {
	t.Parallel()

	// Get paths
	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	appDir := filepath.Join(rootDir, "..", "..", "testdata", "mockapp")
	tmpDir := t.TempDir()

	// Copy the pristine testdata app to temp directory
	copyDir(t, appDir, tmpDir)

	// Run mockrex on the copy
	runMockrex(t, tmpDir)

	// Compare generated files against golden files
	goldenFiles := []string{
		"ports/typed/gen_mocks.go",
		"ports/universal/gen_mocks.go",
		"test/builders/gen_builders.go",
		"ports/typed/apply_fixtures.go",
		"ports/universal/apply_fixtures.go",
	}

	for _, relPath := range goldenFiles {
		goldenPath := filepath.Join(appDir, relPath)
		generatedPath := filepath.Join(tmpDir, relPath)

		// Check if golden file exists
		if _, err := os.Stat(goldenPath); os.IsNotExist(err) {
			t.Fatalf("golden file %s does not exist", goldenPath)
		}

		// Check if generated file exists
		if _, err := os.Stat(generatedPath); os.IsNotExist(err) {
			t.Fatalf("generated file %s does not exist", generatedPath)
		}

		// Compare files
		if !compareFiles(t, goldenPath, generatedPath) {
			t.Errorf("generated file %s does not match golden file %s", generatedPath, goldenPath)

			// Show first difference
			goldenContent, _ := os.ReadFile(goldenPath)
			generatedContent, _ := os.ReadFile(generatedPath)

			// Find first differing line
			goldenLines := bytes.Split(goldenContent, []byte{'\n'})
			generatedLines := bytes.Split(generatedContent, []byte{'\n'})

			maxLines := len(goldenLines)
			if len(generatedLines) > maxLines {
				maxLines = len(generatedLines)
			}

			for i := 0; i < maxLines; i++ {
				var goldenLine, generatedLine []byte
				if i < len(goldenLines) {
					goldenLine = goldenLines[i]
				}
				if i < len(generatedLines) {
					generatedLine = generatedLines[i]
				}

				if !bytes.Equal(goldenLine, generatedLine) {
					t.Errorf("First difference at line %d:", i+1)
					t.Errorf("  Golden:  %s", string(goldenLine))
					t.Errorf("  Generated: %s", string(generatedLine))
					break
				}
			}
		}
	}
}

// TestScenarioTyped tests a typed mock scenario using the golden file pattern.
func TestScenarioTyped(t *testing.T) {
	t.Parallel()

	// Get paths
	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	appDir := filepath.Join(rootDir, "..", "..", "testdata", "mockapp")
	tmpDir := t.TempDir()

	// Copy the pristine testdata app to temp directory
	copyDir(t, appDir, tmpDir)

	// Run mockrex on the copy
	runMockrex(t, tmpDir)

	// Run the typed mock tests
	testCmd := exec.Command("go", "test", "-run", "TestMockOrderRepository", "./ports/typed")
	testCmd.Dir = tmpDir
	output, err := testCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("typed mock tests failed: %v\n%s", err, output)
	}
}

// TestScenarioUniversal tests a universal mock scenario using the golden file pattern.
func TestScenarioUniversal(t *testing.T) {
	t.Parallel()

	// Get paths
	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	appDir := filepath.Join(rootDir, "..", "..", "testdata", "mockapp")
	tmpDir := t.TempDir()

	// Copy the pristine testdata app to temp directory
	copyDir(t, appDir, tmpDir)

	// Run mockrex on the copy
	runMockrex(t, tmpDir)

	// Run the universal mock tests
	testCmd := exec.Command("go", "test", "-run", "TestMockUserRepository", "./ports/universal")
	testCmd.Dir = tmpDir
	output, err := testCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("universal mock tests failed: %v\n%s", err, output)
	}
}

// TestScenarioBuilders tests the builder generation scenario using the golden file pattern.
func TestScenarioBuilders(t *testing.T) {
	t.Parallel()

	// Get paths
	rootDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	appDir := filepath.Join(rootDir, "..", "..", "testdata", "mockapp")
	tmpDir := t.TempDir()

	// Copy the pristine testdata app to temp directory
	copyDir(t, appDir, tmpDir)

	// Run mockrex on the copy
	runMockrex(t, tmpDir)

	// Run the builder tests
	testCmd := exec.Command("go", "test", "-run", "TestBuilder", "./test/builders")
	testCmd.Dir = tmpDir
	output, err := testCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("builder tests failed: %v\n%s", err, output)
	}
}
