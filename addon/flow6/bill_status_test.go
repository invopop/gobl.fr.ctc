package flow6

import (
	"fmt"
	"testing"

	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/catalogues/iso"
	"github.com/invopop/gobl/catalogues/untdid"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Helpers --------------------------------------------------------------

// statusSupplierParty returns a French supplier party with a SIREN
// identity, an inbox satisfying BR-FR-CDV-08, and an SE role.
func statusSupplierParty() *org.Party {
	return &org.Party{
		Name: "VENDEUR SARL",
		Identities: []*org.Identity{
			{
				Code: "356000000",
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					iso.ExtKeySchemeID: identitySchemeIDSIREN,
				}),
			},
		},
		Inboxes: []*org.Inbox{{Scheme: "0225", Code: "356000000_PEP"}},
		Ext:     tax.MakeExtensions().Set(ExtKeyRole, RoleSeller),
	}
}

func statusCustomerParty() *org.Party {
	return &org.Party{
		Name: "ACHETEUR",
		Identities: []*org.Identity{{
			Code: "200000008",
			Ext:  tax.MakeExtensions().Set(iso.ExtKeySchemeID, identitySchemeIDSIREN),
		}},
		Inboxes: []*org.Inbox{{Scheme: "0225", Code: "200000008_PEP"}},
		Ext:     tax.MakeExtensions().Set(ExtKeyRole, RoleBuyer),
	}
}

func testStatus(t *testing.T) *bill.Status {
	t.Helper()
	issued := cal.MakeDate(2026, 2, 1)
	return &bill.Status{
		Regime:    tax.WithRegime("FR"),
		Addons:    tax.WithAddons(V1),
		IssueDate: cal.MakeDate(2026, 2, 2),
		Code:      "STA-2026-0001",
		Supplier:  statusSupplierParty(),
		Customer:  statusCustomerParty(),
		Lines: []*bill.StatusLine{
			{
				Key:  bill.StatusLineAccepted,
				Date: &issued,
				Doc: &org.DocumentRef{
					Ext:       tax.ExtensionsOf(cbc.CodeMap{untdid.ExtKeyDocumentType: "380"}),
					Code:      "INV-2026-001",
					IssueDate: &issued,
				},
			},
		},
	}
}

// --- bill.Status validation ----------------------------------------------

func TestStatusHappyPath(t *testing.T) {
	st := testStatus(t)
	runNormalize(t, st)
	require.NoError(t, rules.Validate(st))
	assert.Equal(t, bill.StatusTypeResponse, st.Type)
}

// BR-FR-CDV-03: a CDV must carry a document identifier in Code. gobl.cii falls
// back to Series for the document id, but flow6 requires Code outright.
func TestStatusRequiresCode(t *testing.T) {
	t.Run("missing code is rejected", func(t *testing.T) {
		st := testStatus(t)
		st.Code = ""
		runNormalize(t, st)
		assert.ErrorContains(t, rules.Validate(st), "document identifier")
	})
	t.Run("series does not substitute for code", func(t *testing.T) {
		st := testStatus(t)
		st.Code = ""
		st.Series = "CDV-2026"
		runNormalize(t, st)
		assert.ErrorContains(t, rules.Validate(st), "document identifier")
	})
}

func TestStatusRejectsSTCIdentityScheme(t *testing.T) {
	st := testStatus(t)
	// Add an STC (0231) identity on the supplier — admissible on a
	// Flow 2 invoice but not on a Flow 6 CDV.
	st.Supplier.Identities = append(st.Supplier.Identities, &org.Identity{
		Code: "12345678",
		Ext: tax.ExtensionsOf(cbc.CodeMap{
			iso.ExtKeySchemeID: "0231",
		}),
	})
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "Flow 6 allowed schemes")
}

func TestStatusRejectsSystemType(t *testing.T) {
	st := testStatus(t)
	runNormalize(t, st)
	st.Type = bill.StatusTypeSystem
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "type must be one of")
}

func TestStatusSupplierSIRENRequired(t *testing.T) {
	st := testStatus(t)
	st.Supplier.Identities = nil
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "SIREN")
}

