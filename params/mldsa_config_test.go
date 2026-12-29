package params

import (
	"testing"

	"github.com/ethereum/go-ethereum/params/types/coregeth"
)

func TestMLDSADisabledOnPublicNetworks(t *testing.T) {
	for name, config := range map[string]*coregeth.CoreGethChainConfig{
		"Classic": ClassicChainConfig,
		"Mordor":  MordorChainConfig,
		"MintMe":  MintMeChainConfig,
	} {
		if activation := config.GetMLDSAPrecompileTransition(); activation != nil {
			t.Errorf("%s unexpectedly enables ML-DSA at block %d", name, *activation)
		}
	}
}
