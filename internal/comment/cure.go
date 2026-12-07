package comment

import (
	"fmt"
	"sync"

	"github.com/Costroid/costroid/internal/catalog"
)

// namesPage is the section of the configuration page on prices.models.
const namesPage = "https://docs.costroid.com/configuration#name-a-model-a-gateway-or-a-cloud-renames"

// embedded is the catalog this binary carries, parsed once and only for a
// rows file with a model the fallback tier priced.
var embedded = sync.OnceValues(catalog.Load)

// suggested is the model a cloud's shape of name reads as, as provider/model,
// when the name's rows were priced on one sheet and that is the model's
// sheet. It is empty for a name not shown, a name of no such shape, and a
// name whose rows were priced on several sheets, since an entry names one.
func suggested(name Data, sheets map[string]struct{}) Data {
	if name == notShown || len(sheets) != 1 {
		return ""
	}
	pinned, err := embedded()
	if err != nil {
		return ""
	}
	target, found := pinned.Suggest(string(name))
	if _, ours := sheets[target.Provider]; !found || !ours {
		return ""
	}
	return Clean(target.String())
}

// cureSentences say, once for each model the fallback tier priced because
// the catalog does not name it, where a team names the model it is. A model
// whose name a cloud's shape reads as a catalog model is given that model,
// which nothing prices by. A name not shown gets no sentence.
func (f FallbackRows) cureSentences() []string {
	var sentences []string
	for _, model := range f.Models {
		if model.Name == notShown {
			continue
		}
		sentence := fmt.Sprintf("If %s is a name your gateway or cloud gives a model, say which model it is under [`prices.models`](%s) in `costroid.yml`.",
			model.Name.Code(), namesPage)
		if model.Suggested != "" {
			sentence += fmt.Sprintf(" It reads as %s.", model.Suggested.Code())
		}
		sentences = append(sentences, sentence)
	}
	return sentences
}
