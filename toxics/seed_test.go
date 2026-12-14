package toxics_test

import (
	"reflect"
	"testing"

	"github.com/Shopify/toxiproxy/v2/stream"
	"github.com/Shopify/toxiproxy/v2/toxics"
)

// packetLossSurvivors sends n one-byte chunks through a packet loss toxic on a new connection
// and returns the bytes that weren't dropped.
func packetLossSurvivors(seed int64, n int) []byte {
	toxics.Seed(seed)
	toxic := &toxics.PacketLossToxic{LossRate: 0.5}
	input := make(chan *stream.StreamChunk, n)
	output := make(chan *stream.StreamChunk, n)
	stub := toxics.NewToxicStub(input, output)
	stub.State = toxic.NewState()
	for i := range n {
		input <- &stream.StreamChunk{Data: []byte{byte(i)}}
	}
	close(input)
	toxic.Pipe(stub)

	var survivors []byte
	for c := range output {
		survivors = append(survivors, c.Data...)
	}
	return survivors
}

// sliceSizes sends one chunk through a slicer and returns the size of each slice.
func sliceSizes(seed int64) []int {
	toxics.Seed(seed)
	slicer := &toxics.SlicerToxic{AverageSize: 16, SizeVariation: 12}
	input := make(chan *stream.StreamChunk, 1)
	output := make(chan *stream.StreamChunk, 1024)
	stub := toxics.NewToxicStub(input, output)
	input <- &stream.StreamChunk{Data: make([]byte, 4096)}
	close(input)
	slicer.Pipe(stub)

	var sizes []int
	for c := range output {
		sizes = append(sizes, len(c.Data))
	}
	return sizes
}

// toxicityRolls runs a slicer with toxicity 0.5 on n connections and reports, for each one,
// whether the toxic ran (the chunk came out sliced) or the noop ran instead.
func toxicityRolls(seed int64, n int) []bool {
	toxics.Seed(seed)
	wrapper := &toxics.ToxicWrapper{Toxic: &toxics.SlicerToxic{AverageSize: 1}, Toxicity: 0.5}
	rolls := make([]bool, n)
	for i := range rolls {
		input := make(chan *stream.StreamChunk, 1)
		output := make(chan *stream.StreamChunk, 8)
		stub := toxics.NewToxicStub(input, output)
		input <- &stream.StreamChunk{Data: make([]byte, 8)}
		close(input)
		stub.Run(wrapper)

		chunks := 0
		for range output {
			chunks++
		}
		rolls[i] = chunks > 1
	}
	return rolls
}

func TestSeedRepeatsRandomToxicBehavior(t *testing.T) {
	cases := map[string]func(seed int64) any{
		"packet loss": func(seed int64) any { return packetLossSurvivors(seed, 200) },
		"slicer":      func(seed int64) any { return sliceSizes(seed) },
		"toxicity":    func(seed int64) any { return toxicityRolls(seed, 64) },
	}

	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			first, again, other := run(42), run(42), run(43)
			if !reflect.DeepEqual(first, again) {
				t.Errorf("the same seed gave different results:\n%v\n%v", first, again)
			}
			if reflect.DeepEqual(first, other) {
				t.Errorf("seeds 42 and 43 gave the same results: %v", first)
			}
		})
	}
}
