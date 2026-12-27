package render

import "testing"

func TestSampleBudgetKeepsTheLabClipAtOnePerSecond(t *testing.T) {
	fps, cap, intervalMS := sampleBudget(3)
	if fps != "1" || cap != 8 || intervalMS != 1000 {
		t.Fatalf("lab clip budget fps=%s cap=%d interval=%d", fps, cap, intervalMS)
	}
}

func TestSampleBudgetUsesTenSecondsAfterEight(t *testing.T) {
	fps, cap, intervalMS := sampleBudget(8)
	if fps != "1" || cap != 8 || intervalMS != 1000 {
		t.Fatalf("eight second budget fps=%s cap=%d interval=%d", fps, cap, intervalMS)
	}
	fps, cap, intervalMS = sampleBudget(8.1)
	if fps != "1/10:round=up" || cap != 32 || intervalMS != 10000 {
		t.Fatalf("long budget fps=%s cap=%d interval=%d", fps, cap, intervalMS)
	}
	fps, cap, intervalMS = sampleBudget(400)
	if fps != "1/10:round=up" || cap != 32 || intervalMS != 10000 {
		t.Fatalf("capped long budget fps=%s cap=%d interval=%d", fps, cap, intervalMS)
	}
}
