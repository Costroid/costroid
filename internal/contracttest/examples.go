// Package contracttest holds examples of integration/v0.7 of
// Costroid/costroid-schemas, the contract Costroid and Costroid Platform
// share, for the tests that hold Costroid's senders and costroid serve to it.
// Each example is the published file, byte for byte, held to its SHA-256.
package contracttest

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// Held is one published example: the file's bytes and their SHA-256.
type Held struct {
	SHA256, Body string
}

// Example returns the example held under name, its path in the version's
// examples directory, and fails the test when none is held or its bytes are
// not the published file's.
func Example(t testing.TB, name string) []byte {
	t.Helper()
	held, found := Examples[name]
	if !found {
		t.Fatalf("no example %s is held", name)
	}
	if sum := sha256.Sum256([]byte(held.Body)); hex.EncodeToString(sum[:]) != held.SHA256 {
		t.Fatalf("the example %s is not the published file", name)
	}
	return []byte(held.Body)
}

// Examples are the examples the tests send and read, each under its path in
// the version's examples directory.
var Examples = map[string]Held{
	"CredentialAttestation.json": {
		SHA256: "47406b1a488bfef4ad89ac684f9ba9d47fadc7dc7f20ed9f8a091c11d63dd009",
		Body: `{
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "repo": "github.com/example/widgets",
  "run_id": "16873409921",
  "run_attempt": "1",
  "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
  "attested_by": {
    "run_id": "16873410388",
    "run_attempt": "1",
    "ref": "refs/heads/main"
  }
}
`,
	},
	"CredentialAttestationBody.json": {
		SHA256: "4df88748eb27c192b53231b11a151ae53b0212258368d6dc86c7e790ffdd23d9",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
}
`,
	},
	"CredentialCase.a-later-attempt-gets-a-key-of-its-own.json": {
		SHA256: "71902fa8a422c6b473bac3d764d632e3777aab147d169aa79582d2c6d24ceec2",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T10:10:12Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "2",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236/16873409921/2",
    "iat": 1791972600,
    "exp": 1791972900,
    "jti": "example-d4a90b13",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873478830",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": null,
  "effect": "stored"
}
`,
	},
	"CredentialCase.first-attestation.json": {
		SHA256: "3a0ef7031bd7ef3c8cc8ae1188a08239ebe83a5b8816f52bab2c9ac4a581b851",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": null,
  "effect": "stored"
}
`,
	},
	"CredentialCase.first-spend-from-the-closing-run.json": {
		SHA256: "6a82bb3ecf048d52ca831b9800f7d7d5b50e2901a4442cb0bb88e54c2bd8f825",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": null,
  "effect": "stored"
}
`,
	},
	"CredentialCase.retry-of-the-attestation.json": {
		SHA256: "441f323bddf60596d789071c2b2dc4349ead90201b713a7ea6e67332c7c8cd82",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:31Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": null,
  "effect": "unchanged"
}
`,
	},
	"CredentialCase.retry-of-the-spend.json": {
		SHA256: "877d0dbb8ebe1cda24d8380e418ade3ce99ef8c311b65a667b1fb9f958ca6e4b",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:26Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": null,
  "effect": "unchanged"
}
`,
	},
	"CredentialCase.the-same-figure-from-a-closing-run-run-again.json": {
		SHA256: "7c4f1098e5e7e1b62f85eb4f9ec54b09aa1a62281a16286e8a14c47c6e9d617f",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:57:30Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971820,
    "exp": 1791972120,
    "jti": "example-73e1a5c8",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "2",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": null,
  "effect": "unchanged"
}
`,
	},
	"CredentialRefusal.AUTH_TOKEN_SCOPE.json": {
		SHA256: "02324efa00e9d4990966dc5e337d979e40082e4c45d36b6e135e3a72aace1b32",
		Body: `{
  "error": {
    "code": "AUTH_TOKEN_SCOPE",
    "message": "The token lacks the credentials:write scope."
  }
}
`,
	},
	"CredentialRefusal.CREDENTIAL_ATTESTED_ELSEWHERE.json": {
		SHA256: "8555aa912f022f9f68637440aea9111205d3070422eaed42bb63ba8f2a75f247",
		Body: `{
  "error": {
    "code": "CREDENTIAL_ATTESTED_ELSEWHERE",
    "message": "The key is attested for run 16873409921, attempt 1."
  }
}
`,
	},
	"CredentialRefusal.CREDENTIAL_ATTESTING_RUN_USED.json": {
		SHA256: "c068a6f4b5bbcf97e1d581fc85f274d123475bbd8e834bdfd3713b837dd16972",
		Body: `{
  "error": {
    "code": "CREDENTIAL_ATTESTING_RUN_USED",
    "message": "Run 16873410388, attempt 1, has attested a key already."
  }
}
`,
	},
	"CredentialRefusal.CREDENTIAL_NOT_ATTESTED.json": {
		SHA256: "3451e163bf5e3c9e297649daa82371afc1107bf761eb4f1966cf4d16b531c614",
		Body: `{
  "error": {
    "code": "CREDENTIAL_NOT_ATTESTED",
    "message": "The key holds no attestation for this run and attempt, so no figure is taken."
  }
}
`,
	},
	"CredentialRefusal.CREDENTIAL_RUN_UNPROTECTED.json": {
		SHA256: "49ce0315666d753c2e57b84f725664e766076d34478594a65a3ead0a9ef9b969",
		Body: `{
  "error": {
    "code": "CREDENTIAL_RUN_UNPROTECTED",
    "message": "The run token's event_name is pull_request. A key is attested by a workflow_run run of a protected branch."
  }
}
`,
	},
	"CredentialRefusal.CREDENTIAL_SPEND_HELD.json": {
		SHA256: "4a638ab5fea3c5bf2f18649ee99a9bafcf49e192e4e76d4cb6bbd8edd1298891",
		Body: `{
  "error": {
    "code": "CREDENTIAL_SPEND_HELD",
    "message": "The key holds a spend already."
  }
}
`,
	},
	"CredentialRefusal.INSTALLATION_NOT_BOUND.json": {
		SHA256: "6b02642ddfb1bf9ff094494b662eabd7cee1827b37001c1d9684427c65a0ff07",
		Body: `{
  "error": {
    "code": "INSTALLATION_NOT_BOUND",
    "message": "This tenant holds no active binding of github-owner:7204411."
  }
}
`,
	},
	"CredentialRefusal.INSTALLATION_PROOF_KEYS_UNAVAILABLE.json": {
		SHA256: "738f6d8ff1e3a71cc3ed53090e9b5d6146b9cb80fd1b655f1d0b344b6aadf4ff",
		Body: `{
  "error": {
    "code": "INSTALLATION_PROOF_KEYS_UNAVAILABLE",
    "message": "The issuer's key set cannot be read. Retry inside the proof's window."
  }
}
`,
	},
	"CredentialRefusal.RUN_TOKEN_INVALID.json": {
		SHA256: "37d31cd5d2beabaf64f0a084e291cdd0691101487f3fe8c8716c4f978abd4d8b",
		Body: `{
  "error": {
    "code": "RUN_TOKEN_INVALID",
    "message": "The run token is not valid for this attestation's audience."
  }
}
`,
	},
	"CredentialRefusal.RUN_TOKEN_INVALID.spend.json": {
		SHA256: "e5c7939189b44d2dd0f0004b360e05325d2dddb94577879852d15f58a94d3238",
		Body: `{
  "error": {
    "code": "RUN_TOKEN_INVALID",
    "message": "The run token is not valid for this spend's audience."
  }
}
`,
	},
	"CredentialRefusal.RUN_TOKEN_OWNER_MISMATCH.json": {
		SHA256: "2bc3493e137f98a275041d258878a06a9c7af21ee4a8b8cfbab7ac297062e03a",
		Body: `{
  "error": {
    "code": "RUN_TOKEN_OWNER_MISMATCH",
    "message": "The run token names another owner than github-owner:7204411."
  }
}
`,
	},
	"CredentialRefusal.TOOL_INPUT_INVALID.json": {
		SHA256: "b8903e7272396095f5c60f8d131ea47552fb593f991db00278bae60f935a8570",
		Body: `{
  "error": {
    "code": "TOOL_INPUT_INVALID",
    "message": "The key id in the path is malformed, a header is missing or malformed, or the body is not an attestation of this version."
  }
}
`,
	},
	"CredentialRefusal.TOOL_INPUT_INVALID.spend.json": {
		SHA256: "e3a794552218b9b1eee262e29b6acf74c2d1be102fb18d4df81758ac8d04532b",
		Body: `{
  "error": {
    "code": "TOOL_INPUT_INVALID",
    "message": "The key id in the path is malformed, a header is missing or malformed, or the body is not a spend of this version."
  }
}
`,
	},
	"CredentialRunTokenClaims.json": {
		SHA256: "4bcc8384ba0f659f53381ad9982ec27ae0c3fe8af244628413c39d81b32336e3",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"CredentialRunTokenClaims.spend.json": {
		SHA256: "c59a46e41d682c98202b8e6384715f64e4f888aa2fc82f6c78d3d95fc9624f47",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
  "iat": 1791971220,
  "exp": 1791971520,
  "jti": "example-9e27b4f5",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873452107",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"CredentialSpend.json": {
		SHA256: "d8607c7d9a044dd6a8244619d4e6c330a9d549ef3fee84e0ab5e008596805d68",
		Body: `{
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "repo": "github.com/example/widgets",
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": "0.412",
  "attested_by": {
    "run_id": "16873452107",
    "run_attempt": "1",
    "ref": "refs/heads/main"
  }
}
`,
	},
	"CredentialSpendBody.json": {
		SHA256: "7ef0f70fb09b26ab6465788bd5f973138001759ad1573b1cf2640d2d81454d9f",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": "0.412"
}
`,
	},
	"Error.not-mounted.json": {
		SHA256: "70c2c56d1ce894c5020ab8a6bea7b081e00fb437fc39453ce478c431820514ae",
		Body: `{
  "error": {
    "code": "NOT_FOUND",
    "message": "No such route."
  }
}
`,
	},
	"ExportRunTokenClaims.json": {
		SHA256: "15258ccf41e68be6d6c2a9f333ea45ab4f7f7e028f4621e06581eb6132873ccb",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"ExportRunTokenClaims.pull-request-target.json": {
		SHA256: "ac2bbc25b70f83cbf7ee1b9700ba2124b5b75cd8dfd7b516a605f2245549575e",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-1e5b9c30",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873421764",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "event_name": "pull_request_target"
}
`,
	},
	"FocusRow.export-body.csv": {
		SHA256: "455828212c943e1efb518a2b9554290408a4523c491a695e83ed9a88e9b2832b",
		Body: `BilledCost,BillingAccountId,BillingAccountName,BillingCurrency,BillingPeriodEnd,BillingPeriodStart,ChargeCategory,ChargeClass,ChargeDescription,ChargeFrequency,ChargePeriodEnd,ChargePeriodStart,ConsumedQuantity,ConsumedUnit,ContractedCost,ContractedUnitPrice,EffectiveCost,HostProviderName,InvoiceIssuerName,ListCost,ListUnitPrice,PricingCategory,PricingQuantity,PricingUnit,RegionId,RegionName,ServiceCategory,ServiceName,ServiceProviderName,ServiceSubcategory,SkuId,SkuMeter,SkuPriceId,SubAccountId,SubAccountName,Tags,x_CostroidCatalogVersion,x_CostroidOvershootBound,x_CostroidRowId,x_CostroidServiceTier
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 input_uncached tokens,Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,1840,Tokens,0.00552,3,0.00552,Example AI,Example AI,0.00552,3,Standard,0.00184,1000000 Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/input_uncached,input_uncached,example-ai/example-large-1/input_uncached/standard,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,006b9eb04b3dee635293020adccd07409804485a6bc3f3fb99f71c3989ca0ce8,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 cache_read tokens,Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,120000,Tokens,0.036,0.3,0.036,Example AI,Example AI,0.036,0.3,Standard,0.12,1000000 Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/cache_read,cache_read,example-ai/example-large-1/cache_read/standard,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,9bc68738b8af2229f16674b750a3dd94aa0a73e7ce46936ac70c38bd09702f23,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 cache_write_5m tokens,Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,6000,Tokens,0.0225,3.75,0.0225,Example AI,Example AI,0.0225,3.75,Standard,0.006,1000000 Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/cache_write_5m,cache_write_5m,example-ai/example-large-1/cache_write_5m/standard,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,ef1e967d74683ebb75c21ae447ff8985f085fd2615a269027090f4903ba86775,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 cache_write_1h tokens,Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,2000,Tokens,0.012,6,0.012,Example AI,Example AI,0.012,6,Standard,0.002,1000000 Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/cache_write_1h,cache_write_1h,example-ai/example-large-1/cache_write_1h/standard,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,ea49985bd4d0ae1550ed88726e98d5619a8cf50c8560cba38097c360c3991bae,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 cache_write_30m tokens; cache lifetime assumed,Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,4000,Tokens,0.015,3.75,0.015,Example AI,Example AI,0.015,3.75,Standard,0.004,1000000 Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/cache_write_30m,cache_write_30m,example-ai/example-large-1/cache_write_30m/standard,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/assumed_ttl"":""30m"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,0cc5ce2f7ac63cbcda508e51ddcd28a78e457fd03252ebd7020fb9e3a2a46b80,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 output tokens,Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,912,Tokens,0.01368,15,0.01368,Example AI,Example AI,0.01368,15,Standard,0.000912,1000000 Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/output,output,example-ai/example-large-1/output/standard,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,270f978b5d7da2687877473cb11f1be1236e2b8e1c5fac5dc8847c38ae4657a3,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,"example-large-1 reasoning_output tokens, informational",Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,340,Informational Tokens,0,0,0,Example AI,Example AI,0,0,Standard,340,Informational Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/reasoning_output,reasoning_output,example-ai/example-large-1/reasoning_output/informational,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,8fbe3c38342d1b4495e0edc86b8c32062094e29c07ff80ae711e645ec60e00d6,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,"example-large-1 cached_input_reported tokens, informational",Usage-Based,2026-10-14T09:31:08Z,2026-10-14T09:31:02Z,120000,Informational Tokens,0,0,0,Example AI,Example AI,0,0,Standard,120000,Informational Tokens,,,AI and Machine Learning,Example AI API,Example AI,Generative AI,example-ai/example-large-1/cached_input_reported,cached_input_reported,example-ai/example-large-1/cached_input_reported/informational,f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778,CI,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""agent_stream"",""costroid/cost_basis"":""measured"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""gateway-precheck"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,4.5,63a416899daf1f5a484878611358c430686e20560202b4fd344529b465aa21a7,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 output tokens,Usage-Based,2026-10-14T10:02:20Z,2026-10-14T10:02:11Z,2,Credits,0.036,15,0,Example AI,Example AI,0.036,15,Standard,0.0024,1000000 Tokens,,,AI and Machine Learning,Example Code,Example AI,Generative AI,example-ai/example-large-1/output,output,example-ai/example-large-1/output/standard,,,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""provider_report"",""costroid/cost_basis"":""list_equivalent"",""costroid/attribution_grade"":""windowed"",""costroid/enforcement_grade"":""provider"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,,4e278feb59f937685f69eb0f84af3b897119e258ca38c3f051f37f6d29df4c24,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,self-hosted-1 output tokens,Usage-Based,2026-10-14T11:15:52Z,2026-10-14T11:15:40Z,50000,Tokens,0.01,0.2,0.01,Example Inc,Example Inc,0.01,0.2,Standard,0.05,1000000 Tokens,,,AI and Machine Learning,Self-hosted inference,Example Inc,Generative AI,example-inc/self-hosted-1/output,output,example-inc/self-hosted-1/output/gpu-a,gateway-key-ci,,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""self-hosted-1"",""costroid/cost_source"":""otlp"",""costroid/cost_basis"":""derived"",""costroid/attribution_grade"":""exact"",""costroid/enforcement_grade"":""none"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",,,060e17b9dd7ad489a03e9ece110f6b0599f42420d877bf59919e65cdbc656bb8,standard
0,org-example-0001,Example Inc,USD,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,Usage,,example-large-1 cache_write_12h tokens,Usage-Based,2026-10-14T10:02:20Z,2026-10-14T10:02:11Z,1000,Tokens,0.0075,7.5,0,Example AI,Example AI,0.0075,7.5,Standard,0.001,1000000 Tokens,,,AI and Machine Learning,Example Code,Example AI,Generative AI,example-ai/example-large-1/cache_write_12h,cache_write_12h,example-ai/example-large-1/cache_write_12h/standard,,,"{""costroid/repo"":""github.com/example/widgets"",""costroid/pr"":""1423"",""costroid/commit_sha"":""4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"",""costroid/workflow_run_id"":""16873409921"",""costroid/session_id"":""4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"",""costroid/agent"":""example-agent"",""costroid/agent_version"":""2.1.4"",""costroid/model"":""example-large-1"",""costroid/cost_source"":""provider_report"",""costroid/cost_basis"":""list_equivalent"",""costroid/attribution_grade"":""windowed"",""costroid/enforcement_grade"":""provider"",""costroid/run_identity"":""token_verified"",""costroid/work_item"":""ENG-142"",""costroid/arm"":""b"",""costroid/team"":""platform"",""costroid/repo_visibility"":""public""}",0.1.0,,9f897c12794342afb5dae423493b5c7c498fe57fea8ca0a4692c6d0c90f11b3a,standard
`,
	},
	"Identity.json": {
		SHA256: "4271ec30826ce53d81093823ecc03fea99bcde9c0ddb338f6d8b8803432d2e33",
		Body: `{
  "contract": { "version": "0.7", "tag_set": "tags/v0.5", "focus_row": "focus-row/v0.6" },
  "tenant": { "id": "org_01JEXAMPLE0001", "name": "Example Inc", "region": "eu" },
  "account": { "id": "acct_01JEXAMPLE0001", "role": "admin" },
  "token": {"id":"tok_01JEXAMPLE0001","scopes":["identity:read","rows:write","merges:write","credentials:write","reconciliations:write","quotas:read"],"created_at":"2026-10-01T08:00:00Z","expires_at":"2027-01-01T08:00:00Z","last_used_at":"2026-10-14T11:20:03Z"},
  "installations": [
    { "id": "github:58120394", "tenant_id": "org_01JEXAMPLE0001", "owner_id": "7204411", "status": "active", "proof_kind": "app_attestation", "bound_at": "2026-10-01T08:02:11Z", "proven_at": "2026-10-01T08:02:00Z", "ended_at": null }
  ]
}
`,
	},
	"IngestCase.a-stated-pull-request-under-pull-request-target.json": {
		SHA256: "40497bce4c76cb5358fbe48de0eab06160c02526d95e029df6f89461234f8fec",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-1e5b9c30",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873421764",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "event_name": "pull_request_target"
  },
  "rows": [
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873421764",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    }
  ],
  "refusal": null,
  "effect": "ingested"
}
`,
	},
	"IngestCase.rows-of-the-tokens-pull-request.json": {
		SHA256: "980447bc50cda7ee9a69b4a3e6eead7206b6eba8cebd69f6d82175286c711c46",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-7c41d2e9",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "event_name": "pull_request"
  },
  "rows": [
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    },
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    }
  ],
  "refusal": null,
  "effect": "ingested"
}
`,
	},
	"KeyId.json": {
		SHA256: "cc7dc7b39f18c0dbd35b63648c031b27d82333b2c6373018602d9ea1a02f3c80",
		Body: `"f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778"
