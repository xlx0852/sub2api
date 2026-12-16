//go:build unit

package service

import ()

// TestFilterCodexInput_StripsMessageItemID_WhenPreservingReferences
// verifies that message items with a non-msg id (e.g. item_*) have their id
// stripped even when PreserveReferences is true. OpenAI upstream requires
// message ids to begin with "msg" and rejects item_* with 400:

// TestFilterCodexInput_KeepsMsgID_WhenPreservingReferences
// verifies that message items with a valid msg* id are kept when

// TestFilterCodexInput_StripsMessageIDWhenNotPreservingReferences ensures the

// TestFilterCodexInput_MessageIDStripDoesNotMutateInput ensures the original

// TestFilterCodexInput_MessageStripKeepsFunctionCallBehavior guards against a
