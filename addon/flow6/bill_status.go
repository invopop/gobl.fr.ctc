package flow6

import (
	"fmt"

	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/iso"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/rules/is"
	"github.com/invopop/gobl/tax"
)

// Status line keys that Flow 6 adds to the ones defined by GOBL in the
// bill package
const (
	// StatusLineEndorsed (214, Visée)
	StatusLineEndorsed cbc.Key = "endorsed"
	// StatusLineCompleted (209, Complétée)
	StatusLineCompleted cbc.Key = "completed"
	// StatusLineFactored (225, Affacturée; 226, Affacturée confidentiel)
	StatusLineFactored cbc.Key = "factored"
	// StatusLineCancelled (220, Annulée)
	StatusLineCancelled cbc.Key = "cancelled"
)

func normalizeStatus(st *bill.Status) {
	if st == nil {
		return
	}

	if st.Supplier != nil {
		st.Supplier.Ext = st.Supplier.Ext.SetIfEmpty(ExtKeyRole, RoleSeller)
	}
	if st.Customer != nil {
		st.Customer.Ext = st.Customer.Ext.SetIfEmpty(ExtKeyRole, RoleBuyer)
	}

	for _, line := range st.Lines {
		normalizeStatusLine(st, line)
	}
}

func normalizeStatusLine(s *bill.Status, line *bill.StatusLine) {
	if line == nil {
		return
	}

	// If the line already has an extension, this will set the key.
	prepareStatusWithLine(s, line)

	// Soft migration: promote a legacy raw doc-type code on Doc.Type into
	// the untdid-document-type extension (the form validation checks).
	migrateDocRefType(line.Doc)

	// 209 (Complétée) used to ride (update, other) as its default code.
	if s.Type == bill.StatusTypeUpdate && line.Key == bill.StatusLineOther && !line.Ext.Has(ExtKeyStatus) {
		line.Key = StatusLineCompleted
	}

	switch s.Type {
	case bill.StatusTypeUpdate, bill.StatusTypeSystem:
		// Supplier-side declarations (and system events).
		switch line.Key {
		case bill.StatusLineIssued:
			line.Ext = line.Ext.Set(ExtKeyStatus, "200")
		case StatusLineCompleted:
			line.Ext = line.Ext.Set(ExtKeyStatus, "209")
		case StatusLineCancelled:
			line.Ext = line.Ext.Set(ExtKeyStatus, "220")
		case StatusLineFactored:
			line.Ext = line.Ext.SetOneOf(ExtKeyStatus,
				"225", // factored (default)
				"226", // confidentially factored
			)
		case bill.StatusLineOther:
			line.Ext = line.Ext.SetOneOf(ExtKeyStatus,
				"224", // direct payment request (default)
				"227", // payment account change
				"228", // not factored
			)
		default:
			line.Ext = line.Ext.Delete(ExtKeyStatus)
		}
	case bill.StatusTypeResponse:
		// Response types from the invoice recipient.
		switch line.Key {
		case bill.StatusLineIssued:
			line.Ext = line.Ext.Set(ExtKeyStatus, "201")
		case bill.StatusLineAcknowledged:
			line.Ext = line.Ext.Set(ExtKeyStatus, "202")
		case bill.StatusLineProcessing:
			line.Ext = line.Ext.Set(ExtKeyStatus, "204")
		case bill.StatusLineAccepted:
			line.Ext = line.Ext.Set(ExtKeyStatus, "205")
		case StatusLineEndorsed:
			line.Ext = line.Ext.Set(ExtKeyStatus, "214")
		case StatusLineCancelled:
			line.Ext = line.Ext.Set(ExtKeyStatus, "220")
		case bill.StatusLineQuerying:
			line.Ext = line.Ext.Set(ExtKeyStatus, "208")
		case bill.StatusLineRejected:
			line.Ext = line.Ext.SetOneOf(ExtKeyStatus,
				"210", // rejected (default)
				"207", // disputed
				"206", // partially accepted
			)
		case bill.StatusLineError:
			line.Ext = line.Ext.SetOneOf(ExtKeyStatus,
				"213", // semantically rejected (default)
				"221", // routing error
			)
		case bill.StatusLineOther:
			// 203 (Mise à disposition) has no dedicated GOBL line key
			// and rides `other` on the response side.
			line.Ext = line.Ext.Set(ExtKeyStatus, "203")
		default:
			line.Ext = line.Ext.Delete(ExtKeyStatus)
		}
	}
}