`,
	},
	"RunTokenClaims.json": {
		SHA256: "15258ccf41e68be6d6c2a9f333ea45ab4f7f7e028f4621e06581eb6132873ccb",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"RunTokenClaims.upper-case-repository.json": {
		SHA256: "4561a218ce6e0b65352e7a1bf569d0c8d565b1d90bc661a2483e4205c3ed45cf",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:Example/Widgets:pull_request",
  "repository": "Example/Widgets",
  "repository_id": "903114",
  "repository_owner": "Example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"rejected/CredentialAttestationBody.TOOL_INPUT_INVALID.pull-request-key.json": {
		SHA256: "f2c035ba71acb60dcf87d690b8bbd45abb133cf30b2ddfca3d1cefc9d100a419",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
  "pull_request": 1423
}
`,
	},
	"rejected/CredentialAttestationBody.TOOL_INPUT_INVALID.run-attempt-as-a-number.json": {
		SHA256: "51781a23765d8a098223a2a399f934a47a0453c17e0e85b686d51d63da318d74",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": 1,
  "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
}
`,
	},
	"rejected/CredentialAttestationBody.TOOL_INPUT_INVALID.short-head.json": {
		SHA256: "829d6df009279c4ab15563232a55e8329cc10d94de7d46cd70f89eb569b0eeb4",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "head_sha": "4b1e0c9d27f3"
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_ATTESTED_ELSEWHERE.another-attesting-run.json": {
		SHA256: "67b46db92d61832a37470b55b52373932bfaa6f247701d2801059fc91a5f4c79",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T10:30:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791973800,
    "exp": 1791974100,
    "jti": "example-0a7d3f66",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873499001",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_ATTESTED_ELSEWHERE",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_ATTESTED_ELSEWHERE.another-run.json": {
		SHA256: "b12cd27c2dfea186e261c51bb4a8ff8acf50717f7374e584234d5a2d491a42a1",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T10:30:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873498876",
    "run_attempt": "1",
    "head_sha": "6a0f3d2c9e8b71a4f5d0c3b2a1e9f8d7c6b5a493"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873498876/1",
    "iat": 1791973800,
    "exp": 1791974100,
    "jti": "example-b2c57e09",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873499001",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_ATTESTED_ELSEWHERE",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_ATTESTING_RUN_USED.a-second-key.json": {
		SHA256: "681c7e3272db509f01e4e0b02c5f5a1f18b3b285a6010e1b76b0ced5d4c18fcb",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:28:05Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236/16873409921/1",
    "iat": 1791970060,
    "exp": 1791970360,
    "jti": "example-4f8e2c71",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_ATTESTING_RUN_USED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_ATTESTING_RUN_USED.another-head-for-the-same-key.json": {
		SHA256: "959e8841f108387828d0841ce1fa9fbb52bb2c4330ac378ce4f8a8b3a0dbd8d3",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:48Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "6a0f3d2c9e8b71a4f5d0c3b2a1e9f8d7c6b5a493"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_ATTESTING_RUN_USED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_ATTESTING_RUN_USED.both-409s-apply.json": {
		SHA256: "8bf1fcb99aacfe85350f35cde2274dbc4bfaf81c575f95fccd72662793548d1e",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T10:10:30Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236/16873409921/1",
    "iat": 1791972600,
    "exp": 1791972900,
    "jti": "example-77d2a1c9",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      },
      {
        "key_id": "0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "2",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873478830",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_ATTESTING_RUN_USED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_NOT_ATTESTED.a-spend-for-another-attempt.json": {
		SHA256: "7f05175b3b442d525243b781288b44a590098f67c85a65898889375b9142ddb5",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "2",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/2/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-3a9c0e51",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_NOT_ATTESTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_NOT_ATTESTED.a-spend-for-another-run.json": {
		SHA256: "5a3eb18b9111a8abfe6f64c96ddf8b548ee17c68db2e035259da7de5efbafdab",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873498876",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873498876/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-8d14b2e7",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_NOT_ATTESTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_NOT_ATTESTED.before-the-spend-held.json": {
		SHA256: "74e68392d5d4dd672bad78611817fefb7216a2b1cdb57c656c5c6bb29465c009",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "2",
    "currency": "USD",
    "spend": "0.519"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/2/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-a0c37e92",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": "CREDENTIAL_NOT_ATTESTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_NOT_ATTESTED.no-attestation.json": {
		SHA256: "84ff3fb59c076d01dadbdb5f1c5c476d2b6760d6b94692fec211b90528626dcb",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_NOT_ATTESTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.a-pull-request-token-for-a-held-key.json": {
		SHA256: "8f20f36cddf145739257955d8eedea4a3f2a5a8f285860988d35a63a0942aa37",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:26:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791969960,
    "exp": 1791970260,
    "jti": "example-c1d8e4a0",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "ref_type": "branch",
    "ref_protected": "false",
    "event_name": "pull_request",
    "workflow_ref": "example/widgets/.github/workflows/agent.yml@refs/pull/1423/merge",
    "base_ref": "main",
    "head_ref": "feature/retry-budget"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.a-pull-request-token.json": {
		SHA256: "9a4f418cd6405a94959f9fc907afbcd298a8287aa9af371f358263a31c4450cc",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:26:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791969960,
    "exp": 1791970260,
    "jti": "example-c1d8e4a0",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "ref_type": "branch",
    "ref_protected": "false",
    "event_name": "pull_request",
    "workflow_ref": "example/widgets/.github/workflows/agent.yml@refs/pull/1423/merge",
    "base_ref": "main",
    "head_ref": "feature/retry-budget"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.pull-request-target-on-a-protected-branch-attestation.json": {
		SHA256: "f36dee3505c0b5b5a23bd4c57c35e1f9185787586ebfcb134d48126aca5baa12",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "pull_request_target",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.pull-request-target-on-a-protected-branch-spend.json": {
		SHA256: "8e31eb9a46a15c25e1493f0be809307b3af844499b798d060b7463ce24a52e87",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "pull_request_target",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.push-on-a-protected-branch-attestation.json": {
		SHA256: "fcc1a9517ac93e7ad76c8b0d1f2599102e24585ea3df9c6193fc124580f62fa8",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "push",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.push-on-a-protected-branch-spend.json": {
		SHA256: "877595b727bbfdc2295945aba667dd2eba379a3634a15f90b02435901e4d1987",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "push",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.ref-protected-as-a-boolean.json": {
		SHA256: "c5b6dff3352287199b4194892900678c71184872237893f07911a2646e95856c",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": true,
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.schedule-on-a-protected-branch-attestation.json": {
		SHA256: "7b0465b244201a714d550db9a6282440da79dd7d949405756bca53c534caff29",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "schedule",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.schedule-on-a-protected-branch-spend.json": {
		SHA256: "fdb3018cfbd54de63ed32a984cfe83b5a532a874627f6bda1a5eb6760c339663",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "schedule",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.workflow-dispatch-on-a-protected-branch-attestation.json": {
		SHA256: "ec60363843c26d83072e2b9b4db837c7d555f27da323e0d79e462f6c096c3bf0",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_dispatch",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.workflow-dispatch-on-a-protected-branch-spend.json": {
		SHA256: "0e2897b9c453b14bacb2d5488152a706f678df482dfceaff74a0fecf0982a7e3",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_dispatch",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_RUN_UNPROTECTED.workflow-run-on-an-unprotected-branch.json": {
		SHA256: "b6b8d6894c946227ac3fcf8eb8223ee07d05da7a4ae42a2863bd2cab552b9aff",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "false",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "CREDENTIAL_RUN_UNPROTECTED",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_SPEND_HELD.another-figure-from-a-closing-run-run-again.json": {
		SHA256: "a05b9d782ce15f301d1e794bda77dc61c7f0a149a7d82e1bb59b3a34040e068d",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:57:30Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.519"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971820,
    "exp": 1791972120,
    "jti": "example-73e1a5c8",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "2",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": "CREDENTIAL_SPEND_HELD",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_SPEND_HELD.another-figure.json": {
		SHA256: "81ca1542ef36124faf571f0fa1a7584cecb5eab2705bccf5f83bbef5a84e4c8e",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:40Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.519"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": "CREDENTIAL_SPEND_HELD",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.CREDENTIAL_SPEND_HELD.the-same-figure-at-another-scale.json": {
		SHA256: "ad51583e1806027edc019b1149310c1cb371ad1df69071cc7db4183aedd2fb2f",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:40Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.4120"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "currency": "USD",
        "spend": "0.412",
        "attested_by": {
          "run_id": "16873452107",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ]
  },
  "refusal": "CREDENTIAL_SPEND_HELD",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.INSTALLATION_NOT_BOUND.a-revoked-installation-and-an-expired-token.json": {
		SHA256: "c0359169cd52b1bd25e3457ae225489ee59eb0d2f41db81bebe8dfe51ad46bb8",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:33:21Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": false
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "INSTALLATION_NOT_BOUND",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.INSTALLATION_NOT_BOUND.a-revoked-installation.json": {
		SHA256: "74322c5e071533b4e3713ac0dc6a51a2638269926c03ed44de32eb0fea39961d",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": false
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "INSTALLATION_NOT_BOUND",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.INSTALLATION_PROOF_KEYS_UNAVAILABLE.the-key-set-is-down-for-an-unsigned-token.json": {
		SHA256: "093a1f0dc66c8d19dc9ca6789605a259907a6ec8a0d2a4f84225a866f99f1e1b",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": false,
  "signature_verifies": false,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "0.412"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "INSTALLATION_PROOF_KEYS_UNAVAILABLE",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.INSTALLATION_PROOF_KEYS_UNAVAILABLE.the-key-set-is-down.json": {
		SHA256: "0e862fc34add981a00c8eb308e1f7fb049eb11499ea3f43292ad7bf0833541d1",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": false,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "INSTALLATION_PROOF_KEYS_UNAVAILABLE",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.an-expired-pull-request-token.json": {
		SHA256: "e0c223bb948399beafe3da92a0e5061fedb67243cadb227852f5bd3f4c80f227",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:33:21Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791969960,
    "exp": 1791970260,
    "jti": "example-c1d8e4a0",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "ref_type": "branch",
    "ref_protected": "false",
    "event_name": "pull_request",
    "workflow_ref": "example/widgets/.github/workflows/agent.yml@refs/pull/1423/merge",
    "base_ref": "main",
    "head_ref": "feature/retry-budget"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.an-expired-token-of-another-owner.json": {
		SHA256: "cf3e1cc6ed9dad83bb11485290e1371d2a2c272321c019219ecbeeb5e57d80a6",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:33:21Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-2c81f0b7",
    "sub": "repo:stranger/tools:ref:refs/heads/main",
    "repository": "stranger/tools",
    "repository_id": "771203",
    "repository_owner": "stranger",
    "repository_owner_id": "5550123",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.an-unsigned-token-of-another-owner.json": {
		SHA256: "3e9d9887cb075aa603153b6c45b59e2c16f8a226cd436cccd6368091e8f49be9",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": false,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-2c81f0b7",
    "sub": "repo:stranger/tools:ref:refs/heads/main",
    "repository": "stranger/tools",
    "repository_id": "771203",
    "repository_owner": "stranger",
    "repository_owner_id": "5550123",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.an-unsigned-token.json": {
		SHA256: "60161709f0433e18020d4b49085829838acabbfbc44ecf81938a0fea0b396f5b",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": false,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.an-untrusted-issuer-of-another-owner.json": {
		SHA256: "7b67c074d80ad184fed4ccc116a95d403dfbbe9a02a70fd68930a210a9281b82",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://gitlab.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-2c81f0b7",
    "sub": "repo:stranger/tools:ref:refs/heads/main",
    "repository": "stranger/tools",
    "repository_id": "771203",
    "repository_owner": "stranger",
    "repository_owner_id": "5550123",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.another-audience-of-another-owner.json": {
		SHA256: "985458f31850861686c69caa73072381911a72e2cfbbec2328cd52e88cdc716f",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-2c81f0b7",
    "sub": "repo:stranger/tools:ref:refs/heads/main",
    "repository": "stranger/tools",
    "repository_id": "771203",
    "repository_owner": "stranger",
    "repository_owner_id": "5550123",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.attestation-audience-on-the-spend-path.json": {
		SHA256: "d644f66ee5b118db6f71791299c17de2c43b6aaa1672520ebe7acad648398508",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:40Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": "9.5"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.audience-of-another-attempt.json": {
		SHA256: "5c3abd8f15e9e72b0b2beac814d6934587acf24548c7b84159cb35509996e0be",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "2",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.audience-of-another-key.json": {
		SHA256: "dbbc6b3e078dcc9603a15aee1ebfcbc5327924b0737959089d1593fb6038ff27",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "0c330fa76d683beca1200a7f3860de907080c7266153d684290cb505e1987236",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.expired-for-a-key-held-elsewhere.json": {
		SHA256: "7affdb8a2b0b8b524953bfda4af507728830cbb2b99a90eb62e03f24c60a37da",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:33:21Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-0a7d3f66",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873478830",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.expired.json": {
		SHA256: "da5abbef16934261b86be67aeecd26561580eec17c26921d53959e4f4d2b62ef",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:33:21Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_INVALID.spend-audience-on-the-attestation-path.json": {
		SHA256: "14b1da46233f276dc80fbbd82cb7c3bce6356f21734f605b034dfb4ff850e00f",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:47:15Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/spend",
    "iat": 1791971220,
    "exp": 1791971520,
    "jti": "example-9e27b4f5",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873452107",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_OWNER_MISMATCH.a-gitlab-installation-while-the-keys-are-down.json": {
		SHA256: "45167790d07c341f2688b2f2254f371efd1f573ab5f66c63e16e62d49a67e55f",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "gitlab-namespace:4410287",
    "owner_id": "4410287",
    "bound": true
  },
  "keys_available": false,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_OWNER_MISMATCH",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_OWNER_MISMATCH.a-gitlab-installation.json": {
		SHA256: "e94b727965e63ec167a3df03d05a264b49a42ff41a8035f95f23fa051145315a",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "gitlab-namespace:4410287",
    "owner_id": "4410287",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_OWNER_MISMATCH",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.RUN_TOKEN_OWNER_MISMATCH.a-protected-run-of-another-owner.json": {
		SHA256: "f0dc3bebdd47ffe0bc497a27085052cb157a1113866fcbc3b7b4290dbb3cb040",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-2c81f0b7",
    "sub": "repo:stranger/tools:ref:refs/heads/main",
    "repository": "stranger/tools",
    "repository_id": "771203",
    "repository_owner": "stranger",
    "repository_owner_id": "5550123",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "RUN_TOKEN_OWNER_MISMATCH",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.TOOL_INPUT_INVALID.a-body-past-16384-bytes.json": {
		SHA256: "c002cb0e53223addcfecf1533ea68a9d63fda34f8590af19e59ef3eb99d67d30",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
    "padding": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "TOOL_INPUT_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.TOOL_INPUT_INVALID.a-body-that-is-a-list.json": {
		SHA256: "e38dec5c2af25deb51401ed89e88ff1cf7d91f9602707287fceca4e5bdaffa7c",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": [
    "16873409921",
    "1",
    "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  ],
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "TOOL_INPUT_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.TOOL_INPUT_INVALID.a-body-that-names-a-pull-request.json": {
		SHA256: "5081d97d4305124521a12ea29a4b22566e11e448f6739453ac37ef1a8c027d63",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
    "pull_request": 1423
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "TOOL_INPUT_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.TOOL_INPUT_INVALID.a-pull-request-token-with-a-spend-as-a-number.json": {
		SHA256: "f34901f2373c0b3258efbfe753f77d7035f339a5bdb535de47cfb36de68de6cf",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "spend",
  "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "currency": "USD",
    "spend": 0.412
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791969960,
    "exp": 1791970260,
    "jti": "example-c1d8e4a0",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "ref_type": "branch",
    "ref_protected": "false",
    "event_name": "pull_request",
    "workflow_ref": "example/widgets/.github/workflows/agent.yml@refs/pull/1423/merge",
    "base_ref": "main",
    "head_ref": "feature/retry-budget"
  },
  "held": {
    "attestations": [
      {
        "key_id": "f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778",
        "repo": "github.com/example/widgets",
        "run_id": "16873409921",
        "run_attempt": "1",
        "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
        "attested_by": {
          "run_id": "16873410388",
          "run_attempt": "1",
          "ref": "refs/heads/main"
        }
      }
    ],
    "spends": []
  },
  "refusal": "TOOL_INPUT_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialCase.TOOL_INPUT_INVALID.an-upper-case-key-id.json": {
		SHA256: "d2fe18dcfb1c7a60e789e7d17e8c01e518c9949231449705d4e9d100dcbdd24d",
		Body: `{
  "tenant_id": "org_01JEXAMPLE0001",
  "at": "2026-10-14T09:27:20Z",
  "scopes": [
    "credentials:write"
  ],
  "installation": {
    "id": "github-owner:7204411",
    "owner_id": "7204411",
    "bound": true
  },
  "keys_available": true,
  "signature_verifies": true,
  "write": "attestation",
  "key_id": "F87EDBB88470BC20B5B701ECE0500B4BD75F061B5547255CB6518FD2EAA4E778",
  "body": {
    "run_id": "16873409921",
    "run_attempt": "1",
    "head_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12"
  },
  "claims": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
    "iat": 1791970020,
    "exp": 1791970320,
    "jti": "example-61c0d8a2",
    "sub": "repo:example/widgets:ref:refs/heads/main",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873410388",
    "run_attempt": "1",
    "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
    "ref": "refs/heads/main",
    "ref_type": "branch",
    "ref_protected": "true",
    "event_name": "workflow_run",
    "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
  },
  "held": {
    "attestations": [],
    "spends": []
  },
  "refusal": "TOOL_INPUT_INVALID",
  "effect": null
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.pull-request-target-on-a-protected-branch.json": {
		SHA256: "796e627c119b0866496f5a7942a649d8dbb964273950a78a39c70661f7e423ef",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "pull_request_target",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.pull-request.json": {
		SHA256: "27eca044cee2d39138a0ae4bee03d2d7abc4c6726618554c2bf5110ae862c182",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791969960,
  "exp": 1791970260,
  "jti": "example-c1d8e4a0",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "ref_type": "branch",
  "ref_protected": "false",
  "event_name": "pull_request",
  "workflow_ref": "example/widgets/.github/workflows/agent.yml@refs/pull/1423/merge",
  "base_ref": "main",
  "head_ref": "feature/retry-budget"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.push-on-a-protected-branch.json": {
		SHA256: "119cfd9137f817234f5768cae2dbc63f356107b73324294dde6173f413c2e374",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "push",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.ref-protected-as-a-boolean.json": {
		SHA256: "19122341329a4fd2ebf84983f3bcd426b8c8ec2bbf6c8632666602e180dec0fa",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": true,
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.without-ref-protected.json": {
		SHA256: "e0c094fb37154df1a485272e52a623930a7400cc4bab0c6797a7920ba2138014",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.workflow-dispatch-on-a-protected-branch.json": {
		SHA256: "24751040f2ec27b0ccf2430e8cfb39af5a99dad47735aae8b3975e81499ef9b7",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "workflow_dispatch",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.workflow-run-on-a-tag.json": {
		SHA256: "903d7b9ad8a7cf2fc1ba5f5bcd65fff0f8730ea6bb380c2a517cb46cf996ee60",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/tags/v1.4.0",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/tags/v1.4.0",
  "ref_type": "tag",
  "ref_protected": "true",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.CREDENTIAL_RUN_UNPROTECTED.workflow-run-on-an-unprotected-branch.json": {
		SHA256: "1f4108b08678035b000ea62dee39d2f5c9ddbabfc40fc48bbdf6d0997a3103a9",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "false",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.RUN_TOKEN_INVALID.audience-by-prefix.json": {
		SHA256: "5b8e6a5746c8e16fc9f61096c156fcd0f47cb8fbe674017d88e3ecd6e4278379",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1/extra",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.RUN_TOKEN_INVALID.gitlab-issuer.json": {
		SHA256: "d021fd69eb607f1d1724b8d9c5639b9cf5043dd8d93ab168158e514ae4b04c59",
		Body: `{
  "iss": "https://gitlab.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/credentials/f87edbb88470bc20b5b701ece0500b4bd75f061b5547255cb6518fd2eaa4e778/16873409921/1",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialRunTokenClaims.RUN_TOKEN_INVALID.rows-audience.json": {
		SHA256: "ba4415900cfd26a07cd098e8951a27d9e370aeed4d96c635714c2d3d9012e188",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970020,
  "exp": 1791970320,
  "jti": "example-61c0d8a2",
  "sub": "repo:example/widgets:ref:refs/heads/main",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873410388",
  "run_attempt": "1",
  "sha": "2d7c41e90b8fa365c1e04d9b7a26f3e58c0d1b94",
  "ref": "refs/heads/main",
  "ref_type": "branch",
  "ref_protected": "true",
  "event_name": "workflow_run",
  "workflow_ref": "example/widgets/.github/workflows/costroid-gateway.yml@refs/heads/main"
}
`,
	},
	"rejected/CredentialSpendBody.TOOL_INPUT_INVALID.another-currency.json": {
		SHA256: "0c6bd960dc6857c4afe8c281e8b81771c9f3ed06cfa310c422702fd882059701",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "EUR",
  "spend": "0.412"
}
`,
	},
	"rejected/CredentialSpendBody.TOOL_INPUT_INVALID.exponent.json": {
		SHA256: "e1eb14207893e5510b89e74d0e47a874bd2a1bae12d48972a44ef2453803e10a",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": "4.12e-1"
}
`,
	},
	"rejected/CredentialSpendBody.TOOL_INPUT_INVALID.leading-zero.json": {
		SHA256: "f3998e6cfc5c58ca264e8ba457b261714842f8cc8753c919ca86dd1aafb872d8",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": "00.412"
}
`,
	},
	"rejected/CredentialSpendBody.TOOL_INPUT_INVALID.negative.json": {
		SHA256: "26bfe21508732acdaabb3dcbfdb4ae349c5d7185b940529419f2e118e9d6488e",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": "-0.412"
}
`,
	},
	"rejected/CredentialSpendBody.TOOL_INPUT_INVALID.spend-as-a-number.json": {
		SHA256: "0fb809a38ffd78a04847860ad0d4c3004cf937096c1b374df9029c21f38e3373",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": 0.412
}
`,
	},
	"rejected/CredentialSpendBody.TOOL_INPUT_INVALID.thirteen-places.json": {
		SHA256: "1eec6b7c43a3c2e6d9ec19b1dad73dd7eb37db3fcaf41fa24b8a41e85bf24da9",
		Body: `{
  "run_id": "16873409921",
  "run_attempt": "1",
  "currency": "USD",
  "spend": "0.4120000000001"
}
`,
	},
	"rejected/ExportRunTokenClaims.RUN_TOKEN_INVALID.ref-as-null.json": {
		SHA256: "ed014f85029e7ff2549a86500d27e2652b80b924abee464d2d18c186dc2007a6",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": null,
  "event_name": "pull_request"
}
`,
	},
	"rejected/ExportRunTokenClaims.RUN_TOKEN_INVALID.without-event-name.json": {
		SHA256: "9ae8aaa9d4582aab4875110197b3177afd7074720ca310c6e7227cff2755c38b",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge"
}
`,
	},
	"rejected/FocusRow.ROW_ORIGIN_REFUSED.developer-machine.json": {
		SHA256: "fc8ede3924dd861e7db56f9074f475d2c879135e6ce6f98d68e53551fb99e794",
		Body: `{
  "BilledCost": "0",
  "BillingAccountId": "org-example-0001",
  "BillingAccountName": "Example Inc",
  "BillingCurrency": "USD",
  "BillingPeriodEnd": "2026-12-01T00:00:00Z",
  "BillingPeriodStart": "2026-11-01T00:00:00Z",
  "ChargeCategory": "Usage",
  "ChargeClass": null,
  "ChargeDescription": "example-large-1 cache_read tokens; the requests of one session on one model, summed, counted on the author's machine",
  "ChargeFrequency": "Usage-Based",
  "ChargePeriodEnd": "2026-11-21T00:00:00Z",
  "ChargePeriodStart": "2026-11-18T00:00:00Z",
  "ConsumedQuantity": "1520400",
  "ConsumedUnit": "Tokens",
  "ContractedCost": "0.501732",
  "ContractedUnitPrice": "0.33",
  "EffectiveCost": "0",
  "HostProviderName": "Example AI",
  "InvoiceIssuerName": "Example AI",
  "ListCost": "0.501732",
  "ListUnitPrice": "0.33",
  "PricingCategory": "Standard",
  "PricingQuantity": "1.5204",
  "PricingUnit": "1000000 Tokens",
  "RegionId": "us",
  "RegionName": "us",
  "ServiceCategory": "AI and Machine Learning",
  "ServiceName": "Example AI API",
  "ServiceProviderName": "Example AI",
  "ServiceSubcategory": "Generative AI",
  "SkuId": "example-ai/example-large-1/cache_read",
  "SkuMeter": "cache_read",
  "SkuPriceId": "example-ai/example-large-1/cache_read/standard",
  "SubAccountId": null,
  "SubAccountName": null,
  "Tags": {
    "costroid/repo": "github.com/example/widgets",
    "costroid/pr": "1423",
    "costroid/commit_sha": "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d",
    "costroid/session_id": "4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef",
    "costroid/agent": "example-agent",
    "costroid/agent_version": "2.1.4",
    "costroid/model": "example-large-1",
    "costroid/cost_source": "agent_session_file",
    "costroid/cost_basis": "list_equivalent",
    "costroid/attribution_grade": "unattributed",
    "costroid/enforcement_grade": "none",
    "costroid/run_identity": "unverified",
    "costroid/origin": "developer_machine"
  },
  "x_CostroidCatalogVersion": "0.1.0",
  "x_CostroidOvershootBound": null,
  "x_CostroidRowId": "4bfb2a24b7595fad435b6ef5753e309de3010f84474f725f1ba8c5bc74ab7d7f",
  "x_CostroidServiceTier": "standard"
}
`,
	},
	"rejected/IngestCase.ROW_IDENTITY_MISMATCH.another-pull-request.json": {
		SHA256: "0e5a43ca52db177bce205d34baa2088e8fee311ce340af982b2707456cc0e047",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-7c41d2e9",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "event_name": "pull_request"
  },
  "rows": [
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    },
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1424",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    },
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1424",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    }
  ],
  "refusal": "ROW_IDENTITY_MISMATCH",
  "effect": null
}
`,
	},
	"rejected/IngestCase.ROW_ORIGIN_REFUSED.origin-and-a-key-named-twice.json": {
		SHA256: "f8e002ccecc3020996e9f12fc49658bed1cb31191349c6c0eb92073a76476f34",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-7c41d2e9",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "event_name": "pull_request"
  },
  "rows": [
    "{\"costroid/repo\":\"github.com/example/widgets\",\"costroid/pr\":\"1423\",\"costroid/commit_sha\":\"4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12\",\"costroid/workflow_run_id\":\"16873409921\",\"costroid/agent\":\"example-agent\",\"costroid/model\":\"example-large-1\",\"costroid/cost_source\":\"agent_stream\",\"costroid/cost_basis\":\"measured\",\"costroid/attribution_grade\":\"exact\",\"costroid/enforcement_grade\":\"gateway-precheck\",\"costroid/run_identity\":\"token_verified\",\"costroid/pr\":\"1499\"}",
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/session_id": "4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_session_file",
      "costroid/cost_basis": "list_equivalent",
      "costroid/attribution_grade": "unattributed",
      "costroid/enforcement_grade": "none",
      "costroid/run_identity": "unverified",
      "costroid/origin": "developer_machine"
    }
  ],
  "refusal": "ROW_ORIGIN_REFUSED",
  "effect": null
}
`,
	},
	"rejected/IngestCase.ROW_ORIGIN_REFUSED.origin-and-another-pull-request.json": {
		SHA256: "c475bf144bcf256447a18fcd41addff251ac45e370b7cf69426653e007ef6459",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-7c41d2e9",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "event_name": "pull_request"
  },
  "rows": [
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1424",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    },
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/session_id": "4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_session_file",
      "costroid/cost_basis": "list_equivalent",
      "costroid/attribution_grade": "unattributed",
      "costroid/enforcement_grade": "none",
      "costroid/run_identity": "unverified",
      "costroid/origin": "developer_machine"
    }
  ],
  "refusal": "ROW_ORIGIN_REFUSED",
  "effect": null
}
`,
	},
	"rejected/IngestCase.RUN_TOKEN_MISSING.no-run-token.json": {
		SHA256: "734bded90e77878a398af831dd96539fb55d1a21196252338dc4ac6fbab7c127",
		Body: `{
  "run": null,
  "rows": [
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1423",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    }
  ],
  "refusal": "RUN_TOKEN_MISSING",
  "effect": null
}
`,
	},
	"rejected/IngestCase.UNPARSEABLE_FILE.a-key-named-twice-beside-another-pull-request.json": {
		SHA256: "c53e2e1f71961699f45b823793415eaee26c4c9ca75e31d6d9a7693f1fb4c3e0",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-7c41d2e9",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "event_name": "pull_request"
  },
  "rows": [
    "{\"costroid/repo\":\"github.com/example/widgets\",\"costroid/pr\":\"1423\",\"costroid/commit_sha\":\"4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12\",\"costroid/workflow_run_id\":\"16873409921\",\"costroid/agent\":\"example-agent\",\"costroid/model\":\"example-large-1\",\"costroid/cost_source\":\"agent_stream\",\"costroid/cost_basis\":\"measured\",\"costroid/attribution_grade\":\"exact\",\"costroid/enforcement_grade\":\"gateway-precheck\",\"costroid/run_identity\":\"token_verified\",\"costroid/pr\":\"1499\"}",
    {
      "costroid/repo": "github.com/example/widgets",
      "costroid/pr": "1424",
      "costroid/commit_sha": "4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12",
      "costroid/workflow_run_id": "16873409921",
      "costroid/agent": "example-agent",
      "costroid/model": "example-large-1",
      "costroid/cost_source": "agent_stream",
      "costroid/cost_basis": "measured",
      "costroid/attribution_grade": "exact",
      "costroid/enforcement_grade": "gateway-precheck",
      "costroid/run_identity": "token_verified"
    }
  ],
  "refusal": "UNPARSEABLE_FILE",
  "effect": null
}
`,
	},
	"rejected/IngestCase.UNPARSEABLE_FILE.a-key-named-twice-without-a-run-token.json": {
		SHA256: "12089e812b452073a700fbad4552479f4aec88578e52c1215de3e9f8eedba1ad",
		Body: `{
  "run": null,
  "rows": [
    "{\"costroid/repo\":\"github.com/example/widgets\",\"costroid/pr\":\"1423\",\"costroid/commit_sha\":\"4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12\",\"costroid/workflow_run_id\":\"16873409921\",\"costroid/agent\":\"example-agent\",\"costroid/model\":\"example-large-1\",\"costroid/cost_source\":\"agent_stream\",\"costroid/cost_basis\":\"measured\",\"costroid/attribution_grade\":\"exact\",\"costroid/enforcement_grade\":\"gateway-precheck\",\"costroid/run_identity\":\"token_verified\",\"costroid/pr\":\"1499\"}"
  ],
  "refusal": "UNPARSEABLE_FILE",
  "effect": null
}
`,
	},
	"rejected/IngestCase.UNPARSEABLE_FILE.a-key-named-twice.json": {
		SHA256: "a3da8129ec623abda09130be4aaeb3cd120ee4a7d7ba4e26615f8fb888efe74d",
		Body: `{
  "run": {
    "iss": "https://token.actions.githubusercontent.com",
    "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
    "iat": 1791970800,
    "exp": 1791971100,
    "jti": "example-7c41d2e9",
    "sub": "repo:example/widgets:pull_request",
    "repository": "example/widgets",
    "repository_id": "903114",
    "repository_owner": "example",
    "repository_owner_id": "7204411",
    "run_id": "16873409921",
    "run_attempt": "1",
    "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
    "ref": "refs/pull/1423/merge",
    "event_name": "pull_request"
  },
  "rows": [
    "{\"costroid/repo\":\"github.com/example/widgets\",\"costroid/pr\":\"1423\",\"costroid/commit_sha\":\"4b1e0c9d27f35a86e01c7d4f98b2a6e3c5d70f12\",\"costroid/workflow_run_id\":\"16873409921\",\"costroid/agent\":\"example-agent\",\"costroid/model\":\"example-large-1\",\"costroid/cost_source\":\"agent_stream\",\"costroid/cost_basis\":\"measured\",\"costroid/attribution_grade\":\"exact\",\"costroid/enforcement_grade\":\"gateway-precheck\",\"costroid/run_identity\":\"token_verified\",\"costroid/pr\":\"1499\"}"
  ],
  "refusal": "UNPARSEABLE_FILE",
  "effect": null
}
`,
	},
	"rejected/KeyId.TOOL_INPUT_INVALID.session-id.json": {
		SHA256: "baa3a841986889ed533bb9306b7f8f2c0fb7bef0e0f5b9541be9ab72021a3a09",
		Body: `"4f1c9a70-2b1e-4c55-9a1d-7be0a3c1d2ef"
