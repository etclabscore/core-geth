// Copyright 2017 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package ethash

import (
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/exp/slog"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/metrics"
)

func verboseLogging() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

func TestEthashECIP1099UniqueSeedHashes(t *testing.T) {
	// Use some "big" arbitrary multiple to make sure that simulate real life adequately.
	testIterationMultiple := 6
	ecip1099Block := uint64(epochLengthDefault * 3 * testIterationMultiple)

	// Define a table to hold our seed hashes.
	// We'll reference these to see if there are any dupes.
	type seedHashT struct {
		epoch       uint64
		epochLength uint64
	}
	seedHashes := make(map[string]seedHashT)

	trialMax := ecip1099Block * uint64(testIterationMultiple) * 42
	latestIteratedEpoch := uint64(math.MaxInt64)
	for n := uint64(0); n < trialMax; n += epochLengthDefault / 2 {
		// Calculate the epoch number independently to use for logging and debugging.
		epochLength := epochLengthDefault
		if n >= ecip1099Block {
			epochLength = epochLengthECIP1099
		}
		ep := calcEpoch(n, uint64(epochLength))
		epl := calcEpochLength(n, &ecip1099Block)

		if ep != latestIteratedEpoch {
			latestIteratedEpoch = ep

			seed := seedHash(ep, epl)
			seedHex := hexutil.Encode(seed[:])[2:]
			if v, ok := seedHashes[seedHex]; ok {
				t.Logf("block=%d epoch=%d epoch.len=%d ECIP1099=/%d (%0.1f%%) RANGE=/%d (%0.1f%%)",
					n,
					ep, epl,
					ecip1099Block, float64(n)/float64(ecip1099Block)*100,
					trialMax, float64(n)/float64(trialMax)*100,
				)
				t.Errorf("duplicate seed hash: %s a.epoch=%d a.epochLength=%d b.epoch=%d b.epochLength=%d",
					seedHex, v.epoch, v.epochLength, ep, epl)
			} else {
				seedHashes[seedHex] = seedHashT{
					epoch:       ep,
					epochLength: epl,
				}
			}
		}
	}
}

func TestEthashCaches(t *testing.T) {
	verboseLogging()

	// Make a copy of the default config.
	conf := Config{
		CacheDir:         filepath.Join(os.TempDir(), "ethash-cache-test-cachedir"),
		CachesInMem:      2,
		CachesOnDisk:     3,
		CachesLockMmap:   false,
		DatasetsInMem:    1,
		DatasetsOnDisk:   2,
		DatasetsLockMmap: false,
		DatasetDir:       filepath.Join(os.TempDir(), "ethash-cache-test-datadir"),
		PowMode:          ModeNormal,
	}

	// Clean up ahead of ourselves.
	os.RemoveAll(conf.CacheDir)
	os.RemoveAll(conf.DatasetDir)

	// And after ourselves.
	defer os.RemoveAll(conf.CacheDir)
	defer os.RemoveAll(conf.DatasetDir)

	// Use some "big" arbitrary multiple to make sure that simulate real life adequately.
	testIterationMultiple := 6
	ecip1099Block := uint64(epochLengthDefault * conf.CachesInMem * testIterationMultiple)
	conf.ECIP1099Block = &ecip1099Block

	// Construct our Ethash
	e := New(conf, nil, false)

	trialMax := ecip1099Block * uint64(testIterationMultiple) * 2
	latestIteratedEpoch := uint64(math.MaxInt64)
	for n := uint64(0); n < trialMax; n += epochLengthDefault / 300 {
		// Calculate the epoch number independently to use for logging and debugging.
		epochLength := epochLengthDefault
		if n >= ecip1099Block {
			epochLength = epochLengthECIP1099
		}
		ep := calcEpoch(n, uint64(epochLength))
		epl := calcEpochLength(n, conf.ECIP1099Block)

		if ep != latestIteratedEpoch {
			t.Logf("block=%d epoch=%d epoch.len=%d ECIP1099=/%d (%0.1f%%) RANGE=/%d (%0.1f%%)",
				n,
				ep, epl,
				ecip1099Block, float64(n)/float64(ecip1099Block)*100,
				trialMax, float64(n)/float64(trialMax)*100,
			)
			latestIteratedEpoch = ep
		}

		// This is the tested function.
		c := e.cache(n)

		// Do we get the right epoch length?
		if c.epochLength != epl {
			// Give the future epoch routine a chance to finish.
			time.Sleep(1 * time.Second)

			// current status
			t.Logf("block=%d epoch=%d epoch.len=%d ECIP1099=/%d (%0.1f%%) RANGE=/%d (%0.1f%%)",
				n,
				ep, epl,
				ecip1099Block, float64(n)/float64(ecip1099Block)*100,
				trialMax, float64(n)/float64(trialMax)*100,
			)

			// ls -l /tmp/ethash-cache-test-cachedir
			entries, _ := os.ReadDir(conf.CacheDir)
			t.Log("cachedir", conf.CacheDir)
			for _, entry := range entries {
				t.Logf(`  - %s\n`, entry.Name())
			}

			t.Fatalf("Unexpected epoch length: %d", c.epochLength)
		}

		entries, _ := os.ReadDir(conf.CacheDir)
		// We add +1 to CachesOnDisk because the future epoch cache is also created and can still
		// be in-progress generating as a goroutine.
		if len(entries) > conf.CachesOnDisk+1 {
			for _, entry := range entries {
				t.Logf(`  - %s`, entry.Name())
			}
			t.Fatalf("Too many cache files: %d", len(entries))
		}
	}
}