func prepareStatusWithLine(s *bill.Status, line *bill.StatusLine) {
	sk := line.Ext.Get(ExtKeyStatus)
	if !sk.IsEmpty() {
		switch sk {
		case "200":
			s.Type = bill.StatusTypeUpdate
			line.Key = bill.StatusLineIssued
		case "201":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineIssued
		case "202":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineAcknowledged
		case "204":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineProcessing
		case "205":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineAccepted
		case "214":
			s.Type = bill.StatusTypeResponse
			line.Key = StatusLineEndorsed
		case "206", "207", "210":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineRejected
		case "208":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineQuerying
		case "213", "221":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineError
		case "203":
			s.Type = bill.StatusTypeResponse
			line.Key = bill.StatusLineOther
		case "209":
			s.Type = bill.StatusTypeUpdate
			line.Key = StatusLineCompleted
		case "220":
			// Supplier-issued unless the status is explicitly a
			// response, as the buyer may also report a cancellation.
			if s.Type != bill.StatusTypeResponse {
				s.Type = bill.StatusTypeUpdate
			}
			line.Key = StatusLineCancelled
		case "225", "226":
			s.Type = bill.StatusTypeUpdate
			line.Key = StatusLineFactored
		case "224", "227", "228":
			// Supplier-issued, so they flow update-wise from the
			// supplier to the customer.
			s.Type = bill.StatusTypeUpdate
			line.Key = bill.StatusLineOther
		}
		return
	}
	if !s.Type.IsEmpty() {
		return
	}
	// No ext, no Type: derive Type from the line.Key. Issued is the
	// only line key that's ambiguous (update→200 vs response→201);
	// default to update there.
	switch line.Key {
	case bill.StatusLineIssued:
		s.Type = bill.StatusTypeUpdate
	case StatusLineCompleted, StatusLineFactored, StatusLineCancelled:
		s.Type = bill.StatusTypeUpdate
	case bill.StatusLineAcknowledged, bill.StatusLineProcessing,
		bill.StatusLineAccepted, bill.StatusLineQuerying,
		bill.StatusLineRejected, bill.StatusLineError,
		StatusLineEndorsed:
		s.Type = bill.StatusTypeResponse
	}
}

func setPartyRoleDefault(p *org.Party, role cbc.Code) {
	if p == nil {
		return
	}
	if !p.Ext.IsZero() && p.Ext.Get(ExtKeyRole) != "" {
		return
	}
	p.Ext = p.Ext.Set(ExtKeyRole, role)
}

// statusHasRecipientEndpoint approximates BR-FR-CDV-08 (recipient address
// unless WK/DFH): the status doesn't say which party is the recipient, so one
// iso6523-actorid-upis endpoint is enough.
func statusHasRecipientEndpoint(v any) bool {
	st, ok := v.(*bill.Status)
	if !ok || st == nil {
		return true
	}
	required := false
	for _, p := range []*org.Party{st.Supplier, st.Customer} {
		if p == nil {
			continue
		}
		if role := p.Ext.Get(ExtKeyRole); role == RolePlatform || role == RolePPF {
			continue
		}
		required = true
		if p.Endpoint(iso.ActorIDScheme) != nil {
			return true
		}
	}
	return !required
}

