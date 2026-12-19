package generic

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/goethereum"
)

func TestUnmarshalChainConfigurator(t *testing.T) {
	cases := []struct {
		file  string
		wantT interface{}
	}{
		{
			filepath.Join("..", "testdata", "geth_foundation.json"),
			&goethereum.ChainConfig{},
		},
		{
			filepath.Join("..", "testdata", "coregeth_foundation.json"),
			&coregeth.CoreGethChainConfig{},
		},
	}

	for i, c := range cases {
		b, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := UnmarshalChainConfigurator(b)
		if err != nil {
			t.Fatal(err)
		}
		if reflect.TypeOf(got) != reflect.TypeOf(c.wantT) {
			gotb, _ := json.MarshalIndent(got, "", "    ")
			t.Errorf(`%d / wrong type
want: (%s)
got: (%s)
---
file:
%s
---
result:
%s
`,
				i,
				reflect.TypeOf(c.wantT).String(),
				reflect.TypeOf(got).String(),
				string(b),
				string(gotb),
			)
		}
	}
}

// A genesis file whose config has a fork key of the Ethereum Classic genesis
// format is read in that format, although its chainId alone would select the
// go-ethereum schema. A fork key outside config does not select it.
func TestUnmarshalChainConfiguratorETC(t *testing.T) {
	c, err := UnmarshalChainConfigurator([]byte(`{"config": {"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 0, "dieHardBlock": 0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(*coregeth.CoreGethChainConfig); !ok {
		t.Fatalf("config of type %T, want *coregeth.CoreGethChainConfig", c)
	}
	c, err = UnmarshalChainConfigurator([]byte(`{"difficulty": "0x1", "spiralBlock": 5, "config": {"chainId": 1, "homesteadBlock": 0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(*goethereum.ChainConfig); !ok {
		t.Fatalf("config of type %T, want *goethereum.ChainConfig", c)
	}
}
