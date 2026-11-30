package server

import (
	"slices"
	"testing"
)

// The check simulates what an update runs: --with-new-pkgs upgrade. A plain
// `upgrade` keeps back a package whose new version needs a new dependency,
// so it was never offered (pre-v1 #51; reproduced with apt in Debian 13).
func TestUpdateCheckSimulatesWhatApplyRuns(t *testing.T) {
	sim := simulateUpgradeArgs()
	if sim[0] != "-s" || !slices.Equal(sim[1:], upgradeArgs) {
		t.Fatalf("simulate %v, want -s %v", sim, upgradeArgs)
	}
	apply := updateCommand(nil)
	if !slices.Equal(apply[len(apply)-len(upgradeArgs):], upgradeArgs) {
		t.Fatalf("apply %v doesn't end with %v", apply, upgradeArgs)
	}
}

// With --with-new-pkgs the simulation also lists the new dependency, as an
// install without a current version; only the upgrade is offered.
func TestParseSimulatedUpgradeWithANewDependency(t *testing.T) {
	out := parseAptSimulateUpgrade([]byte("Inst demodep (1.0 localhost [all])\nInst demo [1.0] (2.0 localhost [all])\nConf demodep (1.0 localhost [all])\nConf demo (2.0 localhost [all])\n"))
	if len(out) != 1 || out[0].Name != "demo" || out[0].Current != "1.0" || out[0].Candidate != "2.0" {
		t.Fatalf("updates %+v, want demo 1.0 -> 2.0 only", out)
	}
}
