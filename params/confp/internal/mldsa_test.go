package convert_test

import (
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/params/confp"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/params/types/goethereum"
)

func mldsaConfig(block *uint64) *coregeth.CoreGethChainConfig {
	return &coregeth.CoreGethChainConfig{
		NetworkID:            13370,
		ChainID:              big.NewInt(13370),
		Ethash:               new(ctypes.EthashConfig),
		MLDSAPrecompileBlock: block,
	}
}

func mldsaBlock(block uint64) *uint64 { return &block }

func checkMLDSAConfig(t *testing.T, config ctypes.ChainConfigurator, want *uint64) {
	t.Helper()
	if got := config.GetMLDSAPrecompileTransition(); !reflect.DeepEqual(got, want) {
		t.Fatalf("ML-DSA activation: got %v, want %v", got, want)
	}
	for _, height := range []int64{0, 9, 10, 11} {
		wantEnabled := want != nil && *want <= uint64(height)
		if got := config.IsEnabled(config.GetMLDSAPrecompileTransition, big.NewInt(height)); got != wantEnabled {
			t.Fatalf("ML-DSA at block %d: got %v, want %v", height, got, wantEnabled)
		}
	}
}

func TestMLDSACloneAndCrush(t *testing.T) {
	for _, test := range []struct {
		name  string
		block *uint64
	}{
		{name: "disabled"},
		{name: "genesis", block: mldsaBlock(0)},
		{name: "future", block: mldsaBlock(10)},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := mldsaConfig(test.block)
			cloned, err := confp.CloneChainConfigurator(source)
			if err != nil {
				t.Fatal(err)
			}
			checkMLDSAConfig(t, cloned, test.block)
			if differences := confp.Equal(reflect.TypeOf((*ctypes.ChainConfigurator)(nil)), source, cloned); len(differences) != 0 {
				t.Fatalf("cloned config differs: %v", differences)
			}
			// A config copy must not share the new activation pointer.
			if block := cloned.GetMLDSAPrecompileTransition(); block != nil {
				original := *source.GetMLDSAPrecompileTransition()
				*block = 20
				if *source.GetMLDSAPrecompileTransition() != original {
					t.Fatal("clone shares the source ML-DSA activation pointer")
				}
			}
			destination := mldsaConfig(mldsaBlock(99))
			if err := confp.Crush(destination, source, true); err != nil {
				t.Fatal(err)
			}
			checkMLDSAConfig(t, destination, test.block)
		})
	}
}

func TestMLDSAGenesisConfig(t *testing.T) {
	source := &genesisT.Genesis{}
	mustReadTestdataTo(t, "coregeth", source)
	if err := source.SetMLDSAPrecompileTransition(mldsaBlock(10)); err != nil {
		t.Fatal(err)
	}
	destination := &genesisT.Genesis{Config: mldsaConfig(nil)}
	if err := confp.Crush(destination, source, true); err != nil {
		t.Fatal(err)
	}
	checkMLDSAConfig(t, destination, mldsaBlock(10))
	if err := destination.SetMLDSAPrecompileTransition(nil); err != nil {
		t.Fatal(err)
	}
	checkMLDSAConfig(t, destination, nil)
}

func TestMLDSAGenesisJSON(t *testing.T) {
	input := []byte(`{"config":{"chainId":13370,"mldsaPrecompileBlock":10},"gasLimit":"0x1c9c380","difficulty":"0x1","alloc":{}}`)
	var genesis genesisT.Genesis
	if err := json.Unmarshal(input, &genesis); err != nil {
		t.Fatal(err)
	}
	if _, ok := genesis.Config.(*coregeth.CoreGethChainConfig); !ok {
		t.Fatalf("ML-DSA genesis inferred as %T", genesis.Config)
	}
	checkMLDSAConfig(t, &genesis, mldsaBlock(10))
	encoded, err := json.Marshal(&genesis)
	if err != nil {
		t.Fatal(err)
	}
	var roundtrip genesisT.Genesis
	if err := json.Unmarshal(encoded, &roundtrip); err != nil {
		t.Fatal(err)
	}
	checkMLDSAConfig(t, &roundtrip, mldsaBlock(10))
	if err := json.Unmarshal([]byte(`{"config":{"chainId":13370,"mldsaPrecompileBlock":10,"cancunTime":0},"gasLimit":"0x1c9c380","difficulty":"0x1","alloc":{}}`), &roundtrip); err == nil {
		t.Fatal("genesis accepted ML-DSA mixed with an Ethereum-only fork")
	}
}

func TestMLDSAUnsupportedConversion(t *testing.T) {
	for _, block := range []*uint64{mldsaBlock(0), mldsaBlock(10)} {
		destination := &goethereum.ChainConfig{}
		err := confp.Crush(destination, mldsaConfig(block), true)
		var unsupported ctypes.ErrUnsupportedConfig
		if !errors.As(err, &unsupported) || unsupported.Err != ctypes.ErrUnsupportedConfigFatal || unsupported.Method != "MLDSAPrecompileTransition" {
			t.Fatalf("expected fatal ML-DSA conversion error, got %v", err)
		}
	}
	if err := confp.Crush(new(goethereum.ChainConfig), mldsaConfig(nil), true); err != nil {
		t.Fatalf("disabled ML-DSA config should remain convertible: %v", err)
	}
}

func TestMLDSACompatible(t *testing.T) {
	for _, test := range []struct {
		name        string
		stored, new *uint64
		head        int64
		conflict    bool
	}{
		{name: "same", stored: mldsaBlock(10), new: mldsaBlock(10), head: 11},
		{name: "schedule future", new: mldsaBlock(10), head: 9},
		{name: "enable at head", new: mldsaBlock(10), head: 10, conflict: true},
		{name: "disable active", stored: mldsaBlock(10), head: 11, conflict: true},
		{name: "reschedule future", stored: mldsaBlock(10), new: mldsaBlock(20), head: 9},
		{name: "reschedule active", stored: mldsaBlock(10), new: mldsaBlock(20), head: 10, conflict: true},
		{name: "genesis differs from disabled", stored: mldsaBlock(0), head: 0, conflict: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := confp.Compatible(big.NewInt(test.head), nil, mldsaConfig(test.stored), mldsaConfig(test.new))
			if test.conflict {
				if err == nil || !strings.Contains(err.What, "MLDSAPrecompileTransition") {
					t.Fatalf("expected ML-DSA incompatibility, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
	// A go-ethereum config explicitly represents this unsupported feature as
	// disabled, so changing config types cannot bypass compatibility checks.
	core := mldsaConfig(mldsaBlock(10))
	geth := &goethereum.ChainConfig{ChainID: big.NewInt(13370), Ethash: new(ctypes.EthashConfig)}
	for _, pair := range [][2]ctypes.ChainConfigurator{{core, geth}, {geth, core}} {
		if err := confp.Compatible(big.NewInt(9), nil, pair[0], pair[1]); err != nil {
			t.Fatalf("future activation should be compatible: %v", err)
		}
		if err := confp.Compatible(big.NewInt(10), nil, pair[0], pair[1]); err == nil || !strings.Contains(err.What, "MLDSAPrecompileTransition") {
			t.Fatalf("active ML-DSA rule must survive config-type comparison: %v", err)
		}
	}
	if differences := confp.Equal(reflect.TypeOf((*ctypes.ChainConfigurator)(nil)), mldsaConfig(nil), core); len(differences) != 1 || differences[0].Field != "MLDSAPrecompileTransition" {
		t.Fatalf("equality must include ML-DSA activation, got %v", differences)
	}
}
