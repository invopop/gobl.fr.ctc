package ctc

import (
	"github.com/invopop/gobl/addons/eu/en16931"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/cef"
	"github.com/invopop/gobl/catalogues/untdid"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/tax"
)

// NormalizeExemptionNotes adds the exemption reason text (BT-120) for the
// VATEX code of an exempt (E) VAT line, discount or charge, using the code's
// name in the CEF catalogue. The PPF wants both the code and the text. An
// invoice that already has an exempt note is left as it is.
func NormalizeExemptionNotes(inv *bill.Invoice) {
	if inv == nil || hasExemptionNote(inv) {
		return
	}
	def := tax.ExtensionForKey(cef.ExtKeyVATEX).CodeDef(exemptVATEXCode(inv))
	if def == nil {
		return
	}
	inv.Tax = inv.Tax.MergeNotes(&tax.Note{
		Category: tax.CategoryVAT,
		Key:      tax.KeyExempt,
		Text:     def.Name.String(),
		Ext:      tax.ExtensionsOf(cbc.CodeMap{untdid.ExtKeyTaxCategory: en16931.TaxCategoryExempt}),
	})
}

// hasExemptionNote also counts a note with no category, which Flow 10 accepts.
func hasExemptionNote(inv *bill.Invoice) bool {
	if inv.Tax == nil {
		return false
	}
	for _, n := range inv.Tax.Notes {
		if n == nil || (n.Category != cbc.CodeEmpty && n.Category != tax.CategoryVAT) {
			continue
		}
		if n.Key == tax.KeyExempt || n.Ext.Get(untdid.ExtKeyTaxCategory) == en16931.TaxCategoryExempt {
			return true
		}
	}
	return false
}

// exemptVATEXCode returns the first VATEX code found on an exempt VAT combo.
func exemptVATEXCode(inv *bill.Invoice) cbc.Code {
	var sets []tax.Set
	for _, l := range inv.Lines {
		if l != nil {
			sets = append(sets, l.Taxes)
		}
	}
	for _, d := range inv.Discounts {
		if d != nil {
			sets = append(sets, d.Taxes)
		}
	}
	for _, c := range inv.Charges {
		if c != nil {
			sets = append(sets, c.Taxes)
		}
	}
	for _, ts := range sets {
		for _, tc := range ts {
			if tc == nil || tc.Category != tax.CategoryVAT || tc.Ext.Get(untdid.ExtKeyTaxCategory) != en16931.TaxCategoryExempt {
				continue
			}
			if code := tc.Ext.Get(cef.ExtKeyVATEX); code != cbc.CodeEmpty {
				return code
			}
		}
	}
	return cbc.CodeEmpty
}
