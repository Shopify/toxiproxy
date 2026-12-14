package toxics

import (
	"math/rand"
	"sync"
	"time"
)

// Toxics draw latency jitter, slice sizes, toxicity rolls and the seeds of per-connection
// packet loss generators from this source, so the server's -seed flag makes them repeatable.
// A *rand.Rand isn't safe for concurrent use, so every draw holds the lock.
var (
	randMu sync.Mutex
	// #nosec G404 -- network fault simulation, not security.
	randSource = rand.New(rand.NewSource(time.Now().UnixNano()))
)

// Seed resets the source toxics draw randomness from. After the same seed, the same sequence
// of draws returns the same values. Draws from concurrent connections still interleave in
// whatever order the connections make them.
func Seed(seed int64) {
	randMu.Lock()
	defer randMu.Unlock()
	randSource = rand.New(rand.NewSource(seed)) // #nosec G404 -- see randSource.
}

func randInt63() int64 {
	randMu.Lock()
	defer randMu.Unlock()
	return randSource.Int63()
}

func randInt63n(n int64) int64 {
	randMu.Lock()
	defer randMu.Unlock()
	return randSource.Int63n(n)
}

func randIntn(n int) int {
	randMu.Lock()
	defer randMu.Unlock()
	return randSource.Intn(n)
}

func randFloat32() float32 {
	randMu.Lock()
	defer randMu.Unlock()
	return randSource.Float32()
}
