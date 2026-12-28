package test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The Docker socket gives full control of the computer, so only one small service may see it (D64).
func TestComposeFile_OnlyTheGateSeesDocker(t *testing.T) {
	t.Parallel()
	// The same path in the repository and in the container of `make test`.
	raw, err := os.ReadFile("../../../compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Services map[string]struct {
			Volumes  []yaml.Node `yaml:"volumes"`
			Ports    []yaml.Node `yaml:"ports"`
			Networks yaml.Node   `yaml:"networks"`
		} `yaml:"services"`
		Networks map[string]struct {
			Internal bool `yaml:"internal"`
		} `yaml:"networks"`
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var seeing []string
	for name, service := range file.Services {
		for _, volume := range service.Volumes {
			text, err := yaml.Marshal(&volume)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(string(text)), "docker") {
				seeing = append(seeing, name)
			}
		}
	}
	if !slices.Equal(seeing, []string{"gate"}) {
		t.Errorf("services that see docker: %v, want only gate", seeing)
	}
	gate := file.Services["gate"]
	if len(gate.Ports) != 0 {
		t.Error("the gate publishes a port")
	}
	var networks []string
	if err := gate.Networks.Decode(&networks); err != nil || !slices.Equal(networks, []string{"gate"}) {
		t.Errorf("networks of the gate: %v, %v", networks, err)
	}
	if !file.Networks["gate"].Internal {
		t.Error("the network of the gate has a way out")
	}
}
