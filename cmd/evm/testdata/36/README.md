Three signed transactions, used by the `t9n` (transaction validation) tests:

1. A legacy transaction with a gas limit of 5000000000.
2. A set code (EIP-7702) transaction with an empty authorization list.
3. A set code transaction with one valid authorization, as a control.

Transaction 2 is rejected by block execution, so the validator must report
an error for it. `exp.json` is the expected output on `ETC_Wasp`, which has
no transaction gas limit cap (EIP-7825), so transaction 1 is valid there.