func billStatusRules() *rules.Set {
	return rules.For(new(bill.Status),
		rules.Ignore("GOBL-BILL-STATUSLINE-02"),
		rules.Field("type",
			rules.Assert("01", "status type must be one of: response, update",
				is.In(bill.StatusTypeResponse, bill.StatusTypeUpdate),
			),
		),
		rules.Field("ext",
			rules.Assert("02", "status ext fr-ctc-flow6-status must be a Status-applicable ProcessConditionCode (200-210, 213, 214, 220, 221 or 224-228); codes 211, 212 belong on bill.Payment",
				tax.ExtensionsHasCodes(ExtKeyStatus, statusProcessCodes...),
			),
		),
		rules.Field("code",
			rules.Assert("26", "status code is required as the CDV document identifier (ram:ID; BR-FR-CDV-03, MDT-4)",
				is.Present,
			),
		),
		rules.Field("supplier",
			rules.Assert("03", "status supplier is required (BR-FR-CDV-13)",
				is.Present,
			),
			rules.Field("ext",
				rules.Assert("05", fmt.Sprintf("status supplier ext %s is required (BR-FR-CDV-CL-03)", ExtKeyRole),
					tax.ExtensionsRequire(ExtKeyRole),
				),
			),
			rules.Field("identities",
				rules.Assert("06", "status supplier must have an identity with ISO/IEC 6523 scheme 0002 (SIREN)",
					org.IdentitiesExtensionIn(iso.ExtKeySchemeID, identitySchemeIDSIREN),
				),
			),
		),
		// The customer is only required on business-phase statuses
		// (204-210); platform-phase ones may carry just the seller.
		rules.When(
			is.Func("status is business-issued", statusIsBusinessIssued),
			rules.Field("customer",
				rules.Assert("07", "status customer is required (BR-FR-CDV-CL-04)",
					is.Present,
				),
			),
		),
		rules.Field("customer",
			rules.Field("ext",
				rules.Assert("09", fmt.Sprintf("status customer ext %s is required (BR-FR-CDV-CL-04)", ExtKeyRole),
					tax.ExtensionsRequire(ExtKeyRole),
				),
			),
			rules.Field("identities",
				rules.Assert("10", "status customer must have at least one identity with an iso-scheme-id in the Flow 6 allow-list; STC 0231 is a Flow 2 invoice concept",
					org.IdentitiesExtensionIn(iso.ExtKeySchemeID, allowedFlow6IdentitySchemes...),
				),
			),
		),
		rules.Field("lines",
			rules.Assert("11", "status lines must contain exactly one entry",
				is.Present, is.Length(1, 1),
			),
			rules.Each(
				rules.Field("doc",
					rules.Assert("12", "status line doc is required (BR-FR-CDV-10)",
						is.Present,
					),
					rules.Field("code",
						rules.Assert("13", "status line doc code is required (BR-FR-CDV-10)",
							is.Present,
						),
					),
					rules.Field("issue_date",
						rules.Assert("14", "status line doc issue_date is required (BR-FR-CDV-11)",
							is.Present,
						),
					),
					rules.Assert("25", "status line doc must carry the untdid-document-type extension (MDT-91) with a valid invoice type code",
						is.Func("valid untdid-document-type", docRefHasValidType),
					),
				),
				rules.Field("key",
					rules.Assert("15", "status line key must be a recognised Flow 6 event",
						is.In(
							bill.StatusLineIssued, bill.StatusLineAcknowledged,
							bill.StatusLineProcessing, bill.StatusLineAccepted,
							bill.StatusLineQuerying, bill.StatusLineRejected,
							bill.StatusLineError, bill.StatusLineOther,
							StatusLineEndorsed, StatusLineCompleted,
							StatusLineFactored, StatusLineCancelled,
						),
					),
				),
				rules.When(
					lineHasStatusCodeIn("206", "207", "208", "210", "213"),
					rules.Field("reasons",
						rules.Assert("16", "status line reasons require at least one entry when key is rejected, querying or error (BR-FR-CDV-15)",
							is.Present,
						),
					),
				),
				// Each Reason's CDAR ReasonCode must be in the allow-list
				// for the line's ProcessConditionCode (the
				// line.Ext[ExtKeyStatus] value derived by
				// normalizeStatusLine).
				rules.When(
					lineHasStatusCode("200"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("17", reasonCodesMsg("200", "Déposée — transmission rejection", statusReasonCodes200),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes200...),
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCode("206"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("18", reasonCodesMsg("206", "Approuvée partiellement", statusReasonCodes206),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes206...),
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCode("207"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("19", reasonCodesMsg("207", "En litige", statusReasonCodes207),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes207...),
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCode("208"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("20", reasonCodesMsg("208", "Suspendue", statusReasonCodes208),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes208...),
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCodeIn(statusCommentRequiredCodes...),
					rules.Field("reasons",
						rules.Each(
							rules.Field("description",
								rules.Assert("27", "status line reason description is required on status codes 208 and 210, which PPF rejects without a comment (MDT-126)",
									is.Present,
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCode("210"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("21", reasonCodesMsg("210", "Refusée", statusReasonCodes210),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes210...),
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCode("213"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("22", reasonCodesMsg("213", "Rejetée sémantique", statusReasonCodes213),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes213...),
								),
							),
						),
					),
				),
				rules.When(
					lineHasStatusCode("221"),
					rules.Field("reasons",
						rules.Each(
							rules.Field("ext",
								rules.Assert("29", reasonCodesMsg("221", "Erreur de routage", statusReasonCodes221),
									tax.ExtensionsHasCodes(ExtKeyReason, statusReasonCodes221...),
								),
							),
						),
					),
				),
			),
		),
		rules.When(
			bill.StatusTypeIn(bill.StatusTypeResponse),
			rules.Field("lines",
				rules.Each(
					rules.Field("key",
						rules.Assert("23", "status line key must be consistent with status type 'response'",
							is.In(
								// "issued" is a valid response key: 201
								// (Émise par la plateforme) maps to
								// (response, issued).
								bill.StatusLineIssued,
								bill.StatusLineAcknowledged, bill.StatusLineProcessing,
								bill.StatusLineAccepted, bill.StatusLineQuerying,
								bill.StatusLineRejected, bill.StatusLineError,
								bill.StatusLineOther,
								StatusLineEndorsed, StatusLineCancelled,
							),
						),
					),
				),
			),
		),
		rules.When(
			bill.StatusTypeIn(bill.StatusTypeUpdate),
			rules.Field("lines",
				rules.Each(
					rules.Field("key",
						rules.Assert("24", "status line key must be consistent with status type 'update'",
							is.In(
								// issued → 200 (Déposée); completed → 209
								// (Complétée, supplier-side update).
								bill.StatusLineIssued,
								bill.StatusLineOther,
								StatusLineCompleted, StatusLineFactored,
								StatusLineCancelled,
							),
						),
					),
				),
			),
		),
		rules.Assert("28", "status supplier or customer must have an iso6523-actorid-upis endpoint when its role is not WK or DFH (BR-FR-CDV-08)",
			is.Func("a party has an endpoint unless WK/DFH", statusHasRecipientEndpoint),
		),
	)
}

// statusIsBusinessIssued reports whether the status's process code is
// one declared by a business party (204-210: the buyer, except 209
// which the supplier declares) — used to scope the customer-presence
// requirement, since platform-phase CDVs identify only the seller.
func statusIsBusinessIssued(v any) bool {
	st, ok := v.(*bill.Status)
	if !ok || st == nil {
		return false
	}
	for _, line := range st.Lines {
		if line == nil {
			continue
		}
		switch line.Ext.Get(ExtKeyStatus) {
		case "204", "205", "206", "207", "208", "209", "210":
			return true
		}
	}
	return false
}

// lineHasStatusCode gates a rules.When on the line's CDAR
// ProcessConditionCode (line.Ext[ExtKeyStatus] — set by
// normalizeStatusLine from the (Status.Type, line.Key) pair). Used to
// branch BR-FR-CDV-CL-09's per-process-code reason allow-lists.
func lineHasStatusCodeIn(codes ...cbc.Code) rules.Test {
	return is.Func(fmt.Sprintf("line status code in %v", codes), func(v any) bool {
		line, ok := v.(*bill.StatusLine)
		return ok && line != nil && line.Ext.Get(ExtKeyStatus).In(codes...)
	})
}

func lineHasStatusCode(code cbc.Code) rules.Test {
	return is.Func(fmt.Sprintf("line status code %s", code), func(v any) bool {
		line, ok := v.(*bill.StatusLine)
		return ok && line != nil && line.Ext.Get(ExtKeyStatus) == code
	})
}

// -- bill.Reason --------------------------------------------------------

// normalizeReason fills the CDAR reason and condition extensions from the
// reason's bucket key, keeping any value the caller already set. Field-level
// corrections travel on the reason's bill.Fault entries.
func normalizeReason(r *bill.Reason) {
	if r == nil {
		return
	}

	// Reverse step: fill Reason.Key from the CDAR ReasonCode ext
	// when only the ext is set (round-tripping a parsed CDV).
	prepareReasonKey(r)

	// Forward step: per bucket, SetOneOf defaults each ext to the
	// first listed CDAR code and preserves any caller-set value that
	// already matches one of the bucket's other allowed codes.
	switch r.Key {
	case bill.ReasonKeyFinanceTerms:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "COORD_BANC_ERR").
			SetOneOf(ExtKeyCondition,
				ConditionBankDetailsUpdate, ConditionInvalidData,
				ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyOther:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "AUTRE").
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyLegal:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason,
				"NON_CONFORME", "TX_TVA_ERR",
				"REJ_SEMAN", "REJ_COH", "REJ_CONT_B2G",
				"IRR_VIDE_F", "IRR_TYPE_F", "IRR_SYNTAX",
				"IRR_TAILLE_PJ", "IRR_NOM_PJ", "IRR_VID_PJ",
				"IRR_EXT_DOC", "IRR_TAILLE_F", "IRR_ANTIVIRUS",
			).
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyNotRecognized:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason,
				"DOUBLON", "TRANSAC_INC", "EMMET_INC",
				"CONTRAT_TERM", "DOUBLE_FACT", "REJ_UNI",
			).
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyUnknownReceiver:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason,
				"DEST_INC", "NON_TRANSMISE", "ROUTAGE_ERR",
			).
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyReferences:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason,
				"CMD_ERR", "JUSTIF_ABS", "DEST_ERR",
				"ADR_ERR", "SIRET_ERR", "CODE_ROUTAGE_ERR",
				"REF_CT_ABSENT", "REF_ERR",
				"REJ_ADR", "REJ_REF_PJ", "REJ_ASS_PJ",
			).
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyPrices:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason,
				"PU_ERR", "MONTANTTOTAL_ERR", "CALCUL_ERR", "REM_ERR",
			).
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyQuantity:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "QTE_ERR").
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyItems:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "ART_ERR").
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyPaymentTerms:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "MODPAI_ERR").
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyQuality:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "QUALITE_ERR").
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	case bill.ReasonKeyDelivery:
		r.Ext = r.Ext.
			SetOneOf(ExtKeyReason, "LIVR_INCOMP").
			SetOneOf(ExtKeyCondition,
				ConditionInvalidData, ConditionExpectedData, ConditionReplacementData,
			)
	}
}

