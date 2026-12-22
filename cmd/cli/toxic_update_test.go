package main

import (
	"flag"
	"testing"

	"github.com/urfave/cli/v2"
)

func TestParseUpdateToxicParamsToxicity(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want float32
	}{
		// -1 tells the client to keep the toxic's current toxicity.
		{"not given", []string{"-n", "lag", "proxy"}, -1},
		{"given", []string{"-n", "lag", "--toxicity", "0.5", "proxy"}, 0.5},
		{"zero", []string{"-n", "lag", "--toxicity", "0", "proxy"}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := flag.NewFlagSet("update", flag.ContinueOnError)
			for _, f := range cliToxiUpdateSubCommand().Flags {
				if err := f.Apply(set); err != nil {
					t.Fatal(err)
				}
			}
			if err := set.Parse(tt.args); err != nil {
				t.Fatal(err)
			}

			params, err := parseUpdateToxicParams(cli.NewContext(cli.NewApp(), set, nil))
			if err != nil {
				t.Fatal(err)
			}
			if params.Toxicity != tt.want {
				t.Errorf("toxicity = %v, want %v", params.Toxicity, tt.want)
			}
		})
	}
}