func TestEthashCacheFileEviction(t *testing.T) {
	verboseLogging()

	// Make a copy of the default config.
	conf := Config{
		CacheDir:         filepath.Join(os.TempDir(), "ethash-cache-test-cachedir"),
		CachesInMem:      2,
		CachesOnDisk:     3,
		CachesLockMmap:   false,
		DatasetsInMem:    1,
		DatasetsOnDisk:   2,
		DatasetsLockMmap: false,
		DatasetDir:       filepath.Join(os.TempDir(), "ethash-cache-test-datadir"),
		PowMode:          ModeNormal,
	}

	// Clean up ahead of ourselves.
	os.RemoveAll(conf.CacheDir)
	os.RemoveAll(conf.DatasetDir)

	// And after ourselves.
	defer os.RemoveAll(conf.CacheDir)
	defer os.RemoveAll(conf.DatasetDir)

	// Use some "big" arbitrary multiple to make sure that simulate real life adequately.
	testIterationMultiple := 6
	ecip1099Block := uint64(epochLengthDefault * conf.CachesInMem * testIterationMultiple)
	conf.ECIP1099Block = &ecip1099Block

	// Construct our Ethash
	e := New(conf, nil, false)

	bn := uint64(12_345_678)

	el := calcEpochLength(bn, conf.ECIP1099Block)
	ep := calcEpoch(bn, el)
	seed := seedHash(ep, el)

	os.MkdirAll(conf.CacheDir, 0700)

	// Create a legacy cache file.
	// This should get removed.
	legacyCacheFileBasePath := fmt.Sprintf("cache-R%d-%x", algorithmRevision, seed[:8])
	legacyCacheFilePath := filepath.Join(conf.CacheDir, legacyCacheFileBasePath)
	if err := os.WriteFile(legacyCacheFilePath, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}
	// Create an unknown file in the cache dir.
	// This should not get removed.
	unknownCacheFilePath := filepath.Join(conf.CacheDir, "unexpected-file")
	if err := os.WriteFile(unknownCacheFilePath, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}

	// Print entries before ethash.cache method called.
	entries, _ := os.ReadDir(conf.CacheDir)
	for _, entry := range entries {
		t.Logf(`  - %s`, entry.Name())
	}

	// Call the cache method, which will clean up the cache dir after generating the cache.
	e.cache(bn)

	entries, _ = os.ReadDir(conf.CacheDir)
	for _, entry := range entries {
		t.Logf(`  - %s`, entry.Name())
	}

	if _, err := os.Stat(legacyCacheFilePath); !os.IsNotExist(err) {
		t.Fatalf("legacy cache file %s not removed", legacyCacheFilePath)
	}
	if _, err := os.Stat(unknownCacheFilePath); err != nil {
		t.Fatalf("unknown cache file %s removed", unknownCacheFilePath)
	}
}

