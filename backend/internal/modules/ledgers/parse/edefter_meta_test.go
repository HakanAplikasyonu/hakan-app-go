package parse

import (
	"strings"
	"testing"
)

// EDefterYevmiyeXML is a small yevmiye of the fixture VKN (header only).
func edefterXML(entriesType, start, end, vkn string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<edefter:defter xmlns:edefter="http://www.edefter.gov.tr" xmlns:xbrli="http://www.xbrl.org/2003/instance" xmlns:gl-cor="http://www.xbrl.org/int/gl/cor/2006-10-25" xmlns:gl-bus="http://www.xbrl.org/int/gl/bus/2006-10-25">
 <xbrli:xbrl>
  <gl-cor:accountingEntries>
   <gl-cor:documentInfo>
    <gl-cor:entriesType>` + entriesType + `</gl-cor:entriesType>
    <gl-cor:uniqueID>YEV202601000001</gl-cor:uniqueID>
    <gl-cor:periodCoveredStart>` + start + `</gl-cor:periodCoveredStart>
    <gl-cor:periodCoveredEnd>` + end + `</gl-cor:periodCoveredEnd>
   </gl-cor:documentInfo>
   <gl-cor:entityInformation>
    <gl-bus:organizationIdentifiers>
     <gl-bus:organizationIdentifier>` + vkn + `</gl-bus:organizationIdentifier>
     <gl-bus:organizationDescription>Kurum Unvanı</gl-bus:organizationDescription>
    </gl-bus:organizationIdentifiers>
   </gl-cor:entityInformation>
   <gl-cor:entryHeader><gl-cor:entryDetail><gl-cor:account><gl-cor:accountMainID>100</gl-cor:accountMainID></gl-cor:account>
    <gl-cor:amount>10</gl-cor:amount><gl-cor:debitCreditCode>D</gl-cor:debitCreditCode></gl-cor:entryDetail></gl-cor:entryHeader>
  </gl-cor:accountingEntries>
 </xbrli:xbrl>
</edefter:defter>`
}

func beratXML(entriesType, vkn string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<edefter:berat xmlns:edefter="http://www.edefter.gov.tr" xmlns:xbrli="http://www.xbrl.org/2003/instance" xmlns:gl-cor="http://www.xbrl.org/int/gl/cor/2006-10-25" xmlns:gl-bus="http://www.xbrl.org/int/gl/bus/2006-10-25" xmlns:xades="http://uri.etsi.org/01903/v1.3.2#">
 <xbrli:xbrl><gl-cor:accountingEntries>
  <gl-cor:documentInfo>
   <gl-cor:entriesType>` + entriesType + `</gl-cor:entriesType>
   <gl-cor:uniqueID>GIB202601000123</gl-cor:uniqueID>
   <gl-cor:periodCoveredStart>2026-01-01</gl-cor:periodCoveredStart>
   <gl-cor:periodCoveredEnd>2026-01-31</gl-cor:periodCoveredEnd>
  </gl-cor:documentInfo>
  <gl-cor:entityInformation><gl-bus:organizationIdentifiers>
   <gl-bus:organizationIdentifier>` + vkn + `</gl-bus:organizationIdentifier>
  </gl-bus:organizationIdentifiers></gl-cor:entityInformation>
 </gl-cor:accountingEntries></xbrli:xbrl>
 <ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"><ds:Object><xades:QualifyingProperties><xades:SignedProperties><xades:SignedSignatureProperties>
  <xades:SigningTime>2026-04-20T10:11:12</xades:SigningTime>
 </xades:SignedSignatureProperties></xades:SignedProperties></xades:QualifyingProperties></ds:Object></ds:Signature>
</edefter:berat>`
}

const fixtureVKN = "1288331521"

func TestReadEDefterMeta(t *testing.T) {
	m := ReadEDefterMeta("defter.xml", []byte(edefterXML("journal", "2026-01-01", "2026-01-31", fixtureVKN)))
	if m.Kind != KindYevmiye || m.Period != "2026-01" || m.PeriodEnd != "2026-01" || m.TaxID != fixtureVKN || m.BeratID != "" {
		t.Fatalf("yevmiye: %+v", m)
	}
	m = ReadEDefterMeta("x.xml", []byte(edefterXML("ledger", "2026-01-01", "2026-03-31", fixtureVKN)))
	if m.Kind != KindKebir || m.Period != "2026-01" || m.PeriodEnd != "2026-03" {
		t.Fatalf("kebir: %+v", m)
	}
	m = ReadEDefterMeta("GIB-"+fixtureVKN+"-202601-KB-000000.xml", []byte(beratXML("ledger", fixtureVKN)))
	if m.Kind != KindBerat || m.BeratOf != BeratOfKebir || m.BeratID != "GIB202601000123" || m.BeratDate != "2026-04-20" || m.Period != "2026-01" {
		t.Fatalf("kebir berat: %+v", m)
	}
	m = ReadEDefterMeta("b.xml", []byte(beratXML("journal", fixtureVKN)))
	if m.Kind != KindBerat || m.BeratOf != BeratOfYevmiye || m.TaxID != fixtureVKN {
		t.Fatalf("yevmiye berat: %+v", m)
	}
	// Content without header: the GİB name tells.
	m = ReadEDefterMeta(fixtureVKN+"-202602-YB-000001.xml", []byte(`<?xml version="1.0"?><root/>`))
	if m.Kind != KindBerat || m.BeratOf != BeratOfYevmiye || m.Period != "2026-02" || m.TaxID != fixtureVKN {
		t.Fatalf("by name: %+v", m)
	}
	m = MetaFromName("GIB-" + fixtureVKN + "-202603-KB-000000.pdf")
	if m.Kind != KindOther || m.Period != "2026-03" || m.TaxID != fixtureVKN {
		t.Fatalf("pdf: %+v", m)
	}
	if m := MetaFromName("rapor.pdf"); m.Kind != "" || m.Period != "" {
		t.Fatalf("unknown pdf: %+v", m)
	}
	// Not an e-defter: no kind from the content, not a panic.
	if m := ReadEDefterMeta("a.xml", []byte(strings.Repeat("<", 10))); m.Kind != KindOther {
		t.Fatalf("junk: %+v", m)
	}
}

func TestDetectFormatPDF(t *testing.T) {
	if f := DetectFormat("berat.pdf", []byte("%PDF-1.7\n\x00\x01")); f != "pdf" {
		t.Fatalf("pdf: %q", f)
	}
}
