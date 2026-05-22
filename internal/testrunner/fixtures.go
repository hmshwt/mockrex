package testrunner

// LoadFixtures is now generated in the builders package to avoid import cycles.
// The generated LoadFixtures function is specific to each project's struct types.
//
// Example usage:
//   import "github.com/yourorg/app/test/builders"
//
//   func TestMain(m *testing.M) {
//       if err := builders.LoadFixtures("../../test/fixtures.yaml"); err != nil {
//           log.Fatal(err)
//       }
//       os.Exit(m.Run())
//   }

