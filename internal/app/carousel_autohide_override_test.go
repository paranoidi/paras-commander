package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestHideInactiveToggleOverridesCarouselAutohide(t *testing.T) {
	app := testAppMinimal(t)
	app.config.Carousel.AutohideInactivePanel = true
	app.toggleCarousel(ui.PrimaryPanel, false)
	if !app.carouselAutohideInactivePanel() {
		t.Fatal("autohide should hide the inactive panel in carousel")
	}
	app.toggleHideInactivePanel()
	if app.carouselAutohideInactivePanel() || app.model.Inactive.Hidden {
		t.Fatal("toggle should show the inactive panel")
	}
	app.toggleHideInactivePanel()
	if !app.carouselAutohideInactivePanel() {
		t.Fatal("second toggle should hide again")
	}
	app.toggleHideInactivePanel()
	app.toggleCarousel(ui.PrimaryPanel, false)
	if app.carouselAutohideOverride {
		t.Fatal("override should clear once carousel is off on both panels")
	}
	app.toggleCarousel(ui.PrimaryPanel, false)
	if !app.carouselAutohideInactivePanel() {
		t.Fatal("autohide should apply again after carousel re-enabled")
	}
}

func TestCarouselQuickViewPreviewTakesRightSlot(t *testing.T) {
	app := testAppMinimal(t)
	app.config.Carousel.AutohideInactivePanel = true
	app.model.Secondary.CarouselMode = true
	app.model.ActivePanel = ui.SecondaryPanel
	app.model.Inactive.QuickView[ui.SecondaryPanel] = true
	lay := app.layoutForTerminalSize(120, 30)
	if lay.Secondary.X >= lay.Primary.X {
		t.Fatalf("Secondary.X=%d Primary.X=%d want carousel driver on the left", lay.Secondary.X, lay.Primary.X)
	}
	app.setCarouselAutohideOverride(true)
	lay = app.layoutForTerminalSize(120, 30)
	if lay.Primary.X >= lay.Secondary.X {
		t.Fatalf("Primary.X=%d Secondary.X=%d want no swap with override", lay.Primary.X, lay.Secondary.X)
	}
}

func TestToggleHideInactiveWhileQuickViewUsesCarouselSlot(t *testing.T) {
	app := testAppMinimal(t)
	app.config.Carousel.AutohideInactivePanel = true
	app.model.Secondary.CarouselMode = true
	app.model.ActivePanel = ui.SecondaryPanel
	app.model.Inactive.QuickView[ui.SecondaryPanel] = true
	if !app.model.QuickViewForcesSlotOrder() {
		t.Fatal("quick view should force right preview when carousel autohide is active")
	}
	app.toggleHideInactivePanel()
	if !app.model.Inactive.Hidden || !app.model.Inactive.QuickView[ui.SecondaryPanel] {
		t.Fatalf("toggle should hide the column and keep quick view on: %+v", app.model.Inactive)
	}
	app.toggleHideInactivePanel()
	if app.effectiveHideInactivePanel() || !app.model.QuickViewDisplayActive() {
		t.Fatal("second toggle should bring the preview back")
	}
}
