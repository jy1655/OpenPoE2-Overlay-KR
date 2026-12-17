package app

import (
	"image"
	"testing"
	"time"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

// expeditionTestApp has the label box and a history kept in a temporary folder.
func expeditionTestApp(t *testing.T) *AppService {
	t.Helper()
	s := &AppService{meta: Meta{DataDir: t.TempDir()}, boxes: map[string]*gameBox{}, overlayClient: trade.NewInteractiveClient(edition.Kakao(), "Standard", 1)}
	s.initFeatures()
	for _, d := range boxDefinitions() {
		if d.name == "labels" {
			s.boxes["labels"] = &gameBox{def: d, window: &recordingBox{handle: 1, through: d.style == clickThrough}, client: func() (image.Rectangle, bool) { return testClient, true }}
		}
	}
	return s
}

// showLabels puts read seq's labels up over a Runeshape panel in a map.
func showLabels(s *AppService, seq int) {
	e := &s.expedition
	e.view = ExpeditionView{Seq: seq, PanelRight: 700, Rows: []ExpeditionPrice{
		{Name: "Exalted Orb", X: 300, Y: 400, W: 300, H: 20, ValueEx: 1},
		{Name: "Divine Orb", X: 310, Y: 460, W: 290, H: 20, ValueEx: 400},
	}}
	e.client, e.area, e.up = testClient, overlay.Area{Level: 80, ID: "MapCabaret", Seed: "4242"}, true
	s.boxes["labels"].show(testClient)
}

// A left click on a reward closes the labels and keeps that reward once; the
// same click reported again, or late from an earlier read, adds nothing.
func TestExpeditionRewardClickClosesAndRecordsOnce(t *testing.T) {
	s := expeditionTestApp(t)
	showLabels(s, 3)
	click := overlay.PanelDismissal{Left: true, X: testClient.Min.X + 400, Y: testClient.Min.Y + 465}
	s.closeExpedition(3, click)
	if s.boxes["labels"].IsVisible() || s.expeditionShowing() {
		t.Fatal("labels still up after a reward click")
	}
	s.closeExpedition(3, click)
	entries := s.history.store.Entries("Standard")
	if len(entries) != 1 || entries[0].Name != "Divine Orb" || entries[0].AreaID != "MapCabaret" {
		t.Fatalf("history %+v, want the clicked reward once", entries)
	}
	showLabels(s, 4)
	s.closeExpedition(3, click)
	if !s.expeditionShowing() || len(s.history.store.Entries("Standard")) != 1 {
		t.Fatal("a click from the previous read closed the new labels or was recorded")
	}
}

// In safety-first mode the labels close by the same shortcut or after their
// time (30 seconds), and neither close is taken for a reward choice.
func TestExpeditionSafetyFirstClosesWithoutRecording(t *testing.T) {
	if expeditionShowFor != 30*time.Second {
		t.Fatalf("labels stay %s, want 30s", expeditionShowFor)
	}
	s := expeditionTestApp(t)
	s.settings.value.Enabled, s.settings.value.ExpeditionManualOnly = true, true
	showLabels(s, 5)
	s.toggleExpedition(0) // the same shortcut, pressed while they show
	if s.boxes["labels"].IsVisible() || s.expeditionShowing() {
		t.Fatal("the shortcut did not close the labels")
	}
	showLabels(s, 6)
	s.closeExpedition(6, overlay.PanelDismissal{}) // what the timer calls
	if s.boxes["labels"].IsVisible() {
		t.Fatal("the timer did not close the labels")
	}
	if got := s.history.store.Entries("Standard"); len(got) != 0 {
		t.Fatalf("closing recorded %+v", got)
	}
}