func TestStatusKeyFilledFromStatusCodeExt(t *testing.T) {
	st := testStatus(t)
	st.Type = ""
	st.Lines[0].Key = ""
	st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, "205")
	runNormalize(t, st)
	require.NoError(t, rules.Validate(st))
	assert.Equal(t, bill.StatusLineAccepted, st.Lines[0].Key)
	assert.Equal(t, bill.StatusTypeResponse, st.Type)
}

func TestStatus209IsSupplierSideUpdate(t *testing.T) {
	// 209 (Complétée) — the supplier completing a suspended invoice —
	// rides (update, completed) so the envelope's From/To auto-derivation
	// points From at the supplier; 203 keeps (response, other).
	t.Run("ext 209 derives (update, completed)", func(t *testing.T) {
		st := testStatus(t)
		st.Type = ""
		st.Lines[0].Key = ""
		st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, "209")
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
		assert.Equal(t, bill.StatusTypeUpdate, st.Type)
		assert.Equal(t, StatusLineCompleted, st.Lines[0].Key)
	})

	t.Run("(update, completed) derives ext 209", func(t *testing.T) {
		st := testStatus(t)
		st.Type = bill.StatusTypeUpdate
		st.Lines[0].Key = StatusLineCompleted
		st.Lines[0].Ext = tax.Extensions{}
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
		assert.Equal(t, cbc.Code("209"), st.Lines[0].Ext.Get(ExtKeyStatus))
	})

	t.Run("(update, other) with no ext still derives 209, as completed", func(t *testing.T) {
		st := testStatus(t)
		st.Type = bill.StatusTypeUpdate
		st.Lines[0].Key = bill.StatusLineOther
		st.Lines[0].Ext = tax.Extensions{}
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
		assert.Equal(t, cbc.Code("209"), st.Lines[0].Ext.Get(ExtKeyStatus))
		assert.Equal(t, StatusLineCompleted, st.Lines[0].Key)
	})

	t.Run("ext 203 keeps (response, other)", func(t *testing.T) {
		st := testStatus(t)
		st.Type = ""
		st.Lines[0].Key = ""
		st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, "203")
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
		assert.Equal(t, bill.StatusTypeResponse, st.Type)
		assert.Equal(t, bill.StatusLineOther, st.Lines[0].Key)
	})
}

func TestStatusTypeMismatchRejected(t *testing.T) {
	st := testStatus(t)
	runNormalize(t, st)
	st.Type = bill.StatusTypeUpdate // accepted is a response code
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "consistent with status type 'update'")
}

func TestStatusRejectsMultipleLines(t *testing.T) {
	st := testStatus(t)
	issued := cal.MakeDate(2026, 2, 1)
	st.Lines = append(st.Lines, &bill.StatusLine{
		Key:  bill.StatusLineAccepted,
		Date: &issued,
		Doc: &org.DocumentRef{
			Code:      "INV-2026-002",
			IssueDate: &issued,
		},
	})
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "status lines must contain exactly one entry")
}

func TestStatusRejectsZeroLines(t *testing.T) {
	st := testStatus(t)
	st.Lines = nil
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "status lines must contain exactly one entry")
}

// --- StatusLine validation -----------------------------------------------

func TestStatusLineUnknownKeyRejected(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Key = cbc.Key("made-up")
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "recognised Flow 6 event")
}

func TestStatusLineEmptyKeyRejected(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Key = ""
	err := rules.Validate(st)
	assert.Error(t, err)
}

func TestStatusLineDocCodeRequired(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Doc.Code = ""
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "status line doc code is required")
}

func TestStatusLineDocIssueDateRequired(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Doc.IssueDate = nil
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "status line doc issue_date is required")
}

// MDT-91: the referenced doc must carry the untdid-document-type extension
// with a valid invoice type code. Clearing both the ext and the legacy Type
// (so nothing is migrated) must fail validation.
func TestStatusLineDocTypeRequired(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Doc.Ext = tax.Extensions{}
	st.Lines[0].Doc.Type = ""
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "untdid-document-type")
}

// --- BR-FR-CDV-15: reason required on rejection-like statuses -----------

func TestStatusRejectedRequiresReason(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Key = bill.StatusLineRejected
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "reasons require at least one entry")
}

func TestStatusSuspendedRequiresReason(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Key = bill.StatusLineQuerying
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "reasons require at least one entry")
}

