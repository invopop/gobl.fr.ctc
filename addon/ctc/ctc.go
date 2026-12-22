// Package ctc defines the DGFiP (Direction Générale des Finances Publiques)
// definitions shared by the French CTC flow addons (Flow 2 clearance, Flow 6
// lifecycle and Flow 10 e-reporting): the billing-mode code list, the
// identifier charset and the Chorus Pro inbox key. It is a leaf package,
// imported by the flows.
package ctc

import (
	"regexp"
	"slices"

	"github.com/invopop/gobl/cbc"
	"github.com/invopop/gobl/i18n"
	"github.com/invopop/gobl/pkg/here"
)

// InboxKeyChorusPro marks a party's 0225 inbox as reached through Chorus Pro
// rather than Peppol, so the flow addons keep it instead of keying it peppol.
const InboxKeyChorusPro cbc.Key = "chorus-pro"

// SchemeIDCharset is the character class BR-FR-23 (0225 electronic addresses)
// and BR-FR-24 (0224 private ids) share since XP Z12-012 v1.3.1.
const SchemeIDCharset = `[A-Za-z0-9+\-_.]`

// SchemeIDFormat matches a code made only of SchemeIDCharset.
var SchemeIDFormat = regexp.MustCompile(`^` + SchemeIDCharset + `+$`)

// ExtKeyBillingMode is the DGFiP "Cadre de Facturation" code that describes
// the nature of the document (Biens / Services / Mixte) and the payment
// context. Required on Flow 2 clearance invoices and Flow 10 B2B reporting
// invoices.
const ExtKeyBillingMode cbc.Key = "fr-ctc-billing-mode"

// Billing mode codes. The prefix denotes invoice nature (B = goods, S =
// services, M = mixed); the numeric suffix encodes the payment context
// (1 = deposit, 2 = already paid, 3 = subcontracting with direct payment,
// 4 = final after down payment, 5 = subcontractor, 6 = co-contractor,
// 7 = e-reporting, 8 = multi-vendor, 9 = bi-directional).
const (
	BillingModeB1 cbc.Code = "B1"
	BillingModeB2 cbc.Code = "B2"
	BillingModeB4 cbc.Code = "B4"
	BillingModeB7 cbc.Code = "B7"
	BillingModeB8 cbc.Code = "B8"
	BillingModeB9 cbc.Code = "B9"
	BillingModeS1 cbc.Code = "S1"
	BillingModeS2 cbc.Code = "S2"
	BillingModeS3 cbc.Code = "S3"
	BillingModeS4 cbc.Code = "S4"
	BillingModeS5 cbc.Code = "S5"
	BillingModeS6 cbc.Code = "S6"
	BillingModeS7 cbc.Code = "S7"
	BillingModeS8 cbc.Code = "S8"
	BillingModeS9 cbc.Code = "S9"
	BillingModeM1 cbc.Code = "M1"
	BillingModeM2 cbc.Code = "M2"
	BillingModeM4 cbc.Code = "M4"
	BillingModeM8 cbc.Code = "M8"
	BillingModeM9 cbc.Code = "M9"
)

