package config

import (
	"github.com/workfit/tester/assert"
	"path/filepath"
	"testing"
)

// If upddateGolden is true, save new goldens in testdata
const updateGolden = false

type initialConfigConstructor func(string) *Config

func TestSampleConfigs(t *testing.T) {

	tests := []struct {
		constructor initialConfigConstructor
		filename    string
	}{
		{
			DefaultStarterConfig,
			"default.json",
		},
		{
			MinimalStarterConfig,
			"minimal.json",
		},
		{
			SampleStarterConfig,
			"sample.json",
		},
	}

	for i, test := range tests {

		filename := filepath.Join("testdata", test.filename)

		c := test.constructor(filename)

		if updateGolden {

			if err := c.Save(); err != nil {
				t.Error("Couldn't save " + filename + ": " + err.Error())
			}

			continue
		}

		golden, err := GetConfig(filename, "", false)
		assert.For(t, i).ThatActual(err).IsNil()
		assert.For(t, i).ThatActual(c).Equals(golden).ThenDiffOnFail()

	}

}

// TestRepositorySampleConfigMatchesSampleStarter keeps the checked-in
// config.SAMPLE.json identical to what `boardgame-util config init sample`
// generates, so the two can't drift apart again.
func TestRepositorySampleConfigMatchesSampleStarter(t *testing.T) {
	filename := filepath.Join("..", "..", "..", "config.SAMPLE.json")
	golden, err := GetConfig(filename, "", false)
	if err != nil {
		t.Fatalf("load %s: %v", filename, err)
	}
	c := SampleStarterConfig(filename)
	assert.For(t).ThatActual(c).Equals(golden).ThenDiffOnFail()
}
