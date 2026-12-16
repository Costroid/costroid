// Command infra-token answers the azurerm provider's request for an access
// token with an unsigned one, so a golden plan of Azure resources is made
// with no Azure account and no network. A golden's provider block names it:
//
//	provider "azurerm" {
//	  features {}
//	  subscription_id                 = "00000000-0000-0000-0000-000000000000"
//	  tenant_id                       = "00000000-0000-0000-0000-000000000000"
//	  use_msi                         = true
//	  msi_endpoint                    = "http://127.0.0.1:8799/metadata/identity/oauth2/token"
//	  resource_provider_registrations = "none"
//	}
//
// A plan made with -refresh=false reads nothing from Azure, so the token is
// never sent anywhere. scripts/infra-goldens.sh starts the command and stops
// it when the plans are written.
package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strconv"
	"time"
)

func main() {
	address := flag.String("listen", "127.0.0.1:8799", "the address to answer on")
	flag.Parse()
	encode := func(v any) string {
		data, err := json.Marshal(v)
		if err != nil {
			log.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(data)
	}
	zero := "00000000-0000-0000-0000-000000000000"
	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		now := time.Now().Unix()
		token := encode(map[string]string{"alg": "none", "typ": "JWT"}) + "." +
			encode(map[string]any{"oid": zero, "tid": zero, "appid": zero, "sub": zero, "exp": now + 86400, "aud": "https://management.azure.com/"}) + ".unsigned"
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"access_token": token, "refresh_token": "", "token_type": "Bearer", "resource": "https://management.azure.com/",
			"expires_in": "86400", "expires_on": strconv.FormatInt(now+86400, 10), "not_before": strconv.FormatInt(now, 10),
		})
	})
	log.Fatal(http.ListenAndServe(*address, nil))
}