// ExtBillingMode is the shared billing-mode extension definition. Flow addons
// declare it through BillingModeExtension, which adds them to its usage.
var ExtBillingMode = &cbc.Definition{
	Key: ExtKeyBillingMode,
	Name: i18n.String{
		i18n.EN: "France CTC: Billing Mode",
		i18n.FR: "France CTC: Cadre de Facturation",
	},
	Usage: &cbc.Usage{
		// Keys are added by BillingModeExtension.
		Schemas: []string{"bill/tax"},
	},
	Desc: i18n.String{
		i18n.EN: here.Doc(`
			Code used to describe the billing framework of the invoice. The
			billing mode indicates the nature of goods/services and the payment
			context.

			Code prefixes indicate the invoice nature:
			- "B": Goods invoice (Biens)
			- "S": Services invoice
			- "M": Mixed/dual invoice (goods and services that are not accessory
			  to each other)

			The numeric suffix indicates the payment type (1=deposit,
			2=already paid, 3=subcontracting with direct payment,
			4=final after down payment, 5=subcontractor, 6=co-contractor,
			7=e-reporting, 8=multi-vendor, 9=bi-directional).

			S3 is public-sector only: a subcontractor bills the public buyer
			directly under the paiement direct arrangement.
		`),
		i18n.FR: here.Doc(`
			Code utilisé pour décrire le cadre de facturation de la facture. Le
			mode de facturation indique la nature des biens/services et le
			contexte de paiement.

			Les préfixes de code indiquent la nature de la facture :
			- "B" : Facture de biens
			- "S" : Facture de services
			- "M" : Facture mixte (biens et services qui ne sont pas accessoires
			  l'un de l'autre)

			Le suffixe numérique indique le type de paiement (1=dépôt,
			2=déjà payée, 3=sous-traitance avec paiement direct,
			4=définitive après acompte, 5=sous-traitant, 6=cotraitant,
			7=e-reporting, 8=multi-vendeurs, 9=bidirectionnelle).

			S3 est réservé à la sphère publique : un sous-traitant facture
			directement l'acheteur public au titre du paiement direct.
		`),
	},
	Values: []*cbc.Definition{
		{Code: BillingModeB1, Name: i18n.String{i18n.EN: "Goods - Standard invoice", i18n.FR: "Biens - Facture de dépôt"}},
		{Code: BillingModeB2, Name: i18n.String{i18n.EN: "Goods - Already paid invoice", i18n.FR: "Biens - Facture déjà payée"}},
		{Code: BillingModeB4, Name: i18n.String{i18n.EN: "Goods - Final invoice (after down payment)", i18n.FR: "Biens - Facture définitive (après acompte)"}},
		{Code: BillingModeB7, Name: i18n.String{i18n.EN: "Goods - E-reporting (VAT already collected)", i18n.FR: "Biens - E-reporting (TVA déjà collectée)"}},
		{Code: BillingModeB8, Name: i18n.String{i18n.EN: "Goods - Multi-vendor invoice", i18n.FR: "Biens - Facture multi-vendeurs de biens"}},
		{Code: BillingModeB9, Name: i18n.String{i18n.EN: "Goods - Bi-directional invoice", i18n.FR: "Biens - Facture bidirectionnelle de biens"}},
		{Code: BillingModeS1, Name: i18n.String{i18n.EN: "Services - Standard invoice", i18n.FR: "Services - Facture de dépôt"}},
		{Code: BillingModeS2, Name: i18n.String{i18n.EN: "Services - Already paid invoice", i18n.FR: "Services - Facture déjà payée"}},
		{Code: BillingModeS3, Name: i18n.String{i18n.EN: "Services - Subcontracting payment request with direct payment", i18n.FR: "Services - Demande de paiement de sous-traitance avec paiement direct"}},
		{Code: BillingModeS4, Name: i18n.String{i18n.EN: "Services - Final invoice (after down payment)", i18n.FR: "Services - Facture définitive (après acompte)"}},
		{Code: BillingModeS5, Name: i18n.String{i18n.EN: "Services - Subcontractor invoice", i18n.FR: "Services - Facture de sous-traitance"}},
		{Code: BillingModeS6, Name: i18n.String{i18n.EN: "Services - Co-contractor invoice", i18n.FR: "Services - Facture de cotraitance"}},
		{Code: BillingModeS7, Name: i18n.String{i18n.EN: "Services - E-reporting (VAT already collected)", i18n.FR: "Services - E-reporting (TVA déjà collectée)"}},
		{Code: BillingModeS8, Name: i18n.String{i18n.EN: "Services - Multi-vendor invoice", i18n.FR: "Services - Facture multi-vendeurs de services"}},
		{Code: BillingModeS9, Name: i18n.String{i18n.EN: "Services - Bi-directional invoice", i18n.FR: "Services - Facture bidirectionnelle de services"}},
		{Code: BillingModeM1, Name: i18n.String{i18n.EN: "Mixed - Standard invoice", i18n.FR: "Mixte - Facture de dépôt"}},
		{Code: BillingModeM2, Name: i18n.String{i18n.EN: "Mixed - Already paid invoice", i18n.FR: "Mixte - Facture déjà payée"}},
		{Code: BillingModeM4, Name: i18n.String{i18n.EN: "Mixed - Final invoice (after down payment)", i18n.FR: "Mixte - Facture définitive (après acompte)"}},
		{Code: BillingModeM8, Name: i18n.String{i18n.EN: "Mixed - Multi-vendor invoice (unit invoices not all Sx or Bx)", i18n.FR: "Mixte - Facture multi-vendeurs double, contenant des factures unitaires qui ne sont pas toutes Sx ou Bx"}},
		{Code: BillingModeM9, Name: i18n.String{i18n.EN: "Mixed - Bi-directional invoice", i18n.FR: "Mixte - Facture bidirectionnelle double"}},
	},
}

// BillingModeExtension adds the addon to the usage of ExtBillingMode and
// returns it, for the addon to include in its extensions.
func BillingModeExtension(addon cbc.Key) *cbc.Definition {
	if !slices.Contains(ExtBillingMode.Usage.Keys, addon) {
		ExtBillingMode.Usage.Keys = append(ExtBillingMode.Usage.Keys, addon)
	}
	return ExtBillingMode
}
