package ethapi

import (
	"context"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/params/vars"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/ethereum/go-ethereum/tests"
	"github.com/holiman/uint256"
)

func TestCall_CG(t *testing.T) {
	t.Parallel()
	// Initialize test accounts
	var (
		accounts = newAccounts(3)
		genesis  = &genesisT.Genesis{
			Config: params.TestChainConfig, // ! Use pre-MERGED chain config.
			Alloc: genesisT.GenesisAlloc{
				accounts[0].addr: {Balance: big.NewInt(vars.Ether)},
				accounts[1].addr: {Balance: big.NewInt(vars.Ether)},
				accounts[2].addr: {Balance: big.NewInt(vars.Ether)},
			},
		}
		genBlocks = 10
		signer    = types.HomesteadSigner{}
	)
	api := NewBlockChainAPI(newTestBackend(t, genBlocks, genesis, beacon.New(ethash.NewFaker()), func(i int, b *core.BlockGen) {
		// Transfer from account[0] to account[1]
		//    value: 1000 wei
		//    fee:   0 wei
		tx, _ := types.SignTx(types.NewTx(&types.LegacyTx{Nonce: uint64(i), To: &accounts[1].addr, Value: big.NewInt(1000), Gas: vars.TxGas, GasPrice: b.BaseFee(), Data: nil}), signer, accounts[0].key)
		b.AddTx(tx)
		if genesis.GetEthashTerminalTotalDifficultyPassed() {
			b.SetPoS()
		}
	}))
	randomAccounts := newAccounts(3)
	var testSuite = []struct {
		blockNumber    rpc.BlockNumber
		overrides      StateOverride
		call           TransactionArgs
		blockOverrides BlockOverrides
		expectErr      error
		want           string
	}{
		// transfer on genesis
		{
			blockNumber: rpc.BlockNumber(0),
			call: TransactionArgs{
				From:  &accounts[0].addr,
				To:    &accounts[1].addr,
				Value: (*hexutil.Big)(big.NewInt(1000)),
			},
			expectErr: nil,
			want:      "0x",
		},
		// transfer on the head
		{
			blockNumber: rpc.BlockNumber(genBlocks),
			call: TransactionArgs{
				From:  &accounts[0].addr,
				To:    &accounts[1].addr,
				Value: (*hexutil.Big)(big.NewInt(1000)),
			},
			expectErr: nil,
			want:      "0x",
		},
		// transfer on a non-existent block, error expects
		{
			blockNumber: rpc.BlockNumber(genBlocks + 1),
			call: TransactionArgs{
				From:  &accounts[0].addr,
				To:    &accounts[1].addr,
				Value: (*hexutil.Big)(big.NewInt(1000)),
			},
			expectErr: errors.New("header not found"),
		},
		// transfer on the latest block
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From:  &accounts[0].addr,
				To:    &accounts[1].addr,
				Value: (*hexutil.Big)(big.NewInt(1000)),
			},
			expectErr: nil,
			want:      "0x",
		},
		// Call which can only succeed if state is state overridden
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From:  &randomAccounts[0].addr,
				To:    &randomAccounts[1].addr,
				Value: (*hexutil.Big)(big.NewInt(1000)),
			},
			overrides: StateOverride{
				randomAccounts[0].addr: OverrideAccount{Balance: newRPCBalance(new(big.Int).Mul(big.NewInt(1), big.NewInt(vars.Ether)))},
			},
			want: "0x",
		},
		// Invalid call without state overriding
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From:  &randomAccounts[0].addr,
				To:    &randomAccounts[1].addr,
				Value: (*hexutil.Big)(big.NewInt(1000)),
			},
			expectErr: core.ErrInsufficientFunds,
		},
		// Successful simple contract call
		//
		// // SPDX-License-Identifier: GPL-3.0
		//
		//  pragma solidity >=0.7.0 <0.8.0;
		//
		//  /**
		//   * @title Storage
		//   * @dev Store & retrieve value in a variable
		//   */
		//  contract Storage {
		//      uint256 public number;
		//      constructor() {
		//          number = block.number;
		//      }
		//  }
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From: &randomAccounts[0].addr,
				To:   &randomAccounts[2].addr,
				Data: hex2Bytes("8381f58a"), // call number()
			},
			overrides: StateOverride{
				randomAccounts[2].addr: OverrideAccount{
					Code:      hex2Bytes("6080604052348015600f57600080fd5b506004361060285760003560e01c80638381f58a14602d575b600080fd5b60336049565b6040518082815260200191505060405180910390f35b6000548156fea2646970667358221220eab35ffa6ab2adfe380772a48b8ba78e82a1b820a18fcb6f59aa4efb20a5f60064736f6c63430007040033"),
					StateDiff: &map[common.Hash]common.Hash{{}: common.BigToHash(big.NewInt(123))},
				},
			},
			want: "0x000000000000000000000000000000000000000000000000000000000000007b",
		},
		// Block overrides should work
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From: &accounts[1].addr,
				Input: &hexutil.Bytes{
					0x43,             // NUMBER
					0x60, 0x00, 0x52, // MSTORE offset 0
					0x60, 0x20, 0x60, 0x00, 0xf3,
				},
			},
			blockOverrides: BlockOverrides{Number: (*hexutil.Big)(big.NewInt(11))},
			want:           "0x000000000000000000000000000000000000000000000000000000000000000b",
		},
		// Invalid blob tx
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From:       &accounts[1].addr,
				Input:      &hexutil.Bytes{0x00},
				BlobHashes: []common.Hash{},
			},
			expectErr: core.ErrBlobTxCreate,
		},
		// BLOBHASH opcode
		{
			blockNumber: rpc.LatestBlockNumber,
			call: TransactionArgs{
				From:       &accounts[1].addr,
				To:         &randomAccounts[2].addr,
				BlobHashes: []common.Hash{common.Hash{0x01, 0x22}},
				BlobFeeCap: (*hexutil.Big)(big.NewInt(1)),
			},
			overrides: StateOverride{
				randomAccounts[2].addr: {
					Code: hex2Bytes("60004960005260206000f3"),
				},
			},
			// core-geth: The test config here is TestChainConfig, which has does not configure forks beyond
			// the Merge (MergedTestChainConfig does, though).
			// So EIP-4844 is off and preCheck rejects the blob hashes (#35588).
			// want: "0x0122000000000000000000000000000000000000000000000000000000000000",
			expectErr: core.ErrTxTypeNotSupported,
		},
	}
	for i, tc := range testSuite {
		result, err := api.Call(context.Background(), tc.call, &rpc.BlockNumberOrHash{BlockNumber: &tc.blockNumber}, &tc.overrides, &tc.blockOverrides)
		if tc.expectErr != nil {
			if err == nil {
				t.Errorf("test %d: want error %v, have nothing", i, tc.expectErr)
				continue
			}
			if !errors.Is(err, tc.expectErr) {
				// Second try
				if !reflect.DeepEqual(err, tc.expectErr) {
					t.Errorf("test %d: error mismatch, want %v, have %v", i, tc.expectErr, err)
				}
			}
			continue
		}
		if err != nil {
			t.Errorf("test %d: want no error, have %v", i, err)
			continue
		}
		if !reflect.DeepEqual(result.String(), tc.want) {
			t.Errorf("test %d, result mismatch, have\n%v\n, want\n%v\n", i, result.String(), tc.want)
		}
	}
}

