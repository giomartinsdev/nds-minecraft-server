package domainconfig

import "testing"

func TestCatalogIsUniqueAndHasValidDefaults(t *testing.T) {
	seen := make(map[string]bool)
	for _, entry := range Catalog() {
		if seen[entry.Key] {
			t.Fatalf("duplicate domain setting key %q", entry.Key)
		}
		seen[entry.Key] = true
		value, ok := canonical(entry, entry.Def)
		if !ok {
			t.Fatalf("%s: default %q is not canonical for %s", entry.Key, entry.Def, entry.Kind)
		}
		if value != entry.Def {
			t.Fatalf("%s: default %q canonicalizes to %q", entry.Key, entry.Def, value)
		}
		if entry.Label == "" || entry.Group == "" || entry.Material == "" {
			t.Fatalf("%s: missing display metadata: %+v", entry.Key, entry)
		}
	}
	for _, key := range []string{
		KeyTaxPercent, KeyWelcomeAmount, KeyHeartsMaxHearts,
		KeyProfessionsXpCap, KeyProfessionsProgress, KeyShopEnabled,
		KeyIronGolemSpawnChance, KeyCraudeCost,
	} {
		if !seen[key] {
			t.Fatalf("catalogue is missing %q", key)
		}
	}
}

func TestCanonicalValidatesBoundsAndTypes(t *testing.T) {
	tax := catalogByKey[KeyTaxPercent]
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"0", "0", true},
		{" 100 ", "100", true},
		{"-1", "", false},
		{"101", "", false},
		{"10,5", "", false},
		{"abc", "", false},
	}
	for _, tc := range cases {
		got, ok := canonical(tax, tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("tax canonical(%q) = (%q,%v), want (%q,%v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}

	step := catalogByKey[KeyHeartsPriceStep]
	if got, ok := canonical(step, "0,25"); !ok || got != "0.25" {
		t.Fatalf("decimal comma: got (%q,%v), want (0.25,true)", got, ok)
	}
	if _, ok := canonical(step, "-0.1"); ok {
		t.Fatalf("negative step should be refused")
	}
	if _, ok := canonical(step, "10.1"); ok {
		t.Fatalf("step above max should be refused")
	}

	shiny := catalogByKey[KeyHeartsShinyEnabled]
	variants := map[string]string{
		"sim": "true", "Ligado": "true", "1": "true",
		"nao": "false", "DESLIGADO": "false", "0": "false",
	}
	for raw, want := range variants {
		got, ok := canonical(shiny, raw)
		if !ok || got != want {
			t.Fatalf("bool canonical(%q) = (%q,%v), want (%q,true)", raw, got, ok, want)
		}
	}
	if _, ok := canonical(shiny, "talvez"); ok {
		t.Fatalf("unknown boolean should be refused")
	}
}

func TestResolveFallsBackToDefault(t *testing.T) {
	tax := catalogByKey[KeyTaxPercent]
	if got := resolve(tax, ""); got != "5" {
		t.Fatalf("missing tax resolved to %q, want 5", got)
	}
	if got := resolve(tax, "9999"); got != "5" {
		t.Fatalf("invalid tax resolved to %q, want 5", got)
	}
	if got := resolve(tax, "12"); got != "12" {
		t.Fatalf("valid tax resolved to %q, want 12", got)
	}
}

func TestDisplayAndBoundsText(t *testing.T) {
	tax := catalogByKey[KeyTaxPercent]
	if got := display(tax, "5"); got != "5%" {
		t.Fatalf("display tax = %q", got)
	}
	if got := boundsText(tax); got != "0 a 100" {
		t.Fatalf("bounds tax = %q", got)
	}
	shiny := catalogByKey[KeyHeartsShinyEnabled]
	if got := display(shiny, "true"); got != "Ligado" {
		t.Fatalf("display enabled = %q", got)
	}
	if got := display(shiny, "false"); got != "Desligado" {
		t.Fatalf("display disabled = %q", got)
	}
	if got := boundsText(shiny); got != "sim ou não" {
		t.Fatalf("bounds boolean = %q", got)
	}
}