func TestStatusErrorRequiresReason(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Key = bill.StatusLineError
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "reasons require at least one entry")
}

func TestStatusAcceptedDoesNotRequireReason(t *testing.T) {
	st := testStatus(t)
	runNormalize(t, st)
	require.NoError(t, rules.Validate(st))
}

// --- BR-FR-CDV-CL-09: DEST_INC on statuses 207 and 213 -------------------

func TestStatus207AcceptsDestIncReason(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Ext = tax.ExtensionsOf(cbc.CodeMap{ExtKeyStatus: "207"})
	st.Lines[0].Reasons = []*bill.Reason{
		{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "DEST_INC"})},
	}
	runNormalize(t, st)
	assert.NoError(t, rules.Validate(st))
}

func TestStatus207RejectsCodeNotInAllowList(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Ext = tax.ExtensionsOf(cbc.CodeMap{ExtKeyStatus: "207"})
	st.Lines[0].Reasons = []*bill.Reason{
		// Valid CDAR code, but belongs to status 208.
		{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "JUSTIF_ABS"})},
	}
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "status code 207")
}

func TestStatus213AcceptsDestIncReason(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Ext = tax.ExtensionsOf(cbc.CodeMap{ExtKeyStatus: "213"})
	st.Lines[0].Reasons = []*bill.Reason{
		{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "DEST_INC"})},
	}
	runNormalize(t, st)
	assert.NoError(t, rules.Validate(st))
}

func TestStatus213RejectsCodeNotInAllowList(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Ext = tax.ExtensionsOf(cbc.CodeMap{ExtKeyStatus: "213"})
	st.Lines[0].Reasons = []*bill.Reason{
		// Valid CDAR code, but not allowed on 213.
		{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "QTE_ERR"})},
	}
	runNormalize(t, st)
	err := rules.Validate(st)
	assert.ErrorContains(t, err, "status code 213")
}

// --- bill.Reason validation + normalization ------------------------------

func TestReasonNormalizerFillsKeyFromExt(t *testing.T) {
	r := &bill.Reason{
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "QTE_ERR"}),
	}
	runNormalize(t, r)
	assert.Equal(t, bill.ReasonKeyQuantity, r.Key)
}

// TestReasonKeyFromEachReasonCode exercises prepareReasonKey across
// every CDAR ReasonCode bucket (one representative code each), so the
// reverse mapping and the matching forward bucket are both covered.
func TestReasonKeyFromEachReasonCode(t *testing.T) {
	cases := map[cbc.Code]cbc.Key{
		"COORD_BANC_ERR": bill.ReasonKeyFinanceTerms,
		"AUTRE":          bill.ReasonKeyOther,
		"NON_CONFORME":   bill.ReasonKeyLegal,
		"DOUBLON":        bill.ReasonKeyNotRecognized,
		"DEST_INC":       bill.ReasonKeyUnknownReceiver,
		"CMD_ERR":        bill.ReasonKeyReferences,
		"PU_ERR":         bill.ReasonKeyPrices,
		"QTE_ERR":        bill.ReasonKeyQuantity,
		"ART_ERR":        bill.ReasonKeyItems,
		"MODPAI_ERR":     bill.ReasonKeyPaymentTerms,
		"QUALITE_ERR":    bill.ReasonKeyQuality,
		"LIVR_INCOMP":    bill.ReasonKeyDelivery,
	}
	for code, want := range cases {
		t.Run(string(code), func(t *testing.T) {
			r := &bill.Reason{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: code})}
			runNormalize(t, r)
			assert.Equal(t, want, r.Key)
		})
	}
}

func TestReasonNormalizerFillsExtFromKey(t *testing.T) {
	r := &bill.Reason{Key: bill.ReasonKeyItems}
	runNormalize(t, r)
	assert.Equal(t, "ART_ERR", r.Ext.Get(ExtKeyReason).String())
}

func TestReasonNormalizerLeavesBothWhenSet(t *testing.T) {
	r := &bill.Reason{
		Key: bill.ReasonKeyItems,
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "ART_ERR"}),
	}
	runNormalize(t, r)
	assert.Equal(t, bill.ReasonKeyItems, r.Key)
	assert.Equal(t, "ART_ERR", r.Ext.Get(ExtKeyReason).String())
}