// TestSetCodeCall_CG runs eth_call and eth_estimateGas with an authorizationList
// on the ETC_Wasp configuration, where EIP-7702 is activated by block number.
func TestSetCodeCall_CG(t *testing.T) {
	t.Parallel()
	var (
		accounts = newAccounts(2)
		sender   = accounts[0]
		auth     = accounts[1]
		// The delegate returns 42.
		delegate = common.HexToAddress("0x000000000000000000000000000000000000bbbb")
		code     = []byte{
			byte(vm.PUSH1), 0x2a, byte(vm.PUSH1), 0, byte(vm.MSTORE),
			byte(vm.PUSH1), 32, byte(vm.PUSH1), 0, byte(vm.RETURN),
		}
		latest = rpc.BlockNumberOrHashWithNumber(rpc.LatestBlockNumber)
	)
	newAPI := func(config *coregeth.CoreGethChainConfig) *BlockChainAPI {
		genesis := &genesisT.Genesis{
			Config: config,
			Alloc: genesisT.GenesisAlloc{
				sender.addr: {Balance: big.NewInt(vars.Ether)},
				delegate:    {Code: code},
			},
		}
		return NewBlockChainAPI(newTestBackend(t, 1, genesis, ethash.NewFaker(), func(i int, b *core.BlockGen) {}))
	}
	config := *tests.Forks["ETC_Wasp"].(*coregeth.CoreGethChainConfig)
	signed, err := types.SignSetCode(auth.key, types.SetCodeAuthorization{
		ChainID: *uint256.MustFromBig(config.GetChainID()),
		Address: delegate,
		Nonce:   0,
	})
	if err != nil {
		t.Fatal(err)
	}
	plain := TransactionArgs{From: &sender.addr, To: &auth.addr}
	withAuth := TransactionArgs{From: &sender.addr, To: &auth.addr, AuthorizationList: []types.SetCodeAuthorization{signed}}

	api := newAPI(&config)
	ret, err := api.Call(context.Background(), withAuth, &latest, nil, nil)
	if err != nil {
		t.Fatalf("eth_call: %v", err)
	}
	if want := common.LeftPadBytes([]byte{0x2a}, 32); !reflect.DeepEqual([]byte(ret), want) {
		t.Fatalf("eth_call: have %x, want %x", ret, want)
	}
	if ret, err := api.Call(context.Background(), plain, &latest, nil, nil); err != nil || len(ret) != 0 {
		t.Fatalf("eth_call without authorizations: have %x, %v", ret, err)
	}
	gas, err := api.EstimateGas(context.Background(), withAuth, &latest, nil)
	if err != nil {
		t.Fatalf("eth_estimateGas: %v", err)
	}
	if min := vars.TxGas + vars.CallNewAccountGas; uint64(gas) <= min {
		t.Fatalf("eth_estimateGas: have %d, want more than %d", gas, min)
	}

	// Without EIP-7702 the authorization list is rejected.
	config.EIP7702FBlock = nil
	api = newAPI(&config)
	if _, err := api.Call(context.Background(), withAuth, &latest, nil, nil); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Fatalf("eth_call without EIP-7702: have %v, want %v", err, core.ErrTxTypeNotSupported)
	}
	if _, err := api.EstimateGas(context.Background(), withAuth, &latest, nil); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Fatalf("eth_estimateGas without EIP-7702: have %v, want %v", err, core.ErrTxTypeNotSupported)
	}
}

