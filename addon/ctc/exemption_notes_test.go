package ctc_test

import (
	"testing"

	"github.com/invopop/gobl.fr.ctc/addon/ctc"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/catalogues/cef"
	"github.com/invopop/gobl/catalogues/untdid"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func vatCombo(category, vatex cbc.Code) *tax.Combo {
	cm := cbc.CodeMap{untdid.ExtKeyTaxCategory: category}
	if vatex != "" {
		cm[cef.ExtKeyVATEX] = vatex
	}
	return &tax.Combo{Category: tax.CategoryVAT, Ext: tax.ExtensionsOf(cm)}
}

func TestNormalizeExemptionNotes(t *testing.T) {
	assert.NotPanics(t, func() { ctc.NormalizeExemptionNotes(nil) })

	t.Run("adds the text of the VATEX code", func(t *testing.T) {
		for name, inv := range map[string]*bill.Invoice{
			"line":     {Lines: []*bill.Line{{Taxes: tax.Set{vatCombo("S", "")}}, {Taxes: tax.Set{vatCombo("E", "VATEX-EU-79-C")}}}},
			"discount": {Discounts: []*bill.Discount{{Taxes: tax.Set{vatCombo("E", "VATEX-EU-79-C")}}}},
			"charge":   {Charges: []*bill.Charge{{Taxes: tax.Set{vatCombo("E", "VATEX-EU-79-C")}}}},
		} {
			t.Run(name, func(t *testing.T) {
				ctc.NormalizeExemptionNotes(inv)
				ctc.NormalizeExemptionNotes(inv)
				require.NotNil(t, inv.Tax)
				require.Len(t, inv.Tax.Notes, 1)
				n := inv.Tax.Notes[0]
				assert.Equal(t, tax.CategoryVAT, n.Category)
				assert.Equal(t, tax.KeyExempt, n.Key)
				assert.Equal(t, "Exempt based on article 79, point c of Council Directive 2006/112/EC", n.Text)
				assert.Equal(t, cbc.Code("E"), n.Ext.Get(untdid.ExtKeyTaxCategory))
			})
		}
	})

	t.Run("keeps the note the invoice already has", func(t *testing.T) {
		for name, note := range map[string]*tax.Note{
			"by key":           {Category: tax.CategoryVAT, Key: tax.KeyExempt, Text: "Taxe de séjour"},
			"by extension":     {Category: tax.CategoryVAT, Text: "Taxe de séjour", Ext: tax.ExtensionsOf(cbc.CodeMap{untdid.ExtKeyTaxCategory: "E"})},
			"without category": {Key: tax.KeyExempt, Text: "Taxe de séjour"},
		} {
			t.Run(name, func(t *testing.T) {
				inv := &bill.Invoice{
					Lines: []*bill.Line{{Taxes: tax.Set{vatCombo("E", "VATEX-EU-79-C")}}},
					Tax:   &bill.Tax{Notes: []*tax.Note{note}},
				}
				ctc.NormalizeExemptionNotes(inv)
				require.Len(t, inv.Tax.Notes, 1)
				assert.Equal(t, "Taxe de séjour", inv.Tax.Notes[0].Text)
			})
		}
	})

	t.Run("ignores a note for another tax", func(t *testing.T) {
		inv := &bill.Invoice{
			Lines: []*bill.Line{{Taxes: tax.Set{vatCombo("E", "VATEX-EU-79-C")}}},
			Tax:   &bill.Tax{Notes: []*tax.Note{nil, {Category: "GST", Key: tax.KeyExempt, Text: "Other"}}},
		}
		ctc.NormalizeExemptionNotes(inv)
		assert.Len(t, inv.Tax.Notes, 3)
	})

	t.Run("adds nothing", func(t *testing.T) {
		for name, combo := range map[string]*tax.Combo{
			"without a VATEX code":   vatCombo("E", ""),
			"for an unknown code":    vatCombo("E", "VATEX-XX-UNKNOWN"),
			"outside the E category": vatCombo("K", "VATEX-EU-IC"),
		} {
			t.Run(name, func(t *testing.T) {
				inv := &bill.Invoice{Lines: []*bill.Line{{Taxes: tax.Set{combo}}}}
				ctc.NormalizeExemptionNotes(inv)
				assert.Nil(t, inv.Tax)
			})
		}
	})
}