func TestReasonNormalizerLeavesUnknownExtAlone(t *testing.T) {
	r := &bill.Reason{
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "NOPE"}),
	}
	runNormalize(t, r)
	assert.Equal(t, cbc.Key(""), r.Key)
}

// SetOneOf semantics in the normalizer: a CDAR ReasonCode that does
// not belong to the Reason.Key bucket is replaced with the bucket's
// default rather than failing validation. Mirrors how verifactu
// normalizes inconsistent tax-combo ext values.
func TestReasonNormalizerReplacesInconsistentExt(t *testing.T) {
	r := &bill.Reason{
		Key: bill.ReasonKeyItems,
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "QTE_ERR"}),
	}
	runNormalize(t, r)
	assert.Equal(t, cbc.Code("ART_ERR"), r.Ext.Get(ExtKeyReason))
}

func TestReasonNormalizerReplacesUnknownExt(t *testing.T) {
	r := &bill.Reason{
		Key: bill.ReasonKeyItems,
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "NOPE"}),
	}
	runNormalize(t, r)
	assert.Equal(t, cbc.Code("ART_ERR"), r.Ext.Get(ExtKeyReason))
}

// A caller can pick a non-default code from the bucket and the
// normalizer leaves it alone.
func TestReasonNormalizerPreservesNonDefaultCode(t *testing.T) {
	r := &bill.Reason{
		Key: bill.ReasonKeyPrices,
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: "CALCUL_ERR"}),
	}
	runNormalize(t, r)
	assert.Equal(t, cbc.Code("CALCUL_ERR"), r.Ext.Get(ExtKeyReason))
}

// --- Reason.Ext[fr-ctc-flow6-condition] → CDAR MDT-207 ------------------

// A rejected status with two sibling Reasons — one flagged DIV
// (invalid value), one flagged DVA (expected value) — passes
// validation. The CDAR cardinality (0..1 TypeCode per
// SpecifiedDocumentStatus) is honoured by spreading the two
// characteristics across separate Reasons. The accompanying
// bill.Condition entries are reserved for Peppol cac:Condition-style
// business-rule codes.
// PPF makes the free-text comment (MDT-126) mandatory on 210 (Refusée) and 208
// (Suspendue) and answers 601 without it. No schematron checks it, so this is a
// platform requirement rather than a BR-FR rule.
func TestStatusCommentRequiredOnRefusedAndSuspended(t *testing.T) {
	reason := func(code cbc.Code, desc string) *bill.Reason {
		// no Key: prepareReasonKey derives it from the reason code
		return &bill.Reason{
			Description: desc,
			Ext:         tax.ExtensionsOf(cbc.CodeMap{ExtKeyReason: code}),
		}
	}

	// each status permits its own reason codes (BR-FR-CDV-CL-09)
	for code, reasonCode := range map[cbc.Code]cbc.Code{"210": "TX_TVA_ERR", "208": "JUSTIF_ABS"} {
		t.Run(code.String()+" without a description is rejected", func(t *testing.T) {
			st := testStatus(t)
			st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, code)
			st.Lines[0].Reasons = []*bill.Reason{reason(reasonCode, "")}
			runNormalize(t, st)
			assert.ErrorContains(t, rules.Validate(st), "BILL-STATUS-27")
		})

		t.Run(code.String()+" with a description is accepted", func(t *testing.T) {
			st := testStatus(t)
			st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, code)
			st.Lines[0].Reasons = []*bill.Reason{reason(reasonCode, "Motif du refus")}
			runNormalize(t, st)
			assert.NoError(t, rules.Validate(st))
		})
	}

	t.Run("other statuses are unaffected", func(t *testing.T) {
		st := testStatus(t)
		st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, "207")
		st.Lines[0].Reasons = []*bill.Reason{reason("TX_TVA_ERR", "")}
		runNormalize(t, st)
		assert.NotContains(t, fmt.Sprint(rules.Validate(st)), "BILL-STATUS-27")
	})
}

