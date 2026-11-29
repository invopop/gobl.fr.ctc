package flow10

import (
	"testing"

	"github.com/invopop/gobl.fr.ctc/addon/ctc"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/cal"
	"github.com/invopop/gobl/catalogues/iso"
	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/currency"
	"github.com/invopop/gobl/norm"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/org"
	"github.com/invopop/gobl/pay"
	"github.com/invopop/gobl/regimes/fr"
	"github.com/invopop/gobl/rules"
	"github.com/invopop/gobl/tax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runNormalize invokes the addon's registered normalizer on the given
// object, matching what norm.Normalize would do during Calculate.
func runNormalize(t *testing.T, doc any) {
	t.Helper()
	norm.Normalize(doc, tax.AddonContext(V1))
}

// frPartyWithSIREN returns a French supplier party with a SIREN
// identity carrying the iso-scheme-id extension.
func frPartyWithSIREN() *org.Party {
	return &org.Party{
		Name: "Supplier SARL",
		TaxID: &tax.Identity{
			Country: "FR",
			Code:    "39356000000",
		},
		Identities: []*org.Identity{
			{
				Type:  fr.IdentityTypeSIREN,
				Code:  "356000000",
				Scope: org.IdentityScopeLegal,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					iso.ExtKeySchemeID: identitySchemeIDSIREN,
				}),
			},
		},
		Addresses: []*org.Address{{Country: "FR"}},
	}
}

// deCustomerWithVATID returns a German customer party with an EU-VAT
// identity (ICD scheme 0223).
func deCustomerWithVATID() *org.Party {
	return &org.Party{
		Name: "Kunde Deutschland GmbH",
		TaxID: &tax.Identity{
			Country: "DE",
			Code:    "111111125",
		},
		Identities: []*org.Identity{
			{
				Code:  "DE111111125",
				Scope: org.IdentityScopeLegal,
				Ext: tax.ExtensionsOf(cbc.CodeMap{
					iso.ExtKeySchemeID: identitySchemeIDEUVAT,
				}),
			},
		},
		Addresses: []*org.Address{{Country: "DE"}},
	}
}

func testInvoiceB2BCrossBorder(t *testing.T) *bill.Invoice {
	t.Helper()
	return &bill.Invoice{
		Regime:    tax.WithRegime("FR"),
		Addons:    tax.WithAddons(V1),
		Code:      "INV-2026-001",
		Currency:  "EUR",
		IssueDate: cal.MakeDate(2026, 1, 15),
		Type:      bill.InvoiceTypeStandard,
		Tax: &bill.Tax{
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ctc.ExtKeyBillingMode: ctc.BillingModeS1,
			}),
		},
		Supplier: frPartyWithSIREN(),
		Customer: deCustomerWithVATID(),
		Lines: []*bill.Line{
			{
				Quantity: num.MakeAmount(1, 0),
				Item: &org.Item{
					Name:  "Product",
					Price: num.NewAmount(100, 0),
				},
				Taxes: tax.Set{
					{Category: tax.CategoryVAT, Percent: num.NewPercentage(20, 2)},
				},
			},
		},
	}
}

func testInvoiceB2C(t *testing.T) *bill.Invoice {
	t.Helper()
	return &bill.Invoice{
		Regime:    tax.WithRegime("FR"),
		Addons:    tax.WithAddons(V1),
		Code:      "INV-2026-B2C-001",
		Currency:  "EUR",
		IssueDate: cal.MakeDate(2026, 1, 15),
		Type:      bill.InvoiceTypeStandard,
		Tax: &bill.Tax{
			Ext: tax.ExtensionsOf(cbc.CodeMap{
				ExtKeyB2CCategory: B2CCategoryGoods,
			}),
		},
		Supplier: frPartyWithSIREN(),
		Lines: []*bill.Line{
			{
				Quantity: num.MakeAmount(1, 0),
				Item: &org.Item{
					Name:  "Product",
					Price: num.NewAmount(100, 0),
				},
				Taxes: tax.Set{
					{Category: tax.CategoryVAT, Percent: num.NewPercentage(20, 2)},
				},
			},
		},
	}
}

func TestInvoiceB2BCrossBorderHappyPath(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	require.NoError(t, inv.Calculate())
	require.NoError(t, rules.Validate(inv))
}

func TestInvoiceB2CHappyPath(t *testing.T) {
	inv := testInvoiceB2C(t)
	require.NoError(t, inv.Calculate())
	require.NoError(t, rules.Validate(inv))
}

