package resumetext

import (
	"os"
	"strings"
	"testing"
)

func TestDockerfilesInstallTheSameConverters(t *testing.T) {
	// The tests with real converters run in an image that must match the deployed one.
	prod, err := os.ReadFile("../../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	testImg, err := os.ReadFile("../../../Dockerfile.test-tools")
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"antiword", "poppler-utils", "poppler-data"} {
		for name, file := range map[string][]byte{"Dockerfile": prod, "Dockerfile.test-tools": testImg} {
			if !strings.Contains(string(file), pkg) {
				t.Errorf("%s does not install %s", name, pkg)
			}
		}
	}
	if !strings.Contains(string(prod), "FROM alpine:3.19") || !strings.Contains(string(testImg), "FROM alpine:3.19") {
		t.Error("the converter test image must be on the same Alpine as the backend image")
	}
}