// Tests caches get sets correct future
func TestCachesGet(t *testing.T) {
	ethashA := NewTester(nil, false)
	defer ethashA.Close()

	ethashB := NewTester(nil, false)
	defer ethashB.Close()

	ethashC := NewTester(nil, false)
	defer ethashC.Close()

	var (
		epoch             uint64 = 83
		ecip1099Block     uint64 = 2520000
		nextEpochDefault  uint64 = 84
		nextEpochECIP1099 uint64 = 42
		maxUint64         uint64 = math.MaxUint64
	)
	// test without ecip-1099 enabled
	currentA, futureA := ethashA.caches.get(epoch, epochLengthDefault, &maxUint64)
	if currentA.epoch != epoch {
		t.Errorf("cache: current epoch mismatch: have %d, want %d", currentA.epoch, epoch)
	}
	if futureA.epoch != nextEpochDefault {
		t.Errorf("cache: future epoch mismatch: have %d, want %d", futureA.epoch, nextEpochDefault)
	}
	// test activation boundary of ecip-1099
	currentB, futureB := ethashB.caches.get(epoch, epochLengthDefault, &ecip1099Block)
	if currentB.epoch != epoch {
		t.Errorf("cache: current epoch mismatch: have %d, want %d", currentB.epoch, epoch)
	}
	if futureB.epoch != nextEpochECIP1099 {
		t.Errorf("cache: future epoch mismatch: have %d, want %d", futureB.epoch, nextEpochECIP1099)
	}
	// test post ecip-1099 activation
	currentC, futureC := ethashC.caches.get(nextEpochECIP1099, epochLengthECIP1099, &ecip1099Block)
	if currentC.epoch != nextEpochECIP1099 {
		t.Errorf("cache: current epoch mismatch: have %d, want %d", currentC.epoch, nextEpochECIP1099)
	}
	if futureC.epoch != nextEpochECIP1099+1 {
		t.Errorf("cache: future epoch mismatch: have %d, want %d", futureC.epoch, nextEpochECIP1099+1)
	}
}

// Tests that ethash works correctly in test mode.
func TestTestMode(t *testing.T) {
	header := &types.Header{Number: big.NewInt(1), Difficulty: big.NewInt(100)}

	ethash := NewTester(nil, false)
	defer ethash.Close()

	results := make(chan *types.Block)
	err := ethash.Seal(nil, types.NewBlockWithHeader(header), results, nil)
	if err != nil {
		t.Fatalf("failed to seal block: %v", err)
	}
	select {
	case block := <-results:
		header.Nonce = types.EncodeNonce(block.Nonce())
		header.MixDigest = block.MixDigest()
		if err := ethash.verifySeal(nil, header, false); err != nil {
			t.Fatalf("unexpected verification error: %v", err)
		}
	case <-time.NewTimer(4 * time.Second).C:
		t.Error("sealing result timeout")
	}
}

// This test checks that cache lru logic doesn't crash under load.
// It reproduces https://github.com/ethereum/go-ethereum/issues/14943
func TestCacheFileEvict(t *testing.T) {
	// TODO: t.TempDir fails to remove the directory on Windows
	// \AppData\Local\Temp\1\TestCacheFileEvict2179435125\001\cache-R23-0000000000000000: Access is denied.
	tmpdir, err := os.MkdirTemp("", "ethash-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpdir)

	config := Config{
		CachesInMem:  3,
		CachesOnDisk: 10,
		CacheDir:     tmpdir,
		PowMode:      ModeTest,
	}
	e := New(config, nil, false)
	defer e.Close()

	workers := 8
	epochs := 100
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go verifyTest(&wg, e, i, epochs)
	}
	wg.Wait()
}

func verifyTest(wg *sync.WaitGroup, e *Ethash, workerIndex, epochs int) {
	defer wg.Done()
	const wiggle = 4 * epochLengthDefault
	r := rand.New(rand.NewSource(int64(workerIndex)))
	for epoch := 0; epoch < epochs; epoch++ {
		block := int64(epoch)*epochLengthDefault - wiggle/2 + r.Int63n(wiggle)
		if block < 0 {
			block = 0
		}
		header := &types.Header{Number: big.NewInt(block), Difficulty: big.NewInt(100)}
		e.verifySeal(nil, header, false)
	}
}