func TestInvoiceB2CDefaultsCategoryToTNT1(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Tax.Ext = inv.Tax.Ext.Delete(ExtKeyB2CCategory)
	runNormalize(t, inv)
	assert.Equal(t, B2CCategoryNotTaxable, inv.Tax.Ext.Get(ExtKeyB2CCategory))
}

func TestInvoiceB2CMissingSupplierSIRENFails(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Supplier.Identities = nil
	inv.Supplier.TaxID = nil
	assert.Error(t, rules.Validate(inv))
}

func TestInvoiceB2BMissingBillingModeFails(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	inv.Tax.Ext = inv.Tax.Ext.Delete(ctc.ExtKeyBillingMode)
	assert.Error(t, rules.Validate(inv))
}

func TestInvoiceB2BInvalidBillingModeFails(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	require.NoError(t, inv.Calculate())
	inv.Tax.Ext = inv.Tax.Ext.Merge(tax.ExtensionsOf(cbc.CodeMap{ctc.ExtKeyBillingMode: "b2b"}))
	assert.ErrorContains(t, rules.Validate(inv), "must be a valid billing-mode code")
}

func TestInvoiceB2CVATRateRejectedOutsideWhitelist(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Lines[0].Taxes = tax.Set{
		{Category: tax.CategoryVAT, Percent: num.NewPercentage(35, 2)},
	}
	require.NoError(t, inv.Calculate())
	assert.ErrorContains(t, rules.Validate(inv), "permitted values")
}

func TestInvoiceB2BVATRateRejectedOutsideWhitelist(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	inv.Lines[0].Taxes = tax.Set{
		{Category: tax.CategoryVAT, Percent: num.NewPercentage(81, 3)},
	}
	require.NoError(t, inv.Calculate())
	assert.ErrorContains(t, rules.Validate(inv), "permitted values")
}

func TestInvoiceB2BVATRateAcceptedInsideWhitelist(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	inv.Lines[0].Taxes = tax.Set{
		{Category: tax.CategoryVAT, Percent: num.NewPercentage(200, 3)},
	}
	require.NoError(t, inv.Calculate())
	assert.NoError(t, rules.Validate(inv))
}

func TestInvoiceB2CChargeVATRateRejectedOutsideWhitelist(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Charges = []*bill.Charge{
		{
			Amount: num.MakeAmount(1000, 2),
			Taxes: tax.Set{
				{Category: tax.CategoryVAT, Percent: num.NewPercentage(81, 3)},
			},
		},
	}
	require.NoError(t, inv.Calculate())
	assert.ErrorContains(t, rules.Validate(inv), "permitted values")
}

func TestInvoiceB2CDiscountVATRateRejectedOutsideWhitelist(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Discounts = []*bill.Discount{
		{
			Amount: num.MakeAmount(1000, 2),
			Taxes: tax.Set{
				{Category: tax.CategoryVAT, Percent: num.NewPercentage(81, 3)},
			},
		},
	}
	require.NoError(t, inv.Calculate())
	assert.ErrorContains(t, rules.Validate(inv), "permitted values")
}

func TestInvoiceB2BChargeVATRateRejectedOutsideWhitelist(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	inv.Charges = []*bill.Charge{
		{
			Amount: num.MakeAmount(1000, 2),
			Taxes: tax.Set{
				{Category: tax.CategoryVAT, Percent: num.NewPercentage(81, 3)},
			},
		},
	}
	require.NoError(t, inv.Calculate())
	assert.ErrorContains(t, rules.Validate(inv), "permitted values")
}

func TestInvoiceChargeAndDiscountVATRateAcceptedInsideWhitelist(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Charges = []*bill.Charge{
		{
			Amount: num.MakeAmount(1000, 2),
			Taxes: tax.Set{
				{Category: tax.CategoryVAT, Percent: num.NewPercentage(20, 2)},
			},
		},
	}
	inv.Discounts = []*bill.Discount{
		{
			Amount: num.MakeAmount(1000, 2),
			Taxes: tax.Set{
				{Category: tax.CategoryVAT, Percent: num.NewPercentage(20, 2)},
			},
		},
	}
	require.NoError(t, inv.Calculate())
	assert.NoError(t, rules.Validate(inv))
}