func TestStatusRejectedSiblingInvalidAndExpected(t *testing.T) {
	st := testStatus(t)
	st.Lines[0].Key = bill.StatusLineRejected
	st.Lines[0].Reasons = []*bill.Reason{
		{
			Key:         bill.ReasonKeyLegal,
			Description: "Taux de TVA incorrect",
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyReason:    "TX_TVA_ERR",
				ExtKeyCondition: ConditionInvalidData,
			}),
		},
		{
			Key:         bill.ReasonKeyLegal,
			Description: "Taux de TVA attendu",
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyReason:    "TX_TVA_ERR",
				ExtKeyCondition: ConditionExpectedData,
			}),
		},
	}
	runNormalize(t, st)
	require.NoError(t, rules.Validate(st))
}

// An unknown fr-ctc-flow6-condition value is rejected by
// tax.ExtensionHasValidCode using the registered Values list.
func TestReasonRejectsUnknownConditionExt(t *testing.T) {
	r := &bill.Reason{
		Key: bill.ReasonKeyLegal,
		Ext: tax.ExtensionsOf(cbc.CodeMap{
			ExtKeyReason:    "TX_TVA_ERR",
			ExtKeyCondition: "BOGUS",
		}),
	}
	err := rules.Validate(r, addonContext())
	assert.ErrorContains(t, err, "fr-ctc-flow6-condition")
}

// Every Status-applicable MDT-207 code is accepted on a bill.Reason.
// The 3 payment-amount markers (MEN / MPA / RAP) are explicitly
// excluded — they live on bill.Payment, not bill.Reason — and the
// rule rejects them; see TestReasonRejectsPaymentConditionCodes.
func TestReasonAcceptsAllStatusConditionCodes(t *testing.T) {
	for _, code := range []cbc.Code{
		ConditionBankDetailsUpdate, ConditionInvalidData,
		ConditionExpectedData, ConditionReplacementData,
		ConditionAmountApprovedHT, ConditionAmountApprovedTTC,
		ConditionAmountRejectedHT, ConditionAmountRejectedTTC,
		ConditionDiscount, ConditionRebate, ConditionReduction,
	} {
		r := &bill.Reason{
			Key: bill.ReasonKeyLegal,
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyReason:    "TX_TVA_ERR",
				ExtKeyCondition: code,
			}),
		}
		assert.NoError(t, rules.Validate(r, addonContext()), "code %s", code)
	}
}

// Payment-related ProcessConditionCodes (211, 212) are rejected on a
// bill.Status — those belong on bill.Payment.
func TestStatusRejectsPaymentProcessCodes(t *testing.T) {
	for _, code := range []cbc.Code{"211", "212"} {
		st := testStatus(t)
		runNormalize(t, st)
		st.Ext = st.Ext.Set(ExtKeyStatus, code)
		err := rules.Validate(st)
		assert.ErrorContains(t, err, "Status-applicable", "code %s", code)
	}
}

// --- fr-ctc-flow6-action (MDT-121 / BR-FR-CDV-CL-10) -------------------

// Action normalizer fills the ext from the Key bucket.
func TestActionNormalizerFillsExtFromKey(t *testing.T) {
	a := &bill.Action{Key: bill.ActionKeyReissue}
	runNormalize(t, a)
	assert.Equal(t, cbc.Code("NIN"), a.Ext.Get(ExtKeyAction))
}

// Action normalizer reverse-maps the Key from the ext (round-trip).
func TestActionNormalizerFillsKeyFromExt(t *testing.T) {
	a := &bill.Action{
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyAction: "CNP"}),
	}
	runNormalize(t, a)
	assert.Equal(t, bill.ActionKeyCreditPartial, a.Key)
	assert.Equal(t, cbc.Code("CNP"), a.Ext.Get(ExtKeyAction))
}

// Every MDT-121 code defined in actionTable is accepted by the rule.
// The normalizer fills the Action.Key from the ext so core
// bill.Action validation (which requires Key) also passes.
func TestActionAcceptsAllMDT121Codes(t *testing.T) {
	for _, code := range []cbc.Code{"NOA", "PIN", "NIN", "CNF", "CNP", "CNA", "OTH"} {
		a := &bill.Action{
			Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyAction: code}),
		}
		runNormalize(t, a)
		assert.NoError(t, rules.Validate(a, addonContext()), "code %s", code)
	}
}

