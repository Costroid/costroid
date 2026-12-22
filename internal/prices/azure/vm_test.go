package azure

import "testing"

// TestAVMsSystemIsReadFromTheWordsOfItsProduct names a product of each form
// Azure's price list has. The names are the API's own.
func TestAVMsSystemIsReadFromTheWordsOfItsProduct(t *testing.T) {
	for product, want := range map[string]string{
		"Virtual Machines Dsv5 Series":                 "Linux",
		"Virtual Machines Dsv5 Series Windows":         "Windows",
		"Virtual Machines ECasv6 series":               "Linux",
		"Virtual Machines ECadsv6 series Linux":        "Linux",
		"Virtual Machines ECadsv6 series Windows":      "Windows",
		"Virtual Machines Esv7-series Linux":           "Linux",
		"Virtual Machines Esv7-series Windows":         "Windows",
		"ECasv5-series Linux":                          "Linux",
		"ECasv5-series Windows":                        "Windows",
		"DCasv7 Series VM":                             "Linux",
		"DCasv7 Series Windows VM":                     "Windows",
		"Virtual Machines NCCadsv5 Srs":                "Linux",
		"Virtual Machines NCCadsv5 Srs Win":            "Windows",
		"Virtual Machines DSv2 promo Series Windows":   "Windows",
		"Basv2 Series Cloud Services":                  "",
		"Eadsv5 Series CloudServices":                  "",
		"Dasv4 Series Dedicated Host":                  "",
		"ECasv5 series DedicatedHost":                  "",
		"Virtual Machines Winsv5 Series":               "Linux",
		"Virtual Machines Dsv5 Series Cloud  Services": "",
	} {
		if got := VMSystem(product); got != want {
			t.Errorf("%s: %q, want %q", product, got, want)
		}
	}
}