// TestPersonalSignSetCodeArgs_CG checks that personal_signTransaction validates
// set code transaction arguments before it builds the transaction, instead of
// crashing on a missing "to" or EIP-1559 fees.
func TestPersonalSignSetCodeArgs_CG(t *testing.T) {
	t.Parallel()
	config := *tests.Forks["ETC_Wasp"].(*coregeth.CoreGethChainConfig)
	genesis := &genesisT.Genesis{Config: &config, Alloc: genesisT.GenesisAlloc{}}
	b := newTestBackend(t, 1, genesis, ethash.NewFaker(), func(i int, b *core.BlockGen) {})
	api := NewPersonalAccountAPI(b, new(AddrLocker))
	var (
		to    = common.Address{0x01}
		gas   = hexutil.Uint64(100000)
		nonce = hexutil.Uint64(0)
		fee   = (*hexutil.Big)(big.NewInt(1))
		input = hexutil.Bytes{0x01}
		auth  = []types.SetCodeAuthorization{{Address: common.Address{0xbb}}}
	)
	for _, tc := range []struct {
		name string
		args TransactionArgs
		want string
	}{
		{"no to", TransactionArgs{From: &b.acc.Address, Gas: &gas, Nonce: &nonce, MaxFeePerGas: fee, MaxPriorityFeePerGas: fee, Input: &input, AuthorizationList: auth},
			`"to" field is missing`},
		{"gas price", TransactionArgs{From: &b.acc.Address, To: &to, Gas: &gas, Nonce: &nonce, GasPrice: fee, AuthorizationList: auth},
			"both gasPrice and authorizationList specified"},
	} {
		if _, err := api.SignTransaction(context.Background(), tc.args, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: have %v, want an error containing %q", tc.name, err, tc.want)
		}
	}
}