// normalizeAction fills the CDAR action-code extension from the action's
// key, keeping any value the caller already set.
func normalizeAction(a *bill.Action) {
	if a == nil {
		return
	}
	prepareActionKey(a)
	switch a.Key {
	case bill.ActionKeyNone:
		a.Ext = a.Ext.Set(ExtKeyAction, "NOA")
	case bill.ActionKeyProvide:
		a.Ext = a.Ext.Set(ExtKeyAction, "PIN")
	case bill.ActionKeyReissue:
		a.Ext = a.Ext.Set(ExtKeyAction, "NIN")
	case bill.ActionKeyCreditFull:
		a.Ext = a.Ext.Set(ExtKeyAction, "CNF")
	case bill.ActionKeyCreditPartial:
		a.Ext = a.Ext.Set(ExtKeyAction, "CNP")
	case bill.ActionKeyCreditAmount:
		a.Ext = a.Ext.Set(ExtKeyAction, "CNA")
	case bill.ActionKeyOther:
		a.Ext = a.Ext.Set(ExtKeyAction, "OTH")
	}
}

// prepareActionKey reverse-maps the CDAR RequestedActionCode
// extension to its bill.Action.Key when the caller has only set the
// ext (e.g. when round-tripping a parsed CDV).
func prepareActionKey(a *bill.Action) {
	if !a.Key.IsEmpty() {
		return
	}
	switch a.Ext.Get(ExtKeyAction) {
	case "NOA":
		a.Key = bill.ActionKeyNone
	case "PIN":
		a.Key = bill.ActionKeyProvide
	case "NIN":
		a.Key = bill.ActionKeyReissue
	case "CNF":
		a.Key = bill.ActionKeyCreditFull
	case "CNP":
		a.Key = bill.ActionKeyCreditPartial
	case "CNA":
		a.Key = bill.ActionKeyCreditAmount
	case "OTH":
		a.Key = bill.ActionKeyOther
	}
}