// Unknown action codes are rejected by tax.ExtensionHasValidCode using
// the registered Values list. We pin a valid Key so the failure
// surfaces from the flow6 rule, not the core "action key required".
func TestActionRejectsUnknownCode(t *testing.T) {
	a := &bill.Action{
		Key: bill.ActionKeyOther,
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyAction: "BOGUS"}),
	}
	err := rules.Validate(a, addonContext())
	assert.ErrorContains(t, err, "fr-ctc-flow6-action")
}

// Payment-amount codes (MEN / MPA / RAP) are rejected on a Reason.
func TestReasonRejectsPaymentConditionCodes(t *testing.T) {
	for _, code := range []cbc.Code{
		ConditionAmountReceived, ConditionAmountPaid, ConditionAmountRemaining,
	} {
		r := &bill.Reason{
			Key: bill.ReasonKeyLegal,
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyReason:    "TX_TVA_ERR",
				ExtKeyCondition: code,
			}),
		}
		err := rules.Validate(r, addonContext())
		assert.ErrorContains(t, err, "belong on bill.Payment", "code %s", code)
	}
}

// The normalizer defaults Reason.Ext[fr-ctc-flow6-condition] per
// bucket: finance-terms → CBB, everything else → DIV.
func TestReasonNormalizerDefaultsConditionExt(t *testing.T) {
	cases := []struct {
		key  cbc.Key
		want cbc.Code
	}{
		{bill.ReasonKeyFinanceTerms, ConditionBankDetailsUpdate},
		{bill.ReasonKeyLegal, ConditionInvalidData},
		{bill.ReasonKeyPrices, ConditionInvalidData},
		{bill.ReasonKeyItems, ConditionInvalidData},
		{bill.ReasonKeyQuality, ConditionInvalidData},
		{bill.ReasonKeyDelivery, ConditionInvalidData},
		{bill.ReasonKeyOther, ConditionInvalidData},
	}
	for _, c := range cases {
		r := &bill.Reason{Key: c.key}
		runNormalize(t, r)
		assert.Equal(t, c.want, r.Ext.Get(ExtKeyCondition), "key %s", c.key)
	}
}

// Caller-supplied DVA / MAJ survive normalization (SetOneOf keeps any
// value that is already one of the bucket's allowed codes).
func TestReasonNormalizerPreservesExplicitConditionExt(t *testing.T) {
	r := &bill.Reason{
		Key: bill.ReasonKeyPrices,
		Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyCondition: ConditionExpectedData}),
	}
	runNormalize(t, r)
	assert.Equal(t, ConditionExpectedData, r.Ext.Get(ExtKeyCondition))
}

// none / partial / empty keys carry no characteristic context, so the
// normalizer leaves the ext blank.
func TestReasonNormalizerSkipsConditionExtForNonCorrectiveKeys(t *testing.T) {
	for _, k := range []cbc.Key{bill.ReasonKeyNone, bill.ReasonKeyPartial, ""} {
		r := &bill.Reason{Key: k}
		runNormalize(t, r)
		assert.Empty(t, r.Ext.Get(ExtKeyCondition).String(), "key %s", k)
	}
}

// --- Internal helper coverage (nil / wrong-type defensive branches) -----

func TestNormalizeStatusNilSafe(t *testing.T) {
	assert.NotPanics(t, func() { normalizeStatus(nil) })
}

func TestNormalizeStatusAllLinesNil(t *testing.T) {
	st := &bill.Status{Lines: []*bill.StatusLine{nil}}
	normalizeStatus(st)
	assert.Equal(t, cbc.Key(""), st.Type)
}

func TestNormalizeReasonNilSafe(t *testing.T) {
	assert.NotPanics(t, func() { normalizeReason(nil) })
}

// --- defensive coverage: nil / wrong-type / empty-slice guards --------

func TestSetPartyRoleDefaultNilParty(t *testing.T) {
	assert.NotPanics(t, func() { setPartyRoleDefault(nil, RoleSeller) })
}

func TestSetPartyRoleDefaultExistingNotOverridden(t *testing.T) {
	p := &org.Party{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyRole: RoleBuyer})}
	setPartyRoleDefault(p, RoleSeller)
	assert.Equal(t, RoleBuyer, p.Ext.Get(ExtKeyRole))
}