func TestInvoiceChargeWithoutVATComboUnaffected(t *testing.T) {
	inv := testInvoiceB2C(t)
	inv.Charges = []*bill.Charge{
		{
			Amount: num.MakeAmount(1000, 2),
		},
	}
	require.NoError(t, inv.Calculate())
	assert.NoError(t, rules.Validate(inv))
}

func TestInvoiceB2BMissingSupplierAddressCountryFails(t *testing.T) {
	inv := testInvoiceB2BCrossBorder(t)
	inv.Supplier.Addresses[0].Country = ""
	assert.Error(t, rules.Validate(inv))
}

func testPaymentReceipt(t *testing.T) *bill.Payment {
	t.Helper()
	value := cal.MakeDate(2026, 1, 15)
	return &bill.Payment{
		Regime:    tax.WithRegime("FR"),
		Addons:    tax.WithAddons(V1),
		Code:      "PMT-2026-001",
		Currency:  "EUR",
		IssueDate: cal.MakeDate(2026, 1, 15),
		Type:      bill.PaymentTypeReceipt,
		ValueDate: &value,
		Supplier:  frPartyWithSIREN(),
		Methods:   []*pay.Record{{Key: pay.MeansKeyCreditTransfer}},
		Lines: []*bill.PaymentLine{
			{
				Amount: num.MakeAmount(12000, 2),
			},
		},
	}
}

func TestPaymentReceiptHappy(t *testing.T) {
	pmt := testPaymentReceipt(t)
	require.NoError(t, rules.Validate(pmt))
}

func TestPaymentRejectsNonReceiptType(t *testing.T) {
	pmt := testPaymentReceipt(t)
	pmt.Type = bill.PaymentTypeRequest
	assert.Error(t, rules.Validate(pmt))
}

func TestPaymentForeignCurrencyExchangeRate(t *testing.T) {
	const code = "GOBL-FR-CTC-FLOW10-BILL-PAYMENT-09"

	t.Run("without a rate to EUR fails", func(t *testing.T) {
		pmt := testPaymentReceipt(t)
		pmt.Currency = currency.USD
		faults := rules.Validate(pmt)
		require.Error(t, faults)
		assert.True(t, faults.HasCode(code), "want %s, got %s", code, faults)
	})

	t.Run("with a rate to another currency fails", func(t *testing.T) {
		pmt := testPaymentReceipt(t)
		pmt.Currency = currency.USD
		pmt.ExchangeRates = []*currency.ExchangeRate{
			{From: currency.USD, To: currency.GBP, Amount: num.MakeAmount(79, 2)},
		}
		faults := rules.Validate(pmt)
		require.Error(t, faults)
		assert.True(t, faults.HasCode(code), "want %s, got %s", code, faults)
	})

	t.Run("with a rate to EUR passes", func(t *testing.T) {
		pmt := testPaymentReceipt(t)
		pmt.Currency = currency.USD
		pmt.ExchangeRates = []*currency.ExchangeRate{
			{From: currency.USD, To: currency.EUR, Amount: num.MakeAmount(92, 2)},
		}
		require.NoError(t, rules.Validate(pmt))
	})
}

func TestInvoiceForeignCurrencyExchangeRate(t *testing.T) {
	const code = "GOBL-FR-CTC-FLOW10-BILL-INVOICE-01"
	hasCode := func(inv *bill.Invoice) bool {
		faults := rules.Validate(inv)
		return faults != nil && faults.HasCode(code)
	}

	t.Run("with tax and no rate fails", func(t *testing.T) {
		inv := testInvoiceB2BCrossBorder(t)
		inv.Currency = currency.USD
		require.NoError(t, inv.Calculate())
		assert.True(t, hasCode(inv))
	})

	t.Run("with tax and a rate passes", func(t *testing.T) {
		inv := testInvoiceB2BCrossBorder(t)
		inv.Currency = currency.USD
		inv.ExchangeRates = []*currency.ExchangeRate{
			{From: currency.USD, To: currency.EUR, Amount: num.MakeAmount(92, 2)},
		}
		require.NoError(t, inv.Calculate())
		require.NoError(t, rules.Validate(inv))
	})

	t.Run("without tax and no rate passes", func(t *testing.T) {
		inv := testInvoiceB2BCrossBorder(t)
		inv.Currency = currency.USD
		inv.Lines[0].Taxes = tax.Set{{Category: tax.CategoryVAT, Key: tax.KeyExempt}}
		require.NoError(t, inv.Calculate())
		require.True(t, inv.Totals.Tax.IsZero())
		assert.False(t, hasCode(inv))
	})
}
