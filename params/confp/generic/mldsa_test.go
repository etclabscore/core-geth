package generic

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/goethereum"
)

func TestUnmarshalMLDSA(t *testing.T) {
	zero, future := uint64(0), uint64(10)
	for _, test := range []struct {
		name, input string
		want        *uint64
	}{
		{"disabled", `{"chainId":13370,"mldsaPrecompileBlock":null}`, nil},
		{"genesis", `{"chainId":13370,"mldsaPrecompileBlock":0}`, &zero},
		{"future", `{"chainId":13370,"mldsaPrecompileBlock":10}`, &future},
		{"shared fields", `{"chainId":13370,"eip150Block":0,"eip155Block":0,"petersburgBlock":0,"mldsaPrecompileBlock":10}`, &future},
	} {
		t.Run(test.name, func(t *testing.T) {
			config, err := UnmarshalChainConfigurator([]byte(test.input))
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := config.(*coregeth.CoreGethChainConfig); !ok {
				t.Fatalf("ML-DSA config inferred as %T instead of Core-Geth", config)
			}
			if got := config.GetMLDSAPrecompileTransition(); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("activation lost while decoding: got %v, want %v", got, test.want)
			}
			encoded, err := json.Marshal(config)
			if err != nil {
				t.Fatal(err)
			}
			roundtrip, err := UnmarshalChainConfigurator(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if got := roundtrip.GetMLDSAPrecompileTransition(); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("activation lost in JSON round trip: got %v, want %v", got, test.want)
			}
		})
	}
}

func TestUnmarshalRejectsIncompatibleMLDSA(t *testing.T) {
	for _, input := range []string{
		`{"chainId":13370,"mldsaPrecompileBlock":0,"homesteadBlock":0}`,
		`{"chainId":13370,"mldsaPrecompileBlock":0,"homesteadBlock":null}`,
		`{"chainId":13370,"mldsaPrecompileBlock":0,"byzantiumBlock":0}`,
		`{"chainId":13370,"mldsaPrecompileBlock":10,"cancunTime":10}`,
		`{"chainId":13370,"mldsaPrecompileBlock":0,"eip158Block":0}`,
		`{"chainId":13370,"mldsaPrecompileBlock":null,"daoForkSupport":false}`,
		`{"config":{"chainId":13370,"mldsaPrecompileBlock":0,"cancunTime":10}}`,
		`{"chainId":13370,"mldsaPrecompileBlock":"10"}`,
	} {
		if _, err := UnmarshalChainConfigurator([]byte(input)); err == nil {
			t.Fatalf("incompatible or malformed ML-DSA configuration was accepted: %s", input)
		}
	}
}

func TestUnmarshalEthereumWithoutMLDSA(t *testing.T) {
	config, err := UnmarshalChainConfigurator([]byte(`{"chainId":13370,"homesteadBlock":0,"byzantiumBlock":0,"cancunTime":10}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := config.(*goethereum.ChainConfig); !ok {
		t.Fatalf("ordinary Ethereum input inferred as %T", config)
	}
	if config.GetMLDSAPrecompileTransition() != nil {
		t.Fatal("ordinary Ethereum configuration enables ML-DSA")
	}
}