func TestRemoteSealer(t *testing.T) {
	ethash := NewTester(nil, false)
	defer ethash.Close()

	api := &API{ethash}
	if _, err := api.GetWork(); err != errNoMiningWork {
		t.Error("expect to return an error indicate there is no mining work")
	}
	header := &types.Header{Number: big.NewInt(1), Difficulty: big.NewInt(100)}
	block := types.NewBlockWithHeader(header)
	sealhash := ethash.SealHash(header)

	// Push new work.
	results := make(chan *types.Block)
	ethash.Seal(nil, block, results, nil)

	var (
		work [4]string
		err  error
	)
	if work, err = api.GetWork(); err != nil || work[0] != sealhash.Hex() {
		t.Error("expect to return a mining work has same hash")
	}

	if res := api.SubmitWork(types.BlockNonce{}, sealhash, common.Hash{}); res {
		t.Error("expect to return false when submit a fake solution")
	}
	// Push new block with same block number to replace the original one.
	header = &types.Header{Number: big.NewInt(1), Difficulty: big.NewInt(1000)}
	block = types.NewBlockWithHeader(header)
	sealhash = ethash.SealHash(header)
	ethash.Seal(nil, block, results, nil)

	if work, err = api.GetWork(); err != nil || work[0] != sealhash.Hex() {
		t.Error("expect to return the latest pushed work")
	}
}

func TestHashrate(t *testing.T) {
	var (
		hashrate = []hexutil.Uint64{100, 200, 300}
		expect   uint64
		ids      = []common.Hash{common.HexToHash("a"), common.HexToHash("b"), common.HexToHash("c")}
	)
	ethash := NewTester(nil, false)
	defer ethash.Close()

	if tot := ethash.Hashrate(); tot != 0 {
		t.Error("expect the result should be zero")
	}

	api := &API{ethash}
	for i := 0; i < len(hashrate); i += 1 {
		if res := api.SubmitHashrate(hashrate[i], ids[i]); !res {
			t.Error("remote miner submit hashrate failed")
		}
		expect += uint64(hashrate[i])
	}
	if tot := ethash.Hashrate(); tot != float64(expect) {
		t.Error("expect total hashrate should be same")
	}
}

func TestClosedRemoteSealer(t *testing.T) {
	ethash := NewTester(nil, false)
	time.Sleep(1 * time.Second) // ensure exit channel is listening
	ethash.Close()

	api := &API{ethash}
	if _, err := api.GetWork(); err != errEthashStopped {
		t.Error("expect to return an error to indicate ethash is stopped")
	}

	if res := api.SubmitHashrate(hexutil.Uint64(100), common.HexToHash("a")); res {
		t.Error("expect to return false when submit hashrate to a stopped ethash")
	}
}

// TestHashrateWithoutMetrics checks that the local hashrate is measured also when
// the metrics are disabled, as they are by default.
func TestHashrateWithoutMetrics(t *testing.T) {
	enabled := metrics.Enabled
	metrics.Enabled = false
	defer func() { metrics.Enabled = enabled }()

	ethash := NewTester(nil, false)
	defer ethash.Close()
	ethash.SetThreads(1)

	// Unreachable target: the search runs until it is stopped.
	header := &types.Header{Number: big.NewInt(1), Difficulty: new(big.Int).Lsh(big.NewInt(1), 200)}
	stop := make(chan struct{})
	if err := ethash.Seal(nil, types.NewBlockWithHeader(header), make(chan *types.Block, 1), stop); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	close(stop) // stopping records the attempts made so far

	// The remote sealer updates the hashrate every 5 seconds.
	start := time.Now()
	for ethash.Hashrate() == 0 && time.Since(start) < 30*time.Second {
		time.Sleep(50 * time.Millisecond)
	}
	if have := ethash.Hashrate(); have == 0 {
		t.Errorf("hashrate still 0 after %v", time.Since(start))
	}
}
