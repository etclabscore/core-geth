package coregeth

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/vars"
)

// nolint:unused
var testConfig = &CoreGethChainConfig{
	NetworkID:  1,
	Ethash:     new(ctypes.EthashConfig),
	ChainID:    big.NewInt(61),
	EIP2FBlock: big.NewInt(1150000),
	EIP7FBlock: big.NewInt(1150000),
	// DAOForkBlock:        big.NewInt(1920000),
	EIP150Block:        big.NewInt(2500000),
	EIP155Block:        big.NewInt(3000000),
	EIP160FBlock:       big.NewInt(3000000),
	EIP161FBlock:       big.NewInt(8772000),
	EIP170FBlock:       big.NewInt(8772000),
	EIP100FBlock:       big.NewInt(8772000),
	EIP140FBlock:       big.NewInt(8772000),
	EIP198FBlock:       big.NewInt(8772000),
	EIP211FBlock:       big.NewInt(8772000),
	EIP212FBlock:       big.NewInt(8772000),
	EIP213FBlock:       big.NewInt(8772000),
	EIP214FBlock:       big.NewInt(8772000),
	EIP658FBlock:       big.NewInt(8772000),
	EIP145FBlock:       big.NewInt(9573000),
	EIP1014FBlock:      big.NewInt(9573000),
	EIP1052FBlock:      big.NewInt(9573000),
	EIP1283FBlock:      nil,
	PetersburgBlock:    nil, // Un1283
	EIP2200FBlock:      nil, // RePetersburg (== re-1283)
	DisposalBlock:      big.NewInt(5900000),
	ECIP1017FBlock:     big.NewInt(5000000),
	ECIP1017EraRounds:  big.NewInt(5000000),
	ECIP1010PauseBlock: big.NewInt(3000000),
	ECIP1010Length:     big.NewInt(2000000),
	RequireBlockHashes: map[uint64]common.Hash{
		2500000: common.HexToHash("0xca12c63534f565899681965528d536c52cb05b7c48e269c2a6cb77ad864d878a"),
	},
}

func TestCoreGethChainConfig_String(t *testing.T) {
	t.Skip("(noop) development use only")
	t.Log(testConfig.String())
}

func TestCoreGethChainConfig_ECBP1100Deactivate(t *testing.T) {
	var _testConfig = &CoreGethChainConfig{}
	*_testConfig = *testConfig

	activate := uint64(100)
	deactivate := uint64(200)
	_testConfig.SetECBP1100Transition(&activate)
	_testConfig.SetECBP1100DeactivateTransition(&deactivate)

	n := uint64(10)
	bigN := new(big.Int).SetUint64(n)
	if _testConfig.IsEnabled(_testConfig.GetECBP1100Transition, bigN) {
		t.Errorf("ECBP1100 should be not yet be activated at block %d", n)
	}

	n = uint64(100)
	bigN = new(big.Int).SetUint64(n)
	if !_testConfig.IsEnabled(_testConfig.GetECBP1100Transition, bigN) {
		t.Errorf("ECBP1100 should be activated at block %d", n)
	}

	n = uint64(110)
	bigN = new(big.Int).SetUint64(n)
	if !_testConfig.IsEnabled(_testConfig.GetECBP1100Transition, bigN) {
		t.Errorf("ECBP1100 should be activated at block %d", n)
	}

	n = uint64(200)
	bigN = new(big.Int).SetUint64(n)
	if _testConfig.IsEnabled(_testConfig.GetECBP1100Transition, bigN) {
		t.Errorf("ECBP1100 should be deactivated at block %d", n)
	}

	n = uint64(210)
	bigN = new(big.Int).SetUint64(n)
	if _testConfig.IsEnabled(_testConfig.GetECBP1100Transition, bigN) {
		t.Errorf("ECBP1100 should be deactivated at block %d", n)
	}
}

// TestStringFeeMarket checks that the startup banner prints the EIP-1559 fee
// market parameters when EIP-1559 is configured, and only then.
func TestStringFeeMarket(t *testing.T) {
	zero, one := uint64(0), uint64(1)
	c := &CoreGethChainConfig{
		ChainID:                     big.NewInt(61),
		EIP1559FBlock:               big.NewInt(100),
		EIP1559ElasticityMultiplier: &one,
		EIP1559InitialBaseFee:       &zero,
	}
	s := c.String()
	for _, want := range []string{"EIP1559ElasticityMultiplier: 1 ", "EIP1559InitialBaseFee: 0 "} {
		if !strings.Contains(s, want) {
			t.Errorf("banner %q does not contain %q", s, want)
		}
	}
	c = &CoreGethChainConfig{EIP1559FBlock: big.NewInt(100)}
	s = c.String()
	for _, want := range []string{"EIP1559ElasticityMultiplier: 2 ", "EIP1559InitialBaseFee: 1000000000 "} {
		if !strings.Contains(s, want) {
			t.Errorf("default banner %q does not contain %q", s, want)
		}
	}
	c = &CoreGethChainConfig{ChainID: big.NewInt(61)}
	if s := c.String(); strings.Contains(s, "EIP1559") {
		t.Errorf("banner without EIP-1559 %q mentions it", s)
	}
}

// TestSetElasticityMultiplierRange checks that the setter takes the same
// range core.SetupGenesisBlock accepts, [1, vars.MinGasLimit].
func TestSetElasticityMultiplierRange(t *testing.T) {
	for _, tc := range []struct {
		n  uint64
		ok bool
	}{
		{0, false},
		{1, true},
		{vars.MinGasLimit, true},
		{vars.MinGasLimit + 1, false},
	} {
		c := &CoreGethChainConfig{}
		err := c.SetElasticityMultiplier(tc.n)
		if tc.ok && err != nil {
			t.Errorf("n=%d: unexpected error %v", tc.n, err)
		}
		if !tc.ok && !ctypes.IsFatalUnsupportedErr(err) {
			t.Errorf("n=%d: want fatal error, have %v", tc.n, err)
		}
		if tc.ok && c.GetElasticityMultiplier() != tc.n {
			t.Errorf("n=%d: stored %d", tc.n, c.GetElasticityMultiplier())
		}
	}
}