func TestStatusHasRecipientEndpoint(t *testing.T) {
	endpoint := []*org.Endpoint{{URI: "iso6523-actorid-upis::0225:356000000_PEP"}}
	party := func(role cbc.Code, endpoints []*org.Endpoint) *org.Party {
		return &org.Party{Ext: tax.ExtensionsOf(cbc.CodeMap{ExtKeyRole: role}), Endpoints: endpoints}
	}

	assert.True(t, statusHasRecipientEndpoint("x"), "not a status")
	assert.True(t, statusHasRecipientEndpoint(&bill.Status{
		Supplier: party(RoleSeller, endpoint), Customer: party(RoleBuyer, endpoint),
	}), "both parties have one")
	assert.True(t, statusHasRecipientEndpoint(&bill.Status{
		Supplier: party(RoleSeller, nil), Customer: party(RoleBuyer, endpoint),
	}), "the issuer's address may travel only in the Peppol envelope")
	assert.True(t, statusHasRecipientEndpoint(&bill.Status{
		Supplier: party(RolePlatform, nil), Customer: party(RolePPF, nil),
	}), "WK and DFH parties need none")
	assert.False(t, statusHasRecipientEndpoint(&bill.Status{
		Supplier: party(RoleSeller, nil), Customer: party(RoleBuyer, nil),
	}), "neither has one")
	assert.False(t, statusHasRecipientEndpoint(&bill.Status{
		Supplier: &org.Party{
			Ext:     tax.ExtensionsOf(cbc.CodeMap{ExtKeyRole: RoleSeller}),
			Inboxes: []*org.Inbox{{Scheme: "0225", Code: "356000000_PEP"}},
		},
	}), "an inbox alone isn't checked, only its normalized endpoint")
}

// --- Codes 214, 220, 221, 224-228 ------------------------------------------

func TestStatusLaterCodesDeriveTypeAndKey(t *testing.T) {
	tests := []struct {
		code cbc.Code
		typ  cbc.Key
		key  cbc.Key
	}{
		{"214", bill.StatusTypeResponse, StatusLineEndorsed},
		{"220", bill.StatusTypeUpdate, StatusLineCancelled},
		{"224", bill.StatusTypeUpdate, bill.StatusLineOther},
		{"225", bill.StatusTypeUpdate, StatusLineFactored},
		{"226", bill.StatusTypeUpdate, StatusLineFactored},
		{"227", bill.StatusTypeUpdate, bill.StatusLineOther},
		{"228", bill.StatusTypeUpdate, bill.StatusLineOther},
	}
	for _, tt := range tests {
		t.Run(tt.code.String(), func(t *testing.T) {
			st := testStatus(t)
			st.Type = ""
			st.Lines[0].Key = ""
			st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, tt.code)
			runNormalize(t, st)
			require.NoError(t, rules.Validate(st))
			assert.Equal(t, tt.typ, st.Type)
			assert.Equal(t, tt.key, st.Lines[0].Key)
			assert.Equal(t, tt.code, st.Lines[0].Ext.Get(ExtKeyStatus), "the code set on the ext is kept")

			// A second normalization, as a stored status gets, keeps it too.
			runNormalize(t, st)
			assert.Equal(t, tt.code, st.Lines[0].Ext.Get(ExtKeyStatus))
		})
	}
}