// billActionRules validates the fr-ctc-flow6-action extension carried
// on a bill.Action under a bill.Status. tax.ExtensionHasValidCode
// reads the registered Values list of ExtKeyAction.
func billActionRules() *rules.Set {
	return rules.For(new(bill.Action),
		rules.Field("ext",
			rules.Assert("01", "action ext fr-ctc-flow6-action must be a known CDAR RequestedActionCode (MDT-121)",
				tax.ExtensionHasValidCode(ExtKeyAction),
			),
		),
	)
}

func billReasonRules() *rules.Set {
	return rules.For(new(bill.Reason),
		rules.Field("ext",
			rules.Assert("01", "reason ext fr-ctc-flow6-reason must be a known CDAR ReasonCode",
				tax.ExtensionHasValidCode(ExtKeyReason),
			),
			rules.Assert("02", "reason ext fr-ctc-flow6-condition must be a Status-applicable CharacteristicTypeCode (CBB, DIV, DVA, MAJ, MAP, MAPTTC, MNA, MNATTC, ESC, RAB, REM); MEN, MPA, RAP belong on bill.Payment",
				tax.ExtensionsHasCodes(ExtKeyCondition, statusConditionCodes...),
			),
		),
	)
}

// prepareReasonKey reverse-maps the CDAR ReasonCode extension to its
// bill.Reason.Key bucket when the caller has only set the ext (e.g.
// when round-tripping a parsed CDV).
func prepareReasonKey(r *bill.Reason) {
	if !r.Key.IsEmpty() {
		return
	}
	switch r.Ext.Get(ExtKeyReason) {
	case "COORD_BANC_ERR":
		r.Key = bill.ReasonKeyFinanceTerms
	case "AUTRE":
		r.Key = bill.ReasonKeyOther
	case "NON_CONFORME", "TX_TVA_ERR",
		"REJ_SEMAN", "REJ_COH", "REJ_CONT_B2G",
		"IRR_VIDE_F", "IRR_TYPE_F", "IRR_SYNTAX",
		"IRR_TAILLE_PJ", "IRR_NOM_PJ", "IRR_VID_PJ",
		"IRR_EXT_DOC", "IRR_TAILLE_F", "IRR_ANTIVIRUS":
		r.Key = bill.ReasonKeyLegal
	case "DOUBLON", "TRANSAC_INC", "EMMET_INC",
		"CONTRAT_TERM", "DOUBLE_FACT", "REJ_UNI":
		r.Key = bill.ReasonKeyNotRecognized
	case "DEST_INC", "NON_TRANSMISE", "ROUTAGE_ERR":
		r.Key = bill.ReasonKeyUnknownReceiver
	case "CMD_ERR", "JUSTIF_ABS", "DEST_ERR",
		"ADR_ERR", "SIRET_ERR", "CODE_ROUTAGE_ERR",
		"REF_CT_ABSENT", "REF_ERR",
		"REJ_ADR", "REJ_REF_PJ", "REJ_ASS_PJ":
		r.Key = bill.ReasonKeyReferences
	case "PU_ERR", "MONTANTTOTAL_ERR", "CALCUL_ERR", "REM_ERR":
		r.Key = bill.ReasonKeyPrices
	case "QTE_ERR":
		r.Key = bill.ReasonKeyQuantity
	case "ART_ERR":
		r.Key = bill.ReasonKeyItems
	case "MODPAI_ERR":
		r.Key = bill.ReasonKeyPaymentTerms
	case "QUALITE_ERR":
		r.Key = bill.ReasonKeyQuality
	case "LIVR_INCOMP":
		r.Key = bill.ReasonKeyDelivery
	}
}