// TestSetFeeDefaultsSetCodePreLondon_CG checks that an authorization list is
// rejected before EIP-1559, instead of producing a set code transaction
// without fees.
func TestSetFeeDefaultsSetCodePreLondon_CG(t *testing.T) {
	b := newBackendMock()
	if err := b.setFork("legacy"); err != nil {
		t.Fatal(err)
	}
	args := &TransactionArgs{AuthorizationList: []types.SetCodeAuthorization{{Address: common.Address{0xbb}}}}
	want := "authorizationList is not valid before London is active"
	if err := args.setFeeDefaults(context.Background(), b); err == nil || err.Error() != want {
		t.Fatalf("have %v, want %q", err, want)
	}
}

// TestSetFeeDefaultsZeroBaseFee_CG checks that zero fees are accepted when the
// next base fee is 0, as on ETC Wasp, and still refused when it is not.
func TestSetFeeDefaultsZeroBaseFee_CG(t *testing.T) {
	zero := (*hexutil.Big)(big.NewInt(0))
	wasp := &backendMock{
		current: &types.Header{Number: big.NewInt(10), GasLimit: 8_000_000, GasUsed: 8_000_000, BaseFee: new(big.Int)},
		config:  tests.Forks["ETC_Wasp"],
	}
	london := newBackendMock()
	if err := london.setFork("london"); err != nil {
		t.Fatal(err)
	}
	// Wasp scheduled at block 12: before it, CalcBaseFee already returns the
	// initial base fee of 0, but the next block is not an EIP-1559 block yet.
	scheduled := *tests.Forks["ETC_Wasp"].(*coregeth.CoreGethChainConfig)
	scheduled.EIP1559FBlock = big.NewInt(12)
	preWasp := &backendMock{current: &types.Header{Number: big.NewInt(10), GasLimit: 8_000_000}, config: &scheduled}
	lastPreWasp := &backendMock{current: &types.Header{Number: big.NewInt(11), GasLimit: 8_000_000}, config: &scheduled}
	for _, tc := range []struct {
		name string
		b    *backendMock
		args TransactionArgs
		want string
	}{
		{"gas price, zero base fee", wasp, TransactionArgs{GasPrice: zero}, ""},
		{"1559 fees, zero base fee", wasp, TransactionArgs{MaxFeePerGas: zero, MaxPriorityFeePerGas: zero}, ""},
		{"gas price, positive base fee", london, TransactionArgs{GasPrice: zero}, "gasPrice must be non-zero after london fork"},
		{"1559 fees, positive base fee", london, TransactionArgs{MaxFeePerGas: zero, MaxPriorityFeePerGas: zero}, "maxFeePerGas must be non-zero"},
		{"1559 fees, two blocks before Wasp", preWasp, TransactionArgs{MaxFeePerGas: zero, MaxPriorityFeePerGas: zero}, "maxFeePerGas must be non-zero"},
		{"1559 fees, block before Wasp", lastPreWasp, TransactionArgs{MaxFeePerGas: zero, MaxPriorityFeePerGas: zero}, ""},
	} {
		err := tc.args.setFeeDefaults(context.Background(), tc.b)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: unexpected error: %v", tc.name, err)
			}
			continue
		}
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: have %v, want %q", tc.name, err, tc.want)
		}
	}
}