`,
	},
	"rejected/KeyId.TOOL_INPUT_INVALID.upper-case.json": {
		SHA256: "939d811139a91ef296d248fcb1942a6e1262f3ebaa3580e5d68cc4b68ae611a5",
		Body: `"F87EDBB88470BC20B5B701ECE0500B4BD75F061B5547255CB6518FD2EAA4E778"
`,
	},
	"rejected/RestatementCase.EXPORT_BATCH_RUN_BOUND.a-later-attempt.json": {
		SHA256: "91dada657e7aa68eeeed23f59214d6b77bf0017f97c3c5ab1b1cec603ef418d7",
		Body: `{
  "batch_id": "903114-16873409921-1",
  "held": {
    "token_verified": true,
    "run": {
      "repository": "example/widgets",
      "run_id": "16873409921",
      "run_attempt": "1"
    }
  },
  "run": {
    "repository": "example/widgets",
    "run_id": "16873409921",
    "run_attempt": "2"
  },
  "refusal": "EXPORT_BATCH_RUN_BOUND",
  "effect": null
}
`,
	},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.attempt-as-a-number.json": {
		SHA256: "4dfe439eab56fcae20b6e21b9eba93acd30c098a90e58736ed3d6d807d3296b4",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": 1,
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.audience-list.json": {
		SHA256: "673b460071d59a32426f062c9bde1c6bee062fda96a4f25e3f73b71a42047e29",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": [
    "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows"
  ],
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.gitlab-issuer.json": {
		SHA256: "23e00310e38ddbebb7bc2e0f1e7f946f433d8ab58e9c84e20d941aa15f8835ad",
		Body: `{
  "iss": "https://gitlab.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.no-run-id.json": {
		SHA256: "d4c319179a6e0691ce9674f86a2317525933f039ec5a5917ebb53d2dbf364986",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.owner-as-a-name.json": {
		SHA256: "9166aab18a8e4faeea8936f974ee02350170c671687b4274052f7bb87c218479",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001/rows",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "example",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
	"rejected/RunTokenClaims.RUN_TOKEN_INVALID.proof-audience.json": {
		SHA256: "8a4b728d183b50ab9b04244c3e8b5c490a14965d20170612ca2d5bfbace34a76",
		Body: `{
  "iss": "https://token.actions.githubusercontent.com",
  "aud": "https://app.costroid.com/tenants/org_01JEXAMPLE0001",
  "iat": 1791970800,
  "exp": 1791971100,
  "jti": "example-7c41d2e9",
  "sub": "repo:example/widgets:pull_request",
  "repository": "example/widgets",
  "repository_id": "903114",
  "repository_owner": "example",
  "repository_owner_id": "7204411",
  "run_id": "16873409921",
  "run_attempt": "1",
  "sha": "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10",
  "ref": "refs/pull/1423/merge",
  "event_name": "pull_request"
}
`,
	},
}