func TestStatusFlow6LineKeys(t *testing.T) {
	tests := []struct {
		name string
		typ  cbc.Key // empty: derived from the key
		key  cbc.Key
		want cbc.Key // the type expected after normalization
		code cbc.Code
	}{
		{"endorsed", "", StatusLineEndorsed, bill.StatusTypeResponse, "214"},
		{"completed", "", StatusLineCompleted, bill.StatusTypeUpdate, "209"},
		{"factored", "", StatusLineFactored, bill.StatusTypeUpdate, "225"},
		{"cancelled by the supplier", "", StatusLineCancelled, bill.StatusTypeUpdate, "220"},
		{"cancelled by the customer", bill.StatusTypeResponse, StatusLineCancelled, bill.StatusTypeResponse, "220"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := testStatus(t)
			st.Type = tt.typ
			st.Lines[0].Key = tt.key
			st.Lines[0].Ext = tax.Extensions{}
			runNormalize(t, st)
			require.NoError(t, rules.Validate(st))
			assert.Equal(t, tt.want, st.Type)
			assert.Equal(t, tt.key, st.Lines[0].Key)
			assert.Equal(t, tt.code, st.Lines[0].Ext.Get(ExtKeyStatus))

			// A second normalization, as a stored status gets, keeps it.
			runNormalize(t, st)
			assert.Equal(t, tt.want, st.Type)
			assert.Equal(t, tt.key, st.Lines[0].Key)
			assert.Equal(t, tt.code, st.Lines[0].Ext.Get(ExtKeyStatus))
		})
	}

	t.Run("factored keeps 226", func(t *testing.T) {
		st := testStatus(t)
		st.Type = bill.StatusTypeUpdate
		st.Lines[0].Key = StatusLineFactored
		st.Lines[0].Ext = tax.ExtensionsOf(cbc.CodeMap{ExtKeyStatus: "226"})
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
		assert.Equal(t, cbc.Code("226"), st.Lines[0].Ext.Get(ExtKeyStatus))
	})

	t.Run("a key that is neither GOBL's nor Flow 6's is rejected", func(t *testing.T) {
		st := testStatus(t)
		runNormalize(t, st)
		st.Lines[0].Key = "unknown"
		err := rules.Validate(st)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "status line key must be a recognised Flow 6 event")
	})

	t.Run("endorsed is not a supplier-side update", func(t *testing.T) {
		st := testStatus(t)
		runNormalize(t, st)
		st.Type = bill.StatusTypeUpdate
		st.Lines[0].Key = StatusLineEndorsed
		err := rules.Validate(st)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "consistent with status type 'update'")
	})
}

func TestStatusSharedKeysDefaultToEarlierCode(t *testing.T) {
	t.Run("(response, accepted) defaults to 205", func(t *testing.T) {
		st := testStatus(t)
		st.Type = bill.StatusTypeResponse
		st.Lines[0].Key = bill.StatusLineAccepted
		st.Lines[0].Ext = tax.Extensions{}
		runNormalize(t, st)
		assert.Equal(t, cbc.Code("205"), st.Lines[0].Ext.Get(ExtKeyStatus))
	})
	t.Run("(response, error) defaults to 213", func(t *testing.T) {
		st := testStatus(t)
		st.Type = bill.StatusTypeResponse
		st.Lines[0].Key = bill.StatusLineError
		st.Lines[0].Ext = tax.Extensions{}
		runNormalize(t, st)
		assert.Equal(t, cbc.Code("213"), st.Lines[0].Ext.Get(ExtKeyStatus))
	})
}

func TestStatus221RoutingError(t *testing.T) {
	routingError := func(t *testing.T) *bill.Status {
		st := testStatus(t)
		st.Type = ""
		st.Lines[0].Key = ""
		st.Lines[0].Ext = st.Lines[0].Ext.Set(ExtKeyStatus, "221")
		return st
	}

	t.Run("derives (response, error) and needs no reason", func(t *testing.T) {
		st := routingError(t)
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
		assert.Equal(t, bill.StatusTypeResponse, st.Type)
		assert.Equal(t, bill.StatusLineError, st.Lines[0].Key)
		assert.Equal(t, cbc.Code("221"), st.Lines[0].Ext.Get(ExtKeyStatus))
	})

	t.Run("accepts ROUTAGE_ERR", func(t *testing.T) {
		st := routingError(t)
		st.Lines[0].Reasons = []*bill.Reason{
			{Ext: tax.MakeExtensions().Set(ExtKeyReason, "ROUTAGE_ERR")},
		}
		runNormalize(t, st)
		require.NoError(t, rules.Validate(st))
	})

	t.Run("rejects any other reason", func(t *testing.T) {
		st := routingError(t)
		st.Lines[0].Reasons = []*bill.Reason{
			{Ext: tax.MakeExtensions().Set(ExtKeyReason, "DEST_INC")},
		}
		runNormalize(t, st)
		err := rules.Validate(st)
		assert.ErrorContains(t, err, "status code 221")
		assert.ErrorContains(t, err, "ROUTAGE_ERR")
	})
}
