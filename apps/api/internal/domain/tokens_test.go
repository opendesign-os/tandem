package domain

import "testing"

func TestParseUUID(t *testing.T) {
	cases := map[string]string{
		"d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4":   "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4",
		" D1E2C07D-8D96-45CB-A3E6-AC01A9A316D4 ": "d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4",
		"d1e2c07d8d9645cba3e6ac01a9a316d4":       "",
		"d1e2c07d-8d96-45cb-a3e6-ac01a9a316d4x":  "",
		"":                                       "",
	}
	for value, want := range cases {
		if got := ParseUUID(value); got != want {
			t.Errorf("ParseUUID(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestDelegated(t *testing.T) {
	if (Holder{ID: "token"}).Delegated() || !(Holder{ID: "token", Key: "key"}).Delegated() {
		t.Fatal("only a holder found through a key is delegated")
	}
}
