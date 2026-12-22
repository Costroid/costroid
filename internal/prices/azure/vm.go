package azure

import (
	"slices"
	"strings"
)

// VMSystem answers the system of the VM a product of the service Virtual
// Machines sells, "Linux" or "Windows", and "" for a product that is no VM.
//
// The API states one size under several products and has no field for the
// system, so the product's name is all that tells them apart. The names
// have no one form: "Virtual Machines Dsv5 Series" has "Virtual Machines
// Dsv5 Series Windows" beside it, "DCasv7 Series VM" has "DCasv7 Series
// Windows VM", and one Windows product ends in " Win". Azure's older Cloud
// Services runs on the same sizes at a price of its own, under "Basv2 Series
// Cloud Services" or "Eadsv5 Series CloudServices". So the words of the name
// are read, not its start or its end.
func VMSystem(productName string) string {
	words := strings.Fields(strings.ToLower(productName))
	name := strings.Join(words, " ")
	has := func(word string) bool { return slices.Contains(words, word) }
	switch {
	case has("cloudservices") || strings.Contains(name, "cloud services"):
		return ""
	case has("dedicatedhost") || strings.Contains(name, "dedicated host"):
		return ""
	case has("windows") || has("win"):
		return "Windows"
	}
	return "Linux"
}
